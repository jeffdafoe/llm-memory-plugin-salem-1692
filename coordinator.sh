#!/bin/bash
set -euo pipefail

# Sets up a coordinator, through which villages of different owners reach each other, on a
# server that has a village (LLM-1639). The village joins it.
#
#   sudo bash /opt/llm-memory-salem-1692/coordinator.sh        set it up, or change an answer
#   sudo bash /opt/llm-memory-salem-1692/coordinator.sh off    switch it off
#
# It can be run again after a failure. A second run with the same answers changes nothing.
# INSTALL.md has the rest: how other owners join, and what you can see of their villages.

REPO="$(cd "$(dirname "$0")" && pwd)"
SETTINGS="$REPO/infrastructure/local-secrets.yml"
HELPER="$REPO/infrastructure/coordinator-helper.py"
# As in group_vars/all.yml and inventory/production.yml.
ENGINE_USER=salem-engine
MEMBER=/var/lib/salem-engine/coordinator.json
COORDINATOR=http://127.0.0.1:8091

# shellcheck source=infrastructure/engine.sh
. "$REPO/infrastructure/engine.sh"

stop() { echo -e "\n\033[1;31m$1\033[0m" >&2; exit 1; }
step() { echo -e "\033[1m$1\033[0m"; }
helper() { /usr/bin/python3 "$HELPER" "$@"; }
# As the engine's user, because the directory is his. He may not be able to read this checkout, so
# the program goes along as a text.
engine_helper() { (cd / && runuser -u "$ENGINE_USER" -- /usr/bin/python3 -c "$(cat "$HELPER")" "$@"); }
# village_sql and coordinator_sql QUERY [PSQL OPTIONS]: psql does the quoting of :'name' for a
# script on stdin, not for -c.
sql() { (cd / && sudo -u postgres psql -X -qtA -F ' ' -v ON_ERROR_STOP=1 -d "$1" "${@:3}" <<< "$2"); }
village_sql() { sql salem "$@"; }
coordinator_sql() { sql salem_coordinator "$@"; }

has_database() { [ "$(village_sql "SELECT count(*) FROM pg_database WHERE datname = 'salem_coordinator'")" != 0 ]; }

# others: how many villages of other owners have the address of this coordinator.
others() {
    if has_database; then
        coordinator_sql "SELECT count(*) FROM village WHERE key_hash IS NOT NULL AND NOT own"
    else
        echo 0
    fi
}

# look_up VILLAGE ID ITS_ADDRESS: what the coordinator knows of the village on this server: ROW,
# which is empty when it does not know it, KEY_THERE and OWN. It stops when the village cannot join.
look_up() {
    local id address name
    # villagename.Key compares names by their letters.
    ROW="$(coordinator_sql "SELECT coalesce(village_id::text, '-'), coalesce(encode(key_hash, 'hex'), '-'), own, address, name FROM village
        WHERE village_id = :'id' OR name_key = lower(regexp_replace(:'name', '[^A-Za-z]', '', 'g')) ORDER BY village_id = :'id' DESC NULLS LAST LIMIT 1" -v "id=$2" -v "name=$1")"
    read -r id KEY_THERE OWN address name <<< "$ROW" || true
    [ -n "$ROW" ] || return 0
    # One that was invited and never came has no id. Then its address says whose it is.
    if [ "$id" != "$2" ] && { [ "$id" != - ] || [ "$address" != "$3" ]; }; then
        stop "A village of another owner is called $name at this coordinator, so $1 cannot join it. See: salem-coordinator list"
    fi
    if [ "$name" != "$1" ]; then
        stop "This coordinator knows the village on this server as $name, and it is called $1 now. A village cannot change its name at a coordinator."
    fi
}

# kept_name: the host name that the coordinator has, or had until it was switched off.
kept_name() {
    local name
    name="$(helper setting "$SETTINGS" coordinator_server_name)"
    if [ -z "$name" ] && [ -e /etc/salem-coordinator/env ]; then
        name="$(sed -n 's|^COORDINATOR_PUBLIC_URL="wss://\(.*\)/link"$|\1|p' /etc/salem-coordinator/env)"
    fi
    echo "${name,,}"
}

# answer QUESTION DEFAULT: the answer is in ANSWER.
answer() {
    read -r -p "$1 [$2]: " ANSWER || stop "There was no answer. Nothing is changed."
    ANSWER="${ANSWER//[[:space:]]/}"
    ANSWER="${ANSWER:-$2}"
}

# play JSON: sets the coordinator up or takes it away, as each deploy does, but without the
# rest of a deploy. The settings go before those in local-secrets.yml.
play() {
    (cd "$REPO/infrastructure" && ANSIBLE_CONFIG="$PWD/ansible.cfg" \
        ansible-playbook -i inventory/production.yml playbooks/coordinator.yml -e "$1")
}

# ask NAME PATH: the status that nginx on this server gives for a path of the coordinator.
ask() {
    curl -sSk --noproxy '*' --max-time 5 -o /dev/null -w '%{http_code}' --resolve "$1:443:127.0.0.1" "https://$1$2" || true
}

