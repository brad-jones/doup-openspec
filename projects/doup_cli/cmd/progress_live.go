package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/charmbracelet/colorprofile"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// frameInterval is how often the live region is redrawn, as often as a spinner turns.
const frameInterval = spinnerInterval

// liveProgress draws a run's progress live, see ADR-0043: results become permanent lines, & a region below them, drawn
// on a ticker, shows the work in progress. observe only updates the state & prints permanent lines, so a slow terminal
// never slows the run (ADR-0030).
type liveProgress struct {
	w       *stderrWriter
	profile colorprofile.Profile
	secrets *secrets
	ctx     context.Context
	now     func() time.Time

	mu    sync.Mutex
	state *progressState

	stop      chan struct{}
	stopped   chan struct{}
	closeOnce sync.Once
}

func (a *app) newLiveProgress(ctx context.Context, local bool) progressRenderer {
	l := &liveProgress{
		w:       a.stderr,
		profile: a.errProfile,
		secrets: a.secrets,
		ctx:     ctx,
		now:     time.Now,
		state:   newProgressState(local),
		stop:    make(chan struct{}),
		stopped: make(chan struct{}),
	}
	l.w.attach(terminalSize(l.w.w))
	go l.loop()
	return l
}

// loop draws the region every frameInterval, until closed.
func (l *liveProgress) loop() {
	defer close(l.stopped)
	ticker := time.NewTicker(frameInterval)
	defer ticker.Stop()
	for {
		select {
		case <-l.stop:
			return
		case <-ticker.C:
			l.draw()
		}
	}
}

func (l *liveProgress) draw() {
	width, height := l.w.size()
	l.mu.Lock()
	frame := view(l.state, l.now(), width, height, l.ctx.Err() != nil)
	l.mu.Unlock()
	for i, line := range frame {
		frame[i] = styleFor(l.profile, l.secrets.mask(line))
	}
	l.w.draw(frame)
}

func (l *liveProgress) observe(event doupcore.Event) {
	l.mu.Lock()
	line := l.state.apply(event, l.now())
	l.mu.Unlock()
	if line != "" {
		_, _ = io.WriteString(l.w, styleFor(l.profile, l.secrets.mask(line))+"\n")
	}
}

// close stops drawing, waits for the last frame & clears the region. It can be called more than once.
func (l *liveProgress) close() {
	l.closeOnce.Do(func() {
		close(l.stop)
		<-l.stopped
		l.w.detach()
	})
}

// styleFor is text with its styles made what profile can show, & none for no terminal.
func styleFor(profile colorprofile.Profile, text string) string {
	var b bytes.Buffer
	_, _ = (&colorprofile.Writer{Forward: &b, Profile: profile}).Write([]byte(text))
	return b.String()
}

// progressState is all a frame is drawn from.
type progressState struct {
	local, dry     bool
	start          time.Time
	total          int
	done, failed   int
	started, ended bool
	// repos are the repos in progress, in the order they started.
	repos []*repoProgress
	// tasks are the tasks in progress, & pulls the top level ones of no one repo, in the order they started.
	tasks map[doupcore.TaskID]*taskProgress
	pulls []*taskProgress
}

type repoProgress struct {
	id      doupcore.RepoID
	started time.Time
	stage   doupcore.Stage
	lookup  *taskProgress
	// branches & branchesDone count the branches inspected with git.
	branches, branchesDone int
	updates                int
	// planned, finished & failed count its actions, & waiting holds those planned that haven't started or finished.
	planned, finished, failed int
	waiting                   map[doupcore.ActionID]bool
	// actions are the actions being carried out, in the order they started.
	actions []*actionProgress
}

// actionProgress is an action being carried out: its step, & while it applies, its tool & latest output line.
type actionProgress struct {
	id      doupcore.ActionID
	label   string
	started time.Time
	step    string
	tool    string
	line    string
	source  doupcore.OutputSource
}

func (r *repoProgress) action(id doupcore.ActionID) *actionProgress {
	for _, a := range r.actions {
		if a.id == id {
			return a
		}
	}
	return nil
}

type taskProgress struct {
	event    doupcore.TaskStarted
	started  time.Time
	done     int64
	total    int64
	finished bool
	parts    []*taskProgress
}

func newProgressState(local bool) *progressState {
	return &progressState{local: local, tasks: map[doupcore.TaskID]*taskProgress{}}
}

func (s *progressState) repo(id doupcore.RepoID) *repoProgress {
	for _, r := range s.repos {
		if r.id.Index == id.Index {
			return r
		}
	}
	return nil
}

