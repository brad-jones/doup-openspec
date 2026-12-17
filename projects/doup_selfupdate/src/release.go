package src

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"strings"
	"time"

	"github.com/Masterminds/semver/v3"
)

const (
	// DefaultRepo is the GitHub repo doup is released from.
	DefaultRepo = "brad-jones/doup-openspec"
	// DefaultAPIURL is GitHub's REST API.
	DefaultAPIURL = "https://api.github.com"
	// DefaultUserAgent is sent without Options.UserAgent.
	DefaultUserAgent = "doup"
)

// Options configures a Client. Every field is optional.
type Options struct {
	Repo       string       // default DefaultRepo
	APIURL     string       // default DefaultAPIURL
	Token      string       // sent only to APIURL, never with a download
	UserAgent  string       // eg "doup/0.2.0", sent with every request, default DefaultUserAgent
	HTTPClient *http.Client // default: http.DefaultTransport's clone, with a 30 second response header timeout
	Verifier   Verifier     // default: the sigstore-go verifier of the public-good instance
	GOOS       string       // default runtime.GOOS
	GOARCH     string       // default runtime.GOARCH
}

// Release is doup's latest release.
type Release struct {
	Version *semver.Version
	URL     string // its release page
	Asset   *Asset // the archive for the platform, nil when it has none
}

// Asset is a release's archive.
type Asset struct {
	Name   string
	URL    string
	Size   int64
	Digest string // eg "sha256:<hex>", "" when GitHub gives none
}

// Client finds, downloads & verifies doup's releases. It's safe for concurrent use.
type Client struct {
	opts     Options
	http     *http.Client
	verifier Verifier
}

// New creates a Client. Creating one reaches nothing: the trusted root of the default verifier is only fetched by the
// first Verify.
func New(opts Options) *Client {
	if opts.Repo == "" {
		opts.Repo = DefaultRepo
	}
	if opts.APIURL == "" {
		opts.APIURL = DefaultAPIURL
	}
	opts.APIURL = strings.TrimRight(opts.APIURL, "/")
	if opts.UserAgent == "" {
		opts.UserAgent = DefaultUserAgent
	}
	if opts.GOOS == "" {
		opts.GOOS = runtime.GOOS
	}
	if opts.GOARCH == "" {
		opts.GOARCH = runtime.GOARCH
	}
	client := opts.HTTPClient
	if client == nil {
		transport := http.DefaultTransport.(*http.Transport).Clone()
		transport.ResponseHeaderTimeout = 30 * time.Second
		client = &http.Client{Transport: transport}
	}
	verifier := opts.Verifier
	if verifier == nil {
		verifier = newSigstoreVerifier(client, opts.UserAgent)
	}
	return &Client{opts: opts, http: client, verifier: verifier}
}

// AssetName is the name of the archive for a platform, eg "doup-linux-amd64.tar.gz" or "doup-windows-amd64.zip".
func AssetName(goos, goarch string) string {
	if goos == "windows" {
		return fmt.Sprintf("doup-%s-%s.zip", goos, goarch)
	}
	return fmt.Sprintf("doup-%s-%s.tar.gz", goos, goarch)
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	HTMLURL string `json:"html_url"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
		Size               int64  `json:"size"`
		Digest             string `json:"digest"`
	} `json:"assets"`
}

// Latest finds the release GitHub marks as the latest, which is never a draft or a pre-release, & its archive for the
// platform.
func (c *Client) Latest(ctx context.Context) (*Release, error) {
	url := fmt.Sprintf("%s/repos/%s/releases/latest", c.opts.APIURL, c.opts.Repo)
	body, err := c.getAPI(ctx, url)
	if err != nil {
		return nil, err
	}
	var found githubRelease
	if err := json.Unmarshal(body, &found); err != nil {
		return nil, fmt.Errorf("failed to read the latest release from %s: %w", url, err)
	}
	version, err := semver.StrictNewVersion(strings.TrimPrefix(found.TagName, "v"))
	if err != nil {
		return nil, &InvalidVersionError{Tag: found.TagName, Err: err}
	}
	release := &Release{Version: version, URL: found.HTMLURL}
	name := AssetName(c.opts.GOOS, c.opts.GOARCH)
	for _, a := range found.Assets {
		if a.Name == name {
			release.Asset = &Asset{Name: a.Name, URL: a.BrowserDownloadURL, Size: a.Size, Digest: a.Digest}
			break
		}
	}
	return release, nil
}

// Download gets an archive, calling progress (when not nil) with the bytes read so far as they arrive, & checks it
// matches the asset's `sha256` digest when it has one. It never sends the token.
func (c *Client) Download(ctx context.Context, a *Asset, progress func(read int64)) ([]byte, error) {
	want := ""
	if a.Digest != "" {
		algorithm, hexDigest, _ := strings.Cut(a.Digest, ":")
		if !strings.EqualFold(algorithm, "sha256") || hexDigest == "" {
			return nil, &UnsupportedDigestError{Asset: a.Name, Digest: a.Digest}
		}
		want = "sha256:" + strings.ToLower(hexDigest)
	}

	resp, err := c.do(ctx, a.URL, false, "application/octet-stream")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, &ResponseError{URL: a.URL, Status: resp.StatusCode}
	}

	var buf bytes.Buffer
	if a.Size > 0 {
		buf.Grow(int(a.Size))
	}
	reader := io.Reader(resp.Body)
	if progress != nil {
		reader = &progressReader{r: resp.Body, progress: progress}
	}
	if _, err := io.Copy(&buf, reader); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("failed to download %s from %s: %w", a.Name, a.URL, err)
	}

	if want != "" {
		sum := sha256.Sum256(buf.Bytes())
		if got := "sha256:" + hex.EncodeToString(sum[:]); got != want {
			return nil, &CorruptError{Asset: a.Name, Got: got, Want: want}
		}
	}
	return buf.Bytes(), nil
}

type progressReader struct {
	r        io.Reader
	read     int64
	progress func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 {
		p.read += int64(n)
		p.progress(p.read)
	}
	return n, err
}

// getAPI gets a URL of GitHub's API, with the token, & reads its body. `403` & `429` are a RateLimitError.
func (c *Client) getAPI(ctx context.Context, url string) ([]byte, error) {
	resp, err := c.do(ctx, url, true, "application/vnd.github+json")
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusTooManyRequests:
		return nil, &RateLimitError{URL: url, Status: resp.StatusCode}
	case resp.StatusCode < 200 || resp.StatusCode > 299:
		return nil, &ResponseError{URL: url, Status: resp.StatusCode}
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("failed to read %s: %w", url, err)
	}
	return body, nil
}

// do sends a GET with the user agent, & the token only when api is true. A done ctx wins over the request's error.
func (c *Client) do(ctx context.Context, url string, api bool, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("invalid URL %q: %w", url, err)
	}
	req.Header.Set("User-Agent", c.opts.UserAgent)
	req.Header.Set("Accept", accept)
	if api {
		req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
		if c.opts.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.opts.Token)
		}
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("GET %s: %w", url, err)
	}
	return resp, nil
}
