package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"
	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	doupgit "github.com/brad-jones/doup-openspec/projects/doup_git"
)

// initSetup fakes everything init reaches.
type initSetup struct {
	// discovery is what discovery finds, githubDiscovery's when nil, & discoverErr fails it instead.
	discovery   *doupcore.InitDiscovery
	discoverErr error
	// script answers the questions, & interrupted is what the spinner reports.
	script      []answer
	interrupted bool
	// init sets up the repo, a successful report of what it was asked when nil.
	init func(context.Context, doupcore.InitOptions) (*doupcore.InitReport, error)
	// latest is doup's latest release, failing the test when nil.
	latest func(context.Context) (string, error)
	// local is the dry run, a successful one when nil.
	local func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error)
	// version is doup's, `0.2.0` when empty.
	version  string
	env      map[string]string
	timeZone string
	ghToken  string
	// piped makes stdin or stderr not a terminal.
	piped bool
	// ctx is the context doup runs with.
	ctx context.Context
}

// initRun is how a run of init turned out.
type initRun struct {
	run
	p *fakePrompter
	// dir is what discovery was given, & discovered whether it ran.
	dir        string
	discovered bool
	// init is what setting up was given, nil when it didn't run.
	init *doupcore.InitOptions
	// prompted is whether a prompter was made.
	prompted bool
	// ghHost is the host the GitHub CLI's token was asked for, "" when it wasn't.
	ghHost string
}

// githubDiscovery is a checkout of github.com/acme/app, at a temp dir, with Go modules.
func githubDiscovery(t *testing.T) *doupcore.InitDiscovery {
	t.Helper()
	return &doupcore.InitDiscovery{
		Root:       t.TempDir(),
		Origin:     "https://github.com/acme/app",
		Location:   &doupgit.RemoteLocation{Host: "github.com", Path: "acme/app"},
		Platform:   &doupcore.Platforms[0],
		Ecosystems: []doupcore.DetectedEcosystem{{Info: doupcore.Ecosystems[0], Manifests: []string{"go.work"}}},
	}
}

// discoveryOf is githubDiscovery with origin as its origin.
func discoveryOf(t *testing.T, origin string) *doupcore.InitDiscovery {
	t.Helper()
	d := githubDiscovery(t)
	d.Origin, d.Location, d.Platform = origin, nil, nil
	if location, ok := doupgit.ParseRemoteLocation(origin); ok {
		d.Location = &location
		d.Platform = doupcore.DetectPlatform(&location)
	}
	return d
}

// reportOf is a successful setup as opts asked for.
func reportOf(opts doupcore.InitOptions) *doupcore.InitReport {
	report := &doupcore.InitReport{
		ConfigPath: "doup.yaml",
		Plugins:    []string{"github@^0.1.1"},
		Lock:       &doupcore.LockReport{Path: "doup.lock", Written: true},
	}
	for _, ecosystem := range opts.Plan.Ecosystems {
		report.Plugins = append(report.Plugins, ecosystem+"@^0.1.1")
	}
	if existing := opts.Discovery.ExistingConfig; existing != "" && existing != "doup.yaml" {
		report.Removed = append(report.Removed, existing)
	}
	if settings, ok := opts.Plan.Platform.(doupcore.GitHubSettings); ok && settings.Actions != nil {
		report.CIFiles = []string{doupcore.GitHubWorkflowPath}
	}
	return report
}

func runInit(t *testing.T, s initSetup, args ...string) initRun {
	t.Helper()
	setVersion(t, cmpOr(s.version, "0.2.0"))
	discovery := s.discovery
	if discovery == nil && s.discoverErr == nil {
		discovery = githubDiscovery(t)
	}
	r := initRun{p: &fakePrompter{t: t, script: s.script, interrupted: s.interrupted}}
	r.run = runDoup(t, s.env, fakes{
		local: s.local,
		ctx:   s.ctx,
		configure: func(a *app) {
			a.terminal = func() bool { return !s.piped }
			a.newPrompter = func() prompter {
				r.prompted = true
				return r.p
			}
			a.runDiscoverInit = func(_ context.Context, dir string) (*doupcore.InitDiscovery, error) {
				r.dir, r.discovered = dir, true
				return discovery, s.discoverErr
			}
			a.runInit = func(ctx context.Context, opts doupcore.InitOptions) (*doupcore.InitReport, error) {
				r.init = &opts
				if s.init != nil {
					return s.init(ctx, opts)
				}
				return reportOf(opts), nil
			}
			if s.latest != nil {
				a.latestRelease = s.latest
			}
			a.machineTimeZone = func() string { return cmpOr(s.timeZone, "UTC") }
			a.ghAuthToken = func(_ context.Context, host string) string {
				r.ghHost = host
				return s.ghToken
			}
		},
	}, append([]string{"init"}, args...)...)
	if r.prompted {
		r.p.done()
	}
	return r
}

// github is the platform question answered with GitHub.
var github = answer{kind: "select", title: "Which platform", value: "github"}

// repository is the repository question answered with acme/app.
var repository = answer{kind: "input", title: "Which repository", value: "acme/app"}

