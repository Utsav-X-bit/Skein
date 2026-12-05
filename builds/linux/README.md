# Linux subnet receiver

[Download the prebuilt Linux installer](https://github.com/Utsav-X-bit/Skein/raw/refs/heads/subnet/builds/linux/skein-linux-subnet-20261204-231320.tar.gz)
([SHA-256 checksum](skein-linux-subnet-20261204-231320.tar.gz.sha256)).

Includes AMD64 and ARM64 builds of the desktop, daemon, CLI and helper from the
local `subnet` working copy. CachyOS uses the existing Arch-family installer.
The target PC does not need a compiler, Node.js, or a Linux hotspot.

1. Extract the archive and quit Skein completely, including its tray icon.
2. Open a terminal in the extracted folder and run `bash install.sh` as your
   normal user. It requests sudo and installs the required runtime packages.
3. Open Skein and follow the receiver approval steps in `READ-ME-FIRST.txt`.

The existing system configuration and identity under `/etc/skein` are preserved.
The script checks its bundled files and installs local binaries; it does not
fetch `main` or compile Skein. `bash install.sh --dry-run` previews the changes.

See [receiver setup](../../docs/linux-receiver.md) for the full instructions.
The GUI uses the experimental `purego` Linux backend. Cross-builds, frontend
tests and CachyOS installer smoke checks passed; launch on the target Linux
desktop and phone-to-remote-peer routing still require physical verification.
This package does not add ordinary internet sharing to the Windows prototype.

Rebuild on the Windows development PC with
`powershell -ExecutionPolicy Bypass -File scripts/build-linux-receiver.ps1`.
