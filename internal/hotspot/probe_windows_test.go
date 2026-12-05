//go:build windows

package hotspot

import (
	"context"
	"github.com/Utsav-X-bit/skein/internal/winps"
	"os"
	"testing"
	"time"
)

// Read-only physical probe. Never starts/stops or reconfigures a hotspot.
func TestWindowsHotspotStatusProbe(t *testing.T) {
	if os.Getenv("SKEIN_HOTSPOT_PROBE") != "1" {
		t.Skip("set SKEIN_HOTSPOT_PROBE=1 for a read-only Windows capability check")
	}
	s, err := Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("supported=%v state=%s interface=%q prefix=%s clients=%d reason=%s", s.Supported, s.State, s.Interface, s.Prefix, len(s.Clients), s.Reason)
	if os.Getenv("SKEIN_HOTSPOT_NETWORK_PROBE") == "1" && s.State == "on" && (s.Interface == "" || s.Prefix == "") {
		t.Fatal("running hotspot has no detected interface or subnet")
	}
}

// Opt-in reproduction using the existing Windows credentials, never logged.
// Refuses to disturb an already running hotspot and restores the off state.
func TestWindowsHotspotCycleProbe(t *testing.T) {
	if os.Getenv("SKEIN_HOTSPOT_CYCLE_PROBE") != "1" {
		t.Skip("explicit opt-in required for a live hotspot cycle")
	}
	ctx := context.Background()
	before, err := Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !before.Supported || before.State != "off" {
		t.Skip("requires an available, stopped hotspot")
	}
	var credentials StartRequest
	const readCredentials = `[Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] > $null; [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] > $null; $profile=[Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile(); $manager=[Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($profile); $c=$manager.GetCurrentAccessPointConfiguration(); @{name=$c.Ssid; password=$c.Passphrase} | ConvertTo-Json -Compress`
	if err := winps.Run(ctx, readCredentials, nil, &credentials); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopped, err := Stop(context.Background())
		if err != nil {
			t.Errorf("restoring hotspot off state: %v", err)
		}
		if stopped.State != "off" || stopped.Managed {
			t.Errorf("native host retained ownership after stop: %+v", stopped)
		}
		if err := Close(context.Background()); err != nil {
			t.Errorf("closing native host: %v", err)
		}
	}()
	started, err := Start(ctx, credentials)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("start result state=%s prefix=%s", started.State, started.Prefix)
	for i := 0; i < 5; i++ {
		time.Sleep(2 * time.Second)
		state, err := Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("sample %d state=%s prefix=%s", i, state.State, state.Prefix)
		if state.State != "on" {
			t.Errorf("hotspot stopped after successful start")
			break
		}
	}
}
