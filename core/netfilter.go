package core

import "net"

var localNets = func() []*net.IPNet {
	var out []*net.IPNet
	for _, c := range []string{
		"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", // RFC1918
		"100.64.0.0/10",  // carrier-grade NAT / VPN overlays
		"169.254.0.0/16", // IPv4 link-local
		"127.0.0.0/8",    // loopback
		"fc00::/7",       // IPv6 unique local
		"fe80::/10",      // IPv6 link-local
		"::1/128",        // IPv6 loopback
	} {
		_, n, _ := net.ParseCIDR(c)
		out = append(out, n)
	}
	return out
}()

// IsLocalSource reports whether ip belongs to a home/LAN address range.
// Consoles are always on the LAN, so packets from anywhere else are dropped:
// this stops the emulator being used to reflect traffic at third parties
// or to fill its client slots with spoofed sessions.
func IsLocalSource(ip net.IP) bool {
	if v4 := ip.To4(); v4 != nil {
		ip = v4
	}
	for _, n := range localNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}