// apply updates the state with event, which happened at now, & returns its permanent line, if it has one: only
// results get one, as the region shows the rest.
func (s *progressState) apply(event doupcore.Event, now time.Time) string {
	switch e := event.(type) {
	case doupcore.RunStarted:
		s.started, s.start, s.total, s.dry = true, now, e.Repos, e.DryRun
		var mode []string
		if s.local {
			mode = append(mode, "local")
		}
		if e.DryRun {
			mode = append(mode, "dry run")
		}
		line := fmt.Sprintf("doup %s: updating %s", version, plural(e.Repos, "repo"))
		if len(mode) > 0 {
			line += " (" + strings.Join(mode, ", ") + ")"
		}
		return styleFaint.Render(line)
	case doupcore.RepoStarted:
		s.repos = append(s.repos, &repoProgress{id: e.Repo, started: now, waiting: map[doupcore.ActionID]bool{}})
	case doupcore.StageEntered:
		if r := s.repo(e.Repo); r != nil {
			r.stage = e.Stage
		}
	case doupcore.UpdateAvailable:
		if r := s.repo(e.Repo); r != nil {
			r.updates++
		}
		versions := []string{e.Current}
		if e.Next != "" {
			versions = append(versions, "next "+e.Next)
		}
		if e.Latest != "" && e.Latest != e.Next {
			versions = append(versions, "latest "+e.Latest)
		}
		return resultLine(styleUpdate, "▲", e.Repo.Origin,
			fmt.Sprintf("%s %s %s", e.Plugin, e.Dependency, strings.Join(versions, " -> ")))
	case doupcore.BranchInspected:
		if r := s.repo(e.Repo); r != nil {
			r.branches, r.branchesDone = e.Total, e.Done
		}
		if e.Err != nil {
			return resultLine(styleUpdate, "▲", e.Repo.Origin,
				"left "+e.Branch+" alone, as it couldn't be compared: "+e.Err.Error())
		}
	case doupcore.TaskStarted:
		s.taskStarted(e, now)
	case doupcore.TaskProgress:
		if t := s.tasks[e.ID]; t != nil {
			t.done, t.total = e.Done, e.Total
		}
	case doupcore.TaskFinished:
		return s.taskFinished(e, now)
	case doupcore.ActionPlanned:
		if r := s.repo(e.Repo); r != nil {
			r.planned++
			r.waiting[e.ID] = true
		}
		if s.dry {
			return resultLine(styleFaint, "●", e.Repo.Origin, "planned: "+e.Action.Describe())
		}
	case doupcore.ActionStarted:
		if r := s.repo(e.Repo); r != nil {
			delete(r.waiting, e.ID)
			r.actions = append(r.actions, &actionProgress{id: e.ID, label: actionLabel(e.Action), started: now})
		}
	case doupcore.ActionStep:
		if a := s.action(e.Repo, e.ID); a != nil {
			a.step, a.tool, a.line = e.Step.String(), "", ""
		}
	case doupcore.ToolStarted:
		if a := s.action(e.Repo, e.Action); a != nil {
			a.tool, a.line, a.source = e.Command, "", doupcore.OutputTool
		}
	case doupcore.ActionOutput:
		// A plugin's own messages only show while none of its tools runs.
		if a := s.action(e.Repo, e.ID); a != nil && (e.Source == doupcore.OutputTool || a.tool == "") {
			a.line, a.source = e.Line, e.Source
		}
	case doupcore.ToolFinished:
		if a := s.action(e.Repo, e.Action); a != nil {
			a.tool, a.line = "", ""
		}
	case doupcore.ActionFinished:
		if r := s.repo(e.Repo); r != nil {
			delete(r.waiting, e.ID)
			r.actions = slices.DeleteFunc(r.actions, func(a *actionProgress) bool { return a.id == e.ID })
			r.finished++
			if e.Outcome.Kind == doupcore.OutcomeFailed {
				r.failed++
			}
		}
		symbol := "●"
		switch e.Outcome.Kind {
		case doupcore.OutcomeDone:
			symbol = "◆"
		case doupcore.OutcomeFailed:
			symbol = "■"
		}
		return resultLine(outcomeStyle(e.Outcome.Kind), symbol, e.Repo.Origin, outcomeLine(e.Action, e.Outcome))
	case doupcore.RepoFinished:
		return s.repoFinished(e, now)
	case doupcore.RunFinished:
		s.ended = true
		failed := len(e.Report.FailedRepos())
		return styleFaint.Render(fmt.Sprintf("doup: finished %s in %s, %d not successful",
			plural(len(e.Report.Repos), "repo"), elapsed(now.Sub(s.start)), failed))
	}
	return ""
}

