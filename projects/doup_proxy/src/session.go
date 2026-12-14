package src

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The decisions & cache outcomes of a Report.
const (
	DecisionAllowed = "allowed"
	DecisionDenied  = "denied"
	DecisionError   = "error"

	CacheHit         = "hit"
	CacheRevalidated = "revalidated"
	CacheMiss        = "miss"
	CacheBypass      = "bypass"
)

// Report is what happened to one of a plugin's requests. It never holds a secret's value: its URL is the one the
// plugin sent, holding placeholders.
type Report struct {
	SessionID   string
	RequestID   string
	Time        time.Time
	Method      string
	URL         string
	Status      *int
	Decision    string
	Reason      *string
	Cache       string
	DurationMS  float64
	SecretsUsed []string
}

// SessionConfig is a session as the host opens it, already validated.
type SessionConfig struct {
	ID string
	// Network is the proxy's own address on the plugin's network & the network's prefix, eg: `172.18.0.2/16`.
	Network netip.Prefix
	Allow   []Rule
	Deny    []Rule
	// Cache is whether the session may use the response cache.
	Cache   bool
	Secrets []SecretConfig
}

// SecretConfig is one of a session's secrets: either Value, or OIDC to mint it on first use.
type SecretConfig struct {
	Name  string
	Hosts []Rule
	Value SecretValue
	OIDC  *OIDCCredential
}

// sessionDeps is what every session of a proxy shares.
type sessionDeps struct {
	bot      BotRules
	own      *ownAddresses
	resolver Resolver
	upstream *Upstream
	// cache is nil when the cache is off.
	cache *ResponseCache
	// salt is the cache's salt, for cacheIdentity.
	salt []byte
	// fetch sends the proxy's own requests, eg: OIDC exchanges.
	fetch *http.Client
	// idToken asks the host for an OIDC ID token for a session.
	idToken  func(ctx context.Context, sessionID, audience string) (string, error)
	report   func(Report)
	logger   *slog.Logger
	timeouts Timeouts
}

// Session is one plugin's view of the network: where it may go, its secrets & whether it may use the cache. Every
// request a connection of the session makes goes through Send. Safe for concurrent use.
type Session struct {
	id       string
	network  netip.Prefix
	policy   *Policy
	secrets  []*secret
	cache    *ResponseCache
	resolver Resolver
	upstream *Upstream
	report   func(Report)
	logger   *slog.Logger
	timeouts Timeouts

	// ctx is cancelled when the session is closed, which cancels its requests.
	ctx    context.Context
	cancel context.CancelFunc

	mu     sync.Mutex
	conns  map[net.Conn]struct{}
	closed bool
}

// newSession opens a session, minting a placeholder for each of its secrets. With the cache on, each secret's cache
// identity is computed now, as it is slow on purpose.
func newSession(config SessionConfig, deps sessionDeps) *Session {
	ctx, cancel := context.WithCancel(context.Background())
	session := &Session{
		id:       config.ID,
		network:  config.Network,
		resolver: deps.resolver,
		upstream: deps.upstream,
		report:   deps.report,
		logger:   deps.logger,
		timeouts: deps.timeouts,
		ctx:      ctx,
		cancel:   cancel,
		conns:    map[net.Conn]struct{}{},
	}
	if config.Cache {
		session.cache = deps.cache
	}
	var trusted []Rule
	for _, s := range config.Secrets {
		secret := &secret{name: s.Name, hosts: s.Hosts, value: s.Value}
		credential := "value:" + s.Value.Reveal()
		if s.OIDC != nil {
			secret.placeholder = mintPlaceholder(minPlaceholderLength)
			idTokens := func(ctx context.Context, audience string) (string, error) {
				return deps.idToken(ctx, config.ID, audience)
			}
			secret.oidc = NewOIDCToken(*s.OIDC, idTokens, deps.fetch)
			canonical, _ := s.OIDC.MarshalJSON()
			credential = "oidc:" + string(canonical)
		} else {
			secret.placeholder = mintPlaceholder(placeholderLength(s.Value.Reveal()))
		}
		if session.cache != nil {
			secret.identity = cacheIdentity(deps.salt, credential)
		}
		session.secrets = append(session.secrets, secret)
		trusted = append(trusted, s.Hosts...)
	}
	session.policy = NewPolicy(deps.bot, config.Allow, config.Deny, deps.own).Trusting(trusted...)
	return session
}

