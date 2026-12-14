# proxy/sessions Specification

## Purpose

Defines how the proxy tells plugins apart when they all share it: which session each connection belongs to, & what keeps
one plugin from using another's secrets, rules or connections.

## Requirements

### Requirement: A session is a network

Each session SHALL be opened on a network, given as the proxy's own address on that network & the network's prefix, eg:
`172.18.0.2/16`. A plugin reaches the proxy at that address, on the proxy's port.

#### Scenario: Session network

- **WHEN** the host opens session `plugin-1` on `172.18.0.2/16`
- **THEN** connections the proxy accepts on `172.18.0.2` from an address in `172.18.0.0/16` belong to `plugin-1`

### Requirement: A connection needs both addresses on the session's network

A connection SHALL belong to a session only when the proxy address it arrived on is the session's address & its peer's
address is on the session's network. Any other connection SHALL be closed without being read from, & SHALL NOT be
attributed to any session.

#### Scenario: Peer from another network

- **GIVEN** session `a` on `172.18.0.2/16` & session `b` on `172.19.0.2/16`
- **WHEN** a connection arrives on `172.19.0.2` from peer `172.18.0.5`
- **THEN** the proxy closes it, & it is attributed to neither `a` nor `b`

#### Scenario: No session for the address

- **WHEN** a connection arrives on a proxy address that no open session uses
- **THEN** the proxy closes it

### Requirement: Session networks never overlap

No two open sessions SHALL have overlapping networks, so every peer address belongs to at most one session.

#### Scenario: Overlapping network

- **GIVEN** an open session on `172.18.0.2/16`
- **WHEN** the host opens a session on `172.18.5.2/24`
- **THEN** the call fails with `SessionConflict`

### Requirement: Sessions share nothing secret

A session's secrets, placeholders & rules SHALL only ever apply to connections that belong to it. A placeholder of
another session SHALL be treated as ordinary text, never swapped for that session's secret.

#### Scenario: Another plugin's placeholder

- **GIVEN** sessions `a` & `b`, each with a secret for `api.example.com`
- **WHEN** a request in session `a` carries `b`'s placeholder to `api.example.com`
- **THEN** the request is sent with `b`'s placeholder as is, & never with `b`'s secret

### Requirement: Placeholders can't be guessed

Every placeholder SHALL hold at least 160 random bits, & SHALL be minted anew each time a session is opened.

#### Scenario: Same secret, two sessions

- **WHEN** two sessions are opened with the same secret value
- **THEN** their placeholders differ

### Requirement: The proxy never connects to itself

The proxy SHALL refuse to forward a request to any of its own addresses, on any network, whatever the session's rules
allow. That includes addresses the proxy gained after it was initialized.

#### Scenario: Request to the proxy's other address

- **GIVEN** session `a` on `172.18.0.2/16` that allows `172.19.0.0/16`, & the proxy also has address `172.19.0.2`
- **WHEN** a request in session `a` is addressed to `http://172.19.0.2:3128/`
- **THEN** the request is denied & reported with decision `denied`

#### Scenario: Loopback

- **WHEN** a session that allows `127.0.0.0/8` sends a request to `http://127.0.0.1/`
- **THEN** the request is denied
