#!/usr/bin/env bash
# Says whether a pull request can change what the client tests see (LLM-1696).
#
# Usage: client-affected.sh    reads the changed files, one on each line
# Prints "yes" or "no".
#
# It names what the client tests do NOT read. So a new folder, or anything else that
# nobody thought of here, runs the tests. A client test that starts to read one of
# these must be taken out of the list. Until then, the run on main, which always has
# all the tests, finds what a pull request did not.
#
# There is no such list for the engine: some Go tests read files of the client.
set -euo pipefail

files="$(cat)"
others="$(grep -vE '^((engine|migrations|docs|tools)/|[^/]+\.(md|sh)$)' <<<"$files" || [ $? -eq 1 ])"
if [ -z "$files" ] || [ -n "$others" ]; then
    echo yes
else
    echo no
fi