// ID identifies the session.
func (s *Session) ID() string {
	return s.id
}

// Placeholders are the placeholders of the session's secrets, by name.
func (s *Session) Placeholders() map[string]string {
	placeholders := make(map[string]string, len(s.secrets))
	for _, secret := range s.secrets {
		placeholders[secret.name] = secret.placeholder
	}
	return placeholders
}

// String names the session & its secrets, never their values or placeholders.
func (s *Session) String() string {
	names := make([]string, len(s.secrets))
	for i, secret := range s.secrets {
		names[i] = secret.name
	}
	return fmt.Sprintf("Session{ID: %q, Network: %s, Secrets: %q}", s.id, s.network, names)
}

// track adds a connection to the session, false when the session is closed.
func (s *Session) track(conn net.Conn) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return false
	}
	s.conns[conn] = struct{}{}
	return true
}

func (s *Session) untrack(conn net.Conn) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.conns, conn)
}

// close closes every connection of the session & cancels its requests.
func (s *Session) close() {
	s.mu.Lock()
	s.closed = true
	conns := s.conns
	s.conns = map[net.Conn]struct{}{}
	s.mu.Unlock()
	s.cancel()
	for conn := range conns {
		_ = conn.Close()
	}
}

// Precheck checks what can be checked before resolving target's host, see Policy.Precheck, returning why it's denied.
// A denial is reported, as a CONNECT.
func (s *Session) Precheck(target Target) string {
	reason := s.policy.Precheck(target.Host, target.Port)
	if reason == "" {
		return ""
	}
	report := s.newReport(http.MethodConnect, target.URL(""))
	report.Decision = DecisionDenied
	report.Status = ptr(http.StatusForbidden)
	report.Reason = &reason
	s.report(report)
	return reason
}

// exchange is one request going through Send.
type exchange struct {
	session *Session
	started time.Time
	report  Report
	mu      sync.Mutex
	used    map[*secret]bool
}

func (e *exchange) use(secret *secret) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.used[secret] = true
}

// finish reports the exchange, once, with err the reason it failed, if it did.
func (e *exchange) finish(err error) {
	report := e.report
	report.DurationMS = math.Round(float64(time.Since(e.started).Microseconds())) / 1000
	e.mu.Lock()
	for _, secret := range e.session.secrets {
		if e.used[secret] {
			report.SecretsUsed = append(report.SecretsUsed, secret.name)
		}
	}
	e.mu.Unlock()
	var sendErr *SendError
	switch {
	case err == nil:
	case errors.As(err, &sendErr) && sendErr.Denied:
		report.Decision = DecisionDenied
		report.Status = ptr(sendErr.Status)
		report.Reason = &sendErr.Reason
	default:
		report.Decision = DecisionError
		report.Reason = ptr(err.Error())
		if errors.As(err, &sendErr) && report.Status == nil {
			report.Status = ptr(sendErr.Status)
		}
	}
	e.session.report(report)
}

// Send sends req to target, if the session allows it, & reports it once it's done. Only the path & query of req's URL
// are used, so it may be in origin or absolute form. Placeholders in its headers, URL & body are swapped for their
// secrets, & secrets in the response back for their placeholders. req's context bounds the whole exchange, body
// included, as does the session: closing it cancels its requests.
//
// When abort, a failure while reading the response's body panics with http.ErrAbortHandler, so an http.Server (or an
// HTTP/2 server) aborts the response rather than ending it as if it were complete.
//
// The error is a *SendError when the request is denied or there's no response, see SendError.Response.
func (s *Session) Send(target Target, req *http.Request, abort bool) (*http.Response, error) {
	ctx, cancel := context.WithCancel(req.Context())
	stop := context.AfterFunc(s.ctx, cancel)
	req = req.WithContext(ctx)
	ex := &exchange{
		session: s,
		started: time.Now(),
		report:  s.newReport(req.Method, target.URL(req.URL.RequestURI())),
		used:    map[*secret]bool{},
	}
	resp, err := s.forward(target, req, ex)
	if err != nil {
		stop()
		cancel()
		ex.finish(err)
		return nil, err
	}
	ex.report.Status = ptr(resp.StatusCode)
	resp.Body = &reportingBody{body: resp.Body, abort: abort, done: func(err error) {
		stop()
		cancel()
		ex.finish(err)
	}}
	return resp, nil
}

