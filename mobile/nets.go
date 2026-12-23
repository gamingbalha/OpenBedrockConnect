package mobile

import (
	"net"

	"github.com/wlynxg/anet"

	"github.com/gamingbalha/OpenBedrockConnect/core"
)

const (
	noteNoNetwork = "This phone is not in a WiFi. Connect it to the same WiFi as the consoles, or turn on its hotspot."
	noteLeft      = "This phone left the WiFi, so all worlds were stopped."
)

type iface struct {
	flags net.Flags
	addrs []net.Addr
}

// readIfaces uses anet, because Android blocks Go's own functions.
func readIfaces() ([]iface, error) {
	all, err := anet.Interfaces()
	if err != nil {
		return nil, err
	}
	var out []iface
	for _, i := range all {
		as, err := anet.InterfaceAddrsByInterface(&i)
		if err != nil {
			continue // it can vanish between the two calls
		}
		out = append(out, iface{i.Flags, as})
	}
	return out, nil
}

// phoneNets returns the networks consoles can be in: WiFi, hotspot and cable.
// Mobile carriers use private addresses too, but their interfaces can't broadcast.
func phoneNets(ifs []iface) []*net.IPNet {
	var out []*net.IPNet
	for _, i := range ifs {
		if i.flags&(net.FlagUp|net.FlagBroadcast) != net.FlagUp|net.FlagBroadcast ||
			i.flags&(net.FlagLoopback|net.FlagPointToPoint) != 0 {
			continue
		}
		for _, a := range i.addrs {
			n, ok := a.(*net.IPNet)
			if !ok || n.IP.To4() == nil || !core.IsLocalSource(n.IP) {
				continue
			}
			if _, bits := n.Mask.Size(); bits != 32 {
				continue
			}
			out = append(out, &net.IPNet{IP: n.IP.To4().Mask(n.Mask), Mask: n.Mask})
		}
	}
	return out
}

// isLAN is the core's rule for who is in the consoles' network. Nobody is before the first start.
func (a *App) isLAN(ip net.IP) bool {
	nets := a.allowed.Load()
	if nets == nil {
		return false
	}
	for _, n := range *nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// stillThere reports whether the phone is in one of the networks its worlds were started in.
func (a *App) stillThere() bool {
	for _, now := range a.nets() {
		for _, n := range *a.allowed.Load() {
			if now.String() == n.String() {
				return true
			}
		}
	}
	return false
}
