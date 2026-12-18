---
status: accepted
date: 2026-12-18
decision-makers: Brad Jones
tags:
  - architecture
  - plugins
  - proxy
---

# Respect origin cache policy by default

## Context and Problem Statement

doup's plugins send HTTP requests through a shared proxy with a persistent response cache
([ADR-0006](0006-share-one-proxy-across-plugins.md)). The Go ecosystem and GitHub platform plugins have been adding
`Cache-Control: no-cache` to reads, forcing the proxy to check with the origin even when a response is still fresh. How
should doup choose between an origin's caching policy and additional cache directives of its own?

## Considered Options

- Respect origin cache policy by default, adding cache directives only for a good reason
- Force revalidation of plugin reads regardless of the origin's freshness policy

## Decision Outcome

We chose to respect origin cache policy by default. Assume origin authors know the appropriate caching policy for their
responses, and let doup_proxy honor it. doup's clients must not add cache-control headers or otherwise override that
policy without a specific, justified reason. Existing request directives still have to be honored by the proxy.

A conditional GitHub request returning `304` may avoid the primary rate limit, but it still requires a network round
trip and does not by itself justify forcing revalidation of an otherwise fresh response. Cached data may consequently
remain in use until the origin's freshness policy requires revalidation or a new fetch.

[ADR-0026](0026-talk-to-github-through-its-rest-api-with-go-github.md)'s choice of the GitHub REST API and go-github
remains in effect, but its assumption that every read forces revalidation no longer holds.
