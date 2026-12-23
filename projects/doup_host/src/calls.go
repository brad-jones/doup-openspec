package src

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"go.opentelemetry.io/otel/trace"
)

// call calls a plugin method, per design D9: traced, with the trace context in `_meta`, & its result checked against
// the method's schema before it is decoded into result (when not nil).
func (c *container) call(ctx context.Context, method string, params, result any) (err error) {
	ctx, span := tracer().Start(ctx, "plugin."+method, trace.WithAttributes(
		attrPlugin.String(c.p.spec.Name), attrImage.String(c.p.spec.Image), attrRPCMethod.String(method)))
	defer func() { endSpan(span, c.p.net.masker, err) }()

	select {
	case <-c.terminal:
		return c.termErr
	default:
	}
	if c.closed.Load() {
		return ErrClosed
	}

	var raw json.RawMessage
	if err := c.conn.Call(withTraceMeta(ctx), method, params, &raw); err != nil {
		return c.callError(ctx, method, err)
	}
	if len(raw) == 0 {
		raw = json.RawMessage("null")
	}
	if problems := c.p.h.methods[c.p.role][method].CheckResult(raw); len(problems) > 0 {
		list := make([]string, len(problems))
		for i, p := range problems {
			list[i] = c.p.net.masker.mask(p.String())
		}
		return &InvalidResponseError{Plugin: c.p.spec.Name, Method: method, Problems: list}
	}
	if result != nil {
		if err := json.Unmarshal(raw, result); err != nil {
			return &InvalidResponseError{
				Plugin: c.p.spec.Name, Method: method, Problems: []string{c.p.net.masker.mask(err.Error())},
			}
		}
	}
	return nil
}

// callError maps a failed call onto the host's errors.
func (c *container) callError(ctx context.Context, method string, err error) error {
	var rpcErr *doupjsonrpc.Error
	switch {
	case errors.As(err, &rpcErr):
		return c.pluginError(method, rpcErr)
	case ctx.Err() != nil:
		return ctx.Err()
	case errors.Is(err, doupjsonrpc.ErrClosed):
		// The connection ended: every call fails with the container's terminal state, once it is settled.
		select {
		case <-c.terminal:
			return c.termErr
		case <-ctx.Done():
			return ctx.Err()
		}
	default:
		return fmt.Errorf("doup host: calling %s on plugin %q: %w", method, c.p.spec.Name, err)
	}
}

// pluginError maps a JSON-RPC error a plugin answered with onto a *PluginError: a declared kind by its code, "method
// not found" as unsupported & anything else as other. Its message & causes are masked.
func (c *container) pluginError(method string, e *doupjsonrpc.Error) *PluginError {
	kind, ok := kindCodes[e.Code]
	switch {
	case ok:
	case e.Code == doupjsonrpc.CodeMethodNotFound:
		kind = KindUnsupported
	default:
		kind = KindOther
	}
	out := &PluginError{
		Plugin: c.p.spec.Name, Method: method, Kind: kind, Code: e.Code, Message: c.p.net.masker.mask(e.Message),
	}
	if ok {
		// Missing or malformed data gives no causes, rather than failing.
		var data struct {
			Causes []any `json:"causes"`
		}
		if json.Unmarshal(e.Data, &data) == nil {
			for _, cause := range data.Causes {
				if s, isString := cause.(string); isString {
					out.Causes = append(out.Causes, c.p.net.masker.mask(s))
				}
			}
		}
	}
	return out
}

// EcosystemContainer is a running ecosystem plugin, on one workspace. Its methods may be called concurrently, but
// ApplyUpdates only once at a time.
type EcosystemContainer struct{ c *container }

// DiscoverDeps returns every dependency of the workspace.
func (e *EcosystemContainer) DiscoverDeps(ctx context.Context) ([]doupplugin.Dependency, error) {
	var deps []doupplugin.Dependency
	return deps, e.c.call(ctx, "discoverDeps", nil, &deps)
}

// LookupVersions returns a dependency's new versions, nil when it is up to date.
func (e *EcosystemContainer) LookupVersions(ctx context.Context, dep doupplugin.Dependency,
) (*doupplugin.Versions, error) {
	var versions *doupplugin.Versions
	return versions, e.c.call(ctx, "lookupVersions", doupplugin.LookupVersionsParams{Dependency: dep}, &versions)
}

// FetchReleaseNotes returns a note for each version of a dependency after its current one, up to to.
func (e *EcosystemContainer) FetchReleaseNotes(ctx context.Context, dep doupplugin.Dependency, to string,
) ([]doupplugin.EcosystemReleaseNote, error) {
	var notes []doupplugin.EcosystemReleaseNote
	return notes, e.c.call(
		ctx,
		"fetchReleaseNotes",
		doupplugin.EcosystemFetchReleaseNotesParams{Dependency: dep, To: to},
		&notes,
	)
}

// ResolveSources returns where the notes of versions of a dependency, which FetchReleaseNotes returned without a body,
// can be found. It is optional: see IsUnsupported.
func (e *EcosystemContainer) ResolveSources(ctx context.Context, dep doupplugin.Dependency, versions []string,
) ([]doupplugin.ReleaseSource, error) {
	var sources []doupplugin.ReleaseSource
	return sources, e.c.call(ctx, "resolveSources",
		doupplugin.ResolveSourcesParams{Dependency: dep, Versions: versions}, &sources)
}

