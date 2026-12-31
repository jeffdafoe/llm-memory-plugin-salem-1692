#!/usr/bin/env bash
# Runs every client/tests/*_test.gd with headless Godot, one suite for each
# processor at a time (LLM-1696). Import the project first.
#
# Usage, from the top of the repository: .github/scripts/client-tests.sh
#
# GODOT is the Godot program (default: godot). AT_A_TIME overrides how many
# suites run at a time.
#
# A suite fails when Godot exits with an error, and also when its output has a
# SCRIPT ERROR line: a GDScript runtime error ends only the function it happens
# in, so a suite can skip a whole test and still exit 0 (LLM-480).
set -euo pipefail

cd "$(dirname "${BASH_SOURCE[0]}")/../.."
export GODOT="${GODOT:-godot}"
work="$(mktemp -d)"
export work

run_suite() {
    local name="$1" status=0 start=$SECONDS
    # Each suite has a user:// folder of its own, because some suites write files
    # there that others read (sound.cfg, talk_panel_height.json).
    mkdir "$work/$name.data"
    XDG_DATA_HOME="$work/$name.data" timeout --kill-after=10s 300 \
        "$GODOT" --headless --path client --script "res://tests/$name" >"$work/$name.log" 2>&1 || status=$?
    echo "$status" >"$work/$name.status"
    echo "$name: exit $status after $((SECONDS - start)) s"
}
export -f run_suite

shopt -s nullglob
suites=(client/tests/*_test.gd)
if [ "${#suites[@]}" -eq 0 ]; then
    echo "::error::no client/tests/*_test.gd found"
    exit 1
fi
# || true: what counts is the status that each suite leaves, which is read below.
printf '%s\0' "${suites[@]##*/}" |
    xargs -0 -P "${AT_A_TIME:-$(nproc)}" -I{} bash -c 'run_suite "$1"' _ {} || true

# The logs come after all suites have ended, so that two suites never mix.
failed=0
for path in "${suites[@]}"; do
    name="${path##*/}"
    # A suite that left no status never ran to its end. It counts as failed.
    status="$(cat "$work/$name.status" 2>/dev/null || echo "no result")"
    # grep ends with 0 for a match and 1 for none. Anything else means that it could
    # not read the output, which must not pass as "no errors".
    errors=0
    grep -q "SCRIPT ERROR" "$work/$name.log" || errors=$?
    problem=""
    if [ "$status" != 0 ]; then
        problem="$name exited with: $status"
    elif [ "$errors" -eq 0 ]; then
        problem="$name hit a GDScript runtime error, so a test was skipped, not passed"
    elif [ "$errors" -ne 1 ]; then
        problem="the output of $name could not be read (grep ended with $errors)"
    fi
    if [ -n "$problem" ]; then
        failed=$((failed + 1))
        echo "::error::$problem"
        cat "$work/$name.log" || true
    else
        echo "::group::$name"
        cat "$work/$name.log"
        echo "::endgroup::"
    fi
done
echo "${#suites[@]} suites, $failed failed"
[ "$failed" -eq 0 ]
