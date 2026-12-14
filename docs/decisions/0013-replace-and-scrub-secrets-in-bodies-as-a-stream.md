---
status: accepted
date: 2026-12-14
decision-makers: Brad Jones
tags:
  - security
  - proxy
---

# The proxy replaces & scrubs secrets in bodies, as a stream

## Context and Problem Statement

Plugins never see real secret values ([ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md)): the proxy swaps
placeholders for secrets in request headers & swaps them back in response headers. Bodies were left alone, so:

- a plugin can't use a secret in a request body (eg: an OAuth token exchange or a GraphQL query);
- a plugin sees its own real secret if an allowed host echoes it back in a response body (eg: in an error message).

Should the proxy also handle bodies, given that they can be any size (eg: multi GiB registry downloads)?

## Decision Drivers

- Plugins should never see real secret values, even when a host echoes them.
- The proxy must never hold a whole body in memory.
- An allowed host is already trusted with the secret, so this is defence in depth, not a hard guarantee.

## Considered Options

- Leave bodies alone, trusting allowed hosts not to echo secrets
- Replace & scrub secrets in bodies, buffering each body
- Replace & scrub secrets in bodies, as a stream

## Decision Outcome

Chosen option: "Replace & scrub secrets in bodies, as a stream", because it was shown to be feasible in bounded memory,
which was the condition for doing it at all.

- **Streaming:** bodies are scanned as a stream for a fixed set of strings, holding at most one chunk plus the longest
  string being searched for. A body is never held in memory whole.
- **Which bodies:** only those sent to & received from hosts in a secret's `hosts`, the only hosts that ever receive it.
  Other traffic is passed through untouched.
- **Requests:** placeholders are replaced with their secrets, as in headers.
- **Responses:** real secret values are replaced with their placeholders, as in headers.
- **Encoded forms:** the raw value is matched, along with its base64 encoding at each of its 3 possible byte alignments
  & its URL & JSON escaped forms. Other transformations (eg: hashed or truncated) can't be caught; that is accepted.
- **Compression:** compressed bodies are decoded on the fly (gzip, deflate, brotli & zstd, all pure Go). Responses are
  passed to the plugin decoded. For hosts that receive secrets, `Accept-Encoding` is limited to those encodings.
- **Lengths:** a replacement can change a body's length, which can't be known without reading it all. Responses to the
  plugin are sent with chunked transfer encoding. For requests, the placeholder of a secret whose value is known up
  front is minted at the same length as the value, so `Content-Length` is unchanged. Otherwise (eg: OIDC secrets, minted
  later) the request is sent upstream chunked.

### Consequences

- Good, because a plugin no longer sees its own secret when a host echoes it.
- Good, because plugins can use secrets in request bodies, not just headers.
- Bad, because the bodies of authenticated hosts cost CPU to scan, & responses lose their compression on the proxy to
  plugin hop (which is local).
- Bad, because a placeholder minted at the secret's length reveals that length.
- Bad, because a host that rejects chunked requests can't be sent a body holding a secret whose value isn't known up
  front.

### Confirmation

A throwaway proof of concept in Go (not kept) showed:

- the streaming output matched whole body replacement for 2,000 random bodies, each read in 5 chunk sizes, with matches
  split across chunk boundaries;
- the 3 base64 alignments of a secret are found wherever it sits in the encoded data;
- 1 GiB of gzipped body, with 1,024 secrets in it, was decoded & scrubbed in about 4 s with a peak heap of 3.3 MiB.

The proxy's tests must cover matches split across chunks, compressed bodies, every encoded form & a large body read in
bounded memory.

## Pros and Cons of the Options

### Leave bodies alone

- Good, because it costs nothing.
- Bad, because plugins see secrets that hosts echo back, & can't put secrets in request bodies.

### Buffering each body

- Good, because it is simpler & lengths are known before sending.
- Bad, because large bodies would exhaust memory.

## More Information

Extends [ADR-0005](0005-plugins-access-secrets-only-through-a-proxy.md). A response in which the proxy scrubbed a secret
is never stored in the shared cache ([ADR-0006](0006-share-one-proxy-across-plugins.md), safeguard 3), so scrubbed
bodies never reach it.

Refined while planning the `add-doup-proxy` OpenSpec change (design D8):

- **URLs:** placeholders are also swapped in request URLs, in the path & query, where each is replaced by the value
  escaped for its part (`url.PathEscape` or `url.QueryEscape`). Placeholders only hold `[A-Za-z0-9_]`, so they are never
  percent-encoded themselves. The host & fragment are never touched.
- **Never over plain HTTP to a public address.** Placeholders in a request's headers or URL are refused there, as anyone
  on the way could read the secret. A body can't be refused before it's read, so its placeholders are left as they are
  instead, & the request is sent with them.
- **Request bodies only swap placeholders as written.** A placeholder's URL & JSON escaped forms are the placeholder
  itself, but its base64 encoding isn't a fixed string: the characters at each end carry bits of the neighbouring bytes,
  & when the value's length differs from the placeholder's, every character after it in the run shifts. Injecting a
  working credential means decoding, replacing & re-encoding the whole base64 run, which is cheap in a short header but
  unbounded in a body. Buffering each run was rejected as it breaks the rule that a body is never held in memory;
  re-encoding runs as a stream, guessing where they start & end, was rejected as a wrong guess silently corrupts bodies
  that hold no secret; & swapping only the encoded "core" was rejected as the edge characters would still corrupt the
  credential. A base64 encoded placeholder in a request body is passed on unchanged, & a plugin needing an encoded
  secret puts it in a header (eg: `Authorization: Basic`).
- **Responses don't share the problem**, as scrubbing only has to destroy the secret, not produce a working one, so
  swapping the core of each base64 alignment is enough there.
