$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
[Console]::InputEncoding=New-Object Text.UTF8Encoding($false)
[Console]::OutputEncoding=New-Object Text.UTF8Encoding($false)
$ap=$null; $ssid=''
function Write-Response($value) { [Console]::Out.WriteLine((ConvertTo-Json -InputObject $value -Depth 6 -Compress)); [Console]::Out.Flush() }
function Get-MobileState {
    try {
        [Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] > $null
        [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] > $null
        $profile=[Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
        if ($null -eq $profile) { return 'Off' }
        return ([Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($profile)).TetheringOperationalState.ToString()
    } catch { return 'Unknown' }
}
function Get-UplinkID {
    try {
        $profile=[Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
        if ($null -ne $profile -and $null -ne $profile.NetworkAdapter) { return $profile.NetworkAdapter.NetworkAdapterId.ToString().Trim('{}') }
    } catch {}
    return ''
}
function Get-NativeStatus {
    $s=@{supported=$true;state='off';managed=($null -ne $script:ap);name=$script:ssid;clients=@();interface='';prefix='';reason='Mesh-only hotspot. Internet sharing is not provided.'}
    if ((Get-MobileState) -eq 'On') {
        $s.state=if ($s.managed) { 'error' } else { 'external' }
        $s.reason='Windows Mobile Hotspot is running. Turn it off in Windows settings before using the Skein mesh hotspot.'
        return $s
    }
    if ($null -eq $script:ap) { return $s }
    $state=$script:ap.Status
    if ($state -ne 'Started') {
        $s.state='error';$s.reason='The native mesh hotspot stopped. Stop it here and retry. '+$script:ap.LastError
        return $s
    }
    $s.state='on'
    $clients=@($script:ap.Snapshot())
    # Connection-derived adapter IDs prevent selecting an uplink or an unrelated
    # virtual port. The first client establishes the native group/IP interface.
    if ($clients.Count -eq 0) { $s.reason='Join this Wi-Fi network from a device, then enable mesh access when its subnet appears. Keep Skein running in the tray.';return $s }
    $ids=@($clients | ForEach-Object {if ($_.AdapterID) {$_.AdapterID.Trim('{}')}} | Select-Object -Unique)
    $locals=@($clients | ForEach-Object {$_.LocalAddress} | Select-Object -Unique)
    $uplink=Get-UplinkID
    # Some WinRT HostName objects omit IPInformation. In that case resolve the
    # connection's actual local IP and require one active non-uplink wireless
    # interface. Ambiguity still disables sharing instead of guessing.
    $adapters=@(Get-NetAdapter -IncludeHidden | Where-Object {$_.Status -eq 'Up' -and $_.InterfaceType -eq 71 -and ([string]$_.InterfaceGuid).Trim('{}') -ne $uplink -and ($ids.Count -eq 0 -or $ids -contains ([string]$_.InterfaceGuid).Trim('{}'))})
    $networks=@(Get-NetIPAddress -AddressFamily IPv4 -ErrorAction Stop)
    $matches=@(foreach ($adapter in $adapters) {
        foreach ($network in $networks) {
            if ($network.InterfaceIndex -eq $adapter.ifIndex -and $locals -contains $network.IPAddress -and $network.IPAddress -eq '192.168.137.1' -and $network.PrefixLength -eq 24) {
                @{name=[string]$adapter.Name;index=[int]$adapter.ifIndex}
            }
        }
    })
    if ($matches.Count -eq 1) {
        $s.interface=$matches[0].name;$s.prefix='192.168.137.0/24'
    } else { $s.reason='The client connection has not reported one unambiguous 192.168.137.0/24 hotspot interface yet. Refresh to check again.' }
    $s.clients=@(foreach ($client in $clients) {
        $mac=''
        if ($matches.Count -eq 1) {
            try { $neighbor=Get-NetNeighbor -AddressFamily IPv4 -InterfaceIndex $matches[0].index -IPAddress $client.Address -ErrorAction SilentlyContinue | Select-Object -First 1; if ($null -ne $neighbor) {$mac=[string]$neighbor.LinkLayerAddress} } catch {}
        }
        @{id=$client.ID;mac=$mac;hostname=$(if($client.Name){$client.Name}else{$client.Address});ip=$client.Address}
    })
    if ($script:ap.LastError) { $s.reason=$script:ap.LastError }
    return $s
}
try {
    $initial=[Console]::In.ReadLine() | ConvertFrom-Json
    Add-Type -AssemblyName System.Runtime.WindowsRuntime
    $refs=@([System.WindowsRuntimeSystemExtensions].Assembly.Location)
    foreach ($name in @('System.Runtime','System.Threading.Tasks','System.Runtime.InteropServices.WindowsRuntime')) {
        $refs+=[Reflection.Assembly]::Load(($name+', Version=4.0.0.0, Culture=neutral, PublicKeyToken=b03f5f7f11d50a3a')).Location
    }
    foreach ($name in @('Windows.Foundation','Windows.Devices','Windows.Security','Windows.Networking')) { $refs+=(Join-Path $env:SystemRoot ('System32\WinMetadata\'+$name+'.winmd')) }
    $compiler=New-Object Microsoft.CSharp.CSharpCodeProvider
    try {
        $parameters=New-Object CodeDom.Compiler.CompilerParameters
        $parameters.GenerateInMemory=$true
        foreach ($reference in (@('System.dll','System.Core.dll')+$refs)) {$null=$parameters.ReferencedAssemblies.Add($reference)}
        $result=$compiler.CompileAssemblyFromSource($parameters,[string]$initial.source)
        if ($result.Errors.HasErrors) { throw 'The Windows native hotspot component could not compile on this PC.' }
        $null=$result.CompiledAssembly
    } finally { $compiler.Dispose() }
    [Windows.Devices.WiFiDirect.WiFiDirectAdvertisementPublisher,Windows.Devices.WiFiDirect,ContentType=WindowsRuntime] > $null
    $availability=New-Object Windows.Devices.WiFiDirect.WiFiDirectAdvertisementPublisher
    $null=$availability.Status
    $availability=$null
    Write-Response @{ready=$true}
    while ($null -ne ($line=[Console]::In.ReadLine())) {
        try {
            $request=$line | ConvertFrom-Json
            switch ($request.action) {
                'status' { Write-Response @{status=(Get-NativeStatus)} }
                'start' {
                    if ($null -ne $ap) { throw 'Stop the existing Skein hotspot before starting another one.' }
                    if ((Get-MobileState) -eq 'On') { throw 'Turn off Windows Mobile Hotspot in Windows settings before starting the Skein mesh hotspot.' }
                    if ([Text.Encoding]::UTF8.GetByteCount([string]$request.name) -lt 1 -or [Text.Encoding]::UTF8.GetByteCount([string]$request.name) -gt 32 -or $request.password.Length -lt 8 -or $request.password.Length -gt 63) { throw 'Invalid hotspot name or password.' }
                    $ap=New-Object Skein.NativeHotspot.AccessPoint
                    try {
                        $ap.Start([string]$request.name,[string]$request.password)
                        $deadline=[DateTime]::UtcNow.AddSeconds(10)
                        while ($ap.Status -eq 'Created' -and [DateTime]::UtcNow -lt $deadline) { Start-Sleep -Milliseconds 200 }
                        if ($ap.Status -ne 'Started') { throw ('Windows could not start the native mesh hotspot: '+$ap.LastError) }
                        $ssid=[string]$request.name
                    } catch {
                        $failure=$_.Exception.Message
                        $ap.Dispose();$ap=$null;$ssid=''
                        throw $failure
                    } finally { $request.password=$null }
                    Write-Response @{status=(Get-NativeStatus)}
                }
                'stop' {
                    if ($null -ne $ap) {$ap.Dispose();$ap=$null};$ssid=''
                    Write-Response @{status=(Get-NativeStatus)}
                }
                default { throw 'Unknown native hotspot operation.' }
            }
        } catch { Write-Response @{error=$_.Exception.Message} }
    }
} catch { Write-Response @{error=$_.Exception.Message} }
finally { if ($null -ne $ap) { $ap.Dispose() } }
