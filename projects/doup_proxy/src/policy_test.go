package src

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func policy(t *testing.T, allow, deny []string) *Policy {
	t.Helper()
	return NewPolicy(BotRules{}, rules(t, allow...), rules(t, deny...), nil)
}

func check(p *Policy, host string, port uint16, ip string) string {
	return p.Check(Destination{Host: host, Port: port, IP: netip.MustParseAddr(ip)})
}

func resolveTo(t *testing.T, p *Policy, host string, port uint16, ips ...string) (Destination, error) {
	t.Helper()
	return p.Resolve(t.Context(), host, port, fixedResolver(ips...))
}

// Scenario: Allowed & denied
func TestDenyAlwaysWins(t *testing.T) {
	p := policy(t, []string{"*.example.com"}, []string{"secret.example.com"})
	assert.Equal(t, `secret.example.com:443 (93.184.216.34) is denied by "secret.example.com"`,
		check(p, "secret.example.com", 443, publicIP))
	assert.Empty(t, check(p, "api.example.com", 443, publicIP))
}

// Scenario: Bot-wide deny
func TestTheBotWideDenyListWins(t *testing.T) {
	p := NewPolicy(BotRules{Deny: rules(t, "bad.example.com")}, nil, nil, nil)
	assert.Contains(t, check(p, "bad.example.com", 443, publicIP), "is denied by the bot's")
	assert.Contains(t, p.Precheck("bad.example.com", 443), "is denied by")
	assert.Empty(t, check(p, "good.example.com", 443, publicIP))
}

// Scenario: Empty allow list
func TestAnEmptyAllowListAllowsEveryPublicAddress(t *testing.T) {
	assert.Empty(t, check(policy(t, nil, nil), "example.org", 443, publicIP))
}

// Scenario: Not in the allow list
func TestANonEmptyAllowListOnlyAllowsWhatItMatches(t *testing.T) {
	p := policy(t, []string{"registry.npmjs.org"}, nil)
	assert.Equal(t, "example.org:443 (93.184.216.34) is not in the allow list", check(p, "example.org", 443, publicIP))
	assert.Equal(t, "example.org:443 is not in the allow list", p.Precheck("example.org", 443))
}

// Scenario: Session widens the ceiling
func TestTheBotWideAllowListIsACeiling(t *testing.T) {
	p := NewPolicy(BotRules{Allow: rules(t, "*.github.com")}, rules(t, "example.org"), nil, nil)
	assert.Contains(t, check(p, "example.org", 443, publicIP), "is not in the bot's allow list")
	assert.Contains(t, p.Precheck("example.org", 443), "is not in the bot's allow list")
	assert.Contains(t, check(p, "api.github.com", 443, publicIP), "is not in the allow list")
	open := NewPolicy(BotRules{Allow: rules(t, "*.github.com")}, nil, nil, nil)
	assert.Empty(t, check(open, "api.github.com", 443, publicIP))
}

// Scenario: Port rule
func TestPortRules(t *testing.T) {
	p := policy(t, []string{"example.com:8443"}, nil)
	assert.Empty(t, check(p, "example.com", 8443, publicIP))
	assert.NotEmpty(t, check(p, "example.com", 443, publicIP))
	assert.Equal(t, uint16(443), SchemeHTTPS.DefaultPort())
	assert.Equal(t, uint16(80), SchemeHTTP.DefaultPort())
}

// Scenario: CIDR rule on a host name
func TestCIDRRulesMatchTheResolvedAddress(t *testing.T) {
	p := policy(t, []string{"93.184.0.0/16"}, nil)
	assert.Empty(t, p.Precheck("example.com", 443), "a CIDR rule can't be decided before resolving")
	dest, err := resolveTo(t, p, "example.com", 443, "93.184.216.34")
	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("93.184.216.34"), dest.IP)
}

// Scenario: Cloud metadata
func TestNonPublicAddressesAreDeniedByDefault(t *testing.T) {
	p := policy(t, nil, nil)
	assert.Contains(t, check(p, "169.254.169.254", 80, "169.254.169.254"), "is not a public address")
	for _, ip := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "172.16.0.1", "::1", "fe80::1", "fd00::1"} {
		assert.NotEmpty(t, check(p, "x.example", 443, ip), ip)
	}
}

// Scenario: Wildcard doesn't permit a private address
func TestAWildcardDoesNotPermitAPrivateAddress(t *testing.T) {
	_, err := resolveTo(t, policy(t, []string{"*.corp.example.com"}, nil), "git.corp.example.com", 443, "10.0.0.5")
	assert.ErrorContains(t, err, "is not a public address")
}

