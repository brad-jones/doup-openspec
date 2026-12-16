package src

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

// sweepAge is the age at which bodies no entry refers to are removed, younger ones may still be being written.
const sweepAge = time.Hour

// CacheLimits bound the cache.
type CacheLimits struct {
	// MaxSize is the most the cache holds, the least recently used responses are evicted beyond it.
	MaxSize uint64
	// MaxEntrySize is the largest response body that is stored.
	MaxEntrySize uint64
}

// CacheStats is how many responses the cache holds & their total size.
type CacheStats struct {
	Entries uint64
	Size    uint64
}

// ResponseCache is an HTTP cache (RFC 9111) of GET responses, kept on disk & shared by every session & every proxy
// using the same directory. The least recently used responses are evicted once it holds more than its MaxSize.
//
// Entries are partitioned by credential (design D14): a request is only ever answered from its own partition, named
// after the identities of the secrets it carried (see cacheIdentity), empty for none. The empty partition follows a
// shared cache's rules, the others a private cache's, as only the same credentials ever read them. The cache only
// sees requests as viewed by the cache (see Session.cacheView), so no secret or placeholder is ever written.
//
// Several processes may use one cache dir at once, so there's no database, only files that are each replaced
// atomically:
//
//   - `entries/<sha256 of the partition & URL>.json`: the response's cache policy (headers included), status & body
//     file. Its mtime is when it was last used.
//   - `bodies/<random>`: a response body. A new one is written for every response stored, so replacing an entry never
//     changes a body someone may be reading.
//
// Races between processes are benign: the worst case is a response that's stored twice, or a body that's orphaned
// until the next sweep. Safe for concurrent use.
type ResponseCache struct {
	dir     string
	entries string
	bodies  string
	options CacheLimits
	logger  *slog.Logger
	// size is what this process thinks the cache holds, re-counted from disk whenever it's over MaxSize.
	size atomic.Uint64
}

// cacheEntry is what's in an entry file.
type cacheEntry struct {
	Partition string       `json:"partition"`
	URL       string       `json:"url"`
	Status    int          `json:"status"`
	Policy    *cachePolicy `json:"policy"`
	Body      string       `json:"body"`
	Size      uint64       `json:"size"`
}

// CachedResponse is a response from the cache, its body already open so it can't vanish. The body must be closed.
type CachedResponse struct {
	Status int
	Header http.Header
	Body   *os.File
}

// StaleResponse is a cached response that must be revalidated, by sending the request upstream with its Conditional
// headers, see ResponseCache.Revalidated.
type StaleResponse struct {
	key       string
	partition string
	entry     cacheEntry
	// Conditional are the headers to revalidate it with, eg: `If-None-Match`.
	Conditional http.Header
}

// OpenResponseCache opens the cache in dir, creating it if need be, then removes leftovers & evicts what's over
// MaxSize. Failures to store a response are logged to logger, at warn.
func OpenResponseCache(dir string, options CacheLimits, logger *slog.Logger) (*ResponseCache, error) {
	cache := &ResponseCache{
		dir:     dir,
		logger:  logger,
		entries: filepath.Join(dir, "entries"),
		bodies:  filepath.Join(dir, "bodies"),
		options: options,
	}
	for _, sub := range []string{cache.entries, cache.bodies} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return nil, err
		}
	}
	cache.sweep()
	cache.evict(true)
	return cache, nil
}

// Lookup finds the cached response to req in partition. req must be a GET with an absolute URL, as viewed by the
// cache. Returns the response when it may be used as is, or what's needed to revalidate it when it's stale, or
// neither.
func (c *ResponseCache) Lookup(req *http.Request, partition string) (*CachedResponse, *StaleResponse) {
	if req.Method != http.MethodGet {
		return nil, nil
	}
	url := req.URL.String()
	key := cacheKey(partition, url)
	entry, ok := c.read(key)
	if !ok || entry.URL != url || entry.Partition != partition || !entry.Policy.matches(req) {
		return nil, nil
	}
	now := time.Now()
	if entry.Policy.fresh(req, now) {
		body := c.openBody(key, entry)
		if body == nil {
			return nil, nil
		}
		c.touch(key)
		return &CachedResponse{Status: entry.Status, Header: entry.Policy.responseHeader(now), Body: body}, nil
	}
	conditional := entry.Policy.conditional()
	if len(conditional) == 0 {
		return nil, nil
	}
	return nil, &StaleResponse{key: key, partition: partition, entry: entry, Conditional: conditional}
}

