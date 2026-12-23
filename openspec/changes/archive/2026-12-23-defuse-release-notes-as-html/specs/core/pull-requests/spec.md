## ADDED Requirements

### Requirement: Release notes never mention or link back

Release notes shown in a body SHALL NOT notify any user or leave a back link on an upstream repository. Outside code,
`@user` & `@org/team` mentions & `#123`, `owner/repo#123` or `GH-123` references SHALL be shown as written but broken so
GitHub does not act on them, & GitHub issue, pull request & discussion addresses SHALL point at `redirect.github.com`.
Code, as GitHub acts on nothing in it, & every other link address SHALL be left as written.

#### Scenario: Mentions

- **GIVEN** a release note saying `Thanks @someone`
- **WHEN** a body is built
- **THEN** it shows `@someone` but doesn't mention the user

#### Scenario: References

- **GIVEN** a release note saying `Fixes #12 & https://github.com/o/r/pull/5`
- **WHEN** a body is built
- **THEN** neither the reference nor the address links back to the upstream repository, & the address still links to the
  pull request via `redirect.github.com`

#### Scenario: Code is left as written

- **GIVEN** a release note with a fenced code block holding `npm i @types/node`
- **WHEN** a body is built
- **THEN** the command is shown byte for byte as written

#### Scenario: Link addresses are left as written

- **GIVEN** a release note linking `[docs](https://example.com/?user=@a#123)`
- **WHEN** a body is built
- **THEN** the link's address is unchanged

### Requirement: Each release note is self contained

What a release note leaves open, eg: a code fence or an HTML element, SHALL end with the note, & SHALL NOT change how
the rest of the body is shown. A note SHALL NOT be able to hide anything in the body, so its comments are left out, & a
note of which nothing is left to show SHALL be shown as having no notes.

#### Scenario: Unclosed fence

- **GIVEN** notes for `2.0.0` ending inside an unclosed fence, & notes for `1.0.0` with a code block & `Thanks @b`
- **WHEN** a body is built
- **THEN** both sections are shown, & `1.0.0`'s code is code & its mention is broken

#### Scenario: Only a comment

- **GIVEN** a release note that is only `<!-- doup:version=9.9.9 -->`
- **WHEN** a body is built
- **THEN** the note is shown as having no notes, & the comment isn't in the body
