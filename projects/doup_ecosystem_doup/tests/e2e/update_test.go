package e2e

import (
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const digestA = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// TestUpdatingAPluginPin drives the plugin as the host does: discover the pins, look up a new version & its notes
// sources, then apply it, which raises a range & relocks it.
func TestUpdatingAPluginPin(t *testing.T) {
	host := registryOf(t)
	image := host + "/acme/ecosystem-npm"
	for _, tag := range []string{"0.1.3", "0.1.5", "0.2.1", "latest", "0.3.0-rc.1"} {
		push(t, image+":"+tag, map[string]string{"org.opencontainers.image.source": "https://github.com/acme/doup"})
	}
	digest := push(
		t,
		image+":0.2.1",
		map[string]string{"org.opencontainers.image.source": "https://github.com/acme/doup"},
	)
	dir := t.TempDir()
	put(
		t,
		dir,
		"doup.yaml",
		"# my doup\nplatform:\n  use: ghcr.io/acme/platform@"+digestA+"\necosystems:\n  # npm\n  - use: "+image+"@^0.1\n",
	)
	put(
		t,
		dir,
		"doup.lock",
		"version = 1\n\n[[images]]\nname = '"+image+"'\n\n[[images.versions]]\nrequirement = '^0.1'\ntag = '0.1.3'\ndigest = '"+digestA+"'\n",
	)
	c := start(t, dir)
	ctx := t.Context()

	deps, err := c.DiscoverDeps(ctx)
	require.NoError(t, err)
	require.Len(t, deps, 1)
	dep := deps[0]
	assert.Equal(t, image, dep.Name)
	assert.Equal(t, "0.1.3", dep.CurrentVersion)

	versions, err := c.LookupVersions(ctx, sdk.LookupVersionsParams{Dependency: dep})
	require.NoError(t, err)
	require.NotNil(t, versions)
	assert.Equal(t, "0.1.5", versions.Next)
	require.NotNil(t, versions.Latest)
	assert.Equal(t, "0.2.1", *versions.Latest)

	notes, err := c.FetchReleaseNotes(ctx, sdk.EcosystemFetchReleaseNotesParams{Dependency: dep, To: "0.2.1"})
	require.NoError(t, err)
	require.Len(t, notes, 2)
	assert.Nil(t, notes[0].Body)
	assert.Equal(t, []string{"0.1.5", "0.2.1"}, []string{notes[0].Version, notes[1].Version})

	sources, err := c.ResolveSources(ctx, sdk.ResolveSourcesParams{Dependency: dep, Versions: []string{"0.1.5", "0.2.1"}})
	require.NoError(t, err)
	assert.Equal(t, []sdk.ReleaseSource{{
		Notes:    "github",
		Source:   map[string]any{"repository": "https://github.com/acme/doup", "tagPrefixes": []any{"ecosystem-npm", ""}},
		Versions: []string{"0.1.5", "0.2.1"},
	}}, sources)

	require.NoError(t, c.ApplyUpdates(ctx, sdk.ApplyUpdatesParams{Dependency: dep, To: "0.2.1"}))
	assert.Equal(
		t,
		"# my doup\nplatform:\n  use: ghcr.io/acme/platform@"+digestA+"\necosystems:\n  # npm\n  - use: "+image+"@^0.2.1\n",
		read(t, dir, "doup.yaml"),
	)
	lock := read(t, dir, "doup.lock")
	assert.Contains(t, lock, "requirement = '^0.2.1'\ntag = '0.2.1'\ndigest = '"+digest+"'")
	assert.NotContains(t, lock, "0.1.3")
}

func TestAWorkspaceWithoutAConfigHasNoDependencies(t *testing.T) {
	deps, err := start(t, t.TempDir()).DiscoverDeps(t.Context())
	require.NoError(t, err)
	assert.Empty(t, deps)
}

func TestInvalidConfigFailsWithInvalidWorkspace(t *testing.T) {
	dir := t.TempDir()
	put(t, dir, "doup.yaml", "ecosystems: []\n")
	_, err := start(t, dir).DiscoverDeps(t.Context())
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	assert.Contains(t, err.Error(), "doup.yaml")
}

func TestNoUpdateIsOfferedToAnUnknownRepository(t *testing.T) {
	host := registryOf(t)
	dir := t.TempDir()
	put(
		t,
		dir,
		"doup.yaml",
		"platform:\n  use: ghcr.io/acme/platform@"+digestA+"\necosystems:\n  - use: "+host+"/acme/missing@^1\n",
	)
	c := start(t, dir)
	deps, err := c.DiscoverDeps(t.Context())
	require.NoError(t, err)
	_, err = c.LookupVersions(t.Context(), sdk.LookupVersionsParams{Dependency: deps[0]})
	require.ErrorIs(t, err, sdk.ErrNotFound)
}
