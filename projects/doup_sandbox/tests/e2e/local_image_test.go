package e2e

import (
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// buildMarked builds a tiny local image, tagged tag, whose MARK env var is mark, & removes it once the test is done.
func buildMarked(t *testing.T, tag, mark string) {
	t.Helper()
	cmd := exec.Command("docker", "build", "--quiet", "--tag", tag, "-")
	cmd.Stdin = strings.NewReader("FROM " + image + "\nENV MARK=" + mark + "\n")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "docker build: %s", out)
	id := strings.TrimSpace(string(out))
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "--force", tag, id).Run() })
}

// localTag is a tag no registry has, unique to the test.
func localTag(t *testing.T) string {
	t.Helper()
	return "doup-sandbox-local-test/" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "-")) + ":dev"
}

// mark runs image in sandbox & returns its MARK.
func mark(t *testing.T, sandbox *doupsandbox.Sandbox, image string) string {
	t.Helper()
	result, err := sandbox.Run(timeout(t, time.Minute), doupsandbox.Spec{
		Image: image, Command: []string{"sh", "-c", `printf %s "$MARK"`},
	})
	require.NoError(t, err)
	return string(result.Stdout)
}

// Scenarios: "Image present" & "Run by local identity".
func TestRunALocalImageByItsIdentity(t *testing.T) {
	rt := open(t, noReaper)
	tag := localTag(t)
	buildMarked(t, tag, "one")

	id, ok, err := rt.LocalImage(timeout(t, time.Minute), tag)
	require.NoError(t, err)
	require.True(t, ok)
	assert.True(t, doupsandbox.IsLocalImageID(id), "%q is a sha256 content digest", id)

	assert.Equal(t, "one", mark(t, newSandbox(t, rt, nil), id))
}

// Scenario: "Image absent".
func TestLocalImageOfAnImageTheRuntimeHasNot(t *testing.T) {
	rt := open(t, noReaper)

	id, ok, err := rt.LocalImage(timeout(t, time.Minute), localTag(t))
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, id)
}

// Scenario: "Retagged".
func TestARetaggedImageHasANewIdentity(t *testing.T) {
	rt := open(t, noReaper)
	tag := localTag(t)
	buildMarked(t, tag, "old")
	oldID, ok, err := rt.LocalImage(timeout(t, time.Minute), tag)
	require.NoError(t, err)
	require.True(t, ok)

	buildMarked(t, tag, "new")
	newID, ok, err := rt.LocalImage(timeout(t, time.Minute), tag)
	require.NoError(t, err)
	require.True(t, ok)
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "--force", oldID).Run() })

	assert.NotEqual(t, oldID, newID)
	sandbox := newSandbox(t, rt, nil)
	assert.Equal(t, "new", mark(t, sandbox, newID))

	// The old image may have been removed as it lost its tag (eg: by the containerd image store), but its identity
	// must never run the new image.
	result, err := sandbox.Run(timeout(t, time.Minute), doupsandbox.Spec{
		Image: oldID, Command: []string{"sh", "-c", `printf %s "$MARK"`},
	})
	if err != nil {
		var pullErr *doupsandbox.ImagePullError
		require.ErrorAs(t, err, &pullErr)
	} else {
		assert.Equal(t, "old", string(result.Stdout))
	}
}

// Scenario: "Image removed".
func TestRunningARemovedLocalImageFailsWithoutPulling(t *testing.T) {
	rt := open(t, noReaper)
	tag := localTag(t)
	buildMarked(t, tag, "gone")
	id, ok, err := rt.LocalImage(timeout(t, time.Minute), tag)
	require.NoError(t, err)
	require.True(t, ok)
	docker(t, "rmi", "--force", tag, id)

	_, err = newSandbox(t, rt, nil).Run(timeout(t, time.Minute), doupsandbox.Spec{Image: id})
	var pullErr *doupsandbox.ImagePullError
	require.ErrorAs(t, err, &pullErr)
	assert.Equal(t, id, pullErr.Image)
}

// Scenarios: "Labelled image" & "Local identity" (on Docker, from the image's config).
func TestImageLabels(t *testing.T) {
	rt := open(t, noReaper)
	tag := localTag(t)
	cmd := exec.Command("docker", "build", "--quiet", "--tag", tag,
		"--label", "dev.doup.notes.github=ghcr.io/acme/notes-github@sha256:"+strings.Repeat("ab", 32), "-")
	cmd.Stdin = strings.NewReader("FROM " + image + "\n")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "docker build: %s", out)
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", "--force", tag).Run() })

	labels, err := rt.ImageLabels(timeout(t, time.Minute), tag)
	require.NoError(t, err)
	assert.Equal(t, "ghcr.io/acme/notes-github@sha256:"+strings.Repeat("ab", 32), labels["dev.doup.notes.github"])

	id, ok, err := rt.LocalImage(timeout(t, time.Minute), tag)
	require.NoError(t, err)
	require.True(t, ok)
	byID, err := rt.ImageLabels(timeout(t, time.Minute), id)
	require.NoError(t, err)
	assert.Equal(t, labels, byID)
}
