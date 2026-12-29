set shell := ["bash", "-eu", "-o", "pipefail", "-c"]

# Banyan requires an app key. Local recipes use this public development key unless the environment or
# .env.local sets one. Never use it for real data.
export BANYAN_APP_KEY := env("BANYAN_APP_KEY", "YmFueWFuLWRldmVsb3BtZW50LWtleS1uby1zZWNyZXQ=")

setup:
    go version
    bun --version
    just --version
    bun install --frozen-lockfile
    cd apps/web && bun run build

dev:
    #!/usr/bin/env bash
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

test:
    just version-check
    go test ./server/...
    cd apps/web && bun run test
    cd packages/api && bun run test
    cd packages/editor && bun run test && bun run typecheck

version-check:
    #!/usr/bin/env bash
    set -euo pipefail
    web_version=$(bun -e 'console.log(require("./apps/web/package.json").version)')
    go_version=$(sed -n 's/^var version = "\([^"]*\)"$/\1/p' server/cmd/banyan/main.go)
    test -n "$go_version"
    test "$web_version" = "$go_version" || {
        echo "version mismatch: the Go server is $go_version, web app is $web_version" >&2
        exit 1
    }

check:
    just version-check
    cd apps/web && bun run build
    test -z "$(gofmt -l server)" || { gofmt -l server >&2; exit 1; }
    go vet ./server/...
    go test ./server/...
    cd apps/web && bun run lint
    cd apps/web && bun run test
    cd packages/api && bun run test
    cd packages/editor && bun run test && bun run typecheck
    just api-check
    go build -tags webdist ./server/...

api:
    cd apps/web && bun run api:generate

api-check:
    #!/usr/bin/env bash
    set -euo pipefail
    output=$(mktemp -d)
    trap 'rm -rf "$output"' EXIT
    cp packages/api/src/generated/openapi.json "$output"
    (cd apps/web && bun run scripts/generate-api.ts "$output/openapi.json" "$output")
    diff -ru packages/api/src/generated "$output"

# Make a migration file with a UTC timestamp version, e.g. `just new-migration task_colors`.
# Add `destructive` to take a backup before it runs: `just new-migration drop_old_table destructive`.
new-migration name kind="":
    #!/usr/bin/env bash
    set -euo pipefail
    [[ "{{name}}" =~ ^[a-z0-9_]+$ ]] || { echo "use lowercase letters, digits and _ in the name"; exit 1; }
    case "{{kind}}" in "") suffix="" ;; destructive) suffix=".destructive" ;; *) echo "kind must be empty or destructive"; exit 1 ;; esac
    file="$(date -u +%Y%m%d%H%M%S)_{{name}}${suffix}.sql"
    touch "apps/server/migrations/$file"
    echo "apps/server/migrations/$file"

# Run the sample company on http://127.0.0.1:8080. Build once first: `just build`.
demo:
    target/banyan demo

db-reset:
    BANYAN_ENV=development go run ./server/cmd/banyan db-reset --yes

seed:
    BANYAN_ENV=development go run ./server/cmd/banyan seed

e2e:
    #!/usr/bin/env bash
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

build:
    #!/usr/bin/env bash
    set -euo pipefail
    (cd apps/web && bun run build)
    go build -tags webdist -trimpath -ldflags "-s -w -X main.version=$(bash scripts/version.sh)" -o target/banyan ./server/cmd/banyan

# Print the Banyan version, or set a new one: `just version 0.2.0`.
version *new:
    bash scripts/version.sh {{ new }}

release-image tag=("banyan:" + `bash scripts/version.sh`):
    docker build --build-arg "BANYAN_VERSION=$(bash scripts/version.sh)" -t "{{ tag }}" .
    docker run --rm "{{ tag }}" --help
