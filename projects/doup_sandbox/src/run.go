package src

import (
	"bytes"
	"context"
)

// Result is the outcome of a container that ran to completion.
type Result struct {
	ExitCode int
	Stdout   []byte
	Stderr   []byte
}

// Run runs a container in the sandbox to completion, eg: a tool, collecting its stdout & stderr separately, & then
// removes it. Its stdin is empty. A non-zero exit code is an *ExitError, which holds the Result. When ctx is done
// first, the container is killed & removed & ctx.Err() is returned, so give ctx a deadline to bound how long it may
// take (pulling its image included).
func (s *Sandbox) Run(ctx context.Context, spec Spec) (result *Result, err error) {
	ctx, span, end := s.rt.startSpan(ctx, "run", attrImage.String(spec.Image))
	defer end(&err)
	normalized, err := s.prepare(ctx, &spec)
	if err != nil {
		return nil, err
	}

	var stdout, stderr bytes.Buffer
	stdoutWriter, flushStdout := outputWriter(&stdout, Stdout, normalized.Output)
	stderrWriter, flushStderr := outputWriter(&stderr, Stderr, normalized.Output)
	leave, err := s.enter()
	if err != nil {
		return nil, err
	}
	process, err := s.rt.launch(ctx, &normalized, placement{role: roleJob, network: s.network}, outputs{
		stdout: stdoutWriter, stderr: stderrWriter, flush: func() { flushStdout(); flushStderr() },
	})
	if err == nil {
		s.track(process)
	}
	leave()
	if err != nil {
		return nil, err
	}

	select {
	case <-ctx.Done():
		_ = process.kill(ctx, ctx.Err())
		return nil, ctx.Err()
	case <-process.finished:
	}
	_ = process.remove(ctx)
	code, err := process.status()
	if err != nil {
		return nil, err
	}
	span.SetAttributes(attrExitCode.Int(code))
	result = &Result{ExitCode: code, Stdout: stdout.Bytes(), Stderr: stderr.Bytes()}
	if code != 0 {
		return result, &ExitError{Image: normalized.Image, Command: commandOf(&normalized), Result: result}
	}
	return result, nil
}
