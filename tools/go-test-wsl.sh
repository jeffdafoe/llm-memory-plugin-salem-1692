#!/bin/bash
# Run the engine's Go tests in WSL, from a Windows checkout.
#
# On Windows the tests that start PostgreSQL are slow: it starts a process for
# each connection, and Windows Defender looks at each one. The same tests take
# less than half the time in WSL.
#
# Run it from Git Bash, with the arguments of go test. Packages are relative
# to engine/, from whatever folder you call it:
#   tools/go-test-wsl.sh ./...
#   tools/go-test-wsl.sh ./sim/repo/pg -run 'LoadDay|Crash' -v
#
# Windows Go builds the tests for Linux, so WSL needs no Go. go test then hands
# each test program to this same script (go test -exec), which starts itself
# inside WSL and runs the program there, in the package's folder of this checkout.
#
# Not possible here: -race, which needs a C compiler for Linux. A result is
# never taken from Go's test cache: Go cannot see which files a test read in WSL.
set -euo pipefail

fail() {
    echo "go-test-wsl: $*" >&2
    exit 2
}

# The part that go test calls on Windows: --start <test program> <its arguments>.
#
# Now and then WSL fails to start a command: it says "bind failed" in its dmesg
# and gives up after 30 seconds, and commands started in the meantime can hang
# for minutes. So the tests of one run start one at a time, and run side by side
# after that. A test that WSL never started is tried again; one that started
# never is. go test shows the message about it only with -v or after a failure.
start_in_wsl() {
    local try status since watcher
    trap 'give_up_start || true; give_lock_back' EXIT
    trap 'exit 130' INT TERM HUP
    for try in 1 2 3; do
        kill -0 "$GO_TEST_WSL_CALLER" 2>/dev/null || fail "the run was stopped"
        since=$SECONDS
        until mkdir "$GO_TEST_WSL_RUN/lock" 2>/dev/null; do
            kill -0 "$GO_TEST_WSL_CALLER" 2>/dev/null || fail "the run was stopped"
            # Whoever has the lock may have been killed.
            [ $((SECONDS - since)) -lt 600 ] || fail "waited 10 minutes to start ${1##*[\\/]}"
            sleep 0.1
        done
        has_lock=yes
        # -e, not a plain command: a shell in between would read the | and $ of
        # a -run pattern.
        started="$GO_TEST_WSL_RUN/started.$$.$try"
        wsl.exe -e bash "$GO_TEST_WSL_SCRIPT" --in-wsl "$(cygpath -w "$started")" "$@" &
        starting=$!
        since=$SECONDS
        while [ ! -e "$started" ] && kill -0 "$starting" 2>/dev/null && [ $((SECONDS - since)) -lt 60 ]; do
            sleep 0.1
        done
        if give_up_start; then
            give_lock_back
            echo "go-test-wsl: WSL did not start ${1##*[\\/]} (try $try of 3)" >&2
            continue
        fi
        give_lock_back
        # A stopped background job ends only the script that was called, not
        # go.exe or the tests. Without output of its own, or go test would wait
        # for the last sleep.
        while kill -0 "$GO_TEST_WSL_CALLER" 2>/dev/null; do
            sleep 2
        done >/dev/null 2>&1 && kill "$starting" 2>/dev/null &
        watcher=$!
        status=0
        wait "$starting" || status=$?
        starting=""
        kill "$watcher" 2>/dev/null || true
        exit "$status"
    done
    fail "WSL did not start ${1##*[\\/]}"
}

# Makes the file that a test makes when it starts. Only one can make it: if the
# test did, this fails; if this did, the test cannot start any more, however
# late WSL gets to it.
claim() {
    (set -o noclobber && : >"$1") 2>/dev/null
}

# Ends a start whose test has not begun. Fails when it has.
starting=""
give_up_start() {
    [ -n "$starting" ] && claim "$started" || return
    kill "$starting" 2>/dev/null || true
    starting=""
}

has_lock=""
give_lock_back() {
    [ -z "$has_lock" ] || rmdir "$GO_TEST_WSL_RUN/lock" 2>/dev/null || true
    has_lock=""
}

