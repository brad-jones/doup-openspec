# interface-description/methods Specification

## Purpose

Defines how a document describes the JSON-RPC methods of an interface in both directions: the methods the described
component provides (exports) & the methods it calls on its peer (imports), including notifications, params & the
protocol metadata a call may carry.

## Requirements

### Requirement: Imports & exports

A document SHALL list the methods the component provides in `exports` & the methods it calls in `imports`. Each entry
SHALL be a Method Object or a Reference Object to a method. `exports` (or its alias `methods`) SHALL be required &
`imports` SHALL be optional, meaning no imports when absent. Either MAY be empty.

#### Scenario: Empty exports only

- **WHEN** a document has `exports: []` & no `imports`
- **THEN** the document is valid & the component imports nothing

#### Scenario: No exports

- **WHEN** a document has `imports` but neither `exports` nor `methods`
- **THEN** the document is invalid

### Requirement: methods is an alias of exports

A document MAY use `methods` instead of `exports`, & it SHALL mean exactly what `exports` means. A document SHALL NOT
have both.

#### Scenario: Upstream-style methods

- **WHEN** a document lists `discoverDeps` in `methods` & has no `exports`
- **THEN** `discoverDeps` is an export of the component

#### Scenario: Both methods & exports

- **WHEN** a document has both `methods` & `exports`
- **THEN** the document is invalid

### Requirement: Direction of a method

A document SHALL describe one component. Every method in `exports` (or `methods`) SHALL be provided by the component &
called by its peer. Every method in `imports` SHALL be provided by the peer & called by the component.

#### Scenario: Plugin interface

- **GIVEN** a plugin's document with `discoverDeps` in `exports` & `host.version` in `imports`
- **WHEN** the host & the plugin talk
- **THEN** the host may call `discoverDeps` on the plugin, & the plugin may call `host.version` on the host

### Requirement: Method names are unique within a direction

A method's name SHALL be unique within `imports` & unique within `exports` (or `methods`). The same name MAY appear in
both directions, as two methods that each side provides to the other. This rule is not checked by the meta-schema.

#### Scenario: Duplicate export

- **WHEN** `exports` has two methods named `discoverDeps`
- **THEN** the document is invalid

#### Scenario: Same name in both directions

- **WHEN** both `imports` & `exports` have a method named `ping`
- **THEN** the document is valid

### Requirement: Reserved rpc prefix

A method name starting with `rpc.` SHALL be reserved for methods the standard defines. The only such method SHALL be
`rpc.discover`, & only as an export.

#### Scenario: Custom rpc method

- **WHEN** `exports` has a method named `rpc.ping`
- **THEN** the document is invalid

#### Scenario: Discover as an import

- **WHEN** `imports` has a method named `rpc.discover`
- **THEN** the document is invalid

### Requirement: Service discovery

A component MAY export `rpc.discover`. If it does, the method SHALL take no params & SHALL return the component's own
document as a JSON value.

#### Scenario: Discovering a component

- **GIVEN** a component that exports `rpc.discover`
- **WHEN** its peer calls `rpc.discover`
- **THEN** the result is the component's document, which passes the meta-schema

### Requirement: Notifications

A method with no `result` SHALL be a notification: it SHALL only be sent as a JSON-RPC notification, & it SHALL never be
answered. A notification SHALL NOT list `errors`.

#### Scenario: Log notification

- **WHEN** `imports` has a `host.log` method with no `result`
- **THEN** the component sends `host.log` as a notification & gets no response

#### Scenario: Notification with errors

- **WHEN** a method with no `result` lists an error
- **THEN** the document is invalid

### Requirement: Param structure

A method's `paramStructure` SHALL be `by-name` (params are a JSON object), `by-position` (a JSON array) or `either`, &
SHALL default to `either`, as in OpenRPC 1.4.1.

#### Scenario: Default param structure

- **WHEN** a method doesn't declare `paramStructure`
- **THEN** its params may be passed by name or by position

#### Scenario: Positional params

- **WHEN** a method declares `paramStructure: by-position`
- **THEN** the document is valid & the method's params are passed as an array

### Requirement: The _meta param is reserved

No Content Descriptor SHALL be named `_meta`, whether it is inline or a component, as that name is reserved for protocol
metadata in every method's params.

#### Scenario: Param named _meta

- **WHEN** a method declares a param named `_meta`
- **THEN** the document is invalid

### Requirement: Protocol metadata in _meta

Every request & notification that passes its params by name MAY carry `params._meta`, an object of protocol metadata.
Its `traceparent` & `tracestate` members, when present, SHALL be W3C Trace Context values for the call. A receiver SHALL
ignore `_meta` members it does not know, & SHALL NOT reject a call for carrying `_meta`.

#### Scenario: Trace context on a call

- **WHEN** the peer calls a method with `params._meta.traceparent` set
- **THEN** the component may associate the work it does for the call, eg: its logs, with that trace

#### Scenario: Method without params

- **GIVEN** a `by-name` or `either` method that declares no params
- **WHEN** it is called with params `{ "_meta": { "traceparent": "00-…-01" } }`
- **THEN** the call is accepted as if it had no params

#### Scenario: Positional call

- **WHEN** a method is called with its params as an array
- **THEN** the call carries no `_meta`

#### Scenario: Unknown member

- **WHEN** a call carries `params._meta.foo`
- **THEN** the receiver ignores `foo`

### Requirement: Example params match the method's params

Each example param's name in a method's example pairings SHALL be one of the method's params. An example pairing of a
notification SHALL NOT have a `result`. The meta-schema does not check example param names, or examples given as
references.

#### Scenario: Unknown example param

- **WHEN** an example pairing of `discoverDeps`, which declares no params, has a param named `path`
- **THEN** the document is invalid

#### Scenario: Notification example with a result

- **WHEN** an example pairing of a notification has a `result`
- **THEN** the document is invalid
