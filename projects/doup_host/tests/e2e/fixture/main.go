// Command fixture is the plugin doup_host's e2e tests run, built into one image per role (its only argument). It is
// one plugin on doup_plugin whose behaviour is driven by commands: a JSON object given as a dependency's name
// (ecosystem), a head branch prefix (platform) or a source (notes), or in the DISCOVER env var for discoverDeps. See
// command for the commands.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	doupjsonrpc "github.com/brad-jones/doup-openspec/projects/doup_jsonrpc"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

func main() {
	// A plugin that can't use its config says why on stderr & exits.
	if reason, ok := os.LookupEnv("FAIL_CONFIG"); ok {
		fmt.Fprint(os.Stderr, reason)
		os.Exit(1)
	}
	if answer, ok := os.LookupEnv("MALFORMED"); ok {
		serveMalformed(answer)
		return
	}
	var err error
	switch role := os.Args[1]; role {
	case "ecosystem":
		err = doupplugin.ServeEcosystem(func(host doupplugin.EcosystemImports) doupplugin.EcosystemExports {
			return &ecosystem{plugin: &plugin{
				version: host.HostVersion, run: host.HostRun, rawLog: ecosystemLog(host),
				logger: slog.New(doupplugin.EcosystemLogHandler(host, debug)),
			}}
		})
	case "platform":
		err = doupplugin.ServePlatform(func(host doupplugin.PlatformImports) doupplugin.PlatformExports {
			return &platform{plugin: &plugin{
				version: host.HostVersion, rawLog: platformLog(host),
				logger: slog.New(doupplugin.PlatformLogHandler(host, debug)),
			}}
		})
	case "notes":
		err = doupplugin.ServeNotes(func(host doupplugin.NotesImports) doupplugin.NotesExports {
			return &notes{plugin: &plugin{
				version: host.HostVersion, rawLog: notesLog(host),
				logger: slog.New(doupplugin.NotesLogHandler(host, debug)),
			}}
		})
	default:
		err = fmt.Errorf("unknown role %q", role)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func ecosystemLog(host doupplugin.EcosystemImports) func(context.Context, string, string, map[string]any) error {
	return func(ctx context.Context, level, message string, attrs map[string]any) error {
		return host.HostLog(ctx, doupplugin.EcosystemHostLogParams{
			Level: doupplugin.EcosystemHostLogLevel(level), Message: message, Attributes: attrs,
		})
	}
}

func platformLog(host doupplugin.PlatformImports) func(context.Context, string, string, map[string]any) error {
	return func(ctx context.Context, level, message string, attrs map[string]any) error {
		return host.HostLog(ctx, doupplugin.PlatformHostLogParams{
			Level: doupplugin.PlatformHostLogLevel(level), Message: message, Attributes: attrs,
		})
	}
}

func notesLog(host doupplugin.NotesImports) func(context.Context, string, string, map[string]any) error {
	return func(ctx context.Context, level, message string, attrs map[string]any) error {
		return host.HostLog(ctx, doupplugin.NotesHostLogParams{
			Level: doupplugin.NotesHostLogLevel(level), Message: message, Attributes: attrs,
		})
	}
}

// debug sends every record to the host, which decides what to keep.
var debug = &slog.HandlerOptions{Level: slog.LevelDebug}

// plugin is what both roles share: the host's services & the commands.
type plugin struct {
	version func(context.Context) (string, error)
	run     func(context.Context, doupplugin.HostRunParams) (doupplugin.RunOutput, error)
	// rawLog sends `host.log` as is, eg: with a level the interfaces don't define.
	rawLog func(ctx context.Context, level, message string, attrs map[string]any) error
	// logger logs through the SDK's handler.
	logger *slog.Logger
}

// command is what a test asks the fixture to do.
type command struct {
	Cmd     string          `json:"cmd"`
	Name    string          `json:"name,omitempty"`
	Path    string          `json:"path,omitempty"`
	Content string          `json:"content,omitempty"`
	Ms      int             `json:"ms,omitempty"`
	Reply   string          `json:"reply,omitempty"`
	Code    int             `json:"code,omitempty"`
	Stderr  string          `json:"stderr,omitempty"`
	Newline bool            `json:"newline,omitempty"`
	Kind    string          `json:"kind,omitempty"`
	Message string          `json:"message,omitempty"`
	Cause   string          `json:"cause,omitempty"`
	Level   string          `json:"level,omitempty"`
	Attrs   map[string]any  `json:"attrs,omitempty"`
	URL     string          `json:"url,omitempty"`
	Header  string          `json:"header,omitempty"`
	Request json.RawMessage `json:"request,omitempty"`
	Out     string          `json:"out,omitempty"`
	Steps   []command       `json:"steps,omitempty"`
}

var kinds = map[string]*doupjsonrpc.Error{
	"InvalidConfig": doupplugin.ErrInvalidConfig, "InvalidInput": doupplugin.ErrInvalidInput,
	"InvalidWorkspace": doupplugin.ErrInvalidWorkspace, "NotFound": doupplugin.ErrNotFound,
	"Http": doupplugin.ErrHTTP, "InvalidResponse": doupplugin.ErrInvalidResponse, "Io": doupplugin.ErrIo,
	"Container": doupplugin.ErrContainer, "Unsupported": doupplugin.ErrUnsupported, "Other": doupplugin.ErrOther,
}

// do runs a command, returning its reply.
func (p *plugin) do(ctx context.Context, c command) (string, error) {
	switch c.Cmd {
	case "env": // The value of the env var Name.
		v, ok := os.LookupEnv(c.Name)
		if !ok {
			return "", doupplugin.NewError(doupplugin.ErrNotFound, c.Name+" is unset", nil)
		}
		return v, nil
	case "environ": // Every env var, sorted, one per line.
		env := os.Environ()
		slices.Sort(env)
		return strings.Join(env, "\n"), nil
	case "ls": // The names in the dir Path, one per line.
		entries, err := os.ReadDir(c.Path)
		if err != nil {
			return "", doupplugin.NewError(doupplugin.ErrNotFound, "listing "+c.Path, err)
		}
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		return strings.Join(names, "\n"), nil
	case "write": // Writes Content to Path.
		if err := os.WriteFile(c.Path, []byte(c.Content), 0o644); err != nil { //nolint:gosec
			return "", doupplugin.NewError(doupplugin.ErrIo, "writing "+c.Path, err)
		}
		return "written", nil
	case "write-forever": // Writes an increasing count to Path every 20ms, until the plugin is stopped.
		for i := 0; ; i++ {
			_ = os.WriteFile(c.Path, []byte(strconv.Itoa(i)), 0o644) //nolint:gosec
			time.Sleep(20 * time.Millisecond)
		}
	case "sleep": // Replies Reply after Ms.
		select {
		case <-time.After(time.Duration(c.Ms) * time.Millisecond):
			return c.Reply, nil
		case <-ctx.Done():
			return "", ctx.Err()
		}
	case "crash": // Writes Stderr, with or without a newline, & exits with Code.
		if c.Newline {
			c.Stderr += "\n"
		}
		_, _ = os.Stderr.WriteString(c.Stderr)
		os.Exit(c.Code)
	case "stderr": // Writes Message to stderr.
		fmt.Fprintln(os.Stderr, c.Message)
		return "", nil
	case "error": // Fails with Kind, Message & Cause.
		var cause error
		if c.Cause != "" {
			cause = errors.New(c.Cause)
		}
		return "", doupplugin.NewError(kinds[c.Kind], c.Message, cause)
	case "panic":
		panic(c.Message)
	case "log": // Logs Message at Level, with Attrs, through the SDK's handler, or as is for an unknown level.
		return "", p.log(ctx, c)
	case "echo": // Logs, writes to stderr & fails with the env var Name's value.
		v := os.Getenv(c.Name)
		p.logger.InfoContext(ctx, "echo "+v, "value", v, "nested", map[string]any{"value": v})
		fmt.Fprintln(os.Stderr, "echo "+v)
		return "", doupplugin.NewError(doupplugin.ErrOther, "echo "+v, errors.New("because "+v))
	case "fetch": // GETs URL, with the env var Name's value as Header, replying `status\nbody`.
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
		if err != nil {
			return "", doupplugin.NewError(doupplugin.ErrInvalidInput, "bad URL", err)
		}
		if c.Header != "" {
			req.Header.Set(c.Header, os.Getenv(c.Name))
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return "", doupplugin.NewError(doupplugin.ErrHTTP, "GET "+c.URL, err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, _ := io.ReadAll(resp.Body)
		return fmt.Sprintf("%d\n%s", resp.StatusCode, body), nil
	case "version":
		return p.version(ctx)
	case "listen": // Serves HTTP on :8080 in the background, replying with the container's addresses, one per line.
		listener, err := net.Listen("tcp", ":8080")
		if err != nil {
			return "", doupplugin.NewError(doupplugin.ErrOther, "listening", err)
		}
		go func() { _ = http.Serve(listener, http.NotFoundHandler()) }() //nolint:gosec
		addrs, _ := net.InterfaceAddrs()
		var ips []string
		for _, a := range addrs {
			if ip, ok := a.(*net.IPNet); ok && !ip.IP.IsLoopback() && ip.IP.To4() != nil {
				ips = append(ips, ip.IP.String())
			}
		}
		return strings.Join(ips, "\n"), nil
	case "connect": // Connects to the address URL over TCP, ignoring any proxy, replying `ok` or why it failed.
		conn, err := net.DialTimeout("tcp", c.URL, 3*time.Second)
		if err != nil {
			return err.Error(), nil
		}
		_ = conn.Close()
		return "ok", nil
	case "run": // Runs the tool Request through `host.run`, replying with its output or error, as JSON.
		return p.runTool(ctx, c.Request), nil
	case "late-run": // Runs the tool Request once the call has returned, writing its outcome to Out.
		go func() {
			time.Sleep(500 * time.Millisecond)
			_ = os.WriteFile(c.Out, []byte(p.runTool(context.Background(), c.Request)), 0o644) //nolint:gosec
		}()
		return "", nil
	case "bg-run": // Runs the tool Request in the background, & replies after Ms, leaving it running.
		go func() { _ = p.runTool(context.Background(), c.Request) }()
		time.Sleep(time.Duration(c.Ms) * time.Millisecond)
		return "", nil
	case "seq": // Runs Steps in turn, replying with their replies, one per line.
		var replies []string
		for _, step := range c.Steps {
			reply, err := p.do(ctx, step)
			if err != nil {
				return "", err
			}
			replies = append(replies, reply)
		}
		return strings.Join(replies, "\n"), nil
	}
	return "", doupplugin.NewError(doupplugin.ErrInvalidInput, "unknown command "+c.Cmd, nil)
}

func (p *plugin) log(ctx context.Context, c command) error {
	switch c.Level {
	case "debug", "info", "warn", "error":
		level := map[string]slog.Level{
			"debug": slog.LevelDebug, "info": slog.LevelInfo, "warn": slog.LevelWarn,
			"error": slog.LevelError,
		}[c.Level]
		var args []any
		for k, v := range c.Attrs {
			args = append(args, slog.Any(k, v))
		}
		p.logger.Log(ctx, level, c.Message, args...)
		return nil
	default:
		return p.rawLog(ctx, c.Level, c.Message, c.Attrs)
	}
}

// runOutcome is what a tool run gave, as the tests read it.
type runOutcome struct {
	Output *doupplugin.RunOutput `json:"output,omitempty"`
	Error  *doupjsonrpc.Error    `json:"error,omitempty"`
}

func (p *plugin) runTool(ctx context.Context, request json.RawMessage) string {
	var outcome runOutcome
	if p.run == nil {
		outcome.Error = &doupjsonrpc.Error{Message: "a platform can't run tools"}
	} else {
		var params doupplugin.HostRunParams
		if err := json.Unmarshal(request, &params.Request); err != nil {
			outcome.Error = &doupjsonrpc.Error{Message: err.Error()}
		} else if out, err := p.run(ctx, params); err != nil {
			if !errors.As(err, &outcome.Error) {
				outcome.Error = &doupjsonrpc.Error{Message: err.Error()}
			}
		} else {
			outcome.Output = &out
		}
	}
	b, _ := json.Marshal(outcome)
	return string(b)
}

// parse reads a command from s, which is otherwise used as is, eg: a dependency named `serde`.
func parse(s string) (command, bool) {
	var c command
	if err := json.Unmarshal([]byte(s), &c); err != nil || c.Cmd == "" {
		return c, false
	}
	return c, true
}

type ecosystem struct{ *plugin }

func (e *ecosystem) DiscoverDeps(ctx context.Context) ([]doupplugin.Dependency, error) {
	deps := []doupplugin.Dependency{}
	if c, ok := parse(os.Getenv("DISCOVER")); ok {
		reply, err := e.do(ctx, c)
		if err != nil {
			return nil, err
		}
		return append(deps, dependency(reply)), nil
	}
	return deps, nil
}

func dependency(name string) doupplugin.Dependency {
	return doupplugin.Dependency{Name: name, Occurrences: []doupplugin.Occurrence{}, CurrentVersion: "0.0.0"}
}

func (e *ecosystem) LookupVersions(ctx context.Context, params doupplugin.LookupVersionsParams,
) (*doupplugin.Versions, error) {
	c, ok := parse(params.Dependency.Name)
	if !ok {
		return nil, nil
	}
	reply, err := e.do(ctx, c)
	if err != nil {
		return nil, err
	}
	return &doupplugin.Versions{Next: reply}, nil
}

func (e *ecosystem) FetchReleaseNotes(context.Context, doupplugin.EcosystemFetchReleaseNotesParams,
) ([]doupplugin.EcosystemReleaseNote, error) {
	return []doupplugin.EcosystemReleaseNote{}, nil
}

// ResolveSources points every version at the notes plugin `fixture`, with the dependency's command as the source,
// for a dependency whose name is a command. It is unsupported for any other.
func (e *ecosystem) ResolveSources(_ context.Context, params doupplugin.ResolveSourcesParams,
) ([]doupplugin.ReleaseSource, error) {
	if _, ok := parse(params.Dependency.Name); !ok {
		return nil, doupplugin.NewError(doupplugin.ErrUnsupported, "resolveSources is not implemented", nil)
	}
	var source map[string]any
	if err := json.Unmarshal([]byte(params.Dependency.Name), &source); err != nil {
		return nil, doupplugin.NewError(doupplugin.ErrInvalidInput, "the dependency's command", err)
	}
	return []doupplugin.ReleaseSource{{Notes: "fixture", Source: source, Versions: params.Versions}}, nil
}

// ApplyUpdates runs the dependency's command, writing its reply to the workspace file named by to, when given.
func (e *ecosystem) ApplyUpdates(ctx context.Context, params doupplugin.ApplyUpdatesParams) error {
	c, ok := parse(params.Dependency.Name)
	if !ok {
		return nil
	}
	reply, err := e.do(ctx, c)
	if err != nil {
		return err
	}
	if params.To != "" {
		path := filepath.Join("/workspace", params.To)
		if err := os.WriteFile(path, []byte(reply), 0o644); err != nil { //nolint:gosec
			return doupplugin.NewError(doupplugin.ErrIo, "writing "+path, err)
		}
	}
	return nil
}

type platform struct{ *plugin }

func pullRequest(head string) doupplugin.PullRequest {
	return doupplugin.PullRequest{Number: 1, URL: "https://example.com/1", HeadBranch: head, BaseBranch: "main"}
}

func (p *platform) CreatePr(_ context.Context, params doupplugin.CreatePrParams) (doupplugin.PullRequest, error) {
	pr := pullRequest(params.HeadBranch)
	pr.Version, pr.Fingerprint = params.Content.Version, params.Content.Fingerprint
	return pr, nil
}

func (p *platform) UpdatePr(_ context.Context, params doupplugin.UpdatePrParams) (doupplugin.PullRequest, error) {
	pr := pullRequest("doup/x")
	pr.Number, pr.Version, pr.Fingerprint = params.Number, params.Content.Version, params.Content.Fingerprint
	return pr, nil
}

func (p *platform) ClosePr(_ context.Context, params doupplugin.ClosePrParams) (doupplugin.PullRequest, error) {
	pr := pullRequest("doup/x")
	pr.Number = params.Number
	return pr, nil
}

// ListOpenPrs runs the prefix's command, replying with one pull request whose head branch is the reply.
func (p *platform) ListOpenPrs(ctx context.Context, params doupplugin.ListOpenPrsParams,
) ([]doupplugin.PullRequest, error) {
	c, ok := parse(params.HeadBranchPrefix)
	if !ok {
		return []doupplugin.PullRequest{}, nil
	}
	reply, err := p.do(ctx, c)
	if err != nil {
		return nil, err
	}
	return []doupplugin.PullRequest{pullRequest(reply)}, nil
}

func (p *platform) ListClosedPrs(context.Context, doupplugin.ListClosedPrsParams) ([]doupplugin.PullRequest, error) {
	return []doupplugin.PullRequest{}, nil
}

func (p *platform) ListNewPrs(context.Context, doupplugin.ListNewPrsParams) ([]doupplugin.PullRequest, error) {
	return []doupplugin.PullRequest{}, nil
}

// InspectBranches is unsupported when INSPECT is `unsupported`.
func (p *platform) InspectBranches(context.Context, doupplugin.InspectBranchesParams,
) (doupplugin.RemoteBranches, error) {
	if os.Getenv("INSPECT") == "unsupported" {
		return doupplugin.RemoteBranches{}, doupplugin.NewError(doupplugin.ErrUnsupported, "", nil)
	}
	return doupplugin.RemoteBranches{DefaultBranch: "main", DefaultTip: "0", Branches: []doupplugin.RemoteBranch{}}, nil
}

// serveMalformed answers every call with the JSON value answer, whatever the method's schema says.
func serveMalformed(answer string) {
	var methods []doupjsonrpc.Method
	for _, name := range []string{
		"discoverDeps", "lookupVersions", "fetchReleaseNotes", "applyUpdates",
		"createPr", "updatePr", "closePr", "listOpenPrs", "listClosedPrs", "listNewPrs",
		"inspectBranches",
	} {
		methods = append(methods, doupjsonrpc.Method{
			Name: name, Kind: doupjsonrpc.Request, ParamStructure: doupjsonrpc.ByName,
			Call: func(context.Context, json.RawMessage) (any, error) { return json.RawMessage(answer), nil },
		})
	}
	conn := doupjsonrpc.NewConn(doupjsonrpc.Stdio(), func(*doupjsonrpc.Conn) *doupjsonrpc.Table {
		return &doupjsonrpc.Table{Methods: methods}
	})
	<-conn.Done()
}

// notes is the notes role: a source is a command, whose reply is the body of every version's note.
type notes struct{ *plugin }

func (n *notes) FetchReleaseNotes(ctx context.Context, params doupplugin.NotesFetchReleaseNotesParams,
) ([]doupplugin.NotesReleaseNote, error) {
	raw, err := json.Marshal(params.Source)
	if err != nil {
		return nil, doupplugin.NewError(doupplugin.ErrInvalidInput, "the source", err)
	}
	c, ok := parse(string(raw))
	if !ok {
		return nil, doupplugin.NewError(doupplugin.ErrInvalidInput, "the source isn't a command", nil)
	}
	reply, err := n.do(ctx, c)
	if err != nil {
		return nil, err
	}
	out := make([]doupplugin.NotesReleaseNote, 0, len(params.Versions))
	for _, v := range params.Versions {
		out = append(out, doupplugin.NotesReleaseNote{Version: v, URL: "https://example.com/" + v, Body: reply})
	}
	return out, nil
}
