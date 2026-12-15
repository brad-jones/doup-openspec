package src

import (
	"context"
	"errors"
	"net/netip"
	"sync"
	"sync/atomic"
)

// SandboxSpec describes a sandbox.
type SandboxSpec struct {
	// Gateway is the only thing the sandbox's containers can reach, by its alias. Without one (& not Direct) the
	// sandbox is offline.
	Gateway *Gateway
	// Direct gives the sandbox a route of its own to the outside network (& the host), rather than a gateway. Its
	// containers still can't reach any other sandbox. It can't be used with Gateway.
	Direct bool
}

// Sandbox is a network of its own, with no route anywhere (the host & other sandboxes included) but its gateway, or
// the outside network when it's direct. Containers are started or run in it. It's safe for concurrent use.
type Sandbox struct {
	rt      *Runtime
	network network
	gateway *Gateway
	prefix  netip.Prefix

	// life is held for reading while a container is being created in the sandbox, & taken for writing by Close.
	life   sync.RWMutex
	closed atomic.Bool

	mu        sync.Mutex
	processes map[*Process]struct{}

	closeOnce sync.Once
	closeErr  error
}

// GatewayNetwork is the gateway's address on the sandbox's network, with the network's prefix, eg: 172.18.0.2/16.
// It's false for an offline or direct sandbox. Every container in the sandbox has an address inside the prefix, & no
// other open sandbox's prefix overlaps it.
func (s *Sandbox) GatewayNetwork() (netip.Prefix, bool) {
	return s.prefix, s.prefix.IsValid()
}

func (s *Sandbox) checkOpen() error {
	if s.closed.Load() {
		return ErrClosed
	}
	return s.rt.checkOpen()
}

// enter is called before creating a container in the sandbox, which Close then waits for.
func (s *Sandbox) enter() (func(), error) {
	leave, err := s.rt.enter()
	if err != nil {
		return nil, err
	}
	s.life.RLock()
	if s.closed.Load() {
		s.life.RUnlock()
		leave()
		return nil, ErrClosed
	}
	return func() {
		s.life.RUnlock()
		leave()
	}, nil
}

// track remembers a process until it's removed, so Close can kill it.
func (s *Sandbox) track(p *Process) {
	s.mu.Lock()
	s.processes[p] = struct{}{}
	s.mu.Unlock()
	p.onRemoved(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		delete(s.processes, p)
	})
}

// prepare checks a spec & pulls its image, before anything is created.
func (s *Sandbox) prepare(ctx context.Context, spec *Spec) (Spec, error) {
	normalized, err := spec.normalized()
	if err != nil {
		return normalized, err
	}
	if err := s.checkOpen(); err != nil {
		return normalized, err
	}
	return normalized, s.rt.ensureImage(ctx, normalized.Image)
}

// Start starts a long running process in the sandbox, eg: a plugin, & returns once it's running. Its stdin & stdout
// are attached, its stderr goes line by line to spec.Output. ctx only bounds starting it.
func (s *Sandbox) Start(ctx context.Context, spec Spec) (process *Process, err error) {
	ctx, _, end := s.rt.startSpan(ctx, "start", attrImage.String(spec.Image))
	defer end(&err)
	normalized, err := s.prepare(ctx, &spec)
	if err != nil {
		return nil, err
	}
	leave, err := s.enter()
	if err != nil {
		return nil, err
	}
	defer leave()
	process, err = s.rt.startProcess(ctx, &normalized, placement{role: roleProcess, network: s.network, stdin: true})
	if err != nil {
		return nil, err
	}
	s.track(process)
	return process, nil
}

// exited reports whether p has exited.
func exited(p *Process) bool {
	select {
	case <-p.Done():
		return true
	default:
		return false
	}
}

// Close removes the sandbox: its containers are killed (their calls fail), the gateway leaves it (& keeps running)
// & its network is removed. It's safe to call more than once.
func (s *Sandbox) Close(ctx context.Context) error {
	s.closeOnce.Do(func() {
		s.closed.Store(true)
		s.life.Lock()
		//nolint:staticcheck // An empty critical section: it waits for whatever is being created.
		s.life.Unlock()

		var err error
		ctx, _, end := s.rt.startSpan(ctx, "close")
		defer func() { end(&err) }()

		s.mu.Lock()
		processes := make([]*Process, 0, len(s.processes))
		for p := range s.processes {
			processes = append(processes, p)
		}
		s.mu.Unlock()

		var wg sync.WaitGroup
		errs := make([]error, len(processes))
		for i, p := range processes {
			wg.Go(func() { errs[i] = p.kill(ctx, ErrClosed) })
		}
		wg.Wait()
		if s.gateway != nil {
			leaveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
			// A gateway that has exited has nothing left to detach, whatever the strategy says, eg: Docker refusing to
			// disconnect a container being removed.
			if err := s.rt.strategy.leave(leaveCtx, s.gateway.c, s.network); err != nil && !exited(s.gateway.Process) {
				s.rt.warn(ctx, "failed to detach the gateway from a sandbox", "network", s.network.name(), "error", err)
				errs = append(errs, err)
			}
			cancel()
		}
		errs = append(errs, s.rt.removeNetwork(ctx, s.network))
		s.rt.forgetSandbox(s)
		err = errors.Join(errs...)
		s.closeErr = err
	})
	return s.closeErr
}
