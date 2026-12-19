## ADDED Requirements

### Requirement: The proxy image entry

`doup.lock` MAY also hold a `proxy` table, apart from `images`, pinning the proxy image: its `name` (the repository), an
optional `requirement` (the range as written), a `tag` & a `digest`. It is matched against the bot config's
`proxy.image`, as a plugin's `use` is matched against an image entry: the repository is the same, & either an exact tag
matches the entry's `tag` with no `requirement`, or a range is the same as the entry's `requirement`, ignoring
whitespace. An image pinned to a digest is never looked up. Entries for plugins SHALL never affect it, & it SHALL never
be removed because no plugin uses it.

#### Scenario: Range entry

- **WHEN** a lock pins the proxy image `ghcr.io/acme/proxy@^1` to tag `1.2.3`
- **THEN** its `proxy` table has `name = "ghcr.io/acme/proxy"`, `requirement = "^1"`, `tag = "1.2.3"` & the `digest`

#### Scenario: Edited image

- **GIVEN** a `proxy` table for `ghcr.io/acme/proxy@^1`
- **WHEN** the bot config's `proxy.image` is `ghcr.io/acme/proxy@^2`
- **THEN** no entry matches, so the proxy image must be locked again

#### Scenario: Plugins pruned

- **GIVEN** a lock with a `proxy` table & entries for `bun@^0.1` & `npm@^1`
- **WHEN** unused plugin entries are removed, & only `bun@^0.1` is used
- **THEN** the `proxy` table & the `bun@^0.1` entry remain
