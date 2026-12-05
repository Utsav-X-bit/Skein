package subnet

import (
	"fmt"
	"net"
	"net/netip"
)

// CheckNetworks checks connected LANs, not the default internet route.
// The named TUN may contain this connection's previous routes during reconnect.
func CheckNetworks(c Config, overlay netip.Prefix, tunName string) error {
	if c.LocalPrefix == "" && len(c.Accepted) == 0 {
		return nil
	}
	p, err := New(c, overlay)
	if err != nil {
		return err
	}
	interfaces, err := net.Interfaces()
	if err != nil {
		return err
	}
	localFound := c.LocalPrefix == ""
	for _, iface := range interfaces {
		if iface.Name == tunName {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			return err
		}
		for _, addr := range addrs {
			n, err := netip.ParsePrefix(addr.String())
			if err != nil || !n.Addr().Is4() {
				continue
			}
			if iface.Name == c.Interface && p.local.IsValid() && n.Masked() == p.local {
				localFound = true
			}
			for _, remote := range p.remote {
				if remote.prefix.Overlaps(n.Masked()) {
					return fmt.Errorf("approved subnet %s overlaps connected network %s on %s", remote.prefix, n.Masked(), iface.Name)
				}
			}
		}
	}
	if !localFound {
		return fmt.Errorf("hotspot subnet is not assigned to interface %q; start the hotspot and detect its network again", c.Interface)
	}
	return nil
}
