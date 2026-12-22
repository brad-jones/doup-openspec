## Context

Renovate inserts `&#8203;` after `@` & rewrites github.com links to a redirect host. Dependabot's
`LinkAndMentionSanitizer` turns mentions into profile links, rewrites issue & pull request links to a redirect host &
defuses `owner/repo#n`.

## Decisions

- A literal zero width space is inserted after `@` & `#`, as it also works inside code spans, unlike an HTML entity.
  Text still reads as written.
- Mentions inside words, email addresses, code-ish `` `@x` `` & HTML entities are left alone.
- Issue & pull request addresses are rewritten to `redirect.github.com`, which GitHub doesn't count as a reference.
- Applied once, where a note's body is rendered, so every body is covered.

## Risks

- A `#123` that isn't a reference (eg: a colour) gains an invisible character. Accepted.

## Migration Plan

Revert the change.
