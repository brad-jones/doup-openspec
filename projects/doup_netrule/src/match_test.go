package src

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestMatches(t *testing.T) {
	resolvedExampleCom := "93.184.216.34"
	for _, tc := range []struct {
		name  string
		rule  string
		host  string
		port  uint16
		ip    string
		match bool
	}{
		// Scenario: Exact host
		{"exact host, case & trailing dot", "example.com", "Example.com.", 443, "", true},
		{"exact host, other host", "example.com", "www.example.com", 443, "", false},
		// Scenario: Wildcard excludes its own host
		{"wildcard, nested subdomain", "*.example.com", "a.b.example.com", 443, "", true},
		{"wildcard, own host", "*.example.com", "example.com", 443, "", false},
		{"wildcard, lookalike", "*.example.com", "badexample.com", 443, "", false},
		{"wildcard, case & trailing dot", "*.example.com", "A.Example.COM.", 443, "", true},
		// Scenario: Port
		{"port, same", "example.com:8443", "example.com", 8443, "", true},
		{"port, other", "example.com:8443", "example.com", 443, "", false},
		{"wildcard port", "*.example.com:8443", "a.example.com", 443, "", false},
		{"ip port, same", "1.2.3.4:80", "1.2.3.4", 80, "", true},
		{"ip port, other", "1.2.3.4:80", "1.2.3.4", 81, "", false},
		// Scenario: CIDR against the address sent to
		{"cidr, sent to", "10.0.0.0/8", "git.corp.example.com", 443, "10.1.2.3", true},
		{"cidr, unresolved host", "10.0.0.0/8", "git.corp.example.com", 443, "", false},
		{"cidr, ip literal host", "10.0.0.0/8", "10.9.9.9", 443, "", true},
		{"cidr, ipv6", "fd00::/8", "x.example", 443, "fd12::1", true},
		{"cidr, ipv6 literal in brackets", "fd00::/8", "[fd12::1]", 443, "", true},
		{"cidr, outside", "10.0.0.0/8", "x.example", 443, "11.0.0.1", false},
		{"ip, sent to", "1.2.3.4", "x.example", 443, "1.2.3.4", true},
		{"ipv4 any doesn't match ipv6", "0.0.0.0/0", "x.example", 443, "::1", false},
		// Scenario: Host rule ignores the address
		{"host rule ignores ip", "example.com", "other.example.org", 443, resolvedExampleCom, false},
		{"host rule ignores ip literal", "example.com", resolvedExampleCom, 443, resolvedExampleCom, false},
		// Scenario: Mapped destination
		{"mapped destination", "10.0.0.0/8", "x.example", 443, "::ffff:10.0.0.1", true},
		{"mapped literal host", "10.0.0.0/8", "[::ffff:10.0.0.1]", 443, "", true},
		{"mapped rule", "::ffff:10.0.0.0/104", "x.example", 443, "10.0.0.1", true},
		{"mapped single address rule", "::ffff:10.0.0.1", "x.example", 443, "10.0.0.1", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dest := Destination{Host: tc.host, Port: tc.port}
			if tc.ip != "" {
				dest.IP = netip.MustParseAddr(tc.ip)
			}
			assert.Equal(t, tc.match, mustParse(t, tc.rule).Matches(dest))
		})
	}
}
