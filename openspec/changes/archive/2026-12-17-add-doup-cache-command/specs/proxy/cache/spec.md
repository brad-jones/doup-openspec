# Spec Delta

## ADDED Requirements

### Requirement: The cache can be read & cleared on disk

A cache directory's responses SHALL be countable & sizeable, & removable, without a running proxy. Reading SHALL NOT
create, change or remove anything, & a directory that doesn't exist SHALL read as 0 responses of 0 bytes. Clearing SHALL
remove every response & create nothing when the directory doesn't exist. A running proxy SHALL keep working when its
cache is cleared under it, & a response it stores after the clear SHALL still answer the same secrets from a later proxy
on the same directory.

#### Scenario: Read without a proxy

- **GIVEN** a cache directory a stopped proxy stored two responses in, of 1000 & 3000 bytes
- **WHEN** it is read
- **THEN** it holds 2 responses of 4000 bytes, & no file in the directory was created, changed or removed

#### Scenario: Read a missing directory

- **WHEN** a cache directory that doesn't exist is read
- **THEN** it holds 0 responses of 0 bytes, & the directory still doesn't exist

#### Scenario: Clear without a proxy

- **GIVEN** a cache directory holding responses
- **WHEN** it is cleared
- **THEN** reading it gives 0 responses

#### Scenario: Same secret after a clear

- **GIVEN** a running proxy whose cache directory was cleared, & which then stored a response to a request carrying
  secret `V`
- **WHEN** a later proxy on the same directory sends that request carrying `V` while the response is fresh
- **THEN** it is answered from the cache

#### Scenario: Clear a missing directory

- **WHEN** a cache directory that doesn't exist is cleared
- **THEN** it succeeds & the directory still doesn't exist

#### Scenario: Unreadable directory

- **GIVEN** a cache directory whose responses can't be listed, eg: for lack of permission
- **WHEN** it is read
- **THEN** it fails saying why

#### Scenario: Can't remove

- **GIVEN** a cache directory holding a response file that can't be removed
- **WHEN** it is cleared
- **THEN** it fails naming the file & why

#### Scenario: Cleared under a running proxy

- **GIVEN** a running proxy whose cache holds a fresh response to `GET https://registry.npmjs.org/left-pad`
- **WHEN** its cache directory is cleared & the request is repeated twice
- **THEN** the first repeat is sent upstream & reported with cache `miss`, & the second is answered from the cache &
  reported with cache `hit`
