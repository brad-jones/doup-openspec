---
status: accepted
date: 2026-12-13
decision-makers: Brad Jones
tags:
  - config
---

# Describe config files with JSON Schema, as snake_case JSON or YAML

## Context and Problem Statement

doup is configured by a bot config (`doupbot.*`) & a repo config in each repo (`doup.*`), plus a `doup.lock`. The Rust
version, [doup-go](https://github.com/brad-jones/doup-go/tree/master/projects/doup_config) &
[doup-bun](https://github.com/brad-jones/doup-bun/tree/master/projects/doup-config) all used JSON or YAML files checked
against a JSON Schema. The Rust version & doup-go used snake_case keys, while doup-bun used camelCase. This version
needs one choice that the config module, editors, docs & every later command (`init`, `add`, `remove`, `lock`) share.
How should doup's config files be written & described?

## Decision Drivers

- Humans write & read config files, so the format should be friendly & support comments.
- Editors should be able to complete & check config without doup installed.
- A single source of truth for what a valid config is, so docs, editors & doup never disagree.
- Config is also set from env vars (`DOUP_BOT_*`, `DOUP_REPO_*`), whose names are derived from keys.

## Considered Options

- JSON or YAML, described by JSON Schema
- A Go struct as the source of truth, with a schema generated from it
- A typed config language (eg: CUE or Pkl)

## Decision Outcome

Chosen option: "JSON or YAML, described by JSON Schema". It is what every earlier version did, & editors support JSON
Schema natively through `$schema`.

- Config files are JSON or YAML, chosen by the extension (`.json`, `.yaml`, `.yml`). YAML is preferred for humans. The
  lock file is generated, so it is TOML (as in doup-go & doup-bun) & has no schema.
- Keys are **snake_case**, as in the Rust version & doup-go. An env var path segment such as `KEY_PATH` maps directly to
  `key_path`, with no camelCase conversion.
- The JSON Schemas (draft 2020-12) in the config module are the source of truth. They are embedded in the binary to
  validate every config, & published at stable URLs for a file's `$schema`. The Go types follow the schemas, not the
  other way round.
- Keys a schema doesn't define are rejected, except in a plugin's free-form `with`. A typo, or a stray `DOUP_*` env var,
  then fails instead of being silently ignored.

### Consequences

- Good, because editors complete & check config from the published schemas.
- Good, because doup-go's module & schemas can be reused, with only plugin references & the lock file changing.
- Good, because snake_case keys & env var names map one to one.
- Bad, because each field is described twice (schema & Go type), so they must be kept in step by tests.

### Confirmation

The config module's tests validate example configs against the embedded schemas & check each Go type round trips.

## More Information

Accepted once the [add-doup-config](../../openspec/changes/add-doup-config/) change was implemented & reviewed.

## Pros and Cons of the Options

### JSON or YAML, described by JSON Schema

- Good, because it is proven by every earlier version.
- Good, because JSON Schema is widely supported by editors & validators.
- Bad, because the schema & the Go types are separate.

### A Go struct as the source of truth, with a schema generated from it

- Good, because there is only one definition.
- Bad, because struct tags can't express everything the schemas need (eg: `oneOf` between auth kinds, where `${env:}`
  references are allowed), so the schema would need hand edits anyway.

### A typed config language (eg: CUE or Pkl)

- Good, because of richer validation & reuse.
- Bad, because users would have to learn a new language to configure a dependency updater.
