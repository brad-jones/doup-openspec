package e2e

import (
	"bytes"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	doupcore "github.com/brad-jones/doup-openspec/projects/doup_core"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// hostileNotes are release notes holding everything GitHub acts on, naming a user, repository & issue that exist, so
// GitHub's renderer links them. Each is shown in its own section, as a pull request body shows notes.
var hostileNotes = []string{
	"Thanks @octocat, _@octocat_ & (@octocat)!",
	"Fixes #1, octocat/Hello-World#1, GH-1 & https://github.com/octocat/Hello-World/issues/1",
	"See [the issue](https://github.com/octocat/Hello-World/pull/1) or @https://github.com/octocat/Hello-World/issues/1.",
	"```sh\nnpm i @octocat/pkg\n\n\nthen #1\n",
	"- Fix `@octocat\n- Thanks @octocat for `x`",
	"<pre>\nunclosed @octocat",
	"[elsewhere](https://example.com/github.com/octocat/Hello-World/issues/1)",
	"Thanks @<!-- x -->octocat, #<!-- -->1 & https://github.com/octocat/Hello-World/<!-- -->issues/1",
	"<p>https://redirect.github.com/octocat/Hello-World/issues/1</p>",
	"<plaintext>@octocat",
	"Thanks @octocat",
}

// liveOnGitHub are what GitHub links in its rendering of a body: mentions, issue references & issue addresses.
var liveOnGitHub = regexp.MustCompile(
	`class="(user-mention|team-mention|issue-link)|href="https://(www\.)?github\.com/[^/"]+/[^/"]+/(issues|pull|discussions)/`,
)

// render is body as GitHub renders it in octocat/Hello-World, which notifies no one.
func render(t *testing.T, body string) string {
	t.Helper()
	request, err := json.Marshal(map[string]string{"text": body, "mode": "gfm", "context": "octocat/Hello-World"})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "https://api.github.com/markdown",
		bytes.NewReader(request))
	require.NoError(t, err)
	req.Header.Set("Accept", "application/vnd.github+json")
	if token := os.Getenv("GITHUB_TOKEN"); token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	res, err := (&http.Client{Timeout: time.Minute}).Do(req)
	require.NoError(t, err)
	defer func() { _ = res.Body.Close() }()
	rendered, err := io.ReadAll(res.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode, string(rendered))
	return string(rendered)
}

// body is notes in sections, each shown by show, as a pull request body shows them.
func body(show func(string) string) string {
	var b strings.Builder
	for _, n := range hostileNotes {
		b.WriteString("<details open>\n<summary>1.0.0</summary>\n\n" + show(n) + "\n\n</details>\n\n")
	}
	return b.String() + "Thanks @octocat"
}

// GitHub's own renderer is the judge of what GitHub would act on. It must find mentions & references in the notes as
// written, so the check means something, & none in the neutralised notes, whose code it must still show as written.
func TestGitHubActsOnNothingInNeutralizedNotes(t *testing.T) {
	raw := render(t, body(func(n string) string { return n }))
	require.Regexp(t, `class="user-mention`, raw, "GitHub no longer marks mentions as this test expects")
	require.Regexp(t, `class="issue-link`, raw, "GitHub no longer marks references as this test expects")

	rendered := render(t, body(doupcore.NeutralizeReleaseNotes))
	sections, last := rendered[:strings.LastIndex(rendered, "</details>")], rendered[strings.LastIndex(rendered, "</details>"):]
	assert.Empty(t, liveOnGitHub.FindAllString(sections, -1))
	assert.Equal(t, len(hostileNotes), strings.Count(sections, "<details"), "no note runs on into the next")
	assert.Regexp(t, `class="user-mention`, last, "nor into what is posted after the notes")
	assert.Contains(t, html.UnescapeString(rendered), "npm i @octocat/pkg\n\n\nthen #1", "code is left as written")
	assert.Contains(t, rendered, `href="https://example.com/github.com/octocat/Hello-World/issues/1"`,
		"an address on another host is left as written")
}
