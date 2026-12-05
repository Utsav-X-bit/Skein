#Requires -RunAsAdministrator
param([Parameter(Mandatory=$true)][string]$ReportPath)
$ErrorActionPreference = 'Stop'
$report = [ordered]@{ startedUtc=[DateTime]::UtcNow.ToString('o'); stage='starting'; errors=@() }
function Save-Report {
    $report | ConvertTo-Json -Depth 7 | Set-Content -LiteralPath $ReportPath -Encoding UTF8
}
try {
    $report.stage='ICS COM mappings'; Save-Report
    $sharing=New-Object -ComObject HNetCfg.HNetShare
    $report.connections=@(foreach ($connection in $sharing.EnumEveryConnection) {
        $properties=$sharing.NetConnectionProps($connection)
        $configuration=$sharing.INetSharingConfigurationForINetConnection($connection)
        $type=$null
        if ($configuration.SharingEnabled) { $type=[int]$configuration.SharingConnectionType }
        @{ name=[string]$properties.Name; guid=[string]$properties.Guid; enabled=[bool]$configuration.SharingEnabled; type=$type }
    })
    $report.stage='native hotspot'; Save-Report
    [Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] > $null
    [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] > $null
    $profile=[Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
    if ($null -ne $profile) {
        $manager=[Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($profile)
        $report.hotspot=@{state=$manager.TetheringOperationalState.ToString();clients=$manager.GetTetheringClients().Count;uplinkGuid=$profile.NetworkAdapter.NetworkAdapterId.ToString()}
    }
    $report.stage='adapter configuration'; Save-Report
    $report.adapters=@(Get-NetAdapter -IncludeHidden | Select-Object Name,InterfaceGuid,ifIndex,Status)
    $report.addresses=@(Get-NetIPAddress -AddressFamily IPv4 | Select-Object InterfaceAlias,InterfaceIndex,IPAddress,PrefixLength)
    $report.interfaces=@(Get-NetIPInterface -AddressFamily IPv4 | Select-Object InterfaceAlias,InterfaceIndex,Forwarding,WeakHostReceive,WeakHostSend)
    $report.routes=@(Get-NetRoute -AddressFamily IPv4 | Where-Object {$_.DestinationPrefix -eq '0.0.0.0/0' -or $_.DestinationPrefix -like '10.144.*'} | Select-Object DestinationPrefix,InterfaceAlias,NextHop,RouteMetric)
    $report.stage='existing NAT'; Save-Report
    try { $report.nat=@(Get-NetNat | Select-Object Name,InternalIPInterfaceAddressPrefix,ExternalIPInterfaceAddressPrefix) } catch { $report.natError=$_.Exception.Message }
    $report.stage='complete'
} catch {
    $report.errors += $_.Exception.Message
    $report.stage='failed'
} finally {
    $report.finishedUtc=[DateTime]::UtcNow.ToString('o')
    Save-Report
}
if ($report.stage -ne 'complete') { exit 1 }
