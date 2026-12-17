package main

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
)

// gitHubAnswers are how GitHub is set up, & what was found along the way.
type gitHubAnswers struct {
	settings doupcore.GitHubSettings
	// existing is the workflow that runs doup already in the repo, "" for none, & kept whether it was kept.
	existing string
	kept     bool
	// found is the GitHub App an existing workflow already mints tokens for, nil for none.
	found *doupcore.GitHubApp
}

// askGitHub asks for the repository, the API of an Enterprise Server, & how GitHub Actions runs doup.
func (s *initSession) askGitHub(ctx context.Context) (*gitHubAnswers, error) {
	answers := &gitHubAnswers{}
	location := s.d.Location
	question := inputQuestion{
		title:       "Which repository should doup open pull requests in?",
		placeholder: "owner/name",
		validate:    doupcore.ValidateRepository,
	}
	if location != nil && doupcore.ValidateRepository(location.Path) == nil {
		question.def = location.Path
	}
	repository, err := askInput(ctx, s.p, question)
	if err != nil {
		return nil, err
	}
	answers.settings.Repository = repository

	switch {
	case location != nil && location.Host == "github.com":
	case location != nil:
		if answers.settings.APIURL, err = askAPIURL(ctx, s.p, doupcore.DefaultAPIURL(location.Host)); err != nil {
			return nil, err
		}
	default:
		onGitHubDotCom, err := s.p.confirm(ctx, "Is the repo on github.com?", true)
		if err != nil {
			return nil, err
		}
		if !onGitHubDotCom {
			if answers.settings.APIURL, err = askAPIURL(ctx, s.p, ""); err != nil {
				return nil, err
			}
		}
	}

	useActions, err := s.p.confirm(ctx, "Run doup on a schedule with GitHub Actions?", true)
	if err != nil {
		return nil, err
	}
	answers.existing = doupcore.ExistingGitHubWorkflow(s.d.Root)
	if useActions && answers.existing != "" {
		replace, err := s.p.confirm(ctx, answers.existing+" already exists, replace it?", false)
		if err != nil {
			return nil, err
		}
		answers.kept, useActions = !replace, replace
	}
	if !useActions {
		return answers, nil
	}

	actions := &doupcore.GitHubActions{}
	if actions.Schedule, err = askSchedule(ctx, s.p); err != nil {
		return nil, err
	}
	if actions.TimeZone, err = askTimeZone(ctx, s.p, s.a.machineTimeZone()); err != nil {
		return nil, err
	}
	answers.found = doupcore.FindGitHubApp(s.d.Root)
	if actions.App, err = askGitHubApp(ctx, s.p, answers.found); err != nil {
		return nil, err
	}
	answers.settings.Actions = actions
	return answers, nil
}

// askInput asks question, ignoring leading & trailing spaces in the answer & its checks. An empty answer is the
// question's default.
func askInput(ctx context.Context, p prompter, question inputQuestion) (string, error) {
	validate := question.validate
	if validate != nil {
		question.validate = func(answer string) error {
			answer = strings.TrimSpace(answer)
			if answer == "" && question.def != "" {
				answer = question.def
			}
			return validate(answer)
		}
	}
	answer, err := p.input(ctx, question)
	if err != nil {
		return "", err
	}
	if answer = strings.TrimSpace(answer); answer == "" {
		answer = question.def
	}
	return answer, nil
}

func askAPIURL(ctx context.Context, p prompter, suggestion string) (string, error) {
	question := inputQuestion{
		title:    "Where is the REST API of your GitHub Enterprise Server?",
		def:      suggestion,
		validate: doupcore.ValidateAPIURL,
	}
	if suggestion == "" {
		question.placeholder = "https://ghe.example.com/api/v3"
	}
	return askInput(ctx, p, question)
}

