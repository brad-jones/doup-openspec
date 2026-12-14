# proxy/management Specification

## Purpose

Defines the proxy's management interface: how the host starts the proxy, admits & removes plugins, manages the response
cache, & learns what the proxy & its plugins did.

## Requirements

### Requirement: The management interface is described by a document

The proxy's management interface SHALL be described by an extended OpenRPC document that ships with the proxy. Its
exports are the methods the host calls on the proxy, & its imports the methods the proxy calls on the host. The proxy
SHALL answer `rpc.discover` with that document.

#### Scenario: Discover

- **WHEN** the host calls `rpc.discover`
- **THEN** the proxy answers with its management interface document

### Requirement: Initialize starts the proxy

`initialize` SHALL take the cache settings (limits, or none to turn the cache off) & the bot-wide network allow & deny
lists. It SHALL create the proxy's certificate authority, open the cache & start accepting connections, then return the
proxy's version & the CA's certificate. The CA's private key SHALL never leave the proxy.

#### Scenario: Initialized

- **WHEN** the host calls `initialize` with a 1 GiB cache & empty bot-wide lists
- **THEN** the result holds the proxy's version & a PEM encoded CA certificate, & the proxy accepts connections

#### Scenario: Not listening before initialize

- **GIVEN** a proxy that has not been initialized
- **WHEN** a client connects to the proxy's port
- **THEN** the connection is refused

### Requirement: Invalid bot-wide rules are rejected

`initialize` SHALL fail with an invalid params error naming the rule & why, & leave the proxy uninitialized, when a
bot-wide allow or deny rule is invalid.

#### Scenario: Bad bot-wide rule

- **WHEN** the host calls `initialize` with a bot-wide deny list holding `exa mple.com`
- **THEN** the call fails with an invalid params error naming `exa mple.com`, & a later valid `initialize` succeeds

### Requirement: Initialize is called once, first

Every method other than `initialize` & `rpc.discover` SHALL fail with a `NotInitialized` error until `initialize` has
succeeded. A second `initialize` SHALL fail with an `AlreadyInitialized` error & change nothing.

#### Scenario: Opening a session too early

- **WHEN** the host calls `sessions.open` before `initialize`
- **THEN** the call fails with `NotInitialized`

#### Scenario: Initializing twice

- **GIVEN** an initialized proxy
- **WHEN** the host calls `initialize` again
- **THEN** the call fails with `AlreadyInitialized`

### Requirement: Opening a session admits a plugin

`sessions.open` SHALL take a session ID chosen by the host, the network the proxy reaches the plugin on, the plugin's
allow & deny lists, whether its responses may be cached, & its secrets. It SHALL return the placeholder of each secret,
by secret name. The host SHALL open a plugin's session before starting the plugin.

#### Scenario: Session with a secret

- **WHEN** the host opens session `plugin-1` with a secret named `npm_token` for `registry.npmjs.org`
- **THEN** the result maps `npm_token` to a placeholder, & connections from `plugin-1`'s network are served

### Requirement: Invalid sessions are rejected

`sessions.open` SHALL fail with an `InvalidSession` error, opening nothing, when the session is invalid: an invalid
network rule, a network the proxy has no address on, a secret without hosts, or two secrets with the same name. The
error SHALL say what is wrong & SHALL never include a secret's value.

#### Scenario: Bad rule

- **WHEN** the host opens a session whose `deny` holds `exa mple.com`
- **THEN** the call fails with `InvalidSession`, naming the rule

#### Scenario: Foreign network

- **WHEN** the host opens a session on `10.9.9.1/24` & the proxy has no address `10.9.9.1`
- **THEN** the call fails with `InvalidSession`

### Requirement: Conflicting sessions are rejected

`sessions.open` SHALL fail with a `SessionConflict` error, opening nothing, when the session's ID is already open or its
network overlaps the network of an open session.

#### Scenario: Same ID twice

- **GIVEN** an open session `plugin-1`
- **WHEN** the host opens another session `plugin-1`
- **THEN** the call fails with `SessionConflict`

### Requirement: Closing a session removes a plugin

`sessions.close` SHALL take a session ID, close every connection that belongs to the session & forget its secrets &
rules. Closing a session that isn't open SHALL succeed & do nothing.

#### Scenario: Close with an open connection

- **GIVEN** session `plugin-1` with a connection in progress
- **WHEN** the host closes `plugin-1`
- **THEN** the connection is closed, & new connections from its network are refused

#### Scenario: Close unknown session

- **WHEN** the host closes a session ID that was never opened
- **THEN** the call succeeds

### Requirement: Cache stats & clearing

`cache.stats` SHALL return whether the cache is on, how many responses it holds & their total size in bytes.
`cache.clear` SHALL remove every response from the cache. With the cache off, `cache.stats` SHALL report it off & empty,
& `cache.clear` SHALL succeed.

#### Scenario: Stats after a cached response

- **GIVEN** an initialized proxy with the cache on that has stored one 4 KiB response
- **WHEN** the host calls `cache.stats`
- **THEN** the result says the cache is on & holds 1 entry of 4096 bytes

#### Scenario: Clear

- **WHEN** the host calls `cache.clear` & then `cache.stats`
- **THEN** the cache holds 0 entries

### Requirement: Every request is reported

Once a plugin's request is done, the proxy SHALL send the host a `host.request` notification describing it: the session,
a request ID, when it started, the method, the URL, the status, whether it was allowed, denied or failed & why, how the
cache answered it, its duration & the names of the secrets used. A report SHALL never hold a secret's value.

#### Scenario: Request with a secret

- **WHEN** a plugin's `GET` to `https://registry.npmjs.org/left-pad` is sent with its `npm_token` secret
- **THEN** the host receives a report for that session & URL, with status 200, decision `allowed` & secrets used
  `[npm_token]`, & no part of the report holds the secret's value

#### Scenario: Denied request

- **WHEN** a plugin's request is refused by its network rules
- **THEN** the host receives a report with decision `denied` & the reason

### Requirement: The proxy logs through the host

The proxy SHALL send its own diagnostics, eg: a cache entry it could not store, to the host as `host.log` notifications
with a level, a message & attributes, & SHALL also write them to its standard error. They SHALL never hold a secret's
value.

#### Scenario: Cache write failure

- **WHEN** the proxy fails to store a response in the cache
- **THEN** the host receives a `host.log` notification at level `warn` describing the failure

### Requirement: The proxy stops when the host goes

When the host's end of the management interface closes, the proxy SHALL stop accepting connections, close every open
connection & exit successfully.

#### Scenario: Host exits

- **GIVEN** an initialized proxy with an open session
- **WHEN** the host closes its end of the management interface
- **THEN** the proxy closes all connections & exits with status 0
