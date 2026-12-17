package src

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
)

const (
	// githubHost is github.com, the one host GitHub is detected for.
	githubHost = "github.com"

	// GitHubWorkflowPath is where the GitHub Actions workflow that runs doup is written, relative to the repo's root.
	GitHubWorkflowPath = ".github/workflows/doup.yaml"

	// gitHubWorkflowYMLPath is the workflow's other name, removed when the workflow is written.
	gitHubWorkflowYMLPath = ".github/workflows/doup.yml"

	// gitHubTokenSecret is the bot secret every plugin is given the GitHub token as, `${secret:github_token}`.
	gitHubTokenSecret = "github_token"

	// actionRepository is doup's own GitHub Action, used at the doup release it is set up with.
	actionRepository = "brad-jones/doup-openspec"
)

// InitPlatform is a platform & the settings it was set up with. Only doup_core implements it, eg: GitHubSettings; a
// caller switches on the concrete type to ask a platform its own questions.
type InitPlatform interface {
	// Info is the platform's catalog entry.
	Info() PlatformInfo
	// LocalSecret is the bot secret a local run, eg: a dry run, needs to reach the platform.
	LocalSecret() LocalSecret

	// sharedWith are entries of the config's top-level `with`, shared with every plugin.
	sharedWith() []withEntry
	// with are entries of the platform plugin's own `with`.
	with() []withEntry
	// ciFiles are the CI files that run doup at a doup release, none when CI wasn't asked for.
	ciFiles(version string) []ciFile
}

// withEntry is a key & value of a `with`, in the order written.
type withEntry struct {
	key, value string
}

// ciFile is a file a platform writes to run doup in CI.
type ciFile struct {
	// path is relative to the repo's root, with `/`.
	path     string
	contents string
	// replaces are files, relative to the root, removed once it is written, eg: the same file with another extension.
	replaces []string
}

// LocalSecret is a bot secret a local run of doup needs, eg: the token to reach the platform's API.
type LocalSecret struct {
	// Name is the name the config references it by, as `${secret:NAME}`.
	Name string
	// Hosts are the only destinations it may be sent to, as network rules.
	Hosts []string
}

// GitHubSettings set up GitHub.
type GitHubSettings struct {
	// Repository is the `owner/name` pull requests are opened in, see ValidateRepository.
	Repository string
	// APIURL is the REST API of a GitHub Enterprise Server, eg: `https://ghe.example.com/api/v3`, "" for github.com.
	APIURL string
	// Actions is the GitHub Actions workflow that runs doup, nil for none.
	Actions *GitHubActions
}

// GitHubActions is how a GitHub Actions workflow runs doup.
type GitHubActions struct {
	Schedule Schedule
	// TimeZone is the IANA time zone of the schedule, eg: `Australia/Sydney`, "" for UTC. See ValidateTimeZone.
	TimeZone string
	// App is the GitHub App whose token doup opens pull requests with, nil for the workflow's own token.
	App *GitHubApp
}

// GitHubApp is a GitHub App a workflow mints a token for, from its client ID & private key.
type GitHubApp struct {
	ClientID   ActionsRef
	PrivateKey ActionsRef
}

// ActionsRef is a GitHub Actions secret or configuration variable, eg: `secrets.DOUP_APP_PRIVATE_KEY`.
type ActionsRef struct {
	// Vars is whether it is a configuration variable, rather than a secret.
	Vars bool
	Name string
}

// String is the reference as `secrets.NAME` or `vars.NAME`.
func (r ActionsRef) String() string {
	if r.Vars {
		return "vars." + r.Name
	}
	return "secrets." + r.Name
}

// Expression is the workflow expression that reads it, eg: `${{ secrets.NAME }}`.
func (r ActionsRef) Expression() string { return "${{ " + r.String() + " }}" }

// actionsRefExample is given with every message about a secret or variable reference.
const actionsRefExample = "eg: secrets.NAME or vars.NAME"

