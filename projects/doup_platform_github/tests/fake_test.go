package tests

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeToken is the token every test plugin is configured with.
const fakeToken = "fake-token-0123456789abcdefghijklmnopqrstu"

// fakeGitHub is an in-memory fake of the GitHub endpoints the plugin uses, for the repository acme/app. It holds refs,
// pull requests & canned comparisons, records every request & the peak in flight, & can be told to answer requests
// any way a test needs through intercept.
type fakeGitHub struct {
	t      *testing.T
	server *httptest.Server
	// prefix is where the API is served, eg: "/api/v3" for a GitHub Enterprise Server.
	prefix string

	mu            sync.Mutex
	defaultBranch string
	// empty makes the repository have no commits.
	empty bool
	// refs are the branches, by name, & their tips.
	refs map[string]string
	prs  []*fakePR
	// locked are the pull requests whose conversation is locked.
	locked map[int]bool
	// comments are the comments posted, by pull request.
	comments map[int][]string
	// comparisons are by "<base>...<head>". A missing one is answered 404, as for unrelated histories.
	comparisons map[string]fakeComparison
	// onCompare is called before each compare is answered.
	onCompare func(base, head string)
	// intercept, when set, may answer a request itself, returning true when it did.
	intercept func(w http.ResponseWriter, r *http.Request) bool
	// delay holds every request this long, to see how many are in flight.
	delay time.Duration

	requests       []*http.Request
	inFlight, peak int
}

type fakePR struct {
	Number               int
	Head, HeadRepo, Base string
	Title, Body, State   string
	Merged               bool
}

// fakeComparison is what comparing a branch to the default branch finds. Emails are the authors of its own commits,
// "" for one without an email. Total, when set, is the count GitHub claims, otherwise len(Emails).
type fakeComparison struct {
	BehindBy int
	Emails   []string
	Total    int
}

func newFakeGitHub(t *testing.T, prefix string) *fakeGitHub {
	f := &fakeGitHub{
		t:             t,
		prefix:        prefix,
		defaultBranch: "main",
		refs:          map[string]string{"main": sha("main")},
		locked:        map[int]bool{},
		comments:      map[int][]string{},
		comparisons:   map[string]fakeComparison{},
	}
	f.server = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.server.Close)
	return f
}

func (f *fakeGitHub) url() string { return f.server.URL + f.prefix }

// sha is a made up, but well formed, commit ID for name.
func sha(name string) string {
	return fmt.Sprintf("%040x", []byte(name))[:40]
}

func (f *fakeGitHub) addPR(pr fakePR) *fakePR {
	f.mu.Lock()
	defer f.mu.Unlock()
	if pr.Number == 0 {
		pr.Number = len(f.prs) + 1
	}
	if pr.HeadRepo == "" {
		pr.HeadRepo = "acme/app"
	}
	if pr.Base == "" {
		pr.Base = "main"
	}
	if pr.State == "" {
		pr.State = "open"
	}
	f.prs = append(f.prs, &pr)
	return &pr
}

func (f *fakeGitHub) pr(number int) *fakePR {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, pr := range f.prs {
		if pr.Number == number {
			copied := *pr
			return &copied
		}
	}
	return nil
}

// addBranch adds a branch at a tip of its own, which compares to the default branch's tip as comparison. A nil
// comparison is answered 404, as for unrelated histories.
func (f *fakeGitHub) addBranch(name string, comparison *fakeComparison) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refs[name] = sha(name)
	if comparison != nil {
		f.comparisons[f.refs[f.defaultBranch]+"..."+sha(name)] = *comparison
	}
}

// update changes the fake under its lock, as its handlers run concurrently with the test.
func (f *fakeGitHub) update(change func(f *fakeGitHub)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change(f)
}

// commentsOn are the comments posted on pull request number.
func (f *fakeGitHub) commentsOn(number int) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.comments[number])
}

// recorded are the requests the fake has answered, or intercepted.
func (f *fakeGitHub) recorded() []*http.Request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.requests)
}

func (f *fakeGitHub) peakInFlight() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.peak
}

var (
	repoPath        = regexp.MustCompile(`^/repos/([^/]+)/([^/]+)$`)
	refPath         = regexp.MustCompile(`^/repos/acme/app/git/ref/heads/(.+)$`)
	matchingRefPath = regexp.MustCompile(`^/repos/acme/app/git/matching-refs/heads/(.*)$`)
	comparePath     = regexp.MustCompile(`^/repos/acme/app/compare/([^.]+)\.\.\.(.+)$`)
	pullsPath       = regexp.MustCompile(`^/repos/acme/app/pulls$`)
	pullPath        = regexp.MustCompile(`^/repos/acme/app/pulls/(\d+)$`)
	commentsPath    = regexp.MustCompile(`^/repos/acme/app/issues/(\d+)/comments$`)
)

