# proxy/secrets Specification

## Purpose

Defines how plugins use secrets without ever seeing them: the placeholders they get instead, where the proxy swaps
placeholders for secrets, & how it keeps secrets that destinations echo back from reaching plugins.

## Requirements

### Requirement: Placeholders stand in for secrets

The proxy SHALL mint one placeholder per secret when a session is opened. A placeholder SHALL only hold letters, digits,
`_` & `-`, & SHALL be at least 40 characters long. A secret whose value is known & at least 40 characters long SHALL get
a placeholder of the same length as its value.

#### Scenario: Long token

- **WHEN** a session is opened with a 40 character secret value
- **THEN** its placeholder is 40 characters long

#### Scenario: Short token

- **WHEN** a session is opened with an 8 character secret value
- **THEN** its placeholder is 40 characters long

### Requirement: Placeholders in request headers are swapped

In a request to one of a secret's hosts, the proxy SHALL replace the secret's placeholder with its value in every
header, whether written as is or inside a base64 or base64url encoded value, eg: the credentials of `Authorization:
Basic ...`.

#### Scenario: Bearer token

- **GIVEN** a secret for `api.example.com` with placeholder `P` & value `V`
- **WHEN** a plugin sends `Authorization: Bearer P` to `https://api.example.com/`
- **THEN** `api.example.com` receives `Authorization: Bearer V`

#### Scenario: Basic credentials

- **WHEN** a plugin sends `Authorization: Basic <base64 of "user:P">` to the secret's host
- **THEN** the host receives `Authorization: Basic <base64 of "user:V">`

### Requirement: Placeholders in request URLs are swapped

In a request to one of a secret's hosts, the proxy SHALL replace the secret's placeholder with its value wherever it is
written in the URL's path or query, percent-encoding the value as that part of the URL needs.

#### Scenario: Query token

- **WHEN** a plugin sends `GET https://api.example.com/repos?access_token=P`
- **THEN** `api.example.com` receives `GET /repos?access_token=V`

#### Scenario: Value needing escaping

- **GIVEN** a secret whose value is `a/b&c`
- **WHEN** a plugin sends `GET https://api.example.com/x?token=P` to the secret's host
- **THEN** the host receives `?token=a%2Fb%26c`

#### Scenario: Report holds the placeholder

- **WHEN** a plugin sends `GET https://api.example.com/repos?access_token=P`
- **THEN** the `host.request` report's URL holds `P`, never `V`

### Requirement: Placeholders in request bodies are swapped

In a request to one of a secret's hosts, the proxy SHALL replace the secret's placeholder with its value wherever it is
written in the body as is, including when the body is compressed. Encoded forms of a placeholder in a body, eg: base64,
SHALL be passed on unchanged. A request sent over plain HTTP to a public address SHALL have its body passed on
untouched, as anyone on the way could read a secret in it. Other requests' bodies SHALL be passed on untouched.

#### Scenario: Token exchange

- **WHEN** a plugin posts `{"token":"P"}` to the secret's host
- **THEN** the host receives `{"token":"V"}`

#### Scenario: Gzipped body

- **WHEN** a plugin posts a gzip encoded body holding `P` to the secret's host
- **THEN** the host receives a gzip encoded body that decodes to the same text with `V` in place of `P`

#### Scenario: Base64 in a body

- **WHEN** a plugin posts a body holding the base64 encoding of `"user:" + P` to the secret's host
- **THEN** the host receives that body unchanged

#### Scenario: Body over plain HTTP

- **WHEN** a plugin posts `{"token":"P"}` to `http://api.example.com/`, a public address
- **THEN** the host receives `{"token":"P"}`, never `V`

### Requirement: Placeholders are refused elsewhere

A request whose headers or URL hold a session's placeholder SHALL be denied when its destination isn't one of that
secret's hosts, or when it is plain HTTP to a public address.

#### Scenario: Placeholder to another host

- **GIVEN** a secret for `api.example.com` with placeholder `P`
- **WHEN** a plugin sends `Authorization: Bearer P` to `https://evil.example.org/`
- **THEN** the request is denied, & `evil.example.org` receives nothing

