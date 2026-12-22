package src

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

func location(t *testing.T, origin string) *doupgit.RemoteLocation {
	t.Helper()
	loc, ok := doupgit.ParseRemoteLocation(origin)
	if !ok {
		return nil
	}
	return &loc
}

func TestDetectsGitHubFromAnOriginOnGitHubDotCom(t *testing.T) {
	loc := location(t, "git@github.com:acme/app.git")
	require.NotNil(t, loc)
	assert.Equal(t, "acme/app", loc.Path)
	platform := DetectPlatform(loc)
	require.NotNil(t, platform)
	assert.Equal(t, "github", platform.Name)
	assert.Equal(t, "GitHub", platform.Label)

	for _, origin := range []string{"https://GitHub.com/acme/app", "ssh://git@github.com:22/acme/app"} {
		assert.NotNil(t, DetectPlatform(location(t, origin)), origin)
	}
}

func TestDetectsNoPlatformFromAnotherHost(t *testing.T) {
	for _, origin := range []string{
		"https://github.example.com/acme/app",
		"https://gitlab.com/acme/app",
		"/srv/git/app.git",
		"file:///srv/git/app.git",
	} {
		assert.Nil(t, DetectPlatform(location(t, origin)), origin)
	}
	assert.Nil(t, DetectPlatform(nil))
}

func TestDetectsNestedModulesShallowestFirst(t *testing.T) {
	detected := DetectEcosystems([]string{".gitignore", "a/go.mod", "b/go.mod", "go.work", "a/b/c/go.mod", "x.go"})
	require.Len(t, detected, 1)
	assert.Equal(t, "go", detected[0].Info.Name)
	assert.Equal(t, []string{"go.work", "a/go.mod", "b/go.mod", "a/b/c/go.mod"}, detected[0].Manifests)
}

func TestDetectsCargoCrates(t *testing.T) {
	detected := DetectEcosystems([]string{"crates/a/Cargo.toml", "Cargo.toml", "Cargo.lock", "cargo.toml.bak"})
	require.Len(t, detected, 1)
	assert.Equal(t, "cargo", detected[0].Info.Name)
	assert.Equal(t, []string{"Cargo.toml", "crates/a/Cargo.toml"}, detected[0].Manifests)
}

func TestDetectsNoEcosystemWithoutManifests(t *testing.T) {
	assert.Empty(t, DetectEcosystems([]string{"README.md", "main.c", "go.mod.bak", "notgo.mod"}))
	assert.Empty(t, DetectEcosystems(nil))
}