// Scenario: Exact host permits a private address
func TestAnExactHostPermitsAPrivateAddress(t *testing.T) {
	dest, err := resolveTo(t, policy(t, []string{"git.corp.example.com"}, nil), "git.corp.example.com", 443,
		"10.0.0.5")
	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("10.0.0.5"), dest.IP)
	dest, err = resolveTo(t, policy(t, []string{"10.0.0.0/8"}, nil), "x.example", 443, "10.0.0.5")
	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("10.0.0.5"), dest.IP)
}

// Scenario: Mapped address
func TestMappedAddressesAreJudgedAsIPv4(t *testing.T) {
	p := policy(t, nil, nil)
	_, err := resolveTo(t, p, "[::ffff:10.0.0.1]", 443)
	assert.ErrorContains(t, err, "is not a public address")
	_, err = resolveTo(t, p, "x.example", 443, "::ffff:10.0.0.1")
	assert.ErrorContains(t, err, "is not a public address")
	assert.True(t, IsNonPublicIP(netip.MustParseAddr("::ffff:127.0.0.1")))
	assert.False(t, IsNonPublicIP(netip.MustParseAddr("2606:4700::1111")))
}

// Scenario: Private secret host
func TestASecretHostPermitsItsOwnPrivateAddresses(t *testing.T) {
	p := policy(t, nil, nil).Trusting(rule(t, "ghe.corp.example.com"))
	dest, err := resolveTo(t, p, "ghe.corp.example.com", 443, "10.0.0.7")
	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("10.0.0.7"), dest.IP)
	_, err = resolveTo(t, policy(t, nil, nil).Trusting(rule(t, "*.corp.example.com")), "ghe.corp.example.com", 443,
		"10.0.0.7")
	assert.Error(t, err, "a wildcard secret host permits nothing")
}

// Scenario: Secret host outside the allow list
func TestASecretHostNeverAddsToTheAllowList(t *testing.T) {
	p := policy(t, []string{"registry.npmjs.org"}, nil).Trusting(rule(t, "api.github.com"))
	assert.Contains(t, check(p, "api.github.com", 443, publicIP), "is not in the allow list")
}

// Scenario: Rebinding
func TestTheFirstAllowedAddressIsPinned(t *testing.T) {
	dest, err := resolveTo(t, policy(t, nil, nil), "example.com", 443, "10.0.0.1", "93.184.216.34")
	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("93.184.216.34"), dest.IP)
	_, err = resolveTo(t, policy(t, nil, nil), "example.com", 443, "10.0.0.1")
	assert.ErrorContains(t, err, "is not a public address")
	_, err = resolveTo(t, policy(t, nil, nil), "example.com", 443)
	assert.EqualError(t, err, "could not resolve example.com")
	failing := func(context.Context, string) ([]netip.Addr, error) { return nil, errors.New("nope") }
	_, err = policy(t, nil, nil).Resolve(t.Context(), "example.com", 443, failing)
	assert.EqualError(t, err, "could not resolve example.com: nope")
}

// Scenario: Request to the proxy's other address
func TestThePolicyNeverAllowsTheProxysOwnAddresses(t *testing.T) {
	own := &ownAddresses{interfaces: fakeInterfaces("172.18.0.2/16", "172.19.0.2/16")}
	p := NewPolicy(BotRules{}, rules(t, "172.19.0.0/16"), nil, own)
	assert.Equal(t, "172.19.0.2:3128 is one of the proxy's own addresses", check(p, "172.19.0.2", 3128, "172.19.0.2"))
	assert.Contains(t, p.Precheck("172.19.0.2", 3128), "own addresses")
	assert.Empty(t, check(p, "172.19.0.5", 80, "172.19.0.5"))
	open := NewPolicy(BotRules{}, rules(t, "0.0.0.0/0", "::/0"), nil, own)
	for _, ip := range []string{"0.0.0.0", "::"} {
		assert.Contains(t, check(open, ip, 80, ip), "own addresses", ip)
	}
}

// Scenario: Loopback
func TestLoopbackIsAlwaysTheProxysOwn(t *testing.T) {
	own := &ownAddresses{interfaces: SystemInterfaces(), loopback: true}
	p := NewPolicy(BotRules{}, rules(t, "127.0.0.0/8", "::1"), nil, own)
	assert.Contains(t, check(p, "127.0.0.1", 80, "127.0.0.1"), "own addresses")
	assert.Contains(t, check(p, "127.9.9.9", 80, "127.9.9.9"), "own addresses")
	assert.Contains(t, check(p, "::1", 80, "::1"), "own addresses")
}