#### Scenario: Placeholder in a URL to another host

- **WHEN** a plugin sends `GET https://evil.example.org/?token=P`
- **THEN** the request is denied, & `evil.example.org` receives nothing

#### Scenario: Placeholder over plain HTTP

- **WHEN** a plugin sends `Authorization: Bearer P` to `http://api.example.com/`, a public address
- **THEN** the request is denied

### Requirement: Secrets in responses are scrubbed

In a response from one of a secret's hosts, the proxy SHALL replace the secret's value with its placeholder in every
header, as is or URL escaped, & throughout the body, so a plugin never receives a secret's value, even when the
destination echoes it.

#### Scenario: Echoed in an error

- **WHEN** the secret's host answers `{"error":"bad token V"}`
- **THEN** the plugin receives `{"error":"bad token P"}`

#### Scenario: Echoed in a header

- **WHEN** the secret's host answers with header `X-Token: V`
- **THEN** the plugin receives `X-Token: P`

#### Scenario: Echoed in a redirect

- **GIVEN** a secret whose value is `a/b&c`
- **WHEN** the secret's host answers with `Location: https://api.example.com/cb?token=a%2Fb%26c`
- **THEN** the plugin receives `Location: https://api.example.com/cb?token=P`

### Requirement: Encoded secrets in responses are scrubbed

The proxy SHALL also find a secret's value in a response body in its base64 & base64url encodings, at any of their 3
byte alignments, & in its URL & JSON escaped forms. None of these SHALL reach the plugin. Other transformations, eg: a
hashed or truncated value, are not caught.

#### Scenario: Base64 in a body

- **WHEN** the secret's host answers a body holding the base64 encoding of `"x:" + V`
- **THEN** the body the plugin receives holds no base64 encoding of `V` at any alignment

#### Scenario: JSON escaped

- **GIVEN** a secret value holding a `"`
- **WHEN** the secret's host answers a JSON body holding the value, escaped as `\"`
- **THEN** the plugin receives the placeholder in its place

### Requirement: Compressed responses are scrubbed

The proxy SHALL decode a response from a secret's host compressed with gzip, deflate, brotli or zstd, & pass it to the
plugin decoded. It SHALL limit the encodings it asks such hosts for to those. A response in an encoding it can't decode
SHALL be answered with `502`.

#### Scenario: Brotli response

- **WHEN** the secret's host answers with `Content-Encoding: br` & a body that echoes `V`
- **THEN** the plugin receives the decoded body, without `Content-Encoding`, with `P` in place of `V`

#### Scenario: Unknown encoding

- **WHEN** the secret's host answers with `Content-Encoding: x-custom`
- **THEN** the proxy answers `502`

### Requirement: Bodies are streamed

The proxy SHALL swap & scrub bodies as they stream, never holding a whole body in memory, & SHALL find a placeholder or
secret even when it is split across the chunks the body arrives in.

#### Scenario: Split across chunks

- **WHEN** the secret's host sends a body with `V` split across two chunks
- **THEN** the plugin receives `P` in its place

#### Scenario: Large body

- **WHEN** the secret's host sends a 1 GiB gzip encoded body
- **THEN** the plugin receives it decoded & scrubbed, & the proxy's memory use does not grow with the body's size

### Requirement: Body lengths stay correct

A response from a secret's host SHALL be sent to the plugin without a `Content-Length`, as scrubbing may change it. A
request to a secret's host SHALL keep its `Content-Length` when each of its secrets' placeholders is as long as its
value, & SHALL otherwise be sent without one.

#### Scenario: Same length placeholder

- **GIVEN** a secret for `api.example.com` whose placeholder is as long as its value
- **WHEN** a plugin posts a body with `Content-Length: 100` to `api.example.com`
- **THEN** `api.example.com` receives `Content-Length: 100`

#### Scenario: Different length placeholder

- **GIVEN** a secret for `api.example.com` with an 8 character value
- **WHEN** a plugin posts a body with a `Content-Length` to `api.example.com`
- **THEN** `api.example.com` receives the body without a `Content-Length`
