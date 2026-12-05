package conf

import (
	"github.com/Utsav-X-bit/skein/internal/subnet"
	"net/netip"
	"reflect"
	"testing"
)

func TestSubnetConfigRoundTrip(t *testing.T) {
	c := Default()
	c.Node.OverlayIPv4 = netip.MustParseAddr("10.144.144.1")
	c.Node.NetworkSecret = make([]byte, 32)
	c.API.Token = make([]byte, 32)
	c.Subnet = subnet.Config{LocalPrefix: "192.168.137.0/24", Interface: "Local Area Connection* 12", Accepted: []subnet.Route{{Peer: "0123456789abcdef", Prefix: "192.168.50.0/24"}}}
	raw, err := Render(c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := Parse(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Subnet, c.Subnet) {
		t.Fatal("subnet policy lost on save")
	}
}
