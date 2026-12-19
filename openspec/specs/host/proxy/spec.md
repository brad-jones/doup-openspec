# host/proxy Specification

## Purpose

Defines how the doup host runs the one proxy every plugin shares & admits each plugin to it from config: the plugin's
session, rules & secrets, how its containers are pointed at the proxy, & what happens when a plugin has no network or
the proxy is disabled.

## Requirements

### Requirement: The proxy starts when a plugin first needs it

The host SHALL start the proxy as the runtime's gateway when the first plugin that needs it is loaded, & never when none
does. It SHALL initialize it with the bot config's cache limits, or no cache when the cache is off, & the bot-wide allow
& deny rules.

#### Scenario: Started once

- **WHEN** two plugins with network access are loaded
- **THEN** one proxy is started, initialized with the bot config's cache limits & bot-wide rules

#### Scenario: Not needed

- **WHEN** only plugins with `network: false` are loaded
- **THEN** no proxy is started

### Requirement: The proxy image

The proxy SHALL run the image its first plugin is given, when it is given one: the bot config's proxy image, resolved to
the digest the repo's lock pins, or as is when pinned to a digest. Otherwise it SHALL run the bot config's `proxy.image`
as is when set, else the official proxy image of the running doup version,
`ghcr.io/brad-jones/doup-openspec/proxy:<version>`. There is one proxy, so a later plugin given another image SHALL run
on the running proxy, & a warning is logged. Resolving an image the lock doesn't pin SHALL fail, saying to lock it,
unless unlocked local images are allowed & it is an exact tag the runtime has.

#### Scenario: Default image

- **GIVEN** a host of version `1.2.3`, no `proxy.image` & plugins given no image
- **WHEN** the proxy starts
- **THEN** it runs `ghcr.io/brad-jones/doup-openspec/proxy:1.2.3`

#### Scenario: Configured image

- **WHEN** the proxy starts with `proxy.image: ghcr.io/acme/doup-proxy:9` & plugins given no image
- **THEN** it runs `ghcr.io/acme/doup-proxy:9`

#### Scenario: Locked image

- **GIVEN** `proxy.image: ghcr.io/acme/doup-proxy@^1`, locked to a digest
- **WHEN** a plugin is loaded with the image resolved against that lock
- **THEN** the proxy runs `ghcr.io/acme/doup-proxy@<digest>`

#### Scenario: Image not locked

- **GIVEN** a lock without an entry for the proxy image
- **WHEN** its image is resolved
- **THEN** it fails, saying it isn't locked

#### Scenario: Another image pinned

- **GIVEN** a running proxy, & a plugin given another image
- **WHEN** the plugin is loaded
- **THEN** it uses the running proxy, & a warning names both images

### Requirement: The proxy cache outlives a run

The proxy's response cache SHALL be kept in a cache dir on the machine doup runs on, by default the user's cache dir, so
later runs reuse it.

#### Scenario: Reused

- **GIVEN** a run that cached a response
- **WHEN** a later run's plugin makes the same request
- **THEN** it is answered from the cache

### Requirement: A session per networked plugin

A plugin with network access SHALL be admitted to the proxy in a session of its own, on its sandbox's network, with its
own allow & deny rules. Its responses SHALL be cached unless the plugin or the bot config turns the cache off.

#### Scenario: Plugin rules enforced

- **GIVEN** a plugin with `network: { allow: [registry.npmjs.org] }`
- **WHEN** it requests `https://example.com/`
- **THEN** the proxy refuses it with a denied response giving the reason

#### Scenario: Plugin opts out of the cache

- **GIVEN** a plugin with `network: { cache: false }`
- **WHEN** it makes the same cacheable request twice
- **THEN** both requests go upstream

### Requirement: A session holds only the secrets its plugin references

A plugin's session SHALL hold exactly the bot config secrets that the plugin's config references, & no others.

#### Scenario: Unreferenced secret

- **GIVEN** bot secrets `github_token` & `npm_token`, & a plugin whose config only references `github_token`
- **WHEN** the plugin is admitted
- **THEN** its session holds `github_token` & not `npm_token`

### Requirement: Secret references become placeholders

