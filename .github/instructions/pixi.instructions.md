---
description: How to work with this repo's development environment.
applyTo: "**"
---

### Pixi Development Environment

This repo is built on [pixi](https://pixi.prefix.dev/latest/). All tooling is managed via `pixi.toml`. Always prefix
commands with `pixi run` (eg: `pixi run -- bun foo.ts`) to ensure the correct environment is used.

For JSON queries, use [jaq](https://github.com/01mf02/jaq) instead of `jq`, which isn't installed. `jaq` is written in
Rust & supports most `jq` filters. For example: `pixi run -- go work edit -json | pixi run -- jaq -r '.Use[].DiskPath'`.

#### Tools that don't need pixi

Tools that would typically be installed on a developers machine do not need to be prefixed with `pixi run`. eg: `git`,
`grep`, `sed`, `awk`, `curl`, `wget`, etc. If unsure check what is installed by reading `pixi.toml` at the root of the
repo.