// dailyActions are the GitHub Actions questions answered daily at 4 in Australia/Sydney, with the workflow's own token.
var dailyActions = []answer{
	{kind: "confirm", title: "GitHub Actions", value: true},
	{kind: "select", title: "How often", value: "daily"},
	{kind: "input", title: "At what hour", value: "4"},
	{kind: "input", title: "time zone", value: "Australia/Sydney"},
	{kind: "confirm", title: "GitHub App", value: false},
}

var (
	noActions  = answer{kind: "confirm", title: "GitHub Actions", value: false}
	goOnly     = answer{kind: "multiselect", title: "kinds of dependencies", value: []string{"go"}}
	writeFiles = answer{kind: "confirm", title: "Write these files?", value: true}
	noDryRun   = answer{kind: "confirm", title: "dry run", value: false}
	dryRun     = answer{kind: "confirm", title: "dry run", value: true}
)

// script joins answers into one script.
func script(parts ...any) []answer {
	var out []answer
	for _, part := range parts {
		switch p := part.(type) {
		case answer:
			out = append(out, p)
		case []answer:
			out = append(out, p...)
		default:
			panic(fmt.Sprintf("not an answer: %T", part))
		}
	}
	return out
}

// githubSettings is the GitHub settings init was asked to set up with.
func (r initRun) githubSettings(t *testing.T) doupcore.GitHubSettings {
	t.Helper()
	require.NotNil(t, r.init, "init set up the repo")
	settings, ok := r.init.Plan.Platform.(doupcore.GitHubSettings)
	require.True(t, ok, "%T", r.init.Plan.Platform)
	return settings
}

func (r initRun) asked(kind, title string) *question {
	for i, q := range r.p.questions {
		if q.kind == kind && strings.Contains(q.title, title) {
			return &r.p.questions[i]
		}
	}
	return nil
}

// Scenario: "Piped".
func TestInitNeedsATerminal(t *testing.T) {
	r := runInit(t, initSetup{piped: true})
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stderr, "needs stdin & stderr to be a terminal")
	assert.Contains(t, r.stderr, "write a doup.yaml by hand")
	assert.False(t, r.prompted, "nothing is asked")
	assert.False(t, r.discovered, "nothing is discovered")
}

// Scenario: "Given directory".
func TestInitSetsUpTheGivenDirectory(t *testing.T) {
	discovery := githubDiscovery(t)
	r := runInit(t, initSetup{discovery: discovery, script: script(github, repository, noActions, goOnly,
		writeFiles, noDryRun)}, "--dir", "../app/src")
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "../app/src", r.dir)
	require.NotNil(t, r.init)
	assert.Same(t, discovery, r.init.Discovery, "the files are written at the discovered root")
	assert.Contains(t, r.p.shown(), "info: Setting up the repo at "+discovery.Root)
}

// Scenario: "Not a repo".
func TestInitOutsideARepo(t *testing.T) {
	r := runInit(t, initSetup{discoverErr: &doupgit.NotARepoError{Path: "/somewhere"}})
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stderr, `"/somewhere" is not inside a git repository's working tree`)
	assert.False(t, r.prompted, "nothing is asked")
}

// Scenario: "Argument given".
func TestInitTakesNoArguments(t *testing.T) {
	r := runInit(t, initSetup{}, "../app")
	assert.NotEqual(t, 0, r.code)
	assert.Contains(t, r.stderr, `invalid argument "../app"`)
	assert.False(t, r.prompted)
	assert.False(t, r.discovered)
}

