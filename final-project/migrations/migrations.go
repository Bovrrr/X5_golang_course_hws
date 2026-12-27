// Package migrations embeds the SQL schema migrations of every service.
package migrations

import (
	"embed"
	"io/fs"
)

//go:embed orders/*.sql catalog/*.sql cart/*.sql
var files embed.FS

func Orders() fs.FS  { return sub("orders") }
func Catalog() fs.FS { return sub("catalog") }
func Cart() fs.FS    { return sub("cart") }

func sub(dir string) fs.FS {
	service, err := fs.Sub(files, dir)
	if err != nil {
		panic(err) // the directory names are constants
	}
	return service
}
