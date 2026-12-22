package main

import (
	"context"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// lookupWith looks up the dependency `image` of the registry, as declared & locked.
func lookupWith(t *testing.T, r *fakeRegistry, image, declared, locked string, lockFile bool) (*sdk.Versions, error) {
	t.Helper()
	o := sdk.Occurrence{ManifestPath: "doup.yaml", CurrentVersion: declared}
	if lockFile {
		o.LockPath = new("doup.lock")
	}
	if locked != "" {
		o.LockedVersion = &locked
	}
	dep := sdk.Dependency{
		Name:           r.image(image),
		Occurrences:    []sdk.Occurrence{o},
		CurrentVersion: currentVersion([]sdk.Occurrence{o}),
	}
	return newPlugin(t, t.TempDir()).LookupVersions(context.Background(), sdk.LookupVersionsParams{Dependency: dep})
}

// Scenario: "Only releases count".
func TestOnlyStableSemverTagsAreCandidates(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.0", "0.2.0-rc.1", "v0.3.0", "latest", "0.2.0", "0.1")

	versions, err := lookupWith(t, r, "acme/plugin", "^0.1", "0.1.0", true)
	require.NoError(t, err)
	assert.Equal(t, &sdk.Versions{Next: "0.1.0", Latest: new("0.2.0")}, versions)
}

// Scenario: "Unknown repository".
func TestUnknownRepositoryIsNotFound(t *testing.T) {
	_, err := lookupWith(t, newRegistry(t), "acme/missing", "^0.1", "", true)
	require.ErrorIs(t, err, sdk.ErrNotFound)
}

func TestUnreachableRegistryIsHTTP(t *testing.T) {
	r := newRegistry(t)
	dep := sdk.Dependency{
		Name:           "127.0.0.1:1/acme/plugin",
		Occurrences:    []sdk.Occurrence{{ManifestPath: "doup.yaml", CurrentVersion: "^0.1"}},
		CurrentVersion: "0.1.0",
	}
	_, err := newPlugin(t, t.TempDir()).LookupVersions(context.Background(), sdk.LookupVersionsParams{Dependency: dep})
	require.ErrorIs(t, err, sdk.ErrHTTP)
	_ = r
}

func TestNextAndLatest(t *testing.T) {
	for name, test := range map[string]struct {
		tags             []string
		declared, locked string
		lockFile         bool
		want             *sdk.Versions
	}{
		// Scenarios of "Next stays within what is declared".
		"in range":       {[]string{"0.1.3", "0.1.5", "0.2.0"}, "^0.1", "0.1.3", true, &sdk.Versions{Next: "0.1.5", Latest: new("0.2.0")}},
		"in range only":  {[]string{"0.1.3", "0.1.5"}, "^0.1", "0.1.3", true, &sdk.Versions{Next: "0.1.5"}},
		"exact tag":      {[]string{"0.1.4", "0.1.9", "0.2.0"}, "0.1.4", "", true, &sdk.Versions{Next: "0.1.9", Latest: new("0.2.0")}},
		"already locked": {[]string{"0.1.4", "0.1.5"}, "^0.1", "0.1.5", true, nil},
		"no lock file":   {[]string{"0.1.3", "0.1.5"}, "^0.1", "", false, nil},
		"entry missing":  {[]string{"0.1.3", "0.1.5"}, "^0.1", "", true, &sdk.Versions{Next: "0.1.5"}},
		// Scenarios of "Latest goes beyond what is declared".
		"newer minor":      {[]string{"0.1.5", "0.2.1"}, "^0.1", "0.1.5", true, &sdk.Versions{Next: "0.1.5", Latest: new("0.2.1")}},
		"up to date":       {[]string{"0.2.0", "0.2.1"}, "0.2.1", "", true, nil},
		"0.0.x is exact":   {[]string{"0.0.4", "0.0.5"}, "0.0.4", "", true, &sdk.Versions{Next: "0.0.4", Latest: new("0.0.5")}},
		"unlocked outside": {[]string{"0.1.5", "0.2.1"}, "^0.1", "", false, &sdk.Versions{Next: "0.1.0", Latest: new("0.2.1")}},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRegistry(t)
			r.pushAll("acme/plugin", test.tags...)
			got, err := lookupWith(t, r, "acme/plugin", test.declared, test.locked, test.lockFile)
			require.NoError(t, err)
			assert.Equal(t, test.want, got)
		})
	}
}

