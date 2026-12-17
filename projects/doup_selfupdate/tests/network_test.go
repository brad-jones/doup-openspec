package tests

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupselfupdate "github.com/brad-jones/doup-openspec/projects/doup_selfupdate"
)

// The test below reaches GitHub & Sigstore's TUF CDN over the network, & is skipped with `go test -short`. It sends
// GITHUB_TOKEN when it's set, to lift GitHub's rate limit.

func TestLatestReleaseVerified(t *testing.T) {
	if testing.Short() {
		t.Skip("reaches GitHub & Sigstore over the network")
	}
	ctx := context.Background()
	client := doupselfupdate.New(doupselfupdate.Options{
		Token:     os.Getenv("GITHUB_TOKEN"),
		UserAgent: "doup-selfupdate-tests",
		GOOS:      "linux",
		GOARCH:    "amd64",
	})

	release, err := client.Latest(ctx)
	require.NoError(t, err)
	require.NotNil(t, release.Version)
	require.NotNil(t, release.Asset, "the latest release %s has no doup-linux-amd64.tar.gz", release.Version)
	assert.Equal(t, "doup-linux-amd64.tar.gz", release.Asset.Name)

	archive, err := client.Download(ctx, release.Asset, nil)
	require.NoError(t, err)

	t.Run("Nothing written", func(t *testing.T) {
		dirs := map[string]string{}
		for _, name := range []string{
			"HOME", "USERPROFILE", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "LOCALAPPDATA", "APPDATA", "DOUP_CACHE_DIR",
		} {
			dirs[name] = t.TempDir()
			t.Setenv(name, dirs[name])
		}

		require.NoError(t, client.Verify(ctx, archive))

		for name, dir := range dirs {
			entries, err := os.ReadDir(dir)
			require.NoError(t, err)
			assert.Empty(t, entries, "%s (%s) was written to", name, dir)
		}
	})

	t.Run("Unpacked", func(t *testing.T) {
		executable, err := doupselfupdate.Unpack(release.Asset, archive)
		require.NoError(t, err)
		assert.NotEmpty(t, executable)
	})

	t.Run("Tampered archive", func(t *testing.T) {
		tampered := append([]byte(nil), archive...)
		tampered[len(tampered)/2] ^= 0xff

		err := client.Verify(ctx, tampered)
		var provenance *doupselfupdate.ProvenanceError
		require.ErrorAs(t, err, &provenance)
		assert.Contains(t, err.Error(), "couldn't be verified")
	})
}
