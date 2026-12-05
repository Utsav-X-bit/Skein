function Find-SkeinHotspotNetwork {
    param($Adapters, $Networks, [string]$UplinkID, [string]$ScopeAddress, [bool]$Running)
    $empty = @{ interface=''; prefix=''; reason='' }
    if (-not $Running) { return $empty }
    $scopeIP = $null
    if (-not [System.Net.IPAddress]::TryParse($ScopeAddress, [ref]$scopeIP) -or $scopeIP.AddressFamily -ne [System.Net.Sockets.AddressFamily]::InterNetwork) {
        $empty.reason = 'Windows has not reported its ICS private IPv4 address yet. Refresh after the hotspot finishes starting.'
        return $empty
    }
    $scopeAddress = $scopeIP.ToString()
    $uplink = $UplinkID.Trim('{}')
    # Wi-Fi Direct ports may use the physical Intel description and flags.
    # Match the actual ICS address, not an English name or a default subnet.
    $matches = @(foreach ($adapter in $Adapters) {
        if ($adapter.Status -ne 'Up' -or [int]$adapter.InterfaceType -ne 71) { continue }
        if ($uplink -and ([string]$adapter.InterfaceGuid).Trim('{}') -eq $uplink) { continue }
        foreach ($network in $Networks) {
            if ([int]$network.InterfaceIndex -eq [int]$adapter.ifIndex -and $network.IPAddress -eq $scopeAddress) {
                if ([int]$network.PrefixLength -ge 1 -and [int]$network.PrefixLength -le 32) {
                    @{ interface=[string]$adapter.Name; address=$scopeAddress; length=[int]$network.PrefixLength }
                }
            }
        }
    })
    if ($matches.Count -ne 1) {
        $empty.reason = if ($matches.Count -gt 1) { 'Multiple active Wi-Fi interfaces match the Windows ICS address. Mesh sharing is disabled until the conflict is resolved.' } else { 'The hotspot is on, but its Windows ICS address is not assigned to an active Wi-Fi interface yet. Refresh to detect the network.' }
        return $empty
    }
    $match = $matches[0]
    $bytes = [System.Net.IPAddress]::Parse($match.address).GetAddressBytes()
    for ($i=0; $i -lt 4; $i++) {
        $bits = [Math]::Max(0,[Math]::Min(8,$match.length - 8*$i))
        $mask = 256 - [Math]::Pow(2,8-$bits)
        $bytes[$i] = $bytes[$i] -band [int]$mask
    }
    return @{ interface=$match.interface; prefix=([System.Net.IPAddress]::new($bytes)).ToString() + '/' + $match.length; reason='' }
}
