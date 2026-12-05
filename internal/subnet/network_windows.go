//go:build windows

package subnet

import (
	"context"
	"github.com/Utsav-X-bit/skein/internal/winps"
	"net/netip"
	"os"
	"path/filepath"
	"time"
)

type hostRequest struct {
	Action   string         `json:"action"`
	TUN      string         `json:"tun"`
	LAN      string         `json:"lan"`
	Prefix   string         `json:"prefix"`
	Overlay  string         `json:"overlay"`
	Remote   []string       `json:"remote"`
	Previous []forwardState `json:"previous"`
	Journal  string         `json:"journal"`
}
type forwardState struct {
	Index       int    `json:"index"`
	Enabled     bool   `json:"enabled"`
	Alias       string `json:"alias"`
	WeakReceive *bool  `json:"weak_receive,omitempty"`
	WeakSend    *bool  `json:"weak_send,omitempty"`
}

// ConfigureHost changes only the two participating interfaces. Existing forwarding
// values are restored on teardown; gateway failures prevent the mesh from claiming readiness.
func ConfigureHost(ctx context.Context, c Config, tun string, overlay netip.Prefix, configPath string) (func() error, error) {
	r := hostRequest{Action: "enable", TUN: tun, LAN: c.Interface, Prefix: c.LocalPrefix, Overlay: overlay.String(), Remote: []string{}}
	if configPath == "" {
		configPath = filepath.Join(os.Getenv("ProgramData"), "Skein", "skein.toml")
	}
	r.Journal = filepath.Join(filepath.Dir(configPath), "hotspot-forwarding.json")
	for _, e := range c.Accepted {
		r.Remote = append(r.Remote, e.Prefix)
	}
	if c.LocalPrefix == "" && len(c.Accepted) == 0 {
		if _, err := os.Stat(r.Journal); os.IsNotExist(err) {
			return func() error { return nil }, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	var previous []forwardState
	if err := winps.Run(ctx, hostScript, r, &previous); err != nil {
		return nil, err
	}
	return func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		r.Action = "disable"
		r.Previous = previous
		return winps.Run(ctx, hostScript, r, nil)
	}, nil
}

const hostScript = `
$group = 'Skein hotspot forwarding v1'
function Restore-Forwarding {
    Get-NetFirewallRule -Group $group -ErrorAction SilentlyContinue | Remove-NetFirewallRule
    if (-not (Test-Path -LiteralPath $inputData.journal)) { return }
    $saved = Get-Content -LiteralPath $inputData.journal -Raw | ConvertFrom-Json
    foreach ($old in $saved) {
        $iface = Get-NetIPInterface -InterfaceIndex $old.index -AddressFamily IPv4 -ErrorAction SilentlyContinue
        if ($null -ne $iface -and $iface.InterfaceAlias -eq $old.alias) {
            if (-not $old.enabled) { $iface | Set-NetIPInterface -Forwarding Disabled }
            # Older journals contain forwarding only. Never change a setting
            # that was not captured by the operation being restored.
            if ($null -ne $old.weak_receive) { $iface | Set-NetIPInterface -WeakHostReceive $(if ($old.weak_receive) { 'Enabled' } else { 'Disabled' }) }
            if ($null -ne $old.weak_send) { $iface | Set-NetIPInterface -WeakHostSend $(if ($old.weak_send) { 'Enabled' } else { 'Disabled' }) }
        }
    }
    Remove-Item -LiteralPath $inputData.journal
}
# Recover a cancelled operation or a previous daemon crash before changing anything.
Restore-Forwarding
if ($inputData.action -eq 'disable') {
    exit
}
$previous = @(); $created = @()
try {
    if ($inputData.prefix) {
        $interfaces = @()
        foreach ($name in @($inputData.tun,$inputData.lan)) {
            $iface = Get-NetIPInterface -InterfaceAlias $name -AddressFamily IPv4
            $old = @{ index=$iface.InterfaceIndex; alias=$iface.InterfaceAlias; enabled=($iface.Forwarding.ToString() -eq 'Enabled') }
            if ($name -eq $inputData.lan) {
                $old.weak_receive = ($iface.WeakHostReceive.ToString() -eq 'Enabled')
                $old.weak_send = ($iface.WeakHostSend.ToString() -eq 'Enabled')
            }
            $previous += $old
            $interfaces += $iface
        }
    }
    if ($inputData.prefix -or @($inputData.remote).Count -gt 0) {
        $temporary = $inputData.journal + '.tmp'
        ConvertTo-Json -InputObject @($previous) -Compress | Set-Content -LiteralPath $temporary -Encoding UTF8
        Move-Item -LiteralPath $temporary -Destination $inputData.journal -Force
    }
    if ($inputData.prefix) {
        $interfaces | Set-NetIPInterface -Forwarding Enabled
        # Clients address this gateway's mesh IP through its hotspot adapter.
        # Windows' strong-host defaults otherwise reject local delivery/replies
        # across those interfaces. Limit the exception to the hotspot adapter.
        Get-NetIPInterface -InterfaceAlias $inputData.lan -AddressFamily IPv4 | Set-NetIPInterface -WeakHostReceive Enabled -WeakHostSend Enabled
        $targets = @($inputData.overlay) + @($inputData.remote)
        $created += New-NetFirewallRule -DisplayName 'Skein hotspot to mesh' -Group $group -InterfaceAlias $inputData.lan -Direction Inbound -Action Allow -RemoteAddress $inputData.prefix -LocalAddress $targets -Profile Any
        $created += New-NetFirewallRule -DisplayName 'Skein mesh to hotspot' -Group $group -InterfaceAlias $inputData.tun -Direction Inbound -Action Allow -RemoteAddress $targets -LocalAddress $inputData.prefix -Profile Any
        # Permit a local gateway reachability check without exposing other host
        # services on the hotspot's address.
        $gateway = @(Get-NetIPAddress -InterfaceAlias $inputData.lan -AddressFamily IPv4 | Select-Object -ExpandProperty IPAddress)
        if ($gateway.Count -eq 0) { throw 'The hotspot interface has no IPv4 gateway address.' }
        $created += New-NetFirewallRule -DisplayName 'Skein hotspot gateway ping' -Group $group -InterfaceAlias $inputData.lan -Direction Inbound -Action Allow -Protocol ICMPv4 -IcmpType 8 -RemoteAddress $inputData.prefix -LocalAddress $gateway -Profile Any
    }
    if (@($inputData.remote).Count -gt 0) {
        $created += New-NetFirewallRule -DisplayName 'Skein approved hotspot clients' -Group $group -InterfaceAlias $inputData.tun -Direction Inbound -Action Allow -RemoteAddress $inputData.remote -Profile Any
        $created += New-NetFirewallRule -DisplayName 'Skein replies to approved hotspots' -Group $group -InterfaceAlias $inputData.tun -Direction Outbound -Action Allow -RemoteAddress $inputData.remote -Profile Any
    }
    ConvertTo-Json -InputObject @($previous) -Compress
} catch {
    $failure = $_
    Restore-Forwarding
    throw $failure
}
`
