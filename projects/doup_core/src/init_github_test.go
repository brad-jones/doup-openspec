package src

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	_ "time/tzdata"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

func TestChecksAnswers(t *testing.T) {
	for _, err := range []error{
		ValidateRepository("acme"),
		ValidateRepository("acme/"),
		ValidateRepository("acme/app/x"),
		ValidateRepository("ac me/app"),
		ValidateAPIURL("ftp://ghe.example.com"),
		ValidateAPIURL("ghe.example.com/api/v3"),
		ValidateAPIURL("https://"),
		ValidateTimeZone("Mars/Base"),
		ValidateTimeZone(""),
		ValidateTimeZone("Local"),
	} {
		assert.Error(t, err)
	}
	assert.EqualError(t, ValidateRepository("acme"), `"acme" is not an owner/name, eg: brad-jones/doup`)
	assert.ErrorContains(t, ValidateAPIURL("ftp://ghe.example.com"), "eg: https://ghe.example.com/api/v3")
	assert.ErrorContains(t, ValidateTimeZone("Mars/Base"), "eg: Australia/Sydney")

	assert.NoError(t, ValidateRepository("brad-jones/doup.rs"))
	assert.NoError(t, ValidateRepository("a_b/c-d.e"))
	assert.NoError(t, ValidateAPIURL("https://ghe.example.com/api/v3"))
	assert.NoError(t, ValidateAPIURL("http://ghe.example.com:8080/api/v3"))
	assert.NoError(t, ValidateTimeZone("America/Argentina/Buenos_Aires"))
	assert.NoError(t, ValidateTimeZone("UTC"))
	assert.NoError(t, ValidateTimeZone("Etc/GMT+10"))
}

func TestSuggestsAnAPIURL(t *testing.T) {
	assert.Equal(t, "https://ghe.example.com/api/v3", DefaultAPIURL("ghe.example.com"))
}

func TestReadsSecretAndVariableReferences(t *testing.T) {
	for text, expected := range map[string]string{
		"KEY":                "secrets.KEY",
		"secrets.KEY":        "secrets.KEY",
		"vars._ID":           "vars._ID",
		"${{ secrets.KEY }}": "secrets.KEY",
		"${{vars.ID}}":       "vars.ID",
		" vars.ID ":          "vars.ID",
	} {
		ref, err := ParseActionsRef(text)
		if assert.NoError(t, err, text) {
			assert.Equal(t, expected, ref.String(), text)
		}
	}
	assert.Equal(t, "${{ vars.ID }}", ActionsRef{Vars: true, Name: "ID"}.Expression())
	assert.Equal(t, "${{ secrets.KEY }}", ActionsRef{Name: "KEY"}.Expression())
}

func TestRejectsOtherReferences(t *testing.T) {
	for _, text := range []string{"", "env.KEY", "secrets.", "1KEY", "MY-KEY", "${{ secrets.A || secrets.B }}"} {
		_, err := ParseActionsRef(text)
		if assert.Error(t, err, text) {
			assert.Contains(t, err.Error(), "eg: secrets.NAME or vars.NAME", text)
		}
	}
}

func writeWorkflow(t *testing.T, root, name, contents string) {
	t.Helper()
	dir := filepath.Join(root, ".github", "workflows")
	require.NoError(t, os.MkdirAll(dir, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(dir, name), []byte(contents), 0o644))
}

func TestFindsTheGitHubAppOfAnExistingWorkflow(t *testing.T) {
	root := t.TempDir()
	writeWorkflow(t, root, "a.yaml", "jobs: [not, valid")
	writeWorkflow(t, root, "b.yml", `jobs:
  x:
    steps:
      - uses: actions/checkout@v5
      - uses: actions/create-github-app-token@v3
        with:
          app-id: ${{ vars.APP_ID }}
          private-key: ${{ secrets.APP_KEY }}
`)
	assert.Nil(t, FindGitHubApp(root))

	ours, err := os.ReadFile(filepath.Join("..", "..", "..", ".github", "workflows", "update.yaml"))
	require.NoError(t, err)
	writeWorkflow(t, root, "c.yaml", string(ours))
	writeWorkflow(t, root, "d.yaml", appSettings().renderWorkflow("0.2.0"))
	writeWorkflow(t, root, "e.txt", "not a workflow")
	assert.Equal(t, &GitHubApp{
		ClientID:   ActionsRef{Name: "RENOVATE_CLIENT_ID"},
		PrivateKey: ActionsRef{Name: "RENOVATE_PRIVATE_KEY"},
	}, FindGitHubApp(root))
}

func TestFindsNoGitHubAppWithoutWorkflows(t *testing.T) {
	assert.Nil(t, FindGitHubApp(t.TempDir()))
}

func TestFindsAnExistingWorkflow(t *testing.T) {
	root := t.TempDir()
	assert.Empty(t, ExistingGitHubWorkflow(root))
	writeWorkflow(t, root, "doup.yml", "")
	assert.Equal(t, ".github/workflows/doup.yml", ExistingGitHubWorkflow(root))
	writeWorkflow(t, root, "doup.yaml", "")
	assert.Equal(t, ".github/workflows/doup.yaml", ExistingGitHubWorkflow(root))
}

func TestSendsTheLocalTokenOnlyToGitHubsHosts(t *testing.T) {
	assert.Equal(t, LocalSecret{
		Name:  "github_token",
		Hosts: []string{"api.github.com", "github.com", "*.githubusercontent.com"},
	}, GitHubSettings{Repository: "a/b"}.LocalSecret())
	assert.Equal(t, LocalSecret{Name: "github_token", Hosts: []string{"ghe.example.com:8443"}},
		GitHubSettings{Repository: "a/b", APIURL: "https://user@GHE.example.com:8443/api/v3"}.LocalSecret())
}

