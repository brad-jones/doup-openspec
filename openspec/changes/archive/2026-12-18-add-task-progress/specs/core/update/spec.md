## MODIFIED Requirements

### Requirement: Errors describe their own context

Every error in a report SHALL say which stage or action it hit & keep the error that caused it, so the whole chain can
be shown. For image acquisition, the report SHALL substitute a safe cause for raw runtime diagnostics, retaining the
operation, safe image name & any plugin context. No error SHALL hold a secret's value, a credential or a URL's password.

#### Scenario: Clone error chain

- **GIVEN** a repo whose clone fails as the repository wasn't found
- **WHEN** its error is shown with its causes
- **THEN** it reads as a failure to clone the repo, caused by the repository not being found, with the URL's password
  redacted

#### Scenario: Denied plugin image

- **GIVEN** access to a plugin image was denied & the runtime's explanation contains credentials
- **WHEN** the run returns its report, with or without an observer
- **THEN** the failure identifies the stage, plugin, pull & image, with access denied as its cause & no raw diagnostic
  anywhere in the error chain

#### Scenario: Missing local image

- **WHEN** a plugin's local image disappears before startup
- **THEN** the report describes a missing local image, not a registry failure
