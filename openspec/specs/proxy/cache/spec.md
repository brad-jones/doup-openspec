# proxy/cache Specification

## Purpose

Defines the proxy's shared HTTP response cache: what it stores & serves, how it stays correct, & how it never lets a
response obtained with a secret reach a plugin that doesn't hold the same secret.

## Requirements

### Requirement: Shareable GET responses are cached

With the cache on, the proxy SHALL store a `200` response to a `GET` when a shared cache may store it, & SHALL answer
later matching requests from any session from the cache while the response is fresh.

#### Scenario: Second request is a hit

- **GIVEN** a response to `GET https://registry.npmjs.org/left-pad` with `Cache-Control: max-age=300`
- **WHEN** another session sends the same request within 300 seconds
- **THEN** it is answered from the cache & reported with cache `hit`

#### Scenario: Not cacheable

- **WHEN** a response has `Cache-Control: no-store`
- **THEN** it is not stored

### Requirement: Authenticated responses are cached per credential

A response to a request carrying placeholders SHALL be stored under the identity of the secrets they stand for, & SHALL
only answer requests carrying the same secrets, from any session or run. A request carrying no secret, or others, SHALL
never be answered with it. An OIDC secret's identity SHALL be its credential, so it outlives each minted token.

#### Scenario: Same token, another session

- **GIVEN** session `b` fetched `GET https://api.github.com/repos/o/r` with its `github_token`, & the response is fresh
- **WHEN** session `c`, which holds the same `github_token`, sends the same request with its own placeholder
- **THEN** it is answered from the cache & reported with cache `hit`

#### Scenario: Without the token

- **GIVEN** session `b` sends a request carrying its secret, & the response has `Cache-Control: public, max-age=300`
- **WHEN** session `a` sends the same request without a secret
- **THEN** `a`'s request is sent upstream & reported with cache `miss`

#### Scenario: Different token

- **GIVEN** a fresh cached response to a request carrying secret value `V1`
- **WHEN** another session sends the same request carrying secret value `V2`
- **THEN** it is sent upstream & reported with cache `miss`

#### Scenario: Vary on Authorization

- **GIVEN** a cached response with `Vary: Authorization`, stored for a request with `Authorization: Bearer P1`
- **WHEN** another session sends the same request with `Authorization: Bearer P2`, P2 standing for the same secret
- **THEN** it is answered from that response

#### Scenario: Re-minted OIDC token

- **GIVEN** a fresh cached response to a request carrying an OIDC secret
- **WHEN** its token is minted again & the request is repeated
- **THEN** it is answered from the cache

### Requirement: Private responses are cached per credential

A response for a request carrying placeholders SHALL be stored when only a private cache may store it, eg: with
`Cache-Control: private`, as it is only ever served to the same secrets. `no-store` SHALL still never be stored.

#### Scenario: GitHub API

- **GIVEN** a response to a request carrying `github_token`, with `Cache-Control: private, max-age=60` & `ETag: "v1"`
- **WHEN** the request is repeated with the same secret 30 seconds later, & again 90 seconds later when the destination
  answers `304` to `If-None-Match: "v1"`
- **THEN** the first repeat is reported with cache `hit` & the second with cache `revalidated`

### Requirement: Responses that echo a secret are never stored

A response in which the proxy replaced a secret's value, in a header or the body, SHALL NOT be stored.

#### Scenario: Echoed token

- **WHEN** a cacheable response to a request carrying secret `V` holds `V`
- **THEN** the plugin receives it scrubbed, & the response is not stored

### Requirement: The cache never holds a secret

Neither a secret's value nor any placeholder SHALL be written to the cache. A secret's identity SHALL be derived so that
its value can't be recovered from the cache, even when the value is short.

#### Scenario: Cache contents

- **WHEN** a response to `GET https://api.example.com/x?token=P` (P standing for `V`) is stored
- **THEN** no file in the cache directory holds `V` or `P`

### Requirement: Requests with a body bypass the cache

A request with a body SHALL never be answered from the cache, & its response SHALL never be stored, as its body isn't
read before the cache is checked.

#### Scenario: GET with a body

- **WHEN** a plugin sends a `GET` with a body
- **THEN** it is sent upstream & reported with cache `bypass`

### Requirement: Mixed credentials bypass the cache

A request carrying a placeholder together with an `Authorization` or `Cookie` header holding none SHALL never be
answered from the cache, & its response SHALL never be stored, as the response depends on a credential the proxy doesn't
know.

#### Scenario: Secret & own cookie

- **WHEN** a plugin sends `GET https://api.example.com/x?token=P` with `Cookie: session=abc`
- **THEN** it is sent upstream & reported with cache `bypass`

### Requirement: Other credentials follow shared cache rules

A response to a request with an `Authorization` header that isn't a placeholder SHALL only be stored when the response
explicitly allows a shared cache to, eg: with `public`. A response that sets a cookie SHALL only be stored when
explicitly cacheable, & the cookie SHALL never be replayed from the cache. `Vary: *` SHALL never be stored.

#### Scenario: Plugin's own credentials

- **WHEN** a request has `Authorization: Bearer abc`, not a placeholder, & the response has `Cache-Control: max-age=60`
- **THEN** the response is not stored

### Requirement: Responses vary as declared

A cached response SHALL only answer requests whose headers named in its `Vary` match those of the request that stored
it.

