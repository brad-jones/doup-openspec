package e2e

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	douphost "github.com/brad-jones/doup-openspec/projects/doup_host"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// labelled loads the labelled ecosystem image, whose notes plugin is `fixture`, as the ecosystem `go`.
func labelled(t *testing.T, w *world, network *doupconfig.PluginNetwork, with map[string]any) *douphost.Ecosystem {
	t.Helper()
	return w.ecosystem(t, douphost.PluginSpec{Name: "go", Image: labelledImage, Network: network, With: with})
}

func notesOf(t *testing.T, e *douphost.Ecosystem, name string) *douphost.NotesContainer {
	t.Helper()
	n, err := e.Notes(timeout(t, 5*time.Minute), name)
	require.NoError(t, err)
	return n
}

// fetchNotes runs command in the notes plugin, as its source, returning the body of its note for 1.3.0.
func fetchNotes(t *testing.T, n *douphost.NotesContainer, command cmd) (string, error) {
	t.Helper()
	notes, err := n.FetchReleaseNotes(timeout(t, 2*time.Minute), map[string]any(command), []string{"1.3.0"})
	if err != nil {
		return "", err
	}
	require.Len(t, notes, 1)
	assert.Equal(t, "1.3.0", notes[0].Version)
	return notes[0].Body, nil
}

// Scenarios: host/plugins' "Declared by local image ID", "Same config" & its name, & a filled-in call: the ecosystem's
// resolveSources names its notes plugin, which is started from its label & answers with the ecosystem's config.
func TestNotesFilledIn(t *testing.T) {
	w := newWorld(t, nil)
	e := labelled(t, w, offline, map[string]any{"github_token": "abc"})
	c := startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true})

	sources, err := c.ResolveSources(timeout(t, time.Minute), dep(cmd{"cmd": "env", "name": "GITHUB_TOKEN"}),
		[]string{"1.3.0"})
	require.NoError(t, err)
	require.Len(t, sources, 1)
	assert.Equal(t, "fixture", sources[0].Notes)
	assert.Equal(t, []string{"1.3.0"}, sources[0].Versions)

	n := notesOf(t, e, sources[0].Notes)
	assert.Equal(t, "go/fixture", n.Name())
	notes, err := n.FetchReleaseNotes(timeout(t, time.Minute), sources[0].Source, sources[0].Versions)
	require.NoError(t, err)
	require.Len(t, notes, 1)
	assert.Equal(t, "abc", notes[0].Body)
	assert.Equal(t, "https://example.com/1.3.0", notes[0].URL)
}

// Scenario: Same config, with a secret: the notes plugin's own session holds the ecosystem's secret, so its
// placeholder is swapped for the real value on the way out, as the ecosystem's would be.
func TestNotesGetTheEcosystemsSecrets(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, botWithToken(u))
	n := notesOf(t, labelled(t, w, u.allowing(), map[string]any{"github_token": "${secret:github_token}"}), "fixture")

	placeholder, err := fetchNotes(t, n, cmd{"cmd": "env", "name": "GITHUB_TOKEN"})
	require.NoError(t, err)
	assert.NotEmpty(t, placeholder)
	assert.NotEqual(t, realToken, placeholder)
	reply, err := fetchNotes(t, n, cmd{
		"cmd": "fetch", "url": u.url("/notes"), "header": "Authorization", "name": "GITHUB_TOKEN",
	})
	require.NoError(t, err)
	assert.Equal(t, "200\nhello from /notes", reply)
	require.Len(t, u.requests("/notes"), 1)
	assert.Equal(t, realToken, u.requests("/notes")[0].Get("Authorization"))
}

