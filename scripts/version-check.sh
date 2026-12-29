#!/usr/bin/env bash
# Fails when the versions of the Go server and the web app differ.
set -euo pipefail
web_version=$(bun -e 'console.log(require("./apps/web/package.json").version)')
go_version=$(sed -n 's/^var version = "\([^"]*\)"$/\1/p' server/cmd/banyan/main.go)
test -n "$go_version"
test "$web_version" = "$go_version" || {
    echo "version mismatch: the Go server is $go_version, web app is $web_version" >&2
    exit 1
}
