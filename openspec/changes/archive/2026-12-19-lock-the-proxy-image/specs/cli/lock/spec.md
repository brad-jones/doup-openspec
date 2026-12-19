## ADDED Requirements

### Requirement: Lock pins the proxy image

`doup lock` SHALL lock the proxy image too, as `proxy`, taken from the bot config (`doupbot.*` & `DOUP_BOT_*` env vars,
which are optional) as locking defines. `--upgrade` SHALL re-resolve it with every plugin, & `--upgrade proxy` alone.
The report SHALL list it after the plugins.

#### Scenario: Default proxy image

- **GIVEN** a repo with a `doup.yaml` & no bot config
- **WHEN** `doup lock` is run
- **THEN** `doup.lock` pins the official proxy image at `latest`, & the report has a `proxy` line

#### Scenario: Custom proxy image from the env

- **GIVEN** `DOUP_BOT_PROXY__IMAGE=ghcr.io/acme/proxy@^1`
- **WHEN** `doup lock` is run
- **THEN** `doup.lock` pins the highest `1.x` tag of that image

#### Scenario: Upgrade only the proxy

- **WHEN** `doup lock --upgrade proxy` is run
- **THEN** only the proxy image is re-resolved
