# Proposal

## Why

Feature & fix pull requests have authors who resolve their own merge conflicts. Nobody looks after doup's dependency
update pull requests in that way. When one of them falls behind its default branch & conflicts, eg: because a pull
request ahead of it in the merge queue merged, it stays broken until the next scheduled `doup update` rebuilds it. To
close that gap, something like the merge queue needs a way to ask doup to bring **one** of its pull requests up to date,
straight away, without running a whole update of the repo.

## What Changes

- A new `doup rebase <PR_URL>` command brings the one doup pull request at `PR_URL` up to date with its default branch,
  as `doup update` would, without touching any other pull request or branch:
  - doup finds the repo of the bot config that the URL belongs to, & the pull request among that repo's open doup pull
    requests.
  - It looks up the versions of that pull request's dependency only, then decides what to do with the pull request by
    the same rules `doup update` uses. One that is behind its default branch, or out of date in any other way, is
    rebuilt on the latest default branch & its pull request updated. One that is already up to date is left alone. One
    that is no longer wanted is closed & its branch deleted. One that someone else has pushed to is skipped.
  - `--dry-run` works out what it would do, without doing it.
  - Its progress, report, error messages, exit status & cancellation behave as `doup update`'s do.
- It fails, with a non-zero exit status, when the URL isn't one of a bot config repo's open doup pull requests, or when
  doup can't tell whether the pull request is still wanted (eg: its dependency's versions couldn't be looked up).
- The GitHub Action runs it through its `args` input (`args: rebase <PR_URL>`), on the workflow's repo, with nothing new
  added to the action itself.
- The second half of the topic, having this repo's merge queue run `doup rebase` on a doup pull request that conflicts,
  is a separate, later change (see Assumptions).

## Capabilities

### New Capabilities

- `cli/rebase`: the `doup rebase` command: its argument & flags, what it shows while running & at its end, & its exit
  status.
- `core/rebase`: bringing one doup pull request up to date: finding its repo & the pull request, the work done for it,
  the outcomes it can have & when it fails.

### Modified Capabilities

- `github-action/run`: the action's workflow repo is used for `doup rebase` too, not only for `doup update`.

## Impact

- `projects/doup_core`: a new public `Rebase` entrypoint, built on the existing update pipeline. A repo job may target
  one pull request, which adds a stage that finds it, narrows the dependencies whose versions are looked up & the
  actions that are carried out. No change to the plugin interface or to any plugin.
- `projects/doup_cli`: a new `rebase` command, reusing `update`'s progress, report & exit status.
- Docs: `projects/doup_core/README.md`, `projects/doup_cli/README.md` & `projects/doup_action/README.md`.
- Tests: unit tests in `doup_core/src` & `doup_cli/cmd`, integration tests in `doup_core/tests` with the fake plugins, &
  a test of running `rebase` through the action in `projects/doup_action/src`.

### Assumptions

Made on the user's behalf by an unattended (openspec-factory) run, for a human to confirm:

- **Two changes, this is the first.** This change only adds the command & its use through the action. Wiring it into the
  merge queue is a follow-up change, because `update.yaml` pins a released doup action (so a release with `rebase` must
  exist first), & the active `remove-waiting-ci-jobs` change is reworking the merge queue's workflows.
- **"Rebase" rebuilds, it doesn't run `git rebase`.** doup already brings a behind pull request up to date by
  re-applying its update on the latest default branch, which can't conflict on lock files. `doup rebase` does the same.
- **No forced rebuild.** A pull request that is already up to date isn't pushed again: a needless push churns the pull
  request, & in this repo's merge queue a push turns auto-merge off.
- **Only the bot config's repos.** The URL must belong to one of the bot config's repos (the workflow's repo, in the
  action). There is no `--local` mode.
- **Only `--dry-run`.** `--allow-unlocked` & `--local` aren't offered, as nothing needs them yet.
