# Stops and starts the engine of the village, for the scripts that source this file
# (make-admin.sh, coordinator.sh and delete-player.sh). They hold the lock of deploy.sh, so no deploy does the
# same meanwhile. When something fails, ENGINE_FAULT says what, and the function returns 1.

# As in group_vars/all.yml (engine_port).
ENGINE=http://127.0.0.1:8090
ENGINE_FAULT=

engine_state() { systemctl is-active salem-engine || true; }

engine_stop() {
    if [ "$(engine_state)" != active ]; then
        return 0
    fi
    # On this signal the engine saves the village and stops. It goes on running if
    # it cannot save.
    if ! systemctl kill -s WINCH salem-engine; then
        ENGINE_FAULT="the engine could not be told to stop."
        return 1
    fi
    for _ in $(seq 60); do
        case "$(engine_state)" in inactive|failed) break ;; esac
        sleep 2
    done
    case "$(engine_state)" in
        inactive) ;;
        failed) ENGINE_FAULT="the engine did not stop as it should. It is not running now."; return 1 ;;
        *) ENGINE_FAULT="the engine did not stop. It may be unable to save the village."; return 1 ;;
    esac
}

engine_start() {
    if ! systemctl start salem-engine; then
        ENGINE_FAULT="the engine did not start."
        return 1
    fi
    # It answers when it has loaded the village. 401: this call has no login.
    for _ in $(seq 60); do
        if [ "$(curl -s --noproxy '*' --max-time 10 -o /dev/null -w '%{http_code}' "$ENGINE/api/village/world" || true)" = 401 ]; then
            return 0
        fi
        sleep 1
    done
    ENGINE_FAULT="the engine does not answer."
    return 1
}
