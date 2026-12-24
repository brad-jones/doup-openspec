# Design

## Context

See proposal.md for why, & the delta spec (`specs/release/process/spec.md`) for the behavior. What exists today:

- `release-prepare` in `.github/workflows/ci-cd.yaml` runs after every passing push to master that has something to
  release, with full history & tags (`fetch-depth: 0`), a GitHub App token & a 10 minute timeout. It runs `task
  release:prepare`, which runs `scripts/release-prepare.ts`, & `peter-evans/create-pull-request` then commits what it
  staged & sets the PR body from the file it wrote. The `release/next` branch is rebuilt from master each time, so
  `CHANGELOG.md` starts from master's copy on every run.
- `prepareRelease` overwrites `CHANGELOG.md` with `convco changelog -u <version>` (the whole history), & starts the PR
  body with `releaseNotes(convco changelog -m 1 -u <version>)`, then the artifacts section & the marker.
- `stripReleaseMetadata` removes the artifacts section & the marker from the merged PR's body, & `scripts/release.ts`
  publishes what is left as the GitHub release's notes.
- [ADR-0035](../../../docs/decisions/0035-release-every-artifact-under-one-version-published-by-merging-a-release-pr-that-commits-the-action.md)
  sets the release process: one version from `convco version --bump`, & a release PR whose description holds the
  editable notes. This change keeps all of it, & only changes how the notes & the changelog entry are written. ADR-0035
  says the release PR commits "the regenerated `CHANGELOG.md`"; ADR-0064 refines that to one inserted entry, & ADR-0035
  links to it.
- [ADR-0050](../../../docs/decisions/0050-resolve-codex-review-threads-with-a-read-only-ai-sdk-agent-on-opencode.md)
  already runs a model on OpenCode from `OPENCODE_API_KEY`, through `https://opencode.ai/inference/openai/v1`, with
  `gpt-6-luna` & tool calls (`taskfiles/review.yaml`).
- communique `1.11.0` is in the `brads-forge` conda channel, which `pixi.toml` already lists.

This change records
[ADR-0064](../../../docs/decisions/0064-draft-release-notes-with-communique-on-opencode-in-the-release-pr.md): the notes
are drafted by communique, with a model served by OpenCode, in the release PR, & fall back to convco's commit list.

## Goals / Non-Goals

**Goals:**

- One run of communique gives the PR's notes, the `CHANGELOG.md` entry & the coverage report, so they describe the same
  range of commits. The entry is shorter than the notes, & a reviewer reads it in the PR's diff (see the `CHANGELOG.md`
  decision).
- Drafting can never block a release: any failure falls back to today's notes, & says so.
- The model is set in one place, & the same draft can be made locally with no side effects.
- The pure parts (reading communique's draft, building the changelog entry, the body & stripping it) are unit tested
  without a model.

**Non-Goals:**

- Publishing the notes to the GitHub release with communique (`--github-release` or `communique publish`): the release
  job keeps publishing the merged PR's notes, so a human's edits are what ships.
- A separate preview workflow: the release PR is the preview, & `task release:notes` makes one locally.
- Commenting the release on the issues & PRs it fixes, or appending a sponsor blurb, as jdx's repos do.
- Rewriting the earlier, convco written, entries of `CHANGELOG.md`.
- Keeping hand edits of the notes across a refresh of the release PR (see Risks).

## Decisions

### communique, run once per release PR refresh, in draft mode

`scripts/release-notes.ts` exports `draftReleaseNotes(...)`, which runs:

```sh
communique generate HEAD v<last> --draft <tmp>/draft.json --review-report <tmp>/coverage.md --tag-pattern 'v[0-9]*'
```

`HEAD` is communique's target for unreleased changes: the release isn't tagged yet, & it finds the previous `v*` tag
itself. `--draft` makes it write the release body, the concise changelog entry & the coverage to a JSON file, & never
publish (communique refuses `--github-release` with `HEAD`). Without `--changelog` it doesn't touch `CHANGELOG.md`, so
the local task changes no tracked file. The script parses the draft with a zod schema (`release_body`, `changelog`,
`previous_ref`, `repo`) & reads the coverage report's Markdown, which communique renders with a link per commit.
`previous_ref` must be `v<last>`, the last release `convco version` reports: otherwise the draft covers a different
range than the version & the entry's compare link, & it is treated as a failure (so falls back). With no earlier release
(`convco version` is `0.0.0`), communique starts from the root commit, so the check accepts any `previous_ref`, & the
notes & the entry get no compare links.

Rejected: a Bun script of our own with the AI SDK, as `codex-resolve` is. It would need the read-only repo tools, the
coverage tracking & the link checking communique already has, & a prompt we'd have to maintain. The owner asked for
communique on issue #42. A Claude Code Action step was rejected as it needs another secret & has no draft mode.

### OpenCode through communique's OpenAI compatible provider, set in `communique.toml`

`communique.toml`'s `[defaults]` sets `provider = "openai"`, `base_url = "https://opencode.ai/inference/openai/v1"`,
`model = "gpt-6-luna"`, `max_tokens = 32768`, `repo`, `emoji = false` & `match_style = false`. communique's default of
16384 has to hold the body, the entry & a coverage row per commit in one response, & a large release could run out &
fall back; tokens are billed as used, so the higher cap costs nothing on small releases. The script maps
`OPENCODE_API_KEY` to the `OPENAI_API_KEY` communique reads, only in the child process's environment, & fails (so falls
back) when it isn't set. The provider is set explicitly, so a `claude-*` model also goes through OpenCode rather than to
Anthropic, which communique would otherwise pick from the name. OpenCode serves every paid text model on that endpoint.
`--model` (the task's `MODEL` var) overrides the model for one run.

communique reads GitHub (PR descriptions & diffs) with `GITHUB_TOKEN`, & without one it silently drafts from git alone.
The script gives the child `COMMUNIQUE_GITHUB_TOKEN` as `GITHUB_TOKEN` when that is set, else `GITHUB_TOKEN`, else `gh
auth token`, & fails when there is none. In CI `COMMUNIQUE_GITHUB_TOKEN` is the job's own `github.token`, read only (the
job gets `pull-requests: read` & `issues: read`, as communique also reads the issues commits close), so the model's
tools never hold the App token that can push & edit PRs.