// askSchedule asks how often doup runs: daily (the default), weekly, hourly or a custom cron expression.
func askSchedule(ctx context.Context, p prompter) (doupcore.Schedule, error) {
	kind, err := p.selectOne(ctx, "How often should doup look for updates?", []choice{
		{value: "daily", label: "Daily"},
		{value: "weekly", label: "Weekly"},
		{value: "hourly", label: "Hourly"},
		{value: "custom", label: "Custom", hint: "your own cron expression"},
	}, "daily")
	if err != nil {
		return doupcore.Schedule{}, err
	}
	switch kind {
	case "hourly":
		return doupcore.Schedule{Kind: doupcore.ScheduleHourly}, nil
	case "custom":
		cron, err := askInput(ctx, p, inputQuestion{
			title: "Which cron expression?", placeholder: "0 4 * * 1-5", validate: doupcore.ValidateCron,
		})
		return doupcore.Schedule{Kind: doupcore.ScheduleCustom, Custom: cron}, err
	case "weekly":
		days := make([]choice, 7)
		for day := time.Sunday; day <= time.Saturday; day++ {
			days[day] = choice{value: strconv.Itoa(int(day)), label: day.String()}
		}
		day, err := p.selectOne(ctx, "On which day?", days, strconv.Itoa(int(time.Monday)))
		if err != nil {
			return doupcore.Schedule{}, err
		}
		number, _ := strconv.Atoi(day)
		hour, err := askHour(ctx, p)
		return doupcore.Schedule{Kind: doupcore.ScheduleWeekly, Day: time.Weekday(number), Hour: hour}, err
	default:
		hour, err := askHour(ctx, p)
		return doupcore.Schedule{Kind: doupcore.ScheduleDaily, Hour: hour}, err
	}
}

func askHour(ctx context.Context, p prompter) (int, error) {
	answer, err := askInput(ctx, p, inputQuestion{
		title: "At what hour (0-23)? doup picks the minute, so not every repo runs at once",
		def:   "4",
		validate: func(answer string) error {
			if hour, err := strconv.Atoi(answer); err != nil || hour < 0 || hour > 23 {
				return fmt.Errorf("pick an hour from 0 to 23")
			}
			return nil
		},
	})
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(answer)
}

// askTimeZone asks which IANA time zone the schedule is in, "" for UTC.
func askTimeZone(ctx context.Context, p prompter, machine string) (string, error) {
	timeZone, err := askInput(ctx, p, inputQuestion{
		title:    "Which time zone is the schedule in?",
		def:      machine,
		validate: doupcore.ValidateTimeZone,
	})
	if err != nil || timeZone == "UTC" || timeZone == "Etc/UTC" {
		return "", err
	}
	return timeZone, nil
}

// localTimeZone is the machine's IANA time zone: TZ (without a leading `:`) when valid, else the name after
// `zoneinfo/` in the target of the /etc/localtime symlink when valid, else UTC, as on Windows.
func localTimeZone(getenv func(string) string, readlink func(string) (string, error)) string {
	if tz := strings.TrimPrefix(getenv("TZ"), ":"); tz != "" && doupcore.ValidateTimeZone(tz) == nil {
		return tz
	}
	if target, err := readlink("/etc/localtime"); err == nil {
		if _, name, ok := strings.Cut(target, "zoneinfo/"); ok && doupcore.ValidateTimeZone(name) == nil {
			return name
		}
	}
	return "UTC"
}

// askGitHubApp asks whether doup opens pull requests as a GitHub App, & which, defaulting to the one found. Nil is the
// workflow's own token.
func askGitHubApp(ctx context.Context, p prompter, found *doupcore.GitHubApp) (*doupcore.GitHubApp, error) {
	if found != nil {
		p.info(fmt.Sprintf("Found a GitHub App used by an existing workflow, with %s & %s", found.ClientID,
			found.PrivateKey))
	}
	useApp, err := p.confirm(ctx, "Do you have a GitHub App for doup to open pull requests as?", found != nil)
	if err != nil {
		return nil, err
	}
	if !useApp {
		p.warn("Using the workflow's own token then. Pull requests opened with it don't trigger other workflows, " +
			"so their checks won't run. A GitHub App fixes that, rerun `doup init` to switch")
		return nil, nil
	}
	defaults := doupcore.GitHubApp{
		ClientID:   doupcore.ActionsRef{Name: "DOUP_APP_CLIENT_ID"},
		PrivateKey: doupcore.ActionsRef{Name: "DOUP_APP_PRIVATE_KEY"},
	}
	if found != nil {
		defaults = *found
	}
	clientID, err := askRef(ctx, p, "Which secret (or vars.NAME variable) holds the app's client ID?",
		defaults.ClientID)
	if err != nil {
		return nil, err
	}
	privateKey, err := askRef(ctx, p, "Which secret holds the app's private key?", defaults.PrivateKey)
	if err != nil {
		return nil, err
	}
	return &doupcore.GitHubApp{ClientID: clientID, PrivateKey: privateKey}, nil
}

