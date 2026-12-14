package src

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"sync"
)

// ConflictError is a session that can't be opened alongside an open one: the same ID, or an overlapping network.
type ConflictError struct {
	Reason string
}

func (e *ConflictError) Error() string {
	return e.Reason
}

// registry holds the open sessions, by ID & by network. Their networks never overlap, so every connection belongs to
// at most one. Safe for concurrent use.
type registry struct {
	mu   sync.RWMutex
	byID map[string]*Session
}

func newRegistry() *registry {
	return &registry{byID: map[string]*Session{}}
}

// checkNetwork reports why network can't be a session's: its address must be one of the proxy's interface addresses,
// with the same prefix length.
func checkNetwork(network netip.Prefix, interfaces Interfaces) error {
	prefixes, err := interfaces()
	if err != nil {
		return fmt.Errorf("could not list the proxy's addresses: %w", err)
	}
	addr := network.Addr().Unmap()
	for _, prefix := range prefixes {
		if prefix.Addr().Unmap() == addr {
			if prefix.Bits() != network.Bits() {
				return fmt.Errorf("the proxy's address %s is on %s, not %s", addr, prefix, network)
			}
			return nil
		}
	}
	return fmt.Errorf("the proxy has no address %s", addr)
}

// conflict reports why config can't be opened alongside the open sessions, nil when it can.
func (r *registry) conflict(id string, network netip.Prefix) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.conflictLocked(id, network)
}

func (r *registry) conflictLocked(id string, network netip.Prefix) error {
	if _, ok := r.byID[id]; ok {
		return &ConflictError{Reason: fmt.Sprintf("a session %q is already open", id)}
	}
	for _, open := range r.byID {
		if open.network.Overlaps(network) {
			return &ConflictError{Reason: fmt.Sprintf("the network %s overlaps session %q's %s", network, open.id,
				open.network)}
		}
	}
	return nil
}

// add opens session, failing with a *ConflictError when it conflicts with an open one.
func (r *registry) add(session *Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.conflictLocked(session.id, session.network); err != nil {
		return err
	}
	r.byID[session.id] = session
	return nil
}

// remove closes the session id, if it's open.
func (r *registry) remove(id string) {
	r.mu.Lock()
	session := r.byID[id]
	delete(r.byID, id)
	r.mu.Unlock()
	if session != nil {
		session.close()
	}
}

// lookup is the session a connection belongs to: the one whose address is local & whose network holds peer, nil for
// none.
func (r *registry) lookup(local, peer netip.Addr) *Session {
	local, peer = local.WithZone("").Unmap(), peer.WithZone("").Unmap()
	r.mu.RLock()
	defer r.mu.RUnlock()
	for _, session := range r.byID {
		if session.network.Addr().Unmap() == local && session.network.Masked().Contains(peer) {
			return session
		}
	}
	return nil
}

// closeAll closes every session.
func (r *registry) closeAll() {
	r.mu.Lock()
	sessions := r.byID
	r.byID = map[string]*Session{}
	r.mu.Unlock()
	for _, session := range sessions {
		session.close()
	}
}

// attributingListener only accepts connections that belong to a session (ADR-0006 safeguard 1): it arrived on the
// session's address, from a peer on its network. Any other is closed before it's read from.
type attributingListener struct {
	net.Listener
	registry *registry
}

func (l *attributingListener) Accept() (net.Conn, error) {
	for {
		conn, err := l.Listener.Accept()
		if err != nil {
			return nil, err
		}
		local, lok := addrOf(conn.LocalAddr())
		peer, pok := addrOf(conn.RemoteAddr())
		var session *Session
		if lok && pok {
			session = l.registry.lookup(local, peer)
		}
		if session == nil {
			_ = conn.Close()
			continue
		}
		attributed := &sessionConn{Conn: conn, session: session}
		if !session.track(attributed) {
			_ = conn.Close()
			continue
		}
		return attributed, nil
	}
}

func addrOf(addr net.Addr) (netip.Addr, bool) {
	tcp, ok := addr.(*net.TCPAddr)
	if !ok {
		return netip.Addr{}, false
	}
	return tcp.AddrPort().Addr(), true
}

// sessionConn is a connection attributed to a session, which closes it when the session closes.
type sessionConn struct {
	net.Conn
	session *Session
	once    sync.Once
	err     error
}

func (c *sessionConn) Close() error {
	c.once.Do(func() {
		c.session.untrack(c)
		c.err = c.Conn.Close()
	})
	return c.err
}

type sessionKey struct{}

// connContext puts the session of a connection in the context of every request read from it.
func connContext(ctx context.Context, conn net.Conn) context.Context {
	if attributed, ok := conn.(*sessionConn); ok {
		return context.WithValue(ctx, sessionKey{}, attributed.session)
	}
	return ctx
}

// sessionFrom is the session of the connection a request arrived on.
func sessionFrom(ctx context.Context) (*Session, error) {
	if session, ok := ctx.Value(sessionKey{}).(*Session); ok {
		return session, nil
	}
	return nil, errors.New("the connection belongs to no session")
}
