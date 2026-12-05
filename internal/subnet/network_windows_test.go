//go:build windows

package subnet

import (
	"context"
	"github.com/Utsav-X-bit/skein/internal/winps"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Parse the actual embedded program without running any network cmdlet.
func TestHostProgramParsesWithoutChangingNetwork(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	var out struct {
		OK bool `json:"ok"`
	}
	err := winps.Run(ctx, `$tokens=$null; $errors=$null; [System.Management.Automation.Language.Parser]::ParseInput($inputData.script,[ref]$tokens,[ref]$errors) > $null; if ($errors.Count -gt 0) { throw ($errors | Out-String) }; @{ok=$true} | ConvertTo-Json -Compress`, map[string]string{"script": hostScript}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if !out.OK {
		t.Fatal("program did not parse")
	}
}

// Execute the real host program with network cmdlets replaced by fixtures.
// Only the journal in t.TempDir is written; no host networking is changed.
func TestHostGatewayDeliveryAndRecovery(t *testing.T) {
	for _, scenario := range []string{"enable", "restore", "failure", "legacy"} {
		t.Run(scenario, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			var out struct {
				LANReceive string `json:"lan_receive"`
				LANSend    string `json:"lan_send"`
				LANForward string `json:"lan_forward"`
				TUNReceive string `json:"tun_receive"`
				TUNForward string `json:"tun_forward"`
				Journal    bool   `json:"journal"`
				Failed     bool   `json:"failed"`
				ScopedPing bool   `json:"scoped_ping"`
			}
			program := hostFixtures + `
$failed=$false
if ($inputData.scenario -eq 'legacy') {
    $script:lan.Forwarding='Enabled'
    $script:lan.WeakHostReceive='Enabled'
    $script:lan.WeakHostSend='Enabled'
    @(@{index=10;alias='hotspot';enabled=$false}) | ConvertTo-Json | Set-Content -LiteralPath $inputData.journal
    $inputData.prefix=''
}
try { $null = & {
` + hostScript + `
} } catch { $failed=$true }
if ($inputData.scenario -eq 'restore') {
    $inputData.prefix=''
    $null = & {
` + hostScript + `
    }
}
$ping=@($script:rules | Where-Object {$_.DisplayName -eq 'Skein hotspot gateway ping'})
$scoped=$ping.Count -eq 1 -and $ping[0].InterfaceAlias -eq 'hotspot' -and $ping[0].Protocol -eq 'ICMPv4' -and $ping[0].IcmpType -eq 8 -and $ping[0].RemoteAddress -eq '192.168.137.0/24' -and @($ping[0].LocalAddress).Count -eq 1 -and $ping[0].LocalAddress[0] -eq '192.168.137.1'
@{lan_receive=$script:lan.WeakHostReceive;lan_send=$script:lan.WeakHostSend;lan_forward=$script:lan.Forwarding;tun_receive=$script:tun.WeakHostReceive;tun_forward=$script:tun.Forwarding;journal=(Test-Path -LiteralPath $inputData.journal);failed=$failed;scoped_ping=$scoped} | ConvertTo-Json -Compress
`
			err := winps.Run(ctx, program, map[string]any{"scenario": scenario, "action": "enable", "tun": "mesh", "lan": "hotspot", "prefix": "192.168.137.0/24", "overlay": "10.144.144.0/24", "remote": []string{}, "journal": filepath.Join(t.TempDir(), "journal.json")}, &out)
			if err != nil {
				t.Fatal(err)
			}
			if out.TUNReceive != "Disabled" {
				t.Fatalf("changed mesh receive semantics: %+v", out)
			}
			switch scenario {
			case "enable":
				if out.LANReceive != "Enabled" || out.LANSend != "Enabled" || out.LANForward != "Enabled" || out.TUNForward != "Enabled" || !out.Journal || !out.ScopedPing || out.Failed {
					t.Fatalf("gateway setup: %+v", out)
				}
			case "restore", "failure":
				if out.LANReceive != "Disabled" || out.LANSend != "Enabled" || out.LANForward != "Disabled" || out.TUNForward != "Enabled" || out.Journal || out.Failed != (scenario == "failure") {
					t.Fatalf("restore prior mixed settings: %+v", out)
				}
			case "legacy":
				if out.LANReceive != "Enabled" || out.LANSend != "Enabled" || out.LANForward != "Disabled" || out.Journal || out.Failed {
					t.Fatalf("legacy journal changed uncaptured settings: %+v", out)
				}
			}
		})
	}
}

var hostFixtures = strings.TrimSpace(`
$script:lan=[pscustomobject]@{InterfaceIndex=10;InterfaceAlias='hotspot';Forwarding='Disabled';WeakHostReceive='Disabled';WeakHostSend='Enabled'}
$script:tun=[pscustomobject]@{InterfaceIndex=47;InterfaceAlias='mesh';Forwarding='Enabled';WeakHostReceive='Disabled';WeakHostSend='Disabled'}
$script:rules=@()
function Get-NetIPInterface {
    param($InterfaceAlias,$InterfaceIndex,$AddressFamily,$ErrorAction)
    @($script:lan,$script:tun) | Where-Object {($_.InterfaceAlias -eq $InterfaceAlias) -or ($_.InterfaceIndex -eq $InterfaceIndex)}
}
function Set-NetIPInterface {
    param([Parameter(ValueFromPipeline=$true)]$InputObject,$Forwarding,$WeakHostReceive,$WeakHostSend)
    process {
        if ($Forwarding) {$InputObject.Forwarding=$Forwarding}
        if ($WeakHostReceive) {$InputObject.WeakHostReceive=$WeakHostReceive}
        if ($WeakHostSend) {$InputObject.WeakHostSend=$WeakHostSend}
    }
}
function Get-NetIPAddress { param($InterfaceAlias,$AddressFamily); [pscustomobject]@{IPAddress='192.168.137.1'} }
function Get-NetFirewallRule { param($Group,$ErrorAction); $script:rules }
function Remove-NetFirewallRule { param([Parameter(ValueFromPipeline=$true)]$InputObject); process {} }
function New-NetFirewallRule {
    param($DisplayName,$Group,$InterfaceAlias,$Direction,$Action,$RemoteAddress,$LocalAddress,$Profile,$Protocol,$IcmpType)
    if ($inputData.scenario -eq 'failure') { throw 'fixture firewall failure' }
    $script:rules += [pscustomobject]@{DisplayName=$DisplayName;InterfaceAlias=$InterfaceAlias;RemoteAddress=$RemoteAddress;LocalAddress=@($LocalAddress);Protocol=$Protocol;IcmpType=$IcmpType}
}
`) + "\n"
