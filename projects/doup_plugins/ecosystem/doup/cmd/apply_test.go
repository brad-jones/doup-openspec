package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	sdk "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// applyOf discovers the dependency of image in the workspace dir & applies an update of it to `to`.
func applyOf(t *testing.T, dir string, r *fakeRegistry, image, to string) error {
	t.Helper()
	p := newPlugin(t, dir)
	for _, dep := range discover(t, p) {
		if dep.Name == r.image(image) {
			return p.ApplyUpdates(context.Background(), sdk.ApplyUpdatesParams{Dependency: dep, To: to})
		}
	}
	t.Fatalf("%s isn't a dependency", image)
	return nil
}

const platformPin = "ghcr.io/acme/platform@" + digestA

// project is a repo whose platform is pinned, so only `uses` are dependencies.
func project(uses ...string) string {
	b := "platform:\n  use: " + platformPin + "\n# the ecosystems\necosystems:\n"
	for i, use := range uses {
		b += "  # keep me " + string(rune('a'+i)) + "\n  - id: p" + string(rune('a'+i)) + "\n    use: " + use + "\n"
	}
	return b
}

// Scenario: "Within a range" & "A digest".
func TestAnUpdateWithinARangeOnlyRelocks(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.3")
	digest := r.push("acme/plugin", "0.1.5", nil)
	image := r.image("acme/plugin")
	dir := repoDir(t, map[string]string{
		"doup.yaml": project(image + "@^0.1"),
		"doup.lock": lockOf([3]string{image, "^0.1", "0.1.3"}),
	})
	before := read(t, dir, "doup.yaml")

	require.NoError(t, applyOf(t, dir, r, "acme/plugin", "0.1.5"))
	assert.Equal(t, before, read(t, dir, "doup.yaml"))
	lock := read(t, dir, "doup.lock")
	assert.Contains(t, lock, "requirement = '^0.1'\ntag = '0.1.5'\ndigest = '"+digest+"'")
	assert.NotContains(t, lock, "0.1.3")
}

// Scenario: "Beyond a range".
func TestAnUpdateBeyondARangeRaisesItKeepingComments(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.5")
	digest := r.push("acme/plugin", "0.2.1", nil)
	image := r.image("acme/plugin")
	dir := repoDir(t, map[string]string{
		"doup.yaml": project(image + "@^0.1"),
		"doup.lock": lockOf([3]string{image, "^0.1", "0.1.5"}),
	})

	require.NoError(t, applyOf(t, dir, r, "acme/plugin", "0.2.1"))
	assert.Equal(t, project(image+"@^0.2.1"), read(t, dir, "doup.yaml"), "only the version changed")
	lock := read(t, dir, "doup.lock")
	assert.Contains(t, lock, "requirement = '^0.2.1'\ntag = '0.2.1'\ndigest = '"+digest+"'")
	assert.NotContains(t, lock, "'^0.1'")
}

// Scenario: "An exact tag" & "No requirement".
func TestAnUpdateOfAnExactTagReplacesIt(t *testing.T) {
	for _, form := range []string{":", "@"} {
		t.Run(form, func(t *testing.T) {
			r := newRegistry(t)
			r.pushAll("acme/npm", "1.2.0")
			digest := r.push("acme/npm", "1.3.0", nil)
			image := r.image("acme/npm")
			dir := repoDir(t, map[string]string{
				"doup.yaml": project(image + form + "1.2.0"),
				"doup.lock": lockOf([3]string{image, "", "1.2.0"}),
			})

			require.NoError(t, applyOf(t, dir, r, "acme/npm", "1.3.0"))
			assert.Equal(t, project(image+form+"1.3.0"), read(t, dir, "doup.yaml"))
			lock := read(t, dir, "doup.lock")
			assert.Contains(t, lock, "tag = '1.3.0'\ndigest = '"+digest+"'")
			assert.NotContains(t, lock, "requirement")
			assert.NotContains(t, lock, "1.2.0")
		})
	}
}

// Scenario: "Not offered".
func TestAnUpdateToAVersionThatIsNotOfferedIsRefused(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.5", "0.2.1", "0.9.9-rc.1")
	image := r.image("acme/plugin")
	dir := repoDir(
		t,
		map[string]string{"doup.yaml": project(image + "@^0.1"), "doup.lock": lockOf([3]string{image, "^0.1", "0.1.5"})},
	)
	before, lockBefore := read(t, dir, "doup.yaml"), read(t, dir, "doup.lock")

	for _, to := range []string{"0.9.9", "0.1.5", "0.9.9-rc.1"} {
		require.ErrorIs(t, applyOf(t, dir, r, "acme/plugin", to), sdk.ErrInvalidInput, to)
	}
	assert.Equal(t, before, read(t, dir, "doup.yaml"))
	assert.Equal(t, lockBefore, read(t, dir, "doup.lock"))
}

// Scenario: "No lock file".
func TestAnUpdateWithoutALockFileCreatesNone(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.4", "0.1.9")
	image := r.image("acme/plugin")
	dir := repoDir(t, map[string]string{"doup.yaml": project(image + ":0.1.4")})

	require.NoError(t, applyOf(t, dir, r, "acme/plugin", "0.1.9"))
	assert.Equal(t, project(image+":0.1.9"), read(t, dir, "doup.yaml"))
	assert.NoFileExists(t, filepath.Join(dir, "doup.lock"))
}

