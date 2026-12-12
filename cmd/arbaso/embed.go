package main

import (
	"embed"
	"io/fs"

	"github.com/harkaitz/go-arbaso"
)

// styleFS embeds the whole style/ tree (style/CULTURE/building.png,
// style/CULTURE/tree.png) into the binary, so the default background
// images work regardless of the working directory or install location.
//
//go:embed style
var styleFS embed.FS

func init() {
	sub, err := fs.Sub(styleFS, "style")
	if err != nil {
		panic(err)
	}
	arbaso.StyleFS = sub
}