// Revalidated updates a stale entry with the answer to its revalidation, returning what to send the plugin when the
// stored response is still valid (a 304), nil when the answer must be used instead.
func (c *ResponseCache) Revalidated(
	stale *StaleResponse,
	req *http.Request,
	status int,
	header http.Header,
) *CachedResponse {
	header = header.Clone()
	header.Del("Set-Cookie")
	now := time.Now()
	entry := stale.entry
	policy, ok := entry.Policy.revalidated(req, status, header, now, stale.partition != "")
	if !ok {
		// The stored response can't be used anymore, forget it rather than revalidate it in vain every time.
		if current, ok := c.read(stale.key); ok && current.Body == entry.Body {
			_ = os.Remove(c.entryPath(stale.key))
			_ = os.Remove(filepath.Join(c.bodies, entry.Body))
		}
		return nil
	}
	body := c.openBody(stale.key, entry)
	if body == nil {
		return nil
	}
	entry.Policy = policy
	_ = c.writeEntry(stale.key, entry)
	return &CachedResponse{Status: entry.Status, Header: policy.responseHeader(now), Body: body}
}

// Store starts storing the response to req in partition (see Lookup), nil when it may not be stored. The writer must
// be given the whole body & then finished, or aborted.
func (c *ResponseCache) Store(req *http.Request, partition string, status int, header http.Header) *CacheWriter {
	if req.Method != http.MethodGet || status != http.StatusOK {
		return nil
	}
	// Cookies are never replayed to another client. A response that sets one is only stored when it explicitly allows
	// caching, as it may be personalised otherwise. Some CDNs, eg: Cloudflare, add one to every response.
	header = header.Clone()
	cookie := header.Get("Set-Cookie") != ""
	header.Del("Set-Cookie")
	if cookie && !explicitlyCacheable(header) {
		return nil
	}
	now := time.Now()
	policy, ok := newCachePolicy(req, status, header, now, partition != "")
	if !ok || (policy.timeToLive(now) == 0 && !policy.revalidatable()) {
		return nil
	}
	if length, err := strconv.ParseUint(header.Get("Content-Length"), 10, 64); err == nil &&
		length > c.options.MaxEntrySize {
		return nil
	}
	body := randomHex(16)
	file, err := os.Create(filepath.Join(c.bodies, body))
	if err != nil {
		c.warn(err)
		return nil
	}
	url := req.URL.String()
	return &CacheWriter{
		cache: c,
		file:  file,
		key:   cacheKey(partition, url),
		entry: &cacheEntry{Partition: partition, URL: url, Status: status, Policy: policy, Body: body},
	}
}

// Stats is how many responses the cache holds & their total size.
func (c *ResponseCache) Stats() CacheStats {
	var stats CacheStats
	for _, entry := range c.scan() {
		stats.Entries++
		stats.Size += entry.size
	}
	return stats
}

// Clear removes every response, see ClearCacheDir.
func (c *ResponseCache) Clear() error {
	if err := ClearCacheDir(c.dir); err != nil {
		return err
	}
	c.size.Store(0)
	return nil
}

// StatCacheDir counts the responses in the cache in dir & their total size, without opening it: nothing is created,
// changed or removed. A missing dir holds nothing. Entry files that can't be read or parsed are skipped.
func StatCacheDir(dir string) (CacheStats, error) {
	var stats CacheStats
	entries := filepath.Join(dir, "entries")
	files, err := os.ReadDir(entries)
	if errors.Is(err, fs.ErrNotExist) {
		return stats, nil
	}
	if err != nil {
		return stats, err
	}
	for _, file := range files {
		key, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok || strings.HasPrefix(key, ".") {
			continue
		}
		entry, ok := readEntryFile(filepath.Join(entries, file.Name()))
		if !ok {
			continue
		}
		stats.Entries++
		stats.Size += entry.Size
	}
	return stats, nil
}