func (f *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.requests = append(f.requests, r.Clone(r.Context()))
	f.inFlight++
	f.peak = max(f.peak, f.inFlight)
	delay, intercept := f.delay, f.intercept
	f.mu.Unlock()
	defer func() {
		f.mu.Lock()
		f.inFlight--
		f.mu.Unlock()
	}()
	time.Sleep(delay)
	if intercept != nil && intercept(w, r) {
		return
	}

	path, ok := strings.CutPrefix(r.URL.Path, f.prefix)
	if !ok {
		f.answer(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch {
	case r.Method == http.MethodGet && repoPath.MatchString(path):
		m := repoPath.FindStringSubmatch(path)
		if m[1] != "acme" || m[2] != "app" {
			f.answer(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
			return
		}
		f.answer(w, http.StatusOK, map[string]any{"full_name": "acme/app", "default_branch": f.defaultBranch})
	case r.Method == http.MethodGet && refPath.MatchString(path):
		f.getRef(w, refPath.FindStringSubmatch(path)[1])
	case r.Method == http.MethodGet && matchingRefPath.MatchString(path):
		f.matchingRefs(w, matchingRefPath.FindStringSubmatch(path)[1])
	case r.Method == http.MethodGet && comparePath.MatchString(path):
		m := comparePath.FindStringSubmatch(path)
		f.compare(w, r, m[1], m[2])
	case r.Method == http.MethodGet && pullsPath.MatchString(path):
		f.listPRs(w, r)
	case r.Method == http.MethodPost && pullsPath.MatchString(path):
		f.createPR(w, r)
	case r.Method == http.MethodPatch && pullPath.MatchString(path):
		number, _ := strconv.Atoi(pullPath.FindStringSubmatch(path)[1])
		f.editPR(w, r, number)
	case r.Method == http.MethodPost && commentsPath.MatchString(path):
		number, _ := strconv.Atoi(commentsPath.FindStringSubmatch(path)[1])
		f.comment(w, r, number)
	default:
		f.t.Errorf("the fake GitHub doesn't serve %s %s", r.Method, r.URL.Path)
		f.answer(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
	}
}

func (f *fakeGitHub) answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func (f *fakeGitHub) getRef(w http.ResponseWriter, branch string) {
	if f.empty {
		f.answer(w, http.StatusConflict, map[string]any{"message": "Git Repository is empty."})
		return
	}
	tip, ok := f.refs[branch]
	if !ok {
		f.answer(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	f.answer(w, http.StatusOK, refJSON(branch, tip))
}

func refJSON(branch, tip string) map[string]any {
	return map[string]any{"ref": "refs/heads/" + branch, "object": map[string]any{"type": "commit", "sha": tip}}
}

func (f *fakeGitHub) matchingRefs(w http.ResponseWriter, prefix string) {
	if f.empty {
		f.answer(w, http.StatusConflict, map[string]any{"message": "Git Repository is empty."})
		return
	}
	refs := []any{}
	for _, name := range slices.Sorted(maps.Keys(f.refs)) {
		if strings.HasPrefix(name, prefix) {
			refs = append(refs, refJSON(name, f.refs[name]))
		}
	}
	f.answer(w, http.StatusOK, refs)
}

func (f *fakeGitHub) compare(w http.ResponseWriter, r *http.Request, base, head string) {
	if f.onCompare != nil {
		f.mu.Unlock()
		f.onCompare(base, head)
		f.mu.Lock()
	}
	comparison, ok := f.comparisons[base+"..."+head]
	if !ok {
		f.answer(w, http.StatusNotFound, map[string]any{
			"message": fmt.Sprintf("No common ancestor between %s and %s.", base, head),
		})
		return
	}
	total := comparison.Total
	if total == 0 {
		total = len(comparison.Emails)
	}
	page, perPage := pageOf(r)
	commits := []any{}
	for _, email := range paginate(w, r, comparison.Emails, page, perPage) {
		author := map[string]any{"name": "someone"}
		if email != "" {
			author["email"] = email
		}
		commits = append(commits, map[string]any{"commit": map[string]any{"author": author}})
	}
	f.answer(w, http.StatusOK, map[string]any{
		"status": "diverged", "behind_by": comparison.BehindBy, "ahead_by": total, "total_commits": total,
		"base_commit": map[string]any{"sha": base}, "commits": commits,
	})
}

func (f *fakeGitHub) listPRs(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	state := query.Get("state")
	var matching []*fakePR
	for _, pr := range slices.Backward(f.prs) { // Newest first, as GitHub sorts by default.
		if state != "all" && pr.State != state {
			continue
		}
		if head := query.Get("head"); head != "" {
			owner, branch, _ := strings.Cut(head, ":")
			if !strings.HasPrefix(pr.HeadRepo, owner+"/") || pr.Head != branch {
				continue
			}
		}
		matching = append(matching, pr)
	}
	page, perPage := pageOf(r)
	out := []any{}
	for _, pr := range paginate(w, r, matching, page, perPage) {
		out = append(out, f.prJSON(pr))
	}
	f.answer(w, http.StatusOK, out)
}

func (f *fakeGitHub) createPR(w http.ResponseWriter, r *http.Request) {
	var req struct{ Title, Head, Base, Body string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.answer(w, http.StatusBadRequest, map[string]any{"message": "Problems parsing JSON"})
		return
	}
	for _, pr := range f.prs {
		if pr.State == "open" && pr.Head == req.Head && pr.HeadRepo == "acme/app" {
			f.answer(w, http.StatusUnprocessableEntity, map[string]any{
				"message": "Validation Failed",
				"errors": []any{map[string]any{
					"resource": "PullRequest", "code": "custom",
					"message": "A pull request already exists for acme:" + req.Head + ".",
				}},
			})
			return
		}
	}
	if len(req.Body) > 65_536*4 || len([]rune(req.Body)) > 65_536 {
		f.answer(w, http.StatusUnprocessableEntity, map[string]any{
			"message": "Validation Failed",
			"errors":  []any{map[string]any{"message": "body is too long (maximum is 65536 characters)"}},
		})
		return
	}
	pr := &fakePR{
		Number: len(f.prs) + 1, Head: req.Head, HeadRepo: "acme/app", Base: req.Base, Title: req.Title,
		Body: req.Body, State: "open",
	}
	f.prs = append(f.prs, pr)
	f.answer(w, http.StatusCreated, f.prJSON(pr))
}

func (f *fakeGitHub) editPR(w http.ResponseWriter, r *http.Request, number int) {
	var req struct {
		Title, Body, State *string
		Base               *string
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.answer(w, http.StatusBadRequest, map[string]any{"message": "Problems parsing JSON"})
		return
	}
	for _, pr := range f.prs {
		if pr.Number != number {
			continue
		}
		if req.Title != nil {
			pr.Title = *req.Title
		}
		if req.Body != nil {
			pr.Body = *req.Body
		}
		if req.Base != nil {
			pr.Base = *req.Base
		}
		if req.State != nil {
			pr.State = *req.State
		}
		f.answer(w, http.StatusOK, f.prJSON(pr))
		return
	}
	f.answer(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
}

func (f *fakeGitHub) comment(w http.ResponseWriter, r *http.Request, number int) {
	if f.locked[number] {
		f.answer(w, http.StatusForbidden, map[string]any{"message": "Unable to create comment because issue is locked."})
		return
	}
	var req struct{ Body string }
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		f.answer(w, http.StatusBadRequest, map[string]any{"message": "Problems parsing JSON"})
		return
	}
	f.comments[number] = append(f.comments[number], req.Body)
	f.answer(w, http.StatusCreated, map[string]any{"body": req.Body})
}

func (f *fakeGitHub) prJSON(pr *fakePR) map[string]any {
	out := map[string]any{
		"number":   pr.Number,
		"html_url": fmt.Sprintf("https://github.com/acme/app/pull/%d", pr.Number),
		"state":    pr.State,
		"title":    pr.Title,
		"body":     pr.Body,
		"head":     map[string]any{"ref": pr.Head, "repo": map[string]any{"full_name": pr.HeadRepo}},
		"base":     map[string]any{"ref": pr.Base},
	}
	if pr.Merged {
		out["merged_at"] = "2026-12-01T00:00:00Z"
	}
	return out
}

func pageOf(r *http.Request) (page, perPage int) {
	page, _ = strconv.Atoi(r.URL.Query().Get("page"))
	perPage, _ = strconv.Atoi(r.URL.Query().Get("per_page"))
	return max(page, 1), min(max(perPage, 1), 100)
}

// paginate returns items' page, & links the next page as GitHub does.
func paginate[T any](w http.ResponseWriter, r *http.Request, items []T, page, perPage int) []T {
	start := min((page-1)*perPage, len(items))
	end := min(start+perPage, len(items))
	if end < len(items) {
		next := *r.URL
		query := next.Query()
		query.Set("page", strconv.Itoa(page+1))
		next.RawQuery = query.Encode()
		w.Header().Set("Link", fmt.Sprintf(`<http://%s%s>; rel="next"`, r.Host, next.RequestURI()))
	}
	return items[start:end]
}
