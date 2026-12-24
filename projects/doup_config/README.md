# doup_config

Loads, validates and saves doup's config files: the bot config, the per-repo config and the per-repo lock file. The rest
of doup reads config through this module and never parses the files itself.

Ported from [doup-go's `doup_config`](https://github.com/brad-jones/doup-go/tree/master/projects/doup_config), with
plugin references & the lock file changed for OCI image & script plugins
([ADR-0002](../../docs/decisions/0002-plugins-are-oci-containers-speaking-json-rpc.md),
[ADR-0010](../../docs/decisions/0010-script-plugins-declare-dependencies-inline.md),
[ADR-0017](../../docs/decisions/0017-reference-plugins-by-image-with-ranges-after-at.md)). Config files are JSON or
YAML, described by JSON Schema ([ADR-0016](../../docs/decisions/0016-describe-config-files-with-json-schema.md)).

| Type                 | File names                                    | Env prefix  | Schema                                             |
| -------------------- | --------------------------------------------- | ----------- | -------------------------------------------------- |
| `DoupBotConfigFile`  | `doupbot.json`, `doupbot.yaml`, `doupbot.yml` | `DOUP_BOT`  | [bot.schema.json](./src/schemas/bot.schema.json)   |
| `DoupRepoConfigFile` | `doup.json`, `doup.yaml`, `doup.yml`          | `DOUP_REPO` | [repo.schema.json](./src/schemas/repo.schema.json) |
| `DoupLockFile`       | `doup.lock`                                   | n/a         | n/a                                                |

- The **bot config** sets up the bot itself: which repos to update, how to authenticate to each, how much work to do at
  once, the secrets plugins may use & the network they may reach.
- The **repo config** sits at the root of each repo being updated: which platform plugin to open pull requests with, and
  which ecosystem plugins to update dependencies with.
- The **lock file** sits next to the repo config & pins every image plugin to an exact tag & digest, see
  [below](#the-lock-file).

This module describes config & checks it is valid, nothing more. It does not talk to registries or the proxy, or turn
secret references into placeholders. It holds the bot admin's choice of the image a script plugin runs in, & its
default, but running it is up to the host. It never imports the proxy: the network rule grammar they share lives in
[doup_netrule](../doup_netrule/) ([ADR-0018](../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)).

## Layout

| Path                                                                                                                                                                                                     | Holds                                                                                         |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| [lib.go](./lib.go)                                                                                                                                                                                       | The public API: re-exports only.                                                              |
| [src/config_file.go](./src/config_file.go)                                                                                                                                                               | `Load`, the views, `LocateFile`, the `From*`/`To*`/`Save` functions & the options.            |
| [src/bot.go](./src/bot.go), [src/ssh.go](./src/ssh.go)                                                                                                                                                   | The bot config & its SSH keys.                                                                |
| [src/repo.go](./src/repo.go)                                                                                                                                                                             | The repo config, plugin ids & script plugins.                                                 |
| [src/plugin_ref.go](./src/plugin_ref.go), [src/semver.go](./src/semver.go)                                                                                                                               | Plugin references & npm style ranges.                                                         |
| [src/secret.go](./src/secret.go), [src/network.go](./src/network.go)                                                                                                                                     | Secrets (redacted when printed), OIDC credentials, the proxy cache & network rules.           |
| [src/lock.go](./src/lock.go)                                                                                                                                                                             | The lock file.                                                                                |
| [src/env.go](./src/env.go), [src/interpolate.go](./src/interpolate.go), [src/value.go](./src/value.go), [src/yaml.go](./src/yaml.go), [src/schema.go](./src/schema.go), [src/errors.go](./src/errors.go) | Env overrides & references, generic values, YAML saving, schema errors & error types.         |
| [src/schemas/](./src/schemas/)                                                                                                                                                                           | The JSON Schemas, embedded with `//go:embed`. The source of truth for what a config may hold. |
| [tests/](./tests/)                                                                                                                                                                                       | Integration & end to end tests, through the public API only.                                  |

## Usage

```go
import doupconfig "github.com/brad-jones/doup-openspec/projects/doup_config"

// Find doupbot.{json,yaml,yml} in the current dir or a parent, then apply DOUP_BOT_* env vars over it.
loaded, err := doupconfig.Load[doupconfig.DoupBotConfigFile]()
if err != nil {
	return err
}
bot := loaded.Merged

for index, repo := range bot.Repos {
	// ...clone repo.Origin into dir...

	// Find doup.{json,yaml,yml} in dir or a parent up to the repo root, then apply DOUP_REPO_* and DOUP_REPO_<index>_*
	// env vars over it. Its `${env:...}` references may only name the vars the bot config's `repo_env` allows & its
	// `${secret:...}` references must name secrets the bot config has.
	loaded, err := doupconfig.Load[doupconfig.DoupRepoConfigFile](
		doupconfig.WithStartDir(dir),
		doupconfig.WithEnvScope(doupconfig.RepoEnvPrefix(index)),
		doupconfig.WithEnvAllow(bot.RepoEnv.Allows),
		doupconfig.WithBotConfig(bot),
	)
	if err != nil {
		return err
	}

	lock, err := doupconfig.LoadLock(loaded.File.LockPath())
	// ...for each plugin, find its entry with lock.Find(plugin.Reference())...
}
```

Every function that works on a config file is generic over `ConfigFile`, the type set `DoupBotConfigFile |
DoupRepoConfigFile`. You only ever write the first type parameter, eg: `Load[DoupBotConfigFile]()`; the second
(`ConfigFilePtr`) is inferred.

`Load` returns a `*Loaded[T]` with two copies, or views, of the config:

- `Merged`: the resolved view (`ViewResolved`). The file with env overrides applied,
  [env var references](#env-var-references) resolved and config wide defaults applied (the repo config's top-level
  `with`, the bot config's top-level `auth`). Use this to read config. It has no source path, so `Save()` fails with
  `ErrNoSource`, and env overrides & resolved references (which may hold secrets) never end up in the file.
- `File`: the literal view (`ViewLiteral`). Exactly what is in the file, `${env:...}` references and all, or nil when no
  file was found. Use this to change and `Save()` the config, back to the path it was loaded from.

With no file, `Merged` is built from the env alone. Either way it is validated against the schema as a whole.

`LoadBotOrDefault` is the same, except that a missing file with no `DOUP_BOT_REPOS__*` env vars gives a config with no
repos rather than a schema error. Local mode uses it, as it needs no repos but still honours the rest of the bot config,
eg: `DOUP_BOT_CONCURRENCY__GIT_OPERATIONS`.

`Load`, `LoadBotOrDefault` & `FromEnv` take functional options:

| Option                | Does                                                                                                              |
| --------------------- | ----------------------------------------------------------------------------------------------------------------- |
| `WithStartDir(dir)`   | Where to start looking for the file, the current dir by default. Also where script plugins are found without one. |
| `WithEnvScope(scope)` | Layers a further env prefix over the type's, eg: `DOUP_REPO_0`, see [per-repo overrides](#per-repo-overrides).    |
| `WithEnvAllow(fn)`    | Limits which env vars `${env:...}` may reference, see [env var references](#env-var-references).                  |
| `WithBotConfig(bot)`  | Checks a repo config's `${secret:...}` references against the bot config, see [secrets](#secret-references).      |
| `WithEnviron(env)`    | Uses `KEY=VALUE` pairs instead of the process env, for both overrides & references. Lets tests avoid `t.Setenv`.  |

The rest of the API does each step on its own:

| Function / method                           | Does                                                                                     |
| ------------------------------------------- | ---------------------------------------------------------------------------------------- |
| `LocateFile[T](startDir)`                   | Walks up from `startDir` (default: current dir) to the first config file, see below.     |
| `FromFile[T](path)` / `config.ToFile(path)` | Reads or writes JSON or YAML, chosen by the extension (`.json`, `.yaml`, `.yml`).        |
| `FromJSON[T](data)` / `FromYAML[T](data)`   | Parses, validates and hydrates bytes, giving the literal view.                           |
| `config.ToJSON()` / `config.ToYAML()`       | Serializes back to bytes.                                                                |
| `FromEnv[T](opts...)`                       | Builds a config from env vars alone, giving the resolved view.                           |
| `config.Save()`                             | Writes back to where `FromFile` read it from, keeping a YAML file's comments, see below. |
| `config.Source()`                           | The path the config was loaded from, empty if none.                                      |

Any other extension fails with an `UnsupportedExtensionError`. Every config round trips: `$schema` is kept (as
`SchemaURI`) if the file has one, and an SSH key given as a `key_path` is written back as the path, not the key. JSON is
written with 2 space indents, sorted map keys & a trailing newline. YAML is written in block style, with 2 space
indents.

`Save()` edits a YAML file in place with [go.yaml.in/yaml/v4](https://github.com/yaml/go-yaml)'s node API: only the
values that changed are replaced, so comments, quoting, flow style & key order survive. The file is re-encoded though,
so **blank lines are dropped & indentation is normalized**. A JSON file is rewritten whole. An existing file keeps its
permissions.

A sequence that only had items removed (eg: an ecosystem taken out of `ecosystems`) loses those items along with their
comments, & every other item keeps its own comments. Items are compared as they save, so one written in another form
than it saves in (eg: `network: true`, saved as `network: {}`) still keeps its comments. As YAML attaches a comment
directly under a sequence's key to its first item, removing the first item drops that comment too. Any other change to a
sequence is patched item by item, by position. A value saved as another type than written (eg: `network: "false"`, saved
as `network: false`) loses the quoting it no longer needs, so it reads back as saved & the file keeps its comments.

### Finding the file

`LocateFile` looks in `startDir`, then each parent in turn, and returns the first file it finds (`""` for none). The
nearest dir wins, and within a dir `.json` beats `.yaml`, which beats `.yml`. A dir with a config file's name is
skipped. The repo config searches no higher than the first dir containing `.git` (a dir, or a file in a linked
worktree), so a repo without a config never picks one up from outside it, eg: from `/tmp` above a clone. The bot config
searches all the way up.

### Validation

Every way of building a config goes through the same steps:

1. For the resolved view only, `${env:...}` references are resolved, see [below](#env-var-references). The literal view
   only checks they are well formed.
2. The generic value is validated against the type's JSON schema, so the schema files are not needed at runtime. Keys
   the schema doesn't define are rejected, except in a `with`, which takes any key. Every key is snake_case.
3. It is decoded into the Go type with `encoding/json/v2`. As env values are always strings, every `bool` field accepts
   `"true"`/`"false"` & every number field a string of digits (the schemas only allow those strings where it matters).
4. `hydrate(baseDir, view)` runs, for checks the schema can't express. `baseDir` is the config file's dir (or the start
   dir with no file), for resolving relative paths. For the bot config this fills in defaults (`concurrency`), reads
   every `key_path` into `Key` and checks each SSH key is an OpenSSH private key without a passphrase. For the repo
   config it parses every plugin's `use` (& checks any script), checks plugin ids & `${secret:...}` syntax. For both,
   every network rule is checked. In the literal view a value that uses `${env:...}` is skipped, as it is only known
   once resolved.
5. For the resolved view only, `applyDefaults()` fills values in from config wide defaults, then (`WithBotConfig`) the
   repo config is checked against the bot config.

## The bot config

```yaml
$schema: https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_config/src/schemas/bot.schema.json
concurrency: # optional, as is every limit in it
  repos: 4 # repos updated at once
  plugin_calls: 8 # plugin calls in flight at once, per repo
  apply_updates: 2 # dependency updates applied at once across every repo
  git_operations: 4 # git operations reaching a repo's remote at once, per repo
auth: # optional, used by every repo without an `auth` of its own
  https: # for repos with an https:// or http:// origin
    user: x-access-token
    pass: ${env:GITHUB_TOKEN}
  ssh: # for every other repo
    key_path: /path/to/id_ed25519
repo_env: [SOME_VAR] # env vars each repo's doup.yaml may reference; optional, defaults to none, or `allow_any`
secrets: # optional, secrets plugins may use as `${secret:NAME}` but never see
  github_token:
    value: ${env:GITHUB_TOKEN}
    hosts: [api.github.com, github.com, "*.githubusercontent.com"] # the only places it's ever sent
  jfrog: # minted by the proxy from a GitHub Actions OIDC ID token, needs `id-token: write`
    oidc: { provider: jfrog, url: https://acme.jfrog.io, provider_name: github }
    hosts: [acme.jfrog.io]
network: # optional
  allow: [api.github.com, "*.githubusercontent.com"] # no plugin may reach anything else, on top of its own allow
  deny: [169.254.169.254] # no plugin may ever reach these, added to every plugin's deny
proxy: # optional
  disabled: false # `true` turns the proxy off: plugins get the real secrets & no network rule is enforced
  cache: { max_size: 1073741824, max_entry_size: 104857600 } # the defaults, or `false` to turn it off
  image: ghcr.io/acme/doup-proxy:1.2.3 # defaults to the proxy image of the running doup version
script_runtimes: # optional, the images script plugins run in
  typescript: docker.io/oven/bun:1.3-slim@sha256:... # defaults to docker.io/oven/bun:1-slim, needs `bun` 1.1+ on PATH
repos:
  # No auth: uses the top-level `auth.https` if given, otherwise the existing Git and SSH setup.
  - origin: https://github.com/owner/repo.git

  # An https:// or http:// origin takes a username and password (eg: a token).
  - origin: https://github.com/owner/repo.git
    auth:
      user: x-access-token
      pass: ghp_...

  # Any other origin (ssh:// or user@host:path) takes a private key, inline or as a path.
  - origin: git@github.com:owner/repo.git
    auth:
      key: |
        -----BEGIN OPENSSH PRIVATE KEY-----
        ...
        -----END OPENSSH PRIVATE KEY-----
  - origin: ssh://git@github.com/owner/repo.git
    auth:
      key_path: /path/to/id_ed25519
```

- `repos` must have at least one repo, except when loaded with `LoadBotOrDefault`.
- `auth` must match the origin: `user` + `pass` for HTTP(S), and exactly one of `key` or `key_path` otherwise. In Go a
  repo's `Auth` is a `*DoupBotRepoAuth` with exactly one of `HTTPS` or `SSH` set.
- The top-level `auth` is shared: in the resolved view, every repo without an `auth` of its own gets a copy of
  `auth.https` if its origin is `http(s)://`, otherwise of `auth.ssh` (when given), see `DoupBotAuth.ForOrigin`. A
  repo's own `auth` always replaces it whole, the two are never merged.
- SSH keys must be OpenSSH private keys (`-----BEGIN OPENSSH PRIVATE KEY-----`) without a passphrase. A relative
  `key_path` is looked for next to the config file first, then in the current dir. A key found in neither fails with an
  `SSHKeyNotFoundError`, listing where it looked. After loading, an `SSHAuth`'s `Key` is always set, with `KeyPath` also
  set, exactly as written, if that is where it came from.
- Every `concurrency` limit must be 1 or more, a missing one is filled in with its default (`DefaultConcurrency()`).
- `repo_env` (`RepoEnv`) lists the env vars that the doup config of each repo may [reference](#env-var-references), as
  anyone who can commit to a repo can write its config, while the bot's env may hold every repo's secrets. It defaults
  to none. `allow_any` (`RepoEnv.AllowAny`) allows every var, accepting that risk. Pass `bot.RepoEnv.Allows` to
  `WithEnvAllow`.
- `secrets` map snake_case names (`[a-z][a-z0-9_]*`) to a `BotSecret`: a `Value` (a `SecretValue`) or an `OIDC`
  credential, & at least one of `Hosts`, the only destinations it is ever sent to. An `oidc` credential names its
  `provider` & that provider's fields: `azure` (`tenant_id`, `client_id`), `jfrog` (`url`, `provider_name`), `aws`
  (`region`, `account_id`, `role_name`, `domain`, `domain_owner`), `cloudsmith` (`namespace`, `service_slug`,
  `audience`) or `gcp` (`workload_identity_provider`). Config only describes them, minting is up to the proxy. Secrets
  are only ever defined here.
- A `SecretValue` prints & logs as `<redacted>` (`fmt` with any verb, `log/slog`) wherever it is held, as do
  `BotSecret`, `BotSecrets` & a whole `DoupBotConfigFile` (which also leaves out repo credentials). JSON & YAML still
  hold the real value so a config round trips. Convert it with `string(value)` to get the real value.
- `network.allow`, `network.deny`, & every secret's `hosts`, are [network rules](../doup_netrule/README.md), checked
  when the config is loaded (a rule using `${env:...}` only in the resolved view), failing with an
  `InvalidNetworkRuleError` that names the rule & where it is. They stay the strings written in the config.
- `proxy.cache` (a `ProxyCache`) is the response cache shared by every plugin. It takes `true`/`false` (or
  `"true"`/`"false"` from the env) or its limits in bytes. Its zero value is on, with the default limits (1 GiB & 100
  MiB, `DefaultCacheMaxSize` & `DefaultCacheMaxEntrySize`); `Limits()` gives its limits. `proxy.disabled` turns the
  proxy off, & `cache` & `image` are then ignored, so read the effective cache with `ProxyConfig.CacheLimits()`, which
  is off when the proxy is. An unset `proxy.image` stays empty, whoever launches the proxy applies its default.
- `script_runtimes` (a `ScriptRuntimes`) are the images script plugins run in, by language. `typescript` is the image
  TypeScript & JavaScript scripts run in, `DefaultTypeScriptRuntime` (`docker.io/oven/bun:1-slim`) when it is not set,
  read with `TypeScriptImage()` (on the config or its `ScriptRuntimes`). The host runs `bun` as the container's
  entrypoint, so the image must have `bun` on its `PATH`, a Bun 1.1 or later (for `--install=fallback` & versioned
  imports). It is never locked: a tag runs whatever its registry has under it, so pin it with a digest, eg:
  `docker.io/oven/bun:1.3-slim@sha256:...`. It is checked as it is loaded (a value using `${env:...}` only in the
  resolved view) with `ParsePluginRef`: it must be an image with a `/` in its name (eg: `oven/bun`, as a bare name would
  read as an official doup plugin's short name), optionally with a tag, a digest or both, & never a version range.
  Otherwise it fails with an `InvalidScriptRuntimeError` naming `script_runtimes.typescript` & why. Set it from the env
  as `DOUP_BOT_SCRIPT_RUNTIMES__TYPESCRIPT`.

## The repo config

```yaml
$schema: https://raw.githubusercontent.com/brad-jones/doup-openspec/refs/heads/master/projects/doup_config/src/schemas/repo.schema.json
with: # optional, shared by every plugin
  github_token: ${secret:github_token} # the plugin only ever sees a placeholder
platform:
  use: github@^1 # ghcr.io/brad-jones/doup-openspec/platform-github
  with: # optional, plugin specific settings: snake_case keys & string, number or boolean values
    labels: dependencies,automated # a list is encoded in a string, which the plugin parses itself
    retries: 3
    draft: true
  network: # optional, every public destination by default
    allow: [api.github.com]
ecosystems:
  - use: bun
  - id: npm-frontend # optional, names the plugin when it is used more than once
    use: ghcr.io/acme/doup-npm:1.2.3
    network: { deny: [evil.example.com], cache: false }
  - use: ./.doup/ecosystems/apm.ts
    with:
      any: plugin specific config
    network: false # no network at all
pull_requests: # optional, as is every limit in it, 0 turns a limit off
  max_open: 10 # the most doup pull requests open at once (default 10)
  max_new_per_hour: 2 # the most new doup pull requests in each UTC clock hour (default 0, off)
dependency_rules: # optional, in order: for each effect the last matching rule wins
  - match: { ecosystems: [go], names: ["golang.org/x/*"] } # every criterion optional, each a non-empty list
    group: golang-x # proposed in one pull request per kind (next & latest)
  - match: { names: ["@types/*"], kinds: [next] }
    group: types
```

Exactly one `platform` and at least one ecosystem must be given. Each plugin is a `DoupRepoPlugin`:

- `use` says which plugin to run, see [plugin references](#plugin-references). Every `use` is parsed when the config is
  loaded, in both views, so a bad one fails the load. `plugin.Reference()` gives its `PluginRef`.
- `with` is the plugin's optional settings, a `map[string]any` handed to the plugin as is. The plugin validates it
  itself. Each setting becomes one env var of the plugin, so a `with` is flat: every key is snake_case
  (`[a-z][a-z0-9_]*`) & every value is a string, a number or a boolean (a `float64` or `bool` once loaded). A null, an
  object or an array fails with a `SchemaError` at the value (eg: `/platform/with/registries`), & a key that is not
  snake_case with one at the key (eg: `/platform/with/gitHubToken`). Leave a setting out rather than giving it no value.
  A plugin needing a list or a nested value encodes it in a string itself, eg: comma separated or as JSON. Its strings
  may reference the bot config's secrets as [`${secret:NAME}`](#secret-references).
- `network` is where the plugin, & every container it runs, may reach (a `*PluginNetwork`): nil for the default (every
  public destination, with the proxy cache on), `false` (`Disabled`) for nothing, or `allow` & `deny` lists of
  [network rules](../doup_netrule/README.md) & whether it may use the response `cache` (default `true`, see
  `CacheEnabled()`). Rules are checked like the bot config's.
- `id` is optional, see [plugin names & ids](#plugin-names--ids).
- The top-level `with` is shared by every plugin & follows the same rules: in the resolved view it is merged into the
  `with` of the platform & every ecosystem, key by key, a plugin's own key winning. eg: a shared `{retries: 1, draft:
  true}` & a plugin's `{retries: 3}` give the plugin `{retries: 3, draft: true}`.
- `pull_requests` limits how many new pull requests doup opens (a `PullRequestLimits`). Each limit is a whole number, 0
  or more, & 0 turns it off. A limit left out is nil in the literal view, so saving never writes a default into the
  file, & is filled in with its default (`DefaultMaxOpen`, 10, & `DefaultMaxNewPerHour`, 0) in the resolved view. Read
  them with `MaxOpen()` & `MaxNewPerHour()`, which give the default for a nil in either view. doup_core applies them,
  see its README.
- `dependency_rules` pick dependency updates & say what doup does with them (a `[]DependencyRule`, kept in the order
  written). A rule's optional `match` (a `*DependencyMatch`, nil to match every update) has optional `ecosystems`
  (plugin names), `names` (whole-name patterns, `*` any run of characters & `?` any one) & `kinds` (`next`, `latest`),
  each a non-empty list. Its `group` (required for now, as it is a rule's only effect, `[a-z][a-z0-9-]*` as it names
  branches) puts the picked updates in that group. Loading checks every name in `ecosystems` is one of the config's
  ecosystem plugins or `ImplicitEcosystemName` (`doup`, the ecosystem doup adds itself), failing with an
  `UnknownRuleEcosystemError` naming the rule's index & the name. doup_core matches & groups updates, see its README.
- `DoupRepoConfigFile.Plugins()` gives the platform followed by every ecosystem, in config order, & `LockPath()` where
  its lock file lives (`doup.lock` next to the file, empty when there is none).

### Plugin references

A plugin's `use` is read with `ParsePluginRef(use, role)`, the role (`RolePlatform`, `RoleEcosystem` or `RoleNotes`)
being known from where the plugin sits. It must be written literally, `${env:...}` is not allowed in it, so both views
agree. It is one of:

| `use`                              | Is                                                                                                                                                                                                  |
| ---------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `./a/b.ts`, `../a/b.py`            | A script plugin, if it starts with `./` or `../`.                                                                                                                                                   |
| `bun`                              | The short name of an official plugin, if it has no `/`: `ghcr.io/brad-jones/doup-openspec/ecosystem-bun` (`platform-` for the platform, `notes-` for a notes plugin an ecosystem's image declares). |
| `ghcr.io/acme/doup-npm`            | Any other OCI image, here with the tag `latest`.                                                                                                                                                    |
| `ghcr.io/acme/doup-npm:1.2.3`      | An exact tag. A `:` always means a tag, a version range after it is an error that suggests `@`.                                                                                                     |
| `ghcr.io/acme/doup-npm@sha256:...` | Pinned to a digest (`sha256:` & 64 hex chars, or `sha512:` & 128), which may follow a tag.                                                                                                          |
| `ghcr.io/acme/doup-npm@^1.2`       | A version range, resolved to a tag by `doup lock`.                                                                                                                                                  |
| `ghcr.io/acme/doup-npm@1.2.3`      | An exact version after `@` is the tag `1.2.3`. So is any other valid tag, eg: `@latest` or `@v1.2.3`.                                                                                               |

A `:` followed by a `/` is a registry port (`localhost:5000/foo`), not a tag. A tag & a version together (`foo:1.0@^1`),
or more than one `@`, is an error. Docker Hub library images must be written in full, eg: `docker.io/library/foo`, as a
name without a `/` is a short name. Anything invalid fails with an `InvalidPluginRefError` that names the reference &
why.

A `PluginRef` has exactly one of `Image` (an `ImageRef`: `Repository`, `Official`, `Tag`, `DefaultTag`, `Digest` &
`Range`) or `Script` (a `ScriptRef`: `Path` & `Language`). `DefaultTag` is true when `Tag` is `latest` only because the
reference gave no tag, digest or range (`bun`, but not `bun:latest` or `bun@latest`). `Lockable()` is true for an image
that is not pinned to a digest, the only kind that has an entry in the lock.

**Ranges** (`Range`, from `ParseRange`) follow npm's semantics, using
[Masterminds/semver](https://github.com/Masterminds/semver) with fixes for where it differs: `^1.2.3`, `~1.2`, `1.x`,
`>=1 <2`, `1.2.3 - 2.3.4` & `||` work as in npm, a bare version is exact, & a pre-release only matches when the range
names a pre-release of the same major, minor & patch. Tags are read strictly, so `v1.2.3`, `1.2` & `latest` are never
versions. `range.HighestMatchingTag(tags)` picks the highest tag in the range from a list the caller got from a
registry. Masterminds also accepts `,` as AND, a harmless superset.

**Script plugins** are resolved relative to the repo config's directory (the start dir with no file). Their extension
picks the language: `.ts`, `.mts`, `.js` & `.mjs` are TypeScript/JavaScript, `.py` is Python, anything else fails with
an `UnsupportedScriptError`. After following symlinks a script must be an existing regular file inside the repository
(the nearest dir with a `.git`, else the config's dir), otherwise it is a `ScriptNotFoundError` or a
`ScriptOutsideRepoError`. `ScriptRef.Path` is then the real, absolute path. Whoever runs the script should read it from
that path, as this only checks it at load time. `ResolveScript(configDir, use)` finds a script exactly as loading a repo
config in `configDir` would, with the same errors, eg: for `doup add` to check one before writing it into the config. It
checks no extension, parse `use` with `ParsePluginRef` first for that.

### Plugin names & ids

`plugin.Name()` is a short name that doesn't change with the plugin's version, which identifies its update branches. It
is the plugin's `id` when it has one (`[a-z][a-z0-9-]*`), otherwise:

- an official plugin: its short name, eg: `bun`;
- a script plugin: its file name without the extension, eg: `apm`;
- any other image: its repository without the registry, with `/` turned into `-`, eg: `acme-doup-npm`.

Names are unique: no two plugins in a repo config may have the same name, whether it comes from an `id` or is derived
from `use`. Otherwise loading fails with a `DuplicatePluginNameError` naming both plugins by their JSON pointers.

The same plugin may be used more than once, eg: a generic one configured differently by each `with`. As repeated plugins
would derive the same name, give each a distinct `id` (one of them may keep its derived name), & the error says so when
an `id` is missing.

### Secret references

A string in a plugin's `with` (or the shared `with`) may reference a bot config secret as `${secret:NAME}`, anywhere in
the string & any number of times. `NAME` must match `[a-z][a-z0-9_]*`, & `$${secret:` gives a literal `${secret:`. A
malformed reference fails with an `InvalidInterpolationError`.

References are never resolved by loading: both views keep them as written, so anything hashing the literal view never
changes when a secret is rotated. Turning them into placeholders is the plugin host's job. The value of an env var, from
`${env:...}` or a `DOUP_REPO_*` var, is escaped (`${secret:` becomes `$${secret:`) as it's inserted into a repo config,
so an env var can never smuggle in a secret reference. Only the repo config takes them, anything looking like one in the
bot config is just text.

Loading with `WithBotConfig(bot)` also checks them against the bot config & fails with an `UnknownSecretError` for a
secret it doesn't define, or a `SecretsNeedNetworkError` for a plugin with `network: false` that references any, naming
the plugin & where the reference is. Without it only the syntax is checked, eg: for an editor.

The plugin host uses the same parser, through two functions that take a generic value such as a plugin's `With`:

```go
names := doupconfig.SecretRefNames(plugin.With) // eg: ["github_token", "npm_token"], sorted & unique

with, err := doupconfig.ReplaceSecretRefs(plugin.With, func(name string) (string, error) {
	return placeholders[name], nil // or the real value, when the proxy is disabled
})
```

- `SecretRefNames(value)` gives the name of every reference in every string, at any depth, sorted & without duplicates.
  An escaped `$${secret:` is not a reference.
- `ReplaceSecretRefs(value, replace)` returns a deep copy with every reference replaced by `replace(name)`, & every
  `$${secret:` unescaped to a literal `${secret:`. An error from `replace` is returned as is, & a malformed reference is
  an `InvalidInterpolationError` with a pointer relative to `value`.
- Neither ever changes `value`, so a config loaded once can have its plugins' references replaced many times,
  concurrently.

## The lock file

`DoupLockFile` is `doup.lock`, written by `doup lock` next to the repo config (`DoupRepoConfigFile.LockPath()`) & meant
to be committed. `doup update` only ever runs the exact images it pins. It records, for each image plugin, the tag a
range resolved to & the image's digest (for a multi-arch image the index's, so one lock works on every platform):

```toml
# This file is automatically generated by `doup lock`.
# It is not intended for manual editing.
version = 1

[[images]]
name = "ghcr.io/brad-jones/doup-openspec/ecosystem-bun"

[[images.versions]]
tag = "latest"
digest = "sha256:91ab6f3239a5b525b7d3ddca670f4cdabc0863ad1258041845774ee1b35c7425"

[[images.versions]]
requirement = "^0.1"
tag = "0.1.3"
digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
```

- Its zero value is an empty lock. `Find(ref)` matches a plugin when the image is the same & either an exact tag equals
  the entry's `tag` (with no `requirement`), or a range equals the entry's `requirement`. Ranges are compared with
  whitespace collapsed, not by meaning, so `>=1  <2` matches `>=1 <2` but `^0.1.0` does not match `^0.1`: rewriting a
  range makes its entry stale, which only costs a re-lock. Scripts & references pinned to a digest are never looked up.
- `Insert(ref, locked)` replaces the entry that matches the same reference, or adds one, `Remove(ref)` removes the entry
  of one reference, & `Retain(refs)` removes every entry that no reference uses.
- Images & versions are kept sorted, so an unchanged lock serializes to the same bytes (`MarshalTOML`). `Write(path)`
  writes it atomically (a temp file in the same dir, synced, then renamed over it).
- `LoadLock(path)` returns nil for a missing file, wraps a malformed one in a `FileError` & a `version` other than `1`
  fails with an `UnsupportedLockVersionError`. `ParseLock(data)` parses bytes.

## Environment variables

Any value can be set or overridden with an env var named `<ENV_PREFIX>_<PATH>`. `<PATH>` is the value's path in the
config, upper-cased, with `__` between its segments and array indexes as numbers, the same as .NET's configuration:

```sh
DOUP_BOT_CONCURRENCY__REPOS=8                                # concurrency.repos
DOUP_BOT_AUTH__HTTPS__PASS=ghp_...                           # auth.https.pass, shared by every https repo
DOUP_BOT_REPOS__0__ORIGIN=https://github.com/owner/repo.git  # repos[0].origin
DOUP_BOT_REPOS__0__AUTH__KEY_PATH=./id_ed25519               # repos[0].auth.key_path
DOUP_BOT_SECRETS__GITHUB_TOKEN__VALUE='${env:GITHUB_TOKEN}'  # secrets.github_token.value
DOUP_REPO_PLATFORM__USE=github@^1                            # platform.use
DOUP_REPO_WITH__GITHUB_TOKEN=ghp_...                         # with.github_token, shared by every plugin
DOUP_REPO_ECOSYSTEMS__0__WITH__RETRIES=3                     # ecosystems[0].with.retries, as the string "3"
```

- A single `_` is always part of a key, at any depth. Only `__` goes a level deeper.
- Env values are merged over the file: objects by key and arrays by index, so a var can override one field of an
  existing item or add a new item.
- A segment that is empty, or starts or ends with `_`, fails with an `InvalidEnvVarError`, eg: `DOUP_BOT__X`,
  `DOUP_BOT_X___Y` or `DOUP_BOT_X__`. The error names the var but never includes its value.
- Values are always strings and keys are always lowercased, so keys with capitals can't be set from the env. Numeric &
  boolean settings accept strings for this reason.
- Indexes above 65535 are treated as object keys, so a stray var can't allocate a huge array.
- The schemas reject keys they don't know (other than in a `with`), so a typo, or any other var that shares the prefix
  (eg: `DOUP_BOT_LOG`), fails validation rather than being ignored.
- A `with` setting from the env is always a string, which a `with` allows, so `RETRIES=3` gives `"3"` where the file's
  `retries: 3` gives the number `3`. A var nested deeper than a `with` key (eg: `DOUP_REPO_WITH__OPTS__A`) makes an
  object, which a `with` rejects.

### Per-repo overrides

`WithEnvScope` layers a further prefix over the type's. doup passes `RepoEnvPrefix(index)` (eg: `DOUP_REPO_0`) when
loading the repo config of the bot's `repos[index]`, so one repo can be configured differently from the rest:

```sh
DOUP_REPO_PLATFORM__USE=gitlab@^2   # every repo
DOUP_REPO_0_PLATFORM__USE=github@^1 # just repos[0], wins over the above
```

Like the prefix, the scope is followed by a single `_`. Vars that look like a scope (`DOUP_REPO_<n>_...`) are only ever
read as one, never as part of the `DOUP_REPO` layer, as no top-level key is a number.

## Env var references

String values may reference env vars, so a secret can come from the env without its own `DOUP_*` var:

```yaml
with:
  github_token: ${env:GITHUB_TOKEN} # GITHUB_TOKEN must be set
  api_url: ${env:GITHUB_API_URL:-https://api.github.com} # the default is used when unset or empty
  note: costs $${env:CASH} # a literal `${env:CASH}`
```

- `${env:NAME}` is replaced by the value of `NAME`, which must match `[A-Za-z_][A-Za-z0-9_]*`. An unset var fails with
  an `UnsetEnvVarError`, naming the var & the JSON pointer of the value, eg: `/with/github_token`.
- `${env:NAME:-default}` falls back to `default` when `NAME` is unset or empty, as in a POSIX shell. The default is
  taken literally & ends at the first `}`.
- `$${env:` gives a literal `${env:`. Anything else starting with `${` (eg: `${{ secrets.X }}`, `${FOO}`) is left as it
  is, while a malformed `${env:...}` fails with an `InvalidInterpolationError`, which never includes the value.
- References may appear anywhere in a string, any number of times, and in values set by env vars too. They are resolved
  in one pass, so a var's value is never itself scanned for references. Only values are resolved, never keys.
- They are only resolved in the resolved view (`Merged`, `FromEnv`). The literal view (`File`, `FromFile`, `FromJSON`,
  `FromYAML`) keeps them as written, so saving a config never writes a secret into it.
- Prefer [secrets](#secret-references) for anything a plugin uses to authenticate: a value resolved from an env var is
  handed to the plugin as is.
- A repo's config in bot mode may only reference the vars its bot config's `repo_env` allows, see `WithEnvAllow`. A var
  that is not allowed is never read: a reference to it uses its default if it has one, otherwise it fails with an
  `EnvVarNotAllowedError`. The bot config, & a repo config in local mode, may reference any var.
- Because the literal view must still match the schema, references only work where the schema allows them: any free form
  string (every `with` value, `user`, `pass`, `key_path`, the path of an `origin`, a secret's `value` & `hosts`) & an
  SSH `key`. A plugin's `use` & `id`, `concurrency`, `pull_requests`, a rule's `group` & `kinds`, `proxy` settings,
  secret names & the scheme of an `origin` (which picks the kind of auth) must be written literally; use their `DOUP_*`
  env vars to set them from the env instead.

## Errors

Errors are idiomatic Go: anything a caller may want to act on is a typed error, matched with `errors.As`, everything
else is wrapped with `%w` so eg: `errors.Is(err, fs.ErrNotExist)` works. A message never includes a config value, as it
may be a (resolved) secret. It says where the problem is instead: a file, a JSON pointer or an env var name.

| Error                                                                        | When                                                                              |
| ---------------------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| `ErrNoSource` (sentinel)                                                     | `Save()` of a config not loaded from a file, eg: `Merged`.                        |
| `*FileError{Path, Err}`                                                      | Wraps any parse, validation or hydration failure of a file.                       |
| `*UnsupportedExtensionError`                                                 | A file that isn't `.json`, `.yaml` or `.yml`.                                     |
| `*SchemaError{Pointer, Message}`                                             | Doesn't match the schema: where (a JSON pointer), never the value.                |
| `*InvalidEnvVarError`                                                        | An env var name that isn't a valid path.                                          |
| `*UnsetEnvVarError`, `*EnvVarNotAllowedError`, `*InvalidInterpolationError`  | A bad `${env:...}` / `${secret:...}` reference.                                   |
| `*SSHKeyNotFoundError`, `*InvalidSSHKeyError`, `*EncryptedSSHKeyError`       | A bad SSH key.                                                                    |
| `*InvalidNetworkRuleError`                                                   | A network rule that doesn't parse, wraps doup_netrule's `RuleError`.              |
| `*InvalidPluginRefError`                                                     | A plugin `use` that isn't valid.                                                  |
| `*InvalidScriptRuntimeError`                                                 | A `script_runtimes` image that isn't an image with a `/` in its name, or a range. |
| `*ScriptNotFoundError`, `*ScriptOutsideRepoError`, `*UnsupportedScriptError` | A script plugin that is missing, outside the repo or in an unsupported language.  |
| `*DuplicatePluginNameError`                                                  | Two plugins with the same name, from an `id` or derived from `use`.               |
| `*UnknownRuleEcosystemError{Rule, Name}`                                     | A dependency rule naming an ecosystem the config has no plugin for.               |
| `*UnknownSecretError`, `*SecretsNeedNetworkError`                            | `WithBotConfig` failures.                                                         |
| `*UnsupportedLockVersionError`                                               | A lock file from a newer doup.                                                    |

## Adding a field

1. Add it to the schema in [src/schemas/](./src/schemas/), which is the source of truth for editors and for validation.
2. Add the matching field to the Go type, keeping its shape the same as the schema's: a `json` tag with `omitzero` (or
   `omitempty` for a map/slice left out when empty) for anything optional, & an `IsZero()` method on types whose default
   isn't their zero value.
3. If it needs checks the schema can't express, or to load something it refers to, do that in `hydrate()`, leaving
   values that use `${env:...}` alone in the literal view. If it is a default for other values, apply it in
   `applyDefaults()`.
4. Re-export any new type in [lib.go](./lib.go).
5. Add tests, including that it round trips.

## Testing

```sh
task test:unit         # src/*_test.go, no disk access
task test:integration  # tests/, the file system & end to end, through the public API only
```

The code samples in this README are compiled as `Example` tests in [tests/example_test.go](./tests/example_test.go).
