#Requires -RunAsAdministrator
param(
    [ValidateSet('Run','Worker','Restore')][string]$Mode = 'Run',
    [ValidateRange(5,90)][int]$Seconds = 30,
    [Parameter(Mandatory=$true)][string]$ReportDirectory
)
$ErrorActionPreference='Stop'
$reportPath=Join-Path $ReportDirectory 'report.json'
$windowsPS=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
. (Join-Path $PSScriptRoot 'Process.ps1')
function Save-Report { $script:report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $reportPath -Encoding UTF8 }
function Get-TetheringManager {
    [Windows.Networking.Connectivity.NetworkInformation,Windows.Networking.Connectivity,ContentType=WindowsRuntime] > $null
    [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime] > $null
    $profile=[Windows.Networking.Connectivity.NetworkInformation]::GetInternetConnectionProfile()
    if ($null -eq $profile) { throw 'No internet uplink profile is available for restoring the original hotspot.' }
    [Windows.Networking.NetworkOperators.NetworkOperatorTetheringManager]::CreateFromConnectionProfile($profile)
}
function Wait-TetheringOperation($operation) {
    Add-Type -AssemblyName System.Runtime.WindowsRuntime
    $method=[System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {$_.Name -eq 'AsTask' -and $_.IsGenericMethod -and $_.GetGenericArguments().Count -eq 1 -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'} | Select-Object -First 1
    $type=[Windows.Networking.NetworkOperators.NetworkOperatorTetheringOperationResult,Windows.Networking.NetworkOperators,ContentType=WindowsRuntime]
    $task=$method.MakeGenericMethod($type).Invoke($null,@($operation))
    if (-not $task.Wait(12000)) { throw 'Windows did not complete its hotspot operation in 12 seconds.' }
    $result=$task.GetAwaiter().GetResult()
    if ($result.Status.ToString() -ne 'Success') { throw ('Windows hotspot operation: '+$result.Status.ToString()) }
}
function Invoke-Native([string]$Executable,[string[]]$Arguments) {
    $info=New-Object System.Diagnostics.ProcessStartInfo
    $info.FileName=$Executable
    $info.Arguments=($Arguments | ForEach-Object {'"'+$_.Replace('"','\"')+'"'}) -join ' '
    $info.UseShellExecute=$false; $info.CreateNoWindow=$true
    $info.RedirectStandardOutput=$true; $info.RedirectStandardError=$true
    $process=New-Object System.Diagnostics.Process; $process.StartInfo=$info
    try {
        $null=$process.Start(); $output=$process.StandardOutput.ReadToEndAsync(); $errors=$process.StandardError.ReadToEndAsync()
        if (-not $process.WaitForExit(20000)) { $process.Kill(); throw ('Timed out: '+$Executable) }
        $text=$output.Result+$errors.Result
        if ($process.ExitCode -ne 0) { throw $text }
        return $text
    } finally { $process.Dispose() }
}
if ($Mode -eq 'Run') {
    if (@(Get-NetIPAddress -AddressFamily IPv4 -IPAddress '10.144.144.1' -ErrorAction SilentlyContinue).Count -ne 1) { throw 'Skein mesh address 10.144.144.1 is absent. Start Skein and connect the mesh before testing; the hotspot has not been changed.' }
    if (Test-Path -LiteralPath $ReportDirectory) { throw 'Use a new report directory for each probe.' }
    $null=New-Item -ItemType Directory -Path $ReportDirectory
    $worker=$null
    try {
        $worker=Start-ProbeProcess $windowsPS @('-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-File',('"'+$PSCommandPath+'"'),'-Mode','Worker','-Seconds',$Seconds,'-ReportDirectory',('"'+$ReportDirectory+'"')) (Join-Path $ReportDirectory 'worker-out.txt') (Join-Path $ReportDirectory 'worker-error.txt')
        if (-not $worker.WaitForExit(1000*($Seconds+45))) { $worker.Kill(); $worker.WaitForExit(); throw 'Prototype worker timed out. Running independent restoration.' }
    } finally {
        # Separate process: recovery still runs after a worker crash or timeout.
        $restore=Start-ProbeProcess $windowsPS @('-NoProfile','-NonInteractive','-ExecutionPolicy','Bypass','-File',('"'+$PSCommandPath+'"'),'-Mode','Restore','-ReportDirectory',('"'+$ReportDirectory+'"')) (Join-Path $ReportDirectory 'restore-out.txt') (Join-Path $ReportDirectory 'restore-error.txt')
        if (-not $restore.WaitForExit(35000)) { $restore.Kill(); throw ('Restoration timed out. Run this script with -Mode Restore -ReportDirectory "'+$ReportDirectory+'" in Administrator PowerShell.') }
        if ($restore.ExitCode -ne 0) { throw ('Restoration failed; see '+(Join-Path $ReportDirectory 'restore-error.txt')) }
    }
    if ($worker.ExitCode -ne 0) { throw ('Prototype failed; original hotspot restoration succeeded. See '+$reportPath) }
    Write-Host ('Probe and restoration finished: '+$reportPath)
    exit
}
if ($Mode -eq 'Restore') {
    if (-not (Test-Path -LiteralPath $reportPath)) { exit }
    $loaded=Get-Content -LiteralPath $reportPath -Raw | ConvertFrom-Json
    $report=[ordered]@{}
    foreach ($property in $loaded.PSObject.Properties) { $report[$property.Name]=$property.Value }
    $restoreErrors=@()
    try {
        if ($report.group) { Get-NetFirewallRule -Group $report.group -ErrorAction SilentlyContinue | Remove-NetFirewallRule }
    } catch { $restoreErrors+=$_.Exception.Message }
    foreach ($old in $report.interfaces) {
        try {
            $adapter=Get-NetAdapter -InterfaceIndex $old.index -IncludeHidden -ErrorAction SilentlyContinue
            if ($null -ne $adapter -and [string]$adapter.InterfaceGuid -eq $old.guid) {
                Set-NetIPInterface -InterfaceIndex $old.index -AddressFamily IPv4 -Forwarding $old.forward -WeakHostReceive $old.receive -WeakHostSend $old.send
            }
        } catch { $restoreErrors+=$_.Exception.Message }
    }
    if ($report.restoreHotspot) {
        try {
            $manager=Get-TetheringManager
            if ($manager.TetheringOperationalState.ToString() -ne 'On') { Wait-TetheringOperation ($manager.StartTetheringAsync()) }
            Start-Sleep -Seconds 3
            $report.restoredHotspot=$manager.TetheringOperationalState.ToString()
            if ($report.restoredHotspot -ne 'On') { throw 'Original Windows hotspot did not stay on after restoration.' }
        } catch { $restoreErrors+=$_.Exception.Message }
    }
    if ($report.filterAdded) {
        $pktmon=Join-Path $env:SystemRoot 'System32\pktmon.exe'
        try {
            if ($report.captureStarted) {
                $null=Invoke-Native $pktmon @('stop')
                $report.captureStarted=$false; Save-Report
            }
        } catch { $restoreErrors+=$_.Exception.Message }
        try {
            $null=Invoke-Native $pktmon @('filter','remove',$report.filterName)
            $report.filterAdded=$false; Save-Report
        } catch { $restoreErrors+=$_.Exception.Message }
    }
    $report.restoreErrors=$restoreErrors
    $report.restoredUtc=[DateTime]::UtcNow.ToString('o'); Save-Report
    if ($restoreErrors.Count) { throw ($restoreErrors -join "`n") }
    $etl=Join-Path $ReportDirectory 'packets.etl'
    if (Test-Path -LiteralPath $etl) { $null=Invoke-Native (Join-Path $env:SystemRoot 'System32\pktmon.exe') @('etl2txt',$etl,'--out',(Join-Path $ReportDirectory 'packets.txt'),'--verbose') }
    exit
}
$report=[ordered]@{stage='compiling';startedUtc=[DateTime]::UtcNow.ToString('o');restoreHotspot=$false;interfaces=@();samples=@();filterAdded=$false;captureStarted=$false;filterName=('SkeinNativeAP-'+[Guid]::NewGuid().ToString('N').Substring(0,8));group=('Skein hotspot prototype '+[Guid]::NewGuid().ToString('N'))}
Save-Report
$accessPoint=$null
try {
    . (Join-Path $PSScriptRoot 'Compile-LegacyAccessPoint.ps1')
    if (@(Get-NetIPAddress -AddressFamily IPv4 -IPAddress '10.144.144.1' -ErrorAction SilentlyContinue).Count -ne 1) { throw 'The Skein mesh address is absent. No hotspot changes have been made.' }
    $manager=Get-TetheringManager
    if ($manager.TetheringOperationalState.ToString() -ne 'On') { throw 'Start the existing Windows hotspot before running this replacement probe.' }
    $credentials=$manager.GetCurrentAccessPointConfiguration()
    # Snapshot before stopping Mobile Hotspot, which itself changes forwarding.
    foreach ($address in @(Get-NetIPAddress -AddressFamily IPv4 -IPAddress '192.168.137.1' -ErrorAction SilentlyContinue)) {
        $iface=Get-NetIPInterface -InterfaceIndex $address.InterfaceIndex -AddressFamily IPv4
        $adapter=Get-NetAdapter -InterfaceIndex $address.InterfaceIndex -IncludeHidden
        $report.interfaces+=@{index=$address.InterfaceIndex;guid=[string]$adapter.InterfaceGuid;forward=$iface.Forwarding.ToString();receive=$iface.WeakHostReceive.ToString();send=$iface.WeakHostSend.ToString()}
    }
    Save-Report
    # Capture only the mesh-address pings, never Wi-Fi credentials.
    $pktmon=Join-Path $env:SystemRoot 'System32\pktmon.exe'
    if ((Invoke-Native $pktmon @('status')) -notmatch '(?i)not running') { throw 'An existing packet capture is active; leaving it untouched.' }
    if ((Invoke-Native $pktmon @('filter','list')) -notmatch '(?is)\A\s*(?:No filters\.?|Packet Filters:\s*None)\s*\z') { throw 'Existing packet filters found; leaving them untouched.' }
    $null=Invoke-Native $pktmon @('filter','add',$report.filterName,'-t','ICMP','-i','10.144.144.1')
    $report.filterAdded=$true; Save-Report
    $null=Invoke-Native $pktmon @('start','--capture','--comp','all','--pkt-size','128','--file-name',(Join-Path $ReportDirectory 'packets.etl'),'--file-size','8','--log-mode','circular')
    $report.captureStarted=$true; $report.stage='baseline'; Save-Report
    Start-Sleep -Seconds 3
    $report.restoreHotspot=$true; $report.stage='stopping mobile hotspot'; Save-Report
    Wait-TetheringOperation ($manager.StopTetheringAsync())
    Start-Sleep -Seconds 2
    $accessPoint=New-Object Skein.HotspotPrototype.LegacyAccessPoint
    $report.stage='starting direct AP'; Save-Report
    $accessPoint.Start($credentials.Ssid,$credentials.Passphrase)
    $configured=@{}
    for ($second=0; $second -lt $Seconds; $second++) {
        Start-Sleep -Seconds 1
        $status=$accessPoint.Status
        $addresses=@(Get-NetIPAddress -AddressFamily IPv4 | Where-Object {$_.IPAddress -eq '192.168.137.1'} | Select-Object InterfaceAlias,InterfaceIndex,IPAddress,PrefixLength)
        foreach ($address in $addresses) {
            $index=$address.InterfaceIndex
            if (-not $configured.ContainsKey($index)) {
                if (@($report.interfaces | Where-Object {$_.index -eq $index}).Count -eq 0) {
                    $iface=Get-NetIPInterface -InterfaceIndex $index -AddressFamily IPv4
                    $adapter=Get-NetAdapter -InterfaceIndex $index -IncludeHidden
                    $report.interfaces+=@{index=$index;guid=[string]$adapter.InterfaceGuid;forward=$iface.Forwarding.ToString();receive=$iface.WeakHostReceive.ToString();send=$iface.WeakHostSend.ToString()}
                    Save-Report
                }
                Set-NetIPInterface -InterfaceIndex $index -AddressFamily IPv4 -Forwarding Enabled -WeakHostReceive Enabled -WeakHostSend Enabled
                $null=New-NetFirewallRule -DisplayName 'Skein prototype mesh input' -Group $report.group -InterfaceAlias $address.InterfaceAlias -Direction Inbound -Action Allow -RemoteAddress '192.168.137.0/24' -LocalAddress '10.144.144.0/24' -Profile Any
                $null=New-NetFirewallRule -DisplayName 'Skein prototype gateway ping' -Group $report.group -InterfaceAlias $address.InterfaceAlias -Direction Inbound -Action Allow -RemoteAddress '192.168.137.0/24' -LocalAddress '192.168.137.1' -Protocol ICMPv4 -IcmpType 8 -Profile Any
                $configured[$index]=$true
            }
        }
        $report.stage='direct AP running'
        $report.samples+=@{utc=[DateTime]::UtcNow.ToString('o');status=$status;clients=$accessPoint.ClientCount;endpoints=$accessPoint.Endpoints;error=$accessPoint.LastError;addresses=$addresses}
        Save-Report
        if ($status -eq 'Aborted' -or $status -eq 'Stopped') { throw ('Direct AP stopped: '+$accessPoint.LastError) }
    }
    $report.stage='probe complete'; Save-Report
} catch {
    $report.error=$_.Exception.Message; $report.stage='failed'; Save-Report
    throw
} finally {
    if ($null -ne $accessPoint) { $accessPoint.Dispose() }
}
