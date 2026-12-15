package src

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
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

// runTool runs a tool to completion in the plugin's sandbox, killed when the call, the update or ToolTimeout ends.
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

	cache, err := c.p.toolCacheDir()
	if err != nil {
		return doupplugin.RunOutput{}, runFailed("the tool %s couldn't be given its cache dir", request.Image)
	}
	workingDir := "/workspace"
	if request.WorkingDir != nil {
		workingDir = *request.WorkingDir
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
		Env:   toolEnv(request.Env, c.p.net.proxyEnv),
		Files: c.p.net.files,
		// Output is left nil: a tool's output goes back to its plugin only, never to the host's logs.
	}
	result, err := c.p.net.sandbox.Run(runCtx, spec)
	var exitErr *doupsandbox.ExitError
	var pullErr *doupsandbox.ImagePullError
	switch {
	case err == nil:
		exitCode = 0
		return doupplugin.RunOutput{Stdout: string(result.Stdout), Stderr: string(result.Stderr)}, nil
	case errors.As(err, &exitErr):
		exitCode = exitErr.ExitCode
		code := int64(exitErr.ExitCode)
		return doupplugin.RunOutput{}, doupplugin.ErrRunExited.WithData(doupplugin.RunExitedData{
			Code: &code, Stdout: string(exitErr.Stdout), Stderr: lastBytes(exitErr.Stderr, tailSize),
		})
	case errors.As(err, &pullErr):
		return doupplugin.RunOutput{}, runFailed("the image %s couldn't be pulled", request.Image)
	case updateCtx.Err() != nil:
		return doupplugin.RunOutput{}, runFailed("the tool %s was killed as its update ended", request.Image)
	case callCtx.Err() != nil:
		return doupplugin.RunOutput{}, runFailed("the tool %s was killed as its call was cancelled", request.Image)
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return doupplugin.RunOutput{}, runFailed("the tool %s was killed after running for %s", request.Image,
			ToolTimeout)
	default:
		c.p.h.logger.Warn("a tool couldn't be run", "plugin", c.p.spec.Name, "image", request.Image,
			"error", c.p.net.masker.mask(err.Error()))
		return doupplugin.RunOutput{}, runFailed("the tool %s couldn't be run", request.Image)
	}
}

func runFailed(format string, args ...any) *doupjsonrpc.Error {
	return doupplugin.ErrRunFailed.WithData(doupplugin.RunFailedData{Reason: fmt.Sprintf(format, args...)})
}

// lastBytes is the last n bytes of b, as a string.
func lastBytes(b []byte, n int) string {
	if len(b) > n {
		b = b[len(b)-n:]
	}
	return string(b)
}
