#!/usr/bin/env bash
# Runs the API and the web server; both follow source changes. `make dev`.
set -euo pipefail
if [ -f .env.local ]; then
    set -a
    source .env.local
    set +a
fi
api_port="${BANYAN_DEV_API_PORT:-8080}"
web_port="${BANYAN_DEV_WEB_PORT:-8888}"
# The address the web server listens on; `0.0.0.0` opens it to the local network. The API stays on
# 127.0.0.1 (Banyan refuses another address in development); the web server proxies it.
dev_host="${BANYAN_DEV_HOST:-127.0.0.1}"
server_pid=""
web_pid=""
cleanup() {
    for pid in "$server_pid" "$web_pid"; do
        [ -z "$pid" ] || kill "$pid" 2>/dev/null || true
    done
    for pid in "$server_pid" "$web_pid"; do
        [ -z "$pid" ] || wait "$pid" 2>/dev/null || true
    done
}
trap cleanup EXIT
trap 'exit 0' INT TERM
BANYAN_DEV_API_PORT="${api_port}" BANYAN_DEV_WEB_PORT="${web_port}" scripts/dev-server-watch.sh &
server_pid=$!
(cd apps/web && VITE_API_PROXY="http://127.0.0.1:${api_port}" bun run dev -- --host "${dev_host}" --port "${web_port}" --strictPort) &
web_pid=$!
wait -n "$server_pid" "$web_pid"
