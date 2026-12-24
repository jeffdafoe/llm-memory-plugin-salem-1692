#!/bin/bash
set -euo pipefail

# Makes a player an admin of the village. An admin can change the village in the
# editor of the game: buildings, villagers, the land.
#
#   sudo bash infrastructure/make-admin.sh NAME
#
# NAME is the account that the player logs in with. He must have made his
# character first. The engine reads the mark only when it starts, so this script
# restarts it, as a deploy does. The village stands still for some seconds.
#
# There is no such command in the game. Only someone with root on the server can
# make an admin.

# As in inventory/production.yml (database_name) and group_vars/all.yml (engine_port).
DATABASE=salem
ENGINE=http://127.0.0.1:8090

if [ "$EUID" -ne 0 ]; then
    echo "Please run as root (sudo)" >&2
    exit 1
fi
if [ $# -ne 1 ] || [ -z "$1" ]; then
    echo "Usage: make-admin.sh NAME (the account that the player logs in with)" >&2
    exit 1
fi

# Not during a deploy, which stops the engine and changes the database.
exec 9>/run/salem-deploy.lock
if ! flock -n 9; then
    echo "A salem deploy, install, reinstall or another make-admin.sh is running. Try again after it." >&2
    exit 1
fi

# :'login' is psql's own quoting. psql does it for a script on stdin, not for -c.
# The engine never writes this column, so it can run meanwhile.
MARKED=$(cd / && sudo -u postgres psql -X -d "$DATABASE" -qtA -v ON_ERROR_STOP=1 -v login="$1" <<'SQL'
UPDATE actor SET admin = true WHERE login_username = :'login' RETURNING 1;
SQL
)
if [ "$MARKED" != 1 ]; then
    echo "No player logs in as $1. Log in to the village, make a character, wait a minute" >&2
    echo "for the village to save it, and run this again. Nothing is changed." >&2
    exit 1
fi

# From here on the mark is in the database, whatever happens.
not_yet() {
    echo "$1 is marked as an admin in the database, but $2" >&2
    echo "The mark counts from the next start of the engine." >&2
    echo "Look at: journalctl -u salem-engine -n 100" >&2
    exit 1
}
state() { systemctl is-active salem-engine || true; }

if [ "$(state)" = active ]; then
    # On this signal the engine saves the village and stops. It goes on running if
    # it cannot save.
    systemctl kill -s WINCH salem-engine || not_yet "$1" "the engine could not be told to stop."
    for _ in $(seq 60); do
        case "$(state)" in inactive|failed) break ;; esac
        sleep 2
    done
    case "$(state)" in
        inactive) ;;
        failed) not_yet "$1" "the engine did not stop as it should. It is not running now." ;;
        *) not_yet "$1" "the engine did not stop. It may be unable to save the village." ;;
    esac
fi
systemctl start salem-engine || not_yet "$1" "the engine did not start."
# It answers when it has loaded the village. 401: this call has no login.
for _ in $(seq 60); do
    if [ "$(curl -s -o /dev/null -w '%{http_code}' "$ENGINE/api/village/world" || true)" = 401 ]; then
        echo "$1 is an admin now. Load the game again in the browser."
        exit 0
    fi
    sleep 1
done
not_yet "$1" "the engine does not answer."
