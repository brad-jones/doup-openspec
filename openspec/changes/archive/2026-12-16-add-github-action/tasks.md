# Tasks

## 1. Scaffolding

- [x] 1.1 Create `projects/doup_action/` with `package.json` (private, `"type": "module"`, depending on `@actions/core`
      & `@actions/tool-cache`, & dev depending on `@types/node`) & a `tsconfig.json`, per design Layout. Add
      `projects/doup_action` to the root `package.json` `workspaces`, & `/action.yml` to `.gitignore`. Run `pixi run --
      bun install` at the root. Verify `bun.lock` lists the new dependencies, & `git check-ignore action.yml
      projects/doup_action/dist/index.js projects/doup_action/bin/index.js` prints all three paths, but not
      `projects/doup_action/action.yml`.

## 2. Which doup to run

- [x] 2.1 Add `src/version.ts` with `resolveVersion(input, baked)`, per design Baking the version. Verify `bun test
      projects/doup_action` covers: "Referenced by tag" (baked `0.2.0`, no input → `0.2.0`), "Older doup" (input
      `v0.1.1` → `0.1.1`), & "Used from a checkout" (baked `0.0.0-dev`, no input → throws, saying to set `version`).
- [x] 2.2 Add `src/platform.ts`, mapping the runner to `linux-amd64` or `linux-arm64`, per design Installing. Verify
      unit tests for Linux x64 & arm64, "macOS runner" (throws naming macOS) & "Unsupported CPU" (throws naming the
      arch).

## 3. Installing doup

- [x] 3.1 Add `src/install.ts` with `downloadUrl(version, target)` & `installDoup(version)`: tool cache lookup,
      download, verify, extract, cache & `core.addPath`, in that order, per design Installing. Inject the tool-cache,
      verifier & `addPath` calls so they can be faked in tests. Verify unit tests for "Linux x64 runner" (the URL ends
      `/v0.2.0/doup-linux-amd64.tar.gz`), "Missing release" (the error names `9.9.9` & the URL), "Run twice in one job"
      (a cache hit downloads & verifies nothing, & still adds the cached dir to the PATH), & "Later step runs doup"
      (`addPath` gets the dir holding `doup`).
- [x] 3.2 Add the provenance check: run `gh attestation verify <archive> --repo brad-jones/doup-openspec` with
      `GH_HOST=github.com` & `GH_TOKEN` taken from the step's own `GH_TOKEN`, else the token, per design Verifying
      provenance. Verify unit tests with a faked `gh` for "Genuine archive" (exit 0 → extracted & cached) & "Tampered
      archive" (non-zero exit → throws saying the provenance couldn't be verified, & nothing is extracted or cached), a
      test that a missing `gh` gives the same error, & tests that the step's `GH_TOKEN` wins over the token.

## 4. doup's environment & arguments

- [x] 4.1 Port `src/env.ts` (`buildDoupEnv`, `hasBotConfigFile` & `splitArgs`) from the Rust version without
      `gitBackend`, per design Building doup's environment. Verify unit tests ported from its `action.test.ts`, covering
      every `github-action/run` scenario: "Repo of the workflow", "Bot config file" (a `doupbot.yaml` in a parent of a
      temp working dir), "Repos in the env", "Not in a workflow", "Cloning the workflow's repo", "User's own auth",
      "github.com" (three hosts), "Enterprise Server" (only `ghe.example.com`), "User's own secret", "GitHub App token"
      (the input replaces an existing `GITHUB_TOKEN`), "Default", "Any command", "Quoted argument" & "Unterminated
      quote".

## 5. The action

- [x] 5.1 Add `src/main.ts`, which reads the inputs, resolves the version, installs doup, builds the env, masks the
      token with `core.setSecret`, spawns `doup` with `stdio: "inherit"` & fails the step on a non-zero exit, per design
      Building doup's environment. Inject the spawn & `core` calls. Verify unit tests for "Success", "Update with a
      failed repo" (exit 1 → `setFailed` says doup exited with code `1`), "Token echoed" (`setSecret` is called with the
      token before spawning) & empty `args` (fails without spawning).
- [x] 5.2 Add the action's source `projects/doup_action/action.yml`: name, description, branding, the `token` (default
      `${{ github.token }}`), `args` (default `update`) & `version` inputs, & `runs: { using: node24, main:
      projects/doup_action/dist/index.js }`, relative to the root copy release PRs write, per design Layout. Verify
      `pixi run -- task lint` passes, so jactionlint & dprint accept it.
