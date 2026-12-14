package src

import (
	"net/netip"
	"testing"

	ntypes "github.com/moby/moby/api/types/network"
	"github.com/stretchr/testify/assert"
)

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