# certificate_fault NAME: why a village would not trust the coordinator's certificate, or nothing.
certificate_fault() {
    curl -sS --noproxy '*' --max-time 5 -o /dev/null --resolve "$1:443:127.0.0.1" "https://$1/link" 2>&1 || true
}

is_active() { [ "$(systemctl is-active "$1" || true)" = active ]; }

# works NAME ADMIN: it is set up like this already, and answers through nginx. Only the coordinator
# answers 401 at /link.
works() {
    is_active salem-coordinator && [ -e /etc/nginx/sites-enabled/salem-coordinator.conf ] &&
        [ "$(ask "$1" /link)" = 401 ] &&
        [ "$(ask "$1" /api/overview)" = "$([ "$2" = true ] && echo 401 || echo 404)" ]
}

switch_off() {
    local name count
    name="$(helper setting "$SETTINGS" coordinator_server_name)"
    if [ -z "$name" ] && [ ! -e /etc/nginx/sites-enabled/salem-coordinator.conf ] && ! is_active salem-coordinator; then
        echo "No coordinator is switched on here."
        return
    fi
    count="$(others)"
    echo "This closes all roads between the villages at $(kept_name). Villages of other owners: $count."
    echo "Whoever is on a journey cannot come home until it is on again, or until his own village takes him back after some time."
    answer "Switch it off? (y/n)" n
    case "$ANSWER" in y|Y|yes) ;; *) stop "Nothing is changed." ;; esac
    play '{"coordinator_server_name": ""}' || stop "It is not switched off. Correct what the message above says, and run this again."
    helper store "$SETTINGS" <<< '{"coordinator_server_name": null, "coordinator_admin": null}'
    echo
    echo "The coordinator is off. Its database stays: with the same host name, coordinator.sh"
    echo "brings it back with all its villages."
}

# enroll VILLAGE ITS_ADDRESS ADDRESS SIGNS_OF ROW: gives the village a key, and writes it into the
# file of its engine, which is stopped. ROW is empty when the coordinator does not know it yet.
enroll() {
    local invitation
    set +x # the key must be in no log
    if [ -z "$5" ]; then
        invitation="$(salem-coordinator invite "$1" "$2")" || return 1
    else
        salem-coordinator address "$1" "$2" > /dev/null || return 1
        invitation="$(salem-coordinator rekey "$1")" || return 1
    fi
    engine_helper join "$MEMBER" "$3" "$4" <<< "$invitation"
}

