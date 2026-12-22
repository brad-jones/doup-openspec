## Context

See proposal.md - Why. The pieces exist already: the ecosystem interface (`discoverDeps`, `lookupVersions`,
`fetchReleaseNotes`, optional `resolveSources`, `applyUpdates`) needs no change; `doup_config` parses `use` references
(`ParsePluginRef`, `ImageRef` with a `Range` or an exact `Tag`), loads & saves the repo config, patching YAML so
comments survive, & reads & writes `doup.lock` (`Find`, `Insert`, `Retain`); `doup_registry` lists tags & resolves a tag
to a digest; `doup_core`'s `Lock` & `PlanUpgrade` already re-resolve every image plugin of a config & raise ranges
(`doup upgrade --latest`), so the logic of "what is the next version of a plugin pin" exists, but only behind a command.
The notes role
([ADR-0047](../../../docs/decisions/0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md),
[ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md)) &
`notes-github`
([ADR-0049](../../../docs/decisions/0049-describe-a-github-notes-source-by-repository-directory-tag-prefixes-and-ref.md))
landed in #62, with nothing using them yet. The Go ecosystem plugin (`doup_ecosystem_go`) is the template for layout,
build & tests. A plugin container serves one workspace with its config as env vars
([ADR-0025](../../../docs/decisions/0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)) & reaches
the network through the proxy.

## Goals / Non-Goals

**Goals:** an official `ecosystem-doup` plugin that reports, & updates through pull requests, the plugin pins of a
repo's `doup.yaml` & `doup.lock`; present in every repo with no configuration; release notes through `notes-github`; a
release pipeline that can publish an image that depends on another.

**Non-Goals:** other pins (the GitHub Action, workflows, install scripts); an opt out; making `ecosystem-go` use the
notes plugin; private registries or registry settings of its own; `doup upgrade` & `doup lock` changing their behavior
for the repo's own listed plugins.

## Decisions

### D1: A plugin the host adds, pinned to doup's version

Recorded in
[ADR-0051](../../../docs/decisions/0051-keep-doups-own-plugin-pins-current-with-an-implicit-doup-ecosystem.md). In
`doup_core`, one function takes the plugins a config lists & doup's version & returns them with the implicit one, as
`doup:<version>`, unless an ecosystem is named `doup` or the version isn't a release (`IsRelease`). `Lock` &
`PlanUpgrade` use it for the plugins they resolve, & `loadPlugins` for the ecosystems it starts, appended to a copy of
the merged config's ecosystems, so no shared config is changed & `Save` never writes it. `LockOptions` &
`UpgradeOptions` gain a `Version` (the CLI passes its own), `Options.Version` already exists. The fingerprint of its
updates is built from its digest & its `with` as for any ecosystem; `literalWith` gives a plugin the file doesn't list
the shared `with` only.

The implicit plugin is the one ecosystem allowed to fail softly: when `loadPlugins` can't load it, because it isn't
locked or its image can't be pulled or started, it logs a warning & drops it. Only those load & start errors are
downgraded: its own calls failing (discovery, lookup, an update) are reported as any ecosystem's are, so a real fault is
never hidden. It does not fail the repo, as a listed plugin does: a new doup meeting an old lock, as the Action does
after a version bump, would otherwise stop every update until someone ran `doup lock`.

A development build adds nothing, so its `doup lock` prunes an `ecosystem-doup` entry like any entry no plugin uses:
`doup:0.0.0-dev` can't be locked (no such tag exists), so adding it would break `doup lock` & every test & local run, &
`0.0.0-dev` has no meaning to a repo. A developer who wants it lists `doup:0.0.0-dev` & uses `--allow-unlocked` with the
local image, as `task run:update` does for the others.

### D2: What a dependency is

Each image plugin of the platform & ecosystems whose `ImageRef` has a `Range` or an exact tag that isn't the implied
`latest` (`DefaultTag`). The dependency's name is the expanded repository, its `registry` null (the name already carries
the host). Plugins of one image are one dependency (`Dependency` is "identified by its name & registry"). The config is
read with `doupconfig.FromFile`, as written: that is the literal view, which keeps `${secret:...}` placeholders, ignores
env overrides & keeps the file's own `use`.

### D3: next, latest & the lock

The rules are in `ecosystem-doup/versions`. They deliberately mirror `doup upgrade --latest`: `next` is a lock refresh
within what is declared, `latest` raises the range to `^<latest>` (the form `PlanUpgrade` writes). An exact tag has no
range, so it is treated as a caret range on it, the same step a maintainer would take. A range with no lock file is
never behind, as there is nothing to refresh & a range-only bump would change nothing: without that rule `next` would be
a no op the host opens an empty pull request for. A range whose lock entry is missing from an existing lock file is
behind, since the update adds the entry.

Exact pre-release tags aren't dependencies: with only stable candidates there is nothing to move them to, & guessing the
next pre-release is no part of this change. Candidates are exact stable semver tags (`IsExactVersion`, no pre-release),
found with `Range.Matches` for allowed versions so npm's pre-release rule holds.

