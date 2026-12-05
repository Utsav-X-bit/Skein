$ErrorActionPreference='Stop'
. (Join-Path $PSScriptRoot 'Process.ps1')
$windowsPS=Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
$folder=Join-Path ([IO.Path]::GetTempPath()) ('skein-process-'+[Guid]::NewGuid().ToString('N'))
$null=New-Item -ItemType Directory -Path $folder
try {
    foreach ($expected in @(0,7)) {
        $process=Start-ProbeProcess $windowsPS @('-NoProfile','-NonInteractive','-Command',('exit '+$expected)) (Join-Path $folder 'out.txt') (Join-Path $folder 'err.txt')
        try {
            if (-not $process.WaitForExit(10000)) { $process.Kill();throw 'Child did not exit.' }
            if ($null -eq $process.ExitCode -or $process.ExitCode -ne $expected) { throw ("Expected exit code $expected; got '"+$process.ExitCode+"'.") }
            Write-Output ("PASS: real child exit code "+$expected)
        } finally { $process.Dispose() }
    }
} finally {
    foreach ($name in @('out.txt','err.txt')) { if (Test-Path -LiteralPath (Join-Path $folder $name)) { Remove-Item -LiteralPath (Join-Path $folder $name) } }
    Remove-Item -LiteralPath $folder
}
