package src

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	"github.com/brad-jones/doup-openspec/projects/doup_proxy/gen/management"
)

// Options configure a Proxy. Every field is optional, most are only there for tests.
type Options struct {
	// CacheDir is where the response cache is kept, it must be set for initialize to turn the cache on.
	CacheDir string
	// Port is the port the proxy listens on, on every address, DefaultPort when 0.
	Port uint16
	// Interfaces lists the proxy's addresses, SystemInterfaces when nil. Every loopback & unspecified address is the
	// proxy's own too, whatever it lists.
	Interfaces Interfaces
	// AllowLoopbackDestinations stops counting loopback addresses as the proxy's own, unless Interfaces lists them, so
	// destinations on loopback can be reached when a session's rules allow them. Only for tests: it weakens ADR-0006's
	// safeguard 4.
	AllowLoopbackDestinations bool
	// Resolver resolves destinations, a CachingResolver of the system's when nil.
	Resolver Resolver
	// UpstreamRoots are trusted to verify destinations, the system's (or Mozilla's when it has none) when nil.
	UpstreamRoots *x509.CertPool
	// Timeouts bound each request to a destination, DefaultTimeouts when zero.
	Timeouts Timeouts
	// Stderr is where the proxy's own logs are written, besides being sent to the host, os.Stderr when nil.
	Stderr io.Writer
}

// Proxy is the doup proxy, controlled through its management interface, see Serve.
type Proxy struct {
	options  Options
	own      ownAddresses
	resolver Resolver
	upstream *Upstream
	fetch    *http.Client
	registry *registry
	host     *hostSink
	logger   *slog.Logger

	ctx    context.Context
	cancel context.CancelFunc

	mu          sync.Mutex
	serving     bool
	initialized bool
	bot         BotRules
	ca          *CertAuthority
	cache       *ResponseCache
	salt        []byte
	served      chan struct{}
}

// New makes a proxy, which does nothing until it's served & initialized.
func New(options Options) (*Proxy, error) {
	if options.Interfaces == nil {
		options.Interfaces = SystemInterfaces()
	}
	own := ownAddresses{interfaces: options.Interfaces, loopback: !options.AllowLoopbackDestinations}
	if options.Port == 0 {
		options.Port = DefaultPort
	}
	if options.Resolver == nil {
		options.Resolver = CachingResolver(SystemResolver(), DNSCacheTTL)
	}
	if options.Timeouts == (Timeouts{}) {
		options.Timeouts = DefaultTimeouts()
	}
	if options.Stderr == nil {
		options.Stderr = os.Stderr
	}
	host := &hostSink{}
	ctx, cancel := context.WithCancel(context.Background())
	return &Proxy{
		options:  options,
		own:      own,
		resolver: options.Resolver,
		upstream: NewUpstream(options.UpstreamRoots, own),
		fetch:    newFetchClient(options.Resolver, own, options.UpstreamRoots),
		registry: newRegistry(),
		host:     host,
		logger:   slog.New(newHostLogHandler(options.Stderr, host)),
		ctx:      ctx,
		cancel:   cancel,
		served:   make(chan struct{}),
	}, nil
}

// Serve serves the proxy's management interface over stream, eg: doupjsonrpc.Stdio(), until it ends. Then it stops
// the proxy: it stops accepting connections & closes every open one. It returns nil when the host closed its end.
func (p *Proxy) Serve(stream io.ReadWriteCloser) error {
	p.mu.Lock()
	if p.serving {
		p.mu.Unlock()
		return errors.New("the proxy is already being served")
	}
	p.serving = true
	p.mu.Unlock()

	conn := management.NewComponent(stream, func(imports management.Imports) management.Exports {
		p.host.set(imports)
		return &exports{proxy: p, imports: imports}
	})
	<-conn.Done()
	p.host.set(nil)
	p.stop()
	if err := conn.Err(); err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, doupjsonrpc.ErrClosed) {
		return err
	}
	return nil
}

