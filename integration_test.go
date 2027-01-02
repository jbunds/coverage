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
)

// integration_test.sh provides a convenience wrapper for this test

type opts struct {
	importDir    string // directory passed to build.ImportDir; determines which .go files become subtests
	modFiles     string // path to the go.mod file
	coverProfile string // path to coverage profile file
	goldenDir    string // relative path to directory containing golden .html files
	repoURL      string // required by writeIndexHTMLFile; not derivable from module path
}

func runGoldenComparison(t *testing.T, opts opts) {
	t.Helper()

	pkg, err := build.ImportDir(opts.importDir, 0); if err != nil { t.Fatal(err) }

	tests := make([]struct{ name string }, len(pkg.GoFiles))
	for i, file := range pkg.GoFiles {
		tests[i] = struct{ name string }{name: file}
	}

	fv := &flagVals{
		modFiles:     opts.modFiles,
		coverProfile: opts.coverProfile,
		outDir:       t.TempDir(),
	}

	rg, err := newReportGenerator(fv); if err != nil { t.Fatal(err) }

	t.Cleanup(func() { _ = rg.outRoot.Close() })

	if  err := rg.registerModPaths(fv.modFiles);                            err != nil { t.Fatal(err) }
	if  err := rg.primeCaches(t.Context(), "", stdPkgLoader{}, io.Discard); err != nil { t.Fatal(err) }
	if  err := rg.writeCovHTMLFiles(t.Context(), io.Discard);               err != nil { t.Fatal(err) }

	rg.repoURL = opts.repoURL // required by writeIndexHTMLFile

	tb := &treeBuilder{
		modules:  rg.modules,
		outRoot:  rg.outRoot,
		covState: rg.covState,
	}

	treeHTML, err := tb.buildTree(t.Context(), io.Discard)
	if err != nil { t.Fatal(err) }
	if err := rg.writeIndexHTMLFile(treeHTML); err != nil { t.Fatal(err) }

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			goldenFile := tt.name + ".html"

			wantPath   := filepath.Join(opts.goldenDir,     goldenFile)
			gotPath    := filepath.Join(rg.modules[0].path, goldenFile)

			assertGoldenHTML(t, wantPath, rg.outRoot, gotPath)
		})
	}

	t.Run("index.html", func(t *testing.T) {
		t.Parallel()
		wantPath := filepath.Join(opts.goldenDir, "index.html")
		assertGoldenHTML(t, wantPath, rg.outRoot, "index.html")
	})
		
}

func assertGoldenHTML(t *testing.T, wantPath string, gotRoot rootHandle, gotPath string) {
	t.Helper()

	want, err :=      os.ReadFile(wantPath); if err != nil { t.Fatal(err) } // #nosec G304
	got,  err := gotRoot.ReadFile( gotPath); if err != nil { t.Fatal(err) }

	wantLines := strings.Split(strings.TrimSuffix(string(want), "\n"), "\n")
	gotLines  := strings.Split(strings.TrimSuffix(string( got), "\n"), "\n")

	if rep := new(reporter); !cmp.Equal(wantLines, gotLines, cmp.Reporter(rep)) {
		t.Errorf("mismatch (-want +got):\n%s", strings.Join(rep.diffs, "\n"))
		if term.IsTerminal(getFD(os.Stdout)) {
			_ = exec.CommandContext(t.Context(), "meld", wantPath, gotPath).Run() // #nosec G204
		}
	}
}

func TestSelfHost(t *testing.T) {
	t.Parallel()

	opts := opts{
		importDir:    ".",
		modFiles:     "go.mod",
		coverProfile: "testdata/cov.out",
		goldenDir:    "testdata",
		repoURL:      "https://github.com/jbunds/coverage",
	}

	runGoldenComparison(t, opts)
}

func TestGolden(t *testing.T) {
	t.Parallel()

	opts := opts{
		importDir:    "testdata/golden",
		modFiles:     "testdata/golden/go.mod",
		coverProfile: "testdata/golden/cov.out",
		goldenDir:    "testdata/golden",
		repoURL:      "https://github.com/jbunds/coverage",
	}

	runGoldenComparison(t, opts)
}
