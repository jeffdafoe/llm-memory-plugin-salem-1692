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
    local started="$GO_TEST_WSL_RUN/started.$$" try pid status waiting
    trap 'give_lock_back' EXIT
    trap 'exit 130' INT TERM HUP
    for try in 1 2 3; do
        waiting=$SECONDS
        until mkdir "$GO_TEST_WSL_RUN/lock" 2>/dev/null; do
            [ -d "$GO_TEST_WSL_RUN" ] || fail "the run has ended"
            # Whoever has the lock may have been killed. It is not taken away,
            # because a start that hangs looks the same from here.
            [ $((SECONDS - waiting)) -lt 600 ] || fail "waited 10 minutes to start ${1##*[\\/]}"
            sleep 0.1
        done
        has_lock=yes
        # -e, not a plain command: a shell in between would read the | and $ of
        # a -run pattern.
        wsl.exe -e bash "$GO_TEST_WSL_SCRIPT" --in-wsl "$(cygpath -w "$started")" "$@" &
        pid=$!
        while [ ! -e "$started" ] && kill -0 "$pid" 2>/dev/null; do
            sleep 0.1
        done
        give_lock_back
        status=0
        wait "$pid" || status=$?
        [ ! -e "$started" ] || exit "$status"
        echo "go-test-wsl: WSL did not start ${1##*[\\/]} (try $try of 3)" >&2
    done
    fail "WSL did not start ${1##*[\\/]}"
}

has_lock=""
give_lock_back() {
    [ -z "$has_lock" ] || rmdir "$GO_TEST_WSL_RUN/lock" 2>/dev/null || true
    has_lock=""
}

# The part inside WSL: --in-wsl <file to make> <test program> <its arguments>.
run_in_wsl() {
    local started program arg args=() status=0
    started="$(wslpath -a "$1")" || fail "no WSL path for $1"
    shift
    # noclobber: only one start can make the file, so a start that was given up
    # and comes through after all cannot run the test a second time.
    (set -o noclobber && : >"$started") || fail "this test has started already"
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
    export TMPDIR="$run/tmp"
    trap clean_up EXIT
    mkdir "$TMPDIR"
    cp -- "$program" "$run/${program##*/}"
    chmod +x "$run/${program##*/}"

    # A test may call go itself. Without a Go in WSL it gets the Windows one.
    if ! command -v go >/dev/null && [ -n "${GO_TEST_WSL_GO:-}" ]; then
        mkdir "$run/bin"
        ln -s "$GO_TEST_WSL_GO" "$run/bin/go"
        PATH="$run/bin:$PATH"
    fi

    # In the background, so that a signal reaches the trap while the test runs.
    "$run/${program##*/}" "${args[@]}" &
    child=$!
    trap 'exit 143' INT TERM HUP
    wait "$child" || status=$?
    child=""
    exit "$status"
}

# Ends what is left of the test, and removes its files. A test program that was
# stopped, or ran into its -timeout, does not stop its PostgreSQL itself.
child=""
clean_up() {
    trap '' INT TERM HUP
    local tenths
    [ -z "$child" ] || kill "$child" 2>/dev/null || true
    # Every process of this run has the folder in its command line, except
    # PostgreSQL's own children, which end with their parent. 10 seconds to stop.
    for ((tenths = 0; tenths < 100; tenths++)); do
        pgrep -f -- "${run:?}/" >/dev/null || break
        sleep 0.1
    done
    pkill -KILL -f -- "${run:?}/" || true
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
export GO_TEST_WSL_RUN
trap 'rm -rf -- "${GO_TEST_WSL_RUN:?}"' EXIT

cd "$here/../engine"
# The full path of this bash: a plain "bash" can be the one of WSL on Windows.
# -count=1 turns the test cache off; a -count in "$@" replaces it.
"$go" test -count=1 -exec "\"$(cygpath -m "$BASH")\" \"$script\" --start" "$@"
