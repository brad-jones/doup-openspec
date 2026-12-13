# Tasks

## 1. Scaffold the module

- [x] 1.1 Create `projects/doup_config` (`go mod init github.com/brad-jones/doup-openspec/projects/doup_config`) with
      `src/` & `src/schemas/`, & `projects/doup_config/tests` as its own module (with a `replace` to `..`). Register
      both with `go work use`. Verify `go work edit -json` lists both.
- [x] 1.2 Add an empty `lib.go` (`package doupconfig`) & a skeleton `README.md` (purpose, file table, testing). Verify
      `pixi run -- task tidy` & `CGO_ENABLED=0 go build ./...` succeed in both modules.

## 2. Loading core (ported from doup-go)

- [x] 2.1 Port `value.go`, `yaml.go`, `env.go`, `interpolate.go`, `schema.go` & `errors.go` from doup-go's
      `doup_config/src`, with their unit tests, repointing imports at this module. Leave out the errors D2 drops. Verify
      `go test ./src/...` passes for env overrides, per-repo scopes, malformed env var names, `${env:}` references
      (default, escape, one pass, allow list) & schema errors that never contain values.
- [x] 2.2 Port `config_file.go` (the `ConfigFile` type set, `Load`, `Loaded`, the views, `LocateFile`, `FromFile`,
      `FromJSON`, `FromYAML`, `FromEnv`, `Save`, `ToFile`, `ToJSON`, `ToYAML` & the `With*` options) with its unit
      tests. Verify unit tests cover extension handling, JSON output format & `ErrNoSource` on the merged view.
- [x] 2.3 Add `tests/locate_test.go`, `tests/save_test.go` & `tests/load_test.go` (ported from doup-go). Verify the
      integration tests pass for:
  - nearest dir & extension precedence;
  - stopping at `.git` (a dir & a worktree file);
  - YAML save keeping comments & file permissions;
  - an env-only config.
- [x] 2.4 Document finding files, validation, the views, env vars, env references & errors in `README.md`. Re-export the
      public API in `lib.go`. Verify the README examples match the code by compiling them as `Example` tests.

## 3. Network rules & secrets (D3, D9)

- [x] 3.1 Create `projects/doup_netrule` (`go mod init github.com/brad-jones/doup-openspec/projects/doup_netrule`) with
      `src/`, a skeleton `lib.go` (`package doupnetrule`) & `README.md`, & register it with `go work use`. Verify `go
      work edit -json` lists it & `CGO_ENABLED=0 go build ./...` succeeds.
- [x] 3.2 Port the rule parser from doup-go's `doup_proxy` into `src/rule.go`, without the matching logic: `Rule` (host,
      wildcard, IP or CIDR, & an optional port), `ParseRule` & `RuleError`. Re-export them in `lib.go`, & document the
      grammar in `README.md`. Verify table tests cover every scenario in `specs/network-rules/spec.md`, & that `go list
      -deps ./...` shows only standard library packages.
- [x] 3.3 Make `doup_config` require `doup_netrule` (a `replace` pointing at `../doup_netrule`, then `pixi run -- task
      tidy`). Add an unexported helper that validates a `[]string` of rules with `ParseRule` & wraps failures in
      `InvalidNetworkRuleError`. Verify a unit test shows the error names the rule, & that `GOWORK=off go build ./...`
      succeeds in `doup_config` & its `tests` module.
- [x] 3.4 Add `src/secret.go`: a plain `BotSecret` (a `value` or one of the `azure`, `jfrog`, `aws`, `cloudsmith` &
      `gcp` OIDC credential structs, plus `hosts`), a redacting `SecretValue` (`String`, `GoString` & `LogValue`), & a
      `ProxyCache` with config's own default constants. Verify tests show that `fmt` (`%v`, `%+v`, `%#v`) & a slog JSON
      handler never print a value, & that `ProxyCache` gives the default limits when only one is set.

## 4. Bot config

- [x] 4.1 Write `src/schemas/bot.schema.json`, adapted from doup-go's. Use the new `$id`, snake_case keys, `repos`,
      `auth`, `concurrency`, `repo_env`, `secrets` (with OIDC providers), `network` & `proxy` (`disabled`, `cache`,
      `image`). Verify unit tests show valid examples pass & typo'd, camelCase or wrongly typed keys fail at the right
      pointer.
- [x] 4.2 Port `bot.go` & `ssh.go`:
  - shared `auth` & `ForOrigin`;
  - auth that matches the origin;
  - SSH key reading & checks;
  - concurrency defaults;
  - `RepoEnv`;
  - `ProxyCache`;
  - network rules checked with the helper from 3.3, skipping `${env:}` values in the literal view;
  - `LoadBotOrDefault`.

  Verify unit tests cover every scenario in `specs/config/bot-config/spec.md` that needs no disk.
- [x] 4.3 Add `tests/ssh_test.go` for `key_path` resolution (next to the config, then the current dir, & the error
      listing both) & for encrypted or non-OpenSSH keys. Verify it passes.
- [x] 4.4 Document the bot config in `README.md` (an annotated example & a rules list) & re-export its types in
      `lib.go`. Verify `go vet ./...` passes.