// "Next" of a dependency that is only offered a latest is its current version, which the host reads as no next.
func TestNextIsTheCurrentVersionWhenOnlyLatestIsOffered(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.5", "0.2.1")
	versions, err := lookupWith(t, r, "acme/plugin", "^0.1", "0.1.5", true)
	require.NoError(t, err)
	assert.Equal(t, "0.1.5", versions.Next)
}

// Scenario: "Versions in between".
func TestNotesAreWithoutBodiesForEveryVersionInBetween(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.3", "0.1.4", "0.1.5", "0.1.6", "0.2.0-rc.1")
	dep := sdk.Dependency{Name: r.image("acme/plugin"), CurrentVersion: "0.1.3"}

	notes, err := newPlugin(t, t.TempDir()).FetchReleaseNotes(context.Background(),
		sdk.EcosystemFetchReleaseNotesParams{Dependency: dep, To: "0.1.5"})
	require.NoError(t, err)
	url := "https://" + r.image("acme/plugin")
	assert.Equal(t, []sdk.EcosystemReleaseNote{{Version: "0.1.4", URL: url}, {Version: "0.1.5", URL: url}}, notes)
}

func sources(t *testing.T, r *fakeRegistry, image string, versions ...string) []sdk.ReleaseSource {
	t.Helper()
	dep := sdk.Dependency{Name: r.image(image), CurrentVersion: "0.1.3"}
	got, err := newPlugin(t, t.TempDir()).ResolveSources(context.Background(),
		sdk.ResolveSourcesParams{Dependency: dep, Versions: versions})
	require.NoError(t, err)
	return got
}

// Scenario: "An official image".
func TestSourcesNameTheImagesGitHubRepository(t *testing.T) {
	r := newRegistry(t)
	r.push("acme/ecosystem-go", "0.1.4", map[string]string{sourceLabel: "https://github.com/acme/app"})
	r.push("acme/ecosystem-go", "0.1.5", map[string]string{sourceLabel: "https://github.com/acme/app.git/"})

	got := sources(t, r, "acme/ecosystem-go", "0.1.4", "0.1.5")
	assert.Equal(t, []sdk.ReleaseSource{{
		Notes:    "github",
		Source:   map[string]any{"repository": "https://github.com/acme/app", "tagPrefixes": []any{"ecosystem-go", ""}},
		Versions: []string{"0.1.4", "0.1.5"},
	}}, got)
}

// Scenario: "No label".
func TestNoSourcesWithoutALabel(t *testing.T) {
	r := newRegistry(t)
	r.push("acme/plugin", "0.1.4", nil)
	assert.Empty(t, sources(t, r, "acme/plugin", "0.1.4"))
}

// Scenario: "Another forge".
func TestNoSourcesForAnotherForge(t *testing.T) {
	r := newRegistry(t)
	for _, source := range []string{"https://gitlab.com/acme/plugin", "https://github.com/acme", "http://github.com/a/b", "git@github.com:a/b"} {
		r.push("acme/plugin", "0.1.4", map[string]string{sourceLabel: source})
		assert.Empty(t, sources(t, r, "acme/plugin", "0.1.4"), source)
	}
}

func TestTheLowestVersionOfARange(t *testing.T) {
	for declared, want := range map[string]string{
		"^0.1": "0.1.0", ">=1 <2": "1.0.0", "<2 >=1": "1.0.0", "^2 || ^1.5": "1.5.0", "<2": "2.0.0", "*": "0.0.0",
		"1.2.3 - 2.3.4": "1.2.3",
	} {
		_, got := lenientVersion(declared)
		assert.Equal(t, want, got, declared)
	}
}

// A lock repair whose version is the current one can't be told apart from no update by the host, so none is offered.
func TestNoNextIsOfferedForTheCurrentVersion(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "1.2.3")
	versions, err := lookupWith(t, r, "acme/plugin", "=1.2.3", "", true)
	require.NoError(t, err)
	assert.Nil(t, versions)
}
