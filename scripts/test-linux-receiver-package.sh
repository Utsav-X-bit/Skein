#!/usr/bin/env bash
# Non-installing checks, including on Git Bash. No sudo or package operations.
set -euo pipefail
ROOT=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd)
PACKAGE=$(cd -- "${1:?pass the extracted receiver package directory}" && pwd)
TASK_TMP=$(mktemp -d "$ROOT/dist/receiver-check.XXXXXXXX")
cleanup() {
    rm -f -- "$TASK_TMP/uname" "$TASK_TMP/pacman" "$TASK_TMP/os-release" "$TASK_TMP/plan.txt"
    if [ -d "$TASK_TMP/tampered" ]; then
        rm -f -- "$TASK_TMP/tampered/install.sh" "$TASK_TMP/tampered/SHA256SUMS" "$TASK_TMP/tampered/payload"
        rmdir -- "$TASK_TMP/tampered"
    fi
    rmdir -- "$TASK_TMP"
}
trap cleanup EXIT
cat > "$TASK_TMP/uname" <<'EOF'
#!/usr/bin/env bash
case "${1:-}" in -s) echo Linux;; -m) echo "${SKEIN_TEST_ARCH:-x86_64}";; *) exit 1;; esac
EOF
cat > "$TASK_TMP/pacman" <<'EOF'
#!/usr/bin/env bash
echo 'ERROR: dry-run must not invoke pacman' >&2
exit 99
EOF
cat > "$TASK_TMP/os-release" <<'EOF'
ID=cachyos
ID_LIKE=arch
PRETTY_NAME="CachyOS receiver smoke test"
EOF
chmod +x "$TASK_TMP/uname" "$TASK_TMP/pacman"
export PATH="$TASK_TMP:$PATH" SKEIN_OS_RELEASE="$TASK_TMP/os-release"
for architecture in x86_64 aarch64; do
    export SKEIN_TEST_ARCH=$architecture
    bash "$PACKAGE/install.sh" --dry-run > "$TASK_TMP/plan.txt" 2>&1
    grep -F 'arch (pacman)' "$TASK_TMP/plan.txt" >/dev/null
    grep -F 'prebuilt ' "$TASK_TMP/plan.txt" >/dev/null
    case "$architecture" in x86_64) target=amd64;; aarch64) target=arm64;; esac
    grep -F "/bin/$target" "$TASK_TMP/plan.txt" >/dev/null
    if grep -E 'clone https|build from source|nodejs|golang-go| gcc ' "$TASK_TMP/plan.txt" >/dev/null; then
        cat "$TASK_TMP/plan.txt" >&2
        echo 'Unexpected remote source/build dependency in prebuilt plan' >&2
        exit 1
    fi
    printf 'PASS: CachyOS %s selects local prebuilt payload and runtime packages only\n' "$architecture"
done
export SKEIN_TEST_ARCH=unsupported
if bash "$PACKAGE/install.sh" --dry-run > "$TASK_TMP/plan.txt" 2>&1; then
    echo 'Unsupported architecture was accepted' >&2; exit 1
fi
grep -F 'Unsupported CPU architecture' "$TASK_TMP/plan.txt" >/dev/null
printf 'PASS: unsupported CPU rejected before installation\n'
if bash "$PACKAGE/install.sh" --source-ref main > "$TASK_TMP/plan.txt" 2>&1; then
    echo 'A remote branch override was accepted' >&2; exit 1
fi
printf 'PASS: remote branch override rejected\n'
export SKEIN_TEST_ARCH=x86_64
mkdir -- "$TASK_TMP/tampered"
cp -- "$PACKAGE/install.sh" "$TASK_TMP/tampered/install.sh"
printf 'original payload\n' > "$TASK_TMP/tampered/payload"
(cd -- "$TASK_TMP/tampered" && sha256sum payload > SHA256SUMS)
printf 'changed payload\n' > "$TASK_TMP/tampered/payload"
if bash "$TASK_TMP/tampered/install.sh" --dry-run > "$TASK_TMP/plan.txt" 2>&1; then
    echo 'Corrupt payload was accepted' >&2; exit 1
fi
grep -F 'FAILED' "$TASK_TMP/plan.txt" >/dev/null
printf 'PASS: checksum mismatch rejected before installation\n'
