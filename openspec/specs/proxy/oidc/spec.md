# proxy/oidc Specification

## Purpose

Defines how the proxy mints short lived secrets by OIDC token exchange, so a bot can reach registries without any long
lived secret, & how it gets the ID tokens those exchanges need from the host.

## Requirements

### Requirement: OIDC secrets are minted on first use

A secret given as an OIDC credential SHALL get a placeholder like any other secret. Its value SHALL be minted by token
exchange the first time a request carrying its placeholder is sent to one of its hosts, & then used like any other
secret's value, in requests & when scrubbing responses.

#### Scenario: First use

- **GIVEN** a session with an OIDC secret for `my-domain-123456789012.d.codeartifact.us-east-1.amazonaws.com`
- **WHEN** the plugin sends its first request carrying the placeholder to that host
- **THEN** the proxy mints a token & sends the request with it in place of the placeholder

#### Scenario: Never used

- **WHEN** a session with an OIDC secret is opened & closed without the placeholder ever being sent
- **THEN** no token is minted

### Requirement: Supported providers

The proxy SHALL mint tokens for these providers:

- `azure`: Azure DevOps, through Microsoft Entra ID;
- `jfrog`: JFrog Artifactory;
- `aws`: AWS CodeArtifact, through STS;
- `cloudsmith`: Cloudsmith;
- `gcp`: Google Cloud workload identity federation, optionally impersonating a service account.

#### Scenario: Azure exchange

- **GIVEN** an `azure` secret with a tenant & client ID
- **WHEN** its token is minted
- **THEN** the proxy exchanges an ID token for an access token with that tenant's Entra ID token endpoint

### Requirement: ID tokens come from the host

To mint a token, the proxy SHALL ask the host for an ID token with `host.idToken`, giving the session ID & the audience.
The audience SHALL be the credential's own, or else the provider's default: `api://AzureADTokenExchange` for `azure`,
`sts.amazonaws.com` for `aws`, & `//iam.googleapis.com/<workload identity provider>` for `gcp`.

#### Scenario: Default AWS audience

- **WHEN** an `aws` secret without an audience is minted
- **THEN** the proxy calls `host.idToken` with the session's ID & audience `sts.amazonaws.com`

### Requirement: Tokens are reused until they near expiry

A minted token SHALL be reused until it is within 5 minutes of expiring, or 4 minutes for a `gcp` token used without
impersonation, & then minted again. Requests that need a token while one is being minted SHALL wait for it, rather than
minting their own.

#### Scenario: Concurrent first requests

- **WHEN** a plugin sends 10 requests needing the same OIDC secret at once
- **THEN** the proxy mints exactly one token & sends all 10 with it

#### Scenario: Near expiry

- **GIVEN** a minted token that expires in 4 minutes
- **WHEN** another request needs the secret
- **THEN** the proxy mints a new token first

### Requirement: Failed exchanges fail the request

When a token can't be minted, eg: the host has no ID token or the exchange is refused, the request needing it SHALL be
answered with `502`, & reported with decision `error` & a reason that never holds an ID token or access token.

#### Scenario: No ID token

- **WHEN** `host.idToken` fails for a request needing an OIDC secret
- **THEN** the plugin gets `502` & the report's reason says no ID token was available

### Requirement: Exchanges are the proxy's own requests

The proxy's requests to mint tokens SHALL NOT be subject to a session's network rules, nor be reported as the plugin's
requests, but SHALL never be sent to any of the proxy's own addresses.

#### Scenario: Exchange with a restricted plugin

- **GIVEN** a session that allows only its CodeArtifact host
- **WHEN** its `aws` secret is minted
- **THEN** the proxy reaches `sts.amazonaws.com`, & the host gets no report for that exchange
