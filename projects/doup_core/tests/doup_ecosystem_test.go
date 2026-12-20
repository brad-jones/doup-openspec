package tests

import (
	"bytes"
	"log/slog"
	"strings"
	"testing"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const doupEcosystemLock = `version = 1

[[images]]
name = 'ghcr.io/brad-jones/doup-openspec/ecosystem-doup'

[[images.versions]]
tag = '0.2.0'
digest = 'sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc'
`

// doupWorld is a repo whose listed `cargo` ecosystem has nothing to update & whose `doup` ecosystem, which is not
// listed, has acme at 1.0.0 with an update to 1.1.0, & its release notes in a notes plugin.
func doupWorld(t *testing.T, lock string) (*world, *remote) {
	t.Helper()
	r := newRemote(t, repoOptions{}, "serde 1.2.3")
	r.write("deps/doup.txt", "acme 1.0.0\n")
	if lock != "" {
		r.write("doup.lock", lock)
	}
	git(t, r.src, "add", "-A")
	git(t, r.src, "commit", "-q", "-m", "doup")
	git(t, r.src, "push", "-q", "origin", "HEAD:refs/heads/main")

	w := newWorld()
	w.versions["acme"] = &doupplugin.Versions{Next: "1.1.0"}
	w.notes["acme"] = []doupplugin.EcosystemReleaseNote{{Version: "1.1.0", URL: "https://ghcr.io/acme/plugin"}}
	w.notesPlugins["github"] = &fakeNotesPlugin{notes: map[string]doupplugin.NotesReleaseNote{
		"1.1.0": {Version: "1.1.0", URL: "https://github.com/acme/plugin/releases/v1.1.0", Body: "Acme's 1.1.0"},
	}}
	w.sources["acme"] = []doupplugin.ReleaseSource{
		{Notes: "github", Source: map[string]any{"repository": "acme/plugin"}, Versions: []string{"1.1.0"}},
	}
	return w, r
}

func updateWithVersion(t *testing.T, w *world, r *remote, version string) (*doupcore.UpdateReport, *bytes.Buffer) {
	t.Helper()
	logs := &bytes.Buffer{}
	opts := options(w, bot(r), scratch(t), nil)
	opts.Version = version
	opts.Logger = slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	return update(t, opts), logs
}

func names(loads []loaded) []string {
	out := make([]string, len(loads))
	for i, l := range loads {
		out[i] = l.Name
	}
	return out
}

// Scenarios: "Not listed" & "A pull request".
func TestDoupEcosystemIsAddedAndUpdatesBecomePullRequests(t *testing.T) {
	w, r := doupWorld(t, doupEcosystemLock)

	report, logs := updateWithVersion(t, w, r, "0.2.0")
	requireSuccess(t, report)
	assert.ElementsMatch(t, []string{"cargo", "doup"}, names(w.ecosystemLoads))
	pr := w.pr(r.bare, branchOf(t, report.Repos[0], "acme", doupcore.Next))
	require.NotNil(t, pr)
	assert.Equal(t, "1.1.0", pr.Version)
	assert.Contains(t, pr.Body, "Acme's 1.1.0")
	assert.Equal(t, "acme 1.1.0", r.file(pr.HeadBranch, "deps/doup.txt"))
	assert.Empty(t, warnings(logs))
}

// Scenario: "A new doup".
func TestDoupEcosystemThatIsNotLockedIsSkippedWithAWarning(t *testing.T) {
	w, r := doupWorld(t, "")
	w.versions["serde"] = &doupplugin.Versions{Next: "1.4.0"}

	report, logs := updateWithVersion(t, w, r, "0.2.0")
	requireSuccess(t, report)
	assert.Equal(t, []string{"cargo"}, names(w.ecosystemLoads))
	assert.Len(t, w.openPRs(r.bare), 1, "the listed ecosystem is still updated")
	require.Len(t, warnings(logs), 1)
	assert.Contains(t, warnings(logs)[0], "doup")
	assert.Contains(t, warnings(logs)[0], "doup lock")
}

// Scenario: "A development build".
func TestDevelopmentBuildAddsNoEcosystem(t *testing.T) {
	w, r := doupWorld(t, doupEcosystemLock)

	report, logs := updateWithVersion(t, w, r, "0.0.0-dev")
	requireSuccess(t, report)
	assert.Equal(t, []string{"cargo"}, names(w.ecosystemLoads))
	assert.Empty(t, warnings(logs))
}

// Scenarios: "Named by id" & "Explicit".
func TestListedDoupEcosystemWins(t *testing.T) {
	r := newRemote(t, repoOptions{ecosystems: []string{"doup"}}, "acme 1.0.0")
	w := newWorld()

	report, _ := updateWithVersion(t, w, r, "0.2.0")
	requireSuccess(t, report)
	assert.Equal(t, []string{"doup"}, names(w.ecosystemLoads))
	assert.NotContains(t, strings.Join(names(w.ecosystemLoads), ","), "doup,doup")
}
