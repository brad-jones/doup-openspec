package e2e

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const image = "ghcr.io/brad-jones/doup-openspec/ecosystem-javascript:0.0.0-dev"

// The image is built by `task plugins:build:image PLUGIN=ecosystem/javascript`.
func TestImage(t *testing.T) {
	skipIfNoDocker(t)
	label, err := exec.Command("docker", "image", "inspect", "--format", `{{index .Config.Labels "dev.doup.notes.github"}}`, image).
		Output()
	if err != nil {
		if os.Getenv("CI") != "" {
			t.Fatal("build the plugin image first: ", err)
		}
		t.Skip("build the plugin image first: ", err)
	}
	require.True(t, strings.HasPrefix(string(label), "sha256:") || strings.Contains(string(label), "@sha256:"),
		"the GitHub notes plugin is declared pinned by digest or image ID: %q", label)

	run := exec.Command("docker", "run", "--rm", "-i", image)
	run.Stdin = strings.NewReader("")
	out, err := run.CombinedOutput()
	require.NoError(t, err, string(out))
}
