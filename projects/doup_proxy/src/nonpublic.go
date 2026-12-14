package src

import "net/netip"

var nonPublic = func() []netip.Prefix {
	ranges := []string{
		"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
		"192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24",
		"224.0.0.0/4", "240.0.0.0/4", "::/128", "::1/128", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64",
		"2001:db8::/32", "fc00::/7", "fe80::/10", "ff00::/8",
	}
	prefixes := make([]netip.Prefix, len(ranges))
	for i, cidr := range ranges {
		prefixes[i] = netip.MustParsePrefix(cidr)
	}
	return prefixes
}()

// IsNonPublicIP reports whether ip is loopback, private, link-local (eg: cloud metadata), reserved or otherwise not
// on the internet. IPv4-mapped IPv6 addresses are judged as the IPv4 address they map.
func IsNonPublicIP(ip netip.Addr) bool {
	ip = ip.WithZone("").Unmap()
	for _, prefix := range nonPublic {
		if prefix.Contains(ip) {
			return true
		}
	}
	return false
}
