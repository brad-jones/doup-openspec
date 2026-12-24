## MODIFIED Requirements

### Requirement: Add adds the given plugins

`doup add PLUGIN...` SHALL add each `PLUGIN` to the repo config found at, or above, the current directory, & lock it
into the `doup.lock` beside it, as adding defines. `--dir DIR` SHALL start the search from `DIR` instead. A script
`PLUGIN` SHALL be read from the repo config's dir, as `doup remove` reads one, not from the current dir or `DIR`. With
no repo config, it SHALL fail saying where it looked, & write nothing.

#### Scenario: Add an official plugin

- **GIVEN** a repo whose `doup.yaml` uses `github@^0.1` & `go@^0.1`
- **WHEN** `doup add bun` is run at the repo's root
- **THEN** `doup.yaml` gains an ecosystem `bun@^<highest release>`, & `doup.lock` pins it to a tag & its digest

#### Scenario: Add a script plugin

- **GIVEN** a repo with `doup.yaml` & `.doup/ecosystems/apm.ts` at its root
- **WHEN** `doup add ./.doup/ecosystems/apm.ts` is run at the repo's root
- **THEN** `doup.yaml` gains an ecosystem with `use: ./.doup/ecosystems/apm.ts`, the report shows it as added, &
  `doup.lock` has no entry for it

#### Scenario: Script with a given directory

- **GIVEN** a repo at `../app` with `doup.yaml` at its root & `tools/apm.ts`
- **WHEN** `doup add ./tools/apm.ts --dir ../app/tools` is run
- **THEN** `../app/doup.yaml` gains an ecosystem with `use: ./tools/apm.ts`

#### Scenario: Given directory

- **GIVEN** a repo at `../app` with `doup.yaml` at its root
- **WHEN** `doup add bun --dir ../app/src` is run
- **THEN** `../app/doup.yaml` is edited & locked into `../app/doup.lock`

#### Scenario: No config

- **WHEN** `doup add bun` is run in a repo without a repo config
- **THEN** it fails with an error saying no repo config was found & where it looked, & nothing is written

### Requirement: Failures leave both files as they were

When any plugin can't be added or locked (eg: it is rejected, no tag is in its range, or its registry refuses or can't
be reached), `doup add` SHALL fail with an error naming the plugin & showing its whole chain of causes. Both the repo
config & the lock file SHALL be left as they were. No error or log SHALL show a credential or token.

#### Scenario: Image that doesn't exist

- **WHEN** `doup add ghcr.io/acme/does-not-exist` is run anonymously
- **THEN** it fails naming the plugin & saying the registry refused access, the image may not exist or may not be
  public, & `doup.yaml` & `doup.lock` are unchanged

#### Scenario: Script plugin

- **WHEN** `doup add ./.doup/ecosystems/custom.py` is run
- **THEN** it fails saying Python script plugins are not supported yet, & nothing is written