`match_style = false`: the earlier releases are convco commit lists, the style this change moves away from, so
communique isn't given them as examples. It can be turned on once a few drafted releases exist.

Rejected: `ANTHROPIC_API_KEY` (a new secret) & GitHub Models (another token & per model limits). A repo variable for the
model was rejected as a second place to look, when the toml is reviewed in a PR like any other change.

### A project context & style guide that point at the OpenSpec changes

`communique.toml`'s `context` says what doup is & who reads the notes (people running doup, its GitHub Action & official
plugins, & plugin authors). It tells the model that the OpenSpec changes a commit archives
(`openspec/changes/archive/<date>-<name>/proposal.md`) & the specs it changes explain the user facing intent better than
commit subjects, & that changes only under `.github/`, `scripts/`, `taskfiles/`, `docs/decisions/`, `.apm/`, `.claude/`
& `openspec/` are this repo's own tooling, not something users get, unless they change what a release ships (eg: the
install scripts in `scripts/install/`). `system_extra` adds the style rules issue #42 lists: write for users, scale to
the release's size, omit dependency, CI & release plumbing unless it affects users, explain impact with short command or
config examples for big features, & credit contributors other than the maintainer. It also fixes the sections, so the
spec's "Release notes are drafted for users" holds:

- The notes (`release_body`) group changes under Keep a Changelog's categories (`Added`, `Changed`, `Deprecated`,
  `Removed`, `Fixed`, `Security`), & may add communique's short summary, `Highlights` (large releases only), a `Breaking
  Changes` section, which any breaking change (a `!` commit, a `feat!` before 1.0 included) must get, saying what users
  must change, & `New Contributors`. No other sections.
- The entry (`changelog`) uses only the six categories: a breaking change goes under `Changed` or `Removed`, marked
  **Breaking**.
- Contributors are credited by their GitHub `@handle`, & bots (dependabot, doup's own bot, Copilot, Claude, Codex) never
  are. The maintainer isn't credited. A mention in the PR body notifies only when it is first added, & GitHub releases
  show mentioned contributors, so the handle is worth the one notification.

`v<last>` is passed as the baseline when there is an earlier release, so the draft's range is convco's by construction,
& the `previous_ref` check below stays only as a guard. With no earlier release it is left out, & communique picks the
root commit.

### Finishing the draft, in `release-notes.ts`

The post-processing of the draft is pure & lives in `release-notes.ts`, as `finishDraft(draft, { version, last, repo
})`, which returns the notes & the entry's body, or throws when the draft must fall back. `release-prepare.ts` imports
it (never the other way round, so there is no circular import), & the local task runs it too, so it prints exactly what
CI would use, & fails where CI would fall back. It also exports `changelogEntry`, the entry's `##` version heading &
body, which `buildRelease` uses for both the drafted & the fallback entry. It does the link handling, the entry's
heading check & these checks of the draft, each of which throws:

- An empty `release_body` or an empty `changelog` (an entry with no bullets).
- A heading in the notes named after a commit type (eg: `Features`, `Bug Fixes`, `Chores`, `feat`), which the spec rules
  out of the notes as well as the entry. The notes' other headings aren't checked, as they may hold the extra sections
  the style guide allows.
