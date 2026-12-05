# No elevation: execute the real Restore branch with mocked networking APIs.
$ErrorActionPreference='Stop'
$tokens=$null; $errors=$null
$ast=[System.Management.Automation.Language.Parser]::ParseFile((Join-Path $PSScriptRoot 'Invoke-LegacyAccessPointProbe.ps1'),[ref]$tokens,[ref]$errors)
if ($errors.Count) { throw ($errors | Out-String) }
$branch=$ast.Find({param($node) $node -is [System.Management.Automation.Language.IfStatementAst] -and $node.Clauses[0].Item1.Extent.Text -eq '$Mode -eq ''Restore'''},$true)
if ($null -eq $branch) { throw 'Restore branch not found.' }
$body=$branch.Clauses[0].Item2.Extent.Text
$body=$body.Substring(1,$body.Length-2) -replace '(?m)^\s*exit\s*$','return'
$restore=[ScriptBlock]::Create($body)
function Save-Report { $report | ConvertTo-Json -Depth 8 | Set-Content -LiteralPath $reportPath }
function Get-NetFirewallRule {
    param($Group,$ErrorAction)
    if ($scenario -eq 'firewall-failure') { throw 'fixture firewall removal failure' }
    return 'fixture rule'
}
function Remove-NetFirewallRule { param([Parameter(ValueFromPipeline=$true)]$InputObject); process {} }
function Get-NetAdapter {
    param($InterfaceIndex,[switch]$IncludeHidden,$ErrorAction)
    @{InterfaceGuid=$(if ($scenario -eq 'different-adapter') { 'replacement-guid' } else { 'original-guid' })}
}
function Set-NetIPInterface {
    param($InterfaceIndex,$AddressFamily,$Forwarding,$WeakHostReceive,$WeakHostSend)
    $script:changes+=@{index=$InterfaceIndex;forward=$Forwarding;receive=$WeakHostReceive;send=$WeakHostSend}
}
function Get-TetheringManager { return $script:manager }
function Wait-TetheringOperation { param($operation); $script:manager.TetheringOperationalState='On' }
function Start-Sleep { param($Seconds) }
function Invoke-Native {
    param($Executable,$Arguments)
    $script:nativeCalls+=($Arguments -join ' ')
    if ($scenario -eq 'capture-stop-failure' -and $Arguments[0] -eq 'stop') { throw 'fixture stop failure' }
    return ''
}
$fixtureRoot=Join-Path ([IO.Path]::GetTempPath()) ('skein-recovery-'+[Guid]::NewGuid().ToString('N'))
$null=New-Item -ItemType Directory -Path $fixtureRoot
try {
    foreach ($scenario in @('normal','firewall-failure','different-adapter','capture-stop-failure','no-hotspot-change')) {
        $ReportDirectory=$fixtureRoot
        $reportPath=Join-Path $fixtureRoot 'report.json'
        $script:changes=@();$script:nativeCalls=@();$script:restorationAttempts=0
        $script:manager=[pscustomobject]@{TetheringOperationalState='Off'}
        $script:manager | Add-Member ScriptMethod StartTetheringAsync {$script:restorationAttempts++;return 'fixture operation'}
        @{restoreHotspot=($scenario -ne 'no-hotspot-change');filterAdded=$true;captureStarted=$true;filterName='fixture-owned-filter';group='fixture-owned-group';interfaces=@(@{index=10;guid='original-guid';forward='Disabled';receive='Disabled';send='Enabled'})} | ConvertTo-Json -Depth 5 | Set-Content -LiteralPath $reportPath
        $threw=$false
        try { . $restore } catch { $threw=$true }
        $saved=Get-Content -LiteralPath $reportPath -Raw | ConvertFrom-Json
        $expectedError=$scenario -eq 'firewall-failure' -or $scenario -eq 'capture-stop-failure'
        if ($threw -ne $expectedError) { throw "$scenario : incorrect error handling" }
        if ($scenario -ne 'no-hotspot-change' -and ($script:restorationAttempts -ne 1 -or $saved.restoredHotspot -ne 'On')) { throw "$scenario : did not restore the original hotspot" }
        if ($scenario -eq 'no-hotspot-change' -and $script:restorationAttempts -ne 0) { throw 'Changed an originally untouched hotspot' }
        if ($scenario -eq 'different-adapter') {
            if ($script:changes.Count -ne 0) { throw 'Modified a replacement adapter' }
        } else {
            if ($script:changes.Count -ne 1 -or $script:changes[0].forward -ne 'Disabled' -or $script:changes[0].receive -ne 'Disabled' -or $script:changes[0].send -ne 'Enabled') { throw "$scenario : failed to restore mixed adapter settings" }
        }
        if ($saved.filterAdded -or $script:nativeCalls -notcontains 'filter remove fixture-owned-filter') { throw "$scenario : did not remove the owned filter" }
        if ($scenario -eq 'capture-stop-failure' -and -not $saved.captureStarted) { throw 'Incorrectly claimed failed capture cleanup succeeded' }
        Write-Output ("PASS: "+$scenario)
    }
} finally {
    if (Test-Path -LiteralPath (Join-Path $fixtureRoot 'report.json')) { Remove-Item -LiteralPath (Join-Path $fixtureRoot 'report.json') }
    Remove-Item -LiteralPath $fixtureRoot
}
