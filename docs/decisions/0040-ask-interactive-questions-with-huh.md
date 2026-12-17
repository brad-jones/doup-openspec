---
status: accepted
date: 2026-12-17
decision-makers: Brad Jones
tags:
  - tech-stack
  - cli
---

# Ask interactive questions with huh

## Context and Problem Statement

`doup init` is a guided onboarding: it asks which platform, repository, schedule, time zone, token & ecosystems to use,
with defaults, hints, single & multiple choice lists, validated text input, hidden input for a pasted token & a spinner
while it works. The Rust version built this with [cliclack](https://github.com/fadeevab/cliclack). Until now the Go CLI
has only ever asked one `[y/N]` question (`doup self-update`), on plain stdin & stderr.

What should doup's interactive questions be built with?

## Decision Drivers

- A polished, ergonomic terminal experience, consistent with the rest of the CLI, which is built on charm's fang &
  lipgloss v2 ([ADR-0003](0003-build-the-cli-with-cobra-and-fang.md)).
- Selects, multi-selects, validated inputs, confirms, hidden inputs & notes, without building them ourselves.
- Cancelling a question (Ctrl+C or Esc) must be distinguishable from an answer.
- Pure Go, so every build stays CGO free, on Linux, macOS & Windows
  ([ADR-0032](0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).
- Questions can be written to stderr, leaving stdout for reports.

## Considered Options

- [huh](https://github.com/charmbracelet/huh) v2 (`charm.land/huh/v2`)
- [survey](https://github.com/AlecAivazis/survey)
- Plain line prompts on stdin & stderr, extending `doup self-update`'s `[y/N]` question
- [bubbletea](https://github.com/charmbracelet/bubbletea) components of our own

## Decision Outcome

Chosen option: "huh v2", because it is charm's own forms library, styled with the same lipgloss v2 the CLI already
depends on through fang, & it has every kind of question `init` asks. It reports a cancelled form as
`huh.ErrUserAborted`, takes its input & output streams as options, & has an accessible mode that reads plain lines.

We rejected "survey", because it is archived & unmaintained. We rejected "plain line prompts", because a select or
multi-select typed as text is a much worse experience. We rejected "bubbletea components of our own", because huh
already is those components.

### Consequences

- Good, because questions look like the rest of the CLI's output, with little code.
- Good, because huh is pure Go, so builds stay CGO free.
- Neutral, because code that asks questions goes through a small interface of our own, so unit tests can answer them
  without a terminal.
- Neutral, because `doup self-update`'s existing `[y/N]` question is left as it is. It may move to huh later.
- Bad, because the CLI gains new charm dependencies, huh & the bubbletea v2 & bubbles v2 it is built on, whose lipgloss
  must move in step with fang's.

### Confirmation

`doup init` asks every question with huh, & `task lint` & the `CGO_ENABLED=0` cross builds pass.

## More Information

Decided while porting `doup init` (OpenSpec change `add-doup-init-command`).
