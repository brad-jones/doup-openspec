## ADDED Requirements

### Requirement: Update runs the locked proxy image

`doup update` SHALL run the proxy as the repo's `doup.lock` pins the bot config's proxy image (`proxy.image`, else the
official proxy image, `latest`): at the locked digest, or as is when the image is pinned to a digest. A repo whose proxy
image isn't locked SHALL fail, saying to run `doup lock`, unless none of its plugins reaches the proxy because the proxy
is disabled or they have no network. There is one proxy per run, so a repo whose lock pins another image than the
running proxy's SHALL run on the running proxy, with a warning.

#### Scenario: Locked proxy

- **GIVEN** a `doup.lock` pinning the official proxy image to a digest
- **WHEN** `doup update` is run
- **THEN** the proxy runs `ghcr.io/brad-jones/doup-openspec/proxy@<digest>`

#### Scenario: Proxy not locked

- **GIVEN** a `doup.lock` without a proxy entry
- **WHEN** `doup update` is run
- **THEN** the repo fails, saying the proxy image is not locked & to run `doup lock`

## MODIFIED Requirements

### Requirement: Unlocked local images are opt-in

`doup update --allow-unlocked` SHALL run a plugin whose `use` has an exact tag missing from `doup.lock`, & a proxy image
that is an exact tag missing from it, as the image the container runtime already has under that tag, without pulling it.
Without the flag, such a plugin or proxy image SHALL fail its repo as not locked.

#### Scenario: Locally built plugin

- **GIVEN** a repo config whose ecosystem's `use` is `go:0.0.0-dev`, no lock entry for it, & a local image with that tag
- **WHEN** `doup update --local --allow-unlocked` is run
- **THEN** the ecosystem runs that local image, & it is never pulled

#### Scenario: Locally built proxy

- **GIVEN** `proxy.image: ghcr.io/brad-jones/doup-openspec/proxy:0.0.0-dev`, no lock entry for it, & a local image with
  that tag
- **WHEN** `doup update --local --allow-unlocked` is run
- **THEN** the proxy runs that local image, & it is never pulled

#### Scenario: Without the flag

- **GIVEN** the same repo config & image
- **WHEN** `doup update --local` is run
- **THEN** the repo fails, saying the plugin is not locked & to run `doup lock`

### Requirement: Update uses doup's own version

A run SHALL give the plugin host doup's own version, so plugins asking for the host's version get it. The version SHALL
NOT choose the proxy image, which `doup.lock` pins.

#### Scenario: Development build

- **GIVEN** a `doup` built as version `0.0.0-dev`
- **WHEN** a plugin asks for the host's version
- **THEN** it is `0.0.0-dev`
