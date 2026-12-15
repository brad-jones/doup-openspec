package src

import (
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var localID = "sha256:" + strings.Repeat("ab", 32)

func TestIsLocalImageID(t *testing.T) {
	assert.True(t, IsLocalImageID(localID))
	assert.False(t, IsLocalImageID("busybox:stable"))
	assert.False(t, IsLocalImageID("busybox@"+localID), "a digest reference names a registry's image")
	assert.False(t, IsLocalImageID("sha256:abc"))
	assert.False(t, IsLocalImageID("sha256:"+strings.Repeat("AB", 32)))
}

// Scenarios: "Image present" & "Image absent".
func TestLocalImageNeverPulls(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.images["ghcr.io/acme/plugin:dev"] = localID

	id, ok, err := rt.LocalImage(t.Context(), "ghcr.io/acme/plugin:dev")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, localID, id)

	id, ok, err = rt.LocalImage(t.Context(), "ghcr.io/acme/plugin:other")
	require.NoError(t, err)
	assert.False(t, ok)
	assert.Empty(t, id)

	assert.Zero(t, countCalls(fake.recorded(), "ensureImage"))
}

func TestLocalImageNeedsAReference(t *testing.T) {
	rt, _ := newFakeRuntime(t, nil)
	_, _, err := rt.LocalImage(t.Context(), " ")
	var invalid *InvalidSpecError
	require.ErrorAs(t, err, &invalid)
}

// Scenario: "Run by local identity".
func TestRunByLocalImageIDNeverPulls(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	fake.images[localID] = localID
	sandbox := newFakeSandbox(t, rt)

	_, err := sandbox.Run(t.Context(), Spec{Image: localID})
	require.NoError(t, err)

	calls := fake.recorded()
	assert.Zero(t, countCalls(calls, "ensureImage"))
	assert.Equal(t, 1, countCalls(calls, "start job "+localID))
}

// Scenario: "Image removed".
func TestRunByAMissingLocalImageIDFails(t *testing.T) {
	rt, fake := newFakeRuntime(t, nil)
	sandbox := newFakeSandbox(t, rt)

	_, err := sandbox.Run(t.Context(), Spec{Image: localID})
	var pullErr *ImagePullError
	require.ErrorAs(t, err, &pullErr)
	assert.Equal(t, localID, pullErr.Image)

	calls := fake.recorded()
	assert.Zero(t, countCalls(calls, "ensureImage"))
	assert.Zero(t, countCalls(calls, "start"))
}

func TestDockerLocalImageInspects(t *testing.T) {
	engine := fakeDaemon(t, DockerOptions{Reaper: ReaperOptions{Disabled: true}},
		func(w http.ResponseWriter, _ *http.Request, path string) {
			if path == "/images/ghcr.io/acme/plugin:dev/json" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"Id":"` + localID + `"}`))
				return
			}
			notFound(w)
		})

	id, ok, err := engine.localImage(t.Context(), "ghcr.io/acme/plugin:dev")
	require.NoError(t, err)
	assert.True(t, ok)
	assert.Equal(t, localID, id)

	_, ok, err = engine.localImage(t.Context(), "ghcr.io/acme/plugin:gone")
	require.NoError(t, err)
	assert.False(t, ok)
}
