package daemon

import (
	"context"
	"fmt"
	"github.com/Utsav-X-bit/skein/internal/api"
	"github.com/Utsav-X-bit/skein/internal/conf"
	"github.com/Utsav-X-bit/skein/internal/netcfg"
	"github.com/Utsav-X-bit/skein/internal/subnet"
	"net/http"
	"strconv"
)

func (d *Daemon) SubnetConfig() subnet.Config {
	c := d.config().Subnet
	c.Accepted = append([]subnet.Route{}, c.Accepted...)
	return c
}

// SetSubnetConfig persists only. A reconnect creates a new immutable packet policy.
func (d *Daemon) SetSubnetConfig(_ context.Context, c subnet.Config) error {
	d.persistMu.Lock()
	defer d.persistMu.Unlock()
	// Serialize with Connect as well as config writers: a concurrent resume must
	// not snapshot the previous authority while this save is in progress.
	d.conn.mu.Lock()
	defer d.conn.mu.Unlock()
	if state := d.conn.state; state == ConnConnected || state == ConnConnecting {
		return &api.StatusError{Status: http.StatusConflict, Code: api.ErrCodeConflict, Message: "disconnect the mesh before changing subnet approvals"}
	}
	cfg := d.config()
	cfg.Subnet = c
	invalid := func(err error) error {
		return &api.StatusError{Status: http.StatusBadRequest, Code: api.ErrCodeValidationFailed, Message: err.Error()}
	}
	if err := conf.Validate(cfg); err != nil {
		return invalid(err)
	}
	for _, r := range c.Accepted {
		id, _ := strconv.ParseUint(r.Peer, 16, 64)
		if id == d.id.ID || !d.peers.Exists(id) {
			return invalid(fmt.Errorf("gateway %s must be a known remote mesh peer", r.Peer))
		}
	}
	if err := subnet.CheckNetworks(c, cfg.Node.OverlayIPv4Prefix, cfg.Node.Interface); err != nil {
		return invalid(err)
	}
	policy, _ := subnet.New(c, cfg.Node.OverlayIPv4Prefix)
	if err := netcfg.CheckSubnetRoutes(cfg.Node.Interface, policy.Prefixes()); err != nil {
		return invalid(err)
	}
	return d.persistLocked(cfg)
}
