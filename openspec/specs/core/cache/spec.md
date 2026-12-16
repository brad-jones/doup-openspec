# core/cache Specification

## Purpose

Defines doup's caches: where doup keeps what it caches between runs, which caches there are, & what reading & clearing
them does.

## Requirements

### Requirement: doup's cache dir

doup's cache dir SHALL be `DOUP_CACHE_DIR` when it is set & not empty, a relative path being read from the current
directory, else the `doup` dir in the OS's per-user cache dir. When neither is known, a command that needs it SHALL fail
saying to set `DOUP_CACHE_DIR`.

#### Scenario: Default

- **GIVEN** `DOUP_CACHE_DIR` is not set, on Linux with `XDG_CACHE_HOME` unset & `HOME=/home/u`
- **WHEN** doup's cache dir is looked up
- **THEN** it is `/home/u/.cache/doup`

#### Scenario: Set

- **WHEN** `DOUP_CACHE_DIR=/var/cache/doup` is set
- **THEN** doup's cache dir is `/var/cache/doup`

#### Scenario: Relative

- **WHEN** `DOUP_CACHE_DIR=.cache/doup` is set & the current directory is `/work`
- **THEN** doup's cache dir is `/work/.cache/doup`

#### Scenario: Empty

- **WHEN** `DOUP_CACHE_DIR` is set to an empty value
- **THEN** doup's cache dir is the default

#### Scenario: No cache dir

- **GIVEN** `DOUP_CACHE_DIR` is not set & the OS has no per-user cache dir, eg: on Linux with `XDG_CACHE_HOME` & `HOME`
  both unset
- **WHEN** a command that needs doup's cache dir is run
- **THEN** it fails saying there is no cache dir & to set `DOUP_CACHE_DIR`

### Requirement: The proxy cache is kept in the cache dir

doup SHALL keep one cache, named `proxy`: the responses the proxy cached for plugins, in the `proxy` dir of doup's cache
dir. Caches SHALL always be listed & cleared in doup's order, a fixed order of its caches, today only `proxy`. Updating,
in local mode or not, SHALL give the proxy that dir, so it is kept between runs.

#### Scenario: Only the proxy cache

- **WHEN** doup's caches are read
- **THEN** exactly one cache is reported, `proxy`, in the `proxy` dir of doup's cache dir

#### Scenario: Update uses the cache dir

- **GIVEN** `DOUP_CACHE_DIR=/tmp/c`
- **WHEN** an update runs with the proxy's cache on
- **THEN** the proxy's responses are stored in `/tmp/c/proxy`

### Requirement: Plugin images are not a doup cache

Plugin, tool & proxy images SHALL NOT be one of doup's caches. They are kept by the container runtime, & reading or
clearing doup's caches SHALL never list, remove or pull an image.

#### Scenario: Clearing leaves images

- **GIVEN** the container runtime has the image of a plugin doup ran
- **WHEN** every cache is cleared
- **THEN** the runtime still has that image

### Requirement: Cache info

Reading doup's caches SHALL give, for each cache, its name, its dir, how many responses it holds & their total size in
bytes. A cache whose dir doesn't exist SHALL hold 0 responses of 0 bytes. Reading SHALL NOT create, change or remove
anything, & SHALL NOT need a container runtime.

#### Scenario: Responses cached

- **GIVEN** the proxy cache holds two responses, of 1000 & 3000 bytes
- **WHEN** doup's caches are read
- **THEN** `proxy` is reported with its dir, 2 responses & 4000 bytes

#### Scenario: Never used

- **GIVEN** doup's cache dir doesn't exist
- **WHEN** doup's caches are read
- **THEN** `proxy` is reported with 0 responses & 0 bytes, & doup's cache dir still doesn't exist

#### Scenario: No container runtime

- **GIVEN** no container runtime is reachable
- **WHEN** doup's caches are read
- **THEN** it succeeds

#### Scenario: Unreadable

- **GIVEN** the proxy cache's dir can't be read
- **WHEN** doup's caches are read
- **THEN** it fails naming the `proxy` cache & why

### Requirement: Clearing caches

Clearing SHALL empty each named cache, or every cache when none is named, so it then holds 0 responses, & SHALL report
each cache it cleared, in doup's order. A name that is no cache SHALL be rejected naming the valid names, clearing
nothing. A cache whose dir doesn't exist SHALL count as cleared & nothing SHALL be created. Clearing SHALL NOT need a
container runtime.

#### Scenario: Clear everything

- **GIVEN** the proxy cache holds responses
- **WHEN** caches are cleared without naming any
- **THEN** `proxy` is reported cleared & then holds 0 responses

#### Scenario: Clear by name

- **WHEN** the `proxy` cache is cleared by name
- **THEN** `proxy` is reported cleared

#### Scenario: Named twice

- **WHEN** the caches `proxy` & `proxy` are cleared
- **THEN** `proxy` is cleared & reported once

#### Scenario: Unknown name

- **WHEN** the caches `proxy` & `plugins` are cleared
- **THEN** it fails saying `plugins` is no cache & that the caches are `proxy`, & the proxy cache still holds its
  responses

#### Scenario: Never used

- **GIVEN** doup's cache dir doesn't exist
- **WHEN** every cache is cleared
- **THEN** `proxy` is reported cleared & doup's cache dir still doesn't exist

#### Scenario: Can't remove

- **GIVEN** a response in the proxy cache can't be removed
- **WHEN** every cache is cleared
- **THEN** it fails naming the `proxy` cache & why
