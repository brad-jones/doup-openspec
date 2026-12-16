# cli/cache Specification

## Purpose

Defines the `doup cache` commands: how a user sees where doup's caches are & how much they hold, & empties them, & what
the commands write & exit with.

## Requirements

### Requirement: Cache shows its help

`doup cache` without a subcommand SHALL show its help, listing `info` & `clear`, & exit with status `0`. Its help SHALL
say that doup's cache dir is `DOUP_CACHE_DIR` or the OS default, & that plugin & tool images are kept by the container
runtime & removed with it, eg: `docker image prune`. An unknown subcommand SHALL be a usage error.

#### Scenario: No subcommand

- **WHEN** `doup cache` is run
- **THEN** its help, listing `info` & `clear` & mentioning `DOUP_CACHE_DIR` & `docker image prune`, is shown & it exits
  with status `0`

#### Scenario: Unknown subcommand

- **WHEN** `doup cache inf` is run
- **THEN** it fails with a usage error & a non-zero status, & nothing is read or cleared

### Requirement: Cache info shows each cache

`doup cache info` SHALL write one line per cache to standard output, in doup's order (see doup's caches): its name, how
many responses it holds (`1 response`, else `<n> responses`), their total size & its dir. A size under 1024 bytes SHALL
be written as `<n> B`, a larger one in the largest of `KiB`, `MiB`, `GiB` or `TiB` it is at least one of, rounded to one
decimal, the next unit up being used when that rounds to `1024.0`, `TiB` being the largest unit. It SHALL take no
arguments.

#### Scenario: Responses cached

- **GIVEN** `DOUP_CACHE_DIR=/tmp/c` & a proxy cache holding 12 responses of 3565158 bytes in all
- **WHEN** `doup cache info` is run
- **THEN** standard output is a single line holding `proxy`, `12 responses`, `3.4 MiB` & `/tmp/c/proxy`

#### Scenario: Never used

- **GIVEN** `DOUP_CACHE_DIR=/tmp/c`, which doesn't exist
- **WHEN** `doup cache info` is run
- **THEN** standard output is a single line holding `proxy`, `0 responses`, `0 B` & `/tmp/c/proxy`, & `/tmp/c` still
  doesn't exist

#### Scenario: One response

- **GIVEN** a proxy cache holding one response of 512 bytes
- **WHEN** `doup cache info` is run
- **THEN** its line holds `1 response` & `512 B`

#### Scenario: Just under a unit

- **GIVEN** a proxy cache holding 1048575 bytes
- **WHEN** `doup cache info` is run
- **THEN** its line holds `1.0 MiB`

#### Scenario: Argument given

- **WHEN** `doup cache info proxy` is run
- **THEN** it fails with a usage error

### Requirement: Cache clear empties caches

`doup cache clear [CACHE...]` SHALL clear each `CACHE`, or every cache when none is given, as clearing defines, & write
`cleared the <name> cache` to standard output for each cache cleared, in doup's order. A `CACHE` that is no cache SHALL
be a usage error naming the valid caches, & nothing SHALL be cleared.

#### Scenario: Clear everything

- **GIVEN** a proxy cache holding responses
- **WHEN** `doup cache clear` is run
- **THEN** standard output is `cleared the proxy cache`, & `doup cache info` then shows `0 responses`

#### Scenario: Clear by name

- **WHEN** `doup cache clear proxy` is run
- **THEN** standard output is `cleared the proxy cache`

#### Scenario: Unknown cache

- **WHEN** `doup cache clear plugins` is run
- **THEN** it fails with a usage error saying `plugins` is no cache & the caches are `proxy`, & nothing is cleared

### Requirement: Cache commands use doup's cache dir

`doup cache info` & `doup cache clear` SHALL work on doup's cache dir, as defined by doup's caches, & SHALL NOT need a
container runtime nor a config file. Logs & errors SHALL never be written to standard output.

#### Scenario: Custom cache dir

- **WHEN** `doup cache clear` is run with `DOUP_CACHE_DIR=/tmp/c`
- **THEN** the responses in `/tmp/c/proxy` are removed, & no other dir is touched

#### Scenario: No config & no container runtime

- **GIVEN** a dir without a repo or bot config, & no container runtime reachable
- **WHEN** `doup cache info` is run there
- **THEN** it succeeds

#### Scenario: Quiet

- **WHEN** `doup cache clear -qq` is run
- **THEN** no log is written, & `cleared the proxy cache` is still written to standard output

### Requirement: The exit status says whether the cache command succeeded

`doup cache info` & `doup cache clear` SHALL exit with status `0` when they succeed. They SHALL exit with a non-zero
status, writing an error saying why (naming the cache when one failed) & nothing to standard output, when a cache can't
be read or cleared, when there is no cache dir, or when given invalid arguments.

#### Scenario: Success

- **WHEN** `doup cache clear` clears every cache
- **THEN** it exits with status `0`

#### Scenario: Can't read

- **GIVEN** a proxy cache dir whose responses can't be listed
- **WHEN** `doup cache info` is run
- **THEN** it exits with a non-zero status, the error names the `proxy` cache & why, & standard output is empty

#### Scenario: Can't clear

- **GIVEN** a response in the proxy cache that can't be removed
- **WHEN** `doup cache clear` is run
- **THEN** it exits with a non-zero status, the error names the `proxy` cache & why, & standard output is empty

#### Scenario: No cache dir

- **GIVEN** `DOUP_CACHE_DIR` is not set & the OS has no per-user cache dir
- **WHEN** `doup cache info` is run
- **THEN** it exits with a non-zero status, saying to set `DOUP_CACHE_DIR`
