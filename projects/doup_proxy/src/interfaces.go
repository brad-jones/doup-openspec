package src

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"syscall"
)

// Interfaces lists the proxy's own addresses, each with the prefix of its network, eg: `172.18.0.2/16`.
type Interfaces func() ([]netip.Prefix, error)

// ErrOwnAddress is why the proxy refused to connect to one of its own addresses.
var ErrOwnAddress = errors.New("is one of the proxy's own addresses")

// SystemInterfaces lists the addresses of every network interface of the proxy's host.
func SystemInterfaces() Interfaces {
	return func() ([]netip.Prefix, error) {
		ifaces, err := net.Interfaces()
		if err != nil {
			return nil, err
		}
		var prefixes []netip.Prefix
		for _, iface := range ifaces {
			addrs, err := iface.Addrs()
			if err != nil {
				return nil, err
			}
			for _, addr := range addrs {
				ipNet, ok := addr.(*net.IPNet)
				if !ok {
					continue
				}
				ip, ok := netip.AddrFromSlice(ipNet.IP)
				if !ok {
					continue
				}
				bits, _ := ipNet.Mask.Size()
				ip = ip.Unmap()
				if ip.Is4() && bits > 32 {
					bits -= 96
				}
				prefixes = append(prefixes, netip.PrefixFrom(ip, bits))
			}
		}
		return prefixes, nil
	}
}

// ownAddresses decides which addresses are the proxy's own, which it must never connect to (ADR-0006 safeguard 4).
// They are read afresh on every check, as the proxy is attached to networks after it starts.
type ownAddresses struct {
	interfaces Interfaces
	// loopback also counts every loopback address as the proxy's own, as they all reach its host. Off only in tests
	// that run their destinations on loopback, see Options.AllowLoopbackDestinations.
	loopback bool
}

// check fails with ErrOwnAddress when ip is one of the proxy's own addresses, or when they can't be read.
func (o ownAddresses) check(ip netip.Addr) error {
	ip = ip.WithZone("").Unmap()
	if ip.IsUnspecified() || (o.loopback && ip.IsLoopback()) {
		return &ownAddressError{ip: ip}
	}
	prefixes, err := o.interfaces()
	if err != nil {
		return errors.Join(ErrOwnAddress, err)
	}
	for _, prefix := range prefixes {
		if prefix.Addr().Unmap() == ip {
			return &ownAddressError{ip: ip}
		}
	}
	return nil
}

type ownAddressError struct {
	ip netip.Addr
}

func (e *ownAddressError) Error() string {
	return e.ip.String() + " " + ErrOwnAddress.Error()
}

func (e *ownAddressError) Unwrap() error {
	return ErrOwnAddress
}

// dialer is a net.Dialer that refuses to connect to the proxy's own addresses, checking the address it is about to
// connect to, so no rule, DNS answer or redirect can get around it.
func (o ownAddresses) dialer(d *net.Dialer) *net.Dialer {
	d.ControlContext = func(_ context.Context, _, address string, _ syscall.RawConn) error {
		addrPort, err := netip.ParseAddrPort(address)
		if err != nil {
			return err
		}
		return o.check(addrPort.Addr())
	}
	return d
}
