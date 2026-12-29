# Banyan: notes for contributors

- `server/cmd/banyan` is the CLI and the server; `server/internal/<package>` holds the packages. A package imports only
  packages of its own layer or a lower one (`server/internal/app/layers_test.go`).
- `apps/web` is the React app. `make build` embeds it in the binary (`-tags webdist`).
- `packages/api` holds the OpenAPI file and the generated client. A new route needs its entry in
  `packages/api/src/generated/openapi.json`; then run `bun run api:generate` in `apps/web`.
- `demo/company` is the sample company. `server/internal/agents` is the agent gateway.

## Database

- SQLite only. Write placeholders as `$1, $2, …`. Build dynamic SQL with `db.NewSqlBuilder`.
- Flags are 0/1 `BIGINT` columns: bind `int64`, scan into `db.Flag`.
- A write to one workspace uses `database.WorkspaceTransaction`; a write to shared rows uses
  `database.ImmediateTransaction`. Keep both short: no network call and no heavy work inside.
- Make a migration with `make new-migration name=<name>`. Do not edit a migration that is released.

## Checks

- Run the tests of what you changed: `go test ./server/internal/<package>/`, and `bun run test` in `apps/web`.
- `make check` runs everything. Format Go with `gofmt`.
- Everything in the repository is in English.

## UI

Help text goes in a tooltip (`SettingsCard`'s `description`, `TitleTip` or `InfoTip`), not in a paragraph under a title.
