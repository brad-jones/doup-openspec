package src

import (
	"net/netip"
	"strings"
)

// Destination is where a request is going: the host it is addressed to, its port, & once resolved, the IP address it
// is sent to. IP is the zero netip.Addr until the host is resolved.
type Destination struct {
	Host string
	Port uint16
	IP   netip.Addr
}

// Matches reports whether the rule matches dest. A host rule matches the host, a wildcard rule any subdomain of its
// host, & an IP or CIDR rule the IP address, or the host when the host is an IP address. A rule with a port only
// matches that port. IPv4-mapped IPv6 addresses match as the IPv4 address they map.
func (r Rule) Matches(dest Destination) bool {
	if r.port != 0 && r.port != dest.Port {
		return false
	}
	host := normalizeHost(dest.Host)
	if r.host != "" {
		if !r.wildcard {
			return host == r.host
		}
		sub, ok := strings.CutSuffix(host, "."+r.host)
		return ok && sub != ""
	}
	if addr, ok := parseAddr(host); ok && prefixContains(r.prefix, addr) {
		return true
	}
	return dest.IP.IsValid() && prefixContains(r.prefix, dest.IP)
}

// normalizeHost lower cases host & drops IPv6 brackets & a trailing dot.
func normalizeHost(host string) string {
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.ToLower(strings.TrimSuffix(host, "."))
}

func prefixContains(prefix netip.Prefix, ip netip.Addr) bool {
	return prefix.IsValid() && prefix.Contains(ip.WithZone("").Unmap())
}
