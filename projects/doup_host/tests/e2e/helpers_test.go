package e2e

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
)

// The fixture plugin's images (see fixture/main.go), built by TestMain, & the images the tests also use.
const (
	ecosystemImage = "doup-host-fixture-ecosystem:test"
	platformImage  = "doup-host-fixture-platform:test"
	notesImage     = "doup-host-fixture-notes:test"
	// labelledImage is the ecosystem image, declaring the notes image as its notes plugin `fixture`.
	labelledImage = "doup-host-fixture-ecosystem-notes:test"
	// proxyImage is built by `task build:doup_proxy:image`, which `task test:e2e` runs first.
	proxyImage = douphost.DefaultProxyRepository + ":" + douphost.DefaultVersion
	toolImage  = "docker.io/library/busybox:stable"
)

func TestMain(m *testing.M) {
	if err := exec.Command("docker", "info").Run(); err == nil && !dockerDisabled() {
		if err := buildFixture(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
	}
	os.Exit(m.Run())
}

// buildFixture builds fixture/main.go for linux on the host's architecture, into one FROM scratch image per role, &
// an ecosystem image labelled with the notes image's local ID as its notes plugin `fixture`.
func buildFixture() error {
	dir, err := os.MkdirTemp("", "doup-host-fixture-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	cmd := exec.Command("go", "build", "-trimpath", "-o", filepath.Join(dir, "fixture"), "./fixture")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("building the fixture: %w: %s", err, out)
	}
	build := func(image, role string, args ...string) (string, error) {
		dockerfile := fmt.Sprintf("FROM scratch\nCOPY fixture /fixture\nENTRYPOINT [\"/fixture\", %q]\n", role)
		cmd := exec.Command("docker", append(append([]string{"build", "--quiet", "--tag", image}, args...),
			"--file", "-", dir)...)
		cmd.Stdin = strings.NewReader(dockerfile)
		out, err := cmd.CombinedOutput()
		if err != nil {
			return "", fmt.Errorf("building %s: %w: %s", image, err, out)
		}
		return strings.TrimSpace(string(out)), nil
	}
	for image, role := range map[string]string{ecosystemImage: "ecosystem", platformImage: "platform"} {
		if _, err := build(image, role); err != nil {
			return err
		}
	}
	id, err := build(notesImage, "notes")
	if err != nil {
		return err
	}
	_, err = build(labelledImage, "ecosystem", "--label", douphost.NotesLabelPrefix+"fixture="+id)
	return err
}

// open is a Docker runtime closed once the test is done, which then checks nothing of its session was left behind.
// Without a daemon the test is skipped, unless CI is set.
func open(t *testing.T) *doupsandbox.Runtime {
	t.Helper()
	skipIfDockerDisabled(t)
	rt, err := doupsandbox.OpenDocker(t.Context(), doupsandbox.DockerOptions{
		Reaper: doupsandbox.ReaperOptions{Disabled: true},
	})
	var unreachable *doupsandbox.DaemonUnreachableError
	if errors.As(err, &unreachable) {
		if os.Getenv("CI") != "" {
			t.Fatal(err)
		}
		t.Skip(err)
	}
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, rt.Close(context.Background()))
		assertNothingLeft(t, rt.Session())
	})
	return rt
}

func assertNothingLeft(t *testing.T, session string) {
	t.Helper()
	filter := "label=" + doupsandbox.SessionLabel + "=" + session
	assert.Empty(t, docker(t, "ps", "-aq", "--filter", filter), "containers left behind")
	assert.Empty(t, docker(t, "network", "ls", "-q", "--filter", filter), "networks left behind")
}

// running are the images of the running containers of a runtime's session.
func running(t *testing.T, rt *doupsandbox.Runtime) []string {
	t.Helper()
	return docker(t, "ps", "--filter", "label="+doupsandbox.SessionLabel+"="+rt.Session(), "--format", "{{.Image}}")
}

func requireProxyImage(t *testing.T) {
	t.Helper()
	skipIfDockerDisabled(t)
	if err := exec.Command("docker", "image", "inspect", proxyImage).Run(); err != nil {
		if os.Getenv("CI") != "" {
			t.Fatalf("%s is missing, run `task build:doup_proxy:image`: %v", proxyImage, err)
		}
		t.Skipf("%s is missing, run `task build:doup_proxy:image`", proxyImage)
	}
}

// docker runs the docker CLI, returning the lines it printed.
func docker(t *testing.T, args ...string) []string {
	t.Helper()
	out, err := exec.Command("docker", args...).Output()
	require.NoError(t, err, "docker %v", args)
	return strings.Fields(string(out))
}

