package main

import (
	"bytes"
	"errors"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/stretchr/testify/assert"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
)

func render(s *secrets, report *doupcore.UpdateReport) string {
	var buf bytes.Buffer
	writeReport(&buf, colorprofile.NoTTY, s, report)
	return buf.String()
}

// Scenario: "Mixed outcomes".
func TestReportShowsEveryRepoActionAndError(t *testing.T) {
	pr := &doupplugin.PullRequest{Number: 7}
	closePR := doupcore.Action{
		Kind: doupcore.ActionClosePr, PullRequest: pr, Branch: "doup/go/old",
		Reason: doupcore.CloseReason{Kind: doupcore.CloseNoLongerUsed},
	}
	deleteBranch := doupcore.Action{
		Kind: doupcore.ActionDeleteBranch, Branch: "doup/go/old",
		Reason: doupcore.DeleteReason{Kind: doupcore.DeleteClosing},
	}
	report := &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{
		{
			Repo: doupcore.RepoID{Index: 0, Origin: "https://github.com/acme/one.git"},
			Actions: []doupcore.ActionResult{
				{Action: createSync, Outcome: doupcore.Outcome{
					Kind: doupcore.OutcomeDone,
					URL:  "https://github.com/acme/one/pull/12",
				}},
				{Action: closePR, Outcome: doupcore.Outcome{
					Kind: doupcore.OutcomeFailed,
					Err: &doupcore.ActionError{
						Action: closePR.Describe(), Op: doupcore.OpClosePr,
						Err: errors.New("403 forbidden\nresource not accessible"),
					},
				}},
				{Action: deleteBranch, Outcome: doupcore.Outcome{Kind: doupcore.OutcomeNotAttempted}},
			},
		},
		{
			Repo: doupcore.RepoID{Index: 1, Origin: "https://github.com/acme/two.git"},
			Err:  &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("repository not found")},
		},
	}}
	assert.Equal(t, `
https://github.com/acme/one.git
  done          create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next)
                `+createSync.Reason.String()+`
                https://github.com/acme/one/pull/12
  failed        close PR #7: doup/go/old
                `+closePR.Reason.String()+`
                failed to close the pull request (close PR #7: doup/go/old): 403 forbidden
                resource not accessible
  not attempted delete branch: doup/go/old
                `+deleteBranch.Reason.String()+`

https://github.com/acme/two.git
  error         failed to clone the repo: repository not found

2 repos, 2 not successful
`, render(&secrets{}, report))
}

// Scenarios: "Nothing to do" & "Local dry run".
func TestReportSaysWhenThereIsNothingToDo(t *testing.T) {
	got := render(&secrets{}, &doupcore.UpdateReport{DryRun: true, Repos: []*doupcore.RepoReport{{Repo: testRepo}}})
	assert.Equal(t, "\n"+testRepo.Origin+"\n  nothing to do\n\n1 repo, 0 not successful (dry run)\n", got)

	planned := render(&secrets{}, &doupcore.UpdateReport{DryRun: true, Repos: []*doupcore.RepoReport{{
		Repo: testRepo, Actions: []doupcore.ActionResult{{Action: createSync}},
	}}})
	assert.Contains(t, planned, "  planned       create PR: go golang.org/x/sync")
}

// Scenario: "Push rejected".
func TestReportShowsAnErrorsWholeChain(t *testing.T) {
	err := &doupcore.ActionError{
		Action: createSync.Describe(), Op: doupcore.OpPush,
		Err: errors.New("git push: ! [rejected] doup/go/x (stale info)"),
	}
	got := render(&secrets{}, &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
		Repo: testRepo, Actions: []doupcore.ActionResult{{
			Action:  createSync,
			Outcome: doupcore.Outcome{Kind: doupcore.OutcomeFailed, Err: err},
		}},
	}}})
	assert.Contains(t, got, "failed to push the branch (create PR: go golang.org/x/sync 0.7.0 -> 0.8.0 (next)): "+
		"git push: ! [rejected] doup/go/x (stale info)")
}

// Scenario: "Token in origin".
func TestReportMasksKnownSecrets(t *testing.T) {
	s := &secrets{}
	s.add("ghp_secret")
	got := render(s, &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
		Repo: doupcore.RepoID{Origin: "https://x-access-token:ghp_secret@github.com/acme/app"},
		Err:  &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("auth ghp_secret refused")},
	}}})
	assert.NotContains(t, got, "ghp_secret")
}