// ClearCacheDir removes every response from the cache in dir, without opening it. It keeps the salt & the entries &
// bodies dirs, & creates nothing. Entries are removed before bodies, so a failure never leaves an entry whose body has
// gone. It stops at the first file it can't remove, a re-run removes what's left.
func ClearCacheDir(dir string) error {
	for _, sub := range []string{"entries", "bodies"} {
		path := filepath.Join(dir, sub)
		files, err := os.ReadDir(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, file := range files {
			name := filepath.Join(path, file.Name())
			if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("failed to remove %s: %w", name, err)
			}
		}
	}
	return nil
}

func (c *ResponseCache) warn(err error) {
	if c.logger != nil {
		c.logger.Warn("could not store a response in the cache", slog.String("error", err.Error()))
	}
}

func (c *ResponseCache) entryPath(key string) string {
	return filepath.Join(c.entries, key+".json")
}

func (c *ResponseCache) read(key string) (cacheEntry, bool) {
	path := c.entryPath(key)
	data, err := os.ReadFile(path)
	if err != nil {
		return cacheEntry{}, false
	}
	entry, ok := parseEntry(data)
	if !ok {
		// Written by an incompatible doup, or corrupt.
		_ = os.Remove(path)
	}
	return entry, ok
}

// readEntryFile reads an entry file, false when it can't be read or parsed. It never removes it.
func readEntryFile(path string) (cacheEntry, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return cacheEntry{}, false
	}
	return parseEntry(data)
}

func parseEntry(data []byte) (cacheEntry, bool) {
	var entry cacheEntry
	if err := json.Unmarshal(data, &entry); err != nil || entry.Policy == nil {
		return cacheEntry{}, false
	}
	return entry, true
}