// ParseActionsRef reads a reference to a secret or variable from `NAME` (a secret), `secrets.NAME` or `vars.NAME`, any
// of them optionally as an expression `${{ ... }}`, trimmed. NAME starts with a letter or `_` & holds only letters,
// digits & `_`.
func ParseActionsRef(text string) (ActionsRef, error) {
	text = strings.TrimSpace(text)
	inner := text
	if rest, ok := strings.CutPrefix(text, "${{"); ok {
		if rest, ok = strings.CutSuffix(rest, "}}"); ok {
			inner = strings.TrimSpace(rest)
		}
	}
	ref := ActionsRef{Name: inner}
	if scope, name, ok := strings.Cut(inner, "."); ok {
		switch scope {
		case "secrets":
			ref.Name = name
		case "vars":
			ref.Vars, ref.Name = true, name
		default:
			return ActionsRef{}, fmt.Errorf("%q is neither a secret nor a variable, %s", text, actionsRefExample)
		}
	}
	if !validActionsName(ref.Name) {
		return ActionsRef{}, fmt.Errorf(
			"%q is not a valid secret or variable name, use letters, digits & underscores, %s", ref.Name,
			actionsRefExample)
	}
	return ref, nil
}

func validActionsName(name string) bool {
	if name == "" || (name[0] >= '0' && name[0] <= '9') {
		return false
	}
	for _, c := range name {
		if !isASCIIAlphanumeric(c) && c != '_' {
			return false
		}
	}
	return true
}

// ValidateRepository checks repository is an `owner/name`, each of letters, digits, `-`, `_` & `.`.
func ValidateRepository(repository string) error {
	owner, name, ok := strings.Cut(repository, "/")
	if !ok || !validRepositoryPart(owner) || !validRepositoryPart(name) {
		return fmt.Errorf("%q is not an owner/name, eg: brad-jones/doup", repository)
	}
	return nil
}

func validRepositoryPart(part string) bool {
	if part == "" {
		return false
	}
	for _, c := range part {
		if !isASCIIAlphanumeric(c) && !strings.ContainsRune("-_.", c) {
			return false
		}
	}
	return true
}

// DefaultAPIURL is the REST API a GitHub Enterprise Server at host usually serves, eg: `https://<host>/api/v3`.
func DefaultAPIURL(host string) string { return "https://" + host + "/api/v3" }