// appSettings is the "GitHub App token" scenario's: weekly on Monday at 4 in Australia/Sydney, at minute 17.
func appSettings() GitHubSettings {
	return GitHubSettings{
		Repository: "acme/app26",
		Actions: &GitHubActions{
			Schedule: Schedule{Kind: ScheduleWeekly, Day: time.Monday, Hour: 4},
			TimeZone: "Australia/Sydney",
			App: &GitHubApp{
				ClientID:   ActionsRef{Vars: true, Name: "APP_CLIENT_ID"},
				PrivateKey: ActionsRef{Name: "APP_KEY"},
			},
		},
	}
}

func TestRendersAWorkflowWithAGitHubAppToken(t *testing.T) {
	require.Equal(t, 17, SpreadMinute("acme/app26"))
	files := appSettings().ciFiles("0.2.0")
	require.Len(t, files, 1)
	assert.Equal(t, ".github/workflows/doup.yaml", files[0].path)
	assert.Equal(t, []string{".github/workflows/doup.yml"}, files[0].replaces)
	assert.Equal(
		t,
		`# Keeps the dependencies of this repo up to date with doup, see https://github.com/brad-jones/doup-openspec
name: Update Dependencies

on:
  workflow_dispatch:
  schedule:
    - cron: "17 4 * * 1"
      timezone: Australia/Sydney

# One run at a time, as overlapping runs would race on the same doup/... branches.
concurrency:
  group: doup
  cancel-in-progress: false

permissions: {}

jobs:
  update:
    runs-on: ubuntu-latest
    timeout-minutes: 60
    steps:
      - name: 🔑 Authenticate as GitHub App
        uses: actions/create-github-app-token@v3
        id: app-token
        with:
          client-id: ${{ vars.APP_CLIENT_ID }}
          private-key: ${{ secrets.APP_KEY }}
          permission-attestations: read
          permission-contents: write
          permission-pull-requests: write

      - name: 🚀 Update Dependencies with Doup
        uses: brad-jones/doup-openspec@v0.2.0
        with:
          token: ${{ steps.app-token.outputs.token }}
`,
		files[0].contents,
	)
	assertWorkflowParses(t, files[0].contents)
}

func TestRendersAWorkflowWithItsOwnToken(t *testing.T) {
	settings := GitHubSettings{
		Repository: "acme/app26",
		Actions:    &GitHubActions{Schedule: Schedule{Kind: ScheduleDaily, Hour: 4}},
	}
	files := settings.ciFiles("0.2.0")
	require.Len(t, files, 1)
	assert.Equal(
		t,
		`# Keeps the dependencies of this repo up to date with doup, see https://github.com/brad-jones/doup-openspec
name: Update Dependencies

on:
  workflow_dispatch:
  schedule:
    - cron: "17 4 * * *"

# One run at a time, as overlapping runs would race on the same doup/... branches.
concurrency:
  group: doup
  cancel-in-progress: false

# Lets the workflow's own token push doup's branches & open its pull requests, & verify doup's provenance. Pull
# requests opened with it don't trigger other workflows though, so their checks won't run. A GitHub App's token fixes
# that, rerun `+"`doup init`"+` to switch.
permissions:
  attestations: read
  contents: write
  pull-requests: write

jobs:
  update:
    runs-on: ubuntu-latest
    timeout-minutes: 60
    steps:
      - name: 🚀 Update Dependencies with Doup
        uses: brad-jones/doup-openspec@v0.2.0
`,
		files[0].contents,
	)
	workflow := assertWorkflowParses(t, files[0].contents)
	assert.Equal(t, map[string]any{"attestations": "read", "contents": "write", "pull-requests": "write"},
		workflow["permissions"])
}

func TestRendersAnEnterpriseServerWorkflowWithAGitHubDotComToken(t *testing.T) {
	const env = `        # The action verifies doup's provenance on github.com, so needs a github.com token there.
        env:
          GH_TOKEN: ${{ secrets.GITHUB_DOT_COM_TOKEN }}
`
	app := appSettings()
	app.APIURL = "https://ghe.example.com/api/v3"
	contents := app.ciFiles("0.2.0")[0].contents
	assert.Contains(t, contents, "        with:\n          token: ${{ steps.app-token.outputs.token }}\n"+env)
	assert.True(t, len(contents) > len(env) && contents[len(contents)-len(env):] == env, contents)
	assertWorkflowParses(t, contents)

	own := GitHubSettings{
		Repository: "acme/app",
		APIURL:     "https://ghe.example.com/api/v3",
		Actions:    &GitHubActions{Schedule: Schedule{Kind: ScheduleHourly}},
	}
	contents = own.ciFiles("0.2.0")[0].contents
	assert.Contains(t, contents, "        uses: brad-jones/doup-openspec@v0.2.0\n"+env)
	workflow := assertWorkflowParses(t, contents)
	steps := workflow["jobs"].(map[string]any)["update"].(map[string]any)["steps"].([]any)
	assert.Equal(t, map[string]any{"GH_TOKEN": "${{ secrets.GITHUB_DOT_COM_TOKEN }}"},
		steps[0].(map[string]any)["env"])
}

func TestRendersNoWorkflowWithoutGitHubActions(t *testing.T) {
	assert.Empty(t, GitHubSettings{Repository: "acme/app"}.ciFiles("0.2.0"))
}

func assertWorkflowParses(t *testing.T, contents string) map[string]any {
	t.Helper()
	var workflow map[string]any
	require.NoError(t, yaml.Load([]byte(contents), &workflow))
	assert.Equal(t, "Update Dependencies", workflow["name"])
	return workflow
}