// ApplyUpdates updates a dependency in the workspace to to. It fails with ErrReadOnlyWorkspace on a read-only
// container, & with ErrUpdateInProgress while another update is in flight on it, without calling the plugin. Every tool
// the plugin ran is gone before it returns. When ctx is done before the plugin answers, the container is closed, so
// nothing of the plugin's still writes to the workspace, & ctx's error is returned once it is gone.
func (e *EcosystemContainer) ApplyUpdates(ctx context.Context, dep doupplugin.Dependency, to string) error {
	c := e.c
	if c.ws.ReadOnly {
		return ErrReadOnlyWorkspace
	}
	if !c.updating.CompareAndSwap(false, true) {
		return ErrUpdateInProgress
	}
	defer c.updating.Store(false)

	c.slot.begin()
	err := c.call(ctx, "applyUpdates", doupplugin.ApplyUpdatesParams{Dependency: dep, To: to}, nil)
	c.slot.end()
	if ctxErr := ctx.Err(); ctxErr != nil && errors.Is(err, ctxErr) {
		// The plugin's handler keeps running when a call is abandoned, so the container goes.
		_ = c.close(context.WithoutCancel(ctx))
		return ctxErr
	}
	return err
}

// Close stops & removes the container. Later calls fail with ErrClosed.
func (e *EcosystemContainer) Close(ctx context.Context) error { return e.c.close(ctx) }

// PlatformContainer is a running platform plugin. Its methods may be called concurrently.
type PlatformContainer struct{ c *container }

// CreatePr opens a pull request from headBranch, which has already been pushed.
func (p *PlatformContainer) CreatePr(ctx context.Context, headBranch string, content doupplugin.PullRequestContent,
) (doupplugin.PullRequest, error) {
	var pr doupplugin.PullRequest
	return pr, p.c.call(ctx, "createPr", doupplugin.CreatePrParams{HeadBranch: headBranch, Content: content}, &pr)
}

// UpdatePr replaces the content of the open pull request number.
func (p *PlatformContainer) UpdatePr(ctx context.Context, number int64, content doupplugin.PullRequestContent,
) (doupplugin.PullRequest, error) {
	var pr doupplugin.PullRequest
	return pr, p.c.call(ctx, "updatePr", doupplugin.UpdatePrParams{Number: number, Content: content}, &pr)
}

// ClosePr closes the pull request number without merging it, posting comment first when it isn't nil or blank.
func (p *PlatformContainer) ClosePr(ctx context.Context, number int64, comment *string,
) (doupplugin.PullRequest, error) {
	var pr doupplugin.PullRequest
	return pr, p.c.call(ctx, "closePr", doupplugin.ClosePrParams{Number: number, Comment: comment}, &pr)
}

// ListOpenPrs returns every open pull request whose head branch starts with prefix.
func (p *PlatformContainer) ListOpenPrs(ctx context.Context, prefix string) ([]doupplugin.PullRequest, error) {
	var prs []doupplugin.PullRequest
	return prs, p.c.call(ctx, "listOpenPrs", doupplugin.ListOpenPrsParams{HeadBranchPrefix: prefix}, &prs)
}

// ListClosedPrs returns every closed pull request whose head branch is one of headBranches.
func (p *PlatformContainer) ListClosedPrs(ctx context.Context, headBranches []string,
) ([]doupplugin.PullRequest, error) {
	if headBranches == nil {
		headBranches = []string{}
	}
	var prs []doupplugin.PullRequest
	return prs, p.c.call(ctx, "listClosedPrs", doupplugin.ListClosedPrsParams{HeadBranches: headBranches}, &prs)
}

// ListNewPrs returns every pull request, whatever its state, whose head branch starts with prefix & that was created
// at or after since, which is sent in UTC as RFC 3339.
func (p *PlatformContainer) ListNewPrs(ctx context.Context, prefix string, since time.Time,
) ([]doupplugin.PullRequest, error) {
	var prs []doupplugin.PullRequest
	params := doupplugin.ListNewPrsParams{HeadBranchPrefix: prefix, Since: since.UTC().Format(time.RFC3339)}
	return prs, p.c.call(ctx, "listNewPrs", params, &prs)
}

// InspectBranches returns the default branch & every branch starting with prefix. It is optional: see IsUnsupported.
func (p *PlatformContainer) InspectBranches(ctx context.Context, prefix string) (doupplugin.RemoteBranches, error) {
	var branches doupplugin.RemoteBranches
	return branches, p.c.call(ctx, "inspectBranches", doupplugin.InspectBranchesParams{HeadBranchPrefix: prefix},
		&branches)
}

// Close stops & removes the container. Later calls fail with ErrClosed.
func (p *PlatformContainer) Close(ctx context.Context) error { return p.c.close(ctx) }

// NotesContainer is a running notes plugin of an ecosystem, see Ecosystem.Notes. Its methods may be called
// concurrently. It is closed with its ecosystem.
type NotesContainer struct{ c *container }

// Name is the notes plugin's name, `<ecosystem>/<name>`.
func (n *NotesContainer) Name() string { return n.c.p.spec.Name }

// FetchReleaseNotes returns a note for each of versions the plugin finds notes for at source, as an ecosystem's
// ResolveSources returned it.
func (n *NotesContainer) FetchReleaseNotes(ctx context.Context, source map[string]any, versions []string,
) ([]doupplugin.NotesReleaseNote, error) {
	var notes []doupplugin.NotesReleaseNote
	return notes, n.c.call(ctx, "fetchReleaseNotes",
		doupplugin.NotesFetchReleaseNotesParams{Source: source, Versions: versions}, &notes)
}
