[Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] > $null
[Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] > $null
Add-Type -AssemblyName System.Runtime.WindowsRuntime
function Await($operation, $resultType) {
    $method = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetGenericArguments().Count -eq 1 -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1' } | Select-Object -First 1
    $task = $method.MakeGenericMethod($resultType).Invoke($null, @($operation))
    $task.GetAwaiter().GetResult()
}
$profile = [Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
if ($null -eq $profile) { throw 'Windows has no active internet connection profile. Connect an uplink, then retry.' }
$capability = [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::GetTetheringCapabilityFromConnectionProfile($profile)
if ($capability.ToString() -ne 'Enabled') {
    $reason = switch ($capability.ToString()) {
        'DisabledBySystemCapability' { 'Windows reports that this PC cannot create a hotspot through the app. Check Wi-Fi hardware and drivers, or try Windows hotspot settings.' }
        'DisabledByGroupPolicy' { 'Hotspots are disabled by your Windows organization policy.' }
        'DisabledByHardwareLimitation' { 'The Wi-Fi adapter does not support a Windows hotspot.' }
        default { 'Windows hotspot control is unavailable: ' + $capability.ToString() }
    }
    @{ supported=$false; state='unsupported'; reason=$reason; clients=@() } | ConvertTo-Json -Compress
    exit
}
$manager = [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($profile)
if ($inputData.action -eq 'start') {
    if ($manager.TetheringOperationalState.ToString() -ne 'Off') { throw 'Turn off the existing Windows hotspot before starting a Skein hotspot.' }
    $configuration = $manager.GetCurrentAccessPointConfiguration()
    $configuration.Ssid = $inputData.name
    $configuration.Passphrase = $inputData.password
    # ConfigureAccessPointAsync returns IAsyncAction, not IAsyncOperation<T>.
    $action = $manager.ConfigureAccessPointAsync($configuration)
    $asTask = [System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object { $_.Name -eq 'AsTask' -and -not $_.IsGenericMethod -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncAction' } | Select-Object -First 1
    $task = $asTask.Invoke($null, @($action)); $task.GetAwaiter().GetResult()
    $result = Await ($manager.StartTetheringAsync()) ([Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime])
    if ($result.Status.ToString() -ne 'Success') { throw ('Windows could not start the hotspot: ' + $result.Status.ToString()) }
    # Success acknowledges the request, not a durable access point. SharedAccess
    # can crash a few seconds later, so do not report a transient On as success.
    $deadline = [DateTime]::UtcNow.AddSeconds(6)
    do {
        $sharing = Get-Service -Name SharedAccess -ErrorAction Stop
        if ($manager.TetheringOperationalState.ToString() -ne 'On' -or $sharing.Status.ToString() -ne 'Running') {
            throw ('Windows stopped the hotspot after accepting the start request. Internet Connection Sharing (SharedAccess) is ' + $sharing.Status.ToString() + '. Check Windows Mobile hotspot settings and the Windows Application/System event logs; mesh access has not been enabled.')
        }
        Start-Sleep -Milliseconds 300
    } while ([DateTime]::UtcNow -lt $deadline)
}
if ($inputData.action -eq 'stop') {
    $result = Await ($manager.StopTetheringAsync()) ([Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime])
    if ($result.Status.ToString() -ne 'Success') { throw ('Windows could not stop the hotspot: ' + $result.Status.ToString()) }
}
$clients = @($manager.GetTetheringClients() | ForEach-Object { @{ mac=$_.MacAddress; hostname=(@($_.HostNames | ForEach-Object { $_.DisplayName }) -join ', ') } })
$hotspotState = $manager.TetheringOperationalState.ToString().ToLowerInvariant()
$adapters = @(Get-NetAdapter -IncludeHidden | Where-Object { $_.InterfaceType -eq 71 })
$networks = @(Get-NetIPAddress -AddressFamily IPv4 -ErrorAction Stop)
$scope = Get-ItemProperty -LiteralPath 'HKLM:\SYSTEM\CurrentControlSet\Services\SharedAccess\Parameters' -Name ScopeAddress -ErrorAction SilentlyContinue
$uplinkID = if ($profile.NetworkAdapter) { $profile.NetworkAdapter.NetworkAdapterId.ToString() } else { '' }
$network = Find-SkeinHotspotNetwork -Adapters $adapters -Networks $networks -UplinkID $uplinkID -ScopeAddress ([string]$scope.ScopeAddress) -Running ($hotspotState -eq 'on')
@{ supported=$true; state=$hotspotState; name=$manager.GetCurrentAccessPointConfiguration().Ssid; clients=$clients; interface=$network.interface; prefix=$network.prefix; reason=$network.reason } | ConvertTo-Json -Depth 5 -Compress
