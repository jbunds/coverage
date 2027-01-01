package main

import (
	"context"
	"errors"
	"html"
	"io"
	"io/fs"
	"math"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/jbunds/progress"
	"golang.org/x/sync/errgroup"
)

// treeBuilder renders the source tree HTML fragment.
type treeBuilder struct {
	modules  []modSpec          // resolved module specs: go.mod file (go.dev/ref/mod#glos-go-mod-file) + module path (go.dev/ref/mod#glos-module-path)
	outRoot  rootHandle         // output root for the generated HTML files, per -outdir
	covState *coverageState     // accumulated coverage data
	counter  atomic.Uint64      // ID for each subdirectory node (<input type="checkbox"> and its <label>)
	prog     *progress.Progress // incremental progress tracker
}

// scanState holds per-iteration state during recursive
// directory traversal and incremental progress tracking.
type scanState struct {
	parentPath string      // package prefix for the current branch
	modPath    string      // module currently being walked
	entry      fs.DirEntry // directory entry currently being processed
	indent     int         // <ul> nesting depth (2 spaces per level)
	budget     float64     // progress budget allocated for this branch
}

// entryResult stores the results of processing a directory
// entry containing the generated *.go.html files.
type entryResult struct {
	pkgPath     string // package path (https://go.dev/ref/mod#glos-package-path)
	srcBasename string // subdirectory or file basename of a directory entry in the source tree
	html        string // HTML fragment for the entry
	covered     uint64 // weighted covered statement count
	total       uint64 // total statement count
}

// htmlBuilder renders source tree HTML fragments.
type htmlBuilder struct {
	indent int    // <ul> nesting depth (2 spaces per level)
	subDir string // subdirectory name
	itemID string // subdirectory node ID ("tree-item-%d")
}

// buildTree traverses the module-qualified output directory and returns
// the complete <ul> HTML fragment representing the source tree, with
// per-file and aggregate per-subdirectory coverage percentages.
func (tb *treeBuilder) buildTree(ctx context.Context, progressWriter io.Writer) (string, error) {
	if err := ctx.Err(); err != nil { return "", err }

	tb.prog = progress.New(ctx, 0, progressWriter)
	defer tb.prog.Close()

	modBudgets := splitBudget(tb.prog.InitialBudget(), len(tb.modules))
	rootNode   := &trieNode{children: make(map[string]*trieNode)}

	for i, mod := range tb.modules {
		entries, err := tb.outRoot.ReadDir(mod.path)
		if err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return "", err
			}
			continue // skip modules with no coverage entries (e.g., doc / tools / meta modules referenced in a go.work file)
		}

		results, err := tb.scanEntries(ctx, mod.path, entries, modBudgets[i])
		if err != nil { return "", err }

		var modCovered, modTotal uint64
		var sb strings.Builder

		for _, res := range results {
			sb.WriteString(res.html)
			modCovered += res.covered
			modTotal   += res.total
		}

		rootNode.insert(mod.path, sb.String(), modCovered, modTotal)
	}

	return rootNode.renderHTML(&tb.counter), nil
}

// scanEntries processes each entry in a directory, collecting the resulting
// tree nodes and aggregating their statement and coverage counts.
func (tb *treeBuilder) scanEntries(ctx context.Context, modPath string, entries []fs.DirEntry, budget float64) ([]*entryResult, error ) {
	if err := ctx.Err(); err != nil { return nil, err }

	results    := make([]*entryResult, len(entries))
	budgets    := splitBudget(budget,  len(entries))
	baseIndent := 2 * strings.Count(modPath, "/") + 3 // initial nesting depth: root <ul>, current subdir <li>, and inner <ul> wrapping source file <li> elements

	group, gCtx := errgroup.WithContext(ctx)
	group.SetLimit(runtime.NumCPU())

	for i, entry := range entries {
		if err := gCtx.Err(); err != nil { break }
		group.Go(func() error {
			st := &scanState{
				parentPath: modPath,
				modPath:    modPath,
				entry:      entry,
				indent:     baseIndent,
				budget:     budgets[i],
			}
			res, err := tb.processEntry(gCtx, st)
			if err != nil { return err }

			results[i] = res
			return nil
		})
	}

	if err := group.Wait(); err != nil {
		return nil, err
	}

	return results, nil
}

// processEntry recursively builds ordered HTML tree nodes and aggregates
// coverage metrics for individual files and subdirectories.
func (tb *treeBuilder) processEntry(ctx context.Context, st *scanState) (*entryResult, error) {
	if err := ctx.Err(); err != nil { return nil, err }

	isDir        := st.entry.IsDir()
	isTargetFile := !isDir && strings.HasSuffix(st.entry.Name(), ".go.html")

	if !isDir && !isTargetFile {
		tb.prog.Report(st.budget, st.entry.Name())
		return &entryResult{}, nil
	}

	srcBasename := strings.TrimSuffix(st.entry.Name(), ".html")
	pkgPath     := path.Join(st.parentPath, srcBasename)

	if isDir {
		// skip if this directory is the root of a sibling module:
		// each module's tree is rendered independently, so descending
		// would duplicate entries that belong to the other module
		for _, otherMod := range tb.modules {
			if otherMod.path != st.modPath && pkgPath == otherMod.path {
				tb.prog.Report(st.budget, st.entry.Name())
				return &entryResult{}, nil
			}
		}
		return tb.processDir(ctx, st, pkgPath, srcBasename)
	}

	return tb.processFile(st, pkgPath, srcBasename)
}

