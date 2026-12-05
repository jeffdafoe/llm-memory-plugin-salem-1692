#!/bin/bash
# Run the client's headless Godot work with the Linux Godot inside WSL.
#
# On a Windows dev box, Windows Godot can hang on headless --import and
# --editor runs. The Linux build in WSL is the same binary CI uses
# (.github/workflows/client-tests.yml) and does not hang.
#
# Run it from PowerShell, through this checkout's own copy (Git Bash
# rewrites the /mnt/c path before wsl sees it):
#   wsl bash /mnt/c/<checkout>/tools/godot-wsl.sh import
#   wsl bash /mnt/c/<checkout>/tools/godot-wsl.sh lint
#   wsl bash /mnt/c/<checkout>/tools/godot-wsl.sh tests [name_test.gd ...]
#   wsl bash /mnt/c/<checkout>/tools/godot-wsl.sh -- <godot args>
#
# import  writes the .godot import cache and new .import sidecars. A fresh
#         checkout needs it before the tests: they load fonts and sounds.
# lint    parses every script in project context (autoloads resolve).
# tests   every client/tests/*_test.gd, or the ones named.
# --      raw Godot arguments, run from the checkout root.
set -uo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$ROOT" || exit 2

# The version comes from the production export pin, so a Godot bump needs no
# edit here; only the matching binary has to be installed.
VERSION="$(sed -nE 's/^godot_version:[[:space:]]*"?([^"#[:space:]]*)"?.*/\1/p' infrastructure/group_vars/all.yml | head -n 1)"
if [ -z "$VERSION" ]; then
    echo "godot-wsl: no godot_version in infrastructure/group_vars/all.yml" >&2
    exit 2
fi
GODOT="/opt/godot-${VERSION}/Godot_v${VERSION}-stable_linux.x86_64"
if [ ! -x "$GODOT" ]; then
    cat >&2 <<EOF
godot-wsl: Godot ${VERSION} is not installed at ${GODOT}
Install it in WSL (as root, for /opt): download Godot_v${VERSION}-stable_linux.x86_64.zip
from https://github.com/godotengine/godot/releases/tag/${VERSION}-stable,
check its SHA-512 against EXPECTED_SHA512 in .github/workflows/client-tests.yml,
then unzip it into /opt/godot-${VERSION}/ and chmod +x the binary.
EOF
    exit 2
fi

mode="${1:-}"
shift || true

case "$mode" in
    import)
        timeout 600 "$GODOT" --headless --path client --import
        ;;
    lint)
        # The exit code alone misses parse errors; the error lines are the signal.
        log="$(mktemp)"
        status=0
        timeout 600 "$GODOT" --headless --path client --editor --quit >"$log" 2>&1 || status=$?
        if grep -E "SCRIPT ERROR|Parse Error|Compile Error" "$log"; then
            status=1
        fi
        rm -f "$log"
        echo "lint: exit ${status}"
        exit "$status"
        ;;
    tests)
        # Same pass rule as client-tests.yml: a GDScript runtime error aborts
        # only the function it happens in and the run can still exit 0, so a
        # SCRIPT ERROR line fails the suite too.
        if [ $# -eq 0 ]; then
            set -- $(cd client/tests && ls *_test.gd)
        fi
        failed=0
        for name in "$@"; do
            log="$(mktemp)"
            status=0
            timeout 300 "$GODOT" --headless --path client --script "res://tests/${name}" >"$log" 2>&1 || status=$?
            if [ "$status" -ne 0 ] || grep -q "SCRIPT ERROR" "$log"; then
                echo "FAIL ${name} (exit ${status})"
                cat "$log"
                failed=$((failed + 1))
            else
                echo "ok   ${name}"
            fi
            rm -f "$log"
        done
        echo "tests: $# suites, ${failed} failed"
        [ "$failed" -eq 0 ]
        ;;
    --)
        timeout 600 "$GODOT" "$@"
        ;;
    *)
        echo "usage: godot-wsl.sh import | lint | tests [name_test.gd ...] | -- <godot args>" >&2
        exit 2
        ;;
esac
