package src

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"go.opentelemetry.io/otel/trace"
)

// ToolTimeout bounds a tool's run, its pull included.
const ToolTimeout = 30 * time.Minute

// updateSlot holds a writable container's update, at most one at a time. Tools are only admitted while it holds one,
// & every tool it admitted is awaited when the update ends.
type updateSlot struct {
	mu     sync.Mutex
	active bool
	// ctx is cancelled when the update ends, killing its tools.
	ctx    context.Context
	cancel context.CancelFunc
	tools  sync.WaitGroup
}

// begin fills the slot with an update.
func (s *updateSlot) begin() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ctx, s.cancel = context.WithCancel(context.Background())
	s.active = true
}

// admit admits a tool, returning the update's ctx & the func to call once the tool is gone, or false when the slot
// holds no update that is still going.
func (s *updateSlot) admit() (context.Context, func(), bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.active || s.ctx.Err() != nil {
		return nil, nil, false
	}
	s.tools.Add(1)
	return s.ctx, s.tools.Done, true
}

// end ends the update: no more tools are admitted, those admitted are killed, & it returns once they are all gone.
func (s *updateSlot) end() {
	s.mu.Lock()
	s.active = false
	if s.cancel != nil {
		s.cancel()
	}
	s.mu.Unlock()
	s.tools.Wait()
}

// validateRunRequest returns every problem of a `host.run` request.
func validateRunRequest(r doupplugin.RunRequest) []string {
	problems := []string{}
	if strings.TrimSpace(r.Image) == "" {
		problems = append(problems, "the image is empty")
	}
	if len(r.Command) == 0 {
		problems = append(problems, "the command is empty")
	}
	if r.WorkingDir != nil && !path.IsAbs(*r.WorkingDir) {
		problems = append(problems, fmt.Sprintf("the working dir %q isn't absolute", *r.WorkingDir))
	}
	for _, name := range slices.Sorted(maps.Keys(r.Env)) {
		switch {
		case name == "":
			problems = append(problems, "an env var's name is empty")
		case strings.Contains(name, "="):
			problems = append(problems, fmt.Sprintf("the env var name %q holds `=`", name))
		}
	}
	return problems
}

// toolEnv is the request's env, sorted by name, then the proxy's, so it wins.
func toolEnv(requested map[string]string, proxy []string) []string {
	env := make([]string, 0, len(requested)+len(proxy))
	for _, name := range slices.Sorted(maps.Keys(requested)) {
		env = append(env, name+"="+requested[name])
	}
	return append(env, proxy...)
}

// hostRun handles an ecosystem plugin's `host.run`, per design D10. It only ever returns a *doupjsonrpc.Error, so no
// host error text reaches the plugin unvetted.
func (c *container) hostRun(ctx context.Context, request doupplugin.RunRequest) (doupplugin.RunOutput, error) {
	if c.slot == nil {
		return doupplugin.RunOutput{}, doupplugin.ErrRunNotPermitted
	}
	updateCtx, done, ok := c.slot.admit()
	if !ok {
		return doupplugin.RunOutput{}, doupplugin.ErrRunNotPermitted
	}
	defer done()
	if problems := validateRunRequest(request); len(problems) > 0 {
		return doupplugin.RunOutput{}, doupplugin.ErrRunInvalidRequest.WithData(
			doupplugin.RunInvalidRequestData{Problems: problems})
	}
	return c.runTool(ctx, updateCtx, request)
}

// runTool runs a tool to completion in the plugin's sandbox, killed when the call, the update or ToolTimeout ends. Its
// output is logged at debug & reported to the workspace's observer as it is written, masked (ADR-0044).
func (c *container) runTool(callCtx, updateCtx context.Context, request doupplugin.RunRequest,
) (_ doupplugin.RunOutput, err error) {
	_, span := tracer().Start(fromTraceMeta(callCtx), "plugin.run", trace.WithAttributes(
		attrPlugin.String(c.p.spec.Name), attrToolImage.String(request.Image)))
	exitCode := -1
	defer func() {
		span.SetAttributes(attrExitCode.Int(exitCode))
		endSpan(span, c.p.net.masker, err)
	}()

	runCtx, cancel := context.WithTimeout(updateCtx, ToolTimeout)
	defer cancel()
	stop := context.AfterFunc(callCtx, cancel)
	defer stop()
	runCtx = trace.ContextWithSpan(runCtx, span)

	workingDir := "/workspace"
	if request.WorkingDir != nil {
		workingDir = *request.WorkingDir
	}
	report := c.startReport(runCtx, request, workingDir)
	output, code, reason, err := c.runSandboxed(callCtx, updateCtx, runCtx, request, workingDir, report.output)
	if code != nil {
		exitCode = *code
	}
	report.finished(code, reason)
	return output, err
}

