package tests

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"unicode/utf8"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const truncatedNote = "\n\n---\n\n_This description was truncated to fit within GitHub's size limit._"

func markers(version, fingerprint string) string {
	return fmt.Sprintf("<!-- doup:version=%s -->\n<!-- doup:fingerprint=%s -->", version, fingerprint)
}

func ptr[T any](v T) *T { return &v }

func numbers(prs []doupplugin.PullRequest) []int64 {
	out := []int64{}
	for _, pr := range prs {
		out = append(out, pr.Number)
	}
	return out
}

func listOpen(t *testing.T, plugin *running, prefix string) []doupplugin.PullRequest {
	t.Helper()
	prs, err := plugin.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: prefix})
	require.NoError(t, err)
	return prs
}

// Scenario: Minimal config.
func TestMinimalConfig(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, withEnv(fake, nil))
	listOpen(t, plugin, "doup/")
	requests := fake.recorded()
	require.Len(t, requests, 1)
	assert.Equal(t, "/repos/acme/app/pulls", requests[0].URL.Path)
	assert.Equal(t, "Bearer "+fakeToken, requests[0].Header.Get("Authorization"))
}

// Scenario: Enterprise Server.
func TestEnterpriseServer(t *testing.T) {
	fake := newFakeGitHub(t, "/api/v3")
	plugin := start(t, fake.env())
	_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: content()})
	require.NoError(t, err)
	requests := fake.recorded()
	require.Len(t, requests, 1)
	assert.Equal(t, "POST", requests[0].Method)
	assert.Equal(t, "/api/v3/repos/acme/app/pulls", requests[0].URL.Path)
}

// Scenarios: Round trip, & the platform interface's Round trip.
func TestRoundTrip(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: content()})
	require.NoError(t, err)
	prs := listOpen(t, plugin, "doup/")
	require.Len(t, prs, 1)
	assert.Equal(t, "1.4.0", prs[0].Version)
	assert.Equal(t, "abc123", prs[0].Fingerprint)
}

// Scenario: Title edited by hand.
func TestTitleEditedByHand(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Head: "doup/cargo/serde", Title: "edited by a person", Body: markers("1.4.0", "abc123")})
	plugin := start(t, fake.env())
	prs := listOpen(t, plugin, "doup/")
	require.Len(t, prs, 1)
	assert.Equal(t, "1.4.0", prs[0].Version)
	assert.Equal(t, "abc123", prs[0].Fingerprint)
}

// Scenario: Quoted marker further down.
func TestQuotedMarkerFurtherDown(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Head: "doup/cargo/serde", Body: "<!-- doup:version=1.4.0 -->\n<!-- doup:fingerprint= -->\n\n" +
		"> Release notes quoting <!-- doup:fingerprint=spoofed -->"})
	plugin := start(t, fake.env())
	prs := listOpen(t, plugin, "doup/")
	require.Len(t, prs, 1)
	assert.Equal(t, "1.4.0", prs[0].Version)
	assert.Empty(t, prs[0].Fingerprint)
}

// Scenarios: Pull request not made by doup, & the platform interface's Not made by doup.
func TestPullRequestNotMadeByDoup(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Head: "doup/cargo/serde", Body: "A hand written pull request."})
	plugin := start(t, fake.env())
	prs := listOpen(t, plugin, "doup/")
	require.Len(t, prs, 1)
	assert.Empty(t, prs[0].Version)
	assert.Empty(t, prs[0].Fingerprint)
}

// Scenario: Version with a space.
func TestVersionWithASpace(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	c := content()
	c.Version = "1.4.0 beta"
	_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: c})
	message, _ := causes(t, err, doupplugin.ErrInvalidInput)
	assert.Contains(t, message, "version")
	assert.Empty(t, fake.recorded())
}

// Scenario: Blank title.
func TestBlankTitle(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Head: "doup/cargo/serde"})
	plugin := start(t, fake.env())
	c := content()
	c.Title = " "
	_, err := plugin.UpdatePr(t.Context(), doupplugin.UpdatePrParams{Number: 1, Content: c})
	message, _ := causes(t, err, doupplugin.ErrInvalidInput)
	assert.Contains(t, message, "title")
	assert.Empty(t, fake.recorded())
}