- Headings are found, & set to `###`, outside fenced code blocks only, so a `#` comment in a code example is left alone.
- Any `<!-- doup-release` HTML comment in the notes or the entry. The notes go first in the PR body, & `parseMarker`
  names the run whose artifacts a release publishes, so a marker the model wrote (by prompt injection, or copied from an
  older release PR it read) could swap the artifacts, & a stray section marker would cut real notes when they are
  stripped. HTML comments don't show in the rendered description, so a reviewer wouldn't see it. As a second guard,
  `parseMarker` takes the **last** marker in a body, which is always the one `release-prepare` wrote.

A release with no user-facing changes is not a failure: communique's prompt makes the body one sentence saying so & the
entry `## Changed` / `- No user-facing changes.`, which passes the checks.

### The PR body: notes, coverage, artifacts, marker

`prepareRelease` builds the body as the notes, then a new section between `<!-- doup-release-review:start -->` & `<!--
doup-release-review:end -->`, then the artifacts section & the marker as today. The review section is a `<details>`
block (collapsed) with the coverage report. GitHub caps a PR body at 65,536 characters, so the notes, the artifacts
section & the marker are counted first, & the coverage report is cut, at a line, to what keeps the whole body under
60,000, with a note pointing at the job summary, which always has the whole report. If the notes alone are too long, the
draft is treated as a failure (so falls back). `stripReleaseMetadata` removes this section as well, so the coverage
report never reaches the release notes. The same report (or the fallback warning) is appended to `$GITHUB_STEP_SUMMARY`
when it is set.

communique's prompt asks the model for a "Full Changelog" link to `compare/PREV_TAG...TAG`, but with `HEAD` the model is
never told the target, so it may write `...HEAD`, `...master`, something else, or no link. The script doesn't trust it:
it drops every line of the notes starting `**Full Changelog**` & appends its own, `**Full Changelog**:
https://github.com/<repo>/compare/v<last>...v<version>` (none when there is no earlier release), which is right once the
tag exists. Any other `compare/v<last>...<ref>` link in the notes or the entry is rewritten to `...v<version>` too.

### `CHANGELOG.md` gets one entry, inserted above the earlier ones

`prepareRelease` no longer overwrites `CHANGELOG.md`. It reads master's copy & inserts the release's entry before the
first version heading (`## ` or `### ` followed by `[v` or `v`), replacing an existing entry of the same version if one
is there, so a rerun is idempotent. The entry is `##
[v<version>](https://github.com/<repo>/compare/v<last>...v<version>) (<UTC date>)`, with no link when there is no
earlier release, & the entry's body with every heading set to `###`: Keep a Changelog's shape, whichever of communique's
`## Added` or convco's `###`/`####` produced it. `<last>` is `convco version`, the same value the `context` job already
uses. convco's header stays at the top as it is.

The entry's headings are checked after they are set to `###`: one that isn't a Keep a Changelog category (`Added`,
`Changed`, `Deprecated`, `Removed`, `Fixed`, `Security`), eg: a stray `Breaking Changes` or `Highlights`, makes the
draft a failure, so the notes fall back. The entry is committed, & the spec allows only those categories in it, so it is
checked rather than trusted to the prompt. Renaming a stray section was rejected: it could give two `Changed` sections,
& merging them means rewriting the model's Markdown.

The entry is part of the PR's diff, so the reviewer reads it there, beside the notes. It is not changed by editing the
PR description. To change it, commit to `release/next` just before merging, as a later refresh rebuilds the branch from
master & replaces it; `docs/releasing.md` says so. The entry is short, so most releases need no edit.

Rejected: communique's own `--changelog`, which needs a `## [Unreleased]` section the release PR would then have to
keep, & which writes a second LLM response. The draft already holds the entry.

### Fallback to convco, with the reason in the PR

