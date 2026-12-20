package main

import (
	"fmt"
	"io/fs"
	"path/filepath"
)

// writeStaticFiles writes the static files required by the coverage report to the user-specified path.
func (rg *reportGenerator) writeStaticFiles() error {
	for _, file := range rg.staticFiles {
		outFile   := filepath.Base(file)
		data, err := fs.ReadFile(rg.embeddedFiles, file)
		if err != nil {
			return fmt.Errorf("cannot read %q: %w", file, err)
		}
		if err := rg.outRoot.WriteFile(outFile, data, 0o600); err != nil {
			return fmt.Errorf("cannot write %q: %w", outFile, err)
		}
	}
	return nil
}
