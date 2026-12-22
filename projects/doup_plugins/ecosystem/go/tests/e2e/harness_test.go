package e2e

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

var binary string

// Stable releases in the fixture feed, newest first. TestDoupWorkspace adds the checkout's own release.
var (
	goReleases = []string{"go1.28.0", "go1.27.5", "go1.27.4"}
	releasesMu sync.Mutex
)

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-go-")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, exe("plugin"))
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dl/" {
			releasesMu.Lock()
			defer releasesMu.Unlock()
			feed := `[{"version":"go1.29rc1"}`
			for _, v := range goReleases {
				feed += fmt.Sprintf(`,{"version":%q,"stable":true}`, v)
			}
			_, _ = io.WriteString(w, feed+"]")
			return
		}
		if r.URL.Path == "/doc/devel/release" {
			_, _ = io.WriteString(w, `<main><p id="go1.27.4">earlier</p><p id="go1.27.5">patch notes</p></main>`)
			return
		}
		if r.URL.Path == "/doc/go1.28" {
			_, _ = io.WriteString(w, `<main><article>minor notes</article></main>`)
			return
		}
		http.NotFound(w, r)
	}))
	cmd := exec.Command(
		"go",
		"build",
		"-ldflags",
		"-X main.workspace=. -X main.goSite="+site.URL,
		"-o",
		binary,
		"../../cmd",
	)
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	code := 1
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
	site.Close()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type runner func(context.Context, sdk.RunRequest) (sdk.RunOutput, error)

func (r runner) HostVersion(context.Context) (string, error)               { return "test", nil }
func (r runner) HostLog(context.Context, sdk.EcosystemHostLogParams) error { return nil }
func (r runner) HostRun(ctx context.Context, params sdk.HostRunParams) (sdk.RunOutput, error) {
	if r == nil {
		return sdk.RunOutput{}, sdk.ErrRunNotPermitted
	}
	return r(ctx, params.Request)
}

type pipe struct {
	io.Reader
	io.WriteCloser
}

func start(t *testing.T, dir string, run runner, env ...string) *sdk.EcosystemExportsClient {
	t.Helper()
	cmd := exec.Command(binary)
	cmd.Dir = dir
	cmd.Env = append([]string{}, env...)
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	require.NoError(t, err)
	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	var peer *sdk.EcosystemExportsClient
	conn := sdk.NewEcosystemPeer(pipe{out, in}, func(client *sdk.EcosystemExportsClient) sdk.EcosystemImports {
		peer = client
		return run
	})
	t.Cleanup(func() { _ = conn.Close(); require.NoError(t, cmd.Wait()) })
	return peer
}

func put(t *testing.T, root, name, body string) {
	t.Helper()
	file := filepath.Join(root, name)
	require.NoError(t, os.MkdirAll(filepath.Dir(file), 0o755))
	require.NoError(t, os.WriteFile(file, []byte(body), 0o644))
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	require.NoError(t, err)
	return string(data)
}

func TestInvalidConfig(t *testing.T) {
	c := start(t, t.TempDir(), nil, "GOPROXY=direct", "GO_IMAGE=bad image", "GITHUB_TOKEN=ignored token")
	ctx := t.Context()
	doc, err := c.Discover(ctx)
	require.NoError(t, err)
	require.JSONEq(t, sdk.EcosystemDocumentJSON, string(doc))
	dep := sdk.Dependency{Name: "go", Occurrences: []sdk.Occurrence{}}
	_, a := c.DiscoverDeps(ctx)
	_, b := c.LookupVersions(ctx, sdk.LookupVersionsParams{Dependency: dep})
	_, d := c.FetchReleaseNotes(ctx, sdk.EcosystemFetchReleaseNotesParams{Dependency: dep})
	e := c.ApplyUpdates(ctx, sdk.ApplyUpdatesParams{Dependency: dep})
	_, f := c.ResolveSources(ctx, sdk.ResolveSourcesParams{Dependency: dep, Versions: []string{"1.28.0"}})
	for _, err := range []error{a, b, d, e, f} {
		require.ErrorIs(t, err, sdk.ErrInvalidConfig)
		require.ErrorContains(t, err, "GO_IMAGE")
		require.NotContains(t, err.Error(), "GITHUB_TOKEN")
		require.NotContains(t, err.Error(), "bad image")
	}
}

// exe is name as an executable's file name, with .exe on Windows, which won't run a binary without it.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