// stop stops accepting connections & closes every open one.
func (p *Proxy) stop() {
	p.cancel()
	p.registry.closeAll()
	p.mu.Lock()
	initialized := p.initialized
	p.mu.Unlock()
	if initialized {
		<-p.served
	}
	p.upstream.CloseIdleConnections()
}

// initialize starts the proxy, see the initialize method.
func (p *Proxy) initialize(cache *CacheLimits, bot BotRules) (*CertAuthority, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.initialized {
		return nil, management.ErrAlreadyInitialized.WithData(problems("initialize was already called"))
	}
	ca, err := NewCertAuthority()
	if err != nil {
		return nil, fmt.Errorf("could not create the CA: %w", err)
	}
	var responses *ResponseCache
	var salt []byte
	if cache != nil {
		if p.options.CacheDir == "" {
			return nil, errors.New("the proxy has no cache dir")
		}
		if responses, err = OpenResponseCache(p.options.CacheDir, *cache, p.logger); err != nil {
			return nil, fmt.Errorf("could not open the cache: %w", err)
		}
		if salt, err = cacheSalt(p.options.CacheDir); err != nil {
			return nil, fmt.Errorf("could not read the cache's salt: %w", err)
		}
	}
	listener, err := net.Listen("tcp", ":"+strconv.Itoa(int(p.options.Port)))
	if err != nil {
		return nil, fmt.Errorf("could not listen on port %d: %w", p.options.Port, err)
	}
	p.initialized, p.bot, p.ca, p.cache, p.salt = true, bot, ca, responses, salt
	server := NewServer(ca)
	go func() {
		defer close(p.served)
		attributing := &attributingListener{Listener: listener, registry: p.registry}
		if err := server.Serve(p.ctx, attributing); err != nil {
			p.logger.Error("the proxy stopped serving", slog.String("error", err.Error()))
		}
	}()
	return ca, nil
}

// openSession admits a plugin, see the sessions.open method.
func (p *Proxy) openSession(config SessionConfig) (*Session, error) {
	p.mu.Lock()
	deps := sessionDeps{
		bot:      p.bot,
		own:      &p.own,
		resolver: p.resolver,
		upstream: p.upstream,
		cache:    p.cache,
		salt:     p.salt,
		fetch:    p.fetch,
		idToken:  p.idToken,
		report:   p.report,
		logger:   p.logger,
		timeouts: p.options.Timeouts,
	}
	p.mu.Unlock()
	if err := p.registry.conflict(config.ID, config.Network); err != nil {
		return nil, err
	}
	session := newSession(config, deps)
	if err := p.registry.add(session); err != nil {
		return nil, err
	}
	return session, nil
}

// idToken asks the host for an ID token for one of a session's OIDC secrets.
func (p *Proxy) idToken(ctx context.Context, sessionID, audience string) (string, error) {
	imports := p.host.get()
	if imports == nil {
		return "", errors.New("the host has gone")
	}
	return imports.HostIDToken(ctx, management.HostIDTokenParams{
		SessionID: management.SessionID(sessionID), Audience: audience,
	})
}

// report sends a request's report to the host.
func (p *Proxy) report(report Report) {
	imports := p.host.get()
	if imports == nil {
		return
	}
	out := management.RequestReport{
		SessionID:   management.SessionID(report.SessionID),
		RequestID:   report.RequestID,
		Time:        rfc3339(report.Time),
		Method:      report.Method,
		URL:         report.URL,
		Decision:    management.RequestReportDecision(report.Decision),
		Reason:      report.Reason,
		Cache:       management.RequestReportCache(report.Cache),
		DurationMs:  report.DurationMS,
		SecretsUsed: report.SecretsUsed,
	}
	if report.Status != nil {
		out.Status = ptr(int64(*report.Status))
	}
	if err := imports.HostRequest(context.Background(), management.HostRequestParams{Report: out}); err != nil {
		p.logger.Debug("could not report a request", slog.String("error", err.Error()))
	}
}

func problems(problems ...string) map[string][]string {
	return map[string][]string{"problems": problems}
}
