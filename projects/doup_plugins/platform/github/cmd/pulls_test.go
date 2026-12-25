package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	doupplugin "github.com/brad-jones/doup-openspec/projects/doup_plugin"
	"github.com/google/go-github/v94/github"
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

// ghNewPr is ghPr created at createdAt.
func ghNewPr(number int, head string, createdAt time.Time) map[string]any {
	pr := ghPr(number, head, "acme/app", false)
	pr["created_at"] = createdAt.Format(time.RFC3339)
	return pr
}

// newPrsServer serves pages of pull requests newest first, a Link to the next page on all but the last, counting the
// pages read & checking the listing's query.
func newPrsServer(t *testing.T, pages [][]any, read *atomic.Int32) http.Handler {
	t.Helper()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		assert.Equal(t, "all", q.Get("state"))
		assert.Equal(t, "created", q.Get("sort"))
		assert.Equal(t, "desc", q.Get("direction"))
		page := 1
		if q.Get("page") != "" {
			page, _ = strconv.Atoi(q.Get("page"))
		}
		read.Add(1)
		if page < len(pages) {
			w.Header().Set("Link", fmt.Sprintf(`<http://%s%s?page=%d&per_page=100>; rel="next"`, r.Host, r.URL.Path, page+1))
		}
		_ = json.NewEncoder(w).Encode(pages[page-1])
	})
}

// The "List new pull requests" scenarios.
func TestListNewPrs(t *testing.T) {
	since := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	numbers := func(prs []doupplugin.PullRequest) []int64 {
		out := []int64{}
		for _, pr := range prs {
			out = append(out, pr.Number)
		}
		return out
	}
	call := func(t *testing.T, pages [][]any) ([]doupplugin.PullRequest, int32) {
		t.Helper()
		var read atomic.Int32
		p, _ := testPlugin(t, newPrsServer(t, pages, &read), nil)
		prs, err := p.ListNewPrs(t.Context(), doupplugin.ListNewPrsParams{
			HeadBranchPrefix: "doup/", Since: since.Format(time.RFC3339),
		})
		require.NoError(t, err)
		return prs, read.Load()
	}

	t.Run("Stops at older pull requests", func(t *testing.T) {
		page := []any{
			ghNewPr(250, "doup/a", since.Add(30*time.Minute)),
			ghNewPr(249, "feature/x", since.Add(20*time.Minute)),
			ghNewPr(248, "doup/b", since.Add(10*time.Minute)),
		}
		for n := 247; n > 147; n-- {
			page = append(page, ghNewPr(n, "doup/old", since.Add(-time.Duration(250-n)*time.Minute)))
		}
		prs, read := call(t, [][]any{page[:100], page[100:]})
		assert.Equal(t, []int64{250, 248}, numbers(prs))
		assert.Equal(t, int32(1), read, "the second page isn't read")
	})

	t.Run("The hour spans pages", func(t *testing.T) {
		var all []any
		for n := 250; n > 100; n-- {
			all = append(all, ghNewPr(n, "doup/new", since.Add(time.Duration(n)*time.Second)))
		}
		for n := 100; n > 0; n-- {
			all = append(all, ghNewPr(n, "doup/old", since.Add(-time.Duration(101-n)*time.Minute)))
		}
		prs, read := call(t, [][]any{all[:100], all[100:200], all[200:]})
		assert.Len(t, prs, 150)
		assert.Equal(t, int64(250), prs[0].Number)
		assert.Equal(t, int64(101), prs[149].Number)
		assert.Equal(t, int32(2), read, "the third page isn't read")
	})

	t.Run("Merged, closed, forks & exactly at since", func(t *testing.T) {
		merged := ghNewPr(5, "doup/cargo/serde", since.Add(time.Minute))
		merged["merged_at"], merged["state"] = since.Add(2*time.Minute).Format(time.RFC3339), "closed"
		closed := ghNewPr(4, "doup/cargo/tokio", since.Add(time.Second))
		closed["state"] = "closed"
		fork := ghPr(3, "doup/cargo/x", "fork/app", false)
		fork["created_at"] = since.Add(time.Second).Format(time.RFC3339)
		exactly := ghNewPr(2, "doup/cargo/y", since)
		older := ghNewPr(1, "doup/cargo/z", since.Add(-time.Second))
		prs, _ := call(t, [][]any{{merged, closed, fork, exactly, older}})
		assert.Equal(t, []int64{5, 4, 2}, numbers(prs))
	})
}

func TestListNewPrsRejectsAnInvalidSince(t *testing.T) {
	p, _ := testPlugin(t, http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("no request should reach GitHub")
	}), nil)
	_, err := p.ListNewPrs(t.Context(), doupplugin.ListNewPrsParams{HeadBranchPrefix: "doup/", Since: "10:00"})
	require.ErrorIs(t, err, doupplugin.ErrInvalidInput)
}
