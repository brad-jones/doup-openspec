package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// defaultStopGrace is how long a process has to exit once its stdin is closed, before it's killed.
	defaultStopGrace = 5 * time.Second
	// removeTimeout bounds removing a container or network, which happens even once the caller's context is done.
	removeTimeout = 30 * time.Second
)

// Runtime runs every container doup needs, with one strategy. Make one per doup run & Close it once done. It's safe
// for concurrent use, as is everything it returns.
type Runtime struct {
	strategy  strategy
	logger    *slog.Logger
	stopGrace time.Duration

	// life is held for reading while something is being created, & taken for writing by Close, so Close never misses
	// what's being created.
	life   sync.RWMutex
	closed atomic.Bool

	mu              sync.Mutex
	gateway         *Gateway
	gatewayStarting bool
	sandboxes       map[*Sandbox]struct{}

	closeOnce sync.Once
	closeErr  error
}

// newRuntime wraps a strategy, which it then owns.
func newRuntime(s strategy, logger *slog.Logger) *Runtime {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	return &Runtime{strategy: s, logger: logger, stopGrace: defaultStopGrace, sandboxes: map[*Sandbox]struct{}{}}
}

// Session identifies everything this runtime created, eg: the Docker strategy's `dev.doup.session` label.
func (r *Runtime) Session() string {
	return r.strategy.session()
}

// WaitCleanup waits for the strategy's crash safety net (the Docker strategy's reaper) to be ready, returning why it
// isn't. Nothing needs to wait for it, but those that care can. It's nil for a strategy without one, or when it's
// disabled.
func (r *Runtime) WaitCleanup(ctx context.Context) error {
	if err := r.checkOpen(); err != nil {
		return err
	}
	return r.strategy.waitCleanup(ctx)
}

// Prune removes what earlier runs, now gone, left behind, eg: after a crash. See the strategy for what counts.
func (r *Runtime) Prune(ctx context.Context) (PruneReport, error) {
	if err := r.checkOpen(); err != nil {
		return PruneReport{}, err
	}
	return r.strategy.prune(ctx)
}

// Close stops & removes every sandbox, container & the gateway this runtime created that's still around, then
// releases the strategy. Everything fails with ErrClosed afterwards. It's safe to call more than once.
func (r *Runtime) Close(ctx context.Context) error {
	r.closeOnce.Do(func() {
		r.closed.Store(true)
		r.life.Lock()
		//nolint:staticcheck // An empty critical section: it waits for whatever is being created.
		r.life.Unlock()

		r.mu.Lock()
		sandboxes := make([]*Sandbox, 0, len(r.sandboxes))
		for s := range r.sandboxes {
			sandboxes = append(sandboxes, s)
		}
		gateway := r.gateway
		r.mu.Unlock()

		var errs []error
		for _, s := range sandboxes {
			errs = append(errs, s.Close(ctx))
		}
		if gateway != nil {
			errs = append(errs, gateway.Stop(ctx))
		}
		errs = append(errs, r.strategy.close(ctx))
		r.closeErr = errors.Join(errs...)
	})
	return r.closeErr
}

func (r *Runtime) checkOpen() error {
	if r.closed.Load() {
		return ErrClosed
	}
	return nil
}

// enter is called before creating something, which Close then waits for. Call the returned func once it's created
// (& tracked).
func (r *Runtime) enter() (func(), error) {
	r.life.RLock()
	if r.closed.Load() {
		r.life.RUnlock()
		return nil, ErrClosed
	}
	return r.life.RUnlock, nil
}

// ensureImage pulls image unless the strategy already has it. A local image ID is never pulled, as no registry has
// it: one the strategy doesn't have fails.
func (r *Runtime) ensureImage(ctx context.Context, image string) (err error) {
	ctx, _, end := r.startSpan(ctx, "pull", attrImage.String(image))
	defer end(&err)
	if !IsLocalImageID(image) {
		return r.strategy.ensureImage(ctx, image)
	}
	_, ok, err := r.strategy.localImage(ctx, image)
	if err != nil {
		return &ImagePullError{Image: image, Err: &inspectError{err}}
	}
	if !ok {
		return &ImagePullError{Image: image, Err: errLocalImageMissing}
	}
	return nil
}

// errLocalImageMissing is why a local image ID the runtime no longer has can't be run.
var errLocalImageMissing = errors.New("the runtime doesn't have this local image, which is never pulled")

// localImageID is an image's local identity, as LocalImage gives it.
var localImageID = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// IsLocalImageID is whether image is a local image ID (`sha256:` & 64 hex chars), as LocalImage gives, rather than a
// reference to an image in a registry.
func IsLocalImageID(image string) bool {
	return localImageID.MatchString(image)
}

// LocalImage is the local identity of the image the runtime has for ref, eg: `ghcr.io/acme/plugin:dev`: a content
// digest (`sha256:` & 64 hex chars) naming exactly that image, which a Spec's Image may be given as. ok is false when
// the runtime doesn't have it. It never pulls.
func (r *Runtime) LocalImage(ctx context.Context, ref string) (id string, ok bool, err error) {
	ctx, _, end := r.startSpan(ctx, "image.local", attrImage.String(ref))
	defer end(&err)
	if err := r.checkOpen(); err != nil {
		return "", false, err
	}
	if strings.TrimSpace(ref) == "" {
		return "", false, &InvalidSpecError{Reason: "an image must be given"}
	}
	return r.strategy.localImage(ctx, ref)
}

