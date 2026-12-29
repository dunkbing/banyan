#!/usr/bin/env bash
# Fails when the generated API client does not match openapi.json.
set -euo pipefail
output=$(mktemp -d)
trap 'rm -rf "$output"' EXIT
cp packages/api/src/generated/openapi.json "$output"
(cd apps/web && bun run scripts/generate-api.ts "$output/openapi.json" "$output")
diff -ru packages/api/src/generated "$output"
