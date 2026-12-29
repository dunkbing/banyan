// Package migrations holds the SQL migration files. A file must never change once a database applied it.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
