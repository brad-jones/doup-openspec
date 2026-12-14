# bindings/calls Specification

## Purpose

Defines how generated bindings behave on a connection: how each side calls & handles methods, how errors, params &
protocol metadata travel, & what happens with malformed messages & when the connection ends.

## Requirements

### Requirement: Both sides from one document

Bindings generated from a document SHALL offer both sides of its interface. The **component** side SHALL handle the
document's exports & call its imports. The **peer** side SHALL handle the document's imports & call its exports.

#### Scenario: Plugin & host from one document

- **GIVEN** Go bindings generated from a plugin's document that exports `discoverDeps` & imports `host.version`
- **WHEN** a plugin uses the component side & the host uses the peer side, over one connection
- **THEN** the host can call `discoverDeps` on the plugin, & the plugin can call `host.version` on the host

### Requirement: Handlers implement every method

Each side SHALL be given one handler per method it handles, with typed params & a typed result. A side SHALL NOT be
started without a handler for each of those methods.

#### Scenario: Missing handler

- **WHEN** Go code uses the component side without implementing `discoverDeps`
- **THEN** the code doesn't build

### Requirement: Typed calls

Calling a method that has a result SHALL send a request with the encoded params, wait for its response & return the
decoded result or an error.

#### Scenario: Calling an export

- **WHEN** the host calls `discoverDeps` & the plugin's handler returns one dependency
- **THEN** the call returns that dependency, decoded as the `Dependencies` type

### Requirement: Notifications

Calling a notification SHALL send a JSON-RPC notification & return once it is sent, without waiting for any answer. The
handling side SHALL run the handler & send nothing back.

#### Scenario: Sending a log

- **WHEN** the plugin calls `host.log`
- **THEN** the host's `host.log` handler runs, & no response is sent

### Requirement: Declared errors

A handler SHALL be able to return any error its method declares, with optional data, which SHALL be sent as an error
response with that error's code & message. The caller SHALL be able to tell which declared error it got.

#### Scenario: Declared error

- **WHEN** the plugin's `discoverDeps` handler returns the declared `InvalidWorkspace` error
- **THEN** the host's call fails with an error recognisable as `InvalidWorkspace`, with code `1001`

### Requirement: Other handler errors

A handler error that is not a JSON-RPC error SHALL be sent as an error response with code `-32603` (Internal error),
whose message is the error's text.

#### Scenario: Unexpected error

- **WHEN** a handler returns a plain error `disk full`
- **THEN** the caller gets an error response with code `-32603` & message `disk full`

### Requirement: Unknown methods

A request for a method the receiving side does not handle SHALL get an error response with code `-32601` (Method not
found). A notification for such a method SHALL be ignored.

#### Scenario: Unknown request

- **WHEN** the host sends a request for `frobnicate`, which the plugin's document doesn't export
- **THEN** the host gets an error response with code `-32601`

### Requirement: Invalid params

A request whose params don't decode into the method's params SHALL get an error response with code `-32602` (Invalid
params), & its handler SHALL NOT run. That covers a missing required param, a param of the wrong type & params in a
structure the method doesn't accept. A notification with invalid params SHALL be ignored.

#### Scenario: Missing required param

- **WHEN** a request for a method with a required param `path` has no `path`
- **THEN** the caller gets an error response with code `-32602`, & the handler doesn't run

### Requirement: Calls must match their method's kind

A request for a notification method SHALL get an error response with code `-32600` (Invalid Request), & its handler
SHALL NOT run. A notification for a method that has a result SHALL be ignored.

#### Scenario: Log sent as a request

- **WHEN** the plugin sends `host.log` as a request, with an `id`
- **THEN** it gets an error response with code `-32600`, & the host's `host.log` handler doesn't run

### Requirement: Param structures

A call SHALL send its params as a JSON object for a `by-name` or `either` method, & as a JSON array in the order of the
method's params for a `by-position` method. A side SHALL accept params by name for a `by-name` method, by position for a
`by-position` method & either way for an `either` method. A method without params SHALL accept absent params.

#### Scenario: Either method called by position

- **WHEN** a request for an `either` method with params `a` & `b` has params `[1, 2]`
- **THEN** the handler gets `a` as `1` & `b` as `2`

#### Scenario: Positional call

- **WHEN** a side calls a `by-position` method with params `a` & `b`
- **THEN** the request's params are a JSON array of `a` then `b`

### Requirement: Receiving _meta

A side SHALL accept `params._meta` on any call passed by name, even when the method declares no params. It SHALL remove
`_meta` before decoding the params, & SHALL make it available to the handler for the length of the call.

#### Scenario: Trace context reaches the handler

- **WHEN** the host calls `discoverDeps` with `params._meta.traceparent` set
- **THEN** the plugin's handler can read that `traceparent`

#### Scenario: Unknown _meta member

- **WHEN** a call's params are `{ "_meta": { "foo": 1 } }` & its method declares no params
- **THEN** the call is handled as if it had no params

