# Tasks

## 1. A development build keeps the implicit doup ecosystem's lock entries

- [x] 1.1 In `projects/doup_core/src/doup_ecosystem.go`, add a helper that, for a version that isn't a release & listed
      plugins none of which is named `doup`, returns a `doup:<tag>` reference for each entry of the official
      `ecosystem-doup` image in the lock that has no requirement (& nothing otherwise). In `planLock`
      (`projects/doup_core/src/lock.go`), add those references to the kept references (`refs`) only, after the
      resolution loop & before `removedEntries` is computed, so `removedEntries` & `Retain` keep them & they are never
      resolved or reported (design D1, D2). Verify with `pixi run -- go build ./...` & `CGO_ENABLED=0` in
      `projects/doup_core`.
- [x] 1.2 Unit tests in `projects/doup_core/src/doup_ecosystem_test.go` for the "A development build keeps the implicit
      ecosystem's lock entries" scenarios: `Lock` with `0.0.0-dev` & an existing `ecosystem-doup` `0.1.6` entry keeps it
      & reports nothing removed; `UpgradeAll` keeps it without asking the registry about `ecosystem-doup` & reports no
      `doup` plugin; `Add` & `Remove` keep it; `Remove` of `doup` reports it not present & changes neither file;
      `PlanUpgrade` with `Latest` then `Apply` keeps it; an `ecosystem-doup` entry with the requirement `^0.1` is
      removed & reported removed; a listed `doup@^0.2`, & a listed `id: doup`, each remove the `0.1.6` entry; entries at
      `0.1.5` & `0.1.6` are both kept; `Lock` with `Upgrade: ["doup"]` fails with an `*UnknownPluginError` & leaves the
      lock unchanged (design D4, scenario "Upgrading doup by name in a development build"). Also the core/lock "Implicit
      doup ecosystem in a development build" scenario. Verify with `pixi run -- go test ./projects/doup_core/src/ -run
      Doup`.

## 2. Every command handles it alike in a release

- [x] 2.1 Unit tests in `projects/doup_core/src/doup_ecosystem_test.go` for the scenarios this change adds to "It is
      locked like any other plugin" & "A repo's own doup ecosystem wins", with doup `0.2.0`: `Init` locks
      `ecosystem-doup` at `0.2.0` with no requirement (unless an existing test in `init_test.go` already asserts that,
      then name it in a comment); `Add` of another plugin & `Remove` of another plugin keep the existing entry without
      reaching its registry; `Remove` of an unlisted `doup` reports it not present & changes neither file; `UpgradeAll`
      of a moved `0.2.0` tag re-resolves it, reported upgraded, nothing removed; `UpgradeAll` from a `0.1.6` entry adds
      `0.2.0` & removes `0.1.6`; `Add` of `doup` writes `doup@^0.2.0` & replaces the exact-tag entry with its range
      entry; `Remove` of a listed `doup@^0.2` brings back the `0.2.0` exact-tag entry. Fix any code these tests show
      doesn't behave as the spec says. Verify with `pixi run -- go test ./projects/doup_core/src/ -run Doup`.

## 3. Docs & checks

- [x] 3.1 Update `projects/doup_core/README.md` (around the implicit `doup` ecosystem's locking) & the matching
      paragraph of `projects/doup_cli/README.md` to say a development build keeps its lock entries, untouched, & add the
      same exception to every statement in either README that unused entries are removed or pruned (find them all with
      `grep -niE "unused entr|no plugin uses|prun" projects/doup_core/README.md projects/doup_cli/README.md`, eg: the
      lock, add, remove & upgrade sections). Verify by re-running that grep & reading each hit, & with `pixi run --
      dprint check`.
- [x] 3.2 Run the repo's checks: `pixi run -- task lint` & `pixi run -- task test:unit`, & `pixi run -- task
      test:integration`, & fix anything they find.

## Workflow follow-up

- Verify, sync the delta specs into `core/doup-ecosystem`, `core/lock` & `core/upgrade`, & archive the change.