// ValidateAPIURL checks apiURL is an absolute `http` or `https` URL.
func ValidateAPIURL(apiURL string) error {
	parsed, err := url.Parse(apiURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" ||
		strings.ContainsAny(apiURL, " \t\r\n") {
		return fmt.Errorf("%q is not an http(s):// URL, eg: https://ghe.example.com/api/v3", apiURL)
	}
	return nil
}

// ValidateTimeZone checks timeZone is a known IANA time zone, eg: `Australia/Sydney` or `UTC`, from Go's time zone
// database (import `time/tzdata` to check the same on every OS). "" & `Local` aren't time zones.
func ValidateTimeZone(timeZone string) error {
	if timeZone != "" && timeZone != "Local" {
		if _, err := time.LoadLocation(timeZone); err == nil {
			return nil
		}
	}
	return fmt.Errorf("%q is not a known IANA time zone, eg: Australia/Sydney", timeZone)
}

// FindGitHubApp is the GitHub App an existing workflow of the repo at root already mints tokens for: the first step,
// in the `.yaml` & `.yml` files of `.github/workflows` taken by file name, that uses `actions/create-github-app-token`
// with a `client-id` & a `private-key` that are both secret or variable references. Unreadable workflows are skipped.
// Nil when there is none.
func FindGitHubApp(root string) *GitHubApp {
	dir := filepath.Join(root, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		if ext := filepath.Ext(entry.Name()); entry.Type().IsRegular() && (ext == ".yaml" || ext == ".yml") {
			names = append(names, entry.Name())
		}
	}
	slices.Sort(names)
	for _, name := range names {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		if app := workflowApp(data); app != nil {
			return app
		}
	}
	return nil
}

// workflowApp is the app of the first step of a workflow that mints a GitHub App token, nil for none.
func workflowApp(data []byte) *GitHubApp {
	var doc yaml.Node
	if err := yaml.Load(data, &doc); err != nil || len(doc.Content) == 0 {
		return nil
	}
	jobs := mappingValue(doc.Content[0], "jobs")
	if jobs == nil || jobs.Kind != yaml.MappingNode {
		return nil
	}
	for i := 1; i < len(jobs.Content); i += 2 {
		steps := mappingValue(jobs.Content[i], "steps")
		if steps == nil || steps.Kind != yaml.SequenceNode {
			continue
		}
		for _, step := range steps.Content {
			uses := scalarValue(step, "uses")
			if uses != "actions/create-github-app-token" && !strings.HasPrefix(uses, "actions/create-github-app-token@") {
				continue
			}
			with := mappingValue(step, "with")
			clientID, err := ParseActionsRef(scalarValue(with, "client-id"))
			if err != nil {
				continue
			}
			privateKey, err := ParseActionsRef(scalarValue(with, "private-key"))
			if err != nil {
				continue
			}
			return &GitHubApp{ClientID: clientID, PrivateKey: privateKey}
		}
	}
	return nil
}

// mappingValue is the value of key in a mapping node, nil when node isn't a mapping or has no such key.
func mappingValue(node *yaml.Node, key string) *yaml.Node {
	if node == nil || node.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}
	return nil
}

// scalarValue is the scalar value of key in a mapping node, "" when there is none.
func scalarValue(node *yaml.Node, key string) string {
	value := mappingValue(node, key)
	if value == nil || value.Kind != yaml.ScalarNode {
		return ""
	}
	return value.Value
}

// ExistingGitHubWorkflow is the workflow that runs doup already at the root, `.github/workflows/doup.yaml` or
// `.github/workflows/doup.yml`, "" when there's neither.
func ExistingGitHubWorkflow(root string) string {
	for _, path := range []string{GitHubWorkflowPath, gitHubWorkflowYMLPath} {
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(path))); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// Info is GitHub's catalog entry.
func (GitHubSettings) Info() PlatformInfo {
	info, _ := findPlatform("github")
	return info
}

// LocalSecret is the GitHub token, sent only to github.com's hosts, or to the API URL's host (& port).
func (s GitHubSettings) LocalSecret() LocalSecret {
	if s.APIURL == "" {
		return LocalSecret{
			Name:  gitHubTokenSecret,
			Hosts: []string{"api." + githubHost, githubHost, "*.githubusercontent.com"},
		}
	}
	host := s.APIURL
	if parsed, err := url.Parse(s.APIURL); err == nil {
		host = parsed.Host
	}
	return LocalSecret{Name: gitHubTokenSecret, Hosts: []string{strings.ToLower(host)}}
}

// validate checks every setting, as the questions do, so nothing invalid is ever rendered.
func (s GitHubSettings) validate() error {
	if err := ValidateRepository(s.Repository); err != nil {
		return err
	}
	if s.APIURL != "" {
		if err := ValidateAPIURL(s.APIURL); err != nil {
			return err
		}
	}
	if s.Actions == nil {
		return nil
	}
	if s.Actions.TimeZone != "" {
		if err := ValidateTimeZone(s.Actions.TimeZone); err != nil {
			return err
		}
	}
	schedule := s.Actions.Schedule
	switch schedule.Kind {
	case ScheduleCustom:
		return ValidateCron(schedule.Custom)
	case ScheduleDaily, ScheduleWeekly:
		if schedule.Hour < 0 || schedule.Hour > 23 {
			return fmt.Errorf("%d is not an hour, pick an hour from 0 to 23", schedule.Hour)
		}
		if schedule.Kind == ScheduleWeekly && (schedule.Day < time.Sunday || schedule.Day > time.Saturday) {
			return fmt.Errorf("%d is not a day of the week", schedule.Day)
		}
	}
	return nil
}

