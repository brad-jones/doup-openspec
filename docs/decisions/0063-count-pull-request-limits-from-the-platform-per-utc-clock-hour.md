---
status: accepted
date: 2026-12-24
decision-makers: Brad Jones
tags:
  - architecture
  - core
  - plugins
  - interface
---

# Count pull request limits from the platform's own record, per UTC clock hour

## Context and Problem Statement

A repo can cap how many pull requests doup opens: at most so many open at once, & at most so many new ones an hour
([#30](https://github.com/brad-jones/doup-openspec/issues/30), modelled on Renovate's `prConcurrentLimit` &
`prHourlyLimit`). The open count is easy, doup already lists its open pull requests every run. The hourly one needs to
know how many pull requests doup created recently, including those since merged or closed, & doup keeps no state between
runs: everything it decides from (declined versions, what built a pull request, whose commits are on a branch) is read
back from git & the platform each run. Where should that count come from, & what is "an hour"?

This decides it for any limit on what doup has done over time, not only the hourly one.

## Decision Drivers

- doup runs anywhere (CI, a laptop, several machines) with nothing shared but the repo & its platform, & every earlier
  decision keeps it stateless.
- A limit must count every pull request doup made, merged or not, or it undercounts exactly when pull requests merge
  fast.
- doup is often run on an hourly or daily schedule at a fixed minute, which a window has to work with.

## Considered Options

- Ask the platform, through a new platform plugin method, for the pull requests created since a time, counting from the
  start of the current UTC hour
- The same, over a rolling 60 minutes
- Keep a record of what doup created, eg: in a file in the repo, a branch, or doup's cache
- Cap new pull requests per run instead, needing no count at all

## Decision Outcome

We chose asking the platform, through a required `listNewPrs(headBranchPrefix, since)` method of the platform plugin
interface, with `since` the start of the current UTC hour. The platform already holds the fact doup needs, for every
pull request whatever became of it, & so doup stays stateless. Counting per clock hour, as Renovate does, means a run at
`:17` past each hour never sees the previous run's pull requests, made just under an hour before.

We rejected a rolling 60 minutes, because an hourly schedule would then see the last run's pull requests in every window
& create nothing every other run.

We rejected keeping a record, because it is a new kind of state to keep consistent across runs, machines & CI (& to
lose), for a fact the platform already has.

We rejected a per-run cap, because it depends on how often doup is run: a rerun or a manual run doubles it. With the
hourly limit, a daily schedule already behaves as a daily cap.

`listNewPrs` is required, not optional: every hosting platform can list pull requests by when they were created, & an
optional method would need a second behavior (eg: a per-run cap) for platforms without it.

### Consequences

- Good, because doup stays stateless, & a limit holds across machines & reruns.
- Good, because a later limit over time (eg: per day) needs only a different `since`.
- Bad, because every platform plugin must implement one more method, & doup makes one more request per repo per run when
  an hourly limit is set (one page, newest first, in practice).
- Bad, because doup's clock decides the hour & the platform's clock the creation time, so skew near the top of an hour
  can count a pull request in the wrong hour. Acceptable for a limit meant to smooth load.
- Bad, because two runs on one repo at once each see the same room, & together can overshoot once.

### Confirmation

`openspec/specs/plugin-interface/platform` specifies `listNewPrs`, `openspec/specs/core/update` that observing a repo
lists the pull requests created since the start of the current UTC hour, & `openspec/specs/core/reconciliation` how the
limits use it. doup_core's reconcile tests decide from a count alone, with no I/O.

## More Information

Accepted as part of the OpenSpec change `limit-pull-requests`, which adds the `pull_requests.max_open` &
`pull_requests.max_new_per_hour` limits to the repo config. It takes effect when that change merges.
