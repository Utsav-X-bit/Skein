//go:build windows

package services

import (
	"context"
	"github.com/Utsav-X-bit/skein/internal/hotspot"
	"github.com/Utsav-X-bit/skein/internal/winps"
	"os"
	"testing"
	"time"
)

// Isolate a live Windows hotspot failure from the running mesh, then restore it.
func TestWindowsHotspotMeshIsolationProbe(t *testing.T) {
	if os.Getenv("SKEIN_HOTSPOT_ISOLATION_PROBE") != "1" {
		t.Skip("explicit live-network opt-in required")
	}
	ctx := context.Background()
	before, err := hotspot.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !before.Supported || before.State != "off" {
		t.Skip("requires a stopped hotspot")
	}
	connection := &ConnectionService{}
	state, err := connection.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if state.State != "connected" {
		t.Skip("requires a connected mesh for isolation")
	}
	if err := connection.Disconnect(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := connection.Connect(context.Background()); err != nil {
			t.Errorf("restoring mesh: %v", err)
		}
	}()
	var credentials hotspot.StartRequest
	const readCredentials = `[Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] > $null; [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] > $null; $profile=[Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile(); $manager=[Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($profile); $c=$manager.GetCurrentAccessPointConfiguration(); @{name=$c.Ssid; password=$c.Passphrase} | ConvertTo-Json -Compress`
	if err := winps.Run(ctx, readCredentials, nil, &credentials); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if _, err := hotspot.Stop(context.Background()); err != nil {
			t.Errorf("restoring hotspot off state: %v", err)
		}
	}()
	started, err := hotspot.Start(ctx, credentials)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("mesh paused: initial hotspot=%s", started.State)
	time.Sleep(8 * time.Second)
	result, err := hotspot.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("mesh paused: hotspot after 8s=%s", result.State)
	if result.State != "on" {
		t.Error("hotspot also stops with the mesh paused")
	}
}

// Read-only confirmation after a live probe; does not change either connection.
func TestWindowsHotspotRestorationProbe(t *testing.T) {
	if os.Getenv("SKEIN_HOTSPOT_VERIFY_PROBE") != "1" {
		t.Skip("live read-only verification is opt-in")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	state, err := (&ConnectionService{}).Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("mesh connection=%s", state.State)
	if state.State != "connected" {
		t.Errorf("mesh connection was not restored: %s", state.State)
	}
	status, err := hotspot.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("hotspot state=%s", status.State)
	if status.State != "off" {
		t.Errorf("hotspot did not return to off: %s", status.State)
	}
}
