#!/usr/bin/env bash
# Run from the extracted, prebuilt Linux receiver bundle as a normal user.
set -euo pipefail
HERE=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)
case "${1:-}" in
    --help|-h)
        printf 'Usage: bash install.sh [--dry-run]\n\nInstall the bundled Skein desktop, daemon, CLI and helper.\nRun as your normal user; sudo is requested for system changes.\n'
        exit 0 ;;
    ''|--dry-run) ;;
    *) printf 'Unsupported option. Use --help or --dry-run.\n' >&2; exit 1 ;;
esac
[ "$#" -le 1 ] || { printf 'Too many arguments.\n' >&2; exit 1; }
[ "$(uname -s)" = Linux ] || { printf 'This package is for Linux.\n' >&2; exit 1; }
case "$(uname -m)" in
    x86_64|amd64) ARCH=amd64 ;;
    aarch64|arm64) ARCH=arm64 ;;
    *) printf 'Unsupported CPU architecture: %s\n' "$(uname -m)" >&2; exit 1 ;;
esac
command -v sha256sum >/dev/null || { printf 'sha256sum is required.\n' >&2; exit 1; }
printf 'Checking bundled files...\n'
(cd -- "$HERE" && sha256sum --quiet -c SHA256SUMS)
[ -d "$HERE/bin/$ARCH" ] || { printf 'This bundle does not contain binaries for %s.\n' "$ARCH" >&2; exit 1; }
printf '\nSkein subnet receiver for Linux (%s).\n' "$ARCH"
printf 'Close Skein, including its tray icon, before installation.\n'
printf 'Existing system config, identity and access grants are preserved.\n'
printf 'After installation: open Skein > Hotspot > Trusted hotspot gateways.\n'
printf 'Approve only if you trust this gateway to represent its hotspot clients:\n\n'
printf '  f908b10861dc24fd 192.168.137.0/24\n\n'
# Both paths are explicit: never clone a remote branch or build on the receiver.
exec bash "$HERE/scripts/install-linux.sh" --source-dir "$HERE" --binary-dir "$HERE/bin/$ARCH" "$@"
