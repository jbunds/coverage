package main

import (
	"context"
	"fmt"
	"go/parser"
	"io"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/jbunds/progress"
	"golang.org/x/tools/go/packages"
)

// loadResult holds the result of loading all packages comprising a module.
type loadResult struct {
	pkgs []*packages.Package
	err  error
}

// loadParams holds the channel and progress-reporting configuration for loadPackages.
type loadParams struct {
	loadCh       <-chan loadResult
	elapsed      time.Time
	tickInterval time.Duration
	spinner      []rune
	prog         *progress.Progress
}

// primeCaches populates package directory, AST, and type info maps for all source packages.
func (rg *reportGenerator) primeCaches(ctx context.Context, tags string, pkgLoader pkgLoader, progressWriter io.Writer) error {
	if err := ctx.Err(); err != nil { return err }

	pkgPaths  := rg.pkgPaths()
	pkgToMod  := rg.assignPkgsToMods(pkgPaths)
	totalPkgs := len(pkgPaths)

	pkgsProg := progress.New(ctx, uint64(totalPkgs), progressWriter)
	defer pkgsProg.Close()

	pkgsProg.Report(0, "loading " + strconv.Itoa(totalPkgs) + " packages...")

	var (
		totalASTFiles int
		allPkgs       []*packages.Package
	)

	const tickInterval = 60 * time.Millisecond
	elapsed := time.Now()

	for i, goModFile := range rg.goModFiles {
		var modPkgPaths []string
		for p, modIdx := range pkgToMod {
			if modIdx == i {
				modPkgPaths = append(modPkgPaths, p)
			}
		}
		if len(modPkgPaths) == 0 { continue }
		var buildFlags []string
		if tags != "" {
			buildFlags = []string{"-tags", strings.TrimSpace(tags)}
		}
		cfg := &packages.Config{
			Context:    ctx,
			Fset:       rg.globalFset,
			Dir:        filepath.Dir(goModFile),
			BuildFlags: buildFlags,
			Mode:       packages.NeedName     | // Name, PkgPath
			            packages.NeedFiles    | // GoFiles, OtherFiles
			            packages.NeedSyntax   | // Fset, Syntax
			            packages.NeedTypesInfo, // Fset, TypesInfo (requires NeedSyntax also be set)
			Tests:      false,
		}

		loadCh := make(chan loadResult, 1)

		go func() {
			// the loader builds a single dependency DAG spanning all packages
			// and type-checks each shared dependency once, reusing the
			// resulting *types.Package instance across all importers;
			// this step cannot be trivially optimized
			pkgs, err := pkgLoader.Load(cfg, modPkgPaths...)
			loadCh <- loadResult{pkgs, err}
		}()

		lp := loadParams{
			loadCh:       loadCh,
			elapsed:      elapsed,
			tickInterval: tickInterval,
			spinner:      []rune("⠇⠏⠋⠙⠹⠸⠼⠴⠦⠧"),
			prog:         pkgsProg,
		}

		modPkgs, modASTFiles, err := loadPackages(ctx, lp, totalPkgs)
		if err != nil { return err }

		for _, pkg := range modPkgs {
			if len(pkg.Errors) > 0 {
				fmt.Fprintf(rg.warn, "warning: package %q has type errors; type annotations may be incomplete\n", pkg.PkgPath)
			}
		}

		allPkgs        = append(allPkgs, modPkgs...)
		totalASTFiles += modASTFiles
	}

	astsProg := progress.New(ctx, uint64(totalASTFiles), progressWriter)
	defer astsProg.Close()

	astsProg.Report(0, "indexing " + strconv.Itoa(totalASTFiles) + " source files...")

	for _, pkg := range allPkgs {
		if pkg.Dir != "" {
			rg.pkgDirCache[pkg.PkgPath] = pkg.Dir
		}

		for _, syntaxFile := range pkg.Syntax {
			f := pkg.Fset.File(syntaxFile.Pos())     // non-nil: coverage profile indicates compilation, which implies FileSet registration
			rg.globalTypes[f.Name()] = pkg.TypesInfo // non-nil: go/packages populates TypesInfo when Mode includes NeedTypesInfo and len(Syntax) > 0
			rg.globalASTs [f.Name()] = syntaxFile
			astsProg.Report(1, f.Name())
		}

		rg.parseExcludedFiles(pkg.PkgPath, astsProg)
	}

	return nil
}

