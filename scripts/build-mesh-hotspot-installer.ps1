param([switch]$SkipFrontend)
$ErrorActionPreference='Stop'
$repo=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
if ((& git -C $repo branch --show-current).Trim() -ne 'subnet') { throw 'Use the subnet branch for this build.' }
$stage=Join-Path $repo ('dist\mesh-hotspot-'+(Get-Date -Format 'yyyyMMdd-HHmmss'))
$null=New-Item -ItemType Directory -Path $stage
function Go-Build([string]$Directory,[string[]]$Arguments) {
    Push-Location $Directory
    try { & go build @Arguments;if($LASTEXITCODE -ne 0){throw ('Build failed: '+($Arguments -join ' '))} } finally { Pop-Location }
}
if (-not $SkipFrontend) {
    Push-Location (Join-Path $repo 'gui\frontend')
    try { & npm run build;if($LASTEXITCODE -ne 0){throw 'Frontend build failed.'} } finally { Pop-Location }
}
if (-not (Test-Path (Join-Path $repo 'gui\frontend\dist\index.html'))) {throw 'Frontend is not built.'}
# Keep the unrelated internet/custom-subnet CLI experiments in the workspace,
# but omit them from this release without changing the working copy.
$baseCLI=& git -C $repo show HEAD:internal/cli/cli.go
if($LASTEXITCODE -ne 0){throw 'Cannot read the committed CLI for the mesh-only overlay.'}
$utf8=New-Object Text.UTF8Encoding($false)
$backing=Join-Path $stage 'mesh-only-cli.txt'
[IO.File]::WriteAllText($backing,($baseCLI -join "`n")+"`n",$utf8)
$replace=@{}
$replace[(Join-Path $repo 'internal\cli\cli.go')]=$backing
$replace[(Join-Path $repo 'internal\cli\subnet.go')]=''
$replace[(Join-Path $repo 'internal\cli\subnet_test.go')]=''
$overlay=Join-Path $stage 'overlay.json'
[IO.File]::WriteAllText($overlay,(@{Replace=$replace}|ConvertTo-Json -Depth 4),$utf8)
$oldOS=$env:GOOS;$oldArch=$env:GOARCH;$oldCGO=$env:CGO_ENABLED
$syso=Join-Path $repo 'gui\wails_windows_amd64.syso'
$createdSyso=$false
try {
    $env:GOOS='windows';$env:GOARCH='amd64';$env:CGO_ENABLED='0'
    foreach($name in @('skeind','skein','skein-helper')) { Go-Build $repo @('-overlay',$overlay,'-trimpath','-ldflags=-w -s','-o',(Join-Path $stage ($name+'.exe')),('./cmd/'+$name)) }
    if(-not(Test-Path -LiteralPath $syso)) {
        Push-Location (Join-Path $repo 'gui\build')
        try { & wails3 generate syso -arch amd64 -icon windows/icon.ico -manifest windows/wails.exe.manifest -info windows/info.json -out $syso;if($LASTEXITCODE -ne 0){throw 'Windows resource generation failed.'};$createdSyso=$true } finally {Pop-Location}
    }
    Go-Build (Join-Path $repo 'gui') @('-overlay',$overlay,'-tags','production','-trimpath','-ldflags=-w -s -H windowsgui','-o',(Join-Path $stage 'skein-desktop.exe'),'.')
} finally {
    $env:GOOS=$oldOS;$env:GOARCH=$oldArch;$env:CGO_ENABLED=$oldCGO
    if($createdSyso -and (Test-Path -LiteralPath $syso)){Remove-Item -LiteralPath $syso}
}
$driver=Join-Path $stage 'wintun-verified'
$driverArchive=Join-Path $stage 'wintun-0.14.1.zip'
Invoke-WebRequest -Uri 'https://www.wintun.net/builds/wintun-0.14.1.zip' -OutFile $driverArchive
if((Get-FileHash -LiteralPath $driverArchive -Algorithm SHA256).Hash -ne '07C256185D6EE3652E09FA55C0B673E2624B565E02C4B9091C79CA7D2F24EF51'){throw 'Pinned Wintun checksum mismatch.'}
Expand-Archive -LiteralPath $driverArchive -DestinationPath $driver
$driverDLL=Join-Path $driver 'wintun\bin\amd64\wintun.dll'
$driverLicense=Join-Path $driver 'wintun\LICENSE.txt'
$nsis=(Get-Command makensis -ErrorAction Stop).Source
$installer=Join-Path $stage 'skein-hotspot-mesh-only-amd64-installer.exe'
Push-Location (Join-Path $repo 'gui\build\windows\nsis')
try {
    & $nsis /V2 ('-DARG_INSTALLER_OUTPUT='+$installer) ('-DARG_WAILS_AMD64_BINARY='+(Join-Path $stage 'skein-desktop.exe')) ('-DARG_SKEIND_BINARY='+(Join-Path $stage 'skeind.exe')) ('-DARG_SKEIN_HELPER_BINARY='+(Join-Path $stage 'skein-helper.exe')) ('-DARG_SKEIN_CLI_BINARY='+(Join-Path $stage 'skein.exe')) ('-DARG_WINTUN_DLL='+$driverDLL) ('-DARG_WINTUN_LICENSE='+$driverLicense) project.nsi
    if($LASTEXITCODE -ne 0){throw 'NSIS packaging failed.'}
} finally {Pop-Location}
$sum=(Get-FileHash -LiteralPath $installer -Algorithm SHA256).Hash.ToLowerInvariant()
[IO.File]::WriteAllText(($installer+'.sha256'),($sum+'  '+[IO.Path]::GetFileName($installer)+"`n"),$utf8)
[IO.File]::WriteAllText((Join-Path $stage 'BUILD.txt'),"Mesh-only native Wi-Fi Direct hotspot, 192.168.137.0/24.`nInternet, custom DHCP and the deferred subnet CLI are excluded.`nBuilt: $([DateTime]::UtcNow.ToString('o'))`nBase: $((& git -C $repo rev-parse HEAD).Trim()) plus local mesh-only changes.`n",$utf8)
Write-Host ('Mesh-only installer: '+$installer)
Write-Host ('SHA256: '+$sum)
