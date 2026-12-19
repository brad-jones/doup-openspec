---
description: Backwards compatibility is of no concern in this repo.
applyTo: "**"
---

### No Backwards Compatibility

Backwards compatibility is **of no concern** in this repo. Every earlier version of doup, including the original Rust
version, [doup-zig](https://github.com/brad-jones/doup-zig), [doup-go](https://github.com/brad-jones/doup-go) &
[doup-bun](https://github.com/brad-jones/doup-bun), is a proof of concept (see `docs/origin-story.md`). They are prior
art to learn from & port code from, not something to stay compatible with.

- Never add migration paths, compatibility shims, deprecation periods or fallbacks for config files, lock files, plugin
  interfaces, CLI flags or anything else from earlier versions.
- Don't list "breaks compatibility with doup-go/doup-bun/Rust" as a downside of a decision, & don't mark changes as
  **BREAKING** because they differ from an earlier version or from an earlier change in this repo.
- When porting from an earlier version, keep what is good & change whatever should be different, without weighing the
  cost to existing users. There are none.
- An OpenSpec design's Migration Plan only needs to cover rolling back the change itself.
