package e2e

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"testing"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// image is built by `task plugins:build:image PLUGIN=platform/github`, which `task test:e2e` runs first.
const image = "ghcr.io/brad-jones/doup-openspec/platform-github:" + douphost.DefaultVersion

// startImage runs the plugin's image through the real host, offline, with with as its config. Without a daemon or the
// image, the test is skipped, unless CI is set.
func startImage(t *testing.T, with map[string]any) *douphost.PlatformContainer {
	t.Helper()
	skipIfDockerDisabled(t)
	skip := t.Skip
	if os.Getenv("CI") != "" {
		skip = t.Fatal
	}
	rt, err := doupsandbox.OpenDocker(t.Context(), doupsandbox.DockerOptions{
		Reaper: doupsandbox.ReaperOptions{Disabled: true},
	})
	var unreachable *doupsandbox.DaemonUnreachableError
	if errors.As(err, &unreachable) {
		skip(err)
	}
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, rt.Close(context.Background())) })
	if err := exec.Command("docker", "image", "inspect", image).Run(); err != nil {
		skip(image + " isn't built, run `pixi run -- task plugins:build:image PLUGIN=platform/github`")
	}

	host, err := douphost.New(t.Context(), douphost.Options{Runtime: rt, TempDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, host.Close(context.Background())) })
	platform, err := host.LoadPlatform(t.Context(), douphost.PluginSpec{
		Name:    "github",
		Image:   image,
		With:    with,
		Network: &doupconfig.PluginNetwork{Disabled: true},
	})
	require.NoError(t, err)
	container, err := platform.Start(t.Context())
	require.NoError(t, err)
	return container
}

// The image starts, reads its config from its env, speaks JSON-RPC & maps a failed request onto a plugin error.
func TestImageWithValidConfig(t *testing.T) {
	container := startImage(t, map[string]any{"github_repository": "acme/app", "github_token": "abc"})
	_, err := container.ListOpenPrs(t.Context(), "doup/")
	var pluginErr *douphost.PluginError
	require.ErrorAs(t, err, &pluginErr)
	assert.Equal(t, douphost.KindHTTP, pluginErr.Kind, "offline, so the request can't be sent: %v", err)
}

func TestImageWithInvalidConfig(t *testing.T) {
	container := startImage(t, map[string]any{"github_repository": "acme"})
	_, err := container.ListOpenPrs(t.Context(), "doup/")
	var pluginErr *douphost.PluginError
	require.ErrorAs(t, err, &pluginErr)
	assert.Equal(t, douphost.KindInvalidConfig, pluginErr.Kind)
	assert.Len(t, pluginErr.Causes, 2)
}
