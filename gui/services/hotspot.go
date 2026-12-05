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
	"time"
)

// HotspotService keeps interactive Windows Wi-Fi APIs in the signed-in session.
// Privileged forwarding and approval configuration go through the daemon API.
type hotspotDevice interface {
	Read(context.Context) (hotspot.Status, error)
	Start(context.Context, hotspot.StartRequest) (hotspot.Status, error)
	Stop(context.Context) (hotspot.Status, error)
	Close(context.Context) error
}
type systemHotspot struct{}

func (systemHotspot) Read(ctx context.Context) (hotspot.Status, error) { return hotspot.Read(ctx) }
func (systemHotspot) Start(ctx context.Context, r hotspot.StartRequest) (hotspot.Status, error) {
	return hotspot.Start(ctx, r)
}
func (systemHotspot) Stop(ctx context.Context) (hotspot.Status, error) { return hotspot.Stop(ctx) }
func (systemHotspot) Close(ctx context.Context) error                  { return hotspot.Close(ctx) }

type HotspotService struct {
	mu         sync.Mutex
	device     hotspotDevice
	owned      bool
	prepare    bool
	setupError string
}

func (s *HotspotService) controller() hotspotDevice {
	if s.device != nil {
		return s.device
	}
	return systemHotspot{}
}

func (s *HotspotService) Status(ctx context.Context) (hotspot.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.controller().Read(ctx)
	if err != nil {
		return state, err
	}
	return s.prepareNetwork(ctx, state), nil
}

// Windows can reset forwarding when it creates a new native group. Reapply an
// already authorized, matching local config once after the first client joins.
// This never grants a new subnet or resumes a mesh that was already paused.
func (s *HotspotService) prepareNetwork(ctx context.Context, state hotspot.Status) hotspot.Status {
	if s.prepare && s.owned && state.Managed && state.State == "on" && state.Prefix != "" && state.Interface != "" {
		s.prepare = false
		config, err := s.Config(ctx)
		if err == nil && config.LocalPrefix == state.Prefix && config.Interface == state.Interface {
			err = s.save(ctx, config)
		}
		if err != nil {
			s.setupError = "The hotspot is running, but mesh forwarding could not be refreshed. Use Enable mesh access to retry: " + err.Error()
		}
	}
	if s.setupError != "" {
		state.Reason = s.setupError
	}
	return state
}
func (s *HotspotService) Start(ctx context.Context, r hotspot.StartRequest) (hotspot.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, err := s.controller().Start(ctx, r)
	if err == nil {
		s.owned = state.Managed
		s.prepare = state.Managed
		s.setupError = ""
		state = s.prepareNetwork(ctx, state)
	}
	return state, err
}
func (s *HotspotService) Stop(ctx context.Context) (hotspot.Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cleanupErr := s.disableSharing(ctx)
	stopCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 12*time.Second)
	defer cancel()
	state, stopErr := s.controller().Stop(stopCtx)
	if !state.Managed {
		s.owned = false
		s.prepare = false
		s.setupError = ""
	}
	return state, errors.Join(cleanupErr, stopErr)
}
func (s *HotspotService) disableSharing(ctx context.Context) error {
	c, err := s.Config(ctx)
	if err != nil {
		return err
	}
	if c.LocalPrefix != "" {
		c.LocalPrefix = ""
		c.Interface = ""
		if err := s.save(ctx, c); err != nil {
			return err
		}
	}
	return nil
}

// The host's Windows job also kills it if the desktop crashes. Hiding the
// window in the tray is not a shutdown and leaves the access point running.
func (s *HotspotService) ServiceShutdown() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	s.mu.Lock()
	var cleanupErr error
	if s.owned {
		cleanupErr = s.disableSharing(ctx)
		s.owned = false
	}
	s.mu.Unlock()
	closeCtx, closeCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer closeCancel()
	return errors.Join(cleanupErr, s.controller().Close(closeCtx))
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
	err := s.save(ctx, c)
	if err == nil {
		s.prepare = false
		s.setupError = ""
	}
	return err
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
