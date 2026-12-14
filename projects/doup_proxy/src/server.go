package src

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/elazarl/goproxy"
)

// Server is the HTTP(S) forward proxy plugins reach the network through, built on goproxy. Every connection belongs
// to a session (see attributingListener), & every request takes its session from its connection, never from anything
// in the request.
//
// Plain HTTP requests arrive in absolute-form. HTTPS is intercepted: every `CONNECT` is answered with a certificate
// minted by the proxy's CertAuthority, so the requests within (HTTP/1 or HTTP/2) can be checked & have secrets
// swapped exactly like plain HTTP.
type Server struct {
	proxy *goproxy.ProxyHttpServer
}

// tunnel is what a `CONNECT` carries over to the requests within it.
type tunnel struct {
	session *Session
	target  Target
}

// NewServer serves requests, intercepting HTTPS with ca.
func NewServer(ca *CertAuthority) *Server {
	proxy := goproxy.NewProxyHttpServer()
	proxy.AllowHTTP2 = true
	proxy.CertStore = ca.leaves
	// Requests are reported by their session, goproxy would only add noise about clients going away.
	proxy.Logger = log.New(io.Discard, "", 0)
	proxy.NonproxyHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeResponse(w, ErrorResponse(http.StatusBadRequest,
			"expected a request in absolute-form, ie: through HTTP_PROXY"))
	})

	tlsConfig := goproxy.TLSConfigFromCA(&ca.cert)
	proxy.OnRequest().HandleConnectFunc(func(host string, ctx *goproxy.ProxyCtx) (*goproxy.ConnectAction, string) {
		reject := func(status int, reason string) (*goproxy.ConnectAction, string) {
			ctx.Resp = ErrorResponse(status, reason)
			return goproxy.RejectConnect, host
		}
		session, err := sessionFrom(ctx.Req.Context())
		if err != nil {
			return reject(http.StatusForbidden, err.Error())
		}
		hostname, portText, err := net.SplitHostPort(host)
		port, portErr := strconv.ParseUint(portText, 10, 16)
		if err != nil || portErr != nil || hostname == "" || port == 0 {
			return reject(http.StatusBadRequest, "expected host:port")
		}
		target := NewTarget(SchemeHTTPS, hostname, uint16(port))
		if reason := session.Precheck(target); reason != "" {
			return reject(http.StatusForbidden, reason)
		}
		// Carried over to every request within the tunnel, whose contexts don't derive from the connection's.
		ctx.UserData = tunnel{session: session, target: target}
		return &goproxy.ConnectAction{Action: goproxy.ConnectMitm, TLSConfig: tlsConfig}, host
	})

	proxy.OnRequest().DoFunc(func(req *http.Request, ctx *goproxy.ProxyCtx) (*http.Request, *http.Response) {
		var resp *http.Response
		if t, ok := ctx.UserData.(tunnel); ok {
			// An HTTP/1 tunnel closes when writing a response fails, an HTTP/2 stream must be aborted.
			resp = inner(t.session, t.target, req, req.ProtoMajor >= 2)
		} else if session, err := sessionFrom(req.Context()); err != nil {
			resp = ErrorResponse(http.StatusForbidden, err.Error())
		} else {
			resp = outer(session, req)
		}
		// goproxy writes responses within a tunnel with resp.Write, which only knows to leave out the body of a
		// response to a HEAD from its Request. The proxy's own responses have none.
		if resp.Request == nil {
			resp.Request = req
		}
		return req, resp
	})
	return &Server{proxy: proxy}
}

// ServeHTTP handles a request to the proxy itself: a `CONNECT`, or a plain HTTP request in absolute-form.
func (s *Server) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	s.proxy.ServeHTTP(w, req)
}

// Serve serves every connection accepted by listener, which must be an attributingListener, until ctx is done.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	server := &http.Server{
		Handler:           s,
		ReadHeaderTimeout: time.Minute,
		ErrorLog:          log.New(io.Discard, "", 0),
		BaseContext:       func(net.Listener) context.Context { return ctx },
		ConnContext:       connContext,
	}
	stop := context.AfterFunc(ctx, func() { _ = server.Close() })
	defer stop()
	err := server.Serve(listener)
	if errors.Is(err, http.ErrServerClosed) && ctx.Err() != nil {
		return nil
	}
	return err
}

// outer handles a plain HTTP request to the proxy, in absolute-form.
func outer(session *Session, req *http.Request) *http.Response {
	target, ok := TargetFromURL(req.URL)
	if !ok {
		return ErrorResponse(http.StatusBadRequest, "expected a request in absolute-form, ie: through HTTP_PROXY")
	}
	if target.Scheme != SchemeHTTP {
		return ErrorResponse(http.StatusBadRequest, "https must be tunnelled with CONNECT, ie: through HTTPS_PROXY")
	}
	return send(session, target, req, true)
}

// inner handles a request within an intercepted `CONNECT` tunnel to target.
func inner(session *Session, target Target, req *http.Request, abort bool) *http.Response {
	// goproxy also accepts plain HTTP within a tunnel.
	if req.URL.Scheme == string(SchemeHTTP) {
		target.Scheme = SchemeHTTP
	}
	if req.ProtoMajor < 2 && !strings.HasPrefix(req.RequestURI, "/") {
		return ErrorResponse(http.StatusBadRequest, "expected a request in origin-form")
	}
	// The Host header (HTTP/1) or `:authority` (HTTP/2) must be the host the tunnel was checked against.
	if host := req.Host; host != "" {
		if hostname, _, err := net.SplitHostPort(host); err == nil {
			host = hostname
		}
		if normalizeHost(host) != target.Host {
			return ErrorResponse(http.StatusMisdirectedRequest, fmt.Sprintf("%s is not %s", host, target.Host))
		}
	}
	return send(session, target, req, abort)
}

func send(session *Session, target Target, req *http.Request, abort bool) *http.Response {
	resp, err := session.Send(target, req, abort)
	if err != nil {
		var sendErr *SendError
		if errors.As(err, &sendErr) {
			return sendErr.Response()
		}
		return ErrorResponse(http.StatusBadGateway, err.Error())
	}
	return resp
}

func writeResponse(w http.ResponseWriter, resp *http.Response) {
	defer func() { _ = resp.Body.Close() }()
	for name, values := range resp.Header {
		w.Header()[name] = values
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, resp.Body)
}
