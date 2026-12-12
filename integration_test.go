package main

import (
	"go/build"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/term"
	"golang.org/x/tools/go/packages"
)

// integration_test.sh provides a convenience wrapper for this test

func TestIntegrationTest(t *testing.T) {
	t.Parallel()

	pkg, err := build.ImportDir(".", 0); if err != nil { t.Fatal(err) }

	tests := make([]struct{ name string }, len(pkg.GoFiles))
	for i, file := range pkg.GoFiles {
		tests[i] = struct{ name string }{name: file}
	}

	fv := &flagVals{
		goModFiles:   "go.mod",
		coverProfile: "testdata/cov.out",
		outDir:       t.TempDir(),
	}

	rg, err := newReportGenerator(fv);                              if err != nil { t.Fatal(err) }
	if  err := rg.registerModPaths(fv);                                err != nil { t.Fatal(err) }
	if  err := rg.primeCaches(t.Context(), packages.Load, io.Discard); err != nil { t.Fatal(err) }
	if  err := rg.writeCovHTMLFiles(t.Context(), io.Discard);          err != nil { t.Fatal(err) }

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			goldenFile := tt.name + ".html"

			wantPath   := filepath.Join("testdata",                        goldenFile)
			gotPath    := filepath.Join(rg.outRoot.Name(), rg.modPaths[0], goldenFile)

			want, err  := os.ReadFile(wantPath); if err != nil { t.Fatal(err) } // #nosec G304
			got,  err  := os.ReadFile( gotPath); if err != nil { t.Fatal(err) } // #nosec G304

			wantLines  := strings.Split(strings.TrimSuffix(string(want), "\n"), "\n")
			gotLines   := strings.Split(strings.TrimSuffix(string( got), "\n"), "\n")

			var rep reporter
			if !cmp.Equal(wantLines, gotLines, cmp.Reporter(&rep)) {
				t.Errorf("mismatch (-want +got):\n%s", strings.Join(rep.diffs, "\n"))
				if term.IsTerminal(getFD(os.Stdout)) {
					_ = exec.Command("meld", wantPath, gotPath).Run() // #nosec G204
				}
			}
		})
	}
}
