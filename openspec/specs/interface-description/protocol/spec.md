# interface-description/protocol Specification

## Purpose

Defines the optional `protocol` object, which declares how a component's messages travel (transport), how they are
delimited (framing) & how they are encoded (serialization), & what each allowed value means on the wire, so both sides
of an interface can talk without any unwritten convention.

## Requirements

### Requirement: Protocol object

A document MAY have a `protocol` object. A document without one SHALL be valid, & its protocol SHALL be unspecified, as
in OpenRPC 1.4.1. When present, `protocol` SHALL have the required fields `transport` & `serialization`, & SHALL also
have `framing` when its transport is `stdio`. It SHALL allow specification extensions, & any other field SHALL make the
document invalid.

#### Scenario: Complete protocol

- **WHEN** a document's protocol is `{ transport: stdio, framing: content-length, serialization: json }`
- **THEN** the protocol is valid

#### Scenario: No protocol

- **WHEN** a document has no `protocol`
- **THEN** the document is valid & does not say how its messages travel, are framed or are serialized

#### Scenario: Missing framing

- **WHEN** a document's protocol has `transport: stdio` & a `serialization` but no `framing`
- **THEN** the document is invalid

### Requirement: Allowed protocol values

Each protocol field SHALL only allow the values this standard defines. Today these are `stdio` & `http` for `transport`,
`content-length` for `framing` & `json` for `serialization`. A new value SHALL only be added with a definition of its
meaning on the wire, & adding one SHALL NOT make an existing document invalid.

#### Scenario: Unsupported framing

- **WHEN** a document declares `framing: newline`
- **THEN** the document is invalid

#### Scenario: Unsupported serialization

- **WHEN** a document declares `serialization: msgpack`
- **THEN** the document is invalid

#### Scenario: Framing with http

- **WHEN** a document declares `transport: http` & `framing: content-length`
- **THEN** the document is invalid

### Requirement: Servers locate a URL-based transport

`servers` SHALL keep its OpenRPC 1.4.1 meaning: where a server is reached, as a URL. It SHALL only apply to transports
that reach a server by URL, & when a document has no `protocol`. With `transport: stdio`, which has none, tools SHALL
ignore `servers`.

#### Scenario: Servers with stdio

- **GIVEN** a document with `transport: stdio` & a root `servers` entry with URL `http://localhost:8080`
- **WHEN** a tool reads the document
- **THEN** the document is valid & the tool talks to the component over stdio, ignoring the URL

#### Scenario: Servers without protocol

- **WHEN** a document has a root `servers` entry & no `protocol`
- **THEN** the document is valid

### Requirement: http transport

With `transport: http`, the component SHALL be a server reached over HTTP or HTTPS, at the URL of one of the document's
servers. The document's root `servers` SHALL have at least one entry. `framing` SHALL be absent, as HTTP delimits each
message. As plain HTTP only lets the peer call the component, the document SHALL NOT import any methods: `imports` SHALL
be absent or empty.

#### Scenario: HTTP server

- **WHEN** a document declares `transport: http` & `serialization: json`, with a root `servers` entry with URL
  `https://api.example.com/rpc`
- **THEN** the document is valid & the peer calls the component at that URL

#### Scenario: HTTP without servers

- **WHEN** a document declares `transport: http` & has no root `servers`, or an empty one
- **THEN** the document is invalid

#### Scenario: HTTP with imports

- **WHEN** a document declares `transport: http` & `imports` has a method
- **THEN** the document is invalid

### Requirement: HTTP messages

With `transport: http`, the peer SHALL send each request & notification as an HTTP `POST`, with `Content-Type:
application/json` & the message as the body, to a server's URL: one of the method's `servers`, or of the root `servers`
if the method has none. The component SHALL answer a request with HTTP status 200 & the response as the body, & a
notification with HTTP status 204 & an empty body.

#### Scenario: Request over HTTP

- **WHEN** the peer POSTs a request to the component
- **THEN** the component answers with status 200, & a body that is the JSON-RPC response

#### Scenario: Notification over HTTP

- **WHEN** the peer POSTs a notification to the component
- **THEN** the component answers with status 204 & an empty body

### Requirement: stdio transport

With `transport: stdio`, the component SHALL run as a process started by its peer. The peer SHALL write messages to the
component's standard input & the component SHALL write messages to its standard output. Standard output SHALL carry
nothing but framed messages.

#### Scenario: Calls in both directions

- **WHEN** the peer calls an export & the component, while handling it, calls an import
- **THEN** both requests & both responses travel over the component's standard input & output

#### Scenario: Stray output

- **WHEN** a component writes a plain text line to its standard output
- **THEN** it has broken the protocol

### Requirement: Standard error is not part of the protocol

With `transport: stdio`, the component's standard error SHALL NOT carry messages. The component MAY write anything to
it, & doing so SHALL NOT affect the protocol.

#### Scenario: Diagnostic output

- **WHEN** a component writes text to its standard error while handling a call
- **THEN** the call completes as if nothing had been written

### Requirement: End of a connection

With `transport: stdio`, the connection SHALL end when the component's standard input or standard output is closed, or
the component exits. Calls still awaiting a response when the connection ends SHALL fail.

#### Scenario: Component exits mid-call

- **GIVEN** the peer is waiting for the response to a call
- **WHEN** the component exits
- **THEN** the call fails

### Requirement: content-length framing

With `framing: content-length`, each message SHALL be a header part, then an empty line, then the content. Each header
field SHALL be ASCII text ending in `\r\n`. The header part SHALL contain a `Content-Length` field whose value is the
content's length in bytes, in decimal.

#### Scenario: Framed message

- **WHEN** a 52 byte message is sent
- **THEN** the bytes written are `Content-Length: 52\r\n\r\n` followed by the 52 bytes of content

#### Scenario: Non-ASCII content

- **WHEN** the content contains `é`, which is 2 bytes in UTF-8
- **THEN** `Content-Length` counts it as 2

#### Scenario: Content with newlines

- **WHEN** the content contains newline characters
- **THEN** the message is still read whole, as its end is given by `Content-Length`

### Requirement: Writing & reading header fields

A sender SHALL write the `Content-Length` field exactly as `Content-Length: ` followed by the length, & MAY write other
header fields, eg: `Content-Type`. A receiver SHALL ignore header fields other than `Content-Length`.

#### Scenario: Extra header

- **WHEN** a receiver reads a message whose header part also has `Content-Type: application/vscode-jsonrpc;
  charset=utf-8`
- **THEN** it reads the message as if the extra field were absent

### Requirement: Broken framing ends the connection

A receiver that reads a header part without a valid `Content-Length`, or a stream that ends inside a message, SHALL
treat it as a protocol error & end the connection, as it can no longer tell where the next message starts.

#### Scenario: Missing length

- **WHEN** a receiver reads a header part with no `Content-Length` field
- **THEN** it ends the connection

### Requirement: json serialization

With `serialization: json`, each message's content SHALL be exactly one JSON-RPC 2.0 request, notification or response
object, encoded as UTF-8 JSON. A message's content is its framed content with `transport: stdio`, & its HTTP body with
`transport: http`. Batches SHALL NOT be sent. A receiver SHALL treat a batch as an invalid request.

#### Scenario: Single message

- **WHEN** a component sends a response
- **THEN** the content is one JSON object with `"jsonrpc": "2.0"`

#### Scenario: Batch

- **WHEN** a peer sends content that is a JSON array of requests
- **THEN** the component treats it as an invalid request & handles none of the requests in it