func (s *Session) forward(target Target, req *http.Request, ex *exchange) (*http.Response, error) {
	ctx := req.Context()
	if req.Header.Get("Upgrade") != "" {
		return nil, denied(http.StatusNotImplemented, "upgrading connections is not supported")
	}
	// Only one Host may reach the upstream & it must be the one the request was checked against.
	if len(req.Header.Values("Host")) > 1 {
		return nil, denied(http.StatusBadRequest, "more than one Host header")
	}

	dest, err := s.policy.Resolve(ctx, target.Host, target.Port, s.resolver)
	if err != nil {
		return nil, denied(http.StatusForbidden, err.Error())
	}

	header := endToEnd(req.Header)
	header.Del("Host")
	used := usedSecrets(header, req.URL, s.secrets)
	if reason := checkHosts(used, dest); reason != "" {
		return nil, denied(http.StatusForbidden, reason)
	}
	// Over plain HTTP anyone on the way could read the secret, which only stays within a private network.
	plainPublic := target.Scheme == SchemeHTTP && !IsNonPublicIP(dest.IP)
	if len(used) > 0 && plainPublic {
		return nil, denied(http.StatusForbidden, "secrets are only sent to "+target.Authority()+" over https")
	}
	replacements := make([]replacement, len(used))
	for i, secret := range used {
		ex.use(secret)
		value, err := secret.resolve(ctx)
		if err != nil {
			return nil, failed(fmt.Sprintf("could not mint secret %s: %v", secret.name, err), err)
		}
		replacements[i] = replacement{from: secret.placeholder, to: value.Reveal()}
	}
	upstreamHeader := header.Clone()
	if err := injectSecrets(upstreamHeader, replacements); err != nil {
		return nil, failed(err.Error(), err)
	}
	requestURI := injectURL(req.URL, replacements)

	// The secrets that may be sent to dest: their placeholders are swapped in the request's body, & their values
	// scrubbed from the response.
	var hostSecrets []*secret
	for _, secret := range s.secrets {
		if secret.allowedTo(dest) {
			hostSecrets = append(hostSecrets, secret)
		}
	}
	if len(hostSecrets) > 0 && upstreamHeader.Get("Accept-Encoding") != "" {
		upstreamHeader.Set("Accept-Encoding", acceptEncoding)
	}

	hasBody := req.Body != nil && req.Body != http.NoBody && req.ContentLength != 0
	body, contentLength := req.Body, req.ContentLength
	if !hasBody {
		body, contentLength = http.NoBody, 0
	} else if len(hostSecrets) > 0 && !plainPublic {
		body, contentLength = s.injectBody(ctx, body, contentLength, upstreamHeader, hostSecrets, ex)
	}

	// What the plugin asked for, for when a revalidation's answer can't be used, see below.
	pluginHeader := upstreamHeader.Clone()

	var view *http.Request
	var partition string
	var stale *StaleResponse
	if s.cache != nil && req.Method == http.MethodGet && !hasBody && !mixedCredentials(header, used) {
		view, partition, err = s.cacheView(target, req.URL, header, used)
		if err != nil {
			return nil, failed("invalid URL: "+err.Error(), err)
		}
		ex.report.Cache = CacheMiss
		fresh, found := s.cache.Lookup(view, partition)
		if fresh != nil {
			ex.report.Cache = CacheHit
			return cachedResponse(fresh, req), nil
		}
		if found != nil {
			upstreamHeader.Del("If-None-Match")
			upstreamHeader.Del("If-Modified-Since")
			for name, values := range found.Conditional {
				upstreamHeader[name] = values
			}
			stale = found
		}
	}

	resp, err := s.send(ctx, target, dest.IP, req.Method, requestURI, upstreamHeader, body, contentLength)
	if err != nil {
		return nil, err
	}
	if stale != nil && resp.StatusCode == http.StatusNotModified {
		_ = resp.Body.Close()
		if cached := s.cache.Revalidated(stale, view, resp.StatusCode, resp.Header); cached != nil {
			ex.report.Cache = CacheRevalidated
			return cachedResponse(cached, req), nil
		}
		// The 304 answers the cache's validators, not the plugin's request, & the cached response is gone or can't be
		// used (the cache forgot it), so ask again as the plugin did. Only GETs without a body are cached, so there's
		// no body to resend.
		resp, err = s.send(ctx, target, dest.IP, req.Method, requestURI, pluginHeader, http.NoBody, 0)
		if err != nil {
			return nil, err
		}
	}

	scrubbed, err := s.scrubResponse(resp, hostSecrets)
	if err != nil {
		_ = resp.Body.Close()
		return nil, failed(err.Error(), err)
	}

	if view != nil {
		if writer := s.cache.Store(view, partition, resp.StatusCode, resp.Header); writer != nil {
			resp.Body = &teeBody{body: resp.Body, writer: writer, length: resp.ContentLength, scrubbed: scrubbed}
		}
	}
	return resp, nil
}

