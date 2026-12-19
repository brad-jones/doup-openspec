package src

import (
	"context"
	"fmt"
	"io"
	"net/netip"
	"strings"
	"sync"
)

// fakeScript is how a fake container behaves.
type fakeScript struct {
	stdout, stderr string
	code           int
	// echo copies stdin to stdout until stdin closes, then exits with code.
	echo bool
	// waitStdin exits with code once stdin closes.
	waitStdin bool
	// block runs until the container is removed, whatever happens to stdin.
	block bool
}

// fakeStrategy is an in-memory strategy, whose containers follow the script picked by their spec's image. It records
// every call.
type fakeStrategy struct {
	scripts   map[string]fakeScript
	removeErr error
	leaveErr  error
	prefix    netip.Prefix
	// images are the local images it has, by reference (an ID is a reference to itself).
	images map[string]string
	// labels are the labels of images, by reference.
	labels map[string]map[string]string
	// pullErr fails every ensureImage.
	pullErr error

	mu         sync.Mutex
	calls      []string
	containers []*fakeContainer
	networks   int
}

func newFakeStrategy() *fakeStrategy {
	return &fakeStrategy{
		scripts: map[string]fakeScript{},
		images:  map[string]string{},
		labels:  map[string]map[string]string{},
		prefix:  netip.MustParsePrefix("172.18.0.2/16"),
	}
}

func (f *fakeStrategy) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, call)
}

func (f *fakeStrategy) recorded() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func (f *fakeStrategy) name() string    { return "fake" }
func (f *fakeStrategy) session() string { return "fake-session" }

func (f *fakeStrategy) ensureImage(_ context.Context, ref string) error {
	f.record("ensureImage " + ref)
	return f.pullErr
}

func (f *fakeStrategy) imageLabels(_ context.Context, ref string) (map[string]string, error) {
	f.record("imageLabels " + ref)
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.labels[ref], nil
}

func (f *fakeStrategy) localImage(_ context.Context, ref string) (string, bool, error) {
	f.record("localImage " + ref)
	f.mu.Lock()
	defer f.mu.Unlock()
	id, ok := f.images[ref]
	return id, ok, nil
}

type fakeNetwork string

func (n fakeNetwork) name() string { return string(n) }

func (f *fakeStrategy) newNetwork(_ context.Context, direct bool) (network, error) {
	f.mu.Lock()
	f.networks++
	n := fakeNetwork(fmt.Sprintf("net-%d", f.networks))
	f.mu.Unlock()
	if direct {
		f.record("newNetwork " + n.name() + " direct")
	} else {
		f.record("newNetwork " + n.name())
	}
	return n, nil
}

func (f *fakeStrategy) start(_ context.Context, spec *Spec, at placement, stdout, stderr io.Writer) (container, error) {
	f.record(fmt.Sprintf("start %s %s", at.role, spec.Image))
	c := &fakeContainer{
		strategy: f, spec: spec, at: at, exit: make(chan exit, 1), drain: make(chan struct{}), killed: make(chan struct{}),
	}
	c.stdinReader, c.stdinWriter = io.Pipe()
	f.mu.Lock()
	f.containers = append(f.containers, c)
	script := f.scripts[spec.Image]
	f.mu.Unlock()
	go c.behave(script, stdout, stderr)
	return c, nil
}

func (f *fakeStrategy) join(_ context.Context, _ container, n network, alias string) (netip.Prefix, error) {
	f.record("join " + n.name() + " " + alias)
	return f.prefix, nil
}

func (f *fakeStrategy) leave(_ context.Context, _ container, n network) error {
	f.record("leave " + n.name())
	return f.leaveErr
}

func (f *fakeStrategy) removeNetwork(_ context.Context, n network) error {
	f.record("removeNetwork " + n.name())
	return nil
}

func (f *fakeStrategy) waitCleanup(context.Context) error { return nil }

func (f *fakeStrategy) prune(context.Context) (PruneReport, error) {
	f.record("prune")
	return PruneReport{}, nil
}

func (f *fakeStrategy) close(context.Context) error {
	f.record("close")
	return nil
}

// fakeContainer runs a fakeScript.
type fakeContainer struct {
	strategy    *fakeStrategy
	spec        *Spec
	at          placement
	stdinReader *io.PipeReader
	stdinWriter *io.PipeWriter
	exit        chan exit
	drain       chan struct{}
	killed      chan struct{}

	removeOnce sync.Once
}

func (c *fakeContainer) behave(script fakeScript, stdout, stderr io.Writer) {
	defer close(c.drain)
	code := script.code
	_, _ = io.Copy(stdout, strings.NewReader(script.stdout))
	_, _ = io.Copy(stderr, strings.NewReader(script.stderr))
	switch {
	case script.echo:
		_, _ = io.Copy(stdout, c.stdinReader)
	case script.waitStdin:
		_, _ = io.Copy(io.Discard, c.stdinReader)
	case script.block:
		<-c.killed
	}
	select {
	case <-c.killed:
		code = 137
	default:
	}
	c.exit <- exit{code: code}
}

func (c *fakeContainer) stdin() io.WriteCloser {
	if !c.at.stdin {
		return nil
	}
	return c.stdinWriter
}

func (c *fakeContainer) exited() <-chan exit      { return c.exit }
func (c *fakeContainer) drained() <-chan struct{} { return c.drain }

func (c *fakeContainer) remove(context.Context) error {
	c.removeOnce.Do(func() {
		c.strategy.record(fmt.Sprintf("remove %s %s", c.at.role, c.spec.Image))
		close(c.killed)
		_ = c.stdinReader.CloseWithError(ErrClosed)
	})
	return c.strategy.removeErr
}
