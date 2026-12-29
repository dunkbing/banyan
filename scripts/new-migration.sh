#!/usr/bin/env bash
# Makes a migration file: scripts/new-migration.sh <name> [destructive].
set -euo pipefail
name="${1:-}"
kind="${2:-}"
[[ "$name" =~ ^[a-z0-9_]+$ ]] || { echo "use lowercase letters, digits and _ in the name"; exit 1; }
case "$kind" in "") suffix="" ;; destructive) suffix=".destructive" ;; *) echo "kind must be empty or destructive"; exit 1 ;; esac
file="$(date -u +%Y%m%d%H%M%S)_${name}${suffix}.sql"
touch "apps/server/migrations/$file"
echo "apps/server/migrations/$file"
