package main

import (
	"context"
	"log/slog"
	"time"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// plainProgress writes a record per event, in the log format, so stderr off a terminal is one stream of records, see
// ADR-0043. Records go through the console handler & are masked, but aren't filtered by the log level (the quiet
// levels already decided there is progress) nor exported as logs.
type plainProgress struct {
	logger *slog.Logger
	json   bool
	local  bool
	now    func() time.Time

	start time.Time
	repos map[int]time.Time
	// pulls are the top level tasks of no one repo in progress, parts the bytes of their parts, by part.
	pulls map[doupcore.TaskID]*plainPull
	parts map[doupcore.TaskID]*plainPart
	// actions are the descriptions of actions planned, & tools the tools running, as their ends don't carry them.
	actions map[plainActionKey]string
	tools   map[plainToolKey]*plainTool
}

type plainActionKey struct {
	repo int
	id   doupcore.ActionID
}

type plainToolKey struct {
	action plainActionKey
	tool   int
}

type plainTool struct {
	image, command, dir string
	started             time.Time
}

type plainPull struct {
	label   string
	started time.Time
	parts   []*plainPart
}

type plainPart struct {
	done, total int64
}

func (a *app) newPlainProgress(local bool) *plainProgress {
	return &plainProgress{
		logger:  slog.New(newRedactHandler(a.secrets, levelTrace, a.console)),
		json:    a.logFormat == "json",
		local:   local,
		now:     time.Now,
		repos:   map[int]time.Time{},
		pulls:   map[doupcore.TaskID]*plainPull{},
		parts:   map[doupcore.TaskID]*plainPart{},
		actions: map[plainActionKey]string{},
		tools:   map[plainToolKey]*plainTool{},
	}
}

func (p *plainProgress) close() {}

func (p *plainProgress) observe(event doupcore.Event) {
	switch e := event.(type) {
	case doupcore.RunStarted:
		p.start = p.now()
		p.record(slog.LevelInfo, "run_started", "run started",
			"version", version, "repos", e.Repos, "dry_run", e.DryRun, "local", p.local)
	case doupcore.RepoStarted:
		p.repos[e.Repo.Index] = p.now()
		p.record(slog.LevelInfo, "repo_started", "repo started", "repo", e.Repo.Origin)
	case doupcore.StageEntered:
		p.record(slog.LevelInfo, "stage_entered", "stage", "repo", e.Repo.Origin, "stage", e.Stage.String())
	case doupcore.UpdateAvailable:
		args := []any{"repo", e.Repo.Origin, "plugin", e.Plugin, "dependency", e.Dependency}
		args = appendSet(args, "registry", e.Registry)
		args = append(args, "current", e.Current)
		args = appendSet(args, "next", e.Next)
		args = appendSet(args, "latest", e.Latest)
		p.record(slog.LevelInfo, "update_available", "update available", args...)
	case doupcore.BranchInspected:
		args := []any{"repo", e.Repo.Origin, "branch", e.Branch, "done", e.Done, "total", e.Total}
		if e.Err != nil {
			p.record(slog.LevelWarn, "branch_inspected", "branch inspected", append(args, "error", e.Err)...)
		} else {
			p.record(slog.LevelInfo, "branch_inspected", "branch inspected", args...)
		}
	case doupcore.TaskStarted:
		p.taskStarted(e)
	case doupcore.TaskProgress:
		if part := p.parts[e.ID]; part != nil {
			part.done, part.total = e.Done, e.Total
		}
	case doupcore.TaskFinished:
		p.taskFinished(e)
	case doupcore.ActionPlanned:
		p.actions[plainActionKey{e.Repo.Index, e.ID}] = e.Action.Describe()
		p.record(slog.LevelInfo, "action_planned", "action planned", "repo", e.Repo.Origin,
			"action", e.Action.Describe())
	case doupcore.ActionStarted:
		p.record(slog.LevelInfo, "action_started", "action started", "repo", e.Repo.Origin,
			"action", e.Action.Describe())
	case doupcore.ToolStarted:
		key := plainToolKey{plainActionKey{e.Repo.Index, e.Action}, e.Tool}
		p.tools[key] = &plainTool{image: e.Image, command: e.Command, dir: e.Dir, started: p.now()}
	case doupcore.ToolFinished:
		p.toolFinished(e)
	case doupcore.ActionFinished:
		delete(p.actions, plainActionKey{e.Repo.Index, e.ID})
		args := []any{"repo", e.Repo.Origin, "action", e.Action.Describe(), "outcome", e.Outcome.Kind.String()}
		switch {
		case e.Outcome.Err != nil:
			p.record(slog.LevelError, "action_finished", "action finished", append(args, "error", e.Outcome.Err)...)
		case e.Outcome.URL != "":
			p.record(slog.LevelInfo, "action_finished", "action finished", append(args, "url", e.Outcome.URL)...)
		default:
			p.record(slog.LevelInfo, "action_finished", "action finished", args...)
		}
	case doupcore.RepoFinished:
		args := []any{"repo", e.Repo.Origin}
		if started, ok := p.repos[e.Repo.Index]; ok {
			delete(p.repos, e.Repo.Index)
			args = append(args, "took_ms", p.since(started))
		}
		switch {
		case e.Report.Err != nil:
			p.record(slog.LevelError, "repo_finished", "repo finished",
				append(args, "outcome", "failed", "error", e.Report.Err)...)
		case !e.Report.Success():
			p.record(slog.LevelError, "repo_finished", "repo finished",
				append(args, "outcome", repoSummary(e.Report))...)
		default:
			p.record(slog.LevelInfo, "repo_finished", "repo finished", append(args, "outcome", repoSummary(e.Report))...)
		}
	case doupcore.RunFinished:
		args := []any{"repos", len(e.Report.Repos), "not_successful", len(e.Report.FailedRepos())}
		if !p.start.IsZero() {
			args = append(args, "took_ms", p.since(p.start))
		}
		p.record(slog.LevelInfo, "run_finished", "run finished", args...)
	}
}

// taskStarted records a top level task of no one repo, eg: a pull, & keeps count of its parts' bytes. A repo's task
// has its stage's record, & updates have none.
func (p *plainProgress) taskStarted(e doupcore.TaskStarted) {
	switch {
	case e.Parent != "":
		if pull := p.pulls[e.Parent]; pull != nil {
			part := &plainPart{total: e.Total}
			pull.parts = append(pull.parts, part)
			p.parts[e.ID] = part
		}
	case e.Repo == nil:
		p.pulls[e.ID] = &plainPull{label: e.Label, started: p.now()}
		p.record(slog.LevelInfo, "pull_started", "pull started", "image", e.Label)
	}
}

func (p *plainProgress) taskFinished(e doupcore.TaskFinished) {
	if part := p.parts[e.ID]; part != nil {
		delete(p.parts, e.ID)
		if e.Err == nil && part.total > 0 {
			part.done = part.total
		}
		return
	}
	pull := p.pulls[e.ID]
	if pull == nil {
		return
	}
	delete(p.pulls, e.ID)
	var bytes int64
	for _, part := range pull.parts {
		bytes += part.done
	}
	args := []any{"image", pull.label, "bytes", bytes, "took_ms", p.since(pull.started)}
	if e.Err != nil {
		p.record(slog.LevelError, "pull_finished", "pull finished", append(args, "error", e.Err)...)
		return
	}
	p.record(slog.LevelInfo, "pull_finished", "pull finished", args...)
}

// toolFinished records the end of a tool that didn't exit with code 0, at warn, naming the dir it ran in. A tool that
// did has no record, nor has any tool's start, steps or output lines: the host logs those at debug.
func (p *plainProgress) toolFinished(e doupcore.ToolFinished) {
	action := plainActionKey{e.Repo.Index, e.Action}
	key := plainToolKey{action, e.Tool}
	tool := p.tools[key]
	if tool == nil {
		return
	}
	delete(p.tools, key)
	if e.ExitCode != nil && *e.ExitCode == 0 {
		return
	}
	args := []any{
		"repo", e.Repo.Origin, "action", p.actions[action], "image", tool.image, "command", tool.command,
		"dir", tool.dir,
	}
	if e.ExitCode != nil {
		args = append(args, "exit_code", *e.ExitCode)
	}
	args = append(args, "took_ms", p.since(tool.started))
	if e.Err != nil {
		args = append(args, "error", e.Err)
	}
	p.record(slog.LevelWarn, "tool_finished", "tool finished", args...)
}

// record writes one record, naming its event for JSON readers, so they can tell progress from logs.
func (p *plainProgress) record(level slog.Level, event, msg string, args ...any) {
	if p.json {
		args = append([]any{"event", event}, args...)
	}
	p.logger.Log(context.Background(), level, msg, args...)
}

// since is the milliseconds since t.
func (p *plainProgress) since(t time.Time) int64 {
	return p.now().Sub(t).Milliseconds()
}

// appendSet appends key & value to args, unless value is empty.
func appendSet(args []any, key, value string) []any {
	if value == "" {
		return args
	}
	return append(args, key, value)
}
