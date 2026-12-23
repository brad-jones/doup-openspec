# Design

## Context

See proposal.md for why. What exists today:

- `doup_core`'s update pipeline (`src/update.go`, `src/repo.go`) takes each repo job through the stages clone, config,
  plugins, discover, lookup, observe, reconcile & execute. `UpdateLocal` (`src/local.go`) already shows the pattern of a
  second entrypoint that builds its own `repoJob` & calls `run.update`.
- Reconciliation (`src/reconcile.go`) is pure: it decides every action of a repo from a `RepoState`. It already rebuilds
  an open pull request whose branch is behind the default branch (`UpdateBehind`), so "rebase" needs no new rule.
- `linkPairs` (in reconcile & again in execute) links a dependency's `next` & `latest` pull requests to each other, &
  rebuilds a pull request whose link would change.
- The platform plugin's `PullRequest` already carries the pull request's `url`, & `ListOpenPrs(prefix)` lists every open
  pull request from a `doup/` branch. `doup_git.ParseRemoteLocation` gives an origin's host & path, whatever its
  transport.
- `doup_cli`'s `update` command (`cmd/update.go`) loads the bot config, builds `doupcore.Options`, runs with progress &
  writes the report, & maps `FailedRepos()` onto the exit status.
- The GitHub Action already runs any doup command line through `args`, & gives doup the workflow's repo when there is no
  bot config.

This change records
[ADR-0061](../../../docs/decisions/0061-address-a-doup-pull-request-by-its-url-matched-to-a-bot-repo-and-to-the-platforms-own-url.md):
a pull request is addressed by its URL, matched to a bot repo by its origin's host & path, & confirmed by the URL the
platform reports, without a new plugin method. It relies on
[ADR-0003](../../../docs/decisions/0003-build-the-cli-with-cobra-and-fang.md) (the CLI) &
[ADR-0026](../../../docs/decisions/0026-talk-to-github-through-its-rest-api-with-go-github.md) (the GitHub platform's
URLs).

## Goals / Non-Goals

**Goals:**

- One pull request is brought up to date with the same rules, reasons, report & safety (leases, foreign branches,
  redaction, clean up) as `doup update`, by reusing its pipeline rather than a copy of it.
- The work done for it is as small as the pipeline allows: one repo cloned, one dependency's versions looked up, one
  branch's actions carried out.

**Non-Goals:**

- Wiring `doup rebase` into this repo's merge queue (the follow-up change, see proposal.md - Assumptions).
- A real `git rebase` of the branch, or a forced rebuild of a pull request that is up to date.
- Loading only the ecosystem plugin of the pull request's branch, or inspecting only its branch.
- A local mode, or rebasing several pull requests in one run.

## Decisions

### `Rebase` is a second entrypoint onto the update pipeline

`doupcore.Rebase(ctx, prURL, opts) (*UpdateReport, error)`, re-exported from `lib.go`, is built like `UpdateLocal`:

1. Parse `prURL` (`http`/`https` only, else a `*NotAPullRequestURLError`).
2. Pick the bot repo (see the next decision), else fail with a `*NoRepoForPullRequestError` naming the redacted URL.
   Both fail before `run.update`, so no plugin host is opened & no report is written, as local mode's early failures do.
3. Build that repo's `repoJob` exactly as `Update` does (index, origin, auth, env scope & allow list), plus a new
   `target` field holding the parsed URL, & call `run.update` with that one job.

The pipeline then changes only where `job.target` is set:

```text
clone -> config -> plugins -> FIND -> discover -> lookup* -> observe -> reconcile* -> execute
                                |                   |                       |
           the URL among ListOpenPrs("doup/")  only deps with an      only actions on
           -> target branch, or the repo fails  update on that branch  the target branch
```

- **A new `StageFind`** (`"find"`, failure "failed to find the pull request"), placed between `StagePlugins` &
  `StageDiscover` in the `Stage` enum, runs only for a targeted job. It lists the open doup pull requests through the
  platform (under `concurrency.plugin_calls`) & keeps the one whose URL matches (see below) as `p.target`. None matching
  is a `*PullRequestNotFoundError` naming the redacted URL. Untargeted jobs skip the stage entirely, emitting no
  `StageEntered` for it, so `doup update`'s progress & report are unchanged.