func (GitHubSettings) sharedWith() []withEntry {
	return []withEntry{{key: gitHubTokenSecret, value: "${secret:" + gitHubTokenSecret + "}"}}
}

func (s GitHubSettings) with() []withEntry {
	with := []withEntry{{key: "github_repository", value: s.Repository}}
	if s.APIURL != "" {
		with = append(with, withEntry{key: "github_api_url", value: s.APIURL})
	}
	return with
}

func (s GitHubSettings) ciFiles(version string) []ciFile {
	if s.Actions == nil {
		return nil
	}
	return []ciFile{{
		path:     GitHubWorkflowPath,
		contents: s.renderWorkflow(version),
		replaces: []string{gitHubWorkflowYMLPath},
	}}
}

// renderWorkflow is the GitHub Actions workflow running doup's action at version, modelled on the one this repo
// updates itself with, granting exactly the permissions the action documents for the kind of token.
func (s GitHubSettings) renderWorkflow(version string) string {
	actions := s.Actions
	var b strings.Builder
	b.WriteString("# Keeps the dependencies of this repo up to date with doup, see https://github.com/" +
		actionRepository + "\n")
	b.WriteString("name: Update Dependencies\n\non:\n  workflow_dispatch:\n  schedule:\n")
	fmt.Fprintf(&b, "    - cron: %q\n", actions.Schedule.Cron(SpreadMinute(s.Repository)))
	if actions.TimeZone != "" {
		fmt.Fprintf(&b, "      timezone: %s\n", yamlScalar(actions.TimeZone))
	}
	b.WriteString("\n# One run at a time, as overlapping runs would race on the same doup/... branches.\n" +
		"concurrency:\n  group: doup\n  cancel-in-progress: false\n\n")
	if actions.App != nil {
		b.WriteString("permissions: {}\n\n")
	} else {
		b.WriteString("# Lets the workflow's own token push doup's branches & open its pull requests, & verify doup's " +
			"provenance. Pull\n# requests opened with it don't trigger other workflows though, so their checks won't " +
			"run. A GitHub App's token fixes\n# that, rerun `doup init` to switch.\n" +
			"permissions:\n  attestations: read\n  contents: write\n  pull-requests: write\n\n")
	}
	b.WriteString("jobs:\n  update:\n    runs-on: ubuntu-latest\n    timeout-minutes: 60\n    steps:\n")
	if app := actions.App; app != nil {
		b.WriteString("      - name: 🔑 Authenticate as GitHub App\n" +
			"        uses: actions/create-github-app-token@v3\n" +
			"        id: app-token\n" +
			"        with:\n")
		fmt.Fprintf(&b, "          client-id: %s\n", app.ClientID.Expression())
		fmt.Fprintf(&b, "          private-key: %s\n", app.PrivateKey.Expression())
		b.WriteString("          permission-attestations: read\n" +
			"          permission-contents: write\n" +
			"          permission-pull-requests: write\n\n")
	}
	b.WriteString("      - name: 🚀 Update Dependencies with Doup\n")
	fmt.Fprintf(&b, "        uses: %s@v%s\n", actionRepository, version)
	if actions.App != nil {
		b.WriteString("        with:\n          token: ${{ steps.app-token.outputs.token }}\n")
	}
	if s.APIURL != "" {
		b.WriteString(
			"        # The action verifies doup's provenance on github.com, so needs a github.com token there.\n" +
				"        env:\n          GH_TOKEN: ${{ secrets.GITHUB_DOT_COM_TOKEN }}\n",
		)
	}
	return b.String()
}