func timeout(t *testing.T, d time.Duration) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), d)
	t.Cleanup(cancel)
	return ctx
}

// record is a log record a capture got, with the span context it was logged in.
type record struct {
	Level   slog.Level
	Message string
	Attrs   map[string]any
	Span    trace.SpanContext
}

// capture is a slog.Handler keeping every record, groups flattened into dotted keys.
type capture struct {
	mu      *sync.Mutex
	records *[]record
	attrs   []slog.Attr
}

func newCapture() (*slog.Logger, *capture) {
	c := &capture{mu: &sync.Mutex{}, records: &[]record{}}
	return slog.New(c), c
}

func (c *capture) Enabled(context.Context, slog.Level) bool { return true }

func (c *capture) Handle(ctx context.Context, r slog.Record) error {
	attrs := map[string]any{}
	var add func(prefix string, a slog.Attr)
	add = func(prefix string, a slog.Attr) {
		v := a.Value.Resolve()
		if v.Kind() == slog.KindGroup {
			for _, inner := range v.Group() {
				add(prefix+a.Key+".", inner)
			}
			return
		}
		attrs[prefix+a.Key] = v.Any()
	}
	for _, a := range c.attrs {
		add("", a)
	}
	r.Attrs(func(a slog.Attr) bool { add("", a); return true })
	c.mu.Lock()
	defer c.mu.Unlock()
	*c.records = append(*c.records, record{r.Level, r.Message, attrs, trace.SpanContextFromContext(ctx)})
	return nil
}

func (c *capture) WithAttrs(attrs []slog.Attr) slog.Handler {
	out := *c
	out.attrs = append(append([]slog.Attr{}, c.attrs...), attrs...)
	return &out
}

func (c *capture) WithGroup(string) slog.Handler { return c }

func (c *capture) all() []record {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]record{}, *c.records...)
}

// find returns the records matching keep.
func (c *capture) find(keep func(record) bool) []record {
	var out []record
	for _, r := range c.all() {
		if keep(r) {
			out = append(out, r)
		}
	}
	return out
}

// wait waits for a record matching keep.
func (c *capture) wait(t *testing.T, keep func(record) bool) record {
	t.Helper()
	var found []record
	require.Eventually(t, func() bool { found = c.find(keep); return len(found) > 0 }, 10*time.Second,
		20*time.Millisecond, "no such record")
	return found[0]
}

// text is every record as text, to check what never shows up in the logs.
func (c *capture) text() string {
	b, _ := json.Marshal(c.all())
	return string(b)
}

// world is a host on a runtime of its own, logging to a capture.
type world struct {
	rt   *doupsandbox.Runtime
	host *douphost.Host
	logs *capture
	opts douphost.Options
}

func newWorld(t *testing.T, bot *doupconfig.DoupBotConfigFile, configure ...func(*douphost.Options)) *world {
	t.Helper()
	rt := open(t)
	logger, logs := newCapture()
	opts := douphost.Options{
		Runtime: rt, Bot: bot, CacheDir: t.TempDir(), TempDir: t.TempDir(), Logger: logger,
	}
	for _, f := range configure {
		f(&opts)
	}
	host, err := douphost.New(t.Context(), opts)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, host.Close(context.Background())) })
	return &world{rt: rt, host: host, logs: logs, opts: opts}
}

func (w *world) ecosystem(t *testing.T, spec douphost.PluginSpec) *douphost.Ecosystem {
	t.Helper()
	if spec.Image == "" {
		spec.Image = ecosystemImage
	}
	e, err := w.host.LoadEcosystem(timeout(t, 5*time.Minute), spec)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, e.Close(context.Background())) })
	return e
}

func (w *world) platform(t *testing.T, spec douphost.PluginSpec) *douphost.Platform {
	t.Helper()
	if spec.Image == "" {
		spec.Image = platformImage
	}
	p, err := w.host.LoadPlatform(timeout(t, 5*time.Minute), spec)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, p.Close(context.Background())) })
	return p
}

func startEco(t *testing.T, e *douphost.Ecosystem, ws douphost.Workspace) *douphost.EcosystemContainer {
	t.Helper()
	c, err := e.Start(timeout(t, 5*time.Minute), ws)
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, c.Close(context.Background())) })
	return c
}

func startPlatform(t *testing.T, p *douphost.Platform) *douphost.PlatformContainer {
	t.Helper()
	c, err := p.Start(timeout(t, 5*time.Minute))
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, c.Close(context.Background())) })
	return c
}

