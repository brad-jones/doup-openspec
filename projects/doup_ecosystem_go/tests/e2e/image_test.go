package e2e

import (
	"context"
	"errors"
	"net"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"

	config "github.com/brad-jones/doup-openspec/projects/doup_config"
	host "github.com/brad-jones/doup-openspec/projects/doup_host"
	sandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/require"
)

const (
	image      = "ghcr.io/brad-jones/doup-openspec/ecosystem-go:" + host.DefaultVersion
	notesImage = "ghcr.io/brad-jones/doup-openspec/notes-github:" + host.DefaultVersion
)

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
	notesID, err := exec.Command("docker", "image", "inspect", "--format", "{{.Id}}", notesImage).Output()
	if err != nil {
		skip("build the notes plugin image first: ", err)
	}
	require.Equal(t, strings.TrimSpace(string(notesID)), strings.TrimSpace(string(label)))
	h, err := host.New(ctx, host.Options{Runtime: rt, TempDir: t.TempDir(), CacheDir: t.TempDir()})
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, h.Close(context.Background())) })
	r := registry{}
	sums := ""
	for _, v := range []string{"v1.0.0", "v1.1.0"} {
		sums += r.publish(
			t,
			"example.org/lib",
			v,
			"module example.org/lib\n\ngo 1.24.0\n",
			map[string]string{"lib.go": "package lib\n"},
		)
	}
	server := httptest.NewUnstartedServer(r)
	require.NoError(t, server.Listener.Close())
	server.Listener, err = net.Listen("tcp", ":0")
	require.NoError(t, err)
	server.Start()
	defer server.Close()
	gateway, err := exec.Command("docker", "network", "inspect", "bridge", "--format", "{{(index .IPAM.Config 0).Gateway}}").
		Output()
	require.NoError(t, err)
	ip := strings.TrimSpace(string(gateway))
	_, port, err := net.SplitHostPort(server.Listener.Addr().String())
	require.NoError(t, err)
	source := "http://" + net.JoinHostPort(ip, port)
	const manifest = "module app\n\ngo 1.27.5\n\nrequire example.org/lib v1.0.0\n"
	checkout := func() string {
		dir := t.TempDir()
		put(t, dir, "go.mod", manifest)
		put(t, dir, "go.sum", sums)
		put(t, dir, "app.go", "package app\nimport _ \"example.org/lib\"\n")
		return dir
	}
	clone := checkout()
	open := func(name string, network *config.PluginNetwork) *host.Ecosystem {
		e, err := h.LoadEcosystem(
			ctx,
			host.PluginSpec{Name: name, Image: image, Network: network, With: map[string]any{"goproxy": source}},
		)
		require.NoError(t, err)
		return e
	}
	offline, err := open(
		"offline",
		&config.PluginNetwork{Disabled: true},
	).Start(ctx, host.Workspace{Dir: clone, ReadOnly: true})
	require.NoError(t, err)
	deps, err := offline.DiscoverDeps(ctx)
	require.NoError(t, err)
	require.Len(t, deps, 2)
	require.Equal(t, "example.org/lib", deps[0].Name)
	require.NoError(t, offline.Close(ctx))
	goPlugin := open("go", &config.PluginNetwork{Allow: []string{ip}})
	reader, err := goPlugin.Start(ctx, host.Workspace{Dir: clone, ReadOnly: true})
	require.NoError(t, err)
	vs, err := reader.LookupVersions(ctx, deps[0])
	require.NoError(t, err)
	require.Equal(t, "v1.1.0", vs.Next)
	require.NoError(t, reader.Close(ctx))
	good, bad := checkout(), checkout()
	apply := func(dir string) error {
		writer, err := goPlugin.Start(ctx, host.Workspace{Dir: dir})
		require.NoError(t, err)
		err = writer.ApplyUpdates(ctx, deps[0], vs.Next)
		require.NoError(t, writer.Close(ctx))
		return err
	}
	require.NoError(t, apply(good))
	put(t, bad, "go.mod", "module other\n")
	require.Error(t, apply(bad))
	require.Equal(t, manifest, read(t, clone, "go.mod"))
	require.Equal(t, strings.Replace(manifest, "v1.0.0", "v1.1.0", 1), read(t, good, "go.mod"))
}