# The part inside WSL: --in-wsl <file to make> <test program> <its arguments>.
run_in_wsl() {
    local program arg args=() status=0
    started="$(wslpath -a "$1")" || fail "no WSL path for $1"
    shift
    claim "$started" || fail "this start was given up"
    program="$(wslpath -a "$1")" || fail "no WSL path for $1"
    shift
    for arg in "$@"; do
        # go test writes the paths of its output files the Windows way.
        if [[ "$arg" =~ ^(-test\.[a-z]+=)([A-Za-z]:[\\/].*)$ ]] && [[ "$arg" =~ ^-test\.([a-z]*profile|outputdir|gocoverdir|testlogfile|trace)= ]]; then
            local path="${arg#*=}"
            arg="${arg%%=*}=$(wslpath -a "$path")" || fail "no WSL path for $path"
        fi
        args+=("$arg")
    done

    # A copy on the WSL disk: a program starts slowly from a Windows drive. The
    # test's own temporary files go there too, with the data of its PostgreSQL.
    run="$(mktemp -d)" || fail "mktemp failed"
    trap clean_up EXIT
    mkdir "$run/tmp"
    cp -- "$program" "$run/${program##*/}"
    chmod +x "$run/${program##*/}"

    # A test may call go itself. Without a Go in WSL it gets the Windows one.
    if ! command -v go >/dev/null && [ -n "${GO_TEST_WSL_GO:-}" ]; then
        mkdir "$run/bin"
        ln -s "$GO_TEST_WSL_GO" "$run/bin/go"
        PATH="$run/bin:$PATH"
    fi

    # In the background, so that a signal reaches the trap while the test runs.
    TMPDIR="$run/tmp" "$run/${program##*/}" "${args[@]}" &
    child=$!
    trap 'exit 143' INT TERM HUP
    wait "$child" || status=$?
    child=""
    exit "$status"
}

# The processes that the test started, and theirs: they inherit its TMPDIR, which
# no other run has. PostgreSQL overwrites this in its children, which end with it.
processes_of_run() {
    grep -lzxF -- "TMPDIR=${run:?}/tmp" /proc/[0-9]*/environ 2>/dev/null | cut -d/ -f3
}

# Ends what is left of the test, and removes its files. A test program that was
# stopped, or ran into its -timeout, does not stop its PostgreSQL itself.
child=""
clean_up() {
    trap '' INT TERM HUP
    local tenths left
    [ -z "$child" ] || kill "$child" 2>/dev/null || true
    # 10 seconds to stop by themselves.
    for ((tenths = 0; tenths < 100; tenths++)); do
        left="$(processes_of_run)" || true
        [ -n "$left" ] || break
        sleep 0.1
    done
    # shellcheck disable=SC2086 # one word for each process id
    [ -z "$left" ] || kill -KILL $left 2>/dev/null || true
    rm -rf -- "${run:?}"
}

case "${1:-}" in
    --start)
        shift
        start_in_wsl "$@"
        ;;
    --in-wsl)
        shift
        run_in_wsl "$@"
        ;;
esac

case "$(uname -s)" in
    MINGW* | MSYS* | CYGWIN*) ;;
    *) fail "run this from Git Bash on Windows; on Linux, use go test" ;;
esac
for arg in "$@"; do
    case "$arg" in
        -race | --race | -race=true | --race=true) fail "-race does not work here; run go test -race on Windows" ;;
        -exec | --exec | -exec=* | --exec=*) fail "this script sets -exec itself" ;;
        -args | --args) break ;;
    esac
done

# Git Bash would rewrite /mnt/c/... before wsl.exe or go.exe sees it, and noglob
# keeps it from reading a * in the arguments that go.exe hands to --start.
export MSYS_NO_PATHCONV=1 MSYS="${MSYS:+$MSYS }noglob"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
script="$(cygpath -m "$here/${BASH_SOURCE[0]##*/}")"
GO_TEST_WSL_SCRIPT="$(wsl.exe -e wslpath -a "$script" | tr -d '\r')" || fail "WSL does not answer"
export GO_TEST_WSL_SCRIPT
go="$(command -v go)" || fail "no go on the PATH"

GO_TEST_WSL_GO="$(cygpath -w "$go")"
[[ "$GO_TEST_WSL_GO" == *.exe ]] || GO_TEST_WSL_GO+=.exe
export GO_TEST_WSL_GO
# /p: WSL turns the value into a path of its own.
export WSLENV="${WSLENV:+$WSLENV:}GO_TEST_WSL_GO/p"
export GOOS=linux GOARCH=amd64 CGO_ENABLED=0

GO_TEST_WSL_RUN="$(mktemp -d)" || fail "mktemp failed"
export GO_TEST_WSL_RUN GO_TEST_WSL_CALLER=$$
trap 'rm -rf -- "${GO_TEST_WSL_RUN:?}"' EXIT

cd "$here/../engine"
# The full path of this bash: a plain "bash" can be the one of WSL on Windows.
# -count=1 turns the test cache off; a -count in "$@" replaces it.
"$go" test -count=1 -exec "\"$(cygpath -m "$BASH")\" \"$script\" --start" "$@"
