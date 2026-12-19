## ADDED Requirements

### Requirement: The proxy image is locked too

When locking is given a bot config, it SHALL lock the proxy image that config names (`proxy.image`, else the official
proxy image, `latest`) as a plugin is, & record it apart from the plugins. A range locks to its highest matching tag, an
exact tag to its digest, & a locked proxy image stays locked unless upgraded, without reaching its registry. It is
upgraded as `proxy`, by name or with every plugin. When the proxy is disabled, or the image is pinned to a digest, the
lock SHALL have no proxy entry, & no registry is asked about it. A `proxy.image` that isn't a valid reference SHALL fail
locking before anything is resolved. Without a bot config, the proxy entry SHALL be left as it is, & naming `proxy` to
upgrade fails as an unknown plugin. The report SHALL include the locked proxy image in the form of a locked plugin.

#### Scenario: Custom proxy image

- **GIVEN** a bot config with `proxy.image: ghcr.io/acme/proxy@^1` & tags `1.2.0`, `1.2.3` & `2.0.0`
- **WHEN** locking is given it
- **THEN** the lock pins the proxy to `1.2.3` & its digest, & the report names it `proxy`

#### Scenario: Official proxy image by default

- **GIVEN** a bot config without `proxy.image`
- **WHEN** locking is given it
- **THEN** the lock pins `ghcr.io/brad-jones/doup-openspec/proxy` at `latest` & its digest

#### Scenario: Proxy image stays locked

- **GIVEN** the proxy locked to `1.2.3`, & a newer tag `1.3.0`
- **WHEN** it is locked again
- **THEN** it stays at `1.2.3`, & no registry is asked about it

#### Scenario: Upgrading the proxy image

- **GIVEN** `proxy.image: ghcr.io/acme/proxy`, locked, & `latest` since moved
- **WHEN** locking upgrades `proxy`
- **THEN** it is locked to the new digest, & reported as upgraded

#### Scenario: Pinned or disabled

- **GIVEN** a lock with a proxy entry
- **WHEN** it is locked with a bot config that pins the proxy image to a digest, or disables the proxy
- **THEN** the proxy entry is removed, & no registry is asked about the proxy

#### Scenario: Without a bot config

- **GIVEN** a lock with a proxy entry
- **WHEN** it is locked without a bot config
- **THEN** the proxy entry is as it was
