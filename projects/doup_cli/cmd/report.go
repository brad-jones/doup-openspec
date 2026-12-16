package main

import (
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// reportIndent lines details up under an action's description, after its padded status.
const reportIndent = "                "

// writeReport writes what happened in each repo to w, ported from the Rust version's `render`.
func writeReport(w io.Writer, profile colorprofile.Profile, s *secrets, report *doupcore.UpdateReport) {
	var b strings.Builder
	for _, repo := range report.Repos {
		writeRepo(&b, repo)
	}
	summary := fmt.Sprintf("\n%s, %d not successful", plural(len(report.Repos), "repo"), len(report.FailedRepos()))
	if report.DryRun {
		summary += " (dry run)"
	}
	b.WriteString(summary + "\n")
	_, _ = io.WriteString(&colorprofile.Writer{Forward: w, Profile: profile}, s.mask(b.String()))
}

func writeRepo(b *strings.Builder, repo *doupcore.RepoReport) {
	fmt.Fprintf(b, "\n%s\n", styleRepo.Render(repo.Repo.Origin))
	for _, err := range repo.DependencyErrors {
		writeEntry(b, styleFailed.Render("error"), err.Error())
	}
	for _, result := range repo.Actions {
		kind := result.Outcome.Kind
		writeEntry(b, outcomeStyle(kind).Render(kind.String()), result.Action.Describe())
		if result.Action.Reason != nil {
			writeEntry(b, "", result.Action.Reason.String())
		}
		switch {
		case result.Outcome.Err != nil:
			writeEntry(b, "", styled(styleFailed, result.Outcome.Err.Error()))
		case result.Outcome.URL != "":
			writeEntry(b, "", result.Outcome.URL)
		}
	}
	if repo.Err != nil {
		writeEntry(b, styleFailed.Render("error"), repo.Err.Error())
	} else if len(repo.Actions) == 0 && len(repo.DependencyErrors) == 0 {
		b.WriteString("  nothing to do\n")
	}
}

// writeEntry writes text after a status padded to line up, indenting any further lines of text under the first.
func writeEntry(b *strings.Builder, status, text string) {
	pad := len(reportIndent) - 2 - lipgloss.Width(status)
	text = strings.ReplaceAll(strings.TrimRight(text, "\n"), "\n", "\n"+reportIndent)
	fmt.Fprintf(b, "  %s%s%s\n", status, strings.Repeat(" ", max(pad, 1)), text)
}
