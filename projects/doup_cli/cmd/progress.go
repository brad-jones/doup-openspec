package main

import (
	"fmt"
	"io"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

var (
	styleRepo   = lipgloss.NewStyle().Bold(true)
	styleFaint  = lipgloss.NewStyle().Faint(true)
	styleDone   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleFailed = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleUpdate = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

// progress writes a line to stderr for each event of a run, see ADR-0030. doup_core never calls it concurrently.
type progress struct {
	w       io.Writer
	secrets *secrets
	local   bool
	// tasks are the labels of the tasks that have a line, by id, until they finish.
	tasks map[doupcore.TaskID]string
}

func newProgress(w io.Writer, profile colorprofile.Profile, s *secrets, local bool) *progress {
	return &progress{w: &colorprofile.Writer{Forward: w, Profile: profile}, secrets: s, local: local}
}

func (p *progress) observe(event doupcore.Event) {
	if line := p.line(event); line != "" {
		_, _ = fmt.Fprintln(p.w, p.secrets.mask(line))
	}
}

func (p *progress) line(event doupcore.Event) string {
	switch e := event.(type) {
	case doupcore.RunStarted:
		var mode []string
		if p.local {
			mode = append(mode, "local")
		}
		if e.DryRun {
			mode = append(mode, "dry run")
		}
		line := fmt.Sprintf("doup %s: updating %s", version, plural(e.Repos, "repo"))
		if len(mode) > 0 {
			line += " (" + strings.Join(mode, ", ") + ")"
		}
		return line
	case doupcore.RepoStarted:
		return repoLine(e.Repo, styleFaint.Render("started"))
	case doupcore.StageEntered:
		return repoLine(e.Repo, styleFaint.Render(e.Stage.String()))
	case doupcore.UpdateAvailable:
		versions := []string{e.Current}
		if e.Next != "" {
			versions = append(versions, "next "+e.Next)
		}
		if e.Latest != "" && e.Latest != e.Next {
			versions = append(versions, "latest "+e.Latest)
		}
		return repoLine(e.Repo, fmt.Sprintf("%s %s %s %s", styleUpdate.Render("update available:"), e.Plugin,
			e.Dependency, strings.Join(versions, " -> ")))
	case doupcore.BranchInspecting:
		// The line comes once the branch is inspected, with the count.
		return ""
	case doupcore.BranchInspected:
		line := fmt.Sprintf("inspected %s (%d/%d)", e.Branch, e.Done, e.Total)
		if e.Err != nil {
			line += ": " + styled(styleFailed, e.Err.Error())
		}
		return repoLine(e.Repo, line)
	case doupcore.TaskStarted:
		// Only a top level task of no one repo gets lines: a repo's tasks have their stage's, & parts have their parent's.
		if e.Parent != "" || e.Repo != nil {
			return ""
		}
		if p.tasks == nil {
			p.tasks = map[doupcore.TaskID]string{}
		}
		p.tasks[e.ID] = e.Label
		return taskLine(e.Label, styleFaint.Render("started"))
	case doupcore.TaskFinished:
		label, ok := p.tasks[e.ID]
		if !ok {
			return ""
		}
		delete(p.tasks, e.ID)
		if e.Err != nil {
			return taskLine(label, styled(styleFailed, "failed: "+e.Err.Error()))
		}
		return taskLine(label, styleDone.Render("finished"))
	case doupcore.ActionPlanned:
		return repoLine(e.Repo, "planned: "+e.Action.Describe())
	case doupcore.ActionFinished:
		return repoLine(e.Repo, outcomeLine(e.Action, e.Outcome))
	case doupcore.RepoFinished:
		return repoLine(e.Repo, repoOutcome(e.Report))
	case doupcore.RunFinished:
		failed := len(e.Report.FailedRepos())
		return fmt.Sprintf("doup: finished %s, %d not successful", plural(len(e.Report.Repos), "repo"), failed)
	default:
		return ""
	}
}

func repoLine(repo doupcore.RepoID, text string) string {
	return styleRepo.Render(repo.Origin) + ": " + text
}

// taskLine is a line about a task of no one repo, naming it in place of an origin.
func taskLine(label, text string) string {
	return styleRepo.Render(label) + ": " + text
}

func outcomeLine(action doupcore.Action, outcome doupcore.Outcome) string {
	line := outcomeStyle(outcome.Kind).Render(outcome.Kind.String()) + ": " + action.Describe()
	switch {
	case outcome.Err != nil:
		line += ": " + styled(styleFailed, outcome.Err.Error())
	case outcome.URL != "":
		line += " " + outcome.URL
	}
	return line
}

func outcomeStyle(kind doupcore.OutcomeKind) lipgloss.Style {
	switch kind {
	case doupcore.OutcomeDone:
		return styleDone
	case doupcore.OutcomeFailed:
		return styleFailed
	default:
		return styleFaint
	}
}

// repoOutcome sums up how a repo turned out, eg: `finished: 1 done, 2 skipped`.
func repoOutcome(report *doupcore.RepoReport) string {
	if report.Err != nil {
		return styled(styleFailed, "failed: "+report.Err.Error())
	}
	counts := map[doupcore.OutcomeKind]int{}
	for _, result := range report.Actions {
		counts[result.Outcome.Kind]++
	}
	var parts []string
	for _, kind := range []doupcore.OutcomeKind{
		doupcore.OutcomePlanned, doupcore.OutcomeDone, doupcore.OutcomeFailed,
		doupcore.OutcomeSkipped, doupcore.OutcomeNotAttempted,
	} {
		if counts[kind] > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", counts[kind], kind))
		}
	}
	if n := len(report.DependencyErrors); n > 0 {
		parts = append(parts, styleFailed.Render(plural(n, "dependency error")))
	}
	if len(parts) == 0 {
		return "finished: nothing to do"
	}
	return "finished: " + strings.Join(parts, ", ")
}

// styled renders each line of text on its own, as lipgloss pads every line of a block to the same width.
func styled(style lipgloss.Style, text string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		lines[i] = style.Render(line)
	}
	return strings.Join(lines, "\n")
}

// plural is n & noun, eg: `1 repo` or `2 repos`.
func plural(n int, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return fmt.Sprintf("%d %ss", n, noun)
}