// cmd is a fixture command, see fixture/main.go.
type cmd map[string]any

func (c cmd) String() string {
	b, _ := json.Marshal(map[string]any(c))
	return string(b)
}

// dep is a dependency the fixture runs c for.
func dep(c cmd) doupplugin.Dependency {
	return doupplugin.Dependency{Name: c.String(), Occurrences: []doupplugin.Occurrence{}, CurrentVersion: "0.0.0"}
}

// do runs c in an ecosystem container, through lookupVersions, returning its reply.
func do(t *testing.T, c *douphost.EcosystemContainer, command cmd) (string, error) {
	t.Helper()
	versions, err := c.LookupVersions(timeout(t, 2*time.Minute), dep(command))
	if err != nil {
		return "", err
	}
	return versions.Next, nil
}

// mustDo is do, failing the test on an error.
func mustDo(t *testing.T, c *douphost.EcosystemContainer, command cmd) string {
	t.Helper()
	reply, err := do(t, c, command)
	require.NoError(t, err)
	return reply
}

// apply runs c in a writable ecosystem container, through applyUpdates, returning its reply, written to the
// workspace's file out.
func apply(t *testing.T, c *douphost.EcosystemContainer, ws, out string, command cmd) (string, error) {
	t.Helper()
	if err := c.ApplyUpdates(timeout(t, 5*time.Minute), dep(command), out); err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(ws, out))
	require.NoError(t, err)
	return string(b), nil
}

// workspace is a dir owned by the user running the tests.
func workspace(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "workspace")
	require.NoError(t, os.Mkdir(dir, 0o755))
	return dir
}

// upstream is an HTTP server on every address of the host, standing in for a plugin's upstreams.
type upstream struct {
	// addr is the host's address on docker's default bridge, with the server's port, which containers can reach.
	addr string
	// ip is addr's IP, to allow it explicitly, as the proxy denies addresses that aren't public otherwise.
	ip string

	mu   sync.Mutex
	hits map[string][]http.Header
}

func newUpstream(t *testing.T) *upstream {
	t.Helper()
	skipIfDockerDisabled(t)
	listener, err := net.Listen("tcp", ":0")
	require.NoError(t, err)
	u := &upstream{hits: map[string][]http.Header{}}
	server := &http.Server{ReadHeaderTimeout: time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter,
		r *http.Request,
	) {
		u.mu.Lock()
		u.hits[r.URL.Path] = append(u.hits[r.URL.Path], r.Header.Clone())
		u.mu.Unlock()
		w.Header().Set("Cache-Control", "public, max-age=600")
		_, _ = w.Write([]byte("hello from " + r.URL.Path))
	})}
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() { _ = server.Close() })
	gateway := docker(t, "network", "inspect", "bridge", "--format", "{{range .IPAM.Config}}{{println .Gateway}}{{end}}")
	require.NotEmpty(t, gateway)
	u.ip = gateway[0]
	u.addr = net.JoinHostPort(u.ip, strconv.Itoa(listener.Addr().(*net.TCPAddr).Port))
	return u
}

func (u *upstream) url(path string) string { return "http://" + u.addr + path }

func (u *upstream) requests(path string) []http.Header {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]http.Header{}, u.hits[path]...)
}

// allowing is a plugin network allowing only the upstream.
func (u *upstream) allowing() *doupconfig.PluginNetwork {
	return &doupconfig.PluginNetwork{Allow: []string{u.ip}}
}

// chownTo makes dir owned by uid, with a busybox tool granted CHOWN, & owned by the test's user again once the test
// is done, so it can be removed.
func chownTo(t *testing.T, rt *doupsandbox.Runtime, dir string, uid int) {
	t.Helper()
	chown := func(owner int) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
		defer cancel()
		sandbox, err := rt.NewSandbox(ctx, doupsandbox.SandboxSpec{})
		require.NoError(t, err)
		defer func() { _ = sandbox.Close(context.Background()) }()
		_, err = sandbox.Run(ctx, doupsandbox.Spec{
			Image: toolImage, User: "0", Capabilities: []string{"CHOWN"},
			Mounts:  []doupsandbox.Mount{{Source: dir, Target: "/w"}},
			Command: []string{"chown", "-R", fmt.Sprintf("%d:%d", owner, owner), "/w"},
		})
		require.NoError(t, err)
	}
	chown(uid)
	// Registered after open's cleanup, so it runs first, while the runtime is open.
	t.Cleanup(func() { chown(os.Getuid()) })
}
