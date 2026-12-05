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
# import  writes the .godot import cache and new .import sidecars.
# lint    parses every script in project context (autoloads resolve).
# tests   every client/tests/*_test.gd, or the ones named. It imports first
#         when the cache is stale (a fresh checkout, a new class_name, or a
#         changed non-script file since the last import); the suites load
#         fonts and sounds and need the class list.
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
# GODOT_WSL_BIN overrides the binary (a different install, or a stub in tests).
GODOT="${GODOT_WSL_BIN:-/opt/godot-${VERSION}/Godot_v${VERSION}-stable_linux.x86_64}"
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

# --kill-after: a Godot that ignores TERM must not hang the wrapper either.
run_godot() {
    local seconds="$1"
    shift
    timeout --kill-after=10s "$seconds" "$GODOT" "$@"
}

new_log() {
    if ! log="$(mktemp)"; then
        echo "godot-wsl: mktemp failed" >&2
        exit 2
    fi
}

# grep exits 0 on a match and 1 on none; anything else means the log could not
# be read, which must not pass as "no errors".
scan_log() {
    local scan=0
    grep -E "$1" "$log" >/dev/null || scan=$?
    if [ "$scan" -gt 1 ]; then
        echo "godot-wsl: could not read ${log} (grep exit ${scan})" >&2
        exit 2
    fi
    return "$scan"
}

STAMP=client/.godot/godot-wsl-import.stamp
CLASS_CACHE=client/.godot/global_script_class_cache.cfg

# The stamp marks when this checkout last imported successfully.
run_import() {
    run_godot 600 --headless --path client --import || return
    touch "$STAMP"
}

# Prints why the import cache is stale and returns 0, or returns 1 when it is
# current. A --script run never refreshes the cache itself: with a stale class
# list every suite fails ("Identifier ... not declared") and can hang until its
# timeout. Edits to existing .gd files need no import, so they do not count.
# A check that cannot run counts as stale: an extra import only costs time.
cache_stale_reason() {
    if [ ! -f "$STAMP" ] || [ ! -f "$CLASS_CACHE" ]; then
        echo "no import yet in this checkout"
        return 0
    fi
    # Each declaration must match a cache entry by name AND path: a moved
    # script keeps its class_name and its file times, but the cache still
    # points at the old path.
    local classes scan=0
    classes="$(grep -rHoE '^class_name[[:space:]]+[A-Za-z_][A-Za-z0-9_]*' --include='*.gd' --exclude-dir=.godot client)" || scan=$?
    if [ "$scan" -gt 1 ]; then
        echo "could not scan the scripts for class_name"
        return 0
    fi
    # The cache lists one entry per class, "class": &"Name" before
    # "path": "res://...". Reduce it to Name|res://path lines.
    local cached
    if ! cached="$(awk -F'"' '/^"class": &"/ { name = $4 } /^"path": "/ { print name "|" $4 }' "$CLASS_CACHE")"; then
        echo "could not read the class cache"
        return 0
    fi
    local line file name
    while read -r line; do
        [ -n "$line" ] || continue
        file="${line%%:*}"
        name="${line##*[[:space:]]}"
        if ! grep -qxF "${name}|res://${file#client/}" <<<"$cached"; then
            echo "class ${name} (${file}) is not in the class cache"
            return 0
        fi
    done <<<"$classes"
    local newer
    if ! newer="$(find client -path client/.godot -prune -o -type f ! -name '*.gd' -newer "$STAMP" -print -quit)"; then
        echo "could not check client/ for changed files"
        return 0
    fi
    if [ -n "$newer" ]; then
        echo "${newer} changed since the last import"
        return 0
    fi
    return 1
}

mode="${1:-}"
shift || true

case "$mode" in
    import)
        run_import
        ;;
    lint)
        # The exit code alone misses parse errors; the error lines are the signal.
        new_log
        status=0
        run_godot 600 --headless --path client --editor --quit >"$log" 2>&1 || status=$?
        if scan_log "SCRIPT ERROR|Parse Error|Compile Error" && [ "$status" -eq 0 ]; then
            status=1
        fi
        if [ "$status" -ne 0 ]; then
            cat "$log"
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
            shopt -s nullglob
            suites=(client/tests/*_test.gd)
            shopt -u nullglob
            if [ "${#suites[@]}" -eq 0 ]; then
                echo "godot-wsl: no client/tests/*_test.gd found" >&2
                exit 2
            fi
            set -- "${suites[@]##*/}"
        fi
        if reason="$(cache_stale_reason)"; then
            echo "godot-wsl: importing first (${reason})"
            new_log
            if ! run_import >"$log" 2>&1; then
                cat "$log"
                rm -f "$log"
                echo "godot-wsl: import failed" >&2
                exit 2
            fi
            rm -f "$log"
        fi
        failed=0
        for name in "$@"; do
            new_log
            status=0
            run_godot 300 --headless --path client --script "res://tests/${name}" >"$log" 2>&1 || status=$?
            if scan_log "SCRIPT ERROR" || [ "$status" -ne 0 ]; then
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
        run_godot 600 "$@"
        ;;
    *)
        echo "usage: godot-wsl.sh import | lint | tests [name_test.gd ...] | -- <godot args>" >&2
        exit 2
        ;;
esac
