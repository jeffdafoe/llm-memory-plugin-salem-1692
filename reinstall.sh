#!/bin/bash
set -e

# Check if running as root
if [ "$EUID" -ne 0 ]; then
    echo "Please run as root (sudo)"
    exit 1
fi

# The same lock as deploy.sh: one deploy, install or reinstall at a time.
exec 9>/run/salem-deploy.lock
if ! flock -n 9; then
    echo "Another salem deploy, install or reinstall is running"
    exit 1
fi

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"

echo -e "\033[1;33m==================================="
echo "     Salem 1692 Reinstall"
echo -e "===================================\033[0m"
echo
echo -e "\033[1;33mPress Enter to keep existing values, or type a new value.\033[0m"
echo

cd "$SCRIPT_DIR/infrastructure"
export ANSIBLE_CONFIG="$SCRIPT_DIR/infrastructure/ansible.cfg"
ansible-playbook -i inventory/production.yml playbooks/setup.yml --extra-vars "reconfigure=true"
ansible-playbook -i inventory/production.yml playbooks/deploy.yml --extra-vars "run_migrations=true"
