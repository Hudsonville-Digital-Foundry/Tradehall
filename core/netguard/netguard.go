// Package netguard keeps requests to addresses that people or other servers supply, such as a
// calendar feed or an uptime check, on the public internet. A name that resolves to this server,
// its private network, or a cloud metadata service is refused when the connection is made, so a
// DNS record can't point Tradehall at itself the way a typed address can't.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrNotPublic is returned when a connection would reach an address outside the public internet.
var ErrNotPublic = errors.New("netguard: the address isn't on the public internet")

var nonPublic = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),
	netip.MustParsePrefix("100.64.0.0/10"), // carrier-grade NAT, also used by some cloud networks
	netip.MustParsePrefix("192.0.0.0/24"),
	netip.MustParsePrefix("198.18.0.0/15"),
	netip.MustParsePrefix("240.0.0.0/4"),
	netip.MustParsePrefix("64:ff9b::/96"), // NAT64 can reach private IPv4 addresses
	netip.MustParsePrefix("2002::/16"),    // 6to4, the same
}

// Public reports whether ip is an address on the public internet.
func Public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() || ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	for _, prefix := range nonPublic {
		if prefix.Contains(ip) {
			return false
		}
	}

	return true
}

// Transport is an HTTP transport that only connects to public addresses. The check runs on the
// address actually dialed, after DNS, so redirects and rebinding are covered too.
func Transport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.Proxy = nil
	transport.DialContext = Dialer(10 * time.Second).DialContext

	return transport
}

// Dialer is a net.Dialer that refuses connections to addresses outside the public internet.
func Dialer(timeout time.Duration) *net.Dialer {
	return &net.Dialer{
		Timeout:   timeout,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			addrPort, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("%w: %s", ErrNotPublic, address)
			}
			if !Public(addrPort.Addr()) {
				return fmt.Errorf("%w: %s", ErrNotPublic, addrPort.Addr())
			}

			return nil
		},
	}
}

// DialContext dials like net.Dialer.DialContext, refusing addresses outside the public internet.
func DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return Dialer(10*time.Second).DialContext(ctx, network, address)
}

var shared = Transport()

// Shared is one Transport for the whole application, so guarded requests reuse connections.
func Shared() *http.Transport { return shared }
