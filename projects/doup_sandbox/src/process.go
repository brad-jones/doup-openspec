package src

import (
	"context"
	"io"
	"sync"
	"time"
)

// outputs are where a container's output goes.
type outputs struct {
	stdout, stderr io.Writer
	// flush passes on what's left once the output has ended, eg: a last line with no line ending.
	flush func()
	// pipe, when set, is the stdout of a started process: closed once the output ends, or broken when the process
	// is removed before its stdout has been read, so the copy never blocks forever.
	pipeReader *io.PipeReader
	pipeWriter *io.PipeWriter
}

// Process is a started container: a plugin in a sandbox, or the gateway. Its stdin & stdout are attached, its stderr
// goes line by line to its Spec.Output. It's safe for concurrent use.
type Process struct {
	rt    *Runtime
	c     container
	image string
	out   outputs

	// done is closed once the process has exited, finished once its output has also ended.
	done     chan struct{}
	finished chan struct{}

	mu      sync.Mutex
	code    int
	err     error
	killErr error
	removed bool
	untrack func()

	removeOnce sync.Once
	removeErr  error
	stopOnce   sync.Once
	stopErr    error
}

// startProcess starts a container whose stdout is read through Process.Stdout & whose stderr goes to Spec.Output.
func (r *Runtime) startProcess(ctx context.Context, spec *Spec, at placement) (*Process, error) {
	stderr, flush := outputWriter(nil, Stderr, spec.Output)
	if stderr == nil {
		stderr = io.Discard
	}
	pipeReader, pipeWriter := io.Pipe()
	return r.launch(ctx, spec, at, outputs{
		stdout: pipeWriter, stderr: stderr, flush: flush, pipeReader: pipeReader, pipeWriter: pipeWriter,
	})
}

// launch starts a (normalized) spec, whose image is there, & watches it until it's removed.
func (r *Runtime) launch(ctx context.Context, spec *Spec, at placement, out outputs) (*Process, error) {
	c, err := r.strategy.start(ctx, spec, at, out.stdout, out.stderr)
	if err != nil {
		if out.pipeWriter != nil {
			_ = out.pipeWriter.CloseWithError(err)
		}
		return nil, err
	}
	p := &Process{
		rt: r, c: c, image: spec.Image, out: out, done: make(chan struct{}), finished: make(chan struct{}),
	}
	go p.watch()
	return p, nil
}

// watch records the process's exit, ends its output once it's all been read, & removes it.
func (p *Process) watch() {
	exit := <-p.c.exited()
	p.mu.Lock()
	if p.killErr != nil {
		p.err = p.killErr
	} else {
		p.code, p.err = exit.code, exit.err
	}
	p.mu.Unlock()
	close(p.done)

	// It ends on its own once the output has been read, or once remove breaks the pipe nobody's reading.
	<-p.c.drained()
	if p.out.flush != nil {
		p.out.flush()
	}
	if p.out.pipeWriter != nil {
		_ = p.out.pipeWriter.Close()
	}
	close(p.finished)
	_ = p.remove(context.Background())
}

// Stdin is the process's stdin. Closing it closes only the process's stdin.
func (p *Process) Stdin() io.WriteCloser {
	return p.c.stdin()
}

// Stdout is the process's stdout. It must be read (eg: io.Copy(io.Discard, ...)) or the process blocks once it has
// written enough, & isn't removed once it exits. It ends once the process has exited & all of it has been read.
func (p *Process) Stdout() io.Reader {
	return p.out.pipeReader
}

// Done is closed once the process has exited.
func (p *Process) Done() <-chan struct{} {
	return p.done
}

// Finished is closed once the process has exited & its output has ended: every line of its stderr, a last one
// without a line ending included, has gone to Spec.Output, & its stdout has ended. Its stdout must be read (or the
// process stopped) for that to happen. Once it's closed, Wait returns straight away.
func (p *Process) Finished() <-chan struct{} {
	return p.finished
}

// Wait waits for the process to exit & returns its exit code. It fails with ErrClosed when the process was killed
// because its sandbox or runtime was closed.
func (p *Process) Wait(ctx context.Context) (int, error) {
	select {
	case <-p.done:
		return p.status()
	case <-ctx.Done():
		return 0, ctx.Err()
	}
}

// status is how the process exited, once done is closed.
func (p *Process) status() (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.code, p.err
}

// Stop closes the process's stdin, gives it 5 seconds (or until ctx is done) to exit, kills it if it hasn't, & removes
// it. It's safe to call more than once.
func (p *Process) Stop(ctx context.Context) error {
	p.stopOnce.Do(func() {
		if stdin := p.c.stdin(); stdin != nil {
			_ = stdin.Close()
		}
		grace := time.NewTimer(p.rt.stopGrace)
		defer grace.Stop()
		select {
		case <-p.done:
		case <-grace.C:
		case <-ctx.Done():
		}
		p.stopErr = p.remove(ctx)
	})
	return p.stopErr
}

// kill removes the process, which then fails Wait with why unless it had exited already, & waits for its output to
// end.
func (p *Process) kill(ctx context.Context, why error) error {
	p.mu.Lock()
	select {
	case <-p.done:
	default:
		if p.killErr == nil {
			p.killErr = why
		}
	}
	p.mu.Unlock()
	err := p.remove(ctx)
	select {
	case <-p.finished:
	case <-time.After(removeTimeout):
	}
	return err
}

// remove kills (when it's running) & removes the container, whatever ctx's state, once. A failure is logged.
func (p *Process) remove(ctx context.Context) error {
	p.removeOnce.Do(func() {
		if p.out.pipeReader != nil {
			select {
			case <-p.c.drained():
			default:
				// Nobody is reading what's left, so the copy would block forever.
				_ = p.out.pipeReader.CloseWithError(ErrClosed)
			}
		}
		removeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), removeTimeout)
		defer cancel()
		if p.removeErr = p.c.remove(removeCtx); p.removeErr != nil {
			p.rt.warn(ctx, "failed to remove a container", "image", p.image, "error", p.removeErr)
		}
		p.mu.Lock()
		p.removed = true
		untrack := p.untrack
		p.mu.Unlock()
		if untrack != nil {
			untrack()
		}
	})
	return p.removeErr
}

// onRemoved calls untrack once the process is removed, straight away when it already is.
func (p *Process) onRemoved(untrack func()) {
	p.mu.Lock()
	if !p.removed {
		p.untrack = untrack
		p.mu.Unlock()
		return
	}
	p.mu.Unlock()
	untrack()
}
