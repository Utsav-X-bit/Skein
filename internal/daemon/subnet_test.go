package daemon

import (
	"context"
	"github.com/Utsav-X-bit/skein/internal/conf"
	"github.com/Utsav-X-bit/skein/internal/subnet"
	"testing"
)

func TestSubnetChangesRequirePauseAndKnownGateways(t *testing.T) {
	d := patchTestDaemon(t)
	d.conn.set(ConnConnected, "", nil)
	if err := d.SetSubnetConfig(context.Background(), subnet.Config{}); err == nil {
		t.Fatal("changed live packet authority")
	}
	d.conn.set(ConnPaused, "", nil)
	if err := d.SetSubnetConfig(context.Background(), subnet.Config{Accepted: []subnet.Route{{Peer: "0123456789abcdef", Prefix: "192.168.50.0/24"}}}); err == nil {
		t.Fatal("approved unknown gateway")
	}
	if err := d.SetSubnetConfig(context.Background(), subnet.Config{}); err != nil {
		t.Fatal(err)
	}
	cfg, err := conf.Load(d.config().Path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Subnet.LocalPrefix != "" || len(cfg.Subnet.Accepted) != 0 {
		t.Fatal("revocation not persisted")
	}
}

func TestCloseRestoresSubnetHostStateOnce(t *testing.T) {
	calls := 0
	d := &Daemon{subnetCleanup: func() error { calls++; return nil }}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	if calls != 1 {
		t.Fatalf("cleanup called %d times", calls)
	}
}
