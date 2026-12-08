// Command demofiles writes the built-in demos to examples/demos/*.wisp so
// they can be opened, diffed and edited like any other project.
package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/neko233-com/wisp/internal/demo"
	"github.com/neko233-com/wisp/internal/model"
)

func main() {
	dir := "examples/demos"
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	for _, d := range demo.All() {
		p := d.Build()
		p.Notes = d.Description
		path := filepath.Join(dir, d.ID+model.Ext)
		if err := model.Save(path, p); err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", d.ID, err)
			os.Exit(1)
		}
		fmt.Printf("wrote %s\n", path)
	}
}
