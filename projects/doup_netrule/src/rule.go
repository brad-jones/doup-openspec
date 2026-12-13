package src

import (
	"net/netip"
	"strconv"
	"strings"
)

// Rule is one entry of an allow or deny list, or of the hosts of a secret. It is one of:
//
//   - `example.com`: exactly that host.
//   - `*.example.com`: any subdomain of example.com, but not example.com itself.
//   - `1.2.3.4`, `::1`: exactly that IP address.
//   - `10.0.0.0/8`, `fd00::/8`: any IP address in that range.
//
// A host or a single IP address may also be limited to one port, eg: `example.com:8443`, `1.2.3.4:80` or
// `[::1]:8080`.
//
// A Rule is normalized, so two rules that differ only in case or a trailing dot are equal & comparable with ==.
type Rule struct {
	host     string
	wildcard bool
	prefix   netip.Prefix
	cidr     bool
	port     uint16
}

// RuleError is why a rule could not be parsed. It holds the rule as written, which is never a secret.
type RuleError struct {
	Rule   string
	Reason string
}

func (e *RuleError) Error() string {
	return e.Rule + ": " + e.Reason
}

// ParseRule parses an entry of an allow or deny list, see Rule for the forms it takes.
func ParseRule(entry string) (Rule, error) {
	fail := func(reason string) (Rule, error) {
		return Rule{}, &RuleError{Rule: entry, Reason: reason}
	}
	text := strings.ToLower(strings.TrimSpace(entry))
	if text == "" {
		return fail("must not be empty")
	}

	if rest, ok := strings.CutPrefix(text, "["); ok {
		ip, after, ok := strings.Cut(rest, "]")
		if !ok {
			return fail("is missing its closing `]`")
		}
		addr, ok := parseAddr(ip)
		if !ok || !addr.Is6() {
			return fail("is not an IPv6 address")
		}
		var port uint16
		if after != "" {
			p, ok := strings.CutPrefix(after, ":")
			if port, ok = parsePort(p, ok); !ok {
				return fail("does not have a valid port")
			}
		}
		return Rule{prefix: singlePrefix(addr), port: port}, nil
	}

	if ip, length, ok := strings.Cut(text, "/"); ok {
		addr, ok := parseAddr(ip)
		if !ok {
			return fail("is not a CIDR range, the address is not an IP address")
		}
		bits, err := strconv.ParseUint(length, 10, 8)
		if !isDigits(length) || err != nil || int(bits) > addr.BitLen() {
			return fail("is not a CIDR range, the prefix length is invalid")
		}
		return Rule{prefix: newPrefix(addr, int(bits)), cidr: true}, nil
	}

	if addr, ok := parseAddr(text); ok {
		return Rule{prefix: singlePrefix(addr)}, nil
	}

	host := text
	var port uint16
	if i := strings.LastIndexByte(text, ':'); i >= 0 {
		var ok bool
		host = text[:i]
		if port, ok = parsePort(text[i+1:], true); !ok {
			return fail("does not have a valid port")
		}
	}
	if addr, ok := parseAddr(host); ok {
		if addr.Is6() {
			return fail("an IPv6 address with a port must be written as `[address]:port`")
		}
		return Rule{prefix: singlePrefix(addr), port: port}, nil
	}
	host, wildcard := strings.CutPrefix(host, "*.")
	host = strings.TrimSuffix(host, ".")
	if !isHost(host) {
		return fail("is not a host, IP address or CIDR range")
	}
	return Rule{host: host, wildcard: wildcard, port: port}, nil
}

// IsHost reports whether it is a host rule (including a wildcard one), rather than an IP address or CIDR range.
func (r Rule) IsHost() bool {
	return r.host != ""
}

// IsWildcard reports whether it is a host rule with a wildcard, eg: `*.example.com`.
func (r Rule) IsWildcard() bool {
	return r.wildcard
}

// IsCIDR reports whether it is a CIDR range, rather than a host or a single IP address.
func (r Rule) IsCIDR() bool {
	return r.cidr
}

// IsIP reports whether it is a single IP address.
func (r Rule) IsIP() bool {
	return r.host == "" && !r.cidr
}

// Host is the host of a host rule without its `*.`, empty for any other rule.
func (r Rule) Host() string {
	return r.host
}

// Prefix is the range of a CIDR rule, or the single address of an IP rule as a full length prefix. It is the zero
// netip.Prefix for a host rule.
func (r Rule) Prefix() netip.Prefix {
	return r.prefix
}

// Port is the one port the rule is limited to, 0 for any port.
func (r Rule) Port() uint16 {
	return r.port
}

// String returns the normalized rule.
func (r Rule) String() string {
	var text string
	switch {
	case r.host != "":
		text = r.host
		if r.wildcard {
			text = "*." + text
		}
	case r.cidr:
		return r.prefix.String()
	case r.prefix.Addr().Is6() && r.port != 0:
		text = "[" + r.prefix.Addr().String() + "]"
	default:
		text = r.prefix.Addr().String()
	}
	if r.port != 0 {
		text += ":" + strconv.Itoa(int(r.port))
	}
	return text
}

// newPrefix masks addr to bits. An IPv4-mapped range (`::ffff:a.b.c.d/96+`) is the IPv4 range it maps, as addresses
// are compared unmapped.
func newPrefix(addr netip.Addr, bits int) netip.Prefix {
	if addr.Is4In6() && bits >= 96 {
		return netip.PrefixFrom(addr.Unmap(), bits-96).Masked()
	}
	return netip.PrefixFrom(addr, bits).Masked()
}

func singlePrefix(addr netip.Addr) netip.Prefix {
	addr = addr.Unmap()
	return netip.PrefixFrom(addr, addr.BitLen())
}

// parseAddr parses an IP address without a zone, as a rule never has one.
func parseAddr(text string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(text)
	return addr, err == nil && addr.Zone() == ""
}

func parsePort(text string, ok bool) (uint16, bool) {
	if !ok || !isDigits(text) {
		return 0, false
	}
	port, err := strconv.ParseUint(text, 10, 16)
	return uint16(port), err == nil && port != 0
}

func isDigits(text string) bool {
	if text == "" {
		return false
	}
	for _, b := range []byte(text) {
		if b < '0' || b > '9' {
			return false
		}
	}
	return true
}

// isHost reports whether host is a dot separated list of labels of `[a-z0-9_-]`, none starting or ending with `-`.
func isHost(host string) bool {
	if host == "" {
		return false
	}
	for label := range strings.SplitSeq(host, ".") {
		if len(label) < 1 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, b := range []byte(label) {
			if (b < 'a' || b > 'z') && (b < '0' || b > '9') && b != '_' && b != '-' {
				return false
			}
		}
	}
	return true
}
