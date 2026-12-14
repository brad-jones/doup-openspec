package src

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Scenarios: "Relative mount", "Bad env entry", "Files on a read-only root", "NET_RAW asked for".
func TestNormalizedRejectsInvalidDescriptions(t *testing.T) {
	for name, tc := range map[string]struct {
		spec   Spec
		naming string
	}{
		"no image":                  {spec: Spec{Image: "  "}, naming: "image"},
		"env without =":             {spec: Spec{Image: "busybox", Env: []string{"FOO"}}, naming: `"FOO"`},
		"env without key":           {spec: Spec{Image: "busybox", Env: []string{"=foo"}}, naming: `"=foo"`},
		"relative mount source":     {spec: Spec{Image: "busybox", Mounts: []Mount{{Source: "./workspace", Target: "/w"}}}, naming: "./workspace"},
		"relative mount target":     {spec: Spec{Image: "busybox", Mounts: []Mount{{Source: "/w", Target: "w"}}}, naming: `"w"`},
		"relative working dir":      {spec: Spec{Image: "busybox", WorkingDir: "work"}, naming: `"work"`},
		"relative file path":        {spec: Spec{Image: "busybox", Files: []File{{Path: "etc/x"}}}, naming: "etc/x"},
		"file at the root":          {spec: Spec{Image: "busybox", Files: []File{{Path: "/"}}}, naming: `"/"`},
		"file with a setuid mode":   {spec: Spec{Image: "busybox", Files: []File{{Path: "/x", Mode: fs.ModeSetuid | 0o755}}}, naming: `"/x"`},
		"files on a read-only root": {spec: Spec{Image: "busybox", ReadOnlyRoot: true, Files: []File{{Path: "/x"}}}, naming: "read-only root"},
		"NET_RAW":                   {spec: Spec{Image: "busybox", Capabilities: []string{"NET_RAW"}}, naming: "NET_RAW"},
		"cap_net_admin":             {spec: Spec{Image: "busybox", Capabilities: []string{"cap_net_admin"}}, naming: "cap_net_admin"},
		"ALL":                       {spec: Spec{Image: "busybox", Capabilities: []string{"all"}}, naming: `"all"`},
		"not a capability":          {spec: Spec{Image: "busybox", Capabilities: []string{"chown me"}}, naming: "chown me"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := tc.spec.normalized()
			var invalid *InvalidSpecError
			require.ErrorAs(t, err, &invalid)
			assert.Contains(t, invalid.Error(), tc.naming)
		})
	}
}

func TestNormalized(t *testing.T) {
	spec := Spec{
		Image:        "busybox",
		Env:          []string{"A=1", "B=2", "A=2"},
		Capabilities: []string{"chown", "CAP_SETUID", " cap_setgid "},
		Files:        []File{{Path: "/etc/doup/../doup/ca.pem", Content: []byte("pem")}, {Path: "/bin/x", Mode: 0o755}},
	}
	out, err := spec.normalized()
	require.NoError(t, err)
	// Scenario: "Repeated key".
	assert.Equal(t, []string{"A=2", "B=2"}, out.Env)
	assert.Equal(t, []string{"CHOWN", "SETUID", "SETGID"}, out.Capabilities)
	assert.Equal(
		t,
		[]File{{Path: "/etc/doup/ca.pem", Content: []byte("pem"), Mode: 0o644}, {Path: "/bin/x", Mode: 0o755}},
		out.Files,
	)
	// The caller's spec is left alone.
	assert.Equal(t, []string{"A=1", "B=2", "A=2"}, spec.Env)
	assert.Equal(t, "/etc/doup/../doup/ca.pem", spec.Files[0].Path)
	assert.Equal(t, fs.FileMode(0), spec.Files[0].Mode)
}

func TestDedupeEnvKeepsTheLastValueAtTheFirstPosition(t *testing.T) {
	assert.Nil(t, dedupeEnv(nil))
	assert.Equal(t, []string{"A=3", "B=2", "C=x=y"}, dedupeEnv([]string{"A=1", "B=2", "A=3", "C=x=y"}))
}
