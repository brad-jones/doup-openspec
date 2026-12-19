package src

import (
	"context"
	"io"
	"net/netip"
)

// role says what a container is for.
type role string

const (
	roleGateway role = "gateway"
	roleProcess role = "process"
	roleJob     role = "job"
)

// placement is where a strategy puts a container.
type placement struct {
	role role
	// network is the sandbox the container joins, nil for the gateway, which gets the outside network instead.
	network network
	// stdin is kept open & attached.
	stdin bool
}

// exit is how a container's process ended.
type exit struct {
	code int
	// err is set when the exit couldn't be observed.
	err error
}

// network is a sandbox's network, as a strategy made it.
type network interface {
	name() string
}

// container is a started container, as a strategy made it.
type container interface {
	// stdin is the container's stdin, nil unless placement.stdin. Closing it closes only the container's stdin.
	stdin() io.WriteCloser
	// exited gets one exit, once the container's process has exited (or it was removed).
	exited() <-chan exit
	// drained is closed once all of the container's output has been written to the writers start was given, or
	// writing failed.
	drained() <-chan struct{}
	// remove kills the container when it's running & removes it. It's safe to call more than once.
	remove(ctx context.Context) error
}

// strategy runs containers one way, eg: with the Docker daemon. It only implements primitives: the Runtime does
// everything that must be the same for every strategy (validation, the capability policy, tracking, runs to
// completion, spans & logs), so a strategy is only ever given normalized specs.
type strategy interface {
	// name identifies the strategy in spans, eg: "docker".
	name() string
	// session identifies everything this strategy created.
	session() string
	// ensureImage pulls ref unless it's already there.
	ensureImage(ctx context.Context, ref string) error
	// imageLabels are the labels of the image there is for ref, which is already there. It never pulls.
	imageLabels(ctx context.Context, ref string) (map[string]string, error)
	// localImage is the local identity (a `sha256:` content digest) of the image there is for ref, false when there
	// is none. It never pulls.
	localImage(ctx context.Context, ref string) (string, bool, error)
	// newNetwork creates a sandbox's network: no route anywhere, & no address of the host on it, unless direct: then
	// it has a route of its own to the outside network. Either way it has no route to any other sandbox's network.
	// On go-linux, a direct network would be a linux.Network with Connect rules to the outside, like the gateway's.
	newNetwork(ctx context.Context, direct bool) (network, error)
	// start creates a container, writes its files & starts it, writing its stdout & stderr to the given writers
	// from one goroutine, as they're written. Its image must already be there.
	start(ctx context.Context, spec *Spec, at placement, stdout, stderr io.Writer) (container, error)
	// join attaches the running gateway to n under alias, returning the gateway's address on n with n's prefix.
	join(ctx context.Context, gateway container, n network, alias string) (netip.Prefix, error)
	// leave detaches the gateway from n. A gateway that's gone already is no error.
	leave(ctx context.Context, gateway container, n network) error
	// removeNetwork removes n, whose containers have been removed.
	removeNetwork(ctx context.Context, n network) error
	// waitCleanup waits for the crash safety net (eg: a reaper) to be ready, returning why it isn't. It's nil when
	// the strategy has none.
	waitCleanup(ctx context.Context) error
	// prune removes what earlier runs, now gone, left behind.
	prune(ctx context.Context) (PruneReport, error)
	// close removes anything of this strategy's that's still around & releases it.
	close(ctx context.Context) error
}

// PruneReport lists what Prune removed.
type PruneReport struct {
	// Containers identify the removed containers.
	Containers []string
	// Networks identify the removed networks.
	Networks []string
}