// processDir renders a <li> tree-node for a directory, with nested <li> nodes for
// its subdirectories and source files, including aggregated coverage percentage.
func (tb *treeBuilder) processDir(ctx context.Context, st *scanState, pkgPath, srcBasename string) (*entryResult, error) {
	if err := ctx.Err(); err != nil { return nil, err }

	subDirEntries, err := tb.outRoot.ReadDir(filepath.Join(st.parentPath, st.entry.Name()))
	if err != nil {
		return nil, err
	}

	var subDirSB strings.Builder
	var dirCovered, dirStatements atomic.Uint64

	if len(subDirEntries) > 0 {
		budgets      := splitBudget(st.budget, len(subDirEntries))
		childResults := make([]*entryResult, len(subDirEntries))

		group, gCtx := errgroup.WithContext(ctx)
		group.SetLimit(runtime.NumCPU())

		for i, subDirEntry := range subDirEntries {
			group.Go(func() error {
				childState := &scanState{
					parentPath: pkgPath,
					modPath:    st.modPath,
					entry:      subDirEntry,
					indent:     st.indent + 2,
					budget:     budgets[i],
				}
				res, err := tb.processEntry(gCtx, childState)
				if err != nil { return err }

				childResults[i] = res
				return nil
			})
		}

		if err := group.Wait(); err != nil {
			return nil, err
		}

		for _, res := range childResults {
			dirCovered.Add(res.covered)
			dirStatements.Add(res.total)
			subDirSB.WriteString(res.html)
		}
	}

	res := &entryResult{
		pkgPath:     pkgPath,
		srcBasename: srcBasename,
		html:        subDirSB.String(),
		covered:     dirCovered.Load(),
		total:       dirStatements.Load(),
	}

	// itemID is unique but non-deterministic when a directory has >= 2 subdirectories
	// (counter order depends on goroutine scheduling)
	//
	// checkbox / label pairing requires only uniqueness

	itemID := "tree-item-" + strconv.FormatUint(tb.counter.Add(1), 10)
	hb     := &htmlBuilder{indent: st.indent, itemID: itemID, subDir: srcBasename}
	hb.renderSubDirHTML(res)

	return res, nil
}

// processFile renders a single <li> tree-node for a Go source file, including its coverage percentage.
func (tb *treeBuilder) processFile(st *scanState, pkgPath, srcBasename string) (*entryResult, error) {
	cov     := tb.covState.cov[pkgPath]
	percent := formatCov(cov.covered, cov.total)

	var sb strings.Builder

	sb.Grow(st.indent * 2 + 128) // rough pre-allocation to avoid reallocations; should cover most cases
	sb.WriteString(strings.Repeat("  ", st.indent))
	sb.WriteString(`<li><div class="tree-node"><span class="src"><a href="`)
	sb.WriteString(html.EscapeString(path.Join(st.parentPath, st.entry.Name())))
	sb.WriteString(`">`)
	sb.WriteString(html.EscapeString(srcBasename))
	sb.WriteString(`</a></span> <span class="cov">`)
	sb.WriteString(percent)
	sb.WriteString("</span></div></li>\n")

	tb.prog.Report(st.budget, pkgPath)

	return &entryResult{
		pkgPath:     pkgPath,
		srcBasename: srcBasename,
		html:        sb.String(),
		covered:     cov.covered,
		total:       cov.total,
	}, nil
}

// renderSubDirHTML wraps pre-rendered child nodes in a <li> subdirectory
// tree-node, with its name and aggregated coverage percentage.
func (hb *htmlBuilder) renderSubDirHTML(res *entryResult) {
	indent  := strings.Repeat("  ", hb.indent)
	itemID  := html.EscapeString(hb.itemID)
	subDir  := html.EscapeString(hb.subDir)
	percent := formatCov(res.covered, res.total)

	var sb strings.Builder

	sb.WriteString(indent)
	sb.WriteString("<li>\n")
	sb.WriteString(indent)
	sb.WriteString(`  <input type="checkbox" id="`)
	sb.WriteString(itemID)
	sb.WriteString("\"/>\n")
	sb.WriteString(indent)
	sb.WriteString("  <div class=\"tree-node\">\n")
	sb.WriteString(indent)
	sb.WriteString(`    <label for="`)
	sb.WriteString(itemID)
	sb.WriteString(`"><span class="icon"></span>`)
	sb.WriteString(subDir)
	sb.WriteString("</label>\n")
	sb.WriteString(indent)
	sb.WriteString(`    <span class="cov">`)
	sb.WriteString(percent)
	sb.WriteString("</span>\n")
	sb.WriteString(indent)
	sb.WriteString("  </div>\n")
	sb.WriteString(indent)
	sb.WriteString("  <ul>\n")
	sb.WriteString(res.html)
	sb.WriteString(indent)
	sb.WriteString("  </ul>\n")
	sb.WriteString(indent)
	sb.WriteString("</li>\n")

	res.html = sb.String()
}

// splitBudget divides a progress budget into n child allocations,
// with the last child absorbing any remainder.
func splitBudget(total float64, n int) []float64 {
	if n <= 0 { return []float64{} } // defensive; callers are expected to pass n ≥ 1
	budgets := make([]float64, n)
	per     := total / float64(n)
	for i := range budgets {
		budgets[i] = per
	}
	budgets[n - 1] = math.FMA(per, -float64(n - 1), total) // last child absorbs any remainder
	return budgets
}