- **Lookup** filters `p.dependencies`, after discovery & before the lookups start, to those where `branchOf(plugin, dep,
  Next)` or `branchOf(plugin, dep, Latest)` is the target's branch. Both kinds are kept, so reconciliation sees the
  whole pair.
- **Observe** is unchanged: it still inspects every doup branch & lists every open doup pull request. Reconciliation
  needs the real state of the pair's other branch & pull request to link them correctly (`linkPairs`), & both calls are
  one platform request each.
- **Reconcile** runs `reconcile(state)` on the narrowed state as usual, then keeps only the actions whose `Branch` is
  the target's branch. Because the full reconcile ran first, a kept update already has the right `OtherPR`, & the other
  pull request is never touched. Every other open pull request looks unclaimed to the narrowed reconcile & would be
  closed, every other branch unused & deleted: filtering is what stops that, so it MUST stay after reconcile & before
  `ActionPlanned` is emitted.
- **A rebase never creates.** Find & observe list the open pull requests separately, so the target can be closed or
  merged in between. Observe would then see no pull request on its branch, & reconcile would plan an `ActionCreatePr`
  there, re-proposing what was just merged. So before filtering, when the target's number isn't among observe's
  `OpenPRs`, the repo fails with the same `*PullRequestNotFoundError` as find's, & the filter also drops any
  `ActionCreatePr` as a second guard.