// runSandboxed runs the tool in workingDir, giving each line it writes to output, & maps its outcome to what the plugin
// gets: its output & exit code, a `host.run` error with its exit code when it exited non-zero, or one with the reason
// it
// gives when it couldn't be run or was killed.
func (c *container) runSandboxed(callCtx, updateCtx, runCtx context.Context, request doupplugin.RunRequest,
	workingDir string, output func(doupsandbox.Stream, string),
) (_ doupplugin.RunOutput, exitCode *int, reason string, _ error) {
	fail := func(format string, args ...any) (doupplugin.RunOutput, *int, string, error) {
		reason := fmt.Sprintf(format, args...)
		return doupplugin.RunOutput{}, nil, reason,
			doupplugin.ErrRunFailed.WithData(doupplugin.RunFailedData{Reason: reason})
	}
	cache, err := c.p.toolCacheDir()
	if err != nil {
		return fail("the tool %s couldn't be given its cache dir", request.Image)
	}
	spec := doupsandbox.Spec{
		Image:      request.Image,
		Entrypoint: request.Entrypoint,
		Command:    request.Command,
		WorkingDir: workingDir,
		User:       doupsandbox.OwnerOf(c.ws.Dir),
		Mounts: []doupsandbox.Mount{
			{Source: c.ws.Dir, Target: "/workspace"},
			{Source: c.scratch, Target: "/container-init", ReadOnly: true},
			{Source: cache, Target: "/container-cache"},
		},
		Env:    toolEnv(request.Env, c.p.net.proxyEnv),
		Files:  c.p.net.files,
		Output: output,
	}
	run := c.p.net.sandbox.Run
	if c.p.net.runSandbox != nil {
		run = c.p.net.runSandbox
	}
	result, err := run(runCtx, spec)
	var exitErr *doupsandbox.ExitError
	var pullErr *doupsandbox.ImagePullError
	switch {
	case err == nil:
		zero := 0
		return doupplugin.RunOutput{Stdout: string(result.Stdout), Stderr: string(result.Stderr)}, &zero, "", nil
	case errors.As(err, &exitErr):
		code := int64(exitErr.ExitCode)
		return doupplugin.RunOutput{}, &exitErr.ExitCode, "", doupplugin.ErrRunExited.WithData(
			doupplugin.RunExitedData{
				Code: &code, Stdout: string(exitErr.Stdout), Stderr: lastBytes(exitErr.Stderr, tailSize),
			})
	case errors.As(err, &pullErr):
		return fail("the image %s couldn't be pulled", request.Image)
	case updateCtx.Err() != nil:
		return fail("the tool %s was killed as its update ended", request.Image)
	case callCtx.Err() != nil:
		return fail("the tool %s was killed as its call was cancelled", request.Image)
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return fail("the tool %s was killed after running for %s", request.Image, ToolTimeout)
	default:
		c.p.h.logger.Warn("a tool couldn't be run", "plugin", c.p.spec.Name, "image", request.Image,
			"error", c.p.net.masker.mask(err.Error()))
		return fail("the tool %s couldn't be run", request.Image)
	}
}

// toolReport logs a tool run at debug & tells the workspace's observer of it, if any, masked.
type toolReport struct {
	ctx     context.Context
	logger  *slog.Logger
	masker  *masker
	started time.Time
	// mu keeps the observer from being called concurrently, as stdout & stderr are read at once.
	mu       sync.Mutex
	observer ToolObserver
}

// startReport logs the tool's start & tells the observer, tagging the logger with the plugin, image, command, the
// working dir it runs in & the workspace's LogAttrs, masked.
func (c *container) startReport(ctx context.Context, request doupplugin.RunRequest, workingDir string) *toolReport {
	m := c.p.net.masker
	command := m.mask(commandText(request))
	image := m.mask(request.Image)
	dir := m.mask(workingDir)
	args := []any{
		slog.String("plugin", c.p.spec.Name), slog.String("image", image), slog.String("command", command),
		slog.String("dir", dir),
	}
	for _, a := range c.ws.LogAttrs {
		args = append(args, a)
	}
	r := &toolReport{ctx: ctx, logger: c.p.h.logger.With(args...), masker: m, started: time.Now()}
	r.logger.DebugContext(ctx, "tool started")
	if c.ws.Observer != nil {
		r.observer = c.ws.Observer.ToolStarted(image, command, dir)
	}
	return r
}

// output is the sandbox's Output: each line is cleaned & masked, logged unless blank, & told to the observer.
func (r *toolReport) output(stream doupsandbox.Stream, raw string) {
	enabled := r.logger.Enabled(r.ctx, slog.LevelDebug)
	if !enabled && r.observer == nil {
		return
	}
	line := cleanLine(raw)
	if line == "" {
		return
	}
	line = r.masker.mask(line)
	if enabled {
		r.logger.DebugContext(r.ctx, "tool output", slog.String("stream", stream.String()), slog.String("line", line))
	}
	if r.observer != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.observer.Output(stream, line)
	}
}

// finished logs the tool's end & tells the observer, with its exit code or why it couldn't run.
func (r *toolReport) finished(exitCode *int, reason string) {
	args := []any{slog.Int64("took_ms", time.Since(r.started).Milliseconds())}
	if exitCode != nil {
		args = append(args, slog.Int("exit_code", *exitCode))
	}
	if reason != "" {
		args = append(args, slog.String("reason", reason))
	}
	r.logger.DebugContext(r.ctx, "tool finished", args...)
	if r.observer != nil {
		r.mu.Lock()
		defer r.mu.Unlock()
		r.observer.Finished(exitCode, reason)
	}
}

// commandText is a tool's entrypoint & command as one line, an argument that is empty or holds a blank quoted.
func commandText(request doupplugin.RunRequest) string {
	parts := make([]string, 0, len(request.Entrypoint)+len(request.Command))
	for _, arg := range slices.Concat(request.Entrypoint, request.Command) {
		if arg == "" || strings.ContainsFunc(arg, unicode.IsSpace) || strings.ContainsAny(arg, `"'\`) {
			arg = strconv.Quote(arg)
		}
		parts = append(parts, arg)
	}
	return strings.Join(parts, " ")
}

// lastBytes is the last n bytes of b, as a string.
func lastBytes(b []byte, n int) string {
	if len(b) > n {
		b = b[len(b)-n:]
	}
	return string(b)
}
