param(
    [ValidateSet('amd64','arm64')][string[]]$Architectures=@('amd64','arm64'),
    [switch]$SkipFrontend
)
$ErrorActionPreference='Stop'
$repo=[IO.Path]::GetFullPath((Join-Path $PSScriptRoot '..'))
$branch=(& git -C $repo branch --show-current).Trim()
if ($LASTEXITCODE -ne 0 -or $branch -ne 'subnet') { throw 'Build this receiver package from the subnet branch.' }
$stamp=Get-Date -Format 'yyyyMMdd-HHmmss'
$name='skein-linux-subnet-'+$stamp
$stage=Join-Path $repo ('dist\'+$name)
$archive=Join-Path $repo ('dist\'+$name+'.tar.gz')
$utf8=New-Object System.Text.UTF8Encoding($false)
function Write-Text([string]$Path,[string]$Text) { [IO.File]::WriteAllText($Path,($Text.Replace("`r`n","`n")),$utf8) }
function Copy-Payload([string]$Source,[string]$Relative) {
    $target=Join-Path $stage $Relative
    $null=New-Item -ItemType Directory -Path (Split-Path $target) -Force
    if ($Source.EndsWith('.sh')) { Write-Text $target ([IO.File]::ReadAllText((Join-Path $repo $Source))) }
    else { Copy-Item -LiteralPath (Join-Path $repo $Source) -Destination $target }
}
function Invoke-GoBuild([string]$Directory,[string[]]$BuildArguments) {
    Push-Location $Directory
    try { & go build @BuildArguments; if ($LASTEXITCODE -ne 0) { throw ('Go build failed: '+($BuildArguments -join ' ')) } }
    finally { Pop-Location }
}
if (-not $SkipFrontend) {
    Push-Location (Join-Path $repo 'gui\frontend')
    try { & npm run build; if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed.' } } finally { Pop-Location }
}
if (-not (Test-Path -LiteralPath (Join-Path $repo 'gui\frontend\dist\index.html'))) { throw 'Built frontend is missing.' }
$null=New-Item -ItemType Directory -Path $stage
$oldOS=$env:GOOS; $oldArch=$env:GOARCH; $oldCGO=$env:CGO_ENABLED
try {
    $env:GOOS='linux'; $env:CGO_ENABLED='0'
    foreach ($architecture in $Architectures) {
        $env:GOARCH=$architecture
        $bin=Join-Path $stage ('bin\'+$architecture)
        $null=New-Item -ItemType Directory -Path $bin -Force
        Write-Host ('Building Linux '+$architecture+'...')
        foreach ($program in @('skeind','skein','skein-helper')) {
            Invoke-GoBuild $repo @('-trimpath','-ldflags=-w -s','-o',(Join-Path $bin $program),('./cmd/'+$program))
        }
        # Repository-supported experimental CGO-free Linux GUI backend.
        Invoke-GoBuild (Join-Path $repo 'gui') @('-tags','production,purego','-trimpath','-ldflags=-w -s','-o',(Join-Path $bin 'skein-desktop'),'.')
    }
} finally { $env:GOOS=$oldOS; $env:GOARCH=$oldArch; $env:CGO_ENABLED=$oldCGO }
Copy-Payload 'scripts/install-linux-receiver.sh' 'install.sh'
Copy-Payload 'scripts/install-linux.sh' 'scripts/install-linux.sh'
Copy-Payload 'gui/build/linux/nfpm/org.skein.helper.policy' 'gui/build/linux/nfpm/org.skein.helper.policy'
Copy-Payload 'gui/build/linux/skein-desktop.desktop' 'gui/build/linux/skein-desktop.desktop'
Copy-Payload 'gui/build/appicon.png' 'gui/build/appicon.png'
# The existing installer recognizes this local payload root. It will not clone.
Copy-Payload 'go.mod' 'go.mod'
$revision=(& git -C $repo rev-parse HEAD).Trim()
Write-Text (Join-Path $stage 'BUILD.txt') ("Branch: subnet`nBase commit: $revision`nBuilt from the current working copy, including uncommitted subnet changes.`nBuilt: $([DateTime]::UtcNow.ToString('o'))`nArchitectures: $($Architectures -join ', ')`nLinux GUI backend: production,purego (experimental).`n")
Write-Text (Join-Path $stage 'READ-ME-FIRST.txt') @'
SKEIN SUBNET RECEIVER FOR LINUX

For the Linux friend receiving traffic from the Windows hotspot.
Includes the desktop app, daemon, helper and CLI. No Go/Node/compiler needed.
CachyOS is supported through the existing Arch-family installer.

1. Extract this archive with your file manager.
2. Quit Skein completely, including the tray icon.
3. Open a terminal in this extracted folder and run:

   bash install.sh

Run as your normal user. The installer requests sudo and installs the required
GTK4, WebKitGTK 6.0, polkit, ACL and networking runtime packages with pacman.
The existing /etc/skein config, identity and access grants are preserved.
You can preview the install with: bash install.sh --dry-run
This archive contains local prebuilt binaries. It never fetches main or builds
Skein on your PC. Keep the whole extracted folder together.

4. Open Skein from the application menu (or run skein-desktop).
5. If your existing mesh is missing, use the normal Join a network flow with
   a current invitation from your friend. Do not create an unrelated new mesh.
6. Open Hotspot. In Trusted hotspot gateways enter this line:

   f908b10861dc24fd 192.168.137.0/24

Only approve it if you trust that peer to represent this hotspot network.
Choose Save approvals and reconnect. You do not need to start a Linux hotspot.
The gateway must already be a known peer. If your own LAN overlaps
192.168.137.0/24, approval will be rejected; do not force a conflicting route.
Your application firewall must also allow the service being tested.

7. Find this Linux PC's mesh IPv4 address in Overview and send it to your friend
   for the phone-to-remote-peer test.

LIMITS
The Linux GUI uses the repository's experimental purego backend. Compilation
is checked, but launch and rendering need verification on the target Linux PC.
Windows native-AP routing remains a prototype; this bundle does not add phone
internet sharing or automatic printer discovery. Existing Linux service setups
outside /etc/skein and the supported helper layout may need separate migration.
'@
$lines=@(Get-ChildItem -LiteralPath $stage -Recurse -File | Sort-Object FullName | ForEach-Object {
    $relative=$_.FullName.Substring($stage.Length+1).Replace([IO.Path]::DirectorySeparatorChar,[char]'/')
    (Get-FileHash -LiteralPath $_.FullName -Algorithm SHA256).Hash.ToLowerInvariant()+'  '+$relative
})
Write-Text (Join-Path $stage 'SHA256SUMS') (($lines -join "`n")+"`n")
& tar -czf $archive -C (Split-Path $stage) $name
if ($LASTEXITCODE -ne 0) { throw 'Creating receiver archive failed.' }
Write-Host ('Receiver package: '+$archive)
Write-Host ('SHA256: '+(Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant())
