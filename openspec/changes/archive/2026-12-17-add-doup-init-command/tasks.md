# Tasks

## 1. `doup_git`: list a checkout's files

- [x] 1.1 Add `ListFiles(ctx, root)` in `src/list_files.go` per design D2 (`git ls-files -z --cached --others
      --exclude-standard`, keeping only regular files that exist, de-duplicated, `/`-separated & sorted, `NotARepoError`
      outside a working tree), re-export it from `lib.go`, & document it in `projects/doup_git/README.md`. Verify tests
      in `projects/doup_git/tests/list_files_test.go` (temp git repos, through the public API, beside `DiscoverLocal`'s)
      for "Ignored & untracked files", "Deleted file" & "Not a repository" pass.

## 2. `doup_core`: shared pinning & lock planning

- [x] 2.1 Make `planLock` take the lock's path as a parameter, per design D5, with its four callers (`Lock`, `Add`,
      `Remove` & `PlanUpgrade`) passing `config.LockPath()`. Verify every existing test in `src/lock_test.go`,
      `src/add_test.go`, `src/remove_test.go` & `src/upgrade_test.go` passes unchanged.
- [x] 2.2 Move `Add`'s pinning of unversioned plugins into `pinUnversioned`, per design D3. Verify every existing test
      in `src/add_test.go` passes unchanged.

## 3. `doup_core`: catalogs, schedules & GitHub settings

- [x] 3.1 Add `src/init_schedule.go` with `Schedule`, `Cron(minute)`, `ValidateCron` & `SpreadMinute`, per design D1 &
      D7, re-exported from `lib.go`. Verify unit tests in `src/init_schedule_test.go` for "Each kind", "Stable &
      spread", & the cron cases of "Invalid answers" & "Valid answers" (plus `@daily`, `0 4 * * ?` & 6 fields rejected).
- [x] 3.2 Add `src/init_catalog.go` with `PlatformInfo`, `Platforms`, `EcosystemInfo`, `Ecosystems`, platform detection
      from a `RemoteLocation`, & ecosystem detection from a list of files, per design D1 & D2, re-exported from
      `lib.go`. Verify unit tests in `src/init_catalog_test.go` for "github.com over SSH", "Another host" (incl. a local
      path origin), "Nested modules" (from a given file list) & "No manifests".
- [x] 3.3 Add `src/init_github.go` with `GitHubSettings`, `GitHubActions`, `GitHubApp`, `ActionsRef` &
      `ParseActionsRef`, `ValidateRepository`, `ValidateAPIURL`, `ValidateTimeZone` (per design D8), `DefaultAPIURL`,
      `FindGitHubApp` & `LocalSecret`, re-exported from `lib.go`, then `pixi run -- task tidy` for the direct
      `go.yaml.in/yaml/v4` requirement. Verify unit tests in `src/init_github_test.go` for the repository, API URL &
      time zone cases of "Invalid answers" & "Valid answers", "Read", "Rejected", "Found" (plus a step with `app-id`
      that isn't found, & a copy of this repo's `.github/workflows/update.yaml` as `c.yaml`), "None", "Enterprise Server
      hosts" & "github.com hosts".
- [x] 3.4 Render the GitHub Actions workflow per design D6. Verify unit tests that the "GitHub App token" & "Workflow's
      own token" scenarios' workflows are byte for byte the spec's, "Enterprise Server workflow" adds the `GH_TOKEN`
      env, that both parse as YAML, & that `GitHubSettings` without `Actions` renders no CI file.

## 4. `doup_core`: discovering & setting up a repo

- [x] 4.1 Add `DiscoverInit` & `IsRelease` in `src/init.go` per design D1, re-exported from `lib.go`: `DiscoverLocal`
      (treating `NoOriginError` as no origin, at its root), redacted origin, location, detected platform, `ListFiles` &
      detected ecosystems, & the existing config at the root. Verify tests in `projects/doup_core/tests/init_test.go`
      (temp git repos, through the public API) for "From a subdirectory", "Password removed", "No origin", "Not a repo",
      "Existing JSON config" & "Nested modules" (the ignored `build/go.mod` left out), & unit tests that `IsRelease`
      accepts `0.2.0` & rejects `0.0.0-dev`, `0.2.0-rc.1`, `v0.2.0` & `dev`.
