package main

import (
	"encoding/json"
	"net/http"
	"testing"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func commits(emails ...string) []*github.RepositoryCommit {
	out := make([]*github.RepositoryCommit, 0, len(emails))
	for _, email := range emails {
		commit := &github.RepositoryCommit{Commit: &github.Commit{Author: &github.CommitAuthor{}}}
		if email != "" {
			commit.Commit.Author.Email = &email
		}
		out = append(out, commit)
	}
	return out
}

func TestFoldSortsAndDeduplicatesAuthors(t *testing.T) {
	assert.Equal(t, &doupplugin.BranchComparison{Authors: []string{"bot@doup.dev", "dev@acme.com"}, Behind: true},
		fold(2, 3, commits("dev@acme.com", "bot@doup.dev", "bot@doup.dev")))
}

func TestFoldNoCommits(t *testing.T) {
	comparison := fold(0, 0, nil)
	require.NotNil(t, comparison)
	assert.NotNil(t, comparison.Authors)
	assert.Empty(t, comparison.Authors)
	assert.False(t, comparison.Behind)
}

func TestFoldIsNullWhenItCantBeTrusted(t *testing.T) {
	assert.Nil(t, fold(0, 2, commits("bot@doup.dev", "")), "a commit without an author email")
	assert.Nil(t, fold(0, 3, commits("bot@doup.dev", "bot@doup.dev")), "fewer commits than counted")
	commit := &github.RepositoryCommit{}
	assert.Nil(t, fold(0, 1, []*github.RepositoryCommit{commit}), "a commit without an author")
}

func TestCompareThroughEveryPage(t *testing.T) {
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		page := r.URL.Query().Get("page")
		assert.Equal(t, "/repos/acme/app/compare/base...tip", r.URL.Path)
		assert.Equal(t, "100", r.URL.Query().Get("per_page"))
		nodes := []any{}
		email := "bot@doup.dev"
		if page == "2" {
			email = "dev@acme.com"
		} else {
			w.Header().Set("Link", `<`+"http://"+r.Host+r.URL.Path+`?page=2&per_page=100>; rel="next"`)
		}
		for range 100 {
			nodes = append(nodes, map[string]any{"commit": map[string]any{"author": map[string]any{"email": email}}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"total_commits": 200, "behind_by": 1, "commits": nodes})
	}), nil)
	comparison, err := p.compare(t.Context(), "base", "tip")
	require.NoError(t, err)
	assert.Equal(t, &doupplugin.BranchComparison{Authors: []string{"bot@doup.dev", "dev@acme.com"}, Behind: true},
		comparison)
}

func TestCompareUnrelatedHistories(t *testing.T) {
	p, _ := testPlugin(t, answer(404, nil, `{"message":"No common ancestor between base and tip."}`), nil)
	comparison, err := p.compare(t.Context(), "base", "tip")
	require.NoError(t, err)
	assert.Nil(t, comparison)
}

func TestMatchingBranchesFiltersByPrefix(t *testing.T) {
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/repos/acme/app/git/matching-refs/heads/doup/cargo-", r.URL.Path)
		ref := func(name, kind string) map[string]any {
			return map[string]any{"ref": name, "object": map[string]any{"type": kind, "sha": name + "-sha"}}
		}
		_ = json.NewEncoder(w).Encode([]any{
			ref("refs/heads/doup/cargo-serde", "commit"),
			ref("refs/heads/doup/cargo", "commit"),
			ref("refs/heads/doup/cargo-tag", "tag"),
		})
	}), nil)
	branches, err := p.matchingBranches(t.Context(), "doup/cargo-")
	require.NoError(t, err)
	assert.Equal(t, []doupplugin.RemoteBranch{{Name: "doup/cargo-serde", Tip: "refs/heads/doup/cargo-serde-sha"}},
		branches)
}
