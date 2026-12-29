// Package demo holds the fictional company that `banyan demo` loads.
package demo

import (
	"embed"
	"io/fs"
)

//go:embed company
var files embed.FS

// Company is the data folder of the demo company.
func Company() fs.FS {
	company, err := fs.Sub(files, "company")
	if err != nil {
		panic(err)
	}
	return company
}
