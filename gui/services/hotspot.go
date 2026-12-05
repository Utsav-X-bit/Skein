package services

import (
	"context"
	"errors"
	"fmt"
	"github.com/Utsav-X-bit/skein/internal/api"
	"github.com/Utsav-X-bit/skein/internal/hotspot"
	"github.com/Utsav-X-bit/skein/internal/subnet"
	"net/netip"
	"sync"
)

// HotspotService keeps interactive Windows Wi-Fi APIs in the signed-in session.
// Privileged forwarding and approval configuration go through the daemon API.
type HotspotService struct{ mu sync.Mutex }

func (s *HotspotService) Status(ctx context.Context) (hotspot.Status, error) {
	return hotspot.Read(ctx)
}
func (s *HotspotService) Start(ctx context.Context, r hotspot.StartRequest) (hotspot.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return hotspot.Start(ctx, r)
}
func (s *HotspotService) Stop(ctx context.Context) (hotspot.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, err := s.Config(ctx)
	if err != nil {
		return hotspot.Status{}, err
	}
	if c.LocalPrefix != "" {
		c.LocalPrefix = ""
		c.Interface = ""
		if err := s.save(ctx, c); err != nil {
			return hotspot.Status{}, err
		}
	}
	return hotspot.Stop(ctx)
}
func (s *HotspotService) Config(ctx context.Context) (subnet.Config, error) {
	c, err := ControlClient()
	if err != nil {
		return subnet.Config{}, err
	}
	var out subnet.Config
	err = c.do(ctx, "GET", "/api/v1/subnet", nil, &out)
	var apiErr *APIError
	if errors.As(err, &apiErr) && apiErr.Status == 404 {
		return subnet.Config{}, &APIError{Status: 404, Code: "daemon_upgrade_required", Message: "The running Skein daemon does not support Hotspot mesh access. Update the installed daemon to the same subnet build as the desktop, then restart the Skein service."}
	}
	return out, err
}

// Save reconnects an active mesh so a saved approval never differs silently
// from the packet policy. A paused mesh stays paused.
func (s *HotspotService) Save(ctx context.Context, c subnet.Config) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.save(ctx, c)
}
func (s *HotspotService) save(ctx context.Context, config subnet.Config) error {
	if _, err := subnet.New(config, netip.Prefix{}); err != nil {
		return err
	}
	c, err := ControlClient()
	if err != nil {
		return err
	}
	var st api.Status
	if err = c.do(ctx, "GET", "/api/v1/status", nil, &st); err != nil {
		return err
	}
	if st.Connection.State == "connecting" {
		return fmt.Errorf("wait for the mesh connection to finish changing")
	}
	wasConnected := st.Connection.State == "connected"
	if wasConnected {
		if err := (&ConnectionService{}).Disconnect(ctx); err != nil {
			return err
		}
	}
	if err := c.do(ctx, "PUT", "/api/v1/subnet", config, nil); err != nil {
		if wasConnected {
			if reconnectErr := (&ConnectionService{}).Connect(ctx); reconnectErr != nil {
				return fmt.Errorf("%w; restoring the previous connection also failed: %v", err, reconnectErr)
			}
		}
		return err
	}
	if wasConnected {
		return (&ConnectionService{}).Connect(ctx)
	}
	return nil
}

func (s *HotspotService) OpenSettings(ctx context.Context) error { return openHotspotSettings(ctx) }
