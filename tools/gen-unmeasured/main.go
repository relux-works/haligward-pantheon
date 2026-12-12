// Command gen-unmeasured refreshes the availability-only model declarations.
package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/relux-works/haligward-pantheon/internal/unmeasured"
)

func main() {
	root := flag.String("root", ".", "module root")
	flag.Parse()
	if err := generate(filepath.Join(*root, "pkg", "vendorplugin")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func generate(dir string) error {
	data, err := os.ReadFile(filepath.Join(dir, "benchdata", "unmeasured_models.json"))
	if err != nil {
		return err
	}
	rows, err := unmeasured.Decode(data)
	if err != nil {
		return err
	}
	for _, binding := range unmeasured.Bindings {
		path := filepath.Join(dir, binding)
		source, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		generated, err := unmeasured.Render(binding, source, rows)
		if err != nil {
			return err
		}
		if !bytes.Equal(source, generated) {
			if err := os.WriteFile(path, generated, 0o644); err != nil {
				return err
			}
		}
	}
	return nil
}
