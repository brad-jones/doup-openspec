---
status: accepted
date: 2026-12-19
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - architecture
---

# Notes plugins fill in missing release notes, through the host

## Context and Problem Statement

Release notes were only an ecosystem plugin's job (`fetchReleaseNotes`). Yet every ecosystem built across doup's
versions (cargo, bun/npm, Go) ends up with the same code: resolve a dependency to its source repository, then read that
forge's releases, tags & changelogs, with forge credentials & rate limits of its own. Issue #32 asked whether, & how,
release note responsibility should be split between plugins. Who should read release notes from a forge, who calls whom,
& which notes win when two plugins have them?

## Decision Drivers

- Reading a forge's releases & changelogs should be written once, not by every ecosystem.
- Only an ecosystem knows a dependency's published versions & where its source lives (eg: a Go module's tag prefix).
- The host only knows a dependency's current & target versions, never the versions in between.
- A dependency's source may be on a different forge from the one hosting the pull request.
- No needless round trips: an ecosystem shouldn't fetch notes through the host only to hand them back.
- Plugins stay isolated, each in its own sandbox & proxy session
  ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md), [ADR-0006](0006-share-one-proxy-across-plugins.md)).

## Considered Options

- Add a `fetchReleaseNotes` method to the platform plugin interface
- Ecosystem plugins call notes plugins through the host
- A notes plugin role, called by the host for the versions an ecosystem has no notes for

## Decision Outcome

Chosen option: "A notes plugin role, called by the host for the versions an ecosystem has no notes for", as the issue's
owner directed in a comment on issue #32, because it keeps forge knowledge in one kind of plugin, lets the ecosystem
pick the right forge per source, & costs nothing for dependencies the ecosystem already has notes for.

- **A third plugin role, notes**, described by its own document in `doup_plugin`
  ([ADR-0024](0024-define-the-plugin-interfaces-in-a-lightweight-doup-plugin-module.md)). It exports
  `fetchReleaseNotes(source, versions)` & imports `host.version` & `host.log`. Its container has no workspace & it can't
  run tools.
- **The ecosystem keeps `fetchReleaseNotes`** & says which versions it has no notes for, with a null body. Only the
  ecosystem lists the versions, as only it knows them.
- **A new optional ecosystem method, `resolveSources(dependency, versions)`**, is called by the host only with those
  versions. It returns sources, each naming one of the ecosystem's notes plugins, holding a source opaque to the host &
  defined by that notes plugin, & covering some of the versions. Sources may differ by version, eg: a Go module whose
  major versions live in different repositories.
- **The host calls each named notes plugin once** with its source & versions, & merges the notes. The ecosystem never
  calls a notes plugin, directly or through the host.
- **The ecosystem's notes with a body always win.** A notes plugin only fills in versions the ecosystem left empty, &
  only for the versions it was asked for.
- **A notes plugin runs with its ecosystem's `with`, secrets & network**, in a sandbox & proxy session of its own. The
  ecosystem chose it, so it is trusted as the ecosystem is.
- **Missing notes never fail a pull request**: every failure is logged & the version is listed without notes.

How an ecosystem declares its notes plugins is
[ADR-0048](0048-declare-plugin-dependencies-as-image-labels-pinned-by-digest.md).

We rejected "Add a `fetchReleaseNotes` method to the platform plugin interface", because the platform is the forge
hosting the pull request, which need not be the forge holding a dependency's source, & it would grow the platform
interface with a concern it doesn't own. The issue's owner turned it down in favour of a new role.

We rejected "Ecosystem plugins call notes plugins through the host", because the notes would travel from the notes
plugin through the host to the ecosystem & back to the host, & the ecosystem would need a host import to run another
plugin.

### Consequences

- Good, because a forge's release & changelog logic is written once, in a notes plugin, & every ecosystem can reuse it.
- Good, because an ecosystem that already has notes (eg: registry-hosted notes, Go's own release history) loses nothing,
  & a notes plugin is only started when there are gaps.
- Good, because the ecosystem picks the notes plugin per source, so a GitLab-hosted dependency in a GitHub-hosted repo
  just names a GitLab notes plugin.
- Bad, because a source is opaque to the host, so there's no shared contract between ecosystems & notes plugins: an
  ecosystem must produce the exact source its chosen notes plugin documents.
- Bad, because there is one more plugin role, interface document & set of bindings to maintain.
- Bad, because an ecosystem's secrets also reach the notes plugins it declares: as placeholders behind the proxy, but as
  real values when the bot admin turns the proxy off (direct sandboxes,
  [ADR-0025](0025-a-plugin-container-serves-one-workspace-configured-by-env-vars.md)). ADR-0005's rule that one plugin
  never sees another's secrets still holds between the plugins a repo config names: a notes plugin only ever gets its
  own ecosystem's, which chose & pinned it.

## More Information

Accepted as part of the OpenSpec change `add-notes-plugins` (issue #32), produced unattended by `openspec-factory`. It
takes effect when that change is merged. An official GitHub notes plugin, & moving the Go ecosystem's GitHub release
notes onto it, are a follow-up change.
