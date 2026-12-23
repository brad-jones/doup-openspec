## Why

Release notes are copied verbatim from upstream into pull request bodies. Their `@user` mentions notify every named user
when a body is posted, & their `#123` references & issue addresses leave back links on upstream repositories (#90).
Renovate & Dependabot both defuse these before posting.

## What Changes

- Release notes shown in a pull request body are rendered to HTML & defused: mentions & references outside code are
  broken with a zero width space, GitHub issue, pull request & discussion addresses go via `redirect.github.com`, & code
  & other link addresses are left as written.
- A note's HTML can't run on: a fence, tag or comment it leaves open ends with the note, & comments & elements whose
  content isn't markup are dropped.
- The rest of the body stays markdown.

## Capabilities

### Modified Capabilities

- `core/pull-requests`: adds the requirement that release notes never mention or link back, & that each note is self
  contained.

## Impact

- `projects/doup_core/src/content.go`, where note bodies are rendered, & a new `src/neutralize.go`.
- `doupcore.NeutralizeReleaseNotes` in `lib.go`, so the end to end test can check notes through GitHub's renderer.
- New dependencies of `doup_core`: `github.com/yuin/goldmark` & `golang.org/x/net` (already indirect), both pure Go.