- [x] 5.3 Add `projects/doup_action/scripts/build.ts`, a Crust script with `--version` & `--out` flags, that bundles
      `src/index.ts` for node as ESM with `define` & `banner` set, per design Baking the version. Add the
      `build:doup_action` task (with `VERSION` & the version stamp, `sources` & `generates`), register it in `build`, &
      add `./projects/doup_action/` to `test:unit`'s `bun test`. Verify `VERSION=1.2.3 pixi run -- task
      build:doup_action` writes `projects/doup_action/bin/index.js` whose first line is `// doup action 1.2.3`, a plain
      `task build:doup_action` gives `// doup action 0.0.0-dev`, `git status` shows no tracked file changed, & `pixi
      run -- task test:unit` runs the action's tests.
- [x] 5.4 Write `projects/doup_action/README.md`: what the action does, its inputs & defaults, a workflow example pinned
      by SHA with its version comment, a GitHub App token example, the env vars it sets & that the user's env wins,
      Linux only, verification & `GH_TOKEN` on GHES, that only release tags are supported, & how to build & test it. Add
      a short "GitHub Action" section to the root `README.md` linking to it. Verify `pixi run -- dprint check` passes.

## 6. Releasing the action

- [x] 6.1 In `.github/workflows/ci-cd.yaml`, upload `projects/doup_action/bin/index.js` as the `action` artifact from
      the `build` job. In `release-prepare`, download it into `projects/doup_action/dist/` & remove `add-paths` from the
      `create-pull-request` step, per design Layout & Tasks & CI. Verify `pixi run -- task lint` passes.
- [x] 6.2 In `scripts/release-prepare.ts`, copy `projects/doup_action/action.yml` to the root & force-add it &
      `projects/doup_action/dist/index.js` in `prepareRelease`, failing with an error naming the bundle when it's
      missing. Also list the `action` artifact in the PR's artifact table as committed to the PR, not published. Verify
      `scripts/release-prepare.test.ts` covers the new row & the missing bundle error, & that in a temp git repo with
      `dist/` & `/action.yml` ignored, both end up staged (`git diff --staged --name-only` lists them) & the root
      `action.yml` is the source's bytes.
- [x] 6.3 In `scripts/release.ts` `verify`, check that the checked out commit has the root `action.yml`, the same as
      `projects/doup_action/action.yml`, & `projects/doup_action/dist/index.js`, & that the bundle's first line is `//
      doup action <version>`, before anything is published, per design Tasks & CI. Verify `scripts/release.test.ts`
      covers "Action missing from the merged commit" (either file), a root `action.yml` that differs from its source &
      "Action built with another version", & that a matching action passes.
- [x] 6.4 Update `docs/releasing.md` for the action: built by `build`, committed by the release PR, checked by the
      release, & that local builds go to `projects/doup_action/bin/`. Link ADR-0035 instead of ADR-0033. Verify `pixi
      run -- dprint check` passes & `grep -rn 0033 docs/releasing.md` finds nothing.

## 7. Integration checks

- [x] 7.1 Run the bundle locally as GitHub would, against the released doup `0.1.1`: `VERSION=0.0.0-dev task
      build:doup_action`, then `node projects/doup_action/bin/index.js` with `INPUT_VERSION=0.1.1`, `INPUT_ARGS=update
      --dry-run`, `INPUT_TOKEN` set to a token, `GITHUB_REPOSITORY=brad-jones/doup-openspec`,
      `GITHUB_SERVER_URL=https://github.com`, & `RUNNER_TOOL_CACHE` & `RUNNER_TEMP` set to temp dirs. Verify the archive
      is downloaded & verified, doup's dry run report plans updates for this repo, the process exits 0, & a second run
      hits the tool cache.
- [x] 7.2 Verify `pixi run -- task lint`, `pixi run -- task test:unit` & `pixi run -- task build` all pass, & `pixi
      run -- openspec validate add-github-action --strict` reports the change valid.

## Workflow follow-up

- After this change is merged, check the next release PR commits `projects/doup_action/dist/index.js` with the release's
  banner, & that its release job's verify passes.
- Once that release is out, the later `update.yaml` change can use `brad-jones/doup-openspec@<sha> # v<version>`.
- Archive the change once it's released.