// injectBody swaps the placeholders of secrets in a request's body as written, decoding & re-encoding it when it's
// compressed. Its Content-Length is only kept when every secret's placeholder is as long as its value. Encoded forms
// of placeholders, eg: base64, aren't swapped in bodies (design D8).
func (s *Session) injectBody(
	ctx context.Context, body io.ReadCloser, contentLength int64, header http.Header, secrets []*secret, ex *exchange,
) (io.ReadCloser, int64) {
	encoding, err := contentEncoding(header.Values("Content-Encoding"))
	if err != nil {
		// A body the proxy can't decode is sent as is, any placeholder in it reaching the destination as is.
		return body, contentLength
	}
	pairs := make([]streamPair, len(secrets))
	sameLength := encoding == ""
	for i, secret := range secrets {
		pairs[i] = streamPair{
			from: []byte(secret.placeholder),
			to: func() ([]byte, error) {
				value, err := secret.resolve(ctx)
				if err != nil {
					return nil, fmt.Errorf("could not mint secret %s: %w", secret.name, err)
				}
				return []byte(value.Reveal()), nil
			},
			matched: func() { ex.use(secret) },
		}
		sameLength = sameLength && secret.oidc == nil && len(secret.value) == len(secret.placeholder)
	}
	if !sameLength {
		header.Del("Content-Length")
		contentLength = -1
	}
	if encoding != "" {
		return reencode(body, encoding, func(decoded io.Reader) io.Reader {
			return newStreamReplacer(decoded, pairs)
		}), contentLength
	}
	return &readCloser{Reader: newStreamReplacer(body, pairs), close: body.Close}, contentLength
}

// scrubResponse swaps the known values of secrets back for their placeholders in a response from their hosts, in its
// headers & its body, which is decoded & sent on without Content-Encoding or Content-Length. Returns how many values
// it has scrubbed so far, which is only final once the body has been read.
func (s *Session) scrubResponse(resp *http.Response, secrets []*secret) (func() int, error) {
	if len(secrets) == 0 {
		return func() int { return 0 }, nil
	}
	var reals []replacement
	for _, secret := range secrets {
		for _, value := range secret.known() {
			reals = append(reals, replacement{from: value.Reveal(), to: secret.placeholder})
		}
	}
	inHeaders := scrubHeader(resp.Header, reals)
	encoding, err := contentEncoding(resp.Header.Values("Content-Encoding"))
	if err != nil {
		return nil, err
	}
	scrub := newScrubber(decode(resp.Body, encoding), reals)
	resp.Body = &readCloser{Reader: scrub, close: resp.Body.Close}
	resp.Header.Del("Content-Encoding")
	resp.Header.Del("Content-Length")
	resp.ContentLength = -1
	resp.Uncompressed = encoding != ""
	return func() int { return inHeaders + scrub.Count() }, nil
}

// cacheView is the request as the cache sees it (design D14): every placeholder in its URL & headers replaced by
// `doup-secret-<identity>` of its secret, so sessions holding the same secret match & no placeholder or value is ever
// written. partition is the sorted identities of the secrets the request carries, empty for none.
func (s *Session) cacheView(target Target, u *url.URL, header http.Header, used []*secret) (
	*http.Request, string, error,
) {
	replacements := make([]replacement, len(used))
	var identities []string
	for i, secret := range used {
		token := "doup-secret-" + secret.identity
		replacements[i] = replacement{from: secret.placeholder, to: token}
		identities = append(identities, secret.identity)
	}
	viewURL, err := url.Parse(target.URL(injectURL(u, replacements)))
	if err != nil {
		return nil, "", err
	}
	viewHeader := header.Clone()
	if err := injectSecrets(viewHeader, replacements); err != nil {
		return nil, "", err
	}
	slices.Sort(identities)
	identities = slices.Compact(identities)
	return &http.Request{Method: http.MethodGet, URL: viewURL, Header: viewHeader}, strings.Join(identities, ","), nil
}

