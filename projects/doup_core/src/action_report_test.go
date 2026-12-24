package src

import (
	"strings"
	"testing"
	"time"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupsandbox "github.com/brad-jones/doup-openspec/projects/doup_sandbox"
	"github.com/stretchr/testify/assert"
)

// reportOf is an action report whose events are recorded, & whose clock is at.
func reportOf(bot *doupconfig.DoupBotConfigFile, at *time.Duration) (*actionReport, *[]Event) {
	var events []Event
	start := time.Now()
	r := newActionReport(newObserver(func(e Event) { events = append(events, e) }), newSafeText(bot),
		RepoID{Index: 1, Origin: "o"}, 3)
	r.now = func() time.Time { return start.Add(*at) }
	return r, &events
}

func outputLines(events []Event) []string {
	var lines []string
	for _, e := range events {
		if o, ok := e.(ActionOutput); ok {
			lines = append(lines, o.Line)
		}
	}
	return lines
}

// Scenario: "Chatty tool": lines are throttled, & a tool's last line comes before its finish.
func TestActionOutputThrottled(t *testing.T) {
	var at time.Duration
	r, events := reportOf(&doupconfig.DoupBotConfigFile{}, &at)
	tool := r.ToolStarted("img", "cmd", "/workspace")
	for _, step := range []struct {
		at   time.Duration
		line string
	}{
		{0, "a"},
		{50 * time.Millisecond, "b"},
		{60 * time.Millisecond, "c"},
		{100 * time.Millisecond, "d"},
		{150 * time.Millisecond, "e"},
	} {
		at = step.at
		tool.Output(doupsandbox.Stdout, step.line)
	}
	code := 0
	tool.Finished(&code, "")
	assert.Equal(t, []string{"a", "d", "e"}, outputLines(*events), "b & c skipped for d, e held then flushed")
	last := (*events)[len(*events)-1]
	assert.Equal(t, ToolFinished{Repo: RepoID{Index: 1, Origin: "o"}, Action: 3, Tool: 1, ExitCode: &code}, last)
	assert.IsType(t, ActionOutput{}, (*events)[len(*events)-2], "the last line before the finish")

	at = 400 * time.Millisecond
	r.PluginLogged("info", "rewriting imports")
	assert.Equal(t, ActionOutput{
		Repo: RepoID{Index: 1, Origin: "o"}, ID: 3, Source: OutputPlugin,
		Line: "rewriting imports",
	}, (*events)[len(*events)-1], `Scenario: "Plugin message"`)
}

// A plugin message held back is emitted when the apply ends, by flush.
func TestActionOutputFlushed(t *testing.T) {
	var at time.Duration
	r, events := reportOf(&doupconfig.DoupBotConfigFile{}, &at)
	r.PluginLogged("info", "one")
	at = 10 * time.Millisecond
	r.PluginLogged("info", "two")
	assert.Equal(t, []string{"one"}, outputLines(*events))
	r.flush()
	assert.Equal(t, []string{"one", "two"}, outputLines(*events))
	r.flush()
	assert.Equal(t, []string{"one", "two"}, outputLines(*events), "once")
}

// Scenario: "Secret printed by a tool", lines cut & blank lines skipped.
func TestActionOutputSafe(t *testing.T) {
	var at time.Duration
	r, events := reportOf(&doupconfig.DoupBotConfigFile{Secrets: doupconfig.BotSecrets{
		"token": {Value: "ghp_secret"},
	}}, &at)
	tool := r.ToolStarted("img", "tool --token ghp_secret", "/workspace/ghp_secret")
	tool.Output(doupsandbox.Stdout, "printed ghp_secret")
	at = time.Second
	tool.Output(doupsandbox.Stdout, strings.Repeat("é", 600))
	code := 1
	tool.Finished(&code, "the tool img couldn't ghp_secret")

	assert.Equal(t, "tool --token <redacted>", (*events)[0].(ToolStarted).Command)
	assert.Equal(t, "/workspace/<redacted>", (*events)[0].(ToolStarted).Dir, "the dir is masked too")
	lines := outputLines(*events)
	assert.Equal(t, "printed <redacted>", lines[0])
	assert.Equal(t, strings.Repeat("é", maxOutputLine), lines[1], "cut to 500 runes")
	assert.EqualError(t, (*events)[len(*events)-1].(ToolFinished).Err, "the tool img couldn't <redacted>")
}

func TestCutRunes(t *testing.T) {
	assert.Equal(t, "ab", cutRunes("abc", 2))
	assert.Equal(t, "abc", cutRunes("abc", 3))
	assert.Equal(t, "éé", cutRunes("ééé", 2))
	assert.Empty(t, cutRunes("", 2))
}
