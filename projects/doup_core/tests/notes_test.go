package tests

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
)

// notesWorld is serde at 1.2.3 with an update to 1.4.0, whose ecosystem returns 1.3.0 with notes & 1.4.0 without, &
// declares the notes plugin `github`, which has notes for 1.4.0.
func notesWorld(t *testing.T) (*world, *remote) {
	t.Helper()
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	w := newWorld()
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}
	w.notes["serde"] = []doupplugin.EcosystemReleaseNote{
		{Version: "1.3.0", URL: "https://crates.io/serde/1.3.0", Body: new("Notes of 1.3.0")},
		{Version: "1.4.0", URL: "https://crates.io/serde/1.4.0"},
	}
	w.notesPlugins["github"] = &fakeNotesPlugin{notes: map[string]doupplugin.NotesReleaseNote{
		"1.4.0": {Version: "1.4.0", URL: "https://github.com/serde-rs/serde/releases/v1.4.0", Body: "GitHub's 1.4.0"},
	}}
	w.sources["serde"] = []doupplugin.ReleaseSource{
		{Notes: "github", Source: map[string]any{"repository": "serde-rs/serde"}, Versions: []string{"1.4.0"}},
	}
	return w, r
}

// run updates w's repo, logging into the returned buffer, & returns the body of serde's `next` pull request.
func run(t *testing.T, w *world, r *remote) (string, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	opts := options(w, bot(r), scratch(t), nil)
	opts.Logger = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	report := update(t, opts)
	requireSuccess(t, report)
	return w.pr(r.bare, branchOf(t, report.Repos[0], "serde", doupcore.Next)).Body, logs
}

const noNotes = "_No release notes were found for this version._"

// warnings are the lines logged at warn level.
func warnings(logs *bytes.Buffer) []string {
	var out []string
	for line := range strings.SplitSeq(logs.String(), "\n") {
		if strings.Contains(line, "level=WARN") {
			out = append(out, line)
		}
	}
	return out
}

// Scenario: "Gap filled".
func TestNotesPluginsFillInMissingNotes(t *testing.T) {
	w, r := notesWorld(t)
	body, logs := run(t, w, r)
	assert.Equal(t, []string{"serde 1.4.0"}, w.resolved)
	assert.Equal(t, []string{"github 1.4.0"}, w.notesCalls)
	assert.Contains(t, body, "GitHub's 1.4.0")
	assert.Contains(t, body, "https://github.com/serde-rs/serde/releases/v1.4.0")
	assert.Contains(t, body, "Notes of 1.3.0")
	assert.Contains(t, body, "https://crates.io/serde/1.3.0")
	assert.NotContains(t, body, noNotes)
	assert.Empty(t, warnings(logs))
}

// Scenario: "Nothing missing".
func TestNotesPluginsAreNotAskedWhenNothingIsMissing(t *testing.T) {
	w, r := notesWorld(t)
	w.notes["serde"][1].Body = new("Notes of 1.4.0")
	body, _ := run(t, w, r)
	assert.Empty(t, w.resolved)
	assert.Empty(t, w.notesStarts)
	assert.Contains(t, body, "Notes of 1.4.0")
}

// Scenarios: "Unsupported" & "No notes found": the version is listed, linking to the ecosystem's URL.
func TestUnsupportedResolveSourcesLeavesTheVersionWithoutNotes(t *testing.T) {
	w, r := notesWorld(t)
	w.noResolve = true
	body, logs := run(t, w, r)
	assert.Empty(t, w.notesStarts)
	assert.Contains(t, body, `<a href="https://crates.io/serde/1.4.0">1.4.0</a>`)
	assert.Contains(t, body, noNotes)
	assert.Empty(t, warnings(logs))
}

// Scenario: "Resolving sources fails".
func TestResolveSourcesFailing(t *testing.T) {
	w, r := notesWorld(t)
	w.resolveErr = errors.New("registry down")
	body, logs := run(t, w, r)
	assert.Empty(t, w.notesStarts)
	assert.Contains(t, body, noNotes)
	if assert.Len(t, warnings(logs), 1) {
		assert.Contains(t, warnings(logs)[0], "registry down")
		assert.Contains(t, warnings(logs)[0], "dependency=serde")
	}
}

