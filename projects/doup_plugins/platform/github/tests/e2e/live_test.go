package e2e

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// liveRepo is a private, throwaway repository TestLive creates, sets up branches & pull requests in, & deletes when the
// test ends.
type liveRepo struct {
	t           *testing.T
	gh          *github.Client
	owner, name string
	prefix      string
	tip, tree   string
}

// liveScopes are the scopes a classic token needs for TestLive: to create the repository, write to it & delete it.
var liveScopes = []string{"repo", "delete_repo"}

// TestLive runs every export against a real repository, to check what the fake can only assume. It is skipped unless
// DOUP_TEST_GITHUB_TOKEN is set, to a token that can create & delete repositories of its user, &
// DOUP_TEST_GITHUB_API_URL may point it at a GitHub Enterprise Server. See README.md.
func TestLive(t *testing.T) {
	token := os.Getenv("DOUP_TEST_GITHUB_TOKEN")
	if token == "" {
		t.Skip("set DOUP_TEST_GITHUB_TOKEN to run against a real, throwaway repository")
	}
	apiURL := os.Getenv("DOUP_TEST_GITHUB_API_URL")
	// Allows for the clocks of this machine & GitHub's differing a little.
	started := time.Now().Add(-time.Minute)
	live := newLiveRepo(t, token, apiURL)

	// The branches every check below inspects or opens pull requests from.
	base := live.branch("base", live.tip)
	normal := live.branch("normal", live.commit("normal", "bot@doup.dev", live.tip, true))
	live.branch("pre-x", live.tip)
	live.branch("prex", live.tip)
	orphan := live.branch("orphan", live.commit("orphan", "bot@doup.dev", "", false))
	many := live.tip
	for i := range 120 {
		email := "bot@doup.dev"
		if i == 60 {
			email = "dev@acme.com"
		}
		many = live.commit(fmt.Sprintf("many %d", i), email, many, false)
	}
	live.branch("many", many)
	behind := live.branch("behind", live.commit("behind", "bot@doup.dev", live.parentOf(live.tip), true))
	merged := live.branch("merged", live.commit("merged", "bot@doup.dev", live.tip, true))
	mergedPR := live.openPR(merged, base)
	live.merge(mergedPR)
	declined := live.branch("declined", live.commit("declined", "bot@doup.dev", live.tip, true))
	declinedPR := live.openPR(declined, base)

	env := map[string]string{"GITHUB_REPOSITORY": live.owner + "/" + live.name, "GITHUB_TOKEN": token}
	if apiURL != "" {
		env["GITHUB_API_URL"] = apiURL
	}
	plugin := start(t, env)
	ctx := t.Context()

	t.Run("pull requests", func(t *testing.T) {
		c := doupplugin.PullRequestContent{
			BaseBranch: base, Title: "doup live test", Body: strings.Repeat("é", 70_000),
			Version: "1.4.0", Fingerprint: "live",
		}
		created, err := plugin.CreatePr(ctx, doupplugin.CreatePrParams{HeadBranch: normal, Content: c})
		require.NoError(t, err)
		assert.Equal(t, normal, created.HeadBranch)
		assert.Equal(t, "1.4.0", created.Version)
		pr, _, err := live.gh.PullRequests.Get(ctx, live.owner, live.name, int(created.Number))
		require.NoError(t, err)
		assert.LessOrEqual(t, utf8.RuneCountInString(pr.GetBody()), 65_536, "the maximal body is accepted")

		c.Version, c.Fingerprint, c.Body = "1.5.0", "live2", "updated"
		updated, err := plugin.UpdatePr(ctx, doupplugin.UpdatePrParams{Number: created.Number, Content: c})
		require.NoError(t, err)
		assert.Equal(t, "1.5.0", updated.Version)

		open, err := plugin.ListOpenPrs(ctx, doupplugin.ListOpenPrsParams{HeadBranchPrefix: live.prefix})
		require.NoError(t, err)
		assert.ElementsMatch(t, []int64{created.Number, int64(declinedPR)}, numbers(open))

		_, err = plugin.ClosePr(ctx, doupplugin.ClosePrParams{Number: int64(declinedPR), Comment: ptr("declined")})
		require.NoError(t, err)
		closed, err := plugin.ListClosedPrs(ctx, doupplugin.ListClosedPrsParams{HeadBranches: []string{declined, merged}})
		require.NoError(t, err)
		assert.Equal(t, []int64{int64(declinedPR)}, numbers(closed), "merged pull requests are left out")

		recent, err := plugin.ListNewPrs(ctx, doupplugin.ListNewPrsParams{
			HeadBranchPrefix: live.prefix, Since: started.UTC().Format(time.RFC3339),
		})
		require.NoError(t, err)
		assert.ElementsMatch(t, []int64{created.Number, int64(declinedPR), int64(mergedPR)}, numbers(recent),
			"open, closed & merged pull requests are all new")

		_, err = plugin.ClosePr(ctx, doupplugin.ClosePrParams{Number: created.Number})
		require.NoError(t, err)
	})

	t.Run("branches", func(t *testing.T) {
		inspected, err := plugin.InspectBranches(ctx, doupplugin.InspectBranchesParams{HeadBranchPrefix: live.prefix})
		require.NoError(t, err)
		assert.Equal(t, live.tip, inspected.DefaultTip)

		require.NotNil(t, branchNamed(t, inspected, normal).Comparison)
		assert.Equal(t, []string{"bot@doup.dev"}, branchNamed(t, inspected, normal).Comparison.Authors)
		assert.False(t, branchNamed(t, inspected, normal).Comparison.Behind)
		assert.Nil(t, branchNamed(t, inspected, orphan).Comparison, "unrelated histories")
		manyBranch := branchNamed(t, inspected, live.prefix+"many")
		require.NotNil(t, manyBranch.Comparison, "120 commits are paged through")
		assert.Equal(t, []string{"bot@doup.dev", "dev@acme.com"}, manyBranch.Comparison.Authors)
		assert.True(t, branchNamed(t, inspected, behind).Comparison.Behind)

		prefixed, err := plugin.InspectBranches(ctx, doupplugin.InspectBranchesParams{
			HeadBranchPrefix: live.prefix + "pre-",
		})
		require.NoError(t, err)
		names := []string{}
		for _, branch := range prefixed.Branches {
			names = append(names, branch.Name)
		}
		assert.Equal(t, []string{live.prefix + "pre-x"}, names)
	})
}

