## MODIFIED Requirements

### Requirement: The proxy image

The proxy SHALL run the image its first plugin is given, when it is given one: the bot config's proxy image, resolved to
the digest the repo's lock pins, or as is when pinned to a digest. Otherwise it SHALL run the bot config's `proxy.image`
as is when set, else the official proxy image of the running doup version,
`ghcr.io/brad-jones/doup-openspec/proxy:<version>`. There is one proxy, so a later plugin given another image SHALL run
on the running proxy, & a warning is logged. Resolving an image the lock doesn't pin SHALL fail, saying to lock it,
unless unlocked local images are allowed & it is an exact tag the runtime has.

#### Scenario: Default image

- **GIVEN** a host of version `1.2.3`, no `proxy.image` & plugins given no image
- **WHEN** the proxy starts
- **THEN** it runs `ghcr.io/brad-jones/doup-openspec/proxy:1.2.3`

#### Scenario: Configured image

- **WHEN** the proxy starts with `proxy.image: ghcr.io/acme/doup-proxy:9` & plugins given no image
- **THEN** it runs `ghcr.io/acme/doup-proxy:9`

#### Scenario: Locked image

- **GIVEN** `proxy.image: ghcr.io/acme/doup-proxy@^1`, locked to a digest
- **WHEN** a plugin is loaded with the image resolved against that lock
- **THEN** the proxy runs `ghcr.io/acme/doup-proxy@<digest>`

#### Scenario: Image not locked

- **GIVEN** a lock without an entry for the proxy image
- **WHEN** its image is resolved
- **THEN** it fails, saying it isn't locked

#### Scenario: Another image pinned

- **GIVEN** a running proxy, & a plugin given another image
- **WHEN** the plugin is loaded
- **THEN** it uses the running proxy, & a warning names both images