func askRef(ctx context.Context, p prompter, title string, def doupcore.ActionsRef) (doupcore.ActionsRef, error) {
	answer, err := askInput(ctx, p, inputQuestion{
		title: title,
		def:   def.String(),
		validate: func(answer string) error {
			_, err := doupcore.ParseActionsRef(answer)
			return err
		},
	})
	if err != nil {
		return doupcore.ActionsRef{}, err
	}
	return doupcore.ParseActionsRef(answer)
}

// summary is GitHub's rows of the summary.
func (g *gitHubAnswers) summary() [][2]string {
	rows := [][2]string{{"Repository", g.settings.Repository}}
	if g.settings.APIURL != "" {
		rows = append(rows, [2]string{"API", g.settings.APIURL})
	}
	actions := g.settings.Actions
	switch {
	case g.kept:
		return append(rows, [2]string{"CI", "GitHub Actions, " + g.existing + " kept as it is"})
	case actions == nil:
		return append(rows, [2]string{"CI", "none"})
	}
	timeZone := actions.TimeZone
	if timeZone == "" {
		timeZone = "UTC"
	}
	rows = append(rows, [2]string{"CI", fmt.Sprintf("GitHub Actions, %s %s", actions.Schedule, timeZone)})
	token := "the workflow's own, pull requests' checks won't run"
	if app := actions.App; app != nil {
		token = fmt.Sprintf("a GitHub App's, with %s & %s", app.ClientID, app.PrivateKey)
	}
	return append(rows, [2]string{"Token", token})
}

// nextSteps are what's left to do on GitHub.
func (g *gitHubAnswers) nextSteps() []string {
	actions := g.settings.Actions
	if g.kept {
		return []string{fmt.Sprintf("Once pushed, run the existing workflow with `gh workflow run %s`, or wait for "+
			"its schedule", workflowFile(g.existing))}
	}
	if actions == nil {
		return []string{"Run doup somewhere, eg: with its GitHub Action, see " +
			"https://github.com/brad-jones/doup-openspec/tree/main/projects/doup_action#readme"}
	}
	var steps []string
	if app := actions.App; app != nil {
		if g.found != nil && *g.found == *app {
			steps = append(steps, fmt.Sprintf("%s & %s are already used by an existing workflow, so are set", app.ClientID,
				app.PrivateKey))
		} else {
			steps = append(steps, fmt.Sprintf("Set %s & %s, eg: with `%s` & `%s`", app.ClientID, app.PrivateKey,
				setCommand(app.ClientID), setCommand(app.PrivateKey)))
		}
		steps = append(steps, "Give the app read & write access to Contents & Pull requests, & read access to "+
			"Attestations, & install it on the repo")
	} else {
		steps = append(steps, "Allow GitHub Actions to create pull requests: Settings > Actions > General > Workflow "+
			"permissions")
	}
	if g.settings.APIURL != "" {
		steps = append(steps, "Set GITHUB_DOT_COM_TOKEN to a github.com token, eg: with `gh secret set "+
			"GITHUB_DOT_COM_TOKEN`, so the action can verify doup's provenance")
	}
	return append(steps, fmt.Sprintf("Once pushed, run it with `gh workflow run %s`, or wait for its schedule",
		workflowFile(doupcore.GitHubWorkflowPath)))
}

// setCommand is the GitHub CLI command that sets a secret or variable.
func setCommand(ref doupcore.ActionsRef) string {
	if ref.Vars {
		return "gh variable set " + ref.Name
	}
	return "gh secret set " + ref.Name
}

// workflowFile is a workflow's file name, as `gh workflow run` takes it.
func workflowFile(path string) string { return path[strings.LastIndex(path, "/")+1:] }