### D4: Editing the files

`applyUpdates` re-reads the config & lock, checks the occurrences are as given, resolves every digest it needs (so a
registry failure leaves both files untouched), changes each plugin's `use` in memory (the version part after the last
`@`, or after the last `:` of the tag), calls `DoupRepoConfigFile.Save` (which patches the YAML so comments, order &
quoting survive, or rewrites JSON) & writes the lock. A `use` is only touched when it changes. For the lock it `Insert`s
the new reference with the tag & the digest `doupregistry.Resolve` returns, & removes the old reference's entry with a
new `DoupLockFile.Remove(ref)`, not `Retain`: `Retain` would prune every entry the file doesn't name, which includes the
implicit `doup` plugin's. With no lock file it creates none: a partial lock would make `doup update` fail for every
plugin not in it.

### D4b: Release notes, through the notes plugin

`fetchReleaseNotes` returns the candidates in `(current, to]` with null bodies (the `url` an `https://` form of the
repository), which makes the host call `resolveSources`. That reads the label `org.opencontainers.image.source` of the
newest requested version's image (`doupregistry.Client.Labels`, new: a manifest GET & the config blob; an index's first
image, as every platform has the same labels) & returns one `github` source: `repository` the label, `tagPrefixes` the
image's last path segment then `""`, which is how `notes-github`
([ADR-0049](../../../docs/decisions/0049-describe-a-github-notes-source-by-repository-directory-tag-prefixes-and-ref.md))
finds `v0.1.5` for `0.1.5` & `ecosystem-go-0.1.5`, & covers doup's own releases (tag `v<version>` in
`brad-jones/doup-openspec`, whose releases carry the notes) & third party plugins that publish GitHub releases. A
missing label or a non GitHub URL gives no sources, so those versions are listed without notes, as ADR-0047 says.
Official images already carry the label (`scripts/image-build.ts`).

The image declares `dev.doup.notes.github`. The host reads it from the plugin's image & runs the notes plugin with the
plugin's `with` & secrets, so a repo that gave a shared `github_token` gets authenticated GitHub requests for free.

### D5: A release can publish an image that depends on another

[ADR-0048](../../../docs/decisions/0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md) noted official
builds must build a dependency's image first. The image list in `scripts/release-artifacts.ts` gains an optional `notes:
{ github: "notes-github" }` per image & `publishImages` already publishes in list order: `notes-github` is first, its
digest is kept, & the image that declares it gets `--label dev.doup.notes.github=<registry>/notes-github@<digest>`
through a new `labels` option of `pushImage`. `smoke-images` builds & starts images with no label need. Locally,
`build:doup_ecosystem_doup:image` depends on `build:doup_notes_github:image` & labels the image with the notes image's
ID (a local image ID is allowed by ADR-0048), so a local `ecosystem-doup:0.0.0-dev` finds its notes plugin without a
registry.

### D6: Registry from inside the container

The plugin builds a `doupregistry.Client` per call, with the usual transport (`HTTPS_PROXY`, the proxy's CA through
`SSL_CERT_FILE`, Mozilla's roots otherwise, as the other plugins) & no credentials: the container has no docker config.
Registries needing credentials are therefore out of scope, as is a plugin setting for them.

### D7: Tests

Unit tests beside the code (version rules, `use` rewriting, lock changes, label parsing, discovery of fixtures) & an
`e2e` package that builds the binary & drives it over the ecosystem interface against a fake registry served by
`httptest` (which `doup_registry` allows over plain HTTP for loopback). Core, config & registry get their own unit
tests; the release scripts' tests are extended.

## Risks / Trade-offs

- [An extra container in every run] → it is a `FROM scratch` image that starts in milliseconds, runs read-only for
  discovery, & is only asked for work when a pin is stale. No opt out now; naming an ecosystem `doup` gives control of
  its pin & network.
- [A new doup run fails until its image is locked] → the failure names `doup` & says to run `doup lock`; `doup
  self-update` & the Action's upgrade already lock. This is the same as any plugin that isn't locked.
- [The plugin couples to doup's config & lock formats] → released together with doup, & it imports the modules that
  define them, so a format change is a compile error in the plugin.
- [A third party image's source label may lie] → the notes plugin only reads public GitHub releases & changelogs of the
  repository, with the ecosystem's token, as with any source an ecosystem names (ADR-0047 trusts the ecosystem).
- [Release notes for a monorepo's other images] → doup's own images share one release & changelog, so the notes of
  `ecosystem-go` are doup's notes; this is fine for readers of the pull request.

- [`latest` may raise a pin beyond the running doup, eg: `github@^0.1` to `^0.3` under doup `0.2.0`] → accepted: the
  result is a pull request that CI & a maintainer review, like any dependency bump, & capping would give a plugin that
  is configured with nothing an interface for doup's version. The interface documents are versioned & checked by the
  host, which fails loudly on a mismatch.

## Migration Plan

Revert the change. Nothing is migrated: no repo has the implicit plugin before a doup release that contains it, & the
lock files of repos that ran such a doup only hold one more entry, removed by `doup lock`.
