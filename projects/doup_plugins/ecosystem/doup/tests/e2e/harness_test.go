package e2e

import (
	"context"
	"fmt"
	"io"
	"log"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/stretchr/testify/require"
)

// binary is the plugin, built by TestMain for the machine running the tests, reading the workspace from its own working
// directory.
var binary string

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "doup-ecosystem-doup-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	binary = filepath.Join(dir, exe("plugin"))
	cmd := exec.Command("go", "build", "-trimpath", "-ldflags", "-X main.workspace=.", "-o", binary, "../../cmd")
	cmd.Env = append(os.Environ(), "CGO_ENABLED=0")
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	code := 1
	if err := cmd.Run(); err != nil {
		fmt.Fprintln(os.Stderr, "building the plugin:", err)
	} else {
		code = m.Run()
	}
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

type host struct{}

func (host) HostVersion(context.Context) (string, error)               { return "0.0.0-test", nil }
func (host) HostLog(context.Context, sdk.EcosystemHostLogParams) error { return nil }
func (host) HostRun(context.Context, sdk.HostRunParams) (sdk.RunOutput, error) {
	return sdk.RunOutput{}, sdk.ErrRunNotPermitted
}

type pipe struct {
	io.Reader
	io.WriteCloser
}

// start runs the plugin on the workspace dir, with the empty env & an empty docker config, & connects to it as the
// host does. It must exit successfully once the test ends & its stdin closes.
func start(t *testing.T, dir string) *sdk.EcosystemExportsClient {
	t.Helper()
	cmd := exec.Command(binary)
	cmd.Dir = dir
	cmd.Env = []string{"DOCKER_CONFIG=" + t.TempDir()}
	cmd.Stderr = os.Stderr
	in, err := cmd.StdinPipe()
	require.NoError(t, err)
	out, err := cmd.StdoutPipe()
	require.NoError(t, err)
	require.NoError(t, cmd.Start())
	var peer *sdk.EcosystemExportsClient
	conn := sdk.NewEcosystemPeer(pipe{out, in}, func(client *sdk.EcosystemExportsClient) sdk.EcosystemImports {
		peer = client
		return host{}
	})
	t.Cleanup(func() { _ = conn.Close(); require.NoError(t, cmd.Wait()) })
	return peer
}

// registryOf serves an in-memory registry over plain HTTP on loopback, which the plugin allows, & returns its host.
func registryOf(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(registry.New(registry.Logger(log.New(io.Discard, "", 0))))
	t.Cleanup(server.Close)
	return strings.TrimPrefix(server.URL, "http://")
}

// push pushes a random image with labels as ref (`host/repository:tag`) & returns its digest.
func push(t *testing.T, ref string, labels map[string]string) string {
	t.Helper()
	image, err := random.Image(64, 1)
	require.NoError(t, err)
	config, err := image.ConfigFile()
	require.NoError(t, err)
	config.Config.Labels = labels
	image, err = mutate.ConfigFile(image, config)
	require.NoError(t, err)
	tag, err := name.NewTag(ref)
	require.NoError(t, err)
	require.NoError(t, remote.Write(tag, image))
	digest, err := image.Digest()
	require.NoError(t, err)
	return digest.String()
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

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}
