# Design

## Context

The three reports are written in `projects/doup_cli/cmd/` from the reports `doup_core` returns:

- `writeLockReport` (`lock.go`) writes `writeLockEntries`, a table row per locked plugin & removed entry, then
  `lockFileLine` (`wrote <path>`, `<path> is up to date` or `no plugins to lock`).
- `writeAddReport` (`add.go`) & `writeRemoveReport` (`remove.go`) write a row per plugin asked for, then a `wrote
  <config>` or `<config> is unchanged` line, then the whole lock table & its file line.
- `doup self-update` (`self_update.go`) has its own writer, `writeUpgradeEntries`, which shares only `writeReportLine` &
  the shape of `LockReport.Removed`.

`doupcore.LockReport` gives each locked plugin's name, image, tag, digest & status, but not its `use`, & each removed
entry only as a string (`<image>@<range>` or `<image>:<tag>`), with no tag or digest. `doupcore.RemovedPlugin` gives a
removed plugin's name & `use`, but not its image.

Adding & locking never pull an image. `planLock` resolves a range by listing the image's tags & a tag by reading its
digest, through `doup_registry`
([ADR-0029](../../../docs/decisions/0029-talk-to-oci-registries-with-go-containerregistry.md)). Images are only pulled
by the container runtime when `doup update` runs a plugin
([ADR-0037](../../../docs/decisions/0037-keep-doups-own-caches-under-one-cache-dir-and-leave-images-to-the-container-runtime.md)).

Reports go to standard output & logs to standard error
([ADR-0030](../../../docs/decisions/0030-report-progress-as-typed-events-apart-from-logs.md),
[ADR-0031](../../../docs/decisions/0031-log-with-slog-and-trace-with-opentelemetry-over-otlp-http-or-grpc.md)). That
stays.

## Goals / Non-Goals

**Goals:**

- One line per thing that happened, in the style the research found in Pixi: a mark, a capitalized verb, a subject.
- `doup add` & `doup remove` say nothing about lock entries the user didn't touch & that didn't change.
- No report names the files it wrote; `-vv` still can.

**Non-Goals:**

- A progress bar or spinner for `doup add` & `doup lock`. Nothing is downloaded (see Decision 6).
- Changing how or when either file is written. Issue #69's third point was answered by PR #112: each file is written at
  most once, the lock only when it changed, & both only once everything has resolved.
- Restyling `doup self-update`'s report. It also asks before writing & reports raised ranges, so it is its own design.
- Reports of `doup update`, `doup init`, `doup rebase` or `doup cache`.

## Decisions

### 1. One line form for every report line

`<mark> <Verb> <subject>[ (<pin>)][, <note>]`, where the mark is:

| Mark | Style | Used for                                         |
| ---- | ----- | ------------------------------------------------ |
| `✔`  | done  | `Added`, `Upgraded`, `Removed`                   |
| `○`  | faint | `Kept`, `Skipped` (nothing happened)             |
| `●`  | faint | `Would add`, `Would remove` (a dry run's change) |

`●` is what `doup update`'s live progress marks a planned action with. The styles are the existing `styleDone` &
`styleFaint`, applied to the mark & verb; the subject & pin are plain, & a note (`, no version tags, using latest`) is
faint, as it is today. `NO_COLOR` & a redirected standard output drop the styles as today. The marks are plain Unicode
symbols, like the `◆ ■ ●` live progress already uses, not emoji, whose width varies between terminals & would break
alignment.

- _Rejected: lowercase verbs for `doup lock`_, as the research's `doup lock` example has. Two styles in what is the same
  report (`doup add`'s lock lines are `doup lock`'s) would look like a mistake.
- _Rejected: `updated`_ (the research's word) for a re-resolved entry. The flag is `--upgrade` & the status already
  `LockUpgraded`, so `Upgraded`.
- `● Would upgrade` exists for completeness but no command writes it today: a dry run is only `add` & `remove`, which
  never upgrade. Verification suggested dropping it; it was kept so the lock line covers every lock status, & a future
  `doup lock --dry-run` needs no change to it.
- _Rejected: keeping the padded table._ Its columns only line up within one report, & the research's examples, like
  every package manager it looked at, are sentences.
- _Rejected: `◆` for done_, the mark live progress & the prompter already use for a finished step. `✔` is what the
  research's `add` & `remove` examples, & Pixi, use, & these lines are a command's result rather than a step of its
  progress, so they needn't share its mark.

**Not an ADR.** Plan review asked for the line form, the marks & the short digest to be an ADR, as they span `add`,
`remove` & `lock`. They are what the user sees, so the specs hold them: `cli/lock` defines the line & the pin, &
`cli/add` & `cli/remove` write lines "as `doup lock` writes them". An ADR would restate observable behavior, which
ADR-0000 keeps out of `docs/decisions/`. If `doup self-update` is restyled later, its spec points at `cli/lock`'s line
in the same way.

### 2. The subject is the `use`, with `as <id>` when the name differs

A lock line's subject is the plugin's `use` (`go@^0.1`), as the research's examples show. Two ecosystems may use the
same image under different ids, which would print two identical lines, so a plugin whose name (its id) isn't the name
its `use` gives gets `as <id>`. Core reports this as `LockedPlugin.ID`, set only then, so the CLI doesn't re-derive
names. `doup add` & `doup remove` don't need it: add never writes an id, & remove's line names the plugin as the config
does.

`doup remove`'s line is the name only (`✔ Removed javascript`), as in the research: the ecosystem's name in the config
(`RemovedPlugin.Name`, its id or the name its `use` gives). Its `use` is in the config the user just edited. A plugin
not present has no name in the config, & the name derived from what was typed may not be what was typed (`acme-doup-foo`
for `ghcr.io/acme/doup-foo`, `missing` for `./x/missing.ts`), so its `Skipped` line shows the plugin as it was asked for
(`RemovedPlugin.Requested`).

A removed lock entry has no plugin any more, so it is named as a `use` would name its image: an official plugin's short
name (`javascript`), any other image's repository (`ghcr.io/acme/doup-foo`), with its requirement (`@^0.1`) or tag
(`:latest`). That reads the same as the `use` `doup add` wrote for it. `PluginRef.Name()` (`acme-doup-foo`) was rejected
for third party images, as `doup add ghcr.io/acme/doup-foo` & a later `Removed acme-doup-foo:latest` wouldn't look like
the same plugin. Core does this when it builds the report, as `LockRemoved{Name, Image, Requirement, Tag, Digest}`
replaces `LockReport.Removed []string`. `doup self-update` prints `LockRemoved.Ref()`, which is the old string, so its
output doesn't change.

### 3. The pin is `<image>:<tag>@<short digest>`

12 hex digits, Docker's short id length, keep a line around 100 columns for an official plugin, where the full digest
made it about 150 & wrap on most terminals. `doup.lock` holds the full digest, & that is what anything checking it
reads.

- _Rejected: the full digest_, too long for a line meant to be read at a glance.
- _Rejected: 8 digits & `...`_, as the research's examples show. The ellipsis there marks text cut by hand, & 12 digits
  is the convention people already recognise.

### 4. `add` & `remove` fold the requested plugin's lock entry into its line

`doup add bun` writes `✔ Added bun@^0.1.3 (…ecosystem-bun:0.1.3@sha256:…)`: the `use` written & the pin locked, which
were two rows before. The pin comes from the lock report entry with the same name. Only an _added_ plugin's entry is
folded into its line: a present plugin's `Skipped` line has no pin, so an entry locking it for the first time gets a
line of its own. `doup remove bun` writes `✔ Removed bun`, & hides the removed lock entry that the removed plugin's
`use` referred to. Core reports it as `RemovedPlugin.Entry`: the `Ref()` (`<image>@<range>` or `<image>:<tag>`) of the
removed `LockRemoved` that the plugin's `use` matched, by the lock's own matching (which ignores a range's whitespace):
`Remove` loads the lock itself with `doupconfig.LoadLock(config.LockPath())` before it edits `config.Ecosystems`
(`planLock` loads its own copy & changes it), takes each removed plugin's reference, & calls `DoupLockFile.Find` on it.
A `LockedVersion` found is turned into `removedEntries`' format (`<image>@<requirement>`, or `<image>:<tag>` with no
requirement) & kept only if it is among the lock report's removed entries' `Ref()`s. It is empty when another ecosystem
still uses that entry (same image & range under two ids), & empty for a script, a plugin pinned to a digest, or one
whose entry wasn't in the lock. The CLI hides the removed entry whose `Ref()` is equal. Building `Entry` from the `use`
text was rejected: a hand edited `doup.lock` with other spacing in a range would show the plugin's own entry as an extra
line. Matching on the image alone was rejected: removing by name or id is allowed when another ecosystem uses the same
image (eg: `acme/go` at `^0.1` & `^0.2` under two ids), & a stale entry of that image is a separate edit that deserves
its own line.

Any other lock change still gets a line, in `doup lock`'s form: an entry added for a plugin that wasn't locked yet, or
an unused entry pruned (eg: the implicit `doup` ecosystem's pin moving to a new doup release). Those are real edits to
`doup.lock` the user didn't ask for, so hiding them would make the report lie. Kept entries are hidden, as issue #69
asked.

### 5. `doup lock` keeps its `Kept` lines

`doup lock`'s job is the whole lock, & the research's `doup lock` example lists a kept plugin. A no-op `doup lock` then
says what is pinned rather than nothing.

- _Rejected: hiding kept lines everywhere_, as PR #112 did. A no-op `doup lock` would print nothing at all.

### 6. No progress bar

The research asks for one if adding has to download the image. It doesn't: it lists tags & reads one digest per image, a
few small requests, & the image is only pulled when `doup update` first runs the plugin. There's nothing to show the
progress of. A spinner for a slow registry is a separate idea, left as a follow-up.

### 7. Files written are logged at `debug`, not reported

None of the package managers the research looked at names the files it writes at its normal level. The `wrote`, `is
unchanged` & `is up to date` lines go. In their place the CLI logs `wrote <file>` at `debug` with a `path` attribute for
each file written (`report.Written`, `report.Lock.Written`), after the core call returns. That puts it on standard error
with `-vv`, & keeps it out of standard output.

- _Rejected: dropping them without a log_, the research's other option. `-vv` is where someone debugging which file was
  touched looks.
- _Rejected: one folded line_ (`wrote <config> & <lock>`), PR #112's answer, which the research found still too much.

Two endings stay, as sentences, because without them the report would be empty or misleading:

- `No plugins to lock`, when the config has nothing lockable & no entries were removed. This is `doup lock`'s alone:
  `doup add` & `doup remove` always have a line per plugin asked for, so they never write it.
- `Dry run: nothing written`, after a dry run that would have edited the config.

A config error after the config was written (`ConfigWrittenError`) is unchanged: it is an error on standard error.

### 8. Where the code goes

- `projects/doup_cli/cmd/report_line.go` (new): `writeLine(b, mark, verb, subject, pin, note)`, `shortDigest`,
  `pinOf(image, tag, digest)` & `lockLine(entry, dryRun)` / `removedLine(entry, dryRun)`, shared by the three commands.
  `writeReportLine` stays in `lock.go` for `self_update.go` until that report is restyled.
- `lock.go`, `add.go`, `remove.go`: rewrite their writers on top of it, & log the files written. They still end in
  `writeMasked`, so secrets are masked & colours follow the output's profile as before.
- `doup_core`: `LockedPlugin.Use` & `.ID`, `LockRemoved` & `RemovedPlugin.Entry`, re-exported from `lib.go`.

## Risks / Trade-offs

- **The marks need a UTF-8 terminal.** A terminal that can't show `✔` shows a replacement character, but the verb after
  it still says what happened. Live progress already relies on Unicode marks, so this is no new requirement.
- **A short digest can't be pasted into an image reference.** Someone who needs the full digest reads `doup.lock`.
- **Scripts parsing the old table break.** The report was never a machine interface, & doup has no users yet.
- **`doup self-update`'s lock lines now look different from `doup lock`'s.** Accepted for now; restyling it is listed as
  a follow-up.

## Migration Plan

Revert the change. No file format, config or plugin interface changes, so nothing else needs undoing.
