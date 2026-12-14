# proxy/network-policy Specification

## Purpose

Defines where a session's requests may go: the plugin's allow & deny lists, the bot-wide ceiling & deny list, & the
extra care taken with addresses that are not on the public internet.

## Requirements

### Requirement: Deny always wins

A request whose destination matches any rule of the session's deny list or of the bot-wide deny list SHALL be denied,
whatever else allows it.

#### Scenario: Allowed & denied

- **GIVEN** a session that allows `*.example.com` & denies `secret.example.com`
- **WHEN** it sends a request to `secret.example.com`
- **THEN** the request is denied

#### Scenario: Bot-wide deny

- **GIVEN** a bot-wide deny list holding `bad.example.com` & a session with an empty allow list
- **WHEN** the session sends a request to `bad.example.com`
- **THEN** the request is denied

### Requirement: Allow lists

A session with an empty allow list SHALL be allowed every public destination. A session with a non-empty allow list
SHALL only be allowed destinations matching one of its rules.

#### Scenario: Empty allow list

- **WHEN** a session with an empty allow list sends a request to `example.org`, which resolves to a public address
- **THEN** the request is allowed

#### Scenario: Not in the allow list

- **WHEN** a session that allows only `registry.npmjs.org` sends a request to `example.org`
- **THEN** the request is denied

### Requirement: The bot-wide allow list is a ceiling

When the bot-wide allow list is not empty, a destination SHALL also match one of its rules to be allowed, so a session's
own allow list can never widen it.

#### Scenario: Session widens the ceiling

- **GIVEN** a bot-wide allow list of `*.github.com`
- **WHEN** a session that allows `example.org` sends a request to `example.org`
- **THEN** the request is denied

### Requirement: How rules match

A host rule SHALL match the host a request is addressed to. An IP or CIDR rule SHALL match the address the request is
sent to. A rule with a port SHALL only match that port. A request's port is its explicit port, or else 80 for `http` &
443 for `https`.

#### Scenario: Port rule

- **GIVEN** a session that allows only `example.com:8443`
- **WHEN** it sends requests to `https://example.com:8443/` & `https://example.com/`
- **THEN** the first is allowed & the second denied

#### Scenario: CIDR rule on a host name

- **GIVEN** a session that allows only `93.184.0.0/16`
- **WHEN** it sends a request to a host that resolves to `93.184.216.34`
- **THEN** the request is allowed

### Requirement: Non-public addresses need explicit permission

A destination address that is not on the public internet (eg: loopback, private, link-local, unique local or reserved)
SHALL be denied, unless the allow lists explicitly permit it with an IP or CIDR rule or a host rule without a wildcard.
IPv4-mapped IPv6 addresses SHALL be judged as the IPv4 address they map.

#### Scenario: Cloud metadata

- **WHEN** a session with an empty allow list sends a request to `169.254.169.254`
- **THEN** the request is denied

#### Scenario: Wildcard doesn't permit a private address

- **GIVEN** a session that allows `*.corp.example.com`, & `git.corp.example.com` resolves to `10.0.0.5`
- **WHEN** it sends a request to `git.corp.example.com`
- **THEN** the request is denied

#### Scenario: Exact host permits a private address

- **GIVEN** a session that allows `git.corp.example.com`, which resolves to `10.0.0.5`
- **WHEN** it sends a request to `git.corp.example.com`
- **THEN** the request is allowed

#### Scenario: Mapped address

- **WHEN** a session with an empty allow list sends a request to `[::ffff:10.0.0.1]`
- **THEN** the request is denied

### Requirement: Secret hosts permit their own private addresses

A secret's host rule without a wildcard SHALL count as explicitly permitting that host's non-public addresses, eg: a
GitHub Enterprise server on a private network. Secret hosts SHALL never add to the allow lists.

#### Scenario: Private secret host

- **GIVEN** a session with an empty allow list & a secret for `ghe.corp.example.com`, which resolves to `10.0.0.7`
- **WHEN** it sends a request to `ghe.corp.example.com`
- **THEN** the request is allowed

#### Scenario: Secret host outside the allow list

- **GIVEN** a session that allows only `registry.npmjs.org` & has a secret for `api.github.com`
- **WHEN** it sends a request to `api.github.com`
- **THEN** the request is denied

### Requirement: A request is sent to the address that was checked

The proxy SHALL resolve a destination host itself, pick the first of its addresses the rules allow & send the request to
exactly that address, so a second lookup can't send it elsewhere. A host with no allowed address SHALL be denied.

#### Scenario: Rebinding

- **GIVEN** a host that resolves to `10.0.0.1` & `93.184.216.34`, & a session with an empty allow list
- **WHEN** the session sends a request to that host
- **THEN** the request is sent to `93.184.216.34`
