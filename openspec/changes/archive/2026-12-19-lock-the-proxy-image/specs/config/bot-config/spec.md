## MODIFIED Requirements

### Requirement: Proxy settings

`proxy` SHALL be optional, with:

- `disabled` (default `false`);
- `cache`: `true`, `false`, or `max_size` & `max_entry_size` in bytes (defaults 1 GiB & 100 MiB);
- `image`: the image the proxy runs, written as a plugin's `use` is (a tag, a `@range` or a `@digest`) but never as a
  short name, & defaulting to the official proxy image, `latest`. Unless it is pinned to a digest, `doup lock` resolves
  it to the tag & digest that `doup.lock` pins.

When `disabled` is `true`, `cache` & `image` SHALL be ignored. An `image` that isn't such a reference SHALL be rejected,
naming `/proxy/image`.

#### Scenario: Cache limits

- **WHEN** `proxy.cache: { max_size: 1048576 }`
- **THEN** the effective cache is on, with `max_size` 1 MiB & the default `max_entry_size`

#### Scenario: Cache off from the env

- **WHEN** `DOUP_BOT_PROXY__CACHE=false` is set
- **THEN** the proxy cache is off

#### Scenario: Image range

- **WHEN** `proxy.image: ghcr.io/acme/proxy@^1`
- **THEN** the config is valid

#### Scenario: Image without a repository

- **WHEN** `proxy.image: proxy`
- **THEN** the config is rejected, naming `/proxy/image`
