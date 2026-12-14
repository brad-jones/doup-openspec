# network-rules Specification

## Purpose

Defines the network rule grammar: how a destination is written in an allow list, a deny list or a secret's `hosts`.
Config, the proxy & anything else that reads rules then agree on what a rule is.

## Requirements

### Requirement: Host rules

A rule SHALL be able to name a host exactly (`example.com`) or any subdomain of a host (`*.example.com`). A wildcard
rule SHALL NOT include the host itself, & a wildcard SHALL only appear as the whole first label.

#### Scenario: Exact host

- **WHEN** the rule is `example.com`
- **THEN** it parses as a host rule for `example.com`

#### Scenario: Wildcard subdomain

- **WHEN** the rule is `*.example.com`
- **THEN** it parses as a wildcard rule for subdomains of `example.com`

#### Scenario: Misplaced wildcard

- **WHEN** the rule is `foo.*.example.com` or `*example.com`
- **THEN** parsing fails

### Requirement: IP & CIDR rules

A rule SHALL be able to name an IPv4 or IPv6 address (`1.2.3.4`, `::1`) or a CIDR range (`10.0.0.0/8`, `fd00::/8`).

#### Scenario: CIDR range

- **WHEN** the rule is `10.0.0.0/8`
- **THEN** it parses as a CIDR rule

#### Scenario: Bad prefix length

- **WHEN** the rule is `10.0.0.0/33`
- **THEN** parsing fails

### Requirement: Port rules

A host, wildcard or IPv4 rule SHALL accept an optional `:<port>` (1-65535). An IPv6 address with a port SHALL be written
in brackets (`[::1]:8080`). A CIDR range SHALL NOT take a port.

#### Scenario: Host with port

- **WHEN** the rule is `example.com:8443`
- **THEN** it parses as a host rule for `example.com`, on port 8443 only

#### Scenario: IPv6 with port

- **WHEN** the rule is `[::1]:8080`
- **THEN** it parses as an IP rule for `::1`, on port 8080 only

#### Scenario: Port out of range

- **WHEN** the rule is `example.com:70000`
- **THEN** parsing fails

### Requirement: Rules are normalized

Rules SHALL be case insensitive, & a trailing dot on a host SHALL be ignored.

#### Scenario: Case & trailing dot

- **WHEN** the rules are `Example.COM.` & `example.com`
- **THEN** both parse to the same rule

### Requirement: Invalid rules are reported

Anything that is not a valid rule SHALL fail with an error that names the rule & says why it is invalid. Rules are never
secret, so naming them is safe.

#### Scenario: Garbage rule

- **WHEN** the rule is `exa mple.com`
- **THEN** parsing fails with an error naming `exa mple.com` & the reason

### Requirement: Matching a destination

A rule SHALL match a destination, given as the host a request is addressed to, its port & the IP address it is sent to.
A host rule SHALL match the host, a wildcard rule any subdomain of its host, & an IP or CIDR rule the IP address, or the
host when the host is an IP address. A rule with a port SHALL only match that port.

#### Scenario: Exact host

- **WHEN** `example.com` is matched against host `Example.com.` on port 443
- **THEN** it matches

#### Scenario: Wildcard excludes its own host

- **WHEN** `*.example.com` is matched against hosts `a.b.example.com` & `example.com`
- **THEN** it matches the first & not the second

#### Scenario: Port

- **WHEN** `example.com:8443` is matched against host `example.com` on ports 8443 & 443
- **THEN** it matches the first & not the second

#### Scenario: CIDR against the address sent to

- **WHEN** `10.0.0.0/8` is matched against host `git.corp.example.com` sent to `10.1.2.3`
- **THEN** it matches

#### Scenario: Host rule ignores the address

- **WHEN** `example.com` is matched against host `other.example.org` sent to an address `example.com` resolves to
- **THEN** it doesn't match

### Requirement: Mapped IPv6 addresses match as IPv4

An IPv4-mapped IPv6 address, eg: `::ffff:10.0.0.1`, SHALL be matched as the IPv4 address it maps, both as a destination
& in a rule.

#### Scenario: Mapped destination

- **WHEN** `10.0.0.0/8` is matched against a destination sent to `::ffff:10.0.0.1`
- **THEN** it matches
