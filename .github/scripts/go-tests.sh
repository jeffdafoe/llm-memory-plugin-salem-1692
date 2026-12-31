#!/usr/bin/env bash
# Runs one part of the engine's test suite. go-tests.yml runs each part on a
# runner of its own, at the same time (LLM-1696).
#
# Usage, from the top of the repository: .github/scripts/go-tests.sh <part>
#   pg      sim/repo/pg
#   engine  sim/cmd/engine without TestJourneys
#   journeys  TestJourneys, which has more than 140 cases
#   rest    every other package, so a new package needs no change here
#
# RACE is empty or -race.
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../../engine"

# -timeout: Go's limit for one package. Its default of 10 minutes is too close
# with -race. It is 10 minutes under the job's own limit (timeout-minutes in
# go-tests.yml), which gives Go time to print stack traces for a test that hangs.
limit=20m

# Go's garbage collector then works less often and uses more memory, of which the
# runner has enough: it was a fifth of the time of the engine tests.
export GOGC=400

# build <package>
#
# Builds the package's test program once, so that several processes can run its
# tests side by side. This is for a package whose tests wait for PostgreSQL most of
# the time. Each process starts a PostgreSQL of its own, so the processes do not
# see each other's databases.
build() {
    package="$1"
    work="$(mktemp -d)"
    names=()
    pids=()
    # $RACE without quotes, so that an empty one adds no argument.
    go test $RACE -c -o "$work/test" "$package"
    # A test program must run in the folder of its package, as `go test` does it.
    cd "$package"
    "$work/test" -test.list . >"$work/list"
    # Each name once: package x and package x_test can both have a test with one name,
    # and -test.run then runs both.
    awk '/^(Test|Example|Fuzz)/ && !seen[$0]++' "$work/list" >"$work/tests"
    [ -s "$work/tests" ] # a package without tests has no business here
    echo "$package: $(wc -l <"$work/tests") tests"
}

# start <name> <tests> <at a time>
#
# Starts a process for the tests that the regular expression names.
start() {
    local name="$1" tests="$2" at_a_time="$3"
    (
        begin=$SECONDS
        status=0
        # -test.paniconexit0, as `go test` does it: a test that calls os.Exit(0) would
        # end the process, and the tests after it would be left out with no sign of it.
        "$work/test" -test.paniconexit0 -test.run "$tests" -test.parallel "$at_a_time" \
            -test.timeout "$limit" >"$work/$name.log" 2>&1 || status=$?
        echo "$name ended with $status after $((SECONDS - begin)) s"
        exit "$status"
    ) &
    names+=("$name")
    pids+=("$!")
}

# deal <processes> <at a time> deals the tests in $work/tests to that many
# processes, each test to one of them.
deal() {
    local parts="$1" at_a_time="$2" i tests
    for ((i = 1; i <= parts; i++)); do
        tests="$(awk -v i="$i" -v n="$parts" 'NR % n == i % n' "$work/tests" | paste -sd '|')"
        start "part$i" "^($tests)\$" "$at_a_time"
    done
}

# finish waits for all of them, and prints the output of those that failed.
finish() {
    local i failed=0
    for i in "${!pids[@]}"; do
        # wait gives the exit status of that one process.
        if ! wait "${pids[i]}"; then
            failed=1
            echo "::error::$package: ${names[i]} failed"
            cat "$work/${names[i]}.log"
        fi
    done
    return "$failed"
}

# -count=1 turns Go's cache of test results off. The cache looks at files and
# environment variables, and cannot see the PostgreSQL that a test starts. A
# cached "ok" would mean that PostgreSQL never ran, and the check would still be
# green. (A test program that is run directly, as start does, has no cache.)
case "${1:-}" in
    pg)
        build ./sim/repo/pg
        deal 6 4
        finish
        ;;
    engine)
        build ./sim/cmd/engine
        grep -vx TestJourneys "$work/tests" >"$work/others"
        mv "$work/others" "$work/tests"
        deal 3 4
        finish
        ;;
    journeys)
        build ./sim/cmd/engine
        # TestJourneys has more than 140 cases, and each waits for its own databases
        # part of the time, so many go at once. The other tests start real engines
        # and have limits in seconds, so there only a few do.
        start journeys '^TestJourneys$' 12
        finish
        ;;
    rest)
        others="$(go list ./sim/repo/pg ./sim/cmd/engine)"
        packages="$(go list ./... | grep -vxF "$others")"
        # Both without quotes: an empty RACE is no argument, and each package is one.
        # -vet=off: the job "Go checks" runs all of go vet.
        go test $RACE -vet=off -count=1 -timeout "$limit" $packages
        ;;
    *)
        echo "usage: go-tests.sh pg | engine | journeys | rest" >&2
        exit 2
        ;;
esac