- **A pair's create doesn't rebuild the target.** `linkPairs` turns an up-to-date pull request into an
  `UpdatePairChanged` rebuild when its pair's other update is being created, to link to the new pull request. A rebase
  filters that create out, so the rebuild would push an unchanged pull request & claim a link that never comes. After
  filtering, a target whose reason is `UpdatePairChanged`, whose other update was an `ActionCreatePr`, & whose recorded
  pair (`PairOf(fingerprint)`) is none, goes back to `ActionSkip` with `SkipUpToDate`. One whose recorded pair is a pull
  request that is gone keeps its rebuild, as its link really is stale. Likewise an up-to-date target whose recorded pair
  is an open pull request that reconcile would close (its update is gone) keeps its `UpdatePairChanged` rebuild, which
  drops the stale link, while that other pull request's close is filtered out & it stays open until the next `doup
  update` (see Risks).
- **No action on the target** after filtering means reconcile protected it (a failed lookup, or a skipped implicit
  plugin). With a dependency error already recorded, that error already makes the repo unsuccessful. Otherwise reconcile
  fails the repo with `*PullRequestUndecidedError` ("doup can't tell whether <url> is still wanted, so it's left
  alone").
- **Execute** is unchanged. Its own `linkPairs` pass only sees the kept actions, so it only re-links within them.

Alternatives considered:

- _Run a whole `Update` of the repo & execute only the target's actions._ Simplest, but looks up every dependency's
  versions, the slow, network bound part, to act on one. Rejected.
- _Narrow observe too (only the target's branch & pull request)._ Saves nothing measurable with a platform that inspects
  branches in one call, & breaks pair linking: the other update would look like a create, so an up-to-date target would
  be rebuilt with a wrong link. Rejected.
- _Load only the target branch's ecosystem plugin._ Branch names hold a sanitised plugin name, so mapping back is
  possible, but it adds a second way of deciding which plugins run, for a saving of one discovery per other ecosystem.
  Rejected for now, it can be added without changing behavior.
- _A separate rebase pipeline._ Would duplicate leases, foreign checks, reasons & clean up. Rejected.

### The URL picks the repo by its origin's location

The repo is the bot config's repo whose `doupgit.ParseRemoteLocation(origin)` has the URL's host (lowercased, without
port) & a path that is a whole-segment prefix of the URL's path, compared case-sensitively as the pull request URL is.
The longest path wins, so nested GitLab groups work, & equally long ones go to the first in the bot config, as local
mode's `SameRepo` match does. An origin `ParseRemoteLocation` can't parse (eg: a local path) never matches. This is all
in `doup_core`, as it needs no platform knowledge. See ADR-0061 for why not a plugin method.

Alternatives considered:

- _Ask each repo's platform plugin whether it owns the URL._ Means cloning & loading plugins for every repo, or a new
  plugin method. Rejected (ADR-0061).
- _Derive the origin from the URL._ Needs per-platform rules (`/pull/` vs `/-/merge_requests/`) & ignores the bot
  config's auth & env scope. Rejected.
- _When the bot config has one repo, use it whatever the URL._ Saves nothing in the action (its origin matches), & turns
  a typo into a confusing "not found" from the platform. Rejected.

### Pull request URLs are compared by host & path

`samePullRequestURL(a, b)` compares the lowercased hostnames & the paths with any trailing `/` trimmed, ignoring scheme,
port, user info, query & fragment, so a URL copied from a browser or a notification still matches. The path is compared
exactly (case-sensitively): platforms differ on case, & the merge queue passes the platform's own URL. A sub page such
as `/pull/42/files` doesn't match: being strict is safer than guessing which pull request a page belongs to.

### The CLI command reuses `update`'s plumbing

`cmd/rebase.go` adds `rebase PR_URL`, taking exactly one argument (with its own usage error), & a `--dry-run` flag. It
loads the bot config with `loadBot(false)`, but maps its `errNoRepos` onto a rebase message of its own
(`errNoReposRebase`: "the bot config has no repos: add the pull request's repo to a doupbot.* file or as
DOUP_BOT_REPOS__<n>__ORIGIN env vars"), as `update`'s points to `--local`, which rebase doesn't have. It adds the bot
config's secrets to the redactor, & reuses `update`'s progress, report & exit status code by extracting the shared tail
of `app.update` into a helper both commands call. Progress uses bot mode's view. The redactor also gets the URL's
password, if it has one.

The pipeline is called through a new `runRebase` field of `app` (`doupcore.Rebase` by default), beside `runUpdate` &
`runLocal`, so `cmd/rebase_test.go` can stub it as `update_test.go` stubs those.

### No new progress event

Finding the pull request is reported through the existing `StageEntered` event with `StageFind`. The live & plain
progress views already render any stage by its name; `doup update`'s stage list (which iterates `StageClone` to
`StageExecute`) skips `StageFind` for untargeted repos.

### ADR-0061

Addressing a doup pull request by its URL will outlive this change: the follow-up merge queue change relies on it, & any
later command acting on one pull request (eg: closing one) would follow it. It also decides not to extend the plugin
interface. So it is recorded as an ADR. The narrowing of the pipeline is how this change is built & stays here.

## Risks / Trade-offs

- [An SSH host alias (`git@github-work:acme/app`) or a platform whose web host differs from its git host never matches a
  URL] -> The error names the URL & says no bot config repo has it. Such a user can add the repo with an `https` origin;
  a platform method can be added later under a new ADR if this bites.
- [Narrowed reconcile closes everything else if the filter is ever moved or dropped] -> Integration test "Other work
  pending" asserts no other pull request or branch changes, & the filter sits in the same function as the reconcile
  call.
- [An origin whose path differs in case from the platform's URL (`https://github.com/Acme/app.git` with pull requests at
  `.../acme/app/pull/1`) never matches] -> The error names the URL. GitHub redirects either case, but doup can't know a
  platform folds case, so it doesn't guess; fixing the origin's case fixes it.
- [When the target is rebuilt & its pair's other pull request has gone stale (eg: its update disappeared), the other is
  left open with an out of date link until the next `doup update`] -> Accepted: "Nothing else is changed" is the point
  of a rebase, & the scheduled update tidies the pair.
- [The pull request closes or merges between find & execute] -> Checked again against observe's list, & creates are
  never kept, so the worst case is a rebuild pushed to a branch whose pull request closed in the seconds since observe,
  which the next `doup update` deletes with its branch.
- [Rebuilding pushes to the pull request, which in this repo's merge queue turns auto-merge off] -> Out of scope here,
  the follow-up change must re-enable auto-merge (or exempt doup's pushes). Noted in proposal.md.
- [A rebase & a scheduled `doup update` racing on the same branch] -> Leases already make the loser's push fail rather
  than overwrite. The follow-up change should still share `update.yaml`'s concurrency group.
- [Adding `StageFind` shifts the `Stage` enum's values] -> Stages are only compared & named in process, never stored or
  sent, so nothing depends on their numbers.

## Migration Plan

Additive. Rolling back is reverting the change; nothing stores anything new.
