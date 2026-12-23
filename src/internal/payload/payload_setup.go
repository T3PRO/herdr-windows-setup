//go:build setup

package payload

import (
	"embed"
	"io/fs"
)

//go:embed all:data
var files embed.FS

const Embedded = true

func FS() fs.FS {
	sub, err := fs.Sub(files, "data")
	if err != nil {
		panic(err)
	}
	return sub
}
