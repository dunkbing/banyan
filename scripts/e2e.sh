#!/usr/bin/env bash
# Runs the Playwright tests against a server with an empty temporary database. `make e2e`.
set -euo pipefail
data_dir=$(mktemp -d)
server_pid=""
e2e_pid=""
cleanup() {
    for pid in "$server_pid" "$e2e_pid"; do
        [ -z "$pid" ] || kill "$pid" 2>/dev/null || true
    done
    for pid in "$server_pid" "$e2e_pid"; do
        [ -z "$pid" ] || wait "$pid" 2>/dev/null || true
    done
    rm -rf "$data_dir"
}
trap cleanup EXIT
trap 'exit 0' INT TERM
setup_url=$(BANYAN_ENV=development go run ./server/cmd/banyan --database "$data_dir/banyan.sqlite" setup-token init --origin http://127.0.0.1:8888)
BANYAN_ENV=development go run ./server/cmd/banyan --database "$data_dir/banyan.sqlite" --attachments "$data_dir/attachments" --backups "$data_dir/backups" serve --listen 127.0.0.1:18080 --origin http://127.0.0.1:8888 &
server_pid=$!
(cd apps/web && BANYAN_SETUP_URL="$setup_url" bun x playwright test) &
e2e_pid=$!
wait -n "$server_pid" "$e2e_pid"
