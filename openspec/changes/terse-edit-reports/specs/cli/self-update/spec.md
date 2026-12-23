# Spec Delta

## MODIFIED Requirements

### Requirement: A report is written

`doup self-update` SHALL write a report to standard output: a line saying what became of doup (updated from its old to
its new version at its path, up to date, kept, a development build, or no archive for the platform), then, in the line
format `doup lock` uses, every locked plugin, kept ones included, with any raised range & newer release outside its
range, & every removed entry, & last what became of each file. Logs & errors SHALL never be written to standard output.

#### Scenario: Updated

- **GIVEN** doup `0.1.2` at `~/.local/bin/doup` & a latest release `0.2.0`
- **WHEN** `doup self-update --yes` succeeds outside any repo
- **THEN** standard output says doup was updated from `0.1.2` to `0.2.0` at `~/.local/bin/doup`, & that there are no
  plugins to upgrade

#### Scenario: Newer release outside the range

- **GIVEN** a repo whose `go@^0.1` is locked to `0.1.3`, the highest `0.1.x`, & a published `0.2.0`
- **WHEN** `doup self-update --yes` is run
- **THEN** standard output shows `go` kept at `0.1.3`, notes `0.2.0` is outside `^0.1` & that `--latest` upgrades to it,
  & says `doup.lock` is up to date

#### Scenario: Range raised

- **GIVEN** a repo whose `go@^0.1` is locked to `0.1.3`, & a published `0.2.0`
- **WHEN** `doup self-update --yes --latest` is run
- **THEN** standard output shows `go` upgraded from `0.1.3` to `0.2.0`, its `use` changed from `go@^0.1` to `go@^0.2.0`,
  & that `doup.yaml` & `doup.lock` were written
