package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v93/github"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func ghPr(number int, head, repo string, merged bool) map[string]any {
	pr := map[string]any{
		"number":   number,
		"html_url": fmt.Sprintf("https://github.com/acme/app/pull/%d", number),
		"head":     map[string]any{"ref": head, "repo": nil},
		"base":     map[string]any{"ref": "main"},
		"body":     "<!-- doup:version=1.4.0 -->\n<!-- doup:fingerprint=abc -->",
	}
	if repo != "" {
		pr["head"].(map[string]any)["repo"] = map[string]any{"full_name": repo}
	}
	if merged {
		pr["merged_at"] = "2026-12-01T00:00:00Z"
	}
	return pr
}

func TestToPullRequest(t *testing.T) {
	var pr github.PullRequest
	raw, _ := json.Marshal(ghPr(12, "doup/cargo/serde", "acme/app", false))
	require.NoError(t, json.Unmarshal(raw, &pr))
	assert.Equal(t, doupplugin.PullRequest{
		Number: 12, URL: "https://github.com/acme/app/pull/12", HeadBranch: "doup/cargo/serde", BaseBranch: "main",
		Version: "1.4.0", Fingerprint: "abc",
	}, toPullRequest(&pr))
}

func TestListOpenPrsLeavesOutForks(t *testing.T) {
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode([]any{
			ghPr(1, "doup/cargo/serde", "fork/app", false),
			ghPr(2, "doup/cargo/serde-json", "ACME/App", false),
			ghPr(3, "doup/cargo/x", "", false), // A deleted fork.
			ghPr(4, "feature/x", "acme/app", false),
		})
	}), nil)
	prs, err := p.ListOpenPrs(t.Context(), doupplugin.ListOpenPrsParams{HeadBranchPrefix: "doup/"})
	require.NoError(t, err)
	require.Len(t, prs, 1)
	assert.Equal(t, int64(2), prs[0].Number)
}

func TestListClosedPrsKeepsUnmergedInOrder(t *testing.T) {
	var mu sync.Mutex
	var heads []string
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		head := r.URL.Query().Get("head")
		mu.Lock()
		heads = append(heads, head)
		mu.Unlock()
		assert.Equal(t, "closed", r.URL.Query().Get("state"))
		branch := strings.TrimPrefix(head, "acme:")
		switch branch {
		case "doup/a":
			_ = json.NewEncoder(w).Encode([]any{ghPr(10, branch, "acme/app", true), ghPr(9, branch, "acme/app", false)})
		case "doup/b":
			_ = json.NewEncoder(w).Encode([]any{ghPr(8, branch, "acme/app", false), ghPr(7, branch+"x", "acme/app", false)})
		}
	}), nil)
	prs, err := p.ListClosedPrs(t.Context(), doupplugin.ListClosedPrsParams{
		HeadBranches: []string{"doup/a", "doup/b", "doup/a"},
	})
	require.NoError(t, err)
	numbers := []int64{}
	for _, pr := range prs {
		numbers = append(numbers, pr.Number)
	}
	assert.Equal(t, []int64{9, 8}, numbers)
	assert.ElementsMatch(t, []string{"acme:doup/a", "acme:doup/b"}, heads)
}

func TestListClosedPrsWithoutBranches(t *testing.T) {
	p, _ := testPlugin(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("no request should reach GitHub")
	}), nil)
	prs, err := p.ListClosedPrs(t.Context(), doupplugin.ListClosedPrsParams{HeadBranches: []string{}})
	require.NoError(t, err)
	assert.NotNil(t, prs)
	assert.Empty(t, prs)
}

func TestClosePrTruncatesItsComment(t *testing.T) {
	var comment string
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			var body struct{ Body string }
			raw, _ := io.ReadAll(r.Body)
			require.NoError(t, json.Unmarshal(raw, &body))
			comment = body.Body
			_, _ = w.Write([]byte(`{}`))
			return
		}
		_ = json.NewEncoder(w).Encode(ghPr(12, "doup/a", "acme/app", false))
	}), nil)
	long := strings.Repeat("é", 70_000)
	_, err := p.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: 12, Comment: &long})
	require.NoError(t, err)
	assert.Equal(t, maxBodyRunes, utf8.RuneCountInString(comment))
	assert.True(t, strings.HasSuffix(comment, truncatedNote))
}

func TestClosePrLeavesItOpenWhenTheCommentFails(t *testing.T) {
	var methods []string
	p, _ := testPlugin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method)
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte(`{"message":"Unable to create comment because issue is locked."}`))
	}), nil)
	comment := "Superseded by #13"
	_, err := p.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: 12, Comment: &comment})
	require.ErrorIs(t, err, doupplugin.ErrHTTP)
	assert.Equal(t, []string{"POST"}, methods)
}

func TestPullRequestNumbersMustBePositive(t *testing.T) {
	p, _ := testPlugin(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("no request should reach GitHub")
	}), nil)
	_, err := p.UpdatePr(t.Context(), doupplugin.UpdatePrParams{Number: 0, Content: validContent()})
	require.ErrorIs(t, err, doupplugin.ErrInvalidInput)
	_, err = p.ClosePr(t.Context(), doupplugin.ClosePrParams{Number: -1})
	require.ErrorIs(t, err, doupplugin.ErrInvalidInput)
}
