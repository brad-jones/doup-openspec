# Spec Delta

## MODIFIED Requirements

### Requirement: Unpublished notes and service failures

Where there is no supported publication or version-specific text, the plugin SHALL return the entry with a null body and
a link to that version, not omit the entry. Failed requests other than confirmed absence SHALL fail the call with
`Http`, and malformed service responses with `InvalidResponse`.

#### Scenario: Tag without release text

- **WHEN** a module has a published tag but no matching release or changelog section
- **THEN** the version is present with a null body and a version-specific URL

#### Scenario: Rate limit

- **WHEN** the release service refuses a request because of a rate limit
- **THEN** the call fails with `Http`, not an entry claiming no notes were published
