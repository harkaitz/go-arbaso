package main

import (
	"embed"
	"fmt"
	"io/fs"
	"strings"

	"github.com/harkaitz/go-arbaso"
)

// styleFS embeds the whole style/ tree (style/CULTURE/building.png,
// style/CULTURE/tree.png) into the binary, so the default background
// images work regardless of the working directory or install location.
//
//go:embed style
var styleFS embed.FS

// listStyles prints each embedded style with its description.txt.
func listStyles() error {
	entries, err := styleFS.ReadDir("style")
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		desc, _ := styleFS.ReadFile("style/" + e.Name() + "/description.txt")
		fmt.Printf("%-10s %s\n", e.Name(), strings.TrimSpace(string(desc)))
	}
	return nil
}

func init() {
	sub, err := fs.Sub(styleFS, "style")
	if err != nil {
		panic(err)
	}
	arbaso.StyleFS = sub
}
