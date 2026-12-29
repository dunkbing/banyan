SHELL := bash

# Banyan requires an app key. Local targets use this public development key unless the environment or
# .env.local sets one. Never use it for real data.
BANYAN_APP_KEY ?= YmFueWFuLWRldmVsb3BtZW50LWtleS1uby1zZWNyZXQ=
export BANYAN_APP_KEY

VERSION = $(shell bash scripts/version.sh)
tag ?= banyan:$(VERSION)

.PHONY: setup dev test version-check check api api-check new-migration demo db-reset seed e2e build version release-image

setup:
	go version
	bun --version
	bun install --frozen-lockfile
	cd apps/web && bun run build

dev:
	bash scripts/dev.sh

test: version-check
	go test ./server/...
	cd apps/web && bun run test
	cd packages/api && bun run test
	cd packages/editor && bun run test && bun run typecheck

version-check:
	bash scripts/version-check.sh

check: version-check api-check
	cd apps/web && bun run build
	test -z "$$(gofmt -l server)" || { gofmt -l server >&2; exit 1; }
	go vet ./server/...
	go test ./server/...
	cd apps/web && bun run lint
	cd apps/web && bun run test
	cd packages/api && bun run test
	cd packages/editor && bun run test && bun run typecheck
	go build -tags webdist ./server/...

api:
	cd apps/web && bun run api:generate

api-check:
	bash scripts/api-check.sh

# Make a migration file with a UTC timestamp version, e.g. `make new-migration name=task_colors`.
# Add `kind=destructive` to take a backup before it runs.
new-migration:
	@bash scripts/new-migration.sh "$(name)" "$(kind)"

# Run the sample company on http://127.0.0.1:8080. Build once first: `make build`.
demo:
	target/banyan demo

db-reset:
	BANYAN_ENV=development go run ./server/cmd/banyan db-reset --yes

seed:
	BANYAN_ENV=development go run ./server/cmd/banyan seed

e2e:
	bash scripts/e2e.sh

build:
	cd apps/web && bun run build
	go build -tags webdist -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o target/banyan ./server/cmd/banyan

# Print the Banyan version, or set a new one: `make version new=0.2.0`.
version:
	@bash scripts/version.sh $(new)

release-image:
	docker build --build-arg "BANYAN_VERSION=$(VERSION)" -t "$(tag)" .
	docker run --rm "$(tag)" --help
