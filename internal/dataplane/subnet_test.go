package dataplane

import (
	"bytes"
	"errors"
	"fmt"
	"github.com/Utsav-X-bit/skein/internal/peer"
	"github.com/Utsav-X-bit/skein/internal/route"
	"github.com/Utsav-X-bit/skein/internal/subnet"
	"net/netip"
	"testing"
	"time"
)

func TestApprovedHotspotClientsAndReplies(t *testing.T) {
	n := newTestNet(t)
	gateway := n.addNode(t, "10.144.144.1", "192.0.2.1:11010")
	remote := n.addNode(t, "10.144.144.2", "192.0.2.2:11010")
	n.know(t, gateway, remote, true)
	prefix := "192.168.137.0/24"
	var err error
	gateway.eng.cfg.Subnets, err = subnet.New(subnet.Config{LocalPrefix: prefix, Interface: "hotspot"}, gateway.eng.cfg.PrefixV4)
	if err != nil {
		t.Fatal(err)
	}
	remote.eng.cfg.Subnets, err = subnet.New(subnet.Config{Accepted: []subnet.Route{{Peer: fmt.Sprintf("%016x", gateway.id), Prefix: prefix}}}, remote.eng.cfg.PrefixV4)
	if err != nil {
		t.Fatal(err)
	}
	client := netip.MustParseAddr("192.168.137.42")
	packet := ipv4Packet(client, remote.overlay, []byte("hotspot service request"))
	if err := gateway.eng.SendOverlayPacket(packet); !errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
	if err := gateway.eng.SendOverlayPacket(packet); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(remote.tun.last(), packet) {
		t.Fatal("remote did not receive client packet")
	}
	reply := ipv4Packet(remote.overlay, client, []byte("reply"))
	if err := remote.eng.SendOverlayPacket(reply); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gateway.tun.last(), reply) {
		t.Fatal("reply did not reach gateway TUN")
	}
	spoof := ipv4Packet(netip.MustParseAddr("192.168.99.42"), remote.overlay, []byte("spoof"))
	if !errors.Is(gateway.eng.SendOverlayPacket(spoof), ErrBadPacket) {
		t.Fatal("unapproved local source accepted")
	}
	// Encryption authenticates a peer, but only the explicit policy grants LAN authority.
	remote.eng.cfg.Subnets = nil
	if err := gateway.eng.SendOverlayPacket(packet); !errors.Is(err, ErrBadPacket) {
		t.Fatalf("unapproved remote source: %v", err)
	}
	if err := remote.eng.SendOverlayPacket(reply); !errors.Is(err, ErrBadPacket) {
		t.Fatalf("unapproved destination: %v", err)
	}
}

func TestHotspotThroughOpaqueRelay(t *testing.T) {
	n := newTestNet(t)
	a := n.addNode(t, "10.144.144.1", "192.0.2.1:11010")
	b := n.addNode(t, "10.144.144.2", "192.0.2.2:11010")
	c := n.addNode(t, "10.144.144.3", "192.0.2.3:11010")
	n.know(t, a, b, true)
	n.know(t, b, c, true)
	_ = a.eng.SendOverlayPacket(ipv4Packet(a.overlay, b.overlay, []byte("session")))
	_ = b.eng.SendOverlayPacket(ipv4Packet(b.overlay, c.overlay, []byte("session")))
	merge(t, a.eng.routes, b.id, route.Advertisement{Destination: c.id, Cost: time.Millisecond, Hops: 1, Path: []uint64{b.id, c.id}, Seq: 1, Expires: time.Now().Add(time.Minute)})
	merge(t, c.eng.routes, b.id, route.Advertisement{Destination: a.id, Cost: time.Millisecond, Hops: 1, Path: []uint64{b.id, a.id}, Seq: 1, Expires: time.Now().Add(time.Minute)})
	if err := a.eng.peers.Upsert(peer.Peer{ID: c.id, PublicKey: c.ident.PublicKey, OverlayV4: c.overlay, Dialer: true}); err != nil {
		t.Fatal(err)
	}
	if err := c.eng.peers.Upsert(peer.Peer{ID: a.id, PublicKey: a.ident.PublicKey, OverlayV4: a.overlay}); err != nil {
		t.Fatal(err)
	}
	if err := a.eng.sessions.SetPeer(c.id, c.ident.PublicKey); err != nil {
		t.Fatal(err)
	}
	if err := c.eng.sessions.SetPeer(a.id, a.ident.PublicKey); err != nil {
		t.Fatal(err)
	}
	var err error
	a.eng.cfg.Subnets, err = subnet.New(subnet.Config{LocalPrefix: "192.168.137.0/24", Interface: "hotspot"}, a.eng.cfg.PrefixV4)
	if err != nil {
		t.Fatal(err)
	}
	c.eng.cfg.Subnets, err = subnet.New(subnet.Config{Accepted: []subnet.Route{{Peer: fmt.Sprintf("%016x", a.id), Prefix: "192.168.137.0/24"}}}, c.eng.cfg.PrefixV4)
	if err != nil {
		t.Fatal(err)
	}
	client := netip.MustParseAddr("192.168.137.42")
	packet := ipv4Packet(client, c.overlay, []byte("through relay"))
	if err := a.eng.SendOverlayPacket(packet); !errors.Is(err, ErrNoSession) {
		t.Fatal(err)
	}
	if err := a.eng.SendOverlayPacket(packet); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(c.tun.last(), packet) {
		t.Fatal("relayed client packet was not delivered")
	}
	reply := ipv4Packet(c.overlay, client, []byte("reply through relay"))
	if err := c.eng.SendOverlayPacket(reply); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(a.tun.last(), reply) {
		t.Fatal("relayed reply was not delivered")
	}
	if b.eng.Counters().Forwarded == 0 {
		t.Fatal("relay unused")
	}
	// Removing the only path must stop LAN traffic rather than using the underlay.
	c.eng.routes.RemoveDirect(b.id)
	if err := c.eng.SendOverlayPacket(reply); err == nil {
		t.Fatal("sent without a gateway path")
	}
}
