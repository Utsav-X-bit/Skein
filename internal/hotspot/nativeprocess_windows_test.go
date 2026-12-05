//go:build windows

package hotspot

import (
	"context"
	"errors"
	"github.com/Utsav-X-bit/skein/internal/winps"
	"testing"
	"time"
)

const fakeNativeProgram = `
$null=[Console]::In.ReadLine()
[Console]::Out.WriteLine('{"ready":true}');[Console]::Out.Flush()
while ($null -ne ($line=[Console]::In.ReadLine())) {
    $r=$line | ConvertFrom-Json
    if ($r.action -eq 'hang') { Start-Sleep -Seconds 30 }
    elseif ($r.action -eq 'fail') { [Console]::Out.WriteLine('{"error":"fixture operation refused"}') }
    else { [Console]::Out.WriteLine('{"status":{"supported":true,"state":"off","managed":false,"clients":[]}}') }
    [Console]::Out.Flush()
}`

func TestNativeProcessProtocolAndEOF(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := startNativeProcess(ctx, fakeNativeProgram, "")
	if err != nil {
		t.Fatal(err)
	}
	defer p.abort()
	if _, err = p.exchange(ctx, map[string]string{"action": "fail"}); err == nil {
		t.Fatal("lost operation failure")
	} else {
		var operation *nativeApplicationError
		if !errors.As(err, &operation) {
			t.Fatal(err)
		}
	}
	response, err := p.exchange(ctx, map[string]string{"action": "status"})
	if err != nil || response.Status == nil || response.Status.State != "off" {
		t.Fatalf("protocol failed: %+v %v", response, err)
	}
	p.input.Close()
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
		t.Fatal("host did not exit after its owner closed stdin")
	}
}

func TestNativeNetworkSelectionUsesClientIdentity(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	program := `
$tokens=$null;$errors=$null
$ast=[Management.Automation.Language.Parser]::ParseInput($inputData.program,[ref]$tokens,[ref]$errors)
$definition=$ast.Find({param($n) $n -is [Management.Automation.Language.FunctionDefinitionAst] -and $n.Name -eq 'Get-NativeStatus'},$true)
Invoke-Expression $definition.Extent.Text
function Get-MobileState {return $script:mobile}
function Get-UplinkID {return 'uplink'}
function Get-NetAdapter {param([switch]$IncludeHidden);return $script:adapters}
function Get-NetIPAddress {param($AddressFamily,$ErrorAction);return $script:networks}
function Get-NetNeighbor {param($AddressFamily,$InterfaceIndex,$IPAddress,$ErrorAction);return @{LinkLayerAddress='AA-BB-CC-DD-EE-FF'}}
$script:mobile='Off';$script:ssid='Skein'
$script:ap=[pscustomobject]@{Status='Started';LastError=''}
$script:ap|Add-Member ScriptMethod Snapshot {return $script:clients}
$script:adapters=@(@{Name='uplink';ifIndex=4;InterfaceGuid='{uplink}';Status='Up';InterfaceType=71},@{Name='native AP';ifIndex=10;InterfaceGuid='{private}';Status='Up';InterfaceType=71})
$script:networks=@(@{InterfaceIndex=4;IPAddress='192.168.137.1';PrefixLength=24},@{InterfaceIndex=10;IPAddress='192.168.137.1';PrefixLength=24})
$script:clients=@([pscustomobject]@{ID='native-1';Name='phone';Address='192.168.137.20';LocalAddress='192.168.137.1';AdapterID='private'})
$results=@((Get-NativeStatus))
$script:clients[0].AdapterID='';$results+=Get-NativeStatus
$script:adapters+=@{Name='ambiguous AP';ifIndex=11;InterfaceGuid='{other}';Status='Up';InterfaceType=71}
$script:networks+=@{InterfaceIndex=11;IPAddress='192.168.137.1';PrefixLength=24}
$results+=Get-NativeStatus
$script:clients=@();$results+=Get-NativeStatus
$script:mobile='On';$results+=Get-NativeStatus
$script:ap=$null;$results+=Get-NativeStatus
ConvertTo-Json -InputObject $results -Depth 6 -Compress
`
	var results []Status
	if err := winps.Run(ctx, program, map[string]string{"program": nativeProgram}, &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 6 {
		t.Fatal("missing scenarios")
	}
	for i := 0; i < 2; i++ {
		if results[i].Interface != "native AP" || results[i].Prefix != "192.168.137.0/24" || len(results[i].Clients) != 1 {
			t.Fatalf("case %d: %+v", i, results[i])
		}
	}
	for i := 2; i < 6; i++ {
		if results[i].Interface != "" || results[i].Prefix != "" {
			t.Fatalf("unsafe selection %d: %+v", i, results[i])
		}
	}
	if results[4].State != "error" || !results[4].Managed || results[5].State != "external" || results[5].Managed {
		t.Fatal("incorrect ownership of Windows Mobile Hotspot")
	}
}
func TestNativeProcessTimeoutReleasesChild(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	p, err := startNativeProcess(ctx, fakeNativeProgram, "")
	if err != nil {
		t.Fatal(err)
	}
	defer p.abort()
	short, stop := context.WithTimeout(ctx, 100*time.Millisecond)
	defer stop()
	_, err = p.exchange(short, map[string]string{"action": "hang"})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed-out host survived")
	}
}
func TestNativeControllerCompilesAndReadsWithoutStartingAP(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	p, err := startNativeProcess(ctx, nativeProgram, nativeSource)
	if err != nil {
		t.Fatal(err)
	}
	defer p.abort()
	response, err := p.exchange(ctx, map[string]string{"action": "status"})
	if err != nil {
		t.Fatal(err)
	}
	if response.Status == nil || !response.Status.Supported || response.Status.Managed || response.Status.State == "on" {
		t.Fatalf("unexpected ownership/state: %+v", response.Status)
	}
}
