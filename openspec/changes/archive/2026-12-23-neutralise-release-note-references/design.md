## Context

Renovate inserts `&#8203;` after `@` & rewrites github.com links to a redirect host. Dependabot's
`LinkAndMentionSanitizer` turns mentions into profile links, rewrites issue & pull request links to a redirect host &
defuses `owner/repo#n`.

## Decisions

- A literal zero width space is inserted after `@` & `#`, so text still reads as written & no HTML entity is needed.
- Code blocks & code spans are left as written, as GitHub acts on nothing in them & copied code must still run. The
  notes are parsed with goldmark to find them
  ([ADR-0056](../../../../docs/decisions/0056-parse-release-notes-with-goldmark-to-neutralise-them.md)), & a fence left
  open at the end of the notes is closed, so it can't swallow what is posted after.
- Mentions inside words, email addresses & HTML entities are left alone.
- Issue & pull request addresses are rewritten to `redirect.github.com`, which GitHub doesn't count as a reference.
- Applied once, where a note's body is rendered, so every body is covered.

## Risks

- A `#123` that isn't a reference (eg: a colour) gains an invisible character. Accepted.

## Migration Plan

Revert the change.
