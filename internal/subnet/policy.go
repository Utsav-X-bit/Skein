// Package subnet maps explicitly approved IPv4 LANs to authenticated peers.
// It does not learn authority from mesh gossip. Policies are immutable per connection.
package subnet

import (
	"fmt"
	"net/netip"
	"strconv"
)

const MaxRoutes = 8

type Route struct {
	Peer   string `json:"peer" toml:"peer"`
	Prefix string `json:"prefix" toml:"prefix"`
}

type Config struct {
	LocalPrefix string  `json:"local_prefix" toml:"local_prefix"`
	Interface   string  `json:"interface" toml:"interface"`
	Accepted    []Route `json:"accepted" toml:"accepted"`
}

type entry struct {
	peer   uint64
	prefix netip.Prefix
}
type Policy struct {
	local  netip.Prefix
	remote []entry
}

// New rejects ambiguity rather than silently selecting between overlapping LANs.
func New(c Config, overlay netip.Prefix) (*Policy, error) {
	p := &Policy{}
	if len(c.Accepted) > MaxRoutes {
		return nil, fmt.Errorf("at most %d subnet routes are allowed", MaxRoutes)
	}
	if (c.LocalPrefix == "") != (c.Interface == "") {
		return nil, fmt.Errorf("hotspot subnet and interface must be set together")
	}
	parse := func(s string) (netip.Prefix, error) {
		n, err := netip.ParsePrefix(s)
		if err != nil || !n.Addr().Is4() || n.Bits() < 8 || n.Bits() > 30 || n != n.Masked() || !n.Addr().IsPrivate() {
			return netip.Prefix{}, fmt.Errorf("%q must be a canonical private IPv4 subnet (/8 through /30)", s)
		}
		private := false
		for _, block := range []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8"), netip.MustParsePrefix("172.16.0.0/12"), netip.MustParsePrefix("192.168.0.0/16")} {
			if block.Contains(n.Addr()) && n.Bits() >= block.Bits() {
				private = true
			}
		}
		if !private {
			return netip.Prefix{}, fmt.Errorf("%s extends outside a private IPv4 range", n)
		}
		if overlay.IsValid() && n.Overlaps(overlay) {
			return netip.Prefix{}, fmt.Errorf("%s overlaps the mesh", n)
		}
		return n, nil
	}
	if c.LocalPrefix != "" {
		var err error
		p.local, err = parse(c.LocalPrefix)
		if err != nil {
			return nil, err
		}
		if len(c.Interface) > 256 {
			return nil, fmt.Errorf("interface name is too long")
		}
	}
	for _, r := range c.Accepted {
		id, err := strconv.ParseUint(r.Peer, 16, 64)
		if err != nil || id == 0 || len(r.Peer) != 16 {
			return nil, fmt.Errorf("gateway must be a 16-character peer ID")
		}
		n, err := parse(r.Prefix)
		if err != nil {
			return nil, err
		}
		if p.local.IsValid() && n.Overlaps(p.local) {
			return nil, fmt.Errorf("%s overlaps the local hotspot", n)
		}
		for _, old := range p.remote {
			if n.Overlaps(old.prefix) {
				return nil, fmt.Errorf("%s overlaps another approved subnet", n)
			}
		}
		p.remote = append(p.remote, entry{id, n})
	}
	return p, nil
}

func host(n netip.Prefix, a netip.Addr) bool {
	if !n.IsValid() || !n.Contains(a) || a == n.Addr() {
		return false
	}
	last := n.Addr().As4()
	bits := uint32(last[0])<<24 | uint32(last[1])<<16 | uint32(last[2])<<8 | uint32(last[3])
	bits |= ^uint32(0) >> n.Bits()
	v := a.As4()
	return v != [4]byte{byte(bits >> 24), byte(bits >> 16), byte(bits >> 8), byte(bits)}
}

func (p *Policy) Local(a netip.Addr) bool { return p != nil && host(p.local, a) }
func (p *Policy) Destination(a netip.Addr) (uint64, bool) {
	if p != nil {
		for _, e := range p.remote {
			if host(e.prefix, a) {
				return e.peer, true
			}
		}
	}
	return 0, false
}
func (p *Policy) Source(peer uint64, a netip.Addr) bool {
	id, ok := p.Destination(a)
	return ok && id == peer
}
func (p *Policy) Prefixes() []netip.Prefix {
	var out []netip.Prefix
	if p != nil {
		for _, e := range p.remote {
			out = append(out, e.prefix)
		}
	}
	return out
}
