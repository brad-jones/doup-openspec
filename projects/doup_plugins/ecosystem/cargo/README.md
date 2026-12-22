# doup_ecosystem_cargo

The official Cargo ecosystem plugin serves the [ecosystem interface](../../../doup_plugin/ecosystem.openrpc.yaml) over
stdin/stdout, so doup can update Rust projects. It takes no flags, exits successfully on EOF & reports a serving failure
on stderr with exit code 1. It is written in Go
([ADR-0052](../../../../docs/decisions/0052-write-the-cargo-ecosystem-plugin-in-go-with-cargo-in-a-tool-container.md)).

```yaml
ecosystems:
  - use: cargo
```

All settings are optional: with none it updates crates.io dependencies.

| Setting                         | Environment                     | Meaning                                                                                                                    |
| ------------------------------- | ------------------------------- | -------------------------------------------------------------------------------------------------------------------------- |
| `cargo_image`                   | `CARGO_IMAGE`                   | The image Cargo runs in, default `docker.io/library/rust:1-slim`.                                                          |
| `crates_io_index`               | `CRATES_IO_INDEX`               | crates.io's sparse index, default `https://index.crates.io`. For a mirror: Cargo is given it too, as a source replacement. |
| `crates_io_api`                 | `CRATES_IO_API`                 | crates.io's web API, default `https://crates.io/api/v1`, read for a crate's repository.                                    |
| `cargo_registries_<name>_index` | `CARGO_REGISTRIES_<NAME>_INDEX` | An alternate registry's `sparse+https://...` index, as Cargo's env var of the same name.                                   |
| `cargo_registries_<name>_token` | `CARGO_REGISTRIES_<NAME>_TOKEN` | The token of that registry, as Cargo's env var of the same name. Give it as a secret.                                      |

`<name>` is the registry's name written as Cargo's env vars do: upper case, `-` as `_` (`my-reg` is `MY_REG`). Invalid
settings fail every call with `InvalidConfig`, naming the settings, never their values. Unknown shared settings are
ignored.

## Registries & credentials

crates.io is the default. An alternate registry is one a dependency names with `registry = "<name>"`, whose sparse index
comes from `registries.<name>.index` of the closest `.cargo/config.toml` (or `config`) up to the checkout's root, or
from the setting, which wins. Git indexes aren't supported, & a dependency whose registry can't be resolved is skipped
with a warning rather than failing discovery. `[source.crates-io] replace-with` of the Cargo config sends crates.io
lookups to the replacement.

```yaml
ecosystems:
  - use: cargo
    with:
      cargo_registries_corp_token: ${secret:corp_token}
```

A token is sent only to its registry's index, as `Authorization: <token>`, & is also given to every Cargo run as
`CARGO_REGISTRIES_CORP_TOKEN`. With the proxy on it holds the proxy's placeholder, so the secret itself never reaches
the plugin or Cargo. It is never sent to crates.io, another registry or another origin, so a redirect to one fails the
call. Allow the hosts of the network rules: `index.crates.io`, `crates.io` & `static.crates.io`, & a registry's own.

## Discovery

Discovery reads every `Cargo.toml` & `Cargo.lock` offline, skipping `.git`, `vendor`, `node_modules`, symlinks & a
`target` directory beside a `Cargo.toml`. It reads `[dependencies]`, `[dev-dependencies]`, `[build-dependencies]`,
`[target.<spec>.*]` & `[workspace.dependencies]`, in any TOML form (a string, an inline table, dotted keys or a
`[dependencies.name]` table), with `package` renames. Entries with `workspace = true`, a `path` or `git` (even with a
`version`) or no version aren't remote updates & are skipped, as are `[patch]` & `[replace]`.

Crate names compare the way Cargo does, ignoring case with `-` & `_` equal. A crate from one registry in many manifests
is one dependency with an occurrence per manifest & requirement. An occurrence's lock file is the `Cargo.lock` at its
workspace root: its own directory when it has a `[workspace]`, else the nearest ancestor's that doesn't exclude it. Its
locked version is the highest locked package of that name & registry that satisfies its requirement. The dependency's
version is its lowest locked version, else its lowest requirement.

## Versions & release notes

`next` is the highest version, not yanked, that satisfies every occurrence's requirement, with Cargo's rules (a bare
`1.2` is `^1.2`, `0.8` stays below `0.9`, a prerelease only matches a requirement naming one). `latest` is the highest
overall when higher. Prereleases are only offered to a dependency already using one.

crates.io publishes no notes, so `fetchReleaseNotes` returns an entry per version with a link & no body, & the plugin
implements `resolveSources`: for a crate whose crates.io `repository` is on github.com it names the official
[`notes-github`](../../notes/github/) plugin, with the repository & the crate's name (then an empty prefix) as tag
prefixes. The image declares it as the label `dev.doup.notes.github`, pinned by digest
([ADR-0048](../../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)).

## Applying an update

The plugin rechecks the dependency & every occurrence against the worktree (a stale one fails with `InvalidWorkspace`,
an escaping or symlinked path with `InvalidInput`), then rewrites only the requirement strings, keeping every other
byte: comments, formatting & line endings. A requirement keeps its operator & precision (`1.0.100` to `1.0.228`, `^1.2`
to `^1.9`, `1` stays `1`, `1.*` to `2.*`); a range stays if it allows the target, else becomes the target.

The lock files are refreshed by Cargo, run through `host.run` in the Rust image: `cargo update --workspace` when a
requirement changed, then `cargo update --package <spec> --precise <target>` for each locked package of the crate below
the target. Other majors of the crate are left alone. The plugin then checks the lock locks the target, else it fails
with `InvalidWorkspace`; a failed tool is `Container`. Cargo runs with the image's own toolchain (a `rust-toolchain`
file is ignored, as resolving needs no compiler), `CARGO_HOME` in the host's shared cache & the proxy's CA. A project
needing a newer Cargo than the image has fails: set `cargo_image`. A crate without a `Cargo.lock` only has its manifest
edited. The plugin never commits, builds or tests.

Not covered: the Rust toolchain (`rust-version`, `rust-toolchain.toml`), git dependencies, `[patch]`, git-index
registries, vendored crates & GitHub Enterprise or GitLab release notes.

## Development

The executable ships only inside Linux containers. `pixi run -- task plugins:compile:plugin PLUGIN=ecosystem/cargo`
cross-compiles static Linux amd64 & arm64 binaries into `bin/`, & `pixi run -- task plugins:build:image
PLUGIN=ecosystem/cargo` builds the local `ghcr.io/brad-jones/doup-openspec/ecosystem-cargo:0.0.0-dev` image, which also
builds the local `notes-github` image & declares its ID in the label. A release pushes `notes-github` first & stamps its
digest instead.

Unit tests are beside the code in `cmd/`, against fake registries & a fake host. The tests in `tests/e2e/` build & drive
the binary (`pixi run -- task test:e2e`, never cached). `TestImage` runs the image through the host with the real Cargo
& crates.io, so it needs Docker, the doup proxy image, the network & the Rust image (pulled on demand). It skips locally
without Docker or a built image, CI requires it, & `DOUP_TEST_DOCKER=false` always skips it
([ADR-0032](../../../../docs/decisions/0032-support-linux-as-tier-1-and-windows-and-macos-as-tier-2.md)).
