---
status: accepted
date: 2026-12-15
decision-makers: Brad Jones
tags:
  - tech-stack
  - github
  - plugins
---

# Talk to GitHub through its REST API with go-github

## Context and Problem Statement

doup's first official plugin, the GitHub platform plugin, must create, update, close & list pull requests & inspect
branches on GitHub, & later official plugins (eg: an ecosystem fetching release notes from GitHub) will talk to GitHub
too. GitHub offers two APIs, REST (v3) & GraphQL (v4). The Rust version used REST for mutations & hand-built GraphQL for
listing pull requests & inspecting branches, batching 25 branches per query with aliased fields. How should doup's Go
code talk to GitHub?

## Decision Drivers

- No hand-built HTTP requests: a maintained client should build URLs, paginate, decode & type GitHub's errors & rate
  limits.
- The simplest approach that does everything needed, tuned for performance later only if needed.
- Branch inspection decides whether doup may delete or rebuild a branch, so it must be accurate, including when a branch
  is deleted mid-inspection.
- GitHub's rate limits, eg: 1,000 requests an hour for an Actions `GITHUB_TOKEN`, 5,000 for a personal token.

## Considered Options

- REST, through [google/go-github](https://github.com/google/go-github)
- REST through go-github, & GraphQL through [shurcooL/githubv4](https://github.com/shurcooL/githubv4) for batched reads
- GraphQL only, through githubv4
- Hand-built requests, as the Rust version did

## Decision Outcome

Chosen option: "REST, through google/go-github", because REST can do everything doup needs with one typed client, & the
requests GraphQL would save are largely made up for by the proxy's cache & bounded concurrency.

What GraphQL would save, per repo run, with B branches whose closed pull requests are looked up & D branches inspected:

| Method                    | REST                                                  | GraphQL, 25 aliases per query   |
| ------------------------- | ----------------------------------------------------- | ------------------------------- |
| list open pull requests   | one per 100 open pull requests                        | the same                        |
| list closed pull requests | B (one per branch, usually one page)                  | ⌈B/25⌉                          |
| inspect branches          | 3 + D (repository, default ref, refs, a compare each) | 1 + ⌈D/25⌉ & extra commit pages |
| eg: B = 60, D = 30        | about 95                                              | about 6                         |

- **Revalidation narrows the gap.** Every read asks caches to revalidate, so through the proxy's persistent cache
  ([ADR-0006](0006-share-one-proxy-across-plugins.md)) an unchanged answer comes back as a `304`, which GitHub doesn't
  count against the primary rate limit. Comparisons change whenever the default branch moves, so inspecting stays about
  D requests. This was an assumption at the time; [ADR-0041](0041-respect-origin-cache-policy-by-default.md) later
  changed the caching policy.
- **Bounded concurrency hides latency.** 4 requests in flight turn about 95 requests into about 24 round trips.
- **githubv4 makes accuracy harder.** It can build aliased queries with `reflect.StructOf`, but its errors are opaque:
  only the first message, with no `type` or `path`. A branch deleted mid-query can't be told from a real failure & fails
  its whole batch, so a per-branch REST fallback would be needed anyway: two clients & two code paths for one method.
- **Revisit when GitHub rate limits are hit in real use.** The batched reads sit behind small internal functions, so
  GraphQL can replace them without touching the plugin interface.

### Consequences

- Good, because one maintained client types errors, rate limits (primary & secondary) & pagination, & no request is
  built by hand.
- Good, because comparing branches by commit IDs over REST gives exact, per-branch answers, & a deleted branch fails
  nothing.
- Bad, because listing closed pull requests & inspecting branches cost one request per branch rather than per 25, which
  could exhaust a small rate limit across many repos when answers keep changing.
- Bad, because go-github releases a new major version often, so upgrades are deliberate.
- Neutral, because a compare's first page also carries the changed files, which doup doesn't need.

### Confirmation

`projects/doup_plugins/platform/github` imports go-github & no GraphQL client, & sends no request it builds itself. Its
tests drive the plugin against a fake GitHub, & an opt-in live test runs every method against a real repository.

## Pros and Cons of the Options

### REST, through google/go-github

- Good, because it covers every endpoint doup needs, with typed errors & rate limits.
- Bad, because some reads cost one request per branch.

### REST through go-github, & GraphQL through githubv4 for batched reads

- Good, because batched reads cut those requests about 25 times.
- Bad, because there are two clients & query styles, & githubv4's opaque errors need a REST fallback for accuracy.

### GraphQL only, through githubv4

- Good, because reads are batched & answers are small.
- Bad, because mutations are no simpler, & it has githubv4's error problem everywhere.

### Hand-built requests

- Good, because any request, REST or GraphQL, is possible, as the Rust version showed.
- Bad, because doup would maintain its own URLs, pagination, decoding, error & rate limit handling.

## More Information

Recorded while planning the `add-doup-platform-github` OpenSpec change (see its `design.md`, D2). The Rust version's
plugin is
[`projects/plugins/platform/github`](https://github.com/brad-jones/doup/tree/master/projects/plugins/platform/github).

Accepted once the change was implemented & verified: `projects/doup_plugins/platform/github` imports go-github & no
GraphQL client, its tests pass against a fake GitHub & through `doup_host`, & its live test passed against a real
repository, confirming GitHub's matching-refs prefix rule, paging through a 120 commit comparison & its `404` for
unrelated histories.
