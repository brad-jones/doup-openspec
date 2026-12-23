## Context

doup's pull request bodies embed upstream release notes, which mention users & reference issues (#90). Renovate breaks
mentions with regular expressions & sends link addresses via `redirect.github.com`. Dependabot edits the text & link
nodes of a CommonMark tree & posts the tree rendered as HTML. An earlier attempt (PR #91) spliced edits into the notes
as written, & every review found another way GitHub read the notes differently.

## Decisions

- Notes are rendered to HTML with goldmark & defused as an HTML tree, & that HTML is what is posted
  ([ADR-0059](../../../../docs/decisions/0059-render-release-notes-to-html-and-defuse-the-html-tree-before-posting-them.md)).
- goldmark renders with GFM, raw HTML kept (it is defused like the rest) & hard line breaks, as GitHub shows a pull
  request body.
- The tree is walked once: text outside `<pre>` & `<code>` gets a zero width space before the last character of every
  `@` + letter or digit, `#` + digit & `GH-` + digit. Every attribute's GitHub issue, pull request & discussion
  addresses go via `redirect.github.com`. Such an address in text outside a link becomes a link to its redirect, as
  GitHub takes an issue's address in text as a reference whatever its host (found by checking with GitHub's renderer).
- Comments are dropped, so notes can't hold a marker the GitHub platform plugin reads back, as are elements whose
  content isn't parsed as markup (`<script>`, `<style>`, `<plaintext>`, `<xmp>`, `<template>`, …).
- The result is one `<div>` on one line, newlines written as `&#10;`, so it is a single HTML block: no blank line ends
  it & no line of it can open a fence. An apostrophe is written as itself, as every attribute is quoted with `"`.
- A note of which nothing shows (eg: only a comment) is shown as having no notes.
- `doupcore.NeutralizeReleaseNotes` re-exports the function, only so `tests/e2e` can use it through the public API.

## Risks

- A `#123` that isn't a reference (eg: a colour) & an email address in text gain an invisible character. Accepted.
- HTML is about twice the size of its markdown, so fewer notes fit in a body before older ones become links.
- goldmark decides how notes look, eg: GitHub's alert blocks in notes become plain quotes.
- A kind of reference GitHub adds later would get through until a rule is added. The end to end test checks with
  GitHub's own renderer, so it would notice a change in how GitHub marks what it links.

## Migration Plan

Revert the change.
