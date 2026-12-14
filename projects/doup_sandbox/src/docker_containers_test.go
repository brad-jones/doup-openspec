package src

import (
	"archive/tar"
	"bytes"
	"io"
	"testing"

	ctypes "github.com/moby/moby/api/types/container"
	"github.com/moby/moby/api/types/mount"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreateOptions(t *testing.T) {
	spec := &Spec{
		Image:        "busybox:stable",
		Entrypoint:   []string{"sh"},
		Command:      []string{"-c", "true"},
		Env:          []string{"A=2"},
		WorkingDir:   "/workspace",
		User:         "1000:1000",
		Capabilities: []string{"CHOWN"},
		Mounts: []Mount{
			{Source: "/host/work", Target: "/workspace"},
			{Source: "/host/init", Target: "/init", ReadOnly: true},
		},
	}
	sandbox := dockerNetwork("doup-abc")

	for name, tc := range map[string]struct {
		at      placement
		network string
	}{
		"a job":       {at: placement{role: roleJob, network: sandbox}, network: "doup-abc"},
		"a process":   {at: placement{role: roleProcess, network: sandbox, stdin: true}, network: "doup-abc"},
		"the gateway": {at: placement{role: roleGateway, stdin: true}, network: "bridge"},
	} {
		t.Run(name, func(t *testing.T) {
			options := createOptions(spec, tc.at, "s1")
			config, host := options.Config, options.HostConfig

			assert.Regexp(t, `^doup-`+string(tc.at.role)+`-[0-9a-f]{12}$`, options.Name)
			assert.Equal(t, "busybox:stable", config.Image)
			assert.Equal(t, []string{"sh"}, config.Entrypoint)
			assert.Equal(t, []string{"-c", "true"}, config.Cmd)
			assert.Equal(t, []string{"A=2"}, config.Env)
			assert.Equal(t, "/workspace", config.WorkingDir)
			assert.Equal(t, "1000:1000", config.User)
			assert.Equal(t, map[string]string{ManagedLabel: "true", SessionLabel: "s1", roleLabel: string(tc.at.role)},
				config.Labels)
			assert.Equal(t, tc.at.stdin, config.OpenStdin)
			assert.Equal(t, tc.at.stdin, config.AttachStdin)
			assert.Equal(t, tc.at.stdin, config.StdinOnce)

			assert.Equal(t, ctypes.NetworkMode(tc.network), host.NetworkMode)
			assert.Equal(t, []string{"ALL"}, host.CapDrop)
			assert.Equal(t, []string{"CHOWN"}, host.CapAdd)
			assert.Equal(t, []string{"no-new-privileges"}, host.SecurityOpt)
			assert.False(t, host.Privileged)
			assert.False(t, host.ReadonlyRootfs)
			assert.Equal(t, []mount.Mount{
				{Type: mount.TypeBind, Source: "/host/work", Target: "/workspace"},
				{Type: mount.TypeBind, Source: "/host/init", Target: "/init", ReadOnly: true},
			}, host.Mounts)
		})
	}

	readOnly := createOptions(&Spec{Image: "proxy", ReadOnlyRoot: true}, placement{role: roleGateway}, "s1")
	assert.True(t, readOnly.HostConfig.ReadonlyRootfs)
	assert.Empty(t, readOnly.HostConfig.CapAdd)
}

func TestFilesArchive(t *testing.T) {
	archive, err := filesArchive([]File{
		{Path: "/etc/doup/ca.pem", Content: []byte("pem"), Mode: 0o644},
		{Path: "/bin/probe", Content: []byte("elf"), Mode: 0o755},
	})
	require.NoError(t, err)

	type entry struct {
		name    string
		kind    byte
		mode    int64
		uid     int
		gid     int
		content string
	}
	var entries []entry
	reader := tar.NewReader(bytes.NewReader(archive))
	for {
		header, err := reader.Next()
		if err == io.EOF {
			break
		}
		require.NoError(t, err)
		content, err := io.ReadAll(reader)
		require.NoError(t, err)
		entries = append(entries, entry{header.Name, header.Typeflag, header.Mode, header.Uid, header.Gid, string(content)})
	}
	assert.Equal(t, []entry{
		{"bin/", tar.TypeDir, 0o755, 0, 0, ""},
		{"etc/", tar.TypeDir, 0o755, 0, 0, ""},
		{"etc/doup/", tar.TypeDir, 0o755, 0, 0, ""},
		{"etc/doup/ca.pem", tar.TypeReg, 0o644, 0, 0, "pem"},
		{"bin/probe", tar.TypeReg, 0o755, 0, 0, "elf"},
	}, entries)
}
