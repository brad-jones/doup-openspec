package src

import (
	"net/netip"
	"testing"

	ntypes "github.com/moby/moby/api/types/network"
	"github.com/stretchr/testify/assert"
)

func TestNetworkCreateOptions(t *testing.T) {
	sandboxLabels := map[string]string{ManagedLabel: "true", SessionLabel: "s1", roleLabel: "sandbox"}

	isolated := networkCreateOptions("s1", false)
	assert.Equal(t, "bridge", isolated.Driver)
	assert.True(t, isolated.Internal)
	assert.Equal(t, sandboxLabels, isolated.Labels)
	assert.Equal(t, map[string]string{
		"com.docker.network.bridge.gateway_mode_ipv4": "isolated",
		"com.docker.network.bridge.gateway_mode_ipv6": "isolated",
	}, isolated.Options)

	// Not internal, & the daemon's default gateway mode, so it has a route out.
	direct := networkCreateOptions("s1", true)
	assert.Equal(t, "bridge", direct.Driver)
	assert.False(t, direct.Internal)
	assert.Equal(t, sandboxLabels, direct.Labels)
	assert.Empty(t, direct.Options)
}

func TestEndpointPrefix(t *testing.T) {
	_, ok := endpointPrefix(nil)
	assert.False(t, ok)
	_, ok = endpointPrefix(&ntypes.EndpointSettings{})
	assert.False(t, ok)

	prefix, ok := endpointPrefix(&ntypes.EndpointSettings{
		IPAddress: netip.MustParseAddr("172.18.0.2"), IPPrefixLen: 16,
		GlobalIPv6Address: netip.MustParseAddr("fd00::2"), GlobalIPv6PrefixLen: 64,
	})
	assert.True(t, ok)
	assert.Equal(t, netip.MustParsePrefix("172.18.0.2/16"), prefix)

	prefix, ok = endpointPrefix(&ntypes.EndpointSettings{
		GlobalIPv6Address: netip.MustParseAddr("fd00::2"), GlobalIPv6PrefixLen: 64,
	})
	assert.True(t, ok)
	assert.Equal(t, netip.MustParsePrefix("fd00::2/64"), prefix)
}