- [x] 4.2 Render the repo config as text & validate it, per design D4, with `yamlScalar`. Verify unit tests that the
      "github.com" scenario's `doup.yaml` is byte for byte the spec's, "Enterprise Server" adds `github_api_url` after
      `github_repository`, "Valid config" loads with `FromYAML` for both the github.com & Enterprise Server configs, &
      `yamlScalar` leaves `acme/app`, `${secret:github_token}`, `https://api.github.com`, `go@^0.1.1` & `Etc/GMT+10`
      plain while quoting `""`, `true`, `1.0`, `a b` & `a:`.
- [x] 4.3 Add `Init` per design D5, re-exported from `lib.go` with its types: check the plan & version, pin, render,
      validate & plan the lock, then write `doup.yaml`, remove other root configs, write CI files & write the lock,
      under an `init` span. Verify unit tests in `src/init_test.go`, with an `InitDiscovery` built by hand over a temp
      dir & a fake registry, for "No ecosystems" (no registry call), "Duplicate ecosystem", "No platform", "Unknown
      ecosystem", "Pinned", "No release", "JSON config replaced", "No GitHub Actions" (existing workflow untouched),
      "Locked", "Unreadable lock", "Registry unreachable" (`doup.json` kept, nothing written), "Writing the lock fails"
      (an `InitWriteError` listing `doup.yaml` & the removed `doup.json`, saying `doup lock` retries), "Unreadable lock"
      as an `UnreadableLockError`, "Report", "YAML extension replaced", that a done context after planning writes
      nothing, & that `0.0.0-dev` is rejected before any registry call.
- [x] 4.4 Check every init type, catalog, constructor & validator is re-exported from `lib.go`, & document them in
      `projects/doup_core/README.md`: discovery, the catalogs & how to add an entry, the files written & their order, &
      resolving before writing. Verify `pixi run -- go build ./projects/doup_core/...`, `pixi run -- go test
      ./projects/doup_core/...` & `pixi run -- dprint check projects/doup_core/README.md` pass.

## 5. `doup_cli`: questions with huh

- [x] 5.1 Add `charm.land/huh/v2` to `doup_cli` (`go get` in `projects/doup_cli`), then `pixi run -- task tidy`. Verify
      `CGO_ENABLED=0 pixi run -- go build ./projects/doup_cli/...` passes & `task lint`'s tidy check is clean.
- [x] 5.2 Add `cmd/prompter.go` with the `prompter` interface & its huh implementation per design D9 & D12 (stdin in,
      stderr out, `Quit` bound to `ctrl+c` & `esc`, select filtering off, `spin` waiting for its function & returning
      its result, `huh.ErrUserAborted` & a done context mapped to one cancellation error), & a scripted fake in
      `cmd/helpers_test.go`. Verify a unit test that the fake answers in order, records every question & message, &
      fails the test on an unexpected question.

## 6. `doup_cli`: the `doup init` command

- [x] 6.1 Add `cmd/init.go` with `initCommand()` registered on the root command (`--dir`, no arguments, importing
      `time/tzdata`), the `newPrompter`, `runDiscoverInit`, `runInit` & `latestRelease` seams on `app`, the terminal
      check, discovery, & the existing config question. Verify unit tests in `cmd/init_test.go` for "Piped" (no prompter
      created, nothing discovered), "Given directory", "Not a repo", "Argument given" & "Existing config kept".
