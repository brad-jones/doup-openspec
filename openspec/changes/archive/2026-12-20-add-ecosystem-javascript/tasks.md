## 1. Module scaffold & config

- [x] 1.1 Create `projects/doup_ecosystem_javascript` (`cmd/main.go` serving the ecosystem exports, `go.mod`, `tests/`
      module) & register both in `go.work`; `pixi run -- task tidy` & `CGO_ENABLED=0 go build ./...` pass.
- [x] 1.2 `cmd/config.go`: `node_image`/`bun_image` settings, `InvalidConfig` naming the settings, unit tests for valid,
      invalid & ignored settings (spec: config).

## 2. Manifests, projects & registries

- [x] 2.1 `cmd/walk.go` & `cmd/project.go`: walk with `node_modules`/`.git`/symlink/`.gitignore` skipping; projects,
      workspace patterns, package manager detection, conflicting lock files; unit tests for each discovery scenario.
- [x] 2.2 `cmd/manifest.go` & `cmd/yamlfile.go`: declarations (sections, nested `overrides`, catalogs, aliases, skipped
      specifiers) with their edit paths, & format-preserving edits for JSON & YAML; unit tests incl. tabs, comments &
      CRLF kept.
- [x] 2.3 `cmd/registry.go`: `.npmrc`, `bunfig.toml`, `.yarnrc.yml` registries, scopes, credentials, env references,
      path-scoped credentials, forwarded env; unit tests for precedence & credential scoping.
- [x] 2.4 `cmd/lock*.go`: locked version readers (a binary `bun.lockb` reports no lock) for bun.lock, package-lock.json,
      pnpm-lock.yaml, yarn.lock classic & berry, with member-specific copies; unit tests on fixtures of each format.
- [x] 2.5 `cmd/range.go`: bump, widen & allows per range style; table tests for every style in the versions spec.
- [x] 2.6 `DiscoverDeps` assembling dependencies (merge by name & registry, `currentVersion`, occurrences, lock paths);
      unit tests for the monorepo & lock scenarios.

## 3. Versions & release notes

- [x] 3.1 `cmd/packument.go` & `cmd/versions.go`: registry fetch (`Http`, `NotFound`, `InvalidResponse`), eligibility,
      `next`/`latest`; unit tests with an `httptest` registry.
- [x] 3.2 `cmd/notes.go`: `fetchReleaseNotes` & `resolveSources` (repository forms, directory, tag prefixes, no
      repository); unit tests.

## 4. Applying updates

- [x] 4.1 `cmd/apply.go`: recheck, compute all manifest edits, write atomically; unit tests for stale declarations &
      aliases.
- [x] 4.2 `cmd/tools.go`: the `tool` interface & the five adapters' images, commands, env & cache (incl. pinned versions
      via Corepack/`npx`, `bun.lockb` migration flag); unit tests of the command plans against a fake `host.run`.
- [x] 4.3 `cmd/apply.go` lock step: refresh, targeted update only for locked in-range occurrences, restore of rewritten
      manifests, `bun.lockb` removal & Yarn Classic `node_modules` cleanup; unit tests against a fake `host.run`.
- [x] 4.4 `tests/e2e`: build the binary, drive it over JSON-RPC against fixture registries, & (with Docker) run the real
      tools for bun, npm, pnpm, yarn classic & yarn berry; the image starts & exits when stdin closes; `pixi run -- task
      test:e2e` passes locally or skips only on missing Docker.

## 5. Build, release & docs

- [x] 5.1 `Taskfile.yaml`: `build:doup_ecosystem_javascript` & `:image` (the image labelled with the local notes-github
      image ID), wired into `build` & `build:doup_plugins`; `task build:doup_ecosystem_javascript:image` produces an
      image whose `dev.doup.notes.github` label is set.
- [x] 5.2 `Dockerfile`; `scripts/release-artifacts.ts`, `scripts/image-build.ts`, `scripts/release.ts` & the CI
      workflow: the new image, pushed after notes-github, labelled with its digest & attested; `bun test scripts` passes
      with new tests for the label & push order.
- [x] 5.3 README of the module (settings, what is updated, lock files per tool, registries, notes, development), a
      mention in the root README's plugin list & the ADR index; `pixi run -- task lint` & `pixi run -- dprint check`
      pass.

## Workflow follow-up

- Verify, sync the delta specs into `openspec/specs/`, archive the change & push the pull request.
