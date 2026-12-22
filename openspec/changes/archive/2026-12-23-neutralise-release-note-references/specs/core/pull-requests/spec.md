## ADDED Requirements

### Requirement: Release notes never mention or link back

Release notes shown in a body SHALL NOT notify any user or leave a back link on an upstream repository. `@user` &
`@org/team` mentions & `#123` or `owner/repo#123` references SHALL be shown as written but broken so GitHub does not act
on them, & GitHub issue & pull request addresses SHALL point at `redirect.github.com`.

#### Scenario: Mentions

- **GIVEN** a release note saying `Thanks @someone`
- **WHEN** a body is built
- **THEN** it shows `@someone` but doesn't mention the user

#### Scenario: References

- **GIVEN** a release note saying `Fixes #12 & https://github.com/o/r/pull/5`
- **WHEN** a body is built
- **THEN** neither the reference nor the address links back to the upstream repository
