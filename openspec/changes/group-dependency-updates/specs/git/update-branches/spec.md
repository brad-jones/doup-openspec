# Spec Delta

## ADDED Requirements

### Requirement: Group branch name

A group's branch SHALL be named `doup/group/<kind>/<group>-<hash>`, where `<kind>` is `next` or `latest`, `<group>` is
the group's name made a valid ref segment & cut to 100 bytes like any other segment, & `<hash>` a short hash of the
group's whole name over input no update branch is hashed from. It SHALL be exactly as deep as an update branch.

#### Scenario: Group branch

- **WHEN** group `golang-x`'s `next` branch is named
- **THEN** it is `doup/group/next/golang-x-<hash>`, & its `latest` branch differs only in its kind

#### Scenario: Long group name

- **WHEN** a group's name is 150 bytes long
- **THEN** its segment is cut to 100 bytes, & another group sharing its first 100 bytes gets a different branch

#### Scenario: No clash with a plugin named group

- **GIVEN** a plugin named `group` with a dependency named `golang-x`
- **WHEN** its `next` update branch & group `golang-x`'s `next` branch are named
- **THEN** they are different branches
