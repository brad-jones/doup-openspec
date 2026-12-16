---
status: accepted
date: 2026-12-16
decision-makers: Brad Jones
tags:
  - ci
---

# Write tool versions inline in GitHub Actions workflows

## Context and Problem Statement

Our workflows install tools through setup actions, eg: `prefix-dev/setup-pixi` with `pixi-version`. The pixi version
appears in 8 steps across `ci-cd.yaml` & `pr-checks.yaml`, so it was set once in a workflow level `PIXI_VERSION` env var
& referenced as `${{ env.PIXI_VERSION }}`. That stops the version being found & updated by a dependency update tool. How
should a workflow give a tool's version to a setup action?

## Decision Drivers

- Tool versions in workflows must be kept up to date by a dependency update tool, not by hand.
- doup's own GitHub Actions ecosystem plugin is not built yet. When it is, it will likely be modelled on what Renovate &
  Dependabot do today.
- No custom update logic just for our own workflows.

## Considered Options

- Write the version inline, as a literal action input
- Set it once in a workflow env var & reference it
- Keep the env var & build a doup plugin (or custom rule) that updates such env vars

## Decision Outcome

Chosen option: "Write the version inline, as a literal action input", because that is the form update tools already
read. eg: Renovate's `github-actions` manager extracts a language or runtime version passed as an input to a versioned
action (its `uses-with` dependency type).

### Consequences

- Good, because the versions can be found & updated by Renovate today & by doup's GitHub Actions plugin later, with no
  custom logic.
- Bad, because the same version is repeated in every step that installs the tool, & must be bumped everywhere at once.
  An update tool does that in one pull request.
- Bad, because the version of pixi must match the one `pixi.lock` was written with, & nothing in the workflow says so
  any more.

## Pros and Cons of the Options

### Write the version inline, as a literal action input

- Good, because update tools recognise it.
- Bad, because the version is repeated.

### Set it once in a workflow env var & reference it

- Good, because the version is written once, with a comment explaining it.
- Bad, because update tools don't follow `${{ env.* }}` expressions, so it goes stale unnoticed.

### Keep the env var & build a doup plugin (or custom rule) that updates such env vars

- Good, because the version stays in one place.
- Bad, because it is custom update logic just for this repo's workflows, unlike what Renovate & Dependabot do.

## More Information

See the [Renovate `github-actions` manager](https://docs.renovatebot.com/modules/manager/github-actions/). Revisit this
if doup's GitHub Actions ecosystem plugin ends up following env vars.
