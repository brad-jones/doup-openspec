---
status: accepted
date: 2026-12-20
decision-makers: Brad Jones
tags:
  - plugins
  - interface
  - github
---

# Describe a GitHub notes source by repository, directory, tag prefixes & ref

## Context and Problem Statement

A source is opaque to the host & defined by the notes plugin that reads it
([ADR-0047](0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)), so the official GitHub notes plugin
defines the contract that every ecosystem plugin must produce. Three ecosystems need it, & each finds a package's
release notes in a different way:

- **Cargo**: `crates.io` gives a repository URL in any form; tags are `v1.2.3`, `crate-1.2.3`, `crate@v1.2.3` or
  `crate/1.2.3`, in which `-` & `_` in the crate's name are the same; changelogs are at the repository's root.
- **Bun & npm**: a package's `repository` is a URL in many forms or the shorthand `owner/name`, with an optional
  `directory`; tags are `v1.2.3`, `pkg@1.2.3`, `@scope/pkg@1.2.3`, `pkg-v1.2.3` or `pkg/1.2.3`; a tag naming the package
  is preferred to a bare one, which in a monorepo may be another package's; the package's changelog, then the
  repository's, is read.
- **Go**: the repository is derived from a module path or its origin; a submodule's tag is its directory & the version
  (`service/s3/v1.2.3`) & a bare `v1.2.3` is a different module's; the version of a `+incompatible` module is tagged
  without the suffix; a pseudo-version has only a commit; the module's changelog, then the repository's, is read.

What shape of source lets all three, & later ecosystems, use one plugin, without the plugin knowing their registries?

## Decision Drivers

- Reading GitHub is written once, so what is the same across ecosystems (repository URL forms, tag matching, changelog
  sections) belongs in the notes plugin, not in each ecosystem.
- What only the ecosystem knows (the repository, the package's directory, how it names its tags) stays in the ecosystem.
- A release belonging to another package of a monorepo must never be attributed to a package.
- A source should say as little as it can: an ecosystem with nothing special should only give a repository.

## Considered Options

- A shared source schema in `doup_plugin` for every notes plugin
- A source of `owner`, `name`, `directory` & one `tagPrefix`
- A source of `repository`, `directory`, an ordered list of `tagPrefixes` & `ref`

## Decision Outcome

Chosen option: "A source of `repository`, `directory`, an ordered list of `tagPrefixes` & `ref`", because it covers all
three ecosystems with the least that an ecosystem must work out itself.

- **`repository`** (required string) is a GitHub URL in any form a registry publishes, or `owner/name`. The plugin
  parses it, so Cargo & npm pass what their registries say as it is.
- **`directory`** (optional) is where the package lives in the repository. It only selects which changelog is read
  first, then the root's.
- **`tagPrefixes`** (optional, ordered, default one empty prefix) says how the package's tags are named. A tag belongs
  to a version when it is `<prefix><sep>[v]<version>`, `sep` being `@`, `-`, `_` or `/`, or `[v]<version>` for the empty
  prefix. Matching ignores case, treats `-` & `_` alike & ignores build metadata. The earliest prefix that matches wins.
  Cargo gives `["crate", ""]`, npm `["@scope/pkg", "pkg", ""]`, a Go submodule `["service/s3"]` & a root module `[""]`.
  Leaving out the empty prefix is how an ecosystem says a bare tag is another package's.
- **`ref`** (optional) is where changelogs are read, the default branch by default. A Go pseudo-version, which has no
  release, gives its commit.
- Changelogs are read at the default branch, not at each version's tag, as Cargo & npm always did: one read of one file
  serves every version, & a changelog's later versions are in it only there.

We rejected "A shared source schema in `doup_plugin` for every notes plugin": a GitLab or Gitea notes plugin would need
other members, & the interface already leaves the source to each plugin
([ADR-0047](0047-notes-plugins-fill-in-missing-release-notes-through-the-host.md)).

We rejected "A source of `owner`, `name`, `directory` & one `tagPrefix`": one prefix can't both prefer a package named
tag & fall back to a bare one (npm, Cargo), & `owner` & `name` make every ecosystem parse registry URLs itself.

### Consequences

- Good, because Cargo, npm & Go sources are each a few members, built from what their ecosystem already knows.
- Good, because a tag is never attributed to a package through a prefix its ecosystem didn't list.
- Bad, because an ecosystem must know how its packages' tags are named, though only it can.
- Bad, because a changelog read at the default branch may miss a section that a later change removed, which reading at
  the version's tag wouldn't. An ecosystem that needs it can pass `ref`, for a source of one version.

## More Information

Accepted as part of the OpenSpec change `add-notes-github-plugin`, produced unattended by `openspec-factory`. It takes
effect when that change is merged. It relies on [ADR-0026](0026-talk-to-github-through-its-rest-api-with-go-github.md)
for how GitHub is read. The spec is `notes-github/source`.