// Scenario: plugin-interface/ecosystem's Not implemented, through the host: unsupported is recognisable.
func TestResolveSourcesUnsupported(t *testing.T) {
	w := newWorld(t, nil)
	c := startEco(t, labelled(t, w, offline, nil), douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	_, err := c.ResolveSources(timeout(t, time.Minute), dep(cmd{}), []string{"1.3.0"})
	assert.True(t, douphost.IsUnsupported(err), "%v", err)
}

// Scenario: A notes container has no workspace.
func TestNotesHaveNoWorkspace(t *testing.T) {
	w := newWorld(t, nil)
	n := notesOf(t, labelled(t, w, offline, nil), "fixture")
	_, err := fetchNotes(t, n, cmd{"cmd": "ls", "path": "/workspace"})
	var pe *douphost.PluginError
	require.ErrorAs(t, err, &pe)
	assert.Equal(t, douphost.KindNotFound, pe.Kind)
	assert.Equal(t, "go/fixture", pe.Plugin)
}

// Scenario: Same network: the notes plugin has the ecosystem's rules, in a session of its own.
func TestNotesHaveTheEcosystemsNetwork(t *testing.T) {
	requireProxyImage(t)
	u := newUpstream(t)
	w := newWorld(t, nil)
	n := notesOf(t, labelled(t, w, &doupconfig.PluginNetwork{Allow: []string{"registry.npmjs.org"}}, nil), "fixture")

	reply, err := fetchNotes(t, n, cmd{"cmd": "fetch", "url": u.url("/x")})
	require.NoError(t, err)
	assert.True(t, strings.HasPrefix(reply, "403\n"), reply)
	assert.Empty(t, u.requests("/x"))
	denied := w.logs.wait(t, func(r record) bool {
		return r.Message == "plugin request" && r.Attrs["plugin"] == "go/fixture"
	})
	assert.Equal(t, "denied", denied.Attrs["decision"])
}

// Scenario: Shared container.
func TestNotesStartedOnce(t *testing.T) {
	w := newWorld(t, nil)
	e := labelled(t, w, offline, nil)
	got := make([]*douphost.NotesContainer, 2)
	var wg sync.WaitGroup
	for i := range got {
		wg.Go(func() { got[i] = notesOf(t, e, "fixture") })
	}
	wg.Wait()
	assert.Same(t, got[0], got[1])
	assert.Len(t, running(t, w.rt), 1)
}

// Scenario: Not declared.
func TestUnknownNotesPlugin(t *testing.T) {
	w := newWorld(t, nil)
	_, err := labelled(t, w, offline, nil).Notes(timeout(t, time.Minute), "gitlab")
	var unknown *douphost.UnknownNotesPluginError
	require.ErrorAs(t, err, &unknown)
	assert.Equal(t, "go", unknown.Ecosystem)
	assert.Equal(t, "gitlab", unknown.Name)
	assert.Empty(t, running(t, w.rt))
}

// Scenario: Never needed: an ecosystem declaring a notes plugin starts none until asked.
func TestNotesNeverNeeded(t *testing.T) {
	w := newWorld(t, nil)
	e := labelled(t, w, offline, nil)
	c := startEco(t, e, douphost.Workspace{Dir: workspace(t), ReadOnly: true})
	mustDo(t, c, cmd{"cmd": "version"})
	assert.Equal(t, []string{labelledImage}, running(t, w.rt))
	sandboxes := docker(t, "network", "ls", "-q", "--filter", "label=dev.doup.session="+w.rt.Session())
	assert.Len(t, sandboxes, 1, "only the ecosystem's sandbox")
}

// Scenario: Closed with its ecosystem.
func TestNotesClosedWithTheirEcosystem(t *testing.T) {
	w := newWorld(t, nil)
	e, err := w.host.LoadEcosystem(t.Context(), douphost.PluginSpec{Name: "go", Image: labelledImage, Network: offline})
	require.NoError(t, err)
	n := notesOf(t, e, "fixture")
	require.Len(t, running(t, w.rt), 1)

	require.NoError(t, e.Close(context.Background()))
	assertNothingLeft(t, w.rt.Session())
	_, err = fetchNotes(t, n, cmd{"cmd": "version"})
	require.ErrorIs(t, err, douphost.ErrClosed)
	_, err = e.Notes(t.Context(), "fixture")
	require.ErrorIs(t, err, douphost.ErrClosed)
}