- [x] 6.2 Add the platform & GitHub questions in `cmd/init_github.go` (repository, API URL, Actions, existing workflow,
      schedule, hour, day, time zone with the machine's default per design D8, & token with the found app). Verify unit
      tests for "Platform detected", "Unknown host", "Platform without an origin", "github.com", "Enterprise Server",
      "GitHub questions without an origin", "Local path origin", "Existing workflow kept" (with `doup.yml` too),
      "Weekly", "Invalid hour", "Machine's time zone" (through the `machineTimeZone` seam, & `localTimeZone` unit tested
      from `TZ` & a fake `/etc/localtime` readlink), "UTC", "Existing app", "Workflow's own token" "Invalid repository"
      & "Spaces ignored".
- [x] 6.3 Add the ecosystems question, the summary & confirmation, & writing (release version per design D9, spinner,
      `runInit`, files written & plugins listed). Verify unit tests for "Ecosystems detected" (`found go.work & 2
      more`), "None chosen", "Writing declined", "Written", "Development build" (`latestRelease` used for `0.0.0-dev` &
      `0.2.0-rc.1`), "Latest release unreachable", `doup.lock` listed only when its report says written, "Registry
      fails" & "Stdout" (empty).
- [x] 6.4 Add the dry run & its token in `cmd/init_token.go` per design D11, & the next steps. Verify unit tests for
      "Dry run" (`runLocal` gets `DryRun`, the bot secret `github_token` with GitHub's hosts, & the root), "Dry run
      without an origin", the bot config's own `github_token` used without asking, "From the GitHub CLI" (with a fake
      `gh` on `PATH` or a seam), "Skipped", "Never shown" (the token masked in every message & in a `runLocal` error), a
      failing dry run still exiting `0` with the hint ("Dry run fails"), & the "GitHub App", "Enterprise Server next
      steps", "No GitHub Actions", "Workflow kept" & "Found app kept" next steps.
- [x] 6.5 Map cancellation per design D9 & D10: before writing to "Cancelled" & exit status 130, after writing to a
      skipped dry run. Verify unit tests for "Ctrl+C at a question" (fake returns the cancellation error: nothing
      written, non-zero, `runInit` never called), "Ctrl+C while resolving" (the fake `spin` reports interrupted &
      `runInit` returns a `PluginLockError` wrapping `context.Canceled`: "Cancelled" & 130, shown only after it
      returns), "Ctrl+C during the dry run" & "Esc at the token question" & "Ctrl+C as the files are written" (`spin`
      interrupted but `runInit` succeeded: files listed, dry run skipped with a warning) all warn, show the next steps &
      exit `0`. Also unit test the real `spin` with a fake function: it waits for the function after its context is
      cancelled & reports interrupted.
- [x] 6.6 Document `doup init` in `projects/doup_cli/README.md`: usage, the questions, the files it writes, the dry run
      & its token, next steps, cancelling & exit statuses. Update the command list & drop `init` from any "come later"
      list, & add the new files to the layout table. Verify `pixi run -- dprint check projects/doup_cli/README.md`
      passes & `go run ./projects/doup_cli/cmd init --help` matches the README.
- [x] 6.7 Add an end to end test in `projects/doup_cli/tests/init_test.go` that runs the built binary with stdin not a
      terminal ("Piped"): non-zero status, the message, & no file written in a temp git repo. Verify `pixi run -- task
      test:integration` (or the `tests` module's `go test`) passes.

## 7. Integration

- [x] 7.1 Run `pixi run -- task lint`, `pixi run -- task test` & `pixi run -- task build:doup_cli`, & verify they pass
      with every module tidy & the cross builds CGO free.
- [x] 7.2 Try `doup init` by hand in a temp clone of a github.com repo with a `go.mod`: answer every question, decline
      the dry run, & verify the files match the specs' layouts & `doup lock` reports everything kept. Then rerun it,
      press Esc at a question & Ctrl+C during the spinner, & verify "Cancelled", a non-zero status & no file changed.

## Workflow follow-up

- Verify the change with `/openspec-verify-change`, then archive it with `/openspec-archive-change`, checking ADR-0040
  is accepted & indexed.
