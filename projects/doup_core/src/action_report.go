package src

import (
	"errors"
	"sync"
	"time"

	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
)

// maxOutputLine is the most runes of an output line an ActionOutput holds.
const maxOutputLine = 500

// actionReport is the observer of an update's writable container: it turns the host's reports of its tools & plugin
// messages into the action's events, masked, cut & with its output lines throttled like task updates, see ADR-0044.
type actionReport struct {
	events *observer
	safe   *safeText
	repo   RepoID
	id     ActionID
	now    func() time.Time

	mu    sync.Mutex
	tools int
	// last is when the last output line was emitted, & pending the newest line held back since.
	last    time.Time
	sent    bool
	pending *ActionOutput
}

func newActionReport(events *observer, safe *safeText, repo RepoID, id ActionID) *actionReport {
	return &actionReport{events: events, safe: safe, repo: repo, id: id, now: time.Now}
}

func (a *actionReport) ToolStarted(image, command, dir string) ToolObserver {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.tools++
	a.events.emit(ToolStarted{
		Repo: a.repo, Action: a.id, Tool: a.tools, Image: a.safe.mask(image), Command: a.safe.mask(command),
		Dir: a.safe.mask(dir),
	})
	return &toolReport{a: a, tool: a.tools}
}

func (a *actionReport) PluginLogged(_, message string) { a.output(OutputPlugin, message) }

// output emits line as the action's latest, unless one was emitted less than taskThrottle ago, when it is held as
// pending in place of any other.
func (a *actionReport) output(source OutputSource, line string) {
	line = cutRunes(a.safe.mask(line), maxOutputLine)
	if line == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	e := ActionOutput{Repo: a.repo, ID: a.id, Source: source, Line: line}
	now := a.now()
	if a.sent && now.Sub(a.last) < taskThrottle {
		a.pending = &e
		return
	}
	a.emitLocked(e, now)
}

func (a *actionReport) emitLocked(e ActionOutput, now time.Time) {
	a.pending = nil
	a.sent, a.last = true, now
	a.events.emit(e)
}

// flush emits the pending line, if any.
func (a *actionReport) flush() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.flushLocked()
}

func (a *actionReport) flushLocked() {
	if a.pending != nil {
		a.emitLocked(*a.pending, a.now())
	}
}

// toolReport is the observer of one tool run.
type toolReport struct {
	a    *actionReport
	tool int
}

func (t *toolReport) Output(_ doupsandbox.Stream, line string) { t.a.output(OutputTool, line) }

// Finished emits the action's pending line, then the tool's end.
func (t *toolReport) Finished(exitCode *int, reason string) {
	t.a.mu.Lock()
	defer t.a.mu.Unlock()
	t.a.flushLocked()
	e := ToolFinished{Repo: t.a.repo, Action: t.a.id, Tool: t.tool, ExitCode: exitCode}
	if reason != "" {
		e.Err = errors.New(t.a.safe.mask(reason))
	}
	t.a.events.emit(e)
}

// cutRunes is s cut to at most n runes.
func cutRunes(s string, n int) string {
	count := 0
	for i := range s {
		if count == n {
			return s[:i]
		}
		count++
	}
	return s
}
