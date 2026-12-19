## MODIFIED Requirements

### Requirement: Image tags

Each official image SHALL be tagged with the release version, without a `v` prefix, so version ranges can match it.
Every official image, the proxy included, SHALL also be tagged `latest`, pointing at the newest release. The `latest`
tag is what a doup locks as its proxy image by default, so a release never needs its own proxy image to be locked.

#### Scenario: Image tags

- **WHEN** version `0.2.0` is released
- **THEN** each of `ghcr.io/brad-jones/doup-openspec/proxy` & `ghcr.io/brad-jones/doup-openspec/ecosystem-go` has the
  tags `0.2.0` & `latest`, both for the same image

#### Scenario: Short name resolves to a release

- **GIVEN** a repo config whose ecosystem's `use` is `go@^0.2`, & releases `0.1.0` & `0.2.0`
- **WHEN** its plugins are locked
- **THEN** `ghcr.io/brad-jones/doup-openspec/ecosystem-go:0.2.0` is picked

#### Scenario: Proxy of a release

- **GIVEN** the `doup` from release `0.2.0` & a bot config without `proxy.image`
- **WHEN** its proxy image is locked
- **THEN** `ghcr.io/brad-jones/doup-openspec/proxy:latest` & its digest are pinned
