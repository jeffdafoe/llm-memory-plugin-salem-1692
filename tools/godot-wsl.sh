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
# tests   every client/tests/*_test.gd, or the ones named, several at a time.
#         It imports first when the cache is stale (a fresh checkout, a new
#         class_name, or a changed or deleted file since the last import); the
#         suites load fonts and sounds and need the class list.
#         For a checkout under /mnt/<drive> it works in a copy on the WSL
#         disk, because reading the client through /mnt/c is many times
#         slower. The copy has an import cache of its own: this mode leaves
#         the checkout's client/.godot alone, and writes only new .import and
#         .uid sidecars back to the checkout.
# --      raw Godot arguments, run from the checkout root.
#
# Settings for tests: wsl env NAME=value bash /mnt/c/<checkout>/tools/...
#   GODOT_WSL_JOBS   suites at a time (default: half the processors, 8 at most)
#   GODOT_WSL_COPIES where the copies live (default: ~/.cache/godot-wsl). A copy
#                    whose checkout is gone is deleted by the next tests run.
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
    # -cnewer, not -newer: a file in the copy keeps the checkout's modification
    # time, which can be older than the stamp. Its change time is when it
    # arrived.
    local newer
    if ! newer="$(find client -path client/.godot -prune -o -type f ! -name '*.gd' -cnewer "$STAMP" -print -quit)"; then
        echo "could not check client/ for changed files"
        return 0
    fi
    if [ -n "$newer" ]; then
        echo "${newer} changed since the last import"
        return 0
    fi
    return 1
}

# What the suites read. One that opens a file elsewhere in the repository needs
# its folder added here, or it fails in the copy.
COPY_FOLDERS=(client infrastructure migrations)

# The copy's own folder: checkout (the path it was made from) and tree/. Its
# lock is beside it, <folder>.lock, and stays when the copy is deleted. Empty when the suites run in the checkout itself.
COPY=""

# One "path<TAB>size<TAB>modification time" line for each file of a tree.
list_files() {
    (
        cd "$1" || exit 1
        find "${COPY_FOLDERS[@]}" \( -path client/.godot -o -path client/dist \) -prune \
            -o -type f -printf '%p\t%s\t%T@\n' | LC_ALL=C sort
    )
}

# Brings the copy up to date: deletes what the checkout no longer has, then
# copies the files that are new or differ in size or time, the rule of rsync:
# comparing the contents would read everything through /mnt/c again. A file that
# is only half copied has a wrong time, so the next run copies it again. Names
# hold no tab or line break, which Windows does not allow.
update_copy() {
    local tree="${COPY:?}/tree" folder
    for folder in "${COPY_FOLDERS[@]}"; do
        mkdir -p "$tree/$folder" || return
    done
    # Each step is checked: suites run on half a copy could pass for the wrong
    # reason.
    list_files "$ROOT" >"$run/checkout.list" || return
    list_files "$tree" >"$run/copy.list" || return
    cut -f1 "$run/checkout.list" | LC_ALL=C sort >"$run/checkout.paths" || return
    cut -f1 "$run/copy.list" | LC_ALL=C sort >"$run/copy.paths" || return
    LC_ALL=C comm -13 "$run/checkout.paths" "$run/copy.paths" >"$run/gone" || return
    LC_ALL=C comm -23 "$run/checkout.list" "$run/copy.list" | cut -f1 >"$run/changed" || return
    if [ -s "$run/gone" ]; then
        # The import cache still lists a deleted file, so import again.
        rm -f -- "${tree:?}/${STAMP:?}" || return
        (cd "${tree:?}" && xargs -d '\n' rm -f -- <"$run/gone") || return
    fi
    if [ -s "$run/changed" ]; then
        # posix format: the default one cuts modification times to whole
        # seconds, and every file would differ again next time.
        tar -C "$ROOT" --format=posix --verbatim-files-from -T "$run/changed" -cf - |
            tar -C "$tree" -xf - || return
    fi
    echo "godot-wsl: copy on the WSL disk: $(wc -l <"$run/changed") files updated, $(wc -l <"$run/gone") deleted"
}

# After an import in the copy: a sidecar that Godot made for a new file goes to
# the checkout, where it has to be committed. One that Godot rewrote goes back
# to what the checkout has, or it would differ, and import again, every time.
settle_sidecars() {
    local tree="${COPY:?}/tree" path
    list_files "$ROOT" >"$run/checkout.list" || return
    list_files "$tree" >"$run/copy.list" || return
    LC_ALL=C comm -13 "$run/checkout.list" "$run/copy.list" | cut -f1 |
        { grep -E '\.(import|uid)$' || [ $? -eq 1 ]; } >"$run/sidecars" || return
    while IFS= read -r path; do
        if [ -e "$ROOT/$path" ]; then
            cp -p "$ROOT/$path" "$tree/$path" || return
        elif [ -e "$ROOT/${path%.*}" ]; then
            # An editor may have made it in the meantime: then that one counts.
            cp --update=none "$tree/$path" "$ROOT/$path" || return
            cp -p "$ROOT/$path" "$tree/$path" || return
            echo "godot-wsl: new sidecar ${path}"
        fi
    done <"$run/sidecars"
    touch "$STAMP"
}

# The name of a checkout's copy.
copy_name() {
    printf '%s-%s' "$(basename "$1")" "$(printf '%s' "$1" | sha256sum | cut -c1-12)"
}

