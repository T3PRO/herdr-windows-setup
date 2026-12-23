//go:build !setup

package payload

import (
	"io/fs"
	"testing/fstest"
)

const Embedded = false

func FS() fs.FS { return fstest.MapFS{} }