// mixedCredentials reports whether a request carrying secrets also carries a credential of the plugin's own, ie: an
// Authorization or Cookie header holding no placeholder. Its response depends on a credential the cache's partition
// doesn't cover.
func mixedCredentials(header http.Header, used []*secret) bool {
	if len(used) == 0 {
		return false
	}
	for _, name := range []string{"Authorization", "Cookie"} {
		for _, value := range header.Values(name) {
			runs := encodedRuns(value)
			if !slices.ContainsFunc(used, func(secret *secret) bool {
				return hasPlaceholder(value, runs, secret.placeholder)
			}) {
				return true
			}
		}
	}
	return false
}

// send sends a request upstream, returning a response with only end to end headers.
func (s *Session) send(
	ctx context.Context, target Target, ip netip.Addr, method, requestURI string, header http.Header,
	body io.ReadCloser, contentLength int64,
) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, target.URL(requestURI), body)
	if err != nil {
		return nil, failed("invalid request: "+err.Error(), err)
	}
	req.Header = header
	req.Host = target.Authority()
	req.ContentLength = contentLength
	if body == http.NoBody {
		req.ContentLength = 0
	}
	resp, err := s.upstream.Send(req, ip, s.timeouts)
	if err != nil {
		var own *ownAddressError
		if errors.As(err, &own) {
			return nil, denied(http.StatusForbidden, target.Authority()+" ("+own.ip.String()+") is one of the proxy's "+
				"own addresses")
		}
		return nil, failed(err.Error(), err)
	}
	resp.Header = endToEnd(resp.Header)
	return resp, nil
}

func (s *Session) newReport(method, url string) Report {
	return Report{
		SessionID:   s.id,
		RequestID:   randomHex(8),
		Time:        time.Now(),
		Method:      method,
		URL:         url,
		Decision:    DecisionAllowed,
		Cache:       CacheBypass,
		SecretsUsed: []string{},
	}
}

func cachedResponse(cached *CachedResponse, req *http.Request) *http.Response {
	length := int64(-1)
	if info, err := cached.Body.Stat(); err == nil {
		length = info.Size()
	}
	header := cached.Header
	if length >= 0 {
		header.Set("Content-Length", strconv.FormatInt(length, 10))
	}
	return &http.Response{
		Status:        strconv.Itoa(cached.Status) + " " + http.StatusText(cached.Status),
		StatusCode:    cached.Status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        header,
		Body:          cached.Body,
		ContentLength: length,
		Request:       req,
	}
}

// reportingBody reports its exchange once the body has been read to its end, has failed or is closed.
type reportingBody struct {
	body  io.ReadCloser
	abort bool
	done  func(error)
	once  sync.Once
}

func (b *reportingBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	switch {
	case err == io.EOF:
		b.once.Do(func() { b.done(nil) })
	case err != nil:
		b.once.Do(func() { b.done(cmpErr(err)) })
		if b.abort {
			_ = b.body.Close()
			panic(http.ErrAbortHandler)
		}
	}
	return n, err
}

func (b *reportingBody) Close() error {
	err := b.body.Close()
	b.once.Do(func() { b.done(nil) })
	return err
}

// cmpErr names a failure reading a response, for the report.
func cmpErr(err error) error {
	return fmt.Errorf("the response failed: %w", cmp.Or(err, io.ErrUnexpectedEOF))
}

// teeBody passes a body through, writing it to the cache on the way. It's stored once it's been read to its end, or
// to its Content-Length (as a reader may stop there), unless the proxy scrubbed a secret from it. It's abandoned if
// it's closed before that or fails.
type teeBody struct {
	body     io.ReadCloser
	length   int64
	scrubbed func() int
	mu       sync.Mutex
	writer   *CacheWriter
	read     int64
}

func (b *teeBody) Read(p []byte) (int, error) {
	n, err := b.body.Read(p)
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.writer == nil {
		return n, err
	}
	_, _ = b.writer.Write(p[:n])
	b.read += int64(n)
	switch {
	case err == io.EOF || (err == nil && b.length >= 0 && b.read == b.length):
		if b.scrubbed() == 0 {
			b.writer.Finish()
		} else {
			b.writer.Abort()
		}
		b.writer = nil
	case err != nil:
		b.writer.Abort()
		b.writer = nil
	}
	return n, err
}

func (b *teeBody) Close() error {
	b.mu.Lock()
	if b.writer != nil {
		b.writer.Abort()
		b.writer = nil
	}
	b.mu.Unlock()
	return b.body.Close()
}
