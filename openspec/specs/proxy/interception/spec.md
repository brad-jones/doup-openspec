# proxy/interception Specification

## Purpose

Defines how the proxy carries a plugin's HTTP & HTTPS requests to their destinations, & how it answers when it refuses a
request or can't deliver it.

## Requirements

### Requirement: The proxy listens on a fixed port

Once initialized, the proxy SHALL accept connections on port 3128 on all of its addresses, including addresses it gains
later, eg: when attached to another network.

#### Scenario: Plugin connects

- **GIVEN** an initialized proxy with session `plugin-1` on `172.18.0.2/16`
- **WHEN** a plugin at `172.18.0.5` connects to `172.18.0.2:3128`
- **THEN** the connection is accepted & belongs to `plugin-1`

### Requirement: Plain HTTP is forwarded

The proxy SHALL forward a plain HTTP request sent to it in absolute form, eg: `GET http://example.com/ HTTP/1.1`,
subject to the session's rules. A request in any other form SHALL be answered with `400`.

#### Scenario: Absolute form

- **WHEN** a plugin sends `GET http://example.com/a` to the proxy & the session allows `example.com`
- **THEN** the request is sent to `example.com` & its response returned to the plugin

#### Scenario: Origin form

- **WHEN** a plugin sends `GET /a` to the proxy, outside a tunnel
- **THEN** the proxy answers `400`

### Requirement: HTTPS is intercepted

The proxy SHALL accept `CONNECT host:port` & present the plugin a certificate for the host, signed by its CA. It SHALL
then read the plugin's requests inside the tunnel & handle each like any other request. HTTPS sent without `CONNECT`
SHALL be answered with `400`.

#### Scenario: Tunnel

- **GIVEN** a plugin that trusts the proxy's CA certificate
- **WHEN** it sends `CONNECT api.example.com:443` & then `GET /a` in the tunnel, & the session allows `api.example.com`
- **THEN** it gets the response of `https://api.example.com/a`

#### Scenario: Wrong host in tunnel

- **WHEN** a request inside a tunnel to `api.example.com:443` names host `other.example.com`
- **THEN** the proxy answers `421`

### Requirement: Tunnels are checked before the handshake

The proxy SHALL refuse a `CONNECT` with `403` before any TLS handshake when the session's rules can already tell that
nothing may be sent to that host & port.

#### Scenario: Denied host

- **WHEN** a plugin sends `CONNECT denied.example.com:443` & the session denies `denied.example.com`
- **THEN** the proxy answers `403` & no TLS handshake takes place

### Requirement: Upstream TLS is verified

The proxy SHALL verify the certificate of every HTTPS destination against the system's trusted roots, or a built-in set
of public roots when the system has none. A destination whose certificate doesn't verify SHALL be answered with `502`.

#### Scenario: Self-signed destination

- **WHEN** a request is sent to an HTTPS destination with a self-signed certificate
- **THEN** the proxy answers `502` & reports the request with decision `error`

### Requirement: HTTP/2 is used where offered

The proxy SHALL offer HTTP/2 to plugins inside tunnels, & SHALL use HTTP/2 to a destination that offers it.

#### Scenario: HTTP/2 client

- **WHEN** a plugin negotiates HTTP/2 inside a tunnel & sends two requests at once
- **THEN** both are answered over that one connection

### Requirement: Unsupported requests are refused

The proxy SHALL answer `501` to a request asking to upgrade the connection (eg: to a websocket), & `400` to a request
with more than one `Host` header.

#### Scenario: Websocket

- **WHEN** a plugin sends a request with `Upgrade: websocket`
- **THEN** the proxy answers `501`

### Requirement: Refusals say why

A request the proxy refuses SHALL be answered by the proxy itself, with the reason in a `text/plain` body & in the
`X-Doup-Reason` header. The reason SHALL never hold a secret's value.

#### Scenario: Denied request

- **WHEN** a request to `denied.example.com` is refused
- **THEN** the response is `403`, & its body & `X-Doup-Reason` header both say the destination is denied

### Requirement: Upstream failures are answered with 502

When a destination can't be reached or fails mid-response, the proxy SHALL answer `502` if nothing was sent to the
plugin yet, or else close the connection, & SHALL report the request with decision `error`.

#### Scenario: Connection refused

- **WHEN** a request is sent to an allowed destination that refuses connections
- **THEN** the proxy answers `502`

### Requirement: Timeouts

The proxy SHALL give up on a destination after 30 seconds without a connection, 5 minutes without the response's
headers, or 5 minutes without a byte of its body, & treat it as an upstream failure.

#### Scenario: Stalled body

- **WHEN** a destination sends its headers & then nothing for 5 minutes
- **THEN** the proxy closes the plugin's connection & reports the request with decision `error`

### Requirement: Hop-by-hop headers are dropped

The proxy SHALL drop hop-by-hop headers, eg: `Connection`, `Proxy-Authorization` & those named in `Connection`, from
requests & responses as it forwards them.

#### Scenario: Proxy-Authorization

- **WHEN** a plugin sends a request with a `Proxy-Authorization` header
- **THEN** the destination receives the request without it
