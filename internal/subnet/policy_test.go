package subnet

import (
	"net/netip"
	"testing"
)

func TestAuthorityAndConflicts(t *testing.T) {
	overlay := netip.MustParsePrefix("10.144.144.0/24")
	p, err := New(Config{LocalPrefix: "192.168.137.0/24", Interface: "hotspot", Accepted: []Route{{Peer: "0000000000000002", Prefix: "192.168.50.0/24"}}}, overlay)
	if err != nil {
		t.Fatal(err)
	}
	a := netip.MustParseAddr("192.168.50.9")
	if !p.Source(2, a) || p.Source(3, a) || !p.Local(netip.MustParseAddr("192.168.137.2")) {
		t.Fatal("incorrect source authority")
	}
	for _, ip := range []string{"192.168.50.0", "192.168.50.255", "8.8.8.8"} {
		if _, ok := p.Destination(netip.MustParseAddr(ip)); ok {
			t.Fatal("accepted", ip)
		}
	}
	for _, prefix := range []string{"0.0.0.0/0", "8.0.0.0/8", "10.144.144.0/24", "192.168.1.2/24", "192.168.0.0/15", "fd00::/64"} {
		if _, err := New(Config{Accepted: []Route{{Peer: "0000000000000002", Prefix: prefix}}}, overlay); err == nil {
			t.Fatal("accepted", prefix)
		}
	}
	for _, cfg := range []Config{
		{LocalPrefix: "192.168.137.0/24", Interface: "hotspot", Accepted: []Route{{Peer: "0000000000000002", Prefix: "192.168.137.0/25"}}},
		{Accepted: []Route{{Peer: "0000000000000002", Prefix: "192.168.50.0/24"}, {Peer: "0000000000000003", Prefix: "192.168.50.0/25"}}},
	} {
		if _, err := New(cfg, overlay); err == nil {
			t.Fatal("accepted overlap")
		}
	}
}
