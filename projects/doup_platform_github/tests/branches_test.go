package tests

import (
	"fmt"
	"strings"
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func inspect(t *testing.T, plugin *running, prefix string) doupplugin.RemoteBranches {
	t.Helper()
	inspected, err := plugin.InspectBranches(t.Context(), doupplugin.InspectBranchesParams{HeadBranchPrefix: prefix})
	require.NoError(t, err)
	return inspected
}

func branchNamed(t *testing.T, inspected doupplugin.RemoteBranches, name string) doupplugin.RemoteBranch {
	t.Helper()
	for _, branch := range inspected.Branches {
		if branch.Name == name {
			return branch
		}
	}
	require.Failf(t, "branch not found", "%s isn't in %+v", name, inspected.Branches)
	return doupplugin.RemoteBranch{}
}

// Scenarios: Default branch, & the platform interface's Branches found.
func TestDefaultBranch(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/cargo/serde", &fakeComparison{Emails: []string{"bot@doup.dev"}})
	fake.addBranch("feature/x", &fakeComparison{})
	plugin := start(t, fake.env())
	inspected := inspect(t, plugin, "doup/")
	assert.Equal(t, "main", inspected.DefaultBranch)
	assert.Equal(t, sha("main"), inspected.DefaultTip)
	assert.Equal(t, []doupplugin.RemoteBranch{{
		Name: "doup/cargo/serde", Tip: sha("doup/cargo/serde"),
		Comparison: &doupplugin.BranchComparison{Authors: []string{"bot@doup.dev"}, Behind: false},
	}}, inspected.Branches)
}

// Scenario: Empty repository.
func TestEmptyRepository(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.update(func(f *fakeGitHub) { f.empty = true })
	plugin := start(t, fake.env())
	_, err := plugin.InspectBranches(t.Context(), doupplugin.InspectBranchesParams{HeadBranchPrefix: "doup/"})
	causes(t, err, doupplugin.ErrNotFound)
}

// Scenario: Prefix inside a name.
func TestPrefixInsideAName(t *testing.T) {
	fake := newFakeGitHub(t, "")
	for _, name := range []string{"doup/cargo-serde", "doup/cargo/x", "feature/x"} {
		fake.addBranch(name, &fakeComparison{})
	}
	plugin := start(t, fake.env())
	inspected := inspect(t, plugin, "doup/cargo-")
	require.Len(t, inspected.Branches, 1)
	assert.Equal(t, "doup/cargo-serde", inspected.Branches[0].Name)
}

// Scenario: Many branches.
func TestManyBranchesFound(t *testing.T) {
	fake := newFakeGitHub(t, "")
	for i := range 250 {
		fake.addBranch(fmt.Sprintf("doup/cargo/dep-%03d", i), &fakeComparison{})
	}
	plugin := start(t, fake.env())
	assert.Len(t, inspect(t, plugin, "doup/").Branches, 250)
}

// Scenario: Default branch moves.
func TestDefaultBranchMoves(t *testing.T) {
	fake := newFakeGitHub(t, "")
	for i := range 10 {
		fake.addBranch(fmt.Sprintf("doup/cargo/dep-%d", i), &fakeComparison{Emails: []string{"bot@doup.dev"}})
	}
	fake.update(func(f *fakeGitHub) {
		f.onCompare = func(string, string) {
			f.update(func(f *fakeGitHub) { f.refs["main"] = sha("B") })
		}
	})
	plugin := start(t, fake.env())
	inspected := inspect(t, plugin, "doup/")
	assert.Equal(t, sha("main"), inspected.DefaultTip)
	compares := 0
	for _, request := range fake.recorded() {
		if strings.Contains(request.URL.Path, "/compare/") {
			compares++
			assert.Contains(t, request.URL.Path, "/compare/"+sha("main")+"...")
		}
	}
	assert.Equal(t, 10, compares)
	for _, branch := range inspected.Branches {
		assert.NotNil(t, branch.Comparison, branch.Name)
	}
}

// Scenarios: Two authors over many commits, & the platform interface's Two authors.
func TestTwoAuthorsOverManyCommits(t *testing.T) {
	fake := newFakeGitHub(t, "")
	emails := []string{}
	for range 150 {
		emails = append(emails, "bot@doup.dev")
	}
	emails = append(emails, "dev@acme.com")
	for range 149 {
		emails = append(emails, "bot@doup.dev")
	}
	fake.addBranch("doup/cargo/serde", &fakeComparison{Emails: emails})
	plugin := start(t, fake.env())
	branch := branchNamed(t, inspect(t, plugin, "doup/"), "doup/cargo/serde")
	require.NotNil(t, branch.Comparison)
	assert.Equal(t, []string{"bot@doup.dev", "dev@acme.com"}, branch.Comparison.Authors)
}

// Scenarios: Merged branch, & the platform interface's Merged branch.
func TestMergedBranch(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/cargo/serde", &fakeComparison{BehindBy: 4})
	plugin := start(t, fake.env())
	branch := branchNamed(t, inspect(t, plugin, "doup/"), "doup/cargo/serde")
	require.NotNil(t, branch.Comparison)
	assert.NotNil(t, branch.Comparison.Authors)
	assert.Empty(t, branch.Comparison.Authors)
}

// Scenarios: Behind & Up to date.
func TestBehindAndUpToDate(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/behind", &fakeComparison{BehindBy: 3, Emails: []string{"bot@doup.dev"}})
	fake.addBranch("doup/current", &fakeComparison{Emails: []string{"bot@doup.dev"}})
	plugin := start(t, fake.env())
	inspected := inspect(t, plugin, "doup/")
	assert.True(t, branchNamed(t, inspected, "doup/behind").Comparison.Behind)
	assert.False(t, branchNamed(t, inspected, "doup/current").Comparison.Behind)
}

// Scenarios: Unrelated histories, & the platform interface's Unrelated histories.
func TestUnrelatedHistories(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/orphan", nil)
	plugin := start(t, fake.env())
	branch := branchNamed(t, inspect(t, plugin, "doup/"), "doup/orphan")
	assert.Equal(t, sha("doup/orphan"), branch.Tip)
	assert.Nil(t, branch.Comparison)
}

// Scenario: Commit without an author email.
func TestCommitWithoutAnAuthorEmail(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/cargo/serde", &fakeComparison{Emails: []string{""}})
	plugin := start(t, fake.env())
	assert.Nil(t, branchNamed(t, inspect(t, plugin, "doup/"), "doup/cargo/serde").Comparison)
}

// GitHub listing fewer commits than it counts is the third reason a comparison can't be trusted.
func TestFewerCommitsThanCounted(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/cargo/serde", &fakeComparison{Emails: []string{"bot@doup.dev"}, Total: 2})
	plugin := start(t, fake.env())
	assert.Nil(t, branchNamed(t, inspect(t, plugin, "doup/"), "doup/cargo/serde").Comparison)
}

// Scenario: Deleted mid-inspection.
func TestDeletedMidInspection(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addBranch("doup/kept", &fakeComparison{Emails: []string{"bot@doup.dev"}})
	fake.addBranch("doup/gc", &fakeComparison{Emails: []string{"bot@doup.dev"}})
	fake.update(func(f *fakeGitHub) {
		f.onCompare = func(string, string) {
			f.update(func(f *fakeGitHub) {
				delete(f.refs, "doup/kept")
				delete(f.refs, "doup/gc")
				// GitHub has dropped the commits of one of them, too.
				delete(f.comparisons, sha("main")+"..."+sha("doup/gc"))
			})
		}
	})
	plugin := start(t, fake.env())
	inspected := inspect(t, plugin, "doup/")
	assert.Equal(t, sha("doup/kept"), branchNamed(t, inspected, "doup/kept").Tip)
	gc := branchNamed(t, inspected, "doup/gc")
	assert.Equal(t, sha("doup/gc"), gc.Tip)
	assert.Nil(t, gc.Comparison)
}
