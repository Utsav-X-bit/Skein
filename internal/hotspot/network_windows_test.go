//go:build windows

package hotspot

import (
	"context"
	"testing"
	"time"

	"github.com/Utsav-X-bit/skein/internal/winps"
)

func TestHotspotNetworkUsesICSAddressInsteadOfDescription(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	const testScript = `
function Adapter($name,$index,$guid,$description,$status='Up',$type=71) {
    @{Name=$name;ifIndex=$index;InterfaceGuid=$guid;InterfaceDescription=$description;Status=$status;InterfaceType=$type}
}
function Network($index,$address,$length=24) { @{InterfaceIndex=$index;IPAddress=$address;PrefixLength=$length} }
$uplink=Adapter 'Wi-Fi' 4 '{uplink}' 'Intel Wi-Fi 7 BE200'
$hotspot=Adapter 'Local Area Connection* 3' 10 '{hotspot}' 'Intel Wi-Fi 7 BE200'
$cases=@(
    (Find-SkeinHotspotNetwork @($uplink,$hotspot) @((Network 4 '192.168.1.6'),(Network 10 '192.168.137.1')) '{uplink}' '192.168.137.1' $true),
    (Find-SkeinHotspotNetwork @($uplink,$hotspot) @((Network 10 '172.20.16.1' 20)) '{uplink}' '172.20.16.1' $true),
    (Find-SkeinHotspotNetwork @($uplink) @((Network 4 '192.168.137.1')) '{uplink}' '192.168.137.1' $true),
    (Find-SkeinHotspotNetwork @($hotspot,(Adapter 'Other Wi-Fi' 11 '{other}' 'Other')) @((Network 10 '192.168.137.1'),(Network 11 '192.168.137.1')) '{uplink}' '192.168.137.1' $true),
    (Find-SkeinHotspotNetwork @($hotspot) @((Network 10 '192.168.137.1')) '{uplink}' '192.168.137.1' $false),
    (Find-SkeinHotspotNetwork @((Adapter 'Down hotspot' 10 '{hotspot}' 'Intel' 'Disconnected')) @((Network 10 '192.168.137.1')) '{uplink}' '192.168.137.1' $true),
    (Find-SkeinHotspotNetwork @((Adapter 'Ethernet' 10 '{ethernet}' 'Ethernet' 'Up' 6)) @((Network 10 '192.168.137.1')) '{uplink}' '192.168.137.1' $true),
    (Find-SkeinHotspotNetwork @($hotspot) @((Network 10 '192.168.137.1')) '{uplink}' '' $true)
)
ConvertTo-Json -InputObject $cases -Compress
`
	var results []Status
	if err := winps.Run(ctx, networkScript+testScript, nil, &results); err != nil {
		t.Fatal(err)
	}
	if len(results) != 8 {
		t.Fatalf("got %d scenarios", len(results))
	}
	for i, want := range []string{"192.168.137.0/24", "172.20.16.0/20"} {
		if results[i].Interface != "Local Area Connection* 3" || results[i].Prefix != want {
			t.Fatalf("case %d: %+v", i, results[i])
		}
	}
	for i := 2; i < len(results); i++ {
		if results[i].Interface != "" || results[i].Prefix != "" {
			t.Fatalf("ambiguous/inactive case %d selected a network: %+v", i, results[i])
		}
	}
}