Any failure of `draftReleaseNotes` (no key or token, communique exits non zero, a draft that doesn't parse, an empty
body, a `previous_ref` other than `v<last>`, notes too long for the body, an entry heading outside the categories, or a
timeout of 20 minutes, after which the child is sent SIGTERM, & SIGKILL 10 seconds later if it is still running) is
caught in `prepareRelease`. It then uses convco as today: `releaseNotes(convco changelog --no-wrap -m 1 -u <version>)`
for the notes, exactly as today, & that text as the entry's body. The fallback keeps convco's sections as they are,
including the breaking change section convco writes for a `BREAKING CHANGE:` footer (a `!` alone only lists the commit
under its type's section); only the heading levels are set to `###`, & the draft's heading check doesn't apply. The
review section holds a `> [!WARNING]` saying the draft failed & the error message instead of the coverage report. The
message is cut to its last 2,000 characters in the PR body, & counted in its size budget, as communique's errors can
carry long output; the job summary & the log have it whole. The step logs a warning (`::warning::`) & succeeds, so the
PR is still refreshed with the new artifacts. The `release-prepare` job's `timeout-minutes` goes from 10 to 30, to fit a
draft & the rest of the job.

The logic is a pure `buildRelease(...)` in `release-prepare.ts`: given the draft (or the error drafting threw), convco's
fallback notes, master's `CHANGELOG.md`, the version, the last release, the repo, the run's artifacts, the run id & the
date, it returns the new `CHANGELOG.md`, the PR body & the job summary text. It runs `finishDraft` on the draft, builds
the entry's heading & inserts it, applies the body's size cap, & falls back on any error, & the unit tests cover it with
no IO. `prepareRelease` stays thin IO: it runs convco, calls `draftReleaseNotes` (catching its error), lists the
artifacts, calls `buildRelease`, writes the files & stages the action. It isn't unit tested, as today.

### Check master again after drafting

The `🕰️ Is this still the latest commit?` step runs before the draft, which now takes minutes, so master can move on
while it runs. The same check runs again after `📝 Prepare Release` (a second `id: fresh-again` step), & `🔀 Create or
Update Release PR` runs only when both say it is the latest, so the baseline requirement "The release pull request
follows master" still holds: a run outrun by a newer push leaves the PR to the newer run.

### A local task with no side effects

`task release:notes` runs `bun scripts/release-notes.ts`, which drafts the notes for `HEAD`, finishes them with
`finishDraft`, & prints the notes, the `CHANGELOG.md` entry (with its heading) & the coverage report CI would use. The
version defaults to `convco version --bump`, the repo to `GITHUB_REPOSITORY` & else the draft's own `repo` (which
communique takes from `communique.toml`), & `MODEL` overrides the model. It writes only to a temp dir. It needs
`OPENCODE_API_KEY`, & a GitHub token as above (a `gh` login is enough), & fails with the error rather than falling back,
as there it is the draft that's wanted.

## Risks / Trade-offs

- [Cost: a draft per refresh of the release PR, a few minutes & up to a few hundred thousand tokens each] → `gpt-6-luna`
  is a cheap model, & refreshes only happen on passing pushes to master with something to release. communique's own docs
  suggest drafting once per release instead; that would need a trigger we don't have, & the owner asked for the draft in
  the release PR's body.
- [The model invents or misdescribes a change] → communique tells it to describe only what it can verify, a human
  reviews the PR before merging, & the coverage report shows what each commit became.
- [The editorial scenarios of the spec (internal changes left out, one entry per change, breaking changes called out)
  describe what a model writes, so no test can prove them] → The style guide asks for each of them, the maintainer
  checks them on every release PR before merging, & task 4.3 checks a real draft against them when a key is at hand.
- [Hand edits are lost when a later push refreshes the PR] → Unchanged from today, where convco's notes overwrite the
  body too. `docs/releasing.md` says to edit just before merging.
- [Text in commits & PR bodies steering the model (prompt injection)] → The model's tools only read the repo & GitHub, &
  it only writes text that a human reviews before it is published. A `doup-release` marker in its output, which a
  reviewer wouldn't see, makes the draft fall back, & `parseMarker` takes the last marker. Its GitHub token is the job's
  read only one. This change gives the API key only to `release-prepare`, which runs on pushes to master, never on pull
  requests (`codex-resolve` already has it on pull requests, under ADR-0050).
- [The draft takes longer than the job allows, or OpenCode is down] → The 20 minute timeout & the fallback; the release
  PR still gets the new artifacts.
- [communique checks every link in the draft (`verify_links`, on by default) & asks the model again while one is broken,
  so a link to a commit not yet pushed can use up its 25 turns & fail] → In CI the commits are always pushed, & a
  failure falls back. Locally, `docs/releasing.md` says to draft from pushed commits.
- [OpenCode rejects the request shape communique sends: Chat Completions with `max_completion_tokens`, as `gpt-6-luna`
  reads as a reasoning model; `codex-resolve` proves the endpoint & model, but through the AI SDK] → The first draft
  falls back, saying why, & `communique.toml`'s `openai_api` (`responses`) or `openai_reasoning` (`never`) is the fix.
- [A communique upgrade changes its draft format] → It's pinned by `pixi.lock`, the draft is parsed with zod, & a parse
  failure falls back.

## Migration Plan

Merge the change. The next passing push to master drafts the release PR's notes. To roll back, revert the change: the
release PR goes back to convco's notes, & the `CHANGELOG.md` entries drafted in the meantime stay, as the release
history.