# Deletes the copies of checkouts that no longer exist (a removed worktree).
# Only what this script made: tree/ and the checkout file beside it.
delete_old_copies() {
    local copies="$1" folder source
    for folder in "$copies"/*; do
        [ -d "$folder" ] && [ ! -L "$folder" ] && [ ! -L "$folder/tree" ] || continue
        (
            # -n: a copy that is in use stays.
            flock -n 8 || exit 0
            source="$(cat "$folder/checkout" 2>/dev/null)" || exit 0
            # Another program's folder does not have the name of its checkout.
            [ "$(copy_name "$source")" = "${folder##*/}" ] && [ ! -e "$source" ] || exit 0
            rm -rf -- "${folder:?}/tree"
            rm -f -- "${folder:?}/checkout"
            rmdir "$folder"
        ) 8>>"$folder.lock"
    done
}

# Moves a tests run of a checkout on a Windows drive to its copy.
enter_copy() {
    [[ "$ROOT" == /mnt/[a-z]/* ]] || return 0
    local copies
    copies="$(realpath -m -- "${GODOT_WSL_COPIES:-$HOME/.cache/godot-wsl}")" || return
    COPY="$copies/$(copy_name "$ROOT")"
    mkdir -p "$COPY" || return
    # One run at a time in a copy: a second one would change the files under
    # the first one's suites. Descriptor 9 holds the lock until this script and
    # every Godot it started have ended, because they inherit it.
    exec 9>"$COPY.lock" || return
    if ! flock -n 9; then
        echo "godot-wsl: another tests run of this checkout is going, waiting for it"
        flock 9 || return
    fi
    printf '%s' "$ROOT" >"$COPY/checkout" || return
    delete_old_copies "$copies"
    update_copy || return
    cd "$COPY/tree"
}

# Suites that are running: process id -> name and log.
declare -A suite_name=() suite_log=()
run=""

cleanup() {
    # timeout passes the signal on to its Godot, and kills it after 10 seconds.
    # jobs, not suite_name: a signal can arrive between the start of a suite and
    # its entry there.
    trap '' INT TERM HUP
    local running
    running="$(jobs -p)"
    if [ -n "$running" ]; then
        # shellcheck disable=SC2086 # one word for each process id
        kill $running 2>/dev/null
        wait
    fi
    [ -z "$run" ] || rm -rf -- "${run:?}"
}

# Each suite has a user:// folder of its own, so that suites side by side
# cannot read each other's files.
start_suite() {
    local name="$1" number="$2"
    mkdir "$run/$number" || exit 2
    (
        export XDG_DATA_HOME="$run/$number"
        exec timeout --kill-after=10s 300 "$GODOT" --headless --path client --script "res://tests/${name}"
    ) >"$run/$number.log" 2>&1 &
    suite_name[$!]="$name"
    suite_log[$!]="$run/$number.log"
}

# Waits for the next suite to end and reports it. Not with wait -n: it can miss
# a suite that ended before the call. wait with a process id always has its
# status.
finish_suite() {
    local pid="" candidate status=0 name
    while [ -z "$pid" ]; do
        for candidate in "${!suite_name[@]}"; do
            if ! kill -0 "$candidate" 2>/dev/null; then
                pid="$candidate"
                break
            fi
        done
        [ -n "$pid" ] || sleep 0.1
    done
    wait "$pid" || status=$?
    name="${suite_name[$pid]}"
    log="${suite_log[$pid]}"
    unset "suite_name[$pid]" "suite_log[$pid]"
    if scan_log "SCRIPT ERROR" || [ "$status" -ne 0 ]; then
        echo "FAIL ${name} (exit ${status})"
        cat "$log"
        failed=$((failed + 1))
    else
        echo "ok   ${name}"
    fi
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
        jobs="${GODOT_WSL_JOBS:-}"
        if [ -z "$jobs" ]; then
            jobs=$(($(nproc) / 2))
            [ "$jobs" -ge 1 ] || jobs=1
            [ "$jobs" -le 8 ] || jobs=8
        elif ! [[ "$jobs" =~ ^[1-9][0-9]?$ ]]; then
            echo "godot-wsl: GODOT_WSL_JOBS must be a whole number from 1 to 99, not '${jobs}'" >&2
            exit 2
        fi
        trap cleanup EXIT
        trap 'exit 130' INT TERM HUP
        if ! run="$(mktemp -d)"; then
            echo "godot-wsl: mktemp failed" >&2
            exit 2
        fi
        if ! enter_copy; then
            echo "godot-wsl: could not make the copy on the WSL disk" >&2
            exit 2
        fi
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
            if ! run_import >"$run/import.log" 2>&1; then
                cat "$run/import.log"
                echo "godot-wsl: import failed" >&2
                exit 2
            fi
            if [ -n "$COPY" ] && ! settle_sidecars; then
                echo "godot-wsl: could not compare the sidecars with the checkout" >&2
                exit 2
            fi
        fi
        failed=0
        number=0
        for name in "$@"; do
            [ "${#suite_name[@]}" -lt "$jobs" ] || finish_suite
            number=$((number + 1))
            start_suite "$name" "$number"
        done
        while [ "${#suite_name[@]}" -gt 0 ]; do
            finish_suite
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
