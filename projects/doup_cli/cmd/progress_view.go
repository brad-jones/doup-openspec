package main

import (
	"fmt"
	"strings"
	"time"

	bubblesprogress "charm.land/bubbles/v2/progress"
	"charm.land/lipgloss/v2"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

const (
	// maxRowsRepos is the most repos a run can have & still get a row per repo & pull part, see ADR-0043.
	maxRowsRepos = 5
	// maxParts is the most parts of a pull with a row each.
	maxParts = 4
	barWidth = 24
	// bounceWidth is the width of the block bouncing in a bar of unknown total.
	bounceWidth = 6
)

var (
	styleSpinner = lipgloss.NewStyle().Foreground(lipgloss.Color("6"))
	styleStage   = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	styleBounce  = lipgloss.NewStyle().Foreground(lipgloss.Color("5"))
	styleBarRest = lipgloss.NewStyle().Foreground(lipgloss.Color("8"))
	bar          = bubblesprogress.New(bubblesprogress.WithWidth(barWidth), bubblesprogress.WithoutPercentage(),
		bubblesprogress.WithDefaultBlend())
)

// view is the live region's frame for state s at now, in a terminal of width & height, saying the run is stopping when
// it is. It is a row per repo & pull for small runs, & a single line for larger ones, which scales to any number.
func view(s *progressState, now time.Time, width, height int, stopping bool) []string {
	if !s.started || s.ended {
		return nil
	}
	if s.total > maxRowsRepos {
		return []string{viewSummary(s, now, stopping)}
	}
	return viewRows(s, now, height, stopping)
}

// viewRows is a row per pull & its parts downloading, a row per repo, & a summary line, within height.
func viewRows(s *progressState, now time.Time, height int, stopping bool) []string {
	var pulls []string
	for _, p := range s.pulls {
		pulls = append(pulls, pullRows(p, now)...)
	}
	repos := repoRows(s, now)
	room := max(height-1, 1) - 1 // the summary line's
	if len(pulls)+len(repos) > room && len(repos) > 0 {
		keep := max(room-len(pulls)-1, 0)
		hidden := len(repos) - keep
		repos = append(repos[:keep:keep], styleFaint.Render(fmt.Sprintf("  +%d more repos", hidden)))
	}
	if over := len(pulls) + len(repos) - room; over > 0 {
		pulls = pulls[:max(len(pulls)-over, 0)]
	}
	frame := append(pulls, repos...)
	summary := fmt.Sprintf("%d/%d repos done", s.done, s.total)
	if s.failed > 0 {
		summary += ", " + styleFailed.Render(fmt.Sprintf("%d failed", s.failed))
	}
	summary += " · " + elapsed(now.Sub(s.start))
	if stopping {
		summary += " · " + styleFailed.Render("stopping, cleaning up…")
	}
	return append(frame, styleFaint.Render(summary))
}

// pullRows are a pull's row, with its bytes so far, & a row per part downloading, up to maxParts, then how many more
// are downloading & complete.
func pullRows(p *taskProgress, now time.Time) []string {
	done, total, unknown := pulled(p)
	size := bytesText(done)
	if !unknown && total > 0 {
		size += " / " + bytesText(total)
	}
	rows := []string{fmt.Sprintf("%s %s  %s", spin(now, p.started), styleRepo.Render(p.event.Label),
		styleFaint.Render("pulling "+size))}
	downloading, complete, shown := 0, 0, 0
	for _, part := range p.parts {
		if part.finished {
			complete++
			continue
		}
		downloading++
		if shown == maxParts {
			continue
		}
		shown++
		figures := bytesText(part.done)
		if part.total > 0 {
			figures += " / " + bytesText(part.total)
		}
		rows = append(rows, fmt.Sprintf("    %s %s %s", pad(part.event.Label, 3),
			gauge(part.done, part.total, now, part.started), styleFaint.Render(figures)))
	}
	var rest []string
	if downloading > shown {
		rest = append(rest, fmt.Sprintf("+%d more downloading", downloading-shown))
	}
	if complete > 0 {
		rest = append(rest, fmt.Sprintf("%d complete", complete))
	}
	if len(rest) > 0 {
		rows = append(rows, styleFaint.Render("    "+strings.Join(rest, ", ")))
	}
	return rows
}

// repoRows are a row per repo in progress: its short origin, stage, what it's doing in that stage & how long it's
// taken. The origin is short, as the repo's permanent lines name it in full.
func repoRows(s *progressState, now time.Time) []string {
	width := 0
	for _, r := range s.repos {
		width = max(width, lipgloss.Width(shortOrigin(r.id.Origin)))
	}
	rows := make([]string, 0, len(s.repos))
	for _, r := range s.repos {
		var detail string
		switch r.stage {
		case doupcore.StagePlugins:
			if len(s.pulls) > 0 {
				detail = styleFaint.Render("waiting on images")
			}
		case doupcore.StageLookup:
			if t := r.lookup; t != nil {
				detail = gauge(t.done, t.total, now, t.started) + fmt.Sprintf(" %d/%d", t.done, t.total)
			}
			if r.updates > 0 {
				detail += styleUpdate.Render("  " + plural(r.updates, "update"))
			}
		case doupcore.StageObserve:
			if r.branches > 0 {
				detail = fmt.Sprintf("inspected %d/%d branches", r.branchesDone, r.branches)
			}
		case doupcore.StageExecute:
			detail = r.action
		}
		row := fmt.Sprintf("%s %s  %s ", spin(now, s.start), pad(shortOrigin(r.id.Origin), width),
			styleStage.Render(pad(r.stage.String(), 9)))
		if detail != "" {
			row += detail + "  "
		}
		rows = append(rows, row+styleFaint.Render(elapsed(now.Sub(r.started))))
	}
	return rows
}

// viewSummary is one line summing the run up: repos done of all & failed, bytes pulled, repos in each stage (with
// their lookups' count) & how long it's taken.
func viewSummary(s *progressState, now time.Time, stopping bool) string {
	parts := []string{fmt.Sprintf("%d/%d repos", s.done, s.total)}
	if s.failed > 0 {
		parts = append(parts, styleFailed.Render(fmt.Sprintf("%d failed", s.failed)))
	}
	if len(s.pulls) > 0 {
		var done, total int64
		unknown := false
		for _, p := range s.pulls {
			d, t, u := pulled(p)
			done, total, unknown = done+d, total+t, unknown || u
		}
		text := "pulling " + plural(len(s.pulls), "image") + " " + bytesText(done)
		if !unknown && total > 0 {
			text += "/" + bytesText(total)
		}
		parts = append(parts, text)
	}
	stages := map[doupcore.Stage]int{}
	var looked, lookups int64
	for _, r := range s.repos {
		stages[r.stage]++
		if r.lookup != nil {
			looked, lookups = looked+r.lookup.done, lookups+r.lookup.total
		}
	}
	for stage := doupcore.StageClone; stage <= doupcore.StageExecute; stage++ {
		n := stages[stage]
		if n == 0 {
			continue
		}
		text := styleStage.Render(stage.String())
		if n > 1 {
			text += fmt.Sprintf(" ×%d", n)
		}
		if stage == doupcore.StageLookup && lookups > 0 {
			text += fmt.Sprintf(" %d/%d", looked, lookups)
		}
		parts = append(parts, text)
	}
	if stopping {
		parts = append(parts, styleFailed.Render("stopping, cleaning up…"))
	}
	return fmt.Sprintf("%s %s %s  %s", spin(now, s.start), bar.ViewAs(float64(s.done)/float64(max(s.total, 1))),
		strings.Join(parts, styleFaint.Render(" · ")), styleFaint.Render(elapsed(now.Sub(s.start))))
}

// spin is a spinner's frame at now, for something going since since, the same frames as doup init's spinner.
func spin(now, since time.Time) string {
	return styleSpinner.Render(spinnerFrames[int(now.Sub(since)/frameInterval)%len(spinnerFrames)])
}

// gauge is a bar of done out of total, or a block bouncing along it when the total isn't known.
func gauge(done, total int64, now, since time.Time) string {
	if total > 0 {
		return bar.ViewAs(min(1, float64(done)/float64(total)))
	}
	span := barWidth - bounceWidth
	pos := int(now.Sub(since)/frameInterval) % (2 * span)
	if pos > span {
		pos = 2*span - pos
	}
	return styleBarRest.Render(strings.Repeat("░", pos)) + styleBounce.Render(strings.Repeat("█", bounceWidth)) +
		styleBarRest.Render(strings.Repeat("░", span-pos))
}

// pad is s padded with spaces to width cells.
func pad(s string, width int) string {
	if w := lipgloss.Width(s); w < width {
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

// shortOrigin is an origin without its scheme, user or `.git`, eg: `github.com/acme/app`.
func shortOrigin(origin string) string {
	if _, rest, ok := strings.Cut(origin, "://"); ok {
		origin = rest
	}
	if _, rest, ok := strings.Cut(origin, "@"); ok {
		origin = rest
	}
	return strings.TrimSuffix(origin, ".git")
}
