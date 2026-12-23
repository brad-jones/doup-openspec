---
status: accepted
date: 2026-12-23
decision-makers: Brad Jones
tags:
  - plugins
  - architecture
  - cli
---

# Address a doup pull request by its URL, matched to a bot repo by its origin & to the platform's own URL

## Context and Problem Statement

`doup rebase` acts on one doup pull request, given by a person or a workflow (eg: the merge queue). Every other doup
command works on whole repos, so this is the first time doup needs to turn "this pull request" into a repo of the bot
config & a pull request its platform plugin knows. A pull request's URL is what people & workflows have to hand, but its
shape is platform specific (`/pull/42` on GitHub, `/-/merge_requests/42` on GitLab), & doup's core knows nothing of any
platform: that is the platform plugin's job ([ADR-0002](0002-plugins-are-oci-containers-speaking-json-rpc.md),
[ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)). How should doup find the repo &
the pull request, & should the plugin interface grow for it?

## Considered Options

- Match the URL to a bot repo by its origin's host & path, & to a pull request by the URL the platform already reports
- A new platform method that parses or resolves a pull request URL
- Ask every bot repo's platform plugin whether it has the pull request
- Derive the repo's origin from the URL with per-platform rules in doup's core

## Decision Outcome

We chose to **match the URL to a bot repo by its origin's host & path, & to a pull request by the URL the platform
already reports**:

- The repo is the bot config repo whose origin, parsed into a host & path whatever its transport (`https`, `ssh` or
  scp-like), is on the URL's host at a path the URL's path starts with, in whole path segments. The longest path wins.
  This needs no platform knowledge: on every common forge, a pull request's page lives under its repo's path.
- The pull request is the one of the repo's open doup pull requests, as the platform plugin lists them, whose `url` is
  the same as the given URL by host & path. The platform stays the authority on what its pull requests' URLs are.
- The plugin interface doesn't change.

We rejected **a new platform method**, because it would grow every platform plugin's interface for something the
existing `url` field already answers, & it would still need a repo to be picked first, to know which plugin to ask.

We rejected **asking every repo's platform**, because it means cloning each repo & starting its plugins to find one pull
request, which scales with the bot config rather than with the work.

We rejected **per-platform URL rules in the core**, because they put platform knowledge outside the platform plugins &
would ignore the bot config's auth & env scope for the repo.

### Consequences

- Good, because one pull request costs one repo's clone & plugins, & no plugin changes.
- Good, because any later command that acts on one doup pull request (eg: closing one) can address it the same way.
- Bad, because an origin whose host isn't the web host (an SSH host alias such as `git@github-work:acme/app`, or a forge
  serving git & web on different hosts) never matches. Such a repo needs an origin on its web host, or a later ADR
  adding a platform method.
- Bad, because paths are compared case-sensitively, as doup can't know which platforms fold case: an origin whose case
  differs from the platform's URLs (`Acme/app` vs `acme/app`) never matches until it is corrected.
- Neutral, because a URL of another page of the pull request (eg: `/pull/42/files`) doesn't match: doup refuses rather
  than guesses.

### Confirmation

`doup_core`'s unit tests for the repo picker & the URL comparison, & its integration tests for `Rebase`, cover the
matching rules. Code review checks that no platform specific URL rule enters `doup_core`.

## More Information

Accepted as part of the OpenSpec change `add-rebase-command`, which adds `doup rebase` (see its `design.md` & the
`core/rebase` & `cli/rebase` specs). It takes effect when that change merges.