// Scenario: "Existing config kept".
func TestInitKeepsAnExistingConfig(t *testing.T) {
	discovery := githubDiscovery(t)
	discovery.ExistingConfig = "doup.yaml"
	r := runInit(t, initSetup{discovery: discovery, script: script(
		answer{kind: "confirm", title: "doup.yaml already exists, replace it?", value: false},
	)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, false, r.p.questions[0].def)
	assert.Nil(t, r.init, "nothing is written")
	assert.Contains(t, r.p.shown(), "`doup add` & `doup remove` change its plugins")
}

// Scenarios: "Platform detected" & "github.com".
func TestInitDetectsGitHubDotCom(t *testing.T) {
	r := runInit(t, initSetup{
		discovery: discoveryOf(t, "git@github.com:acme/app.git"),
		script:    script(github, repository, noActions, goOnly, writeFiles, noDryRun),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), "info: Detected GitHub from the origin git@github.com:acme/app.git")
	platform := r.asked("select", "Which platform")
	assert.Equal(t, "github", platform.def)
	assert.Equal(t, []choice{{value: "github", label: "GitHub", hint: "detected"}}, platform.options)
	assert.Equal(t, "acme/app", r.asked("input", "Which repository").def)
	assert.Nil(t, r.asked("input", "REST API"), "no API URL is asked for")
	assert.Equal(t, doupcore.GitHubSettings{Repository: "acme/app"}, r.githubSettings(t))
}

// Scenarios: "Unknown host" & "Enterprise Server".
func TestInitAsksForTheAPIOfAnEnterpriseServer(t *testing.T) {
	r := runInit(t, initSetup{
		discovery: discoveryOf(t, "git@ghe.example.com:acme/app.git"),
		script: script(github, repository,
			answer{kind: "input", title: "REST API", value: ""},
			noActions, goOnly, writeFiles, noDryRun),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), "warn: Couldn't tell which platform hosts the origin "+
		"git@ghe.example.com:acme/app.git, doup supports GitHub today")
	assert.Equal(t, "", r.asked("select", "Which platform").def)
	assert.Equal(t, "https://ghe.example.com/api/v3", r.asked("input", "REST API").def)
	assert.Equal(t, "https://ghe.example.com/api/v3", r.githubSettings(t).APIURL)
}

// Scenarios: "Platform without an origin", "GitHub questions without an origin" & "Local path origin".
func TestInitWithoutAnOriginsHost(t *testing.T) {
	for _, origin := range []string{"", "/srv/git/app.git"} {
		answers := script(github, repository,
			answer{kind: "confirm", title: "Is the repo on github.com?", value: false},
			answer{kind: "input", title: "REST API", value: "https://ghe.example.com/api/v3"},
			noActions, goOnly, writeFiles)
		if origin != "" {
			// A local path can be cloned, so the dry run is offered.
			answers = append(answers, noDryRun)
		}
		r := runInit(t, initSetup{discovery: discoveryOf(t, origin), script: answers})
		require.Equal(t, 0, r.code, r.stderr)
		assert.Equal(t, "", r.asked("select", "Which platform").def, origin)
		assert.Equal(t, "", r.asked("input", "Which repository").def, origin)
		assert.Equal(t, "owner/name", r.asked("input", "Which repository").placeholder, origin)
		assert.Equal(t, true, r.asked("confirm", "github.com").def, origin)
		assert.Equal(t, "https://ghe.example.com/api/v3", r.githubSettings(t).APIURL, origin)
		if origin == "" {
			assert.Contains(t, r.p.shown(), "warn: The repo has no origin remote, so its platform couldn't be detected")
			assert.Contains(t, r.p.shown(), "warn: Skipped the dry run, as the repo has no origin remote", origin)
		} else {
			assert.Contains(t, r.p.shown(), "warn: Couldn't tell which platform hosts the origin /srv/git/app.git")
		}
	}
}

// Scenarios: "Invalid repository" & "Spaces ignored".
func TestInitChecksTheRepository(t *testing.T) {
	r := runInit(t, initSetup{
		discovery: discoveryOf(t, ""),
		script: script(github,
			answer{kind: "input", title: "Which repository", value: "acme"},
			answer{kind: "input", title: "Which repository", value: "  acme/app  "},
			answer{kind: "confirm", title: "github.com", value: true},
			noActions, goOnly, writeFiles),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.messages, `invalid: "acme" is not an owner/name, eg: brad-jones/doup`)
	assert.Equal(t, "acme/app", r.githubSettings(t).Repository)
}

// Scenario: "Existing workflow kept".
func TestInitKeepsAnExistingWorkflow(t *testing.T) {
	for _, name := range []string{"doup.yaml", "doup.yml"} {
		discovery := githubDiscovery(t)
		require.NoError(t, os.MkdirAll(filepath.Join(discovery.Root, ".github", "workflows"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(discovery.Root, ".github", "workflows", name), nil, 0o644))
		r := runInit(t, initSetup{discovery: discovery, script: script(github, repository,
			answer{kind: "confirm", title: "GitHub Actions", value: true},
			answer{kind: "confirm", title: ".github/workflows/" + name + " already exists, replace it?", value: false},
			goOnly, writeFiles, noDryRun)})
		require.Equal(t, 0, r.code, r.stderr)
		assert.Nil(t, r.githubSettings(t).Actions, name)
		assert.Contains(t, r.p.shown(), "CI          GitHub Actions, .github/workflows/"+name+" kept as it is", name)
		// Scenario: "Workflow kept".
		assert.Contains(t, r.p.shown(), "1. Commit doup.yaml, doup.lock\n2. Once pushed, run the existing workflow "+
			"with `gh workflow run "+name+"`", name)
		assert.NotContains(t, r.p.shown(), "GitHub App", name)
		assert.NotContains(t, r.p.shown(), "Allow GitHub Actions", name)
	}
}

func TestInitReplacesAnExistingWorkflowWhenAsked(t *testing.T) {
	discovery := githubDiscovery(t)
	require.NoError(t, os.MkdirAll(filepath.Join(discovery.Root, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(discovery.Root, ".github", "workflows", "doup.yml"), nil, 0o644))
	require.NoError(t, os.WriteFile(filepath.Join(discovery.Root, "doup.json"), nil, 0o644))
	discovery.ExistingConfig = "doup.json"
	r := runInit(t, initSetup{discovery: discovery, script: script(
		answer{kind: "confirm", title: "doup.json already exists", value: true}, github, repository,
		answer{kind: "confirm", title: "GitHub Actions", value: true},
		answer{kind: "confirm", title: "doup.yml already exists", value: true},
		dailyActions[1:], goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.NotNil(t, r.githubSettings(t).Actions)
	assert.Contains(t, r.p.shown(), "Removes     doup.json, .github/workflows/doup.yml")
}

// Scenario: "Weekly".
func TestInitAsksForAWeeklySchedule(t *testing.T) {
	r := runInit(t, initSetup{script: script(github, repository,
		answer{kind: "confirm", title: "GitHub Actions", value: true},
		answer{kind: "select", title: "How often", value: "weekly"},
		answer{kind: "select", title: "On which day?", value: "5"},
		answer{kind: "input", title: "At what hour", value: "22"},
		dailyActions[3:], goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "daily", r.asked("select", "How often").def)
	assert.Equal(t, "1", r.asked("select", "On which day?").def, "Monday")
	assert.Equal(t, "Friday", r.asked("select", "On which day?").options[5].label)
	assert.Equal(t, "4", r.asked("input", "At what hour").def)
	assert.Equal(t, doupcore.Schedule{Kind: doupcore.ScheduleWeekly, Day: time.Friday, Hour: 22},
		r.githubSettings(t).Actions.Schedule)
}

// Scenario: "Invalid hour", & a custom cron.
func TestInitChecksTheScheduleAnswers(t *testing.T) {
	r := runInit(t, initSetup{script: script(github, repository,
		answer{kind: "confirm", title: "GitHub Actions", value: true},
		answer{kind: "select", title: "How often", value: "daily"},
		answer{kind: "input", title: "At what hour", value: "24"},
		answer{kind: "input", title: "At what hour", value: " 22 "},
		dailyActions[3:], goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.messages, "invalid: pick an hour from 0 to 23")
	assert.Equal(t, 22, r.githubSettings(t).Actions.Schedule.Hour)

	r = runInit(t, initSetup{script: script(github, repository,
		answer{kind: "confirm", title: "GitHub Actions", value: true},
		answer{kind: "select", title: "How often", value: "custom"},
		answer{kind: "input", title: "cron", value: "0 4 * *"},
		answer{kind: "input", title: "cron", value: "0 9-17 * * MON-FRI"},
		dailyActions[3:], goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), "invalid: expected 5 fields")
	assert.Equal(t, doupcore.Schedule{Kind: doupcore.ScheduleCustom, Custom: "0 9-17 * * MON-FRI"},
		r.githubSettings(t).Actions.Schedule)
}

// Scenarios: "Machine's time zone" & "UTC".
func TestInitAsksForTheTimeZone(t *testing.T) {
	r := runInit(t, initSetup{timeZone: "Australia/Sydney", script: script(github, repository, dailyActions[:3],
		answer{kind: "input", title: "time zone", value: ""}, dailyActions[4:], goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "Australia/Sydney", r.asked("input", "time zone").def)
	assert.Equal(t, "Australia/Sydney", r.githubSettings(t).Actions.TimeZone)

	for _, utc := range []string{"Etc/UTC", "UTC"} {
		r = runInit(t, initSetup{script: script(github, repository, dailyActions[:3],
			answer{kind: "input", title: "time zone", value: utc}, dailyActions[4:], goOnly, writeFiles, noDryRun)})
		require.Equal(t, 0, r.code, r.stderr)
		assert.Empty(t, r.githubSettings(t).Actions.TimeZone, utc)
	}

	r = runInit(t, initSetup{script: script(github, repository, dailyActions[:3],
		answer{kind: "input", title: "time zone", value: "Mars/Base"},
		answer{kind: "input", title: "time zone", value: "Etc/GMT+10"}, dailyActions[4:], goOnly, writeFiles,
		noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), `invalid: "Mars/Base" is not a known IANA time zone`)
	assert.Equal(t, "Etc/GMT+10", r.githubSettings(t).Actions.TimeZone)
}

func TestTheMachinesTimeZone(t *testing.T) {
	env := func(tz string) func(string) string {
		return func(name string) string {
			if name == "TZ" {
				return tz
			}
			return ""
		}
	}
	link := func(target string, err error) func(string) (string, error) {
		return func(path string) (string, error) {
			assert.Equal(t, "/etc/localtime", path)
			return target, err
		}
	}
	noLink := link("", os.ErrNotExist)
	assert.Equal(t, "Australia/Sydney", localTimeZone(env("Australia/Sydney"), noLink))
	assert.Equal(t, "Australia/Sydney", localTimeZone(env(":Australia/Sydney"), noLink))
	assert.Equal(t, "America/Argentina/Buenos_Aires",
		localTimeZone(env(""), link("/usr/share/zoneinfo/America/Argentina/Buenos_Aires", nil)))
	assert.Equal(t, "Europe/Paris", localTimeZone(env("Mars/Base"), link("../usr/share/zoneinfo/Europe/Paris", nil)))
	assert.Equal(t, "UTC", localTimeZone(env(""), link("/usr/share/zoneinfo/Mars/Base", nil)))
	assert.Equal(t, "UTC", localTimeZone(env(""), link("/somewhere/else", nil)))
	assert.Equal(t, "UTC", localTimeZone(env(""), noLink))
}

// githubAppWorkflow is a workflow minting tokens for the Renovate app.
const githubAppWorkflow = `jobs:
  update:
    steps:
      - uses: actions/create-github-app-token@v3
        with:
          client-id: ${{ secrets.GH_APP_CLIENT_ID }}
          private-key: ${{ secrets.GH_APP_PRIVATE_KEY }}
`

// Scenarios: "Existing app" & "Found app kept".
func TestInitSuggestsAnExistingGitHubApp(t *testing.T) {
	discovery := githubDiscovery(t)
	require.NoError(t, os.MkdirAll(filepath.Join(discovery.Root, ".github", "workflows"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(discovery.Root, ".github", "workflows", "renovate.yaml"),
		[]byte(githubAppWorkflow), 0o644))
	r := runInit(t, initSetup{discovery: discovery, script: script(github, repository, dailyActions[:4],
		answer{kind: "confirm", title: "GitHub App", value: true},
		answer{kind: "input", title: "client ID", value: ""},
		answer{kind: "input", title: "private key", value: ""},
		goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), "info: Found a GitHub App used by an existing workflow, with "+
		"secrets.GH_APP_CLIENT_ID & secrets.GH_APP_PRIVATE_KEY")
	assert.Equal(t, true, r.asked("confirm", "GitHub App").def)
	assert.Equal(t, "secrets.GH_APP_CLIENT_ID", r.asked("input", "client ID").def)
	assert.Equal(t, "secrets.GH_APP_PRIVATE_KEY", r.asked("input", "private key").def)
	assert.Equal(t, &doupcore.GitHubApp{
		ClientID:   doupcore.ActionsRef{Name: "GH_APP_CLIENT_ID"},
		PrivateKey: doupcore.ActionsRef{Name: "GH_APP_PRIVATE_KEY"},
	}, r.githubSettings(t).Actions.App)
	assert.Contains(t, r.p.shown(), "secrets.GH_APP_CLIENT_ID & secrets.GH_APP_PRIVATE_KEY are already used by "+
		"an existing workflow")
	assert.NotContains(t, r.p.shown(), "gh secret set")
	assert.Contains(t, r.p.shown(), "Contents & Pull requests, & read access to Attestations")
}

// Scenarios: "Workflow's own token", "GitHub App" next steps & a reference checked.
func TestInitAsksForTheToken(t *testing.T) {
	r := runInit(t, initSetup{script: script(github, repository, dailyActions, goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, false, r.asked("confirm", "GitHub App").def)
	assert.Nil(t, r.githubSettings(t).Actions.App)
	assert.Contains(t, r.p.shown(), "warn: Using the workflow's own token then. Pull requests opened with it don't "+
		"trigger other workflows, so their checks won't run. A GitHub App fixes that")
	assert.Contains(t, r.p.shown(), "Allow GitHub Actions to create pull requests")

	r = runInit(t, initSetup{script: script(github, repository, dailyActions[:4],
		answer{kind: "confirm", title: "GitHub App", value: true},
		answer{kind: "input", title: "client ID", value: "MY-ID"},
		answer{kind: "input", title: "client ID", value: "${{ vars.APP_CLIENT_ID }}"},
		answer{kind: "input", title: "private key", value: "APP_KEY"},
		goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "secrets.DOUP_APP_CLIENT_ID", r.asked("input", "client ID").def)
	assert.Equal(t, "secrets.DOUP_APP_PRIVATE_KEY", r.asked("input", "private key").def)
	assert.Contains(t, r.p.shown(), `invalid: "MY-ID" is not a valid secret or variable name`)
	assert.Equal(t, &doupcore.GitHubApp{
		ClientID:   doupcore.ActionsRef{Vars: true, Name: "APP_CLIENT_ID"},
		PrivateKey: doupcore.ActionsRef{Name: "APP_KEY"},
	}, r.githubSettings(t).Actions.App)
	steps := r.p.messages[len(r.p.messages)-2]
	assert.Contains(t, steps, "`gh variable set APP_CLIENT_ID` & `gh secret set APP_KEY`")
	assert.Contains(t, steps, "`gh workflow run doup.yaml`")
	assert.Contains(t, steps, "read & write access to Contents & Pull requests, & read access to Attestations")
	assert.NotContains(t, steps, "Allow GitHub Actions")
}

// Scenarios: "Enterprise Server next steps" & "No GitHub Actions".
func TestInitNextSteps(t *testing.T) {
	r := runInit(t, initSetup{
		discovery: discoveryOf(t, "https://ghe.example.com/acme/app"),
		script: script(github, repository, answer{kind: "input", title: "REST API", value: ""}, dailyActions, goOnly,
			writeFiles, noDryRun),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), "Set GITHUB_DOT_COM_TOKEN to a github.com token, eg: with "+
		"`gh secret set GITHUB_DOT_COM_TOKEN`, so the action can verify doup's provenance")

	r = runInit(t, initSetup{script: script(github, repository, noActions, goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "note: Next steps\n"+
		"1. Commit doup.yaml, doup.lock\n"+
		"2. Run doup somewhere, eg: with its GitHub Action, see "+
		"https://github.com/brad-jones/doup-openspec/tree/main/projects/doup_action#readme\n"+
		"3. Read more about doup at https://github.com/brad-jones/doup-openspec#readme", r.p.messages[len(r.p.messages)-2])
	assert.Equal(t, "success: All set!", r.p.messages[len(r.p.messages)-1])
}

// Scenarios: "Ecosystems detected" & "None chosen".
func TestInitAsksForTheEcosystems(t *testing.T) {
	discovery := githubDiscovery(t)
	discovery.Ecosystems[0].Manifests = []string{"go.work", "a/go.mod", "b/go.mod"}
	r := runInit(t, initSetup{discovery: discovery, script: script(github, repository, noActions,
		answer{kind: "multiselect", title: "kinds of dependencies", value: []string{}},
		goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	ecosystems := r.asked("multiselect", "kinds of dependencies")
	assert.Equal(t, []string{"go"}, ecosystems.def)
	assert.Equal(t, []choice{
		{value: "go", label: "Go", hint: "found go.work & 2 more"}, {value: "cargo", label: "Cargo"},
	}, ecosystems.options)
	assert.Contains(t, r.p.messages, "invalid: pick at least one")
	assert.Equal(t, []string{"go"}, r.init.Plan.Ecosystems)

	discovery = githubDiscovery(t)
	discovery.Ecosystems = nil
	r = runInit(t, initSetup{discovery: discovery, script: script(github, repository, noActions, goOnly,
		writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Empty(t, r.asked("multiselect", "kinds of dependencies").def)
	assert.Contains(t, r.p.shown(), "warn: Found no manifests of an ecosystem doup supports")
	assert.Equal(t, "found go.mod", foundHint([]string{"go.mod"}))
}

// Scenario: "Writing declined".
func TestInitWritesNothingWhenDeclined(t *testing.T) {
	r := runInit(t, initSetup{script: script(github, repository, dailyActions, goOnly,
		answer{kind: "confirm", title: "Write these files?", value: false})})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, true, r.asked("confirm", "Write these files?").def)
	assert.Nil(t, r.init)
	assert.Contains(t, r.p.shown(), "warn: Nothing was written")
	summary := r.p.messages[len(r.p.messages)-2]
	assert.Equal(t, "note: Ready to write\n"+
		"Platform    GitHub\n"+
		"Repository  acme/app\n"+
		"CI          GitHub Actions, daily at 04:xx Australia/Sydney\n"+
		"Token       the workflow's own, pull requests' checks won't run\n"+
		"Ecosystems  Go\n"+
		"Files       doup.yaml, doup.lock, .github/workflows/doup.yaml", summary)
}

// Scenarios: "Written" & "Stdout".
func TestInitWritesTheFiles(t *testing.T) {
	r := runInit(t, initSetup{script: script(github, repository, dailyActions, goOnly, writeFiles, noDryRun)})
	require.Equal(t, 0, r.code, r.stderr)
	require.NotNil(t, r.init)
	assert.Equal(t, "0.2.0", r.init.Version)
	assert.Equal(t, []string{"go"}, r.init.Plan.Ecosystems)
	assert.Equal(t, doupcore.GitHubSettings{
		Repository: "acme/app",
		Actions: &doupcore.GitHubActions{
			Schedule: doupcore.Schedule{Kind: doupcore.ScheduleDaily, Hour: 4},
			TimeZone: "Australia/Sydney",
		},
	}, r.githubSettings(t))
	assert.NotNil(t, r.init.Logger)
	assert.Equal(t, []string{"Resolving the latest version of every plugin"}, r.p.spun)
	assert.Contains(t, r.p.messages,
		"success: Wrote doup.yaml, doup.lock, .github/workflows/doup.yaml\nwith github@^0.1.1, go@^0.1.1")
	assert.Empty(t, r.stdout)
}

// doup.lock is only listed when it was written, as it's left alone when unchanged.
func TestInitListsTheLockOnlyWhenWritten(t *testing.T) {
	r := runInit(t, initSetup{
		script: script(github, repository, noActions, goOnly, writeFiles, noDryRun),
		init: func(_ context.Context, opts doupcore.InitOptions) (*doupcore.InitReport, error) {
			report := reportOf(opts)
			report.Lock.Written = false
			return report, nil
		},
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.messages, "success: Wrote doup.yaml\nwith github@^0.1.1, go@^0.1.1")
	assert.Contains(t, r.p.shown(), "1. Commit doup.yaml\n")
}

// Scenario: "Development build".
func TestInitPinsADevelopmentBuildToTheLatestRelease(t *testing.T) {
	for _, dev := range []string{"0.0.0-dev", "0.2.0-rc.1"} {
		r := runInit(t, initSetup{
			version: dev,
			latest:  func(context.Context) (string, error) { return "0.2.0", nil },
			script:  script(github, repository, noActions, goOnly, writeFiles, noDryRun),
		})
		require.Equal(t, 0, r.code, r.stderr)
		assert.Equal(t, "0.2.0", r.init.Version, dev)
	}
}

// Scenario: "Latest release unreachable".
func TestInitFailsWhenTheLatestReleaseCantBeFound(t *testing.T) {
	r := runInit(t, initSetup{
		version: "0.0.0-dev",
		latest:  func(context.Context) (string, error) { return "", errors.New("api.github.com is unreachable") },
		script:  script(github, repository, noActions, goOnly, writeFiles),
	})
	assert.Equal(t, 1, r.code)
	assert.Nil(t, r.init, "nothing is written")
	assert.Contains(t, r.stderr, "doup 0.0.0-dev is a development build")
	assert.Contains(t, r.stderr, "api.github.com is unreachable")
}

// Scenario: "Registry fails".
func TestInitFailsWhenARegistryFails(t *testing.T) {
	r := runInit(t, initSetup{
		script: script(github, repository, noActions, goOnly, writeFiles),
		init: func(context.Context, doupcore.InitOptions) (*doupcore.InitReport, error) {
			return nil, &doupcore.PluginLockError{Plugin: "go", Err: errors.New("401 unauthorized")}
		},
	})
	assert.Equal(t, 1, r.code)
	assert.Contains(t, r.stderr, `failed to lock plugin "go": 401 unauthorized`)
	assert.Empty(t, r.stdout)
}

// Scenario: "Dry run".
func TestInitOffersADryRun(t *testing.T) {
	r := runInit(t, initSetup{
		env: map[string]string{"GITHUB_TOKEN": "ghp_from_env"},
		script: script(github, repository, noActions, goOnly, writeFiles, dryRun,
			answer{kind: "confirm", title: "Use the token in $GITHUB_TOKEN?", value: true}),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, true, r.asked("confirm", "dry run").def)
	require.NotNil(t, r.local)
	assert.Equal(t, r.init.Discovery.Root, r.local.dir)
	assert.True(t, r.local.opts.DryRun)
	assert.Equal(t, "0.2.0", r.local.opts.Version)
	assert.Equal(t, doupconfig.BotSecret{
		Value: "ghp_from_env",
		Hosts: []string{"api.github.com", "github.com", "*.githubusercontent.com"},
	}, r.local.opts.Bot.Secrets["github_token"])
	assert.Contains(t, r.p.shown(), "only sends it to api.github.com, github.com, *.githubusercontent.com")
	assert.Contains(t, r.stderr, "https://github.com/acme/app.git", "the report is on stderr")
	assert.Contains(t, r.p.shown(), "success: doup is ready to go")
	assert.Empty(t, r.stdout)
}

// The bot config's own github_token is used without asking.
func TestInitDryRunUsesTheBotConfigsToken(t *testing.T) {
	// The bot config is read from the process env.
	t.Setenv("DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE", "ghp_from_bot")
	t.Setenv("DOUP_BOT_SECRETS__GITHUB_TOKEN__HOSTS__0", "api.github.com")
	r := runInit(t, initSetup{
		env:    map[string]string{"GITHUB_TOKEN": "ghp_from_env"},
		script: script(github, repository, noActions, goOnly, writeFiles, dryRun),
	})
	require.Equal(t, 0, r.code, r.stderr)
	require.NotNil(t, r.local)
	assert.Equal(t, doupconfig.BotSecret{Value: "ghp_from_bot", Hosts: []string{"api.github.com"}},
		r.local.opts.Bot.Secrets["github_token"])
	assert.Empty(t, r.ghHost, "the GitHub CLI isn't asked")
}

// Scenarios: "From the GitHub CLI" & "Never shown".
func TestInitDryRunWithTheGitHubCLIsToken(t *testing.T) {
	const token = "gho_from_the_cli"
	r := runInit(t, initSetup{
		discovery: discoveryOf(t, "https://ghe.example.com/acme/app"),
		ghToken:   token + "\n",
		script: script(github, repository, answer{kind: "input", title: "REST API", value: ""}, noActions, goOnly,
			writeFiles, dryRun, answer{kind: "confirm", title: "GitHub CLI", value: true}),
		local: func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error) {
			return nil, fmt.Errorf("clone refused with %s", token)
		},
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "ghe.example.com", r.ghHost)
	assert.Equal(t, doupconfig.BotSecret{Value: token, Hosts: []string{"ghe.example.com"}},
		r.local.opts.Bot.Secrets["github_token"])
	// Scenario: "Never shown".
	assert.NotContains(t, r.p.shown(), token)
	assert.NotContains(t, r.stderr, token)
	assert.Contains(t, r.p.shown(), "error: The dry run failed: clone refused with <redacted>\n"+dryRunHint)
	for _, q := range r.p.questions {
		assert.NotContains(t, q.title, token)
	}
}

// Scenario: "Skipped".
func TestInitSkipsTheDryRunWithoutAToken(t *testing.T) {
	r := runInit(t, initSetup{
		env: map[string]string{"GH_TOKEN": "ghp_declined"},
		script: script(github, repository, noActions, goOnly, writeFiles, dryRun,
			answer{kind: "confirm", title: "Use the token in $GH_TOKEN?", value: false},
			answer{kind: "password", title: "Paste a GitHub token", value: "  "}),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, "github.com", r.ghHost)
	assert.Nil(t, r.local)
	assert.Contains(t, r.p.shown(), "warn: Skipped the dry run, as it needs a token to reach GitHub")
	assert.Contains(t, r.p.shown(), "note: Next steps")
}

// A pasted token is used, & never shown.
func TestInitDryRunWithAPastedToken(t *testing.T) {
	r := runInit(t, initSetup{
		script: script(github, repository, noActions, goOnly, writeFiles, dryRun,
			answer{kind: "password", title: "Paste a GitHub token", value: " ghp_pasted "}),
		local: func(_ context.Context, _ string, opts doupcore.Options) (*doupcore.UpdateReport, error) {
			opts.Logger.Error("leaked ghp_pasted")
			return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{Repo: testRepo}}}, nil
		},
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Equal(t, doupconfig.SecretValue("ghp_pasted"), r.local.opts.Bot.Secrets["github_token"].Value)
	assert.NotContains(t, r.stderr, "ghp_pasted")
}

// Scenario: "Dry run fails".
func TestInitSucceedsWhenTheDryRunFails(t *testing.T) {
	r := runInit(t, initSetup{
		env:    map[string]string{"GITHUB_TOKEN": "ghp_x"},
		script: script(github, repository, noActions, goOnly, writeFiles, dryRun, answer{kind: "confirm", value: true}),
		local: func(context.Context, string, doupcore.Options) (*doupcore.UpdateReport, error) {
			return &doupcore.UpdateReport{Repos: []*doupcore.RepoReport{{
				Repo: testRepo, Err: &doupcore.RepoError{Stage: doupcore.StageClone, Err: errors.New("clone refused")},
			}}}, nil
		},
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.stderr, "clone refused")
	assert.Contains(t, r.p.shown(), "error: The dry run failed, "+dryRunHint)
	assert.Contains(t, r.p.shown(), "note: Next steps")
}

// Scenario: "Ctrl+C at a question".
func TestInitCancelledAtAQuestion(t *testing.T) {
	r := runInit(t, initSetup{script: script(github, repository, noActions,
		answer{kind: "multiselect", title: "kinds of dependencies", err: errCancelled})})
	assert.Equal(t, initCancelledCode, r.code)
	assert.Nil(t, r.init, "nothing is written")
	assert.Equal(t, "error: Cancelled, nothing was written", r.p.messages[len(r.p.messages)-1])
	assert.Empty(t, r.stderr, "nothing more is shown")
}

// Scenario: "Ctrl+C while resolving".
func TestInitCancelledWhileResolving(t *testing.T) {
	r := runInit(t, initSetup{
		interrupted: true,
		script:      script(github, repository, noActions, goOnly, writeFiles),
		init: func(context.Context, doupcore.InitOptions) (*doupcore.InitReport, error) {
			return nil, &doupcore.PluginLockError{Plugin: "go", Err: fmt.Errorf("list tags: %w", context.Canceled)}
		},
	})
	assert.Equal(t, initCancelledCode, r.code)
	require.NotNil(t, r.init)
	assert.Equal(t, "error: Cancelled, nothing was written", r.p.messages[len(r.p.messages)-1])
	assert.NotContains(t, r.p.shown(), "Wrote")
}

// Scenario: "Ctrl+C as the files are written".
func TestInitInterruptedAsTheFilesAreWritten(t *testing.T) {
	r := runInit(t, initSetup{
		interrupted: true,
		script:      script(github, repository, noActions, goOnly, writeFiles),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), "success: Wrote doup.yaml, doup.lock")
	assert.Contains(t, r.p.shown(), "warn: Skipped the dry run, as doup init was interrupted while the files were "+
		"written")
	assert.Contains(t, r.p.shown(), "note: Next steps")
	assert.Nil(t, r.local)
}

// Scenario: "Ctrl+C during the dry run".
func TestInitCancelledDuringTheDryRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := runInit(t, initSetup{
		ctx:    ctx,
		env:    map[string]string{"GITHUB_TOKEN": "ghp_x"},
		script: script(github, repository, noActions, goOnly, writeFiles, dryRun, answer{kind: "confirm", value: true}),
		local: func(ctx context.Context, _ string, _ doupcore.Options) (*doupcore.UpdateReport, error) {
			cancel()
			return nil, ctx.Err()
		},
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Contains(t, r.p.shown(), "warn: The dry run was cancelled")
	assert.Contains(t, r.p.shown(), "note: Next steps")
	assert.NotContains(t, r.p.shown(), "Cancelled, nothing was written")
}

// Scenario: "Esc at the token question".
func TestInitEscAtTheTokenQuestion(t *testing.T) {
	r := runInit(t, initSetup{
		script: script(github, repository, noActions, goOnly, writeFiles, dryRun,
			answer{kind: "password", title: "Paste a GitHub token", err: errCancelled}),
	})
	require.Equal(t, 0, r.code, r.stderr)
	assert.Nil(t, r.local)
	assert.Contains(t, r.p.shown(), "warn: The dry run was cancelled")
	assert.Contains(t, r.p.shown(), "note: Next steps")
}