// Scenario: "Notes plugin fails".
func TestANotesPluginFailing(t *testing.T) {
	w, r := notesWorld(t)
	w.notesPlugins["github"].err = errors.New("rate limited")
	body, logs := run(t, w, r)
	assert.Contains(t, body, noNotes)
	if assert.Len(t, warnings(logs), 1) {
		assert.Contains(t, warnings(logs)[0], "notes=github")
		assert.Contains(t, warnings(logs)[0], "rate limited")
	}
}

// Scenario: "Unknown notes plugin": the other sources are still used.
func TestAnUnknownNotesPlugin(t *testing.T) {
	w, r := notesWorld(t)
	w.notes["serde"][0].Body = nil
	w.sources["serde"] = append([]doupplugin.ReleaseSource{
		{Notes: "gitlab", Source: map[string]any{}, Versions: []string{"1.3.0"}},
	}, w.sources["serde"]...)
	body, logs := run(t, w, r)
	assert.Contains(t, body, "GitHub's 1.4.0")
	assert.Contains(t, body, noNotes, "1.3.0 is left without notes")
	if assert.Len(t, warnings(logs), 1) {
		assert.Contains(t, warnings(logs)[0], "notes=gitlab")
		assert.Contains(t, warnings(logs)[0], "plugin=")
	}
}

// Scenario: "Version not asked for".
func TestOnlyTheVersionsAskedForAreFilledIn(t *testing.T) {
	w, r := notesWorld(t)
	w.sources["serde"][0].Versions = []string{"1.4.0", "9.9.9"}
	w.notesPlugins["github"].extra = []doupplugin.NotesReleaseNote{
		{Version: "9.9.9", URL: "https://example.com/9.9.9", Body: "From the future"},
		{Version: "1.3.0", URL: "https://example.com/1.3.0", Body: "Not asked for"},
	}
	body, _ := run(t, w, r)
	assert.Equal(t, []string{"github 1.4.0"}, w.notesCalls)
	assert.Contains(t, body, "GitHub's 1.4.0")
	assert.NotContains(t, body, "From the future")
	assert.NotContains(t, body, "Not asked for")
}

// Scenarios: "Version in two sources" & "Source left empty".
func TestTheFirstSourceOfAVersionWins(t *testing.T) {
	w, r := notesWorld(t)
	w.notesPlugins["gitlab"] = &fakeNotesPlugin{}
	w.sources["serde"] = append(w.sources["serde"],
		doupplugin.ReleaseSource{Notes: "gitlab", Source: map[string]any{}, Versions: []string{"1.4.0"}})
	run(t, w, r)
	assert.Equal(t, []string{"github 1.4.0"}, w.notesCalls)
	assert.Zero(t, w.notesStarts["gitlab"], "gitlab is neither loaded nor called")
}

// Scenario: "Blank note".
func TestABlankNoteFromANotesPluginIsNoNote(t *testing.T) {
	w, r := notesWorld(t)
	w.notesPlugins["github"].notes["1.4.0"] = doupplugin.NotesReleaseNote{Version: "1.4.0", URL: "x", Body: " \n "}
	body, _ := run(t, w, r)
	assert.Contains(t, body, noNotes)
	assert.Contains(t, body, "https://crates.io/serde/1.4.0", "the ecosystem's URL is kept")
}

// Scenario: "Blank ecosystem note".
func TestABlankEcosystemNoteIsFilledIn(t *testing.T) {
	w, r := notesWorld(t)
	w.notes["serde"][1].Body = new("  ")
	body, _ := run(t, w, r)
	assert.Equal(t, []string{"serde 1.4.0"}, w.resolved)
	assert.Contains(t, body, "GitHub's 1.4.0")
}

// Scenario: "Filled in once": across both of a dependency's pull requests.
func TestNotesAreFilledInOnce(t *testing.T) {
	w, r := notesWorld(t)
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0", Latest: new("2.0.0")}
	w.notes["serde"] = append(w.notes["serde"],
		doupplugin.EcosystemReleaseNote{Version: "2.0.0", URL: "https://crates.io/serde/2.0.0", Body: new("Two")})
	opts := options(w, bot(r), scratch(t), nil)
	report := update(t, opts)
	requireSuccess(t, report)
	assert.Equal(t, []string{"serde 1.4.0"}, w.resolved)
	assert.Equal(t, []string{"github 1.4.0"}, w.notesCalls)
	for _, kind := range []doupcore.UpdateKind{doupcore.Next, doupcore.Latest} {
		assert.Contains(t, w.pr(r.bare, branchOf(t, report.Repos[0], "serde", kind)).Body, "GitHub's 1.4.0")
	}
}
