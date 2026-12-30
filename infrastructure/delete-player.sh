#!/bin/bash
set -euo pipefail

# Deletes a player and everything that the village keeps about him (LLM-1036). The privacy
# policy promises this to everybody who asks.
#
#   sudo bash infrastructure/delete-player.sh NAME
#
# NAME is the account that he logs in with. The village stands still for some seconds. It is all
# or nothing, and nobody can undo it: only a nightly copy of the database still has him, until
# it is a week old.

# As in inventory/production.yml (database_name).
DATABASE=salem
HERE="$(cd "$(dirname "$0")" && pwd)"

# shellcheck source=engine.sh
. "$HERE/engine.sh"

if [ "$EUID" -ne 0 ]; then
    echo "Please run as root (sudo)" >&2
    exit 1
fi
if [ $# -ne 1 ] || [ -z "$1" ]; then
    echo "Usage: delete-player.sh NAME (the account that the player logs in with)" >&2
    exit 1
fi

# Not during a deploy, which stops the engine and changes the database.
exec 9>/run/salem-deploy.lock
if ! flock -n 9; then
    echo "A salem deploy, install, reinstall or another script is running. Try again after it." >&2
    exit 1
fi

# :'login' is psql's own quoting. psql does it for a script on stdin, not for -c.
sql() { (cd / && sudo -u postgres psql -X -d "$DATABASE" -qtA -v ON_ERROR_STOP=1 -v login="$1"); }

CHARACTER="$(sql "$1" <<< "SELECT display_name FROM actor WHERE login_username = :'login'")"
if [ -z "$CHARACTER" ]; then
    echo "No player logs in as $1. A new player is here after a minute. Nothing is changed." >&2
    exit 1
fi
echo "$1 plays $CHARACTER. This deletes the character and all that the village knows of him, for ever."
read -r -p "Type the account name again to go on: " AGAIN || AGAIN=
if [ "$AGAIN" != "$1" ]; then
    echo "Nothing is changed." >&2
    exit 1
fi

# From here to the end neither Ctrl-C nor a lost connection stops the script, or the village would
# stay without its engine.
trap '' INT TERM HUP

# The engine has the player in memory and would write him back.
WAS="$(engine_state)"
if ! engine_stop; then
    echo "Nothing is deleted: $ENGINE_FAULT Look at: journalctl -u salem-engine -n 100" >&2
    exit 1
fi
DELETED=yes
sql "$1" < "$HERE/delete-player.sql" || DELETED=no
STARTED=yes
if [ "$WAS" = active ] && ! engine_start; then
    STARTED=no
    echo "$ENGINE_FAULT Look at: journalctl -u salem-engine -n 100" >&2
fi
if [ "$DELETED" = no ]; then
    echo "Nothing is deleted. The message above says why." >&2
    exit 1
fi

cat <<TEXT

$1 is deleted in the village. Two things are left, in the dashboard of llm-memory-api:

1. What the villagers think of $CHARACTER: under Notes, look in each villager (zbbs-...) for
   context/people/ with that name, and delete the note.
2. The account $1 itself, if he wants that too: under Agents, delete it.

What he said to villagers also leaves llm-memory-api by itself, after the days that its
Configuration page has for conversations and for calls of the models.
TEXT
if [ "$STARTED" = no ]; then
    echo "The village does not run. The message at the top says why." >&2
    exit 1
fi