#### Scenario: Different Accept

- **GIVEN** a cached response with `Vary: Accept`, stored for `Accept: application/json`
- **WHEN** a request for the same URL has `Accept: text/html`
- **THEN** it is not answered from that response

### Requirement: Stale responses are revalidated

A stale cached response with a validator SHALL be revalidated with `If-None-Match` or `If-Modified-Since`. A `304` SHALL
answer the plugin with the cached response. When the answer can't be used, the proxy SHALL forget the cached response &
send the plugin's own request, so a plugin never gets a `304` it didn't ask for.

#### Scenario: Not modified

- **GIVEN** a stale cached response with `ETag: "v1"`
- **WHEN** the request is repeated & the destination answers `304` to `If-None-Match: "v1"`
- **THEN** the plugin gets the cached `200` & the request is reported with cache `revalidated`

### Requirement: Request directives are honored

The proxy SHALL honor a request's `Cache-Control` `no-cache`, `no-store`, `max-age`, `min-fresh` & `max-stale`, &
`Pragma: no-cache`.

#### Scenario: no-cache

- **GIVEN** a fresh cached response
- **WHEN** a plugin repeats the request with `Cache-Control: no-cache`
- **THEN** the response is revalidated before it is used

### Requirement: Sessions can opt out

A session opened with caching off SHALL never be answered from the cache nor have its responses stored. With the cache
off at `initialize`, no session SHALL use it.

#### Scenario: Session without cache

- **GIVEN** a fresh cached response for a URL
- **WHEN** a session opened with caching off requests that URL
- **THEN** the request is sent upstream & reported with cache `bypass`

### Requirement: Only complete responses are stored

A response SHALL only be stored once the plugin has read all of its body, & SHALL be abandoned when the body is cut
short.

#### Scenario: Plugin hangs up

- **WHEN** a plugin closes its connection halfway through a cacheable response's body
- **THEN** the response is not stored

### Requirement: The cache is bounded

A response larger than the cache's maximum entry size SHALL NOT be stored. When the cache holds more than its maximum
size, the least recently used responses SHALL be evicted until it doesn't.

#### Scenario: Entry too large

- **GIVEN** a cache with a 1 MiB maximum entry size
- **WHEN** a cacheable 2 MiB response is fetched
- **THEN** it is not stored

#### Scenario: Eviction

- **GIVEN** a full cache
- **WHEN** a new response is stored
- **THEN** the least recently used responses are evicted until the cache is within its maximum size

### Requirement: The cache persists & can be shared

The cache SHALL be kept in a directory, so it survives between runs, & SHALL stay consistent when several proxies use
the same directory at once. A response being read SHALL never be changed by another proxy replacing it.

#### Scenario: Between runs

- **GIVEN** a proxy that stored a response & then stopped
- **WHEN** a new proxy is started on the same cache directory & the request is repeated while fresh
- **THEN** it is answered from the cache

#### Scenario: Two proxies

- **WHEN** two proxies on the same cache directory store & read the same URL at once
- **THEN** each plugin receives a complete, uncorrupted response

### Requirement: The cache can be read & cleared on disk

A cache directory's responses SHALL be countable & sizeable, & removable, without a running proxy. Reading SHALL NOT
create, change or remove anything, & a directory that doesn't exist SHALL read as 0 responses of 0 bytes. Clearing SHALL
remove every response & create nothing when the directory doesn't exist. A running proxy SHALL keep working when its
cache is cleared under it, & a response it stores after the clear SHALL still answer the same secrets from a later proxy
on the same directory.

#### Scenario: Read without a proxy

- **GIVEN** a cache directory a stopped proxy stored two responses in, of 1000 & 3000 bytes
- **WHEN** it is read
- **THEN** it holds 2 responses of 4000 bytes, & no file in the directory was created, changed or removed

#### Scenario: Read a missing directory

- **WHEN** a cache directory that doesn't exist is read
- **THEN** it holds 0 responses of 0 bytes, & the directory still doesn't exist

#### Scenario: Clear without a proxy

- **GIVEN** a cache directory holding responses
- **WHEN** it is cleared
- **THEN** reading it gives 0 responses

#### Scenario: Same secret after a clear

- **GIVEN** a running proxy whose cache directory was cleared, & which then stored a response to a request carrying
  secret `V`
- **WHEN** a later proxy on the same directory sends that request carrying `V` while the response is fresh
- **THEN** it is answered from the cache

#### Scenario: Clear a missing directory

- **WHEN** a cache directory that doesn't exist is cleared
- **THEN** it succeeds & the directory still doesn't exist

#### Scenario: Unreadable directory

- **GIVEN** a cache directory whose responses can't be listed, eg: for lack of permission
- **WHEN** it is read
- **THEN** it fails saying why

#### Scenario: Can't remove

- **GIVEN** a cache directory holding a response file that can't be removed
- **WHEN** it is cleared
- **THEN** it fails naming the file & why

#### Scenario: Cleared under a running proxy

- **GIVEN** a running proxy whose cache holds a fresh response to `GET https://registry.npmjs.org/left-pad`
- **WHEN** its cache directory is cleared & the request is repeated twice
- **THEN** the first repeat is sent upstream & reported with cache `miss`, & the second is answered from the cache &
  reported with cache `hit`
