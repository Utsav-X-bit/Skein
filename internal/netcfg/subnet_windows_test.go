//go:build windows

package netcfg

import (
	"net/netip"
	"testing"
)

func TestSubnetRoutesRejectShadowingAndKeepDefaultRoute(t *testing.T) {
	old := runner
	t.Cleanup(func() { runner = old })
	runner = func(_ string, args ...string) (string, error) {
		if args[1] == "ipv6" {
			return "", nil
		}
		return "No Manual 25 0.0.0.0/0 4 Ethernet\nNo Manual 25 192.168.50.0/24 4 Ethernet\nNo Manual 25 192.168.137.0/24 9 Skein\n", nil
	}
	for _, prefix := range []string{"192.168.50.0/24", "192.168.50.128/25", "192.168.0.0/16"} {
		if err := CheckSubnetRoutes("Skein", []netip.Prefix{netip.MustParsePrefix(prefix)}); err == nil {
			t.Fatalf("shadowed %s", prefix)
		}
	}
	for _, prefix := range []string{"192.168.137.0/24", "192.168.60.0/24"} {
		if err := CheckSubnetRoutes("Skein", []netip.Prefix{netip.MustParsePrefix(prefix)}); err != nil {
			t.Fatal(err)
		}
	}
}
