package src

import (
	"net/netip"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustParse(t *testing.T, entry string) Rule {
	t.Helper()
	rule, err := ParseRule(entry)
	require.NoError(t, err, entry)
	return rule
}

func TestHostRules(t *testing.T) {
	exact := mustParse(t, "example.com")
	assert.True(t, exact.IsHost())
	assert.False(t, exact.IsWildcard())
	assert.Equal(t, "example.com", exact.Host())
	assert.Zero(t, exact.Port())

	wildcard := mustParse(t, "*.example.com")
	assert.True(t, wildcard.IsHost())
	assert.True(t, wildcard.IsWildcard())
	assert.Equal(t, "example.com", wildcard.Host())
	assert.NotEqual(t, exact, wildcard)
}

func TestMisplacedWildcardsAreRejected(t *testing.T) {
	for _, rule := range []string{"foo.*.example.com", "*example.com", "*.", "*"} {
		_, err := ParseRule(rule)
		assert.Error(t, err, rule)
	}
}

func TestIPAndCIDRRules(t *testing.T) {
	cidr := mustParse(t, "10.0.0.0/8")
	assert.True(t, cidr.IsCIDR())
	assert.False(t, cidr.IsHost())
	assert.Equal(t, netip.MustParsePrefix("10.0.0.0/8"), cidr.Prefix())

	assert.Equal(t, netip.MustParsePrefix("fd00::/8"), mustParse(t, "fd00::/8").Prefix())

	for _, ip := range []string{"1.2.3.4", "::1"} {
		rule := mustParse(t, ip)
		assert.True(t, rule.IsIP(), ip)
		assert.False(t, rule.IsCIDR(), ip)
		assert.Equal(t, netip.MustParseAddr(ip), rule.Prefix().Addr())
	}
}

func TestBadPrefixLengthsAreRejected(t *testing.T) {
	for _, rule := range []string{"10.0.0.0/33", "fd00::/129", "10.0.0.0/x", "nope/8", "10.0.0.0/"} {
		_, err := ParseRule(rule)
		assert.Error(t, err, rule)
	}
}

func TestPortRules(t *testing.T) {
	host := mustParse(t, "example.com:8443")
	assert.Equal(t, "example.com", host.Host())
	assert.Equal(t, uint16(8443), host.Port())

	wildcard := mustParse(t, "*.example.com:8443")
	assert.True(t, wildcard.IsWildcard())
	assert.Equal(t, uint16(8443), wildcard.Port())

	v4 := mustParse(t, "1.2.3.4:80")
	assert.True(t, v4.IsIP())
	assert.Equal(t, uint16(80), v4.Port())

	v6 := mustParse(t, "[::1]:8080")
	assert.True(t, v6.IsIP())
	assert.Equal(t, netip.MustParseAddr("::1"), v6.Prefix().Addr())
	assert.Equal(t, uint16(8080), v6.Port())
}

func TestInvalidPortsAreRejected(t *testing.T) {
	for _, rule := range []string{
		"example.com:0", "example.com:70000", "example.com:x", "example.com:", "[::1]:", "[::1]x", "::1:80:",
		"10.0.0.0/8:80", "2001:db8::1:80:",
	} {
		_, err := ParseRule(rule)
		assert.Error(t, err, rule)
	}
}

func TestRulesAreNormalized(t *testing.T) {
	assert.Equal(t, mustParse(t, "example.com"), mustParse(t, "Example.COM."))
	assert.Equal(t, mustParse(t, "*.example.com"), mustParse(t, "*.EXAMPLE.com."))
	assert.Equal(t, mustParse(t, "::FFFF:1.2.3.4"), mustParse(t, "1.2.3.4"))
	assert.Equal(t, mustParse(t, "10.1.2.3/8"), mustParse(t, "10.0.0.0/8"))
}

func TestStringGivesTheNormalizedRule(t *testing.T) {
	for rule, want := range map[string]string{
		"Example.COM.":      "example.com",
		"*.Example.com:443": "*.example.com:443",
		"1.2.3.4:80":        "1.2.3.4:80",
		"::1":               "::1",
		"[::1]:8080":        "[::1]:8080",
		"10.0.0.0/8":        "10.0.0.0/8",
	} {
		assert.Equal(t, want, mustParse(t, rule).String(), rule)
		assert.Equal(t, mustParse(t, rule), mustParse(t, want), rule)
	}
}

func TestInvalidRulesAreReportedByName(t *testing.T) {
	for _, rule := range []string{
		"", "  ", "-bad.com", "bad-.com", "a..b", "exa mple.com", "[1.2.3.4]", "[::1", "http://example.com",
		"fe80::1%eth0",
	} {
		_, err := ParseRule(rule)
		var ruleErr *RuleError
		require.ErrorAs(t, err, &ruleErr, rule)
		assert.Equal(t, rule, ruleErr.Rule)
		assert.NotEmpty(t, ruleErr.Reason)
		assert.Contains(t, err.Error(), rule)
	}
}
