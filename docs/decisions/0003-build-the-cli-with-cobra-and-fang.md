---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - tech-stack
  - cli
---

# Build the CLI with cobra & fang

## Context and Problem Statement

The main doup CLI (`projects/doup_cli/cmd/main.go`) must offer every command from the
[original Rust version](https://github.com/brad-jones/doup/tree/master/projects/cli/src/commands). What should it be
built with?

## Decision Drivers

- A really polished & ergonomic terminal experience.
- A mature, widely used Go library.

## Considered Options

- [cobra](https://cobra.dev/) with [fang](https://github.com/charmbracelet/fang)
- cobra alone

## Decision Outcome

Chosen option: "cobra with fang", because cobra is the de facto standard Go CLI framework & fang layers a polished
experience (styled help, errors, version & completion handling) on top of it.

### Consequences

- Good, because cobra is mature & widely understood.
- Good, because fang gives a polished experience with little effort.
- Neutral, because cobra's context support is the likely hook for logging & tracing, which is still to be explored (see
  <https://cobra.dev/docs/how-to-guides/context-and-tracing/>).
