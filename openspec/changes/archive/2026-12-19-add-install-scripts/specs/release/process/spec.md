## MODIFIED Requirements

### Requirement: A release publishes exactly what was built for it

A release SHALL publish the artifacts built & tested for its pull request (the archives, `checksums.txt` & the install
scripts), & SHALL NOT rebuild them. Before publishing anything, it SHALL check that those artifacts exist & report the
version being released, & that the merged commit holds the GitHub Action built with that version, & fail without
publishing anything if they don't.

#### Scenario: Published bytes are the tested bytes

- **WHEN** the release pull request is merged
- **THEN** each published archive, `checksums.txt` & install script is byte for byte the one its pull request's build
  produced & tested

#### Scenario: Version mismatch

- **GIVEN** artifacts that report a version other than the release pull request's
- **WHEN** the release pull request is merged
- **THEN** the release fails & nothing is published

#### Scenario: Artifacts no longer available

- **GIVEN** the artifacts built for the release pull request have expired
- **WHEN** it is merged
- **THEN** the release fails & nothing is published

#### Scenario: An asset is missing

- **GIVEN** the artifacts built for the release pull request lack `checksums.txt` or an install script
- **WHEN** it is merged
- **THEN** the release fails & nothing is published

#### Scenario: Action missing from the merged commit

- **GIVEN** a merged release pull request whose commit doesn't hold the GitHub Action
- **WHEN** the release runs
- **THEN** the release fails & nothing is published

#### Scenario: Action built with another version

- **GIVEN** a merged release pull request for `0.2.0` whose action was built with version `0.1.1`
- **WHEN** the release runs
- **THEN** the release fails & nothing is published
