package src

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sync"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupproxy "github.com/brad-jones/doup-openspec/projects/doup_proxy"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// ProxyAlias is the name plugins reach the proxy by, & ProxyPort its port.
const (
	ProxyAlias = "doup-proxy"
	ProxyPort  = 3128
)

// proxyState is the proxy, started on demand by the first plugin that needs it.
type proxyState struct {
	mu      sync.Mutex
	started bool
	closing bool
	// err is why the proxy failed to start, or exited, a *ProxyError returned to every later load.
	err error
	// image is the image the proxy runs.
	image   string
	gateway *doupsandbox.Gateway
	conn    *doupjsonrpc.Conn
	client  *doupproxy.ExportsClient
	caPEM   []byte
	tail    *tailBuffer
}

// proxyImage is what the proxy runs when a plugin doesn't say: the bot config's `proxy.image` as is, else the official
// image of the host's version.
func (h *Host) proxyImage() string {
	if h.bot.Proxy.Image != "" {
		return h.bot.Proxy.Image
	}
	return DefaultProxyRepository + ":" + h.opts.Version
}

// startedProxy returns the proxy, starting it as the runtime's gateway the first time, with image or else the host's
// own choice. A failure is remembered & is returned to every later call, so a broken proxy is only tried once. There is
// only ever one proxy, so a later call that asks for another image gets the proxy that is running, & a warning.
func (h *Host) startedProxy(ctx context.Context, image string) (*proxyState, error) {
	p := &h.proxy
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return nil, p.err
	}
	if p.closing {
		return nil, ErrClosed
	}
	if p.started {
		if image != "" && image != p.image {
			h.logger.Warn("the proxy is already running another image than this plugin's lock file pins",
				slog.String("component", "proxy"), slog.String("running", p.image), slog.String("pinned", image))
		}
		return p, nil
	}

	if err := os.MkdirAll(h.opts.CacheDir, 0o700); err != nil {
		p.err = &ProxyError{ExitCode: -1, Err: fmt.Errorf("making its cache dir: %w", err)}
		return nil, p.err
	}
	if image == "" {
		image = h.proxyImage()
	}
	p.tail = newTail()
	gateway, err := h.opts.Runtime.StartGateway(ctx, doupsandbox.GatewaySpec{Alias: ProxyAlias, Spec: doupsandbox.Spec{
		Image:        image,
		Command:      []string{"--cache-dir", "/cache"},
		User:         doupsandbox.OwnerOf(h.opts.CacheDir),
		Mounts:       []doupsandbox.Mount{{Source: h.opts.CacheDir, Target: "/cache"}},
		ReadOnlyRoot: true,
		Output: func(_ doupsandbox.Stream, line string) {
			p.tail.writeLine(line)
			h.logger.Debug(line, slog.String("component", "proxy"), slog.String("stream", "stderr"))
		},
	}})
	if err != nil {
		p.err = &ProxyError{ExitCode: -1, Err: fmt.Errorf("starting %s: %w", image, err)}
		return nil, p.err
	}
	conn, client, caPEM, err := h.connectProxy(ctx, stdio{gateway.Stdout(), gateway.Stdin()})
	if err != nil {
		_ = gateway.Stop(context.WithoutCancel(ctx))
		p.err = &ProxyError{ExitCode: -1, Stderr: p.tail.String(), Err: fmt.Errorf("initializing %s: %w", image, err)}
		return nil, p.err
	}
	p.gateway, p.conn, p.client, p.caPEM, p.image, p.started = gateway, conn, client, caPEM, image, true
	go h.watchProxy(gateway)
	h.logger.Debug("started the proxy", slog.String("component", "proxy"), slog.String("image", image))
	return p, nil
}

// stdio joins a process's stdout & stdin into one stream.
type stdio struct {
	io.Reader
	io.WriteCloser
}

// connectProxy drives the proxy over stream: its peer, with the host's imports, & initialize with the bot config's
// cache & rules. It returns the proxy's CA certificate.
func (h *Host) connectProxy(ctx context.Context, stream io.ReadWriteCloser,
) (*doupjsonrpc.Conn, *doupproxy.ExportsClient, []byte, error) {
	clients := make(chan *doupproxy.ExportsClient, 1)
	conn := doupproxy.NewPeer(stream, func(c *doupproxy.ExportsClient) doupproxy.Imports {
		clients <- c
		return &proxyImports{h: h}
	})
	client := <-clients
	result, err := client.Initialize(ctx, h.initializeParams())
	if err != nil {
		_ = conn.Close()
		return nil, nil, nil, err
	}
	return conn, client, []byte(result.CaCertPem), nil
}

// initializeParams are the bot config's cache limits, or none when the cache is off, & its rules.
func (h *Host) initializeParams() doupproxy.InitializeParams {
	params := doupproxy.InitializeParams{Network: doupproxy.BotNetwork{
		Allow: rules(h.bot.Network.Allow), Deny: rules(h.bot.Network.Deny),
	}}
	if maxSize, maxEntrySize, on := h.bot.Proxy.CacheLimits(); on {
		params.Cache = &doupproxy.CacheLimits{MaxSize: int64(maxSize), MaxEntrySize: int64(maxEntrySize)} //nolint:gosec
	}
	return params
}

