## Why

Release notes are copied verbatim from upstream into pull request bodies. Their `@user` mentions notify every named user
when the body is posted, & their `#123` references & issue links leave back links on upstream repositories (#90).
Renovate & Dependabot both defuse these before posting.

## What Changes

- Release notes shown in a pull request body are neutralised: mentions & issue or pull request references are broken
  with a zero width space & GitHub issue or pull request addresses go via `redirect.github.com`.

## Capabilities

### Modified Capabilities

- `core/pull-requests`: adds the requirement that release notes never mention or link back.

## Impact

`projects/doup_core/src/content.go`, where note bodies are rendered.