func (s *progressState) action(repo doupcore.RepoID, id doupcore.ActionID) *actionProgress {
	if r := s.repo(repo); r != nil {
		return r.action(id)
	}
	return nil
}

// actionLabel is an action's short name for its row: an update's dependency & version, eg: `golang.org/x/text
// v0.45.0`, a grouped update's group & kind, eg: `group golang-x next`, or what a close or deletion acts on. Its
// permanent lines name it in full.
func actionLabel(a doupcore.Action) string {
	switch {
	case a.Kind == doupcore.ActionClosePr && a.PullRequest != nil:
		return fmt.Sprintf("close PR #%d", a.PullRequest.Number)
	case a.Kind == doupcore.ActionDeleteBranch:
		return "delete " + a.Branch
	case a.Update != nil && a.Update.IsGroup():
		return "group " + a.Update.Group + " " + a.Update.Kind.String()
	case a.Update != nil:
		return a.Update.Dependency.Name + " " + a.Update.To
	default:
		return a.Kind.String()
	}
}

func (s *progressState) taskStarted(e doupcore.TaskStarted, now time.Time) {
	t := &taskProgress{event: e, started: now, total: e.Total}
	switch {
	case e.Parent != "":
		parent := s.tasks[e.Parent]
		if parent == nil {
			return
		}
		parent.parts = append(parent.parts, t)
	case e.Repo != nil:
		r := s.repo(*e.Repo)
		if r == nil || e.Kind != doupcore.TaskLookup {
			return
		}
		r.lookup = t
	default:
		s.pulls = append(s.pulls, t)
	}
	s.tasks[e.ID] = t
}

func (s *progressState) taskFinished(e doupcore.TaskFinished, now time.Time) string {
	t := s.tasks[e.ID]
	if t == nil {
		return ""
	}
	delete(s.tasks, e.ID)
	t.finished = true
	if e.Err == nil && t.total > 0 {
		t.done = t.total
	}
	switch {
	case t.event.Parent != "":
		return ""
	case t.event.Repo != nil:
		if r := s.repo(*t.event.Repo); r != nil && r.lookup == t {
			r.lookup = nil
		}
		return ""
	}
	s.pulls = slices.DeleteFunc(s.pulls, func(p *taskProgress) bool { return p == t })
	for _, part := range t.parts {
		delete(s.tasks, part.event.ID)
	}
	if e.Err != nil {
		return resultLine(styleFailed, "■", t.event.Label, styled(styleFailed, "failed: "+e.Err.Error()))
	}
	done, _, _ := pulled(t)
	return resultLine(styleDone, "◆", t.event.Label,
		styleFaint.Render(fmt.Sprintf("pulled %s in %s", bytesText(done), elapsed(now.Sub(t.started)))))
}

func (s *progressState) repoFinished(e doupcore.RepoFinished, now time.Time) string {
	r := s.repo(e.Repo)
	s.repos = slices.DeleteFunc(s.repos, func(x *repoProgress) bool { return x.id.Index == e.Repo.Index })
	s.done++
	if !e.Report.Success() {
		s.failed++
		return resultLine(styleFailed, "■", e.Repo.Origin, repoOutcome(e.Report))
	}
	line := repoOutcome(e.Report)
	if r != nil {
		line += styleFaint.Render(" in " + elapsed(now.Sub(r.started)))
	}
	return resultLine(styleDone, "◆", e.Repo.Origin, line)
}

// resultLine is a permanent line: a symbol in style, its subject (a repo's origin or a pull's image) & text.
func resultLine(style interface{ Render(...string) string }, symbol, subject, text string) string {
	return style.Render(symbol) + " " + styleRepo.Render(subject) + " " + text
}

// pulled is the bytes done & total of a pull's parts, & whether any part's size is unknown.
func pulled(pull *taskProgress) (done, total int64, unknown bool) {
	for _, part := range pull.parts {
		done += part.done
		total += part.total
		if part.total == 0 {
			unknown = true
		}
	}
	return done, total, unknown
}

// bytesText is n bytes for people, eg: `38.0 MiB`.
func bytesText(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.0f KiB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// elapsed is d for people, eg: `3.4s` or `2m05s`.
func elapsed(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
}