## 5. Plugin references (D4)

- [x] 5.1 Add `src/semver.go`, wrapping Masterminds/semver/v3 as `Range`:
  - strict exact versions;
  - detecting exact versions before ranges;
  - npm's pre-release rule;
  - `HighestMatchingTag`.

  Verify table tests use npm's documented examples (caret & tilde on 0.x, x-ranges, hyphen ranges, `||`, pre-releases) &
  ignore `v1.2.3` & `latest` tags.
- [x] 5.2 Add `src/plugin_ref.go` (`PluginRef`, `ImageRef`, `ScriptRef`, parsing by role, short name expansion to
      `ghcr.io/brad-jones/doup-openspec/<role>-<name>`, `Official`). Verify table tests cover every scenario in
      `specs/config/plugin-references/spec.md` except script file checks, including the `:^1.2.3` error that suggests
      `@`.
- [x] 5.3 Add plugin `Name()`: the `id` when set, otherwise the official short name, the script stem, or the repository
      without its registry & with `/` as `-`. Verify table tests cover the four naming scenarios in
      `specs/config/repo-config/spec.md`.

## 6. Repo config

- [x] 6.1 Write `src/schemas/repo.schema.json`: `with`, `platform`, `ecosystems` (min 1) & a plugin with an optional
      `id` (`[a-z][a-z0-9-]*`), `use` (no `${env:}` allowed), free-form `with` & `network` (`false` or
      `allow`/`deny`/`cache`). There is no `registry` field. Verify schema unit tests accept valid examples & reject a
      missing platform, empty ecosystems, an env reference in `use` & an invalid `id`.
- [x] 6.2 Port `repo.go`:
  - `Plugins()` & `LockPath()`;
  - the shallow merge of the shared `with` in the merged view;
  - per-plugin network rule checks;
  - `${secret:NAME}` syntax checks & escaping, with `${secret:` escaped in inserted env values;
  - the plugin id checks (D10): unique ids, & no id equal to another plugin's name.

  Every `use` is parsed in `hydrate` with its role. Verify unit tests cover the shared `with`, secret syntax, the
  smuggled reference scenario, & every scenario of the "Plugin ids" & "The same plugin may be used more than once"
  requirements.
- [x] 6.3 Add the `WithBotConfig` option (D5), which fails with `UnknownSecretError` or `SecretsNeedNetworkError`,
      naming the plugin & the pointer. Verify unit tests cover both errors, a load without the option (syntax only) &
      the `repo_env` allow list, with & without a default.
- [x] 6.4 Check script plugins in `hydrate` (D7): resolve against the config dir & the repository root, check the
      extension, follow symlinks, require a regular file & reject escapes. Add `tests/script_test.go`. Verify the
      integration tests cover an existing `.ts` & `.py`, a missing file, `../` escapes, a symlink pointing outside the
      repo & an unsupported extension.
- [x] 6.5 Document the repo config, plugin references (every `use` form), plugin ids & repeated plugins, & secret
      references in `README.md`, & re-export the types in `lib.go`. Verify `go vet ./...` passes.

## 7. Lock file (D6)

- [x] 7.1 Add `src/lock.go`:
  - `DoupLockFile`, `ParseLock` & `LoadLock` (nil when missing);
  - `UnsupportedLockVersionError`;
  - `Find`, `Insert` & `Retain`;
  - `MarshalTOML`, which sorts & writes the header comment.

  Requirements match with whitespace collapsed. Verify unit tests cover every scenario in
  `specs/config/lock-file/spec.md` except the atomic write, including a byte-identical round trip.
- [x] 7.2 Add `Write(path)` (temp file in the same dir, fsync, rename) & `tests/lock_test.go`. Verify the integration
      tests show a missing lock reads as nil, a write is atomic (a failing write leaves the old file intact) & an
      unchanged lock is rewritten with identical bytes.
- [x] 7.3 Document the lock file in `README.md` (an example TOML & its matching rules) & re-export it in `lib.go`.
      Verify `go vet ./...` passes.

## 8. Integration checks

- [x] 8.1 Add `tests/e2e_test.go`. It loads a bot config & a repo config from a temp repo with env overrides, `${env:}`
      references, secrets, an image plugin, a range plugin, a script plugin & a lock file, then finds every image plugin
      in the lock. Verify it passes.
- [x] 8.2 Run `pixi run -- task lint` (tidy check, golangci-lint, dprint) & `pixi run -- task test`, & run
      `CGO_ENABLED=0 go build ./...` in all three modules. Also check that `go list -deps ./...` in
      `projects/doup_config` lists no `projects/` module other than `doup_netrule` (D3). Verify all succeed.
- [x] 8.3 Check every requirement in `specs/config/*/spec.md` & `specs/network-rules/spec.md` is covered by a test.
      Verify by mapping each requirement's scenarios to the test(s) that cover them.

## Workflow follow-up

- Once reviewed, accept ADR-0016 with the `adr` skill (set `status: accepted` & update the index).
- Archive the change with the `openspec-archive-change` skill, checking the ADR index is current first (per the
  project's archive guidance).
