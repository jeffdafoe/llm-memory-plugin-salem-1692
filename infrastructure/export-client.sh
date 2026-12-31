#!/bin/bash
# Makes the web build of the client in client/dist: the files of the big subgames
# (client/scripts/subgame_files.gd, LLM-1674), then the main file, which knows their names,
# and a check of both together. It stops at the first thing that fails.
#
#   infrastructure/export-client.sh GODOT CLIENT_FOLDER
set -euo pipefail

godot="$1"
client="$(cd "$2" && pwd)"
dist="$client/dist"

mkdir -p "$dist/subgames"
"$godot" --headless --path "$client" --import
"$godot" --headless --path "$client" --script res://tools/pack_subgames.gd -- "$dist/subgames"
"$godot" --headless --path "$client" --export-release "Web" dist/index.html

# In an empty folder: in the project's own, Godot would find the art there.
empty="$(mktemp -d)"
trap 'rmdir "$empty"' EXIT
cd "$empty"
"$godot" --headless --main-pack "$dist/index.pck" --script res://tools/check_subgames.gd -- "$dist/subgames"