func newLiveRepo(t *testing.T, token, apiURL string) *liveRepo {
	opts := []github.ClientOptionsFunc{github.WithAuthToken(token)}
	if apiURL != "" {
		base := strings.TrimSuffix(apiURL, "/") + "/"
		opts = append(opts, github.WithURLs(&base, &base))
	}
	gh, err := github.NewClient(opts...)
	require.NoError(t, err)
	ctx := t.Context()

	// A classic token says its scopes, so a missing one fails the test before anything is created. A fine-grained
	// token doesn't, & needs Administration, Contents & Pull requests (read & write) on all its repositories.
	user, resp, err := gh.Users.Get(ctx, "")
	require.NoError(t, err)
	if header := resp.Header.Get("X-OAuth-Scopes"); header != "" {
		scopes := strings.Split(strings.ReplaceAll(header, " ", ""), ",")
		for _, scope := range liveScopes {
			require.Contains(t, scopes, scope, "DOUP_TEST_GITHUB_TOKEN needs the %v scopes", liveScopes)
		}
	}

	live := &liveRepo{
		t: t, gh: gh, owner: user.GetLogin(),
		name:   fmt.Sprintf("doup-live-test-%d", time.Now().UnixNano()),
		prefix: "doup/",
	}
	_, _, err = gh.Repositories.Create(ctx, "", github.CreateRepositoryRequest{
		Name:        live.name,
		Description: ptr("A throwaway repository for doup_platform_github's live test, deleted when it ends."),
		Private:     ptr(true),
		AutoInit:    ptr(true),
	})
	require.NoError(t, err)
	t.Cleanup(live.delete)

	// GitHub creates the repository's first commit asynchronously.
	var defaultBranch string
	require.Eventually(t, func() bool {
		repo, _, err := gh.Repositories.Get(ctx, live.owner, live.name)
		if err != nil || repo.GetDefaultBranch() == "" {
			return false
		}
		defaultBranch = repo.GetDefaultBranch()
		_, _, err = gh.Git.GetRef(ctx, live.owner, live.name, "heads/"+defaultBranch)
		return err == nil
	}, time.Minute, time.Second, "the new repository never got its first commit")

	// A second commit, so a branch can be made behind the default branch's tip.
	second, _, err := gh.Repositories.CreateFile(ctx, live.owner, live.name, "second.txt",
		&github.RepositoryContentFileOptions{Message: ptr("second"), Content: []byte("second\n")})
	require.NoError(t, err)
	live.tip = second.GetSHA()
	live.tree = second.GetTree().GetSHA()
	return live
}