// Scenarios: Long body, & the platform interface's Long body.
func TestLongBody(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	c := content()
	c.Body = strings.Repeat("a", 100_000)
	_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: c})
	require.NoError(t, err)
	body := fake.pr(1).Body
	assert.Equal(t, 65_536, utf8.RuneCountInString(body))
	assert.True(t, strings.HasPrefix(body, markers("1.4.0", "abc123")))
	assert.True(t, strings.HasSuffix(body, truncatedNote))
}

// Scenario: Multi-byte characters.
func TestMultiByteCharacters(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	c := content()
	c.Body = strings.Repeat("é", 70_000)
	_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: c})
	require.NoError(t, err)
	body := fake.pr(1).Body
	assert.True(t, utf8.ValidString(body))
	assert.LessOrEqual(t, utf8.RuneCountInString(body), 65_536)
}

// Scenarios: Created, & the platform interface's Created.
func TestCreated(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	pr, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: content()})
	require.NoError(t, err)
	assert.Equal(t, doupplugin.PullRequest{
		Number: 1, URL: "https://github.com/acme/app/pull/1", HeadBranch: "doup/cargo/serde", BaseBranch: "main",
		Version: "1.4.0", Fingerprint: "abc123",
	}, pr)
	stored := fake.pr(1)
	assert.Equal(t, "open", stored.State)
	assert.Equal(t, "chore(deps): bump serde", stored.Title)
	assert.Equal(t, markers("1.4.0", "abc123")+"\n\nBumps serde from 1.2.3 to 1.4.0.", stored.Body)
}

// Scenario: Already open.
func TestAlreadyOpen(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Head: "doup/cargo/serde"})
	plugin := start(t, fake.env())
	_, err := plugin.CreatePr(t.Context(), doupplugin.CreatePrParams{HeadBranch: "doup/cargo/serde", Content: content()})
	_, got := causes(t, err, doupplugin.ErrInvalidInput)
	assert.Contains(t, got, "A pull request already exists for acme:doup/cargo/serde.")
}

// Scenarios: New version, & the platform interface's Updated.
func TestNewVersion(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 12, Head: "doup/cargo/serde", Title: "old", Body: markers("1.4.0", "abc123")})
	plugin := start(t, fake.env())
	c := content()
	c.Title, c.Version, c.Fingerprint = "chore(deps): bump serde to 1.5.0", "1.5.0", "def456"
	pr, err := plugin.UpdatePr(t.Context(), doupplugin.UpdatePrParams{Number: 12, Content: c})
	require.NoError(t, err)
	assert.Equal(t, int64(12), pr.Number)
	assert.Equal(t, "1.5.0", pr.Version)
	assert.Equal(t, "def456", pr.Fingerprint)
	assert.Equal(t, "doup/cargo/serde", pr.HeadBranch)
	assert.Equal(t, "chore(deps): bump serde to 1.5.0", fake.pr(12).Title)
}

// Scenario: Bad number.
func TestBadNumber(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	_, err := plugin.UpdatePr(t.Context(), doupplugin.UpdatePrParams{Number: 0, Content: content()})
	causes(t, err, doupplugin.ErrInvalidInput)
	assert.Empty(t, fake.recorded())
}

// Scenarios: Closed with a comment, & the platform interface's Closed with a comment.
func TestClosedWithAComment(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 12, Head: "doup/cargo/serde"})
	plugin := start(t, fake.env())
	pr, err := plugin.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: 12, Comment: ptr("Superseded by #13")})
	require.NoError(t, err)
	assert.Equal(t, int64(12), pr.Number)
	assert.Equal(t, "closed", fake.pr(12).State)
	assert.Equal(t, []string{"Superseded by #13"}, fake.commentsOn(12))
	requests := fake.recorded()
	require.Len(t, requests, 2)
	assert.Equal(t, "POST", requests[0].Method, "the comment is posted first")
	assert.Equal(t, "PATCH", requests[1].Method)
}

// Scenarios: Comment refused, & the platform interface's Comment fails.
func TestCommentRefused(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 12, Head: "doup/cargo/serde"})
	fake.update(func(f *fakeGitHub) { f.locked[12] = true })
	plugin := start(t, fake.env())
	_, err := plugin.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: 12, Comment: ptr("Superseded by #13")})
	require.Error(t, err)
	assert.Equal(t, "open", fake.pr(12).State)
}

// Scenario: Blank comment.
func TestBlankComment(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 12, Head: "doup/cargo/serde"})
	plugin := start(t, fake.env())
	_, err := plugin.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: 12, Comment: ptr("  ")})
	require.NoError(t, err)
	assert.Empty(t, fake.commentsOn(12))
	assert.Equal(t, "closed", fake.pr(12).State)
}

