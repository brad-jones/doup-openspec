---
status: accepted
date: 2026-12-23
decision-makers: Brad Jones
tags:
  - tech-stack
  - pull-requests
---

# Render release notes to HTML & defuse the HTML tree before posting them

## Context and Problem Statement

Release notes are copied from upstream into the bodies of the pull requests doup opens. Posted as written, their `@user`
mentions notify every named user, & their `#123` references & issue addresses leave back links on upstream repositories
(#90). doup must break them, but not inside code, where GitHub acts on nothing & copied commands must still run, nor in
link addresses, which must still work.

A first attempt (PR #91) parsed the notes with goldmark only to find their code, scanned for link addresses & HTML tags
by hand, & spliced its edits into the notes as written. It went through ~30 review findings & every fix uncovered the
next. Any place where its reading of the notes differed from GitHub's was a live mention or a broken command. Those
places were open ended (fences, code span pairing, block boundaries, quotes, escapes, HTML blocks, link address forms),
& each exemption made to keep code or links intact was a new way for a mention to get through.

How should doup make release notes safe to post, without trying to read markdown exactly as GitHub does?

## Decision Drivers

- No mention or back link may get through. A cosmetic flaw is acceptable, a notification is not.
- Code & link addresses are left as written.
- The rest of the body stays the markdown doup writes. Only the notes, which doup didn't write, may change form.
- The build stays CGO free.

## Considered Options

- Render the notes to HTML with goldmark, defuse the HTML tree with `golang.org/x/net/html` & post that HTML
- Parse the notes with goldmark to find code, & splice edits into the notes as written (PR #91)
- Break every `@` & `#` with a zero width space wherever it is, code included
- Leave the notes out of the body, linking to them only

## Decision Outcome

Chosen option: "Render the notes to HTML & defuse the HTML tree", because what is posted is exactly the tree that was
defused, so there is no second reading by GitHub to disagree with. GitHub finds mentions & references in the text of the
HTML it renders, outside `<a>`, `<pre>` & `<code>`. In the tree that text is plain to see, code is its own elements &
link addresses are attributes, so a handful of rules replace the scanners:

- text outside `<pre>` & `<code>` has a zero width space put into every `@user`, `#123` & `GH-123`,
- the address of a GitHub issue, pull request or discussion in an attribute goes via `redirect.github.com`, which GitHub
  doesn't count as a reference, & one in text becomes a link there, as GitHub takes the address in text as a reference
  whatever its host,
- comments, & elements whose content isn't markup (`<script>`, `<plaintext>`, `<template>`…), are dropped, as GitHub
  strips them anyway,
- the result is one `<div>` on one line (newlines as `&#10;`), so it is a single HTML block that no blank line ends, &
  rendering balances every element, so nothing in a note can run on into the next.

Dependabot takes the same approach: it edits the text & link nodes of a CommonMark tree & posts the tree rendered as
HTML. Renovate uses regular expressions, & has fought leaked mentions & back links for years
([renovate#2554](https://github.com/renovatebot/renovate/issues/2554),
[renovate#14804](https://github.com/renovatebot/renovate/issues/14804)). Both send link addresses via
`redirect.github.com`.

We rejected "splice edits into the notes as written", because it depends on reading markdown & HTML exactly as GitHub
does, which no number of review rounds made it do.

We rejected "break every `@` & `#`", because invisible characters in copied commands (eg: `npm i @types/node`) fail in
ways that are hard to see.

We rejected "leave the notes out", because release notes are much of what makes an update pull request useful to review.

### Consequences

- Good, because mentions & references are broken, & code & link addresses left as written, by construction rather than
  by matching GitHub's markdown rules.
- Good, because a fence, tag or comment a note leaves open can't take in the end of its section or the next note.
- Bad, because the notes are HTML: they take about twice the bytes of their markdown, so fewer fit in a body, & are
  harder to read in the body's source & in a squash merge's commit message.
- Bad, because goldmark, not GitHub, decides how the notes look, eg: GitHub's alert blocks (`> [!NOTE]`) in notes show
  as plain quotes. doup's own alerts are markdown, & aren't affected.
- Bad, because the rules for text still follow what GitHub links today. A new kind of reference would need a new rule.
- Bad, because of two new dependencies of `doup_core`, both pure Go.

### Confirmation

`projects/doup_core/tests/e2e` renders hostile notes through GitHub's own markdown API, which links what GitHub would
act on without notifying anyone. It checks GitHub links mentions & references in the notes as written, so the check
means something, & none in the notes neutralised, with their code as written & every section intact.