// commit makes a commit authored by email on parent, or with no parent when it is "". It changes a file when change
// is set, & otherwise keeps the default tip's tree.
func (l *liveRepo) commit(message, email, parent string, change bool) string {
	ctx := l.t.Context()
	tree := l.tree
	if change {
		created, _, err := l.gh.Git.CreateTree(ctx, l.owner, l.name, l.tree, []*github.TreeEntry{{
			Path: ptr(strings.TrimSuffix(l.prefix, "/") + "-" + message + ".txt"), Mode: ptr("100644"),
			Type: ptr("blob"), Content: ptr(message),
		}})
		require.NoError(l.t, err)
		tree = created.GetSHA()
	}
	commit := github.Commit{
		Message: &message,
		Tree:    &github.Tree{SHA: &tree},
		Author: &github.CommitAuthor{
			Name:  ptr("doup live test"),
			Email: &email,
			Date:  &github.Timestamp{Time: time.Now()},
		},
	}
	if parent != "" {
		commit.Parents = []*github.Commit{{SHA: &parent}}
	}
	created, _, err := l.gh.Git.CreateCommit(ctx, l.owner, l.name, commit, nil)
	require.NoError(l.t, err)
	return created.GetSHA()
}

func (l *liveRepo) parentOf(sha string) string {
	commit, _, err := l.gh.Git.GetCommit(l.t.Context(), l.owner, l.name, sha)
	require.NoError(l.t, err)
	require.NotEmpty(l.t, commit.Parents)
	return commit.Parents[0].GetSHA()
}

// branch makes the branch prefix+name at sha, & returns its full name.
func (l *liveRepo) branch(name, sha string) string {
	full := l.prefix + name
	_, _, err := l.gh.Git.CreateRef(l.t.Context(), l.owner, l.name, github.CreateRef{Ref: "refs/heads/" + full, SHA: sha})
	require.NoError(l.t, err)
	return full
}

func (l *liveRepo) openPR(head, base string) int {
	pr, _, err := l.gh.PullRequests.Create(l.t.Context(), l.owner, l.name, github.CreatePullRequest{
		Title: ptr("doup live test: " + head), Head: head, Base: base,
	})
	require.NoError(l.t, err)
	return pr.GetNumber()
}

// merge merges a pull request, trying again while GitHub works out whether it can be merged.
func (l *liveRepo) merge(number int) {
	var err error
	for range 10 {
		if _, _, err = l.gh.PullRequests.Merge(l.t.Context(), l.owner, l.name, number, "", nil); err == nil {
			return
		}
		time.Sleep(2 * time.Second)
	}
	require.NoError(l.t, err)
}

// delete deletes the repository, & everything made in it, even when the test failed.
func (l *liveRepo) delete() {
	if _, err := l.gh.Repositories.Delete(context.Background(), l.owner, l.name); err != nil {
		l.t.Errorf("deleting the throwaway repository %s/%s, delete it by hand: %v", l.owner, l.name, err)
	}
}
