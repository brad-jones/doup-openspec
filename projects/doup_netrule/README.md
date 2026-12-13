# doup_netrule

The grammar of a doup network rule: how a destination is written in a bot or plugin `network.allow`, a `network.deny` or
a secret's `hosts`. Config (`doup_config`) & later the proxy both import it, so they agree on what a rule is without
importing each other ([ADR-0018](../../docs/decisions/0018-keep-config-and-proxy-uncoupled.md)).

It only parses rules, for now. Matching a request against a rule is added with the proxy. It uses the standard library
only & imports no other doup module.

```go
import doupnetrule "github.com/brad-jones/doup-openspec/projects/doup_netrule"

rule, err := doupnetrule.ParseRule("*.Example.com:8443")
if err != nil {
	var ruleErr *doupnetrule.RuleError // names the rule & why it is invalid
	return err
}
fmt.Println(rule, rule.IsWildcard(), rule.Host(), rule.Port()) // *.example.com:8443 true example.com 8443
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

## Public API

| Name                              | Description                                                                               |
| --------------------------------- | ----------------------------------------------------------------------------------------- |
| `ParseRule(string) (Rule, error)` | Parses & normalizes one rule.                                                             |
| `Rule`                            | Comparable. `IsHost`, `IsWildcard`, `IsCIDR`, `IsIP`, `Host`, `Prefix`, `Port`, `String`. |
| `RuleError{Rule, Reason}`         | Why a rule is invalid.                                                                    |

## Testing

`task test:unit` runs the table tests in `src/rule_test.go`. There are no integration tests as nothing touches the
outside world.
