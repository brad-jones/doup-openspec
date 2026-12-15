package tests

import (
	"os/exec"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// unlockedRepository is where the fixture is tagged for these tests. `.invalid` never resolves, so a pull would fail.
const unlockedRepository = "doup-host-unlocked.invalid/fixture"

// tagFixture tags the ecosystem fixture as unlockedRepository:tag, until the test is done.
func tagFixture(t *testing.T, tag string) string {
	t.Helper()
	ref := unlockedRepository + ":" + tag
	require.NoError(t, exec.Command("docker", "tag", ecosystemImage, ref).Run())
	t.Cleanup(func() { _ = exec.Command("docker", "rmi", ref).Run() })
	return ref
}

// Scenario: Locally built image.
func TestUnlockedLocallyBuiltImage(t *testing.T) {
	w := newWorld(t, nil)
	ref := tagFixture(t, "dev")
	plugin := &doupconfig.DoupRepoPlugin{Use: ref, Network: offline}

	spec, err := w.host.ResolveUnlocked(timeout(t, time.Minute), plugin, nil)
	require.NoError(t, err)
	assert.True(t, doupsandbox.IsLocalImageID(spec.Image), "%q is a local image ID", spec.Image)
	assert.Equal(t, spec.Image, spec.Digest)

	c := startEco(t, w.ecosystem(t, spec), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	assert.Equal(t, "", mustDo(t, c, cmd{"cmd": "ls", "path": "/workspace"}), "the plugin runs")
}

// Scenario: Tag not present.
func TestUnlockedTagNotPresent(t *testing.T) {
	w := newWorld(t, nil)
	plugin := &doupconfig.DoupRepoPlugin{Use: unlockedRepository + ":absent"}

	_, err := w.host.ResolveUnlocked(timeout(t, time.Minute), plugin, nil)
	var notLocked *douphost.NotLockedError
	require.ErrorAs(t, err, &notLocked)
	assert.Equal(t, "fixture", notLocked.Plugin)
	assert.Empty(t, running(t, w.rt))
}

// Scenario: Range without a lock.
func TestUnlockedRangeWithoutALock(t *testing.T) {
	w := newWorld(t, nil)
	tagFixture(t, "1.0.0")

	_, err := w.host.ResolveUnlocked(timeout(t, time.Minute),
		&doupconfig.DoupRepoPlugin{Use: unlockedRepository + "@^1"}, nil)
	var notLocked *douphost.NotLockedError
	require.ErrorAs(t, err, &notLocked)
}

// Scenario: Locked plugin with the opt-in.
func TestUnlockedPrefersTheLock(t *testing.T) {
	w := newWorld(t, nil)
	ref := tagFixture(t, "dev")
	plugin := &doupconfig.DoupRepoPlugin{Use: ref}
	digest := "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	var lock doupconfig.DoupLockFile
	require.NoError(t, lock.Insert(plugin.Reference(), doupconfig.LockedVersion{Tag: "dev", Digest: digest}))

	spec, err := w.host.ResolveUnlocked(timeout(t, time.Minute), plugin, &lock)
	require.NoError(t, err)
	assert.Equal(t, unlockedRepository+"@"+digest, spec.Image)
	assert.Equal(t, digest, spec.Digest)
}
