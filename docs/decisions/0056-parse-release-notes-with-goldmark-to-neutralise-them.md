---
status: accepted
date: 2026-12-23
decision-makers: Brad Jones
tags:
  - tech-stack
  - pull-requests
---

# Parse release notes with goldmark to neutralise them

## Context and Problem Statement

Release notes are copied from upstream into pull request bodies. Posting them notifies every `@mentioned` user & leaves
back links on upstream repositories, so doup must break mentions & references (but not inside code, where GitHub acts on
nothing, & copied code must still run). Telling code from prose with regular expressions kept missing markdown rules
(fences, code span pairing, block boundaries, quotes, escapes). How should doup tell code from prose?

## Considered Options

- Parse the notes as markdown with [goldmark](https://github.com/yuin/goldmark), editing only the source ranges outside
  code
- Hand written scanners & regular expressions
- Neutralise everything, code included

## Decision Outcome

Chosen option: "goldmark", because it follows CommonMark & GFM, so code blocks & spans are found as GitHub finds them, &
it is pure Go, so the build stays CGO free. Dependabot takes the same approach with a markdown parser. Renovate takes
the simple one, a zero width space after every mention, & so breaks code too.

The parse is only used to find code; the notes are never re-rendered, so everything else stays byte for byte as written.

### Consequences

- Good, because mentions & references in prose are broken reliably, & code is left as written.
- Bad, because of a new dependency, used only in `doup_core`.
