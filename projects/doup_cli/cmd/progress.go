package main

import (
	"context"
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

var (
	styleRepo   = lipgloss.NewStyle().Bold(true)
	styleFaint  = lipgloss.NewStyle().Faint(true)
	styleDone   = lipgloss.NewStyle().Foreground(lipgloss.Color("2"))
	styleFailed = lipgloss.NewStyle().Foreground(lipgloss.Color("1"))
	styleUpdate = lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
)

// progressRenderer shows a run's progress on stderr, from its events (ADR-0030), live or plain (ADR-0043).
// doup_core never calls observe concurrently.
type progressRenderer interface {
	observe(doupcore.Event)
	// close stops showing progress, clearing anything drawn live, before the report is written.
	close()
}

// progress is a run's progress renderer, or none when progress is silenced. Its zero value shows nothing.
type progress struct {
	renderer progressRenderer
}

// newProgress shows the progress of a run started with ctx, live or plain as --progress picked, or nothing at the
// quiet levels.
func (a *app) newProgress(ctx context.Context, local bool) progress {
	if !a.showProgress() {
		return progress{}
	}
	if a.liveProgress {
		return progress{renderer: a.newLiveProgress(ctx, local)}
	}
	return progress{renderer: a.newPlainProgress(local)}
}

// observer is the run's observer, nil when progress is silenced.
func (p progress) observer() func(doupcore.Event) {
	if p.renderer == nil {
		return nil
	}
	return p.renderer.observe
}

func (p progress) close() {
	if p.renderer != nil {
		p.renderer.close()
	}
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

// repoOutcome sums up how a repo turned out, eg: `finished: 1 done, 2 skipped`, styled.
func repoOutcome(report *doupcore.RepoReport) string {
	if report.Err != nil {
		return styled(styleFailed, "failed: "+report.Err.Error())
	}
	summary := repoSummary(report)
	if n := len(report.DependencyErrors); n > 0 {
		summary = strings.Replace(
			summary,
			plural(n, "dependency error"),
			styleFailed.Render(plural(n, "dependency error")),
			1,
		)
	}
	return "finished: " + summary
}

// repoSummary counts a finished repo's outcomes, eg: `1 done, 2 skipped`, or `nothing to do`, unstyled. A repo that
// failed is summed up by its error instead.
func repoSummary(report *doupcore.RepoReport) string {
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
		parts = append(parts, plural(n, "dependency error"))
	}
	if len(parts) == 0 {
		return "nothing to do"
	}
	return strings.Join(parts, ", ")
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