// writeEntry writes entry atomically, so a reader sees either the old or the new one.
func (c *ResponseCache) writeEntry(key string, entry cacheEntry) error {
	data, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(c.entries, "."+key+".*.tmp")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Close())
	if err == nil {
		err = os.Rename(tmp.Name(), c.entryPath(key))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// openBody opens an entry's body, forgetting the entry when its body has gone.
func (c *ResponseCache) openBody(key string, entry cacheEntry) *os.File {
	file, err := os.Open(filepath.Join(c.bodies, entry.Body))
	if err != nil {
		// Only if it still refers to that body, another process may have replaced it since.
		if current, ok := c.read(key); ok && current.Body == entry.Body {
			_ = os.Remove(c.entryPath(key))
		}
		return nil
	}
	return file
}

// touch marks an entry as just used.
func (c *ResponseCache) touch(key string) {
	now := time.Now()
	_ = os.Chtimes(c.entryPath(key), now, now)
}

func (c *ResponseCache) commit(key string, entry cacheEntry) error {
	old, hadOld := c.read(key)
	if err := c.writeEntry(key, entry); err != nil {
		return err
	}
	if hadOld && old.Body != entry.Body {
		_ = os.Remove(filepath.Join(c.bodies, old.Body))
	}
	c.size.Add(entry.Size)
	c.evict(false)
	return nil
}

type scannedEntry struct {
	key  string
	used time.Time
	size uint64
	body string
}

// scan finds every entry, with when it was last used.
func (c *ResponseCache) scan() []scannedEntry {
	files, err := os.ReadDir(c.entries)
	if err != nil {
		return nil
	}
	var entries []scannedEntry
	for _, file := range files {
		key, ok := strings.CutSuffix(file.Name(), ".json")
		if !ok || strings.HasPrefix(key, ".") {
			continue
		}
		info, err := file.Info()
		if err != nil {
			continue
		}
		entry, ok := c.read(key)
		if !ok {
			continue
		}
		entries = append(entries, scannedEntry{key: key, used: info.ModTime(), size: entry.Size, body: entry.Body})
	}
	return entries
}

// evict removes the least recently used entries until the cache fits in MaxSize. Only counts what's on disk when this
// process thinks it's over, or when forced.
func (c *ResponseCache) evict(force bool) {
	limit := c.options.MaxSize
	if !force && c.size.Load() <= limit {
		return
	}
	entries := c.scan()
	var total uint64
	for _, entry := range entries {
		total += entry.size
	}
	slices.SortFunc(entries, func(a, b scannedEntry) int { return a.used.Compare(b.used) })
	for _, entry := range entries {
		if total <= limit {
			break
		}
		_ = os.Remove(c.entryPath(entry.key))
		_ = os.Remove(filepath.Join(c.bodies, entry.body))
		total -= entry.size
	}
	c.size.Store(total)
}

// sweep removes old bodies that no entry refers to (eg: from a proxy that stopped while storing a response) & the
// leftover temp files of entries that were being written.
func (c *ResponseCache) sweep() {
	referenced := map[string]bool{}
	for _, entry := range c.scan() {
		referenced[entry.body] = true
	}
	before := time.Now().Add(-sweepAge)
	old := func(file fs.DirEntry) bool {
		info, err := file.Info()
		return err == nil && info.ModTime().Before(before)
	}
	if files, err := os.ReadDir(c.bodies); err == nil {
		for _, file := range files {
			if !referenced[file.Name()] && old(file) {
				_ = os.Remove(filepath.Join(c.bodies, file.Name()))
			}
		}
	}
	if files, err := os.ReadDir(c.entries); err == nil {
		for _, file := range files {
			if strings.HasPrefix(file.Name(), ".") && old(file) {
				_ = os.Remove(filepath.Join(c.entries, file.Name()))
			}
		}
	}
}

// CacheWriter writes a response body to the cache as it's streamed to the plugin, abandoning it if it gets too large.
// Not safe for concurrent use.
type CacheWriter struct {
	cache *ResponseCache
	file  *os.File
	size  uint64
	key   string
	entry *cacheEntry
}

// Write appends a chunk of the body. It never fails, a write that does abandons the response instead.
func (w *CacheWriter) Write(chunk []byte) (int, error) {
	if w.file == nil {
		return len(chunk), nil
	}
	w.size += uint64(len(chunk))
	if w.size > w.cache.options.MaxEntrySize {
		w.Abort()
		return len(chunk), nil
	}
	if _, err := w.file.Write(chunk); err != nil {
		w.cache.warn(err)
		w.Abort()
	}
	return len(chunk), nil
}

// Finish adds the response to the cache, once the whole body has been written.
func (w *CacheWriter) Finish() {
	if w.file == nil {
		return
	}
	file, entry := w.file, *w.entry
	w.file, w.entry = nil, nil
	entry.Size = w.size
	err := errors.Join(file.Sync(), file.Close())
	if err == nil {
		err = w.cache.commit(w.key, entry)
	}
	if err != nil {
		w.cache.warn(err)
		_ = os.Remove(filepath.Join(w.cache.bodies, entry.Body))
	}
}

// Abort gives up on the response, eg: the plugin went away before it was all sent.
func (w *CacheWriter) Abort() {
	if w.file == nil {
		return
	}
	_ = w.file.Close()
	_ = os.Remove(filepath.Join(w.cache.bodies, w.entry.Body))
	w.file, w.entry = nil, nil
}

func cacheKey(partition, url string) string {
	sum := sha256.Sum256([]byte(partition + "\x00" + url))
	return hex.EncodeToString(sum[:])
}

func explicitlyCacheable(header http.Header) bool {
	for _, value := range header.Values("Cache-Control") {
		for directive := range strings.SplitSeq(value, ",") {
			name, _, _ := strings.Cut(strings.TrimSpace(directive), "=")
			switch strings.ToLower(name) {
			case "public", "s-maxage", "max-age":
				return true
			}
		}
	}
	return false
}