Every `${secret:NAME}` in a string of a plugin's config, at any depth & any number of times, SHALL be replaced by the
placeholder its session was given for `NAME`, & every `$${secret:` by a literal `${secret:`. A plugin SHALL never be
given a real secret value while the proxy is enabled. Replacing SHALL leave the caller's config unchanged.

#### Scenario: Same config loaded twice

- **GIVEN** a repo config plugin whose `with` references `${secret:github_token}`
- **WHEN** it is loaded twice, concurrently
- **THEN** each load's session holds `github_token`, each container's env var holds its own session's placeholder, & the
  repo config's `with` still holds `${secret:github_token}`

#### Scenario: Placeholder in config

- **GIVEN** a plugin with `with: { auth: "Bearer ${secret:github_token}" }`
- **WHEN** a container of it is started
- **THEN** its env var `AUTH` is `Bearer ` followed by the session's placeholder for `github_token`

#### Scenario: Escaped reference

- **GIVEN** a plugin with `with: { note: "$${secret:x}" }`
- **WHEN** a container of it is started
- **THEN** its env var `NOTE` is `${secret:x}`

#### Scenario: Placeholder swapped on the way out

- **GIVEN** a plugin whose config holds the placeholder of `github_token`, whose hosts include `api.github.com`
- **WHEN** it sends the placeholder in a header to `https://api.github.com/`
- **THEN** the request reaches `api.github.com` with the real secret, & the plugin only ever sees the placeholder

### Requirement: Containers are pointed at the proxy

A container of a plugin with a session SHALL be given the proxy's address in the standard proxy env vars, with nothing
excluded from proxying. It SHALL also be given the proxy's CA certificate at `/etc/doup/ca.pem`, with the standard CA
bundle env vars pointing at it.

#### Scenario: HTTPS through the proxy

- **GIVEN** a started container of a plugin with network access
- **WHEN** the plugin makes an HTTPS request with its language's standard HTTP client
- **THEN** the request goes through the proxy & the proxy's certificate is trusted

### Requirement: Offline plugins have no network

A plugin with `network: false` SHALL get an offline sandbox, no session & no proxy env vars or CA.

#### Scenario: Offline plugin

- **GIVEN** a plugin with `network: false`
- **WHEN** it connects to any address
- **THEN** the connection fails

### Requirement: A disabled proxy gives plugins direct network access

When the bot config disables the proxy, a plugin with network access SHALL get a direct sandbox, with no session & no
proxy env vars or CA. Its secret references SHALL be replaced by the real secret values, & no network rule SHALL be
enforced.

#### Scenario: Direct plugin

- **GIVEN** `proxy.disabled: true` & a plugin with `with: { token: "${secret:github_token}" }`
- **WHEN** a container of it is started & makes a request
- **THEN** its env var `TOKEN` holds the real token, the request goes straight out, & no proxy is started

### Requirement: OIDC secrets need the proxy

When the bot config disables the proxy, a plugin whose config references an OIDC secret SHALL fail to load with an error
naming the plugin & the secret, as only the proxy can mint it.

#### Scenario: OIDC without the proxy

- **GIVEN** `proxy.disabled: true` & an OIDC secret `jfrog`
- **WHEN** a plugin referencing `${secret:jfrog}` is loaded
- **THEN** loading fails with an error naming the plugin & `jfrog`, & nothing is started

### Requirement: The host supplies OIDC ID tokens

The host SHALL answer the proxy's requests for an ID token with one issued for the requested audience. By default it
SHALL get it from GitHub Actions' ID token endpoint. A caller MAY supply its own source instead. When no token can be
had, the request SHALL fail with an error that never holds a token.

#### Scenario: GitHub Actions

- **GIVEN** a run in GitHub Actions with `id-token: write`
- **WHEN** the proxy asks for an ID token for audience `sts.amazonaws.com`
- **THEN** the host answers with a token GitHub Actions issued for that audience

#### Scenario: No source

- **GIVEN** a run outside GitHub Actions & no token source supplied
- **WHEN** the proxy asks for an ID token
- **THEN** the request fails saying no ID token source is available

### Requirement: A stopped proxy fails its plugins

When the proxy exits, plugins that need it SHALL fail to load with a "proxy" error holding the proxy's exit code & the
tail of its standard error.

#### Scenario: Proxy gone

- **GIVEN** a running proxy that exits
- **WHEN** another plugin with network access is loaded
- **THEN** loading fails with a "proxy" error