set_up() {
    local village_host village used_name old_name name old_admin admin email state address signs_of key_hash problem
    local member_was id said answers fault connected=no

    # --- Look, ask and check. Nothing is changed before all of it is right.
    [ "$(engine_state)" = active ] || stop "The village does not run, and it has to join. Start it first: systemctl start salem-engine"
    village_host="$(helper setting "$SETTINGS" village_server_name)"
    [ -n "$village_host" ] || stop "local-secrets.yml has no village_server_name. Run reinstall.sh first."
    village="$(village_sql "SELECT value FROM setting WHERE key = 'village_name'")"
    village="${village:-Salem}"
    id="$(village_sql "SELECT value FROM setting WHERE key = 'village_id'")"
    [ -n "$id" ] || stop "The village has no id yet. Run deploy.sh first."

    old_name="$(helper setting "$SETTINGS" coordinator_server_name)"
    used_name="$(kept_name)"
    old_admin="$(helper setting "$SETTINGS" coordinator_admin)"
    email="$(helper setting "$SETTINGS" certbot_email)"

    echo "The coordinator needs a host name of its own, which points to this server in DNS."
    answer "Host name of the coordinator (e.g. world.example.com)" "$used_name"
    name="${ANSWER,,}"
    [[ "$name" =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.[a-z]([a-z0-9-]*[a-z0-9])?$ ]] \
        || stop "That is not a host name like world.example.com. Nothing is changed."
    [ "$name" != "${village_host,,}" ] || stop "That is the host name of the village. The coordinator needs another one. Nothing is changed."
    if [ -n "$used_name" ] && [ "$name" != "$used_name" ] && [ "$(others)" != 0 ]; then
        stop "The villages of $(others) other owners have $used_name as the address of this coordinator, so it cannot get another name. Nothing is changed."
    fi

    echo "It can also be worked over the web, at https://$name/api, by the admins of llm-memory-api on this server."
    answer "Switch that on? (y/n)" "$([ "$old_admin" = true ] && echo y || echo n)"
    case "$ANSWER" in y|Y|yes) admin=true ;; n|N|no) admin=false ;; *) stop "Answer y or n. Nothing is changed." ;; esac

    answers="\"coordinator_server_name\": \"$name\""
    if [ -z "$email" ]; then
        answer "Email address for Let's Encrypt certificates" ""
        email="$ANSWER"
        # Checked in the next line, so it needs no quoting.
        answers+=", \"certbot_email\": \"$email\""
        [[ "$email" =~ ^[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+$ ]] || stop "That is not an email address. Nothing is changed."
    fi

    problem="$(ip -json address | helper points-here "$name" "$village_host")"
    [ -z "$problem" ] || stop "$problem Nothing is changed."

    member_was="$(engine_helper member "$MEMBER")" || stop "Nobody can read how $village stands with a coordinator: $MEMBER. Nothing is changed."
    IFS='|' read -r state address signs_of key_hash <<< "$member_was"
    # Without a good file, the setting still knows that there was one.
    if [ "$state" = missing ] || [ "$state" = bad ]; then
        address="$(village_sql "SELECT value FROM setting WHERE key = 'coordinator_address'")"
        signs_of="$address"
    fi
    if [ -n "$address" ] && [ "$address" != "wss://$name/link" ]; then
        stop "$village belongs to another coordinator: $address. It has to leave that one first. Nothing is changed."
    fi
    # The same rule as in the engine (Link.join), also when nobody knows any more where they were set.
    if [ "$signs_of" != "wss://$name/link" ] &&
        [ "$(village_sql "SELECT count(*) FROM village_object WHERE leads_to <> '{}'")" != 0 ]; then
        stop "The road signs of $village still lead to villages at ${signs_of:-a coordinator that nobody knows any more}. Take them away first. Nothing is changed."
    fi
    # One that was switched off has its villages still.
    if has_database; then
        look_up "$village" "$id" "https://${village_host,,}"
    fi

    # --- The service.
    echo
    if works "$name" "$admin" && [ "$name" = "${old_name,,}" ] && [ "$admin" = "${old_admin:-false}" ]; then
        step "[1/3] The coordinator runs already."
    else
        step "[1/3] Setting up the coordinator..."
        play "{$answers, \"coordinator_admin\": $admin}" \
            || stop "The coordinator is not set up. The village runs as before, and no setting is stored. Correct what the message above says, and run this again."
        fault="$(certificate_fault "$name")"
        [ -z "$fault" ] || stop "The coordinator runs, but no village would trust its certificate: $fault. No setting is stored. Look at: certbot certificates"
        # Only now, so that a try that failed does not stop the next deploy of the village.
        helper store "$SETTINGS" <<< "{$answers, \"coordinator_admin\": $([ "$admin" = true ] && echo true || echo null)}"
    fi

    # --- The village. The coordinator can have changed since the look above.
    look_up "$village" "$id" "https://${village_host,,}"
    # In every other state the engine does not try to connect.
    if [[ "$state" =~ ^(asking|joined)$ ]] && [ "$key_hash" = "${KEY_THERE:-}" ]; then
        step "[2/3] $village belongs to it already."
    else
        step "[2/3] $village joins it. The village stands still for some seconds..."
        engine_stop || stop "$village has not joined: $ENGINE_FAULT Look at: journalctl -u salem-engine -n 100"
        # Until it has stopped, an admin could change this in the game. And a new key ends the old
        # one, so there is none before all is ready for it.
        said=
        if [ "$(engine_helper member "$MEMBER")" != "$member_was" ]; then
            said="somebody has changed its coordinator meanwhile. Nothing of that is lost."
        elif ! enroll "$village" "https://${village_host,,}" "wss://$name/link" "$signs_of" "$ROW"; then
            said="the message above says why."
        fi
        engine_start || stop "$ENGINE_FAULT Look at: journalctl -u salem-engine -n 100"
        [ -z "$said" ] || stop "The coordinator runs, and so does $village, which has not joined it: $said Run this again."
    fi
    # Its admins may let other villages in.
    if [ "${OWN:-f}" != t ]; then
        salem-coordinator own "$village" > /dev/null
    fi

    step "[3/3] Waiting until $village is connected. It saves first, which takes about a minute..."
    for _ in $(seq 100); do
        if said="$(curl -s --noproxy '*' --max-time 5 "$COORDINATOR/states" | helper linked "$village" 2> /dev/null)"; then
            connected=yes
            break
        fi
        sleep 2
    done
    [ "$connected" = yes ] || stop "The coordinator runs, and $village is not connected: ${said:-the coordinator does not answer}. It goes on trying. See: salem-coordinator list"

    echo -e "\n\033[1;32mThe coordinator runs, and $village is connected.\033[0m"
    echo
    echo "Other owners join with this address:   $name"
    echo "They read a code then, and tell it to you. To see who asks, and to let one in:"
    echo "  sudo salem-coordinator requests"
    echo "  sudo salem-coordinator approve CODE"
}

# In a function, so that bash has read all of it before a deploy can replace this file.
main() {
    [ "$EUID" -eq 0 ] || stop "Please run as root (sudo)"
    if [ $# -gt 1 ] || [ "${1:-off}" != off ]; then
        stop "Usage: coordinator.sh        set it up, or change an answer
       coordinator.sh off    switch it off"
    fi
    [ -e "$SETTINGS" ] || stop "There is no village on this server. Install one first (INSTALL.md): the coordinator needs it."

    # The same lock as deploy.sh: one deploy, install or reinstall at a time.
    exec 9>/run/salem-deploy.lock
    flock -n 9 || stop "Another salem deploy, install or reinstall is running"

    if [ "${1:-}" = off ]; then switch_off; else set_up; fi
}

main "$@"
exit
