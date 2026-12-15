package src

import (
	"context"
	"errors"
	"fmt"
	"net/netip"

	ntypes "github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// dockerNetwork is a sandbox's network on the daemon.
type dockerNetwork string

func (n dockerNetwork) name() string { return string(n) }

// newNetwork creates a sandbox's network, see networkCreateOptions.
func (s *dockerStrategy) newNetwork(ctx context.Context, direct bool) (network, error) {
	s.startReaper()
	name := "doup-" + randomHex(6)
	if _, err := s.client.NetworkCreate(ctx, name, networkCreateOptions(s.sess, direct)); err != nil {
		return nil, fmt.Errorf("create a sandbox's network: %w", err)
	}
	return dockerNetwork(name), nil
}

// networkCreateOptions is a bridge network of session's. It's internal with isolated gateways, so it has no route
// out & the host has no address on it (its containers can't reach the host's services either), unless direct: then
// it isn't internal & keeps the daemon's default gateway mode (nat), its route out through the host. Docker's rules
// between bridge networks keep either kind apart from every other network.
func networkCreateOptions(session string, direct bool) client.NetworkCreateOptions {
	if direct {
		return client.NetworkCreateOptions{Driver: "bridge", Labels: labels(session, roleSandbox)}
	}
	return client.NetworkCreateOptions{
		Driver:   "bridge",
		Internal: true,
		Labels:   labels(session, roleSandbox),
		Options: map[string]string{
			"com.docker.network.bridge.gateway_mode_ipv4": "isolated",
			"com.docker.network.bridge.gateway_mode_ipv6": "isolated",
		},
	}
}

// join connects the running gateway to n under alias, & returns its address on n with n's prefix.
func (s *dockerStrategy) join(ctx context.Context, gateway container, n network, alias string) (netip.Prefix, error) {
	id := gateway.(*dockerContainer).id
	if _, err := s.client.NetworkConnect(ctx, n.name(), client.NetworkConnectOptions{
		Container: id, EndpointConfig: &ntypes.EndpointSettings{Aliases: []string{alias}},
	}); err != nil {
		return netip.Prefix{}, fmt.Errorf("connect the gateway to a sandbox: %w", err)
	}
	inspected, err := s.client.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if err != nil {
		return netip.Prefix{}, fmt.Errorf("inspect the gateway: %w", err)
	}
	var endpoint *ntypes.EndpointSettings
	if settings := inspected.Container.NetworkSettings; settings != nil {
		endpoint = settings.Networks[n.name()]
	}
	prefix, ok := endpointPrefix(endpoint)
	if !ok {
		return netip.Prefix{}, errors.New("the gateway has no address on the sandbox's network")
	}
	return prefix, nil
}

// endpointPrefix is a container's address on a network with the network's prefix, IPv4 if it has one.
func endpointPrefix(endpoint *ntypes.EndpointSettings) (netip.Prefix, bool) {
	if endpoint == nil {
		return netip.Prefix{}, false
	}
	if endpoint.IPAddress.IsValid() && endpoint.IPPrefixLen > 0 {
		return netip.PrefixFrom(endpoint.IPAddress.Unmap(), endpoint.IPPrefixLen), true
	}
	if endpoint.GlobalIPv6Address.IsValid() && endpoint.GlobalIPv6PrefixLen > 0 {
		return netip.PrefixFrom(endpoint.GlobalIPv6Address, endpoint.GlobalIPv6PrefixLen), true
	}
	return netip.Prefix{}, false
}

// leave disconnects the gateway from n.
func (s *dockerStrategy) leave(ctx context.Context, gateway container, n network) error {
	_, err := s.client.NetworkDisconnect(ctx, n.name(), client.NetworkDisconnectOptions{
		Container: gateway.(*dockerContainer).id, Force: true,
	})
	if err != nil && !isNotFound(err) {
		return fmt.Errorf("disconnect the gateway from network %s: %w", n.name(), err)
	}
	return nil
}

// removeNetwork removes n. A network that's gone is no error.
func (s *dockerStrategy) removeNetwork(ctx context.Context, n network) error {
	if _, err := s.client.NetworkRemove(ctx, n.name(), client.NetworkRemoveOptions{}); err != nil && !isNotFound(err) {
		return fmt.Errorf("remove network %s: %w", n.name(), err)
	}
	return nil
}