// rules are never null, as the proxy's schemas require arrays.
func rules(list []string) doupproxy.Rules {
	if list == nil {
		return doupproxy.Rules{}
	}
	return doupproxy.Rules(list)
}

// watchProxy records why the proxy exited, unless the host stopped it, once all of its output has been delivered.
func (h *Host) watchProxy(gateway *doupsandbox.Gateway) {
	<-gateway.Finished()
	code, _ := gateway.Wait(context.Background())
	p := &h.proxy
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.closing {
		return
	}
	p.err = &ProxyError{ExitCode: code, Stderr: p.tail.String()}
	h.logger.Error("the proxy exited", slog.String("component", "proxy"), slog.Int("exit_code", code),
		slog.String("stderr", p.tail.String()))
}

// proxyGone is the proxy's error once it has exited, after a call to it failed as its connection ended.
func (h *Host) proxyGone(ctx context.Context, cause error) error {
	p := &h.proxy
	p.mu.Lock()
	gateway := p.gateway
	p.mu.Unlock()
	if gateway != nil && errors.Is(cause, doupjsonrpc.ErrClosed) {
		select {
		case <-gateway.Finished():
		case <-ctx.Done():
			return ctx.Err()
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.err != nil {
			return p.err
		}
	}
	return &ProxyError{ExitCode: -1, Err: cause}
}

// closeProxy closes the proxy's peer, which stops it (ADR-0023), then stops its container.
func (h *Host) closeProxy(ctx context.Context) error {
	p := &h.proxy
	p.mu.Lock()
	p.closing = true
	conn, gateway := p.conn, p.gateway
	p.mu.Unlock()
	if conn != nil {
		_ = conn.Close()
	}
	if gateway != nil {
		return gateway.Stop(ctx)
	}
	return nil
}

// proxyImports are the host's methods the proxy calls. Each error they return is a *doupjsonrpc.Error with a safe
// message.
type proxyImports struct{ h *Host }

func (i *proxyImports) HostLog(ctx context.Context, params doupproxy.HostLogParams) error {
	level, args := slogLevel(string(params.Level))
	for key, value := range params.Attributes {
		args = append(args, slog.Any(key, value))
	}
	args = append(args, slog.String("component", "proxy"))
	i.h.logger.Log(ctx, level, params.Message, args...)
	return nil
}

func (i *proxyImports) HostRequest(ctx context.Context, params doupproxy.HostRequestParams) error {
	r := params.Report
	plugin, _ := i.h.sessions.Load(string(r.SessionID))
	name, _ := plugin.(string)
	level := slog.LevelDebug
	if r.Decision == doupproxy.RequestReportDecisionDenied || r.Decision == doupproxy.RequestReportDecisionError {
		level = slog.LevelWarn
	}
	args := []any{
		slog.String("plugin", name), slog.String("method", r.Method), slog.String("url", r.URL),
		slog.String("decision", string(r.Decision)), slog.String("cache", string(r.Cache)),
		slog.Float64("duration_ms", r.DurationMs), slog.String("request_id", r.RequestID),
	}
	if r.Status != nil {
		args = append(args, slog.Int64("status", *r.Status))
	}
	if r.Reason != nil {
		args = append(args, slog.String("reason", *r.Reason))
	}
	i.h.logger.Log(ctx, level, "plugin request", args...)
	return nil
}

func (i *proxyImports) HostIDToken(ctx context.Context, params doupproxy.HostIDTokenParams) (string, error) {
	token, err := i.h.opts.IDToken(ctx, params.Audience)
	if err == nil && token == "" {
		err = errors.New("the ID token source gave an empty token")
	}
	if err != nil {
		msg := "could not get an ID token"
		if errors.Is(err, ErrNoIDTokenSource) {
			msg = ErrNoIDTokenSource.Error()
		}
		plugin, _ := i.h.sessions.Load(string(params.SessionID))
		name, _ := plugin.(string)
		// A caller's own source might put a token in its error, so only its type is logged.
		detail := slog.String("error_type", fmt.Sprintf("%T", err))
		if i.h.builtinIDToken || errors.Is(err, ErrNoIDTokenSource) {
			detail = slog.String("error", err.Error())
		}
		i.h.logger.Warn(msg, slog.String("plugin", name), slog.String("audience", params.Audience), detail)
		return "", &doupjsonrpc.Error{Code: doupjsonrpc.CodeInternalError, Message: msg}
	}
	return token, nil
}

// slogLevel maps a `host.log` level onto slog's. A level the interfaces don't define is info, with the level given as
// an attribute.
func slogLevel(level string) (slog.Level, []any) {
	switch level {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, []any{slog.String("level", level)}
	}
}