// Scenarios: Already closed, & the platform interface's Already closed.
func TestAlreadyClosed(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 12, Head: "doup/cargo/serde", State: "closed"})
	plugin := start(t, fake.env())
	pr, err := plugin.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: 12})
	require.NoError(t, err)
	assert.Equal(t, int64(12), pr.Number)
	assert.Equal(t, "closed", fake.pr(12).State)
}

// Scenario: More than one page.
func TestMoreThanOnePage(t *testing.T) {
	fake := newFakeGitHub(t, "")
	for i := range 250 {
		fake.addPR(fakePR{Head: fmt.Sprintf("doup/cargo/dep-%d", i)})
	}
	fake.addPR(fakePR{Head: "feature/x"})
	plugin := start(t, fake.env())
	assert.Len(t, listOpen(t, plugin, "doup/"), 250)
	assert.Len(t, fake.recorded(), 3)
}

// Scenarios: Pull request from a fork, & the platform interface's By prefix.
func TestPullRequestFromAFork(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 1, Head: "doup/cargo/serde", HeadRepo: "someone/app"})
	fake.addPR(fakePR{Number: 2, Head: "doup/cargo/serde-json"})
	fake.addPR(fakePR{Number: 3, Head: "feature/x"})
	plugin := start(t, fake.env())
	assert.Equal(t, []int64{2}, numbers(listOpen(t, plugin, "doup/")))
}

// Scenarios: Merged & declined, & the platform interface's Merged pull request.
func TestMergedAndDeclined(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 9, Head: "doup/cargo/serde", State: "closed", Body: markers("1.3.0", "abc")})
	fake.addPR(fakePR{Number: 10, Head: "doup/cargo/serde", State: "closed", Merged: true})
	plugin := start(t, fake.env())
	prs, err := plugin.ListClosedPrs(
		t.Context(),
		doupplugin.ListClosedPrsParams{HeadBranches: []string{"doup/cargo/serde"}},
	)
	require.NoError(t, err)
	require.Equal(t, []int64{9}, numbers(prs))
	assert.Equal(t, "1.3.0", prs[0].Version)
}

// Scenarios: Exact branch, & the platform interface's Exact branches.
func TestExactBranch(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.addPR(fakePR{Number: 1, Head: "doup/cargo/serde", State: "closed"})
	fake.addPR(fakePR{Number: 2, Head: "doup/cargo/serde-json", State: "closed"})
	fake.addPR(fakePR{Number: 3, Head: "doup/cargo/serde", HeadRepo: "someone/app", State: "closed"})
	plugin := start(t, fake.env())
	prs, err := plugin.ListClosedPrs(t.Context(), doupplugin.ListClosedPrsParams{
		HeadBranches: []string{"doup/cargo/serde", "doup/cargo/serde"},
	})
	require.NoError(t, err)
	assert.Equal(t, []int64{1}, numbers(prs))
	assert.Len(t, fake.recorded(), 1, "a branch given twice is looked up once")
}

// Scenario: No branches.
func TestNoBranches(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	prs, err := plugin.ListClosedPrs(t.Context(), doupplugin.ListClosedPrsParams{HeadBranches: []string{}})
	require.NoError(t, err)
	assert.NotNil(t, prs)
	assert.Empty(t, prs)
	assert.Empty(t, fake.recorded())
}

// Scenario: Unknown pull request.
func TestUnknownPullRequest(t *testing.T) {
	fake := newFakeGitHub(t, "")
	plugin := start(t, fake.env())
	_, err := plugin.UpdatePr(t.Context(), doupplugin.UpdatePrParams{Number: 999, Content: content()})
	causes(t, err, doupplugin.ErrNotFound)
}

// Scenario: Bad credentials.
func TestBadCredentials(t *testing.T) {
	fake := newFakeGitHub(t, "")
	fake.update(func(f *fakeGitHub) {
		f.intercept = func(w http.ResponseWriter, _ *http.Request) bool {
			f.answer(w, http.StatusUnauthorized, map[string]any{"message": "Bad credentials"})
			return true
		}
	})
	plugin := start(t, fake.env())
	_, err := plugin.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
	_, got := causes(t, err, doupplugin.ErrHTTP)
	assert.Contains(t, got[0], "Bad credentials")
}
