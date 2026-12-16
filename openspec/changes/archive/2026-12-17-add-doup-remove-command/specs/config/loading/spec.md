# Spec Delta

## ADDED Requirements

### Requirement: Saving keeps the comments of a sequence's other items

When items have only been removed from a sequence of a YAML config, saving SHALL drop the removed items along with their
comments. Every other item SHALL keep its own comments, even one whose values are saved in another form than written
(eg: `network: true` saved as `network: {}`, or `network: "false"` saved as `network: false`).

#### Scenario: Item removed from a list

- **GIVEN** a `doup.yaml` with a comment above each of its three ecosystems
- **WHEN** the second ecosystem is removed from its literal view & it is saved
- **THEN** the file holds the first & third ecosystems, each under its own comment, & the second's comment is gone

#### Scenario: Item removed before one saved in another form

- **GIVEN** a `doup.yaml` with a comment above each of its three ecosystems, the first with `network: true`
- **WHEN** the second ecosystem is removed from its literal view & it is saved
- **THEN** the file holds the first & third ecosystems, each under its own comment, & the second's comment is gone

#### Scenario: Item removed before one with a quoted boolean

- **GIVEN** a `doup.yaml` with a comment above each of its three ecosystems, the first with `network: "false"`
- **WHEN** the second ecosystem is removed from its literal view & it is saved
- **THEN** the file holds the first ecosystem, with `network: false`, & the third, each under its own comment, & the
  second's comment is gone

## MODIFIED Requirements

### Requirement: Saving a config

A config loaded from a file SHALL be saveable back to that file. Saving a YAML file SHALL keep its comments, quoting,
flow style & key order, but SHALL drop the quoting of a value saved as another type than written, so it reads back as
saved. Only changed values are rewritten, but blank lines may be dropped & indentation normalized. A JSON file SHALL be
rewritten whole. The file's permissions SHALL be kept.

#### Scenario: Comments survive

- **GIVEN** a `doup.yaml` with comments
- **WHEN** an ecosystem is added to its literal view & it is saved
- **THEN** the file holds the new ecosystem & every original comment

#### Scenario: Quoted boolean

- **GIVEN** a `doup.yaml` with comments, whose ecosystem has `network: "false"`
- **WHEN** an ecosystem is added to its literal view & it is saved
- **THEN** the file has `network: false`, unquoted, the new ecosystem & every original comment