### Requirement: Sending _meta

A caller SHALL be able to attach `_meta` to a call. A call made while handling another call SHALL carry, by default, the
`traceparent` & `tracestate` of the call being handled. A call passed by position SHALL never carry `_meta`.

#### Scenario: Logs carry the call's trace context

- **GIVEN** the host calls `discoverDeps` with `params._meta.traceparent` set to `T`
- **WHEN** the plugin's handler sends `host.log` while handling that call
- **THEN** the `host.log` notification carries `params._meta.traceparent` `T`

### Requirement: Concurrent calls

A side SHALL handle incoming calls concurrently, & SHALL match responses to calls by `id`, in whatever order they
arrive. A handler SHALL be able to call the other side & wait for its answer while it handles a call.

#### Scenario: Calling back while handling

- **WHEN** the host calls `discoverDeps` & the plugin's handler calls `host.version` before returning
- **THEN** both calls complete, & the host gets its `discoverDeps` result

#### Scenario: Two calls in flight

- **WHEN** the host makes two calls to the plugin at once, & the second finishes first
- **THEN** each call gets its own result

### Requirement: Cancelling a call

A caller SHALL be able to stop waiting for a call, eg: when a deadline passes. The call SHALL then fail with the reason
it was stopped, & a response arriving later SHALL be ignored.

#### Scenario: Deadline passes

- **WHEN** the host calls `discoverDeps` with a 1 second deadline & the plugin takes 2 seconds to answer
- **THEN** the call fails after 1 second, & the late response is ignored

### Requirement: Batches are rejected

A side that receives a batch SHALL handle none of the requests in it, & SHALL answer with one error response with code
`-32600` (Invalid Request) & a `null` id. The connection SHALL stay open.

#### Scenario: Batch of requests

- **WHEN** the host sends a JSON array of two `discoverDeps` requests
- **THEN** the plugin's handler doesn't run, the host gets one error response with code `-32600` & a `null` id, & later
  calls still work

### Requirement: Malformed messages

A side that receives correctly framed content that is not JSON SHALL answer with an error response with code `-32700`
(Parse error) & a `null` id. Content that is JSON, but neither a request, a notification nor a response, SHALL be
answered with code `-32600` & a `null` id. Either way the connection SHALL stay open.

#### Scenario: Not JSON

- **WHEN** the plugin receives a correctly framed message whose content is `{oops`
- **THEN** it answers with code `-32700` & a `null` id, & later calls still work

### Requirement: The end of a connection

When the connection ends, every call still waiting for a response SHALL fail with an error saying the connection closed.
Handlers still running SHALL be told to stop. A side SHALL let its user wait for the connection to end & learn why.

#### Scenario: Plugin exits mid-call

- **GIVEN** the host is waiting for `discoverDeps`
- **WHEN** the plugin's process exits
- **THEN** the call fails with an error saying the connection closed

#### Scenario: Broken framing

- **WHEN** a side reads a header part without a `Content-Length` field
- **THEN** the connection ends, & the side reports a protocol error as the reason

### Requirement: Service discovery is answered for the component

When a document exports `rpc.discover`, the component side SHALL answer it with the document the bindings were generated
from, as JSON, without a handler. The peer side SHALL offer `rpc.discover` as a call returning that JSON. When the
document doesn't export `rpc.discover`, a request for it SHALL get code `-32601`.

#### Scenario: Discovering a plugin

- **GIVEN** bindings generated from a document that exports `rpc.discover`
- **WHEN** the host calls `rpc.discover` on a plugin using the component side
- **THEN** the result is the document as JSON, which passes the meta-schema

### Requirement: Standard input & output belong to the protocol

The component side SHALL be able to serve over its own process's standard input & output. The bindings SHALL write
nothing to standard output other than framed messages. The peer side SHALL be able to talk over any pair of streams, eg:
those of a process or container it started.

#### Scenario: Component as a process

- **GIVEN** a process that serves the component side over its standard input & output, & writes diagnostics to standard
  error
- **WHEN** a peer starts it & calls each export
- **THEN** every call completes, & the process's standard output holds nothing but framed messages

### Requirement: Requests whose result is always null

A request whose result schema only allows `null` SHALL have handlers & calls without a result: a handler SHALL return
only whether it failed, & SHALL be answered with a `null` result when it succeeds. A call SHALL return only an error, &
SHALL succeed on any successful response.

#### Scenario: Closing a session

- **GIVEN** Go bindings generated for an export `sessions.close` whose result schema is `{ type: "null" }`
- **WHEN** the peer calls `sessions.close` & the component's handler succeeds
- **THEN** the handler & the call each return only an `error`, which is `nil`, & the response's result is `null`

#### Scenario: Failing to close a session

- **WHEN** the component's `sessions.close` handler returns an error
- **THEN** the peer's call returns that error, as for any other request