// pkgPaths extracts all unique package paths from the
// coverage profile file for subsequent use in primeCaches.
func (rg *reportGenerator) pkgPaths() []string {
	pkgSet := make(map[string]struct{})
	for _, profile := range rg.profiles {
		pkgSet[path.Dir(profile.FileName)] = struct{}{}
	}

	allPaths := make([]string, 0, len(pkgSet))
	for p := range pkgSet { allPaths = append(allPaths, p) }

	return allPaths
}

// assignPkgsToMods maps each package path to the index of the module
// with the longest matching prefix (innermost module in a workspace).
func (rg *reportGenerator) assignPkgsToMods(pkgPaths []string) map[string]int {
	pkgToMod := make(map[string]int, len(pkgPaths))
	for _, p := range pkgPaths {
		bestIdx, bestLen := -1, -1
		for i, modPath := range rg.modPaths {
			if p == modPath || strings.HasPrefix(p, modPath + "/") {
				if len(modPath) > bestLen {
					bestIdx, bestLen = i, len(modPath)
				}
			}
		}
		if bestIdx >= 0 {
			pkgToMod[p] = bestIdx
		}
	}
	return pkgToMod
}

// loadPackages awaits the loading of all packages comprising a module, reporting progress on each tick.
func loadPackages(ctx context.Context, lp loadParams, totalPkgs int) (allPkgs []*packages.Package, totalASTFiles int, err error) {
	if err = ctx.Err(); err != nil { return }

	ticker := time.NewTicker(lp.tickInterval)
	defer ticker.Stop()

	for {
		select {
		case res := <-lp.loadCh:
			if res.err != nil { err = res.err; return }
			allPkgs = append(allPkgs, res.pkgs...)
			lp.prog.Report(float64(len(res.pkgs)), "loaded " + strconv.Itoa(len(allPkgs)) + " packages")
			for _, pkg := range res.pkgs {
				totalASTFiles += len(pkg.Syntax)
			}
			return
		case <-ctx.Done():
			err = ctx.Err()
			return
		case <-ticker.C:
			n := int(time.Since(lp.elapsed) / lp.tickInterval) % len(lp.spinner)
			lp.prog.Report(0, string(lp.spinner[n]) + " type-checking " + strconv.Itoa(totalPkgs) + " package(s)")
		}
	}
}

// parseExcludedFiles parses .go files in the package directory
// excluded by build constraints (e.g., //go:build test)
// and not returned by packages.Load.
func (rg *reportGenerator) parseExcludedFiles(pkgPath string, prog *progress.Progress) {
	dir, ok := rg.pkgDirCache[pkgPath]
	if !ok { return }

	entries, err := rg.fsys.ReadDir(dir)
	if err != nil {
		fmt.Fprintf(rg.warn, "warning: cannot read directory %q: %v\n", dir, err)
		return
	}

	for _, entry := range entries {
		if entry.IsDir()                           ||
		   !strings.HasSuffix(entry.Name(), ".go") ||
		    strings.HasSuffix(entry.Name(), "_test.go") { continue }

		srcFile := filepath.Join(dir, entry.Name())
		if _, exists := rg.globalASTs[srcFile]; exists { continue }

		if !rg.parseAndCache(srcFile) { continue }

		prog.AddTotal(1)
		prog.Report(1, srcFile)
	}
}

// parseAndCache reads, parses, and caches srcFile in globalASTs.
// It emits a warning for a cache miss and for any read / parse
// failure, and returns true on success, false on failure.
func (rg *reportGenerator) parseAndCache(srcFile string) bool {
	fmt.Fprintf(rg.warn, "warning: source file %q not in AST cache; parsing for basic annotations\n", srcFile)

	src, err := rg.fsys.ReadFile(srcFile)
	if err != nil {
		fmt.Fprintf(rg.warn, "warning: cannot read %q: %v\n", srcFile, err)
		return false
	}

	fileAST, err := parser.ParseFile(rg.globalFset, srcFile, src, parser.SkipObjectResolution)
	if err != nil {
		fmt.Fprintf(rg.warn, "warning: cannot parse %q: %v\n", srcFile, err)
		return false
	}

	rg.globalASTs[srcFile] = fileAST
	return true
}
