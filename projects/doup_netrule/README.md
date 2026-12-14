# doup_netrule

The grammar of a doup network rule: how a destination is written in a bot or plugin `network.allow`, a `network.deny` or
a secret's `hosts`. Config (`doup_config`) & later the proxy both import it, so they agree on what a rule is without
importing each other ([ADR-0018](../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)).

It parses rules & matches destinations against them. It uses the standard library only & imports no other doup module.

```go
import doupnetrule "github.com/brad-jones/doup-openspec/projects/doup_netrule"

rule, err := doupnetrule.ParseRule("*.Example.com:8443")
if err != nil {
	var ruleErr *doupnetrule.RuleError // names the rule & why it is invalid
	return err
}
fmt.Println(rule, rule.IsWildcard(), rule.Host(), rule.Port()) // *.example.com:8443 true example.com 8443

dest := doupnetrule.Destination{Host: "api.Example.com", Port: 8443, IP: netip.MustParseAddr("93.184.216.34")}
fmt.Println(rule.Matches(dest)) // true
```

## Grammar

| Rule              | Meaning                                                      |
| ----------------- | ------------------------------------------------------------ |
| `example.com`     | exactly that host                                            |
| `*.example.com`   | any subdomain of the host, but not the host itself           |
| `1.2.3.4`, `::1`  | exactly that IP address                                      |
| `10.0.0.0/8`      | any address in that CIDR range (also `fd00::/8`)             |
| `example.com:443` | a host, wildcard or IPv4 rule limited to a port (1-65535)    |
| `[::1]:8080`      | an IPv6 address limited to a port, which must be in brackets |

- A wildcard is only valid as the whole first label, so `foo.*.example.com` & `*example.com` are errors.
- A CIDR range takes no port.
- Rules are case insensitive & a trailing dot on a host is ignored, so `Example.COM.` & `example.com` parse to equal
  `Rule` values.
- Anything else fails with a `RuleError` that names the rule & says why. Rules are never secret, so naming them is safe.

## Matching

`Rule.Matches(Destination)` reports whether a rule matches where a request is going: the host it is addressed to, its
port & the IP address it is sent to (the zero `netip.Addr` until resolved).

- A host rule matches the host, ignoring case & a trailing dot. It never looks at the IP address.
- A wildcard rule matches any subdomain of its host, at any depth, but not the host itself.
- An IP or CIDR rule matches the IP address, or the host when the host is an IP address (with or without brackets).
- A rule with a port only matches that port. The caller gives the request's port, eg: 443 when `https` has none.
- IPv4-mapped IPv6 addresses (`::ffff:10.0.0.1`) match as the IPv4 address they map, both as a destination & in a rule.

Which destinations are allowed, eg: refusing non-public addresses, is the proxy's policy, not part of the grammar.

## Public API

| Name                              | Description                                                                               |
| --------------------------------- | ----------------------------------------------------------------------------------------- |
| `ParseRule(string) (Rule, error)` | Parses & normalizes one rule.                                                             |
| `Rule`                            | Comparable. `IsHost`, `IsWildcard`, `IsCIDR`, `IsIP`, `Host`, `Prefix`, `Port`, `String`. |
| `Rule.Matches(Destination) bool`  | Whether the rule matches a destination, see [Matching](#matching).                        |
| `Destination{Host, Port, IP}`     | Where a request is going: host, port & the `netip.Addr` it is sent to.                    |
| `RuleError{Rule, Reason}`         | Why a rule is invalid.                                                                    |

## Testing

`task test:unit` runs the table tests in `src/rule_test.go` & `src/match_test.go`. There are no integration tests as
nothing touches the outside world.