// Injecting the proxy's interfaces never stops loopback counting as its own, only AllowLoopbackDestinations does.
func TestInjectedInterfacesKeepLoopbackTheProxysOwn(t *testing.T) {
	interfaces := fakeInterfaces("172.18.0.2/16")
	injected := must(New(Options{Interfaces: interfaces}))
	assert.ErrorIs(t, injected.own.check(netip.MustParseAddr("127.0.0.1")), ErrOwnAddress)
	assert.ErrorIs(t, injected.own.check(netip.MustParseAddr("::1")), ErrOwnAddress)

	allowed := must(New(Options{Interfaces: interfaces, AllowLoopbackDestinations: true}))
	assert.NoError(t, allowed.own.check(netip.MustParseAddr("127.0.0.1")))
	assert.ErrorIs(t, allowed.own.check(netip.MustParseAddr("172.18.0.2")), ErrOwnAddress)
	assert.ErrorIs(t, allowed.own.check(netip.MustParseAddr("0.0.0.0")), ErrOwnAddress)
}

// The own addresses are read on every check, as the proxy is attached to networks after it starts.
func TestAnAddressGainedAfterStartIsTheProxysOwn(t *testing.T) {
	var mu sync.Mutex
	prefixes := []netip.Prefix{netip.MustParsePrefix("172.18.0.2/16")}
	own := ownAddresses{interfaces: func() ([]netip.Prefix, error) {
		mu.Lock()
		defer mu.Unlock()
		return prefixes, nil
	}}
	gained := netip.MustParseAddr("172.20.0.2")
	assert.NoError(t, own.check(gained))
	mu.Lock()
	prefixes = append(prefixes, netip.MustParsePrefix("172.20.0.2/16"))
	mu.Unlock()
	assert.ErrorIs(t, own.check(gained), ErrOwnAddress)
	assert.ErrorIs(t, own.check(netip.MustParseAddr("::ffff:172.20.0.2")), ErrOwnAddress)

	failing := ownAddresses{interfaces: func() ([]netip.Prefix, error) { return nil, errors.New("nope") }}
	assert.ErrorIs(t, failing.check(gained), ErrOwnAddress, "fails closed")
}

// The dialer refuses the proxy's own addresses, whatever asked it to dial.
func TestTheDialerRefusesTheProxysOwnAddresses(t *testing.T) {
	own := ownAddresses{interfaces: fakeInterfaces("127.0.0.1/8"), loopback: true}
	_, err := own.dialer(&net.Dialer{}).DialContext(t.Context(), "tcp", "127.0.0.1:9")
	assert.ErrorIs(t, err, ErrOwnAddress)
}

func TestAnIPHostIsNotResolved(t *testing.T) {
	dest, err := resolveTo(t, policy(t, nil, nil), "8.8.4.4", 53, "1.1.1.1")
	require.NoError(t, err)
	assert.Equal(t, netip.MustParseAddr("8.8.4.4"), dest.IP)
}

func TestTheCachingResolverSharesLookupsUntilTheyExpire(t *testing.T) {
	var calls atomic.Int32
	inner := func(_ context.Context, host string) ([]netip.Addr, error) {
		n := calls.Add(1) - 1
		time.Sleep(20 * time.Millisecond)
		if host == "fails.example" {
			return nil, errors.New("nope")
		}
		return []netip.Addr{netip.AddrFrom4([4]byte{1, 1, 1, byte(n)})}, nil
	}
	cached := CachingResolver(inner, 100*time.Millisecond)
	first := []netip.Addr{netip.MustParseAddr("1.1.1.0")}

	var wg sync.WaitGroup
	results := make([][]netip.Addr, 2)
	for i := range results {
		wg.Go(func() {
			ips, err := cached(t.Context(), "a.example")
			assert.NoError(t, err)
			results[i] = ips
		})
	}
	wg.Wait()
	assert.Equal(t, [][]netip.Addr{first, first}, results)
	assert.Equal(t, int32(1), calls.Load())

	for range 2 {
		_, err := cached(t.Context(), "fails.example")
		assert.EqualError(t, err, "nope")
	}
	assert.Equal(t, int32(3), calls.Load())

	time.Sleep(150 * time.Millisecond)
	ips, err := cached(t.Context(), "a.example")
	require.NoError(t, err)
	assert.Equal(t, []netip.Addr{netip.MustParseAddr("1.1.1.3")}, ips)
}
