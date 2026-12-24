#!/bin/bash
set -euo pipefail

# Creates the accounts of the village on the llm-memory-api of this server: the
# engine's own account, the agents that the villagers think with, and the agents
# that write the villagers' memories at night. agents/agents.json lists them. A village
# with people of its own (LLM-1555) has its own list, village-agents/agents.json, which
# the installer makes (tasks/villager-accounts.yml).
#
# Run it as root, on the server that runs llm-memory-api, before the first start
# of the engine:
#
#   SALEM_ENGINE_KEY      the engine's API key, 64 hexadecimal characters. You
#                         make it (openssl rand -hex 32) and give the same one to
#                         the engine. A new key replaces the old one.
#   SALEM_OPENROUTER_KEY  an OpenRouter API key. All the agents use it.
#   SALEM_OWNER           the llm-memory-api web user who may log in to the village.
#
# They are environment variables, not arguments, because any user on the server
# can read a command line. "sudo NAME=key ..." is such a command line too: set
# them in a root shell.
#
# It creates everything or nothing. A second run adds what is missing, and leaves
# an agent that exists as you set it. To store a new OpenRouter key on all the
# agents, add --replace-provider-key.

BINARY=/usr/local/bin/memory-api
HERE="$(cd "$(dirname "$0")" && pwd)"
SET="$HERE/agents/agents.json"
if grep -qs '^village_people:' "$HERE/local-secrets.yml"; then
    SET="$HERE/village-agents/agents.json"
fi

if [ "$EUID" -ne 0 ]; then
    echo "Please run as root (sudo)" >&2
    exit 1
fi
if [ -z "${SALEM_ENGINE_KEY:-}" ] || [ -z "${SALEM_OWNER:-}" ]; then
    echo "Set SALEM_ENGINE_KEY and SALEM_OWNER. The start of this file describes them." >&2
    exit 1
fi
OPTIONS=()
case "${1:-}" in
    "") ;;
    --replace-provider-key) OPTIONS+=("$1") ;;
    *) echo "Unknown option: $1" >&2; exit 1 ;;
esac
if [ ! -e "$SET" ]; then
    echo "$SET is missing. Run install.sh, which makes it." >&2
    exit 1
fi
if [ ! -x "$BINARY" ]; then
    echo "llm-memory-api is not installed on this server ($BINARY is missing). Install it first." >&2
    exit 1
fi
# Look in the file, do not try the command: a version that does not know it
# ignores the argument and starts a second server.
if ! grep -aq "memory-api create-agents" "$BINARY"; then
    echo "This llm-memory-api is too old: it has no create-agents command. Upgrade it first." >&2
    exit 1
fi

REPORT=$(MEMORY_API_SERVICE_KEY="$SALEM_ENGINE_KEY" MEMORY_API_PROVIDER_KEY="${SALEM_OPENROUTER_KEY:-}" \
    "$BINARY" create-agents "${OPTIONS[@]}" -owner "$SALEM_OWNER" "$SET")
echo "$REPORT"
if [ "$REPORT" != "No changes." ]; then
    # The server reads its settings, the time of the nightly dreams among them,
    # only when it starts.
    if ! systemctl restart memory-api-go; then
        echo "The accounts are saved, but memory-api-go did not restart. Another run of" >&2
        echo "this script does not restart it. Run: systemctl restart memory-api-go" >&2
        exit 1
    fi
fi
