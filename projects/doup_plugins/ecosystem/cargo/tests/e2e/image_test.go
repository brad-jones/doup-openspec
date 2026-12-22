package e2e

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"

	config "github.com/brad-jones/doup-openspec/projects/doup_config"
	host "github.com/brad-jones/doup-openspec/projects/doup_host"
	sandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/require"
)

const image = "ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:" + host.DefaultVersion

// TestImage runs the plugin's image through the host against the real crates.io, with the real Cargo of the default
// tool image refreshing the lock file. It needs the proxy image, the Rust image (pulled on demand) & the network.
func TestImage(t *testing.T) {
	skipIfDockerDisabled(t)
	skip := t.Skip
	if os.Getenv("CI") != "" {
		skip = t.Fatal
	}
	ctx := t.Context()
	rt, err := sandbox.OpenDocker(ctx, sandbox.DockerOptions{Reaper: sandbox.ReaperOptions{Disabled: true}})
	var unreachable *sandbox.DaemonUnreachableError
	if errors.As(err, &unreachable) {
		skip(err)
	}
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, rt.Close(context.Background())) })
	if err := exec.Command("docker", "image", "inspect", image).Run(); err != nil {
		skip("build the plugin image first: ", err)
	}

	label, err := exec.Command("docker", "image", "inspect", "--format", `{{index .Config.Labels "dev.doup.notes.github"}}`, image).
		Output()
	require.NoError(t, err)
	require.Regexp(t, `^(sha256:[0-9a-f]{64}|github@sha256:[0-9a-f]{64})$`, strings.TrimSpace(string(label)))

	h, err := host.New(ctx, host.Options{Runtime: rt, TempDir: t.TempDir(), CacheDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, h.Close(context.Background())) })

	const manifest = "[package]\nname = \"app\"\nversion = \"0.1.0\"\nedition = \"2021\"\n\n[dependencies]\nitoa = \"1\"\n"
	checkout := func() string {
		dir := t.TempDir()
		put(t, dir, "Cargo.toml", manifest)
		put(t, dir, "src/lib.rs", "")
		return dir
	}
	clone := checkout()
	// An old lock file, made by the same Cargo the plugin runs.
	cargo := fmt.Sprintf(
		"docker run --rm --user %d:%d -e HOME=/tmp -e CARGO_HOME=/tmp/cargo -v %s:/w -w /w docker.io/library/rust:1-slim "+
			"sh -c 'cargo generate-lockfile && cargo update --package itoa --precise 1.0.9'",
		os.Getuid(), os.Getgid(), clone,
	)
	out, err := exec.Command("sh", "-c", cargo).CombinedOutput()
	if err != nil {
		skip("can't make the fixture lock file: ", err, string(out))
	}
	require.Contains(t, read(t, clone, "Cargo.lock"), "name = \"itoa\"\nversion = \"1.0.9\"")

	plugin, err := h.LoadEcosystem(ctx, host.PluginSpec{
		Name:    "cargo",
		Image:   image,
		Network: &config.PluginNetwork{Allow: []string{"index.crates.io", "crates.io", "static.crates.io"}},
	})
	require.NoError(t, err)
	reader, err := plugin.Start(ctx, host.Workspace{Dir: clone, ReadOnly: true})
	require.NoError(t, err)
	deps, err := reader.DiscoverDeps(ctx)
	require.NoError(t, err)
	require.Len(t, deps, 1)
	require.Equal(t, "itoa", deps[0].Name)
	require.Equal(t, "1.0.9", deps[0].CurrentVersion)
	versions, err := reader.LookupVersions(ctx, deps[0])
	require.NoError(t, err)
	require.NotNil(t, versions)
	require.NotEqual(t, "1.0.9", versions.Next)
	require.NoError(t, reader.Close(ctx))

	good := checkout()
	put(t, good, "Cargo.lock", read(t, clone, "Cargo.lock"))
	writer, err := plugin.Start(ctx, host.Workspace{Dir: good})
	require.NoError(t, err)
	require.NoError(t, writer.ApplyUpdates(ctx, deps[0], versions.Next))
	require.NoError(t, writer.Close(ctx))
	require.Equal(t, manifest, read(t, good, "Cargo.toml"), "`1` already allows the target")
	require.Contains(t, read(t, good, "Cargo.lock"), "name = \"itoa\"\nversion = \""+versions.Next+"\"")
	require.Contains(t, read(t, clone, "Cargo.lock"), "version = \"1.0.9\"", "the clone is untouched")
}