// Scenarios: "An entry for another plugin" & "A superseded entry".
func TestOtherLockEntriesAreLeftAlone(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.3", "0.1.5")
	image := r.image("acme/plugin")
	dir := repoDir(t, map[string]string{
		"doup.yaml": project(image + "@^0.1"),
		"doup.lock": lockOf(
			[3]string{"ghcr.io/brad-jones/doup-openspec/ecosystem-doup", "", "0.2.0"},
			[3]string{image, "^0.1", "0.1.3"},
			[3]string{image, "", "0.0.1"},
		),
	})

	require.NoError(t, applyOf(t, dir, r, "acme/plugin", "0.1.5"))
	lock := read(t, dir, "doup.lock")
	assert.Contains(t, lock, "ecosystem-doup")
	assert.Contains(t, lock, "tag = '0.2.0'")
	assert.Contains(t, lock, "tag = '0.0.1'", "an entry the config doesn't use isn't this update's to remove")
}

// Scenario: "Two occurrences".
func TestEveryOccurrenceMovesTogether(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/npm", "1.2.0")
	digest := r.push("acme/npm", "2.1.0", nil)
	image := r.image("acme/npm")
	dir := repoDir(t, map[string]string{
		"doup.yaml": project(image+"@^1", image+"@>=1.0.0 <3"),
		"doup.lock": lockOf([3]string{image, "^1", "1.2.0"}, [3]string{image, ">=1.0.0 <3", "1.2.0"}),
	})

	require.NoError(t, applyOf(t, dir, r, "acme/npm", "2.1.0"))
	assert.Equal(t, project(image+"@^2.1.0", image+"@>=1.0.0 <3"), read(t, dir, "doup.yaml"))
	lock := read(t, dir, "doup.lock")
	assert.Contains(t, lock, "requirement = '^2.1.0'\ntag = '2.1.0'\ndigest = '"+digest+"'")
	assert.Contains(t, lock, "requirement = '>=1.0.0 <3'\ntag = '2.1.0'\ndigest = '"+digest+"'")
	assert.NotContains(t, lock, "'^1'")
}

// Scenario: "Stale declaration".
func TestAnUpdateOfAStaleDeclarationIsRefused(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.5", "0.2.1")
	image := r.image("acme/plugin")
	dir := repoDir(t, map[string]string{"doup.yaml": project(image + "@^0.1")})
	p := newPlugin(t, dir)
	dep := discover(t, p)[0]
	stale := project(image + "@^0.2")
	require.NoError(t, os.WriteFile(filepath.Join(dir, "doup.yaml"), []byte(stale), 0o644))

	err := p.ApplyUpdates(context.Background(), sdk.ApplyUpdatesParams{Dependency: dep, To: "0.2.1"})
	require.ErrorIs(t, err, sdk.ErrInvalidWorkspace)
	assert.Equal(t, stale, read(t, dir, "doup.yaml"))
}

// Scenario: "Registry fails".
func TestAFailedDigestLeavesBothFilesAsTheyWere(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.5", "0.2.1")
	image := r.image("acme/plugin")
	dir := repoDir(t, map[string]string{
		"doup.yaml": project(image + "@^0.1"), "doup.lock": lockOf([3]string{image, "^0.1", "0.1.5"}),
	})
	p := newPlugin(t, dir)
	dep := discover(t, p)[0]
	r.denied.Store(true)
	before, lockBefore := read(t, dir, "doup.yaml"), read(t, dir, "doup.lock")

	err := p.ApplyUpdates(context.Background(), sdk.ApplyUpdatesParams{Dependency: dep, To: "0.2.1"})
	require.ErrorIs(t, err, sdk.ErrHTTP)
	assert.Equal(t, before, read(t, dir, "doup.yaml"))
	assert.Equal(t, lockBefore, read(t, dir, "doup.lock"))
}

// An update changes the pin's text only, whatever the file's formatting.
func TestAnUpdateKeepsTheFormattingOfTheConfig(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.5", "0.2.1")
	image := r.image("acme/plugin")
	for name, config := range map[string]string{
		"doup.json": `{"platform":{"use":"` + platformPin + `"},"ecosystems":[{"use":"` + image + `@^0.1"}]}`,
		"doup.yaml": "platform:    {use: '" + platformPin + "'}\n\n\necosystems:\n    -   use: \"" + image + "@^0.1\"   # pin\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := repoDir(t, map[string]string{name: config})
			require.NoError(t, applyOf(t, dir, r, "acme/plugin", "0.2.1"))
			assert.Equal(t, strings.Replace(config, "@^0.1", "@^0.2.1", 1), read(t, dir, name))
		})
	}
}

// A comment that looks like the pin must not be rewritten in its place.
func TestAnUpdateNeverRewritesACommentInsteadOfThePin(t *testing.T) {
	r := newRegistry(t)
	r.pushAll("acme/plugin", "0.1.5", "0.2.1")
	image := r.image("acme/plugin")
	config := "# use: " + image + "@^0.1\nplatform:\n  use: " + platformPin + "\necosystems:\n  - 'use': " + image + "@^0.1\n"
	dir := repoDir(t, map[string]string{"doup.yaml": config, "doup.lock": lockOf([3]string{image, "^0.1", "0.1.5"})})

	require.NoError(t, applyOf(t, dir, r, "acme/plugin", "0.2.1"))
	got := read(t, dir, "doup.yaml")
	assert.Contains(t, got, "'use': "+image+"@^0.2.1", "the real pin moved")
	assert.Contains(t, got, "# use: "+image+"@^0.1\n", "the comment is as it was")
}
