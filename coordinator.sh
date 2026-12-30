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
# village_sql and coordinator_sql QUERY [PSQL OPTIONS]: psql does the quoting of :'name' for a
# script on stdin, not for -c.
sql() { (cd / && sudo -u postgres psql -X -qtA -F ' ' -v ON_ERROR_STOP=1 -d "$1" "${@:3}" <<< "$2"); }
village_sql() { sql salem "$@"; }
coordinator_sql() { sql salem_coordinator "$@"; }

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

# works NAME ADMIN: it is set up like this already, and answers through nginx.
works() {
    local status
    [ "$(systemctl is-active salem-coordinator || true)" = active ] || return 1
    [ -e /etc/nginx/sites-enabled/salem-coordinator.conf ] || return 1
    status="$(curl -sSk --noproxy '*' --max-time 5 -o /dev/null -w '%{http_code}' \
        --resolve "$1:443:127.0.0.1" "https://$1/api/overview" || true)"
    [ "$status" = "$([ "$2" = true ] && echo 401 || echo 404)" ]
}

switch_off() {
    local name others
    name="$(helper setting "$SETTINGS" coordinator_server_name)"
    if [ -z "$name" ] && [ ! -e /etc/nginx/sites-enabled/salem-coordinator.conf ]; then
        echo "No coordinator is switched on here."
        return
    fi
    others="$(coordinator_sql "SELECT count(*) FROM village WHERE key_hash IS NOT NULL AND NOT own" 2> /dev/null || echo unknown)"
    echo "This closes all roads between the villages at ${name:-this coordinator}. Villages of other owners: $others."
    echo "Whoever is on a journey cannot come home until it is on again, or until his own village takes him back after some time."
    answer "Switch it off? (y/n)" n
    case "$ANSWER" in y|Y|yes) ;; *) stop "Nothing is changed." ;; esac
    play '{"coordinator_server_name": ""}' || stop "It is not switched off. Correct what the message above says, and run this again."
    helper store "$SETTINGS" <<< '{"coordinator_server_name": null, "coordinator_admin": null}'
    echo
    echo "The coordinator is off. Its database stays: with the same host name, coordinator.sh"
    echo "brings it back with all its villages."
}

