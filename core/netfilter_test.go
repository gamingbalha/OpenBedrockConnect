package core

import (
	"net"
	"testing"
)

func TestIsLocalSource(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1": true, "192.168.1.5": true, "10.1.2.3": true, "172.16.0.9": true,
		"100.64.1.1": true, "169.254.3.4": true, "::1": true, "fe80::1": true, "fd12::1": true,
		"::ffff:192.168.0.2": true,
		"8.8.8.8":            false, "172.32.0.1": false, "2001:db8::1": false, "203.0.113.5": false,
	}
	for s, want := range cases {
		if got := IsLocalSource(net.ParseIP(s)); got != want {
			t.Errorf("IsLocalSource(%s) = %v, want %v", s, got, want)
		}
	}
}
