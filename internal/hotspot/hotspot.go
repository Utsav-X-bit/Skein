// Package hotspot controls the operating system's Wi-Fi hotspot in the desktop session.
package hotspot

import (
	"context"
	"fmt"
	"unicode/utf8"
)

type Client struct {
	ID       string `json:"id,omitempty"`
	IP       string `json:"ip,omitempty"`
	MAC      string `json:"mac"`
	Hostname string `json:"hostname"`
}
type Status struct {
	Managed   bool     `json:"managed"`
	Supported bool     `json:"supported"`
	State     string   `json:"state"`
	Name      string   `json:"name"`
	Clients   []Client `json:"clients"`
	Interface string   `json:"interface"`
	Prefix    string   `json:"prefix"`
	Reason    string   `json:"reason"`
}
type StartRequest struct {
	Name     string `json:"name"`
	Password string `json:"password"`
}

func Validate(r StartRequest) error {
	if !utf8.ValidString(r.Name) || len(r.Name) < 1 || len(r.Name) > 32 {
		return fmt.Errorf("hotspot name must be 1–32 UTF-8 bytes")
	}
	for _, c := range r.Name {
		if c < 32 || c == 127 {
			return fmt.Errorf("hotspot name cannot contain control characters")
		}
	}
	if len(r.Password) < 8 || len(r.Password) > 63 {
		return fmt.Errorf("password must be 8–63 printable ASCII characters")
	}
	for _, c := range r.Password {
		if c < 32 || c > 126 {
			return fmt.Errorf("password must use printable ASCII characters")
		}
	}
	return nil
}
func Read(ctx context.Context) (Status, error) { return run(ctx, "status", StartRequest{}) }
func Start(ctx context.Context, r StartRequest) (Status, error) {
	if err := Validate(r); err != nil {
		return Status{}, err
	}
	state, err := run(ctx, "start", r)
	if err != nil {
		return state, err
	}
	return state, confirmStarted(state)
}

func confirmStarted(state Status) error {
	if state.Supported && state.State != "on" {
		return fmt.Errorf("Windows did not keep the hotspot running (state: %s). Check Windows Mobile hotspot settings; mesh access has not been enabled", state.State)
	}
	return nil
}
func Stop(ctx context.Context) (Status, error) { return run(ctx, "stop", StartRequest{}) }

// Close releases only the access point owned by this app session.
func Close(ctx context.Context) error { return closeHost(ctx) }