// ImageLabels are the labels of image, given as a reference or a local identity, eg: `dev.doup.notes.github`. The
// image is pulled first when the runtime doesn't have it, as a container's image would be, sharing that pull. A local
// identity is never pulled. An image without labels has none, not an error.
func (r *Runtime) ImageLabels(ctx context.Context, image string) (labels map[string]string, err error) {
	if err := r.checkOpen(); err != nil {
		return nil, err
	}
	if strings.TrimSpace(image) == "" {
		return nil, &InvalidSpecError{Reason: "an image must be given"}
	}
	if err := r.ensureImage(ctx, image); err != nil {
		return nil, err
	}
	ctx, _, end := r.startSpan(ctx, "image.labels", attrImage.String(image))
	defer end(&err)
	if labels, err = r.strategy.imageLabels(ctx, image); err != nil {
		return nil, &ImagePullError{Image: image, Err: &inspectError{err}}
	}
	if labels == nil {
		labels = map[string]string{}
	}
	return labels, nil
}

// warn logs a cleanup failure that doesn't fail the call.
func (r *Runtime) warn(ctx context.Context, msg string, args ...any) {
	r.logger.WarnContext(ctx, msg, args...)
}

// gatewayAlias is a name a gateway can be reached by: a DNS label.
var gatewayAlias = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

// StartGateway starts the runtime's gateway: the only container with a route to the outside network, & the only one
// sandboxes created with it can reach. Its stdin & stdout are attached. A runtime has at most one.
func (r *Runtime) StartGateway(ctx context.Context, spec GatewaySpec) (gateway *Gateway, err error) {
	ctx, _, end := r.startSpan(ctx, "gateway.start", attrImage.String(spec.Spec.Image))
	defer end(&err)
	if err := r.checkOpen(); err != nil {
		return nil, err
	}
	if !gatewayAlias.MatchString(spec.Alias) {
		return nil, &InvalidSpecError{Reason: fmt.Sprintf("the gateway's alias %q is not a DNS label", spec.Alias)}
	}
	normalized, err := spec.Spec.normalized()
	if err != nil {
		return nil, err
	}

	r.mu.Lock()
	if r.gateway != nil || r.gatewayStarting {
		r.mu.Unlock()
		return nil, ErrGatewayStarted
	}
	r.gatewayStarting = true
	r.mu.Unlock()
	defer func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.gatewayStarting = false
		if err == nil {
			r.gateway = gateway
		}
	}()

	if err := r.ensureImage(ctx, normalized.Image); err != nil {
		return nil, err
	}
	leave, err := r.enter()
	if err != nil {
		return nil, err
	}
	defer leave()
	process, err := r.startProcess(ctx, &normalized, placement{role: roleGateway, stdin: true})
	if err != nil {
		return nil, err
	}
	return &Gateway{Process: process, alias: spec.Alias}, nil
}

// NewSandbox creates a sandbox: a network of its own, with no route anywhere but the gateway it's created with,
// nowhere at all when it has none, or out on its own when it's direct. Close it once done.
func (r *Runtime) NewSandbox(ctx context.Context, spec SandboxSpec) (sandbox *Sandbox, err error) {
	ctx, _, end := r.startSpan(ctx, "create")
	defer end(&err)
	if spec.Direct && spec.Gateway != nil {
		return nil, &InvalidSpecError{Reason: "a direct sandbox can't have a gateway"}
	}
	leave, err := r.enter()
	if err != nil {
		return nil, err
	}
	defer leave()
	gateway := spec.Gateway
	if gateway != nil {
		if gateway.rt != r {
			return nil, &InvalidSpecError{Reason: "the gateway belongs to another runtime"}
		}
		select {
		case <-gateway.Done():
			return nil, errors.New("doupsandbox: the gateway has exited")
		default:
		}
	}

	n, err := r.strategy.newNetwork(ctx, spec.Direct)
	if err != nil {
		return nil, err
	}
	sandbox = &Sandbox{rt: r, network: n, gateway: gateway, processes: map[*Process]struct{}{}}
	if gateway != nil {
		sandbox.prefix, err = r.strategy.join(ctx, gateway.c, n, gateway.alias)
		if err != nil {
			return nil, errors.Join(err, r.removeNetwork(ctx, n))
		}
	}
	r.mu.Lock()
	r.sandboxes[sandbox] = struct{}{}
	r.mu.Unlock()
	return sandbox, nil
}

// removeNetwork removes a network, whatever ctx's state.
func (r *Runtime) removeNetwork(ctx context.Context, n network) error {
	removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
	defer cancel()
	if err := r.strategy.removeNetwork(removeCtx, n); err != nil {
		r.warn(ctx, "failed to remove a sandbox's network", "network", n.name(), "error", err)
		return err
	}
	return nil
}

func (r *Runtime) forgetSandbox(s *Sandbox) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sandboxes, s)
}
