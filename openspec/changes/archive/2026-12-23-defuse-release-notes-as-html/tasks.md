## 1. Implementation

- [x] 1.1 `src/neutralize.go`: render notes with goldmark & defuse the HTML tree (marks, issue addresses, dropped
      comments & non-markup elements, one line)
- [x] 1.2 `src/content.go`: `noteBody` shows neutralised notes, or no notes when nothing of them shows
- [x] 1.3 `lib.go`: re-export `NeutralizeReleaseNotes`
- [x] 1.4 Add goldmark & `golang.org/x/net` to `doup_core`, & run `task tidy`

## 2. Tests

- [x] 2.1 `src/neutralize_test.go`: every input found by PR #91's reviews leaves nothing live, keeps code & link
      addresses, & stays one block
- [x] 2.2 `tests/e2e/render_test.go`: GitHub's markdown API links mentions & references in hostile notes as written, &
      nothing in them neutralised
