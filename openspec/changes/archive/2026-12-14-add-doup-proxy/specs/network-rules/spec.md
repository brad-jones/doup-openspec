# Spec Delta

## ADDED Requirements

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
