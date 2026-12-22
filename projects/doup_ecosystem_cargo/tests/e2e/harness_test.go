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
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/require"
)

var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-cargo-")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, exe("plugin"))
	cmd := exec.Command("go", "build", "-ldflags", "-X main.workspace=.", "-o", binary, "../../cmd")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	code := 1
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
	} else {
		code = m.Run()
	}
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

// crates is a fake crates.io: a sparse index & the web API, by path.
func crates(t *testing.T, files map[string]string) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := files[r.URL.Path]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(server.Close)
	return server
}

func index(versions ...string) string {
	var b strings.Builder
	for _, v := range versions {
		fmt.Fprintf(&b, "{\"name\":\"x\",\"vers\":%q,\"yanked\":false}\n", v)
	}
	return b.String()
}

func TestInvalidConfig(t *testing.T) {
	c := start(t, t.TempDir(), nil, "CRATES_IO_INDEX=sparse+https://x", "CARGO_REGISTRIES_CORP_TOKEN=bad token")
	ctx := t.Context()
	doc, err := c.Discover(ctx)
	require.NoError(t, err)
	require.JSONEq(t, sdk.EcosystemDocumentJSON, string(doc))
	dep := sdk.Dependency{Name: "serde", Occurrences: []sdk.Occurrence{}}
	_, a := c.DiscoverDeps(ctx)
	_, b := c.LookupVersions(ctx, sdk.LookupVersionsParams{Dependency: dep})
	_, d := c.FetchReleaseNotes(ctx, sdk.EcosystemFetchReleaseNotesParams{Dependency: dep})
	_, e := c.ResolveSources(ctx, sdk.ResolveSourcesParams{Dependency: dep, Versions: []string{"1.0.0"}})
	f := c.ApplyUpdates(ctx, sdk.ApplyUpdatesParams{Dependency: dep})
	for _, err := range []error{a, b, d, e, f} {
		require.ErrorIs(t, err, sdk.ErrInvalidConfig)
		require.NotContains(t, err.Error(), "bad token")
	}
}

// exe is name as an executable's file name, with .exe on Windows, which won't run a binary without it.
func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