set_up() {
    local village_host village old_name name old_admin admin email state address signs_of key_hash problem
    local id row its_name its_id its_hash its_address own invitation said answers

    # --- Look, ask and check. Nothing is changed before all of it is right.
    [ "$(engine_state)" = active ] || stop "The village does not run, and it has to join. Start it first: systemctl start salem-engine"
    village_host="$(helper setting "$SETTINGS" village_server_name)"
    [ -n "$village_host" ] || stop "local-secrets.yml has no village_server_name. Run reinstall.sh first."
    village="$(village_sql "SELECT value FROM setting WHERE key = 'village_name'")"
    village="${village:-Salem}"
    id="$(village_sql "SELECT value FROM setting WHERE key = 'village_id'")"
    [ -n "$id" ] || stop "The village has no id yet. Run deploy.sh first."

    old_name="$(helper setting "$SETTINGS" coordinator_server_name)"
    old_admin="$(helper setting "$SETTINGS" coordinator_admin)"
    email="$(helper setting "$SETTINGS" certbot_email)"

    echo "The coordinator needs a host name of its own, which points to this server in DNS."
    answer "Host name of the coordinator (e.g. world.example.com)" "${old_name,,}"
    name="${ANSWER,,}"
    [[ "$name" =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*\.[a-z]([a-z0-9-]*[a-z0-9])?$ ]] \
        || stop "That is not a host name like world.example.com. Nothing is changed."
    [ "$name" != "${village_host,,}" ] || stop "That is the host name of the village. The coordinator needs another one. Nothing is changed."
    [ -z "$old_name" ] || [ "$name" = "${old_name,,}" ] \
        || stop "This coordinator is ${old_name,,}, and every village has that address. It cannot get another name while villages use it. Nothing is changed."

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

    { read -r state; read -r address; read -r signs_of; read -r key_hash; } < <(helper member "$MEMBER") || true
    # Without the file, the setting still knows that there was one.
    if [ "$state" = none ] && [ ! -e "$MEMBER" ]; then
        address="$(village_sql "SELECT value FROM setting WHERE key = 'coordinator_address'")"
        signs_of="$address"
    fi
    if [ -n "$address" ] && [ "$address" != "wss://$name/link" ]; then
        stop "$village belongs to another coordinator: $address. It has to leave that one first. Nothing is changed."
    fi
    if [ "${signs_of:-wss://$name/link}" != "wss://$name/link" ] &&
        [ "$(village_sql "SELECT count(*) FROM village_object WHERE leads_to <> '{}'")" != 0 ]; then
        stop "The road signs of $village still lead to villages at another coordinator: $signs_of. Take them away first. Nothing is changed."
    fi

    # --- The service.
    echo
    if works "$name" "$admin" && [ "$name" = "${old_name,,}" ] && [ "$admin" = "${old_admin:-false}" ]; then
        step "[1/3] The coordinator runs already."
    else
        step "[1/3] Setting up the coordinator..."
        play "{$answers, \"coordinator_admin\": $admin}" \
            || stop "The coordinator is not set up. The village runs as before, and no setting is stored. Correct what the message above says, and run this again."
        # Only now, so that a try that failed does not stop the next deploy of the village.
        helper store "$SETTINGS" <<< "{$answers, \"coordinator_admin\": $([ "$admin" = true ] && echo true || echo null)}"
    fi

    # --- The village. villagename.Key compares names by their letters.
    row="$(coordinator_sql "SELECT coalesce(village_id::text, '-'), coalesce(encode(key_hash, 'hex'), '-'), own, address, name FROM village
        WHERE village_id = :'id' OR name_key = lower(regexp_replace(:'name', '[^A-Za-z]', '', 'g')) ORDER BY village_id = :'id' DESC NULLS LAST LIMIT 1" -v "id=$id" -v "name=$village")"
    read -r its_id its_hash own its_address its_name <<< "$row" || true
    # One that was invited and never came has no id. Then its address says whose it is.
    if [ -n "$row" ] && [ "$its_id" != "$id" ] && { [ "$its_id" != - ] || [ "$its_address" != "https://${village_host,,}" ]; }; then
        stop "The coordinator runs, but a village of another owner is called $its_name there, so $village cannot join. See: salem-coordinator list"
    fi
    if [ -n "$row" ] && [ "$its_name" != "$village" ]; then
        stop "The coordinator runs, but it knows this village as $its_name, and it is called $village now. A village cannot change its name at a coordinator."
    fi
    if [ -n "$key_hash" ] && [ "$key_hash" = "${its_hash:-}" ] && [ -n "$address" ]; then
        step "[2/3] $village belongs to it already."
    else
        step "[2/3] $village joins it. The village stands still for some seconds..."
        # The invitation has the key: it stays in this variable and goes on over stdin.
        if [ -z "$row" ]; then
            invitation="$(salem-coordinator invite "$village" "https://${village_host,,}" | grep '^{"address":')"
        else
            salem-coordinator address "$village" "https://${village_host,,}" > /dev/null
            invitation="$(salem-coordinator rekey "$village" | grep '^{"address":')"
        fi
        engine_stop || stop "$village has not joined: $ENGINE_FAULT Look at: journalctl -u salem-engine -n 100"
        # As the engine's user, who cannot read this checkout on every server: so the program
        # goes along as a text.
        said=0
        (cd / && runuser -u "$ENGINE_USER" -- /usr/bin/python3 -c "$(cat "$HELPER")" join "$MEMBER" <<< "$invitation") || said=$?
        engine_start || stop "$ENGINE_FAULT Look at: journalctl -u salem-engine -n 100"
        [ "$said" = 0 ] || stop "$village has not joined: its file could not be written. It runs as before. Run this again."
    fi
    # Its admins may let other villages in.
    if [ "${own:-f}" != t ]; then
        salem-coordinator own "$village" > /dev/null
    fi

    step "[3/3] Waiting until $village is connected. It saves first, which takes about a minute..."
    for _ in $(seq 100); do
        said="$(curl -s --max-time 5 "$COORDINATOR/states" | helper linked "$village" 2> /dev/null || echo 'the coordinator does not answer')"
        [ "$said" != yes ] || break
        sleep 2
    done
    [ "$said" = yes ] || stop "The coordinator runs, and $village is not connected: $said. It goes on trying. See: salem-coordinator list"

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
