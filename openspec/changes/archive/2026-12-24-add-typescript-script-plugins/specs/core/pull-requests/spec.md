## MODIFIED Requirements

### Requirement: Every pull request records a fingerprint

Every pull request doup creates or updates SHALL record a fingerprint of what built it: the host's revision; the start
of the platform plugin's digest (its image's, or for a script the digest `host/script-plugins` defines) & a short hash
of its `with`; & the same for the ecosystem plugin that made the update. A fingerprint SHALL never be empty nor hold
whitespace.

#### Scenario: Fingerprint parts

- **WHEN** a pull request is created
- **THEN** its fingerprint names the host revision, the platform's & the ecosystem's images & their `with` hashes

#### Scenario: Script ecosystem

- **GIVEN** an ecosystem with `use: ./.doup/ecosystems/apm.ts`
- **WHEN** it makes a pull request
- **THEN** the fingerprint holds the start of the script's digest & its `with` hash
