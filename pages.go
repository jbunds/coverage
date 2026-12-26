package main

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"html/template"
	"io"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"

	"github.com/jbunds/progress"
	"golang.org/x/sync/errgroup"
	"golang.org/x/tools/cover"
)

// stickyWriter is a wrapper interface used to enable sequential
// string writing with deferred error handling.
type stickyWriter interface {
	write(string)
	err() error
}

// errorWriter tracks the first encountered I/O failure to allow multiple
// sequential writes without repetitive inline error checking.
type errorWriter struct {
	w        io.Writer
	e        error
	useColor bool
}

// write performs a sticky-error write.
func (w *errorWriter) write(s string) {
	if w.e != nil { return }
	_, w.e = io.WriteString(w.w, s)
}

// writeColor performs a sticky-error write that optionally
// wraps the provided string in ANSI color codes.
func (w *errorWriter) writeColor(s, color string) {
	if w.e != nil { return }
	if !w.useColor {
		w.write(s)
		return
	}
	w.write(color)
	w.write(s)
	w.write("\033[0m") // reset attributes, styles, and colors to defaults
}

// err returns the first I/O failure encountered
// during multiple sequential write operations.
func (w *errorWriter) err() error { return w.e }

func newErrorWriter(w io.Writer) *errorWriter {
	return &errorWriter{
		w:        w,
		useColor: isTerm(w),
	}
}

// workUnit represents a unit of work to be performed: the generation
// of an HTML file for a Go source file's coverage profile.
type workUnit struct {
	profile *cover.Profile
	outPath string
}

// writeCovHTMLFiles calculates per-file coverage percentages and writes a *.go.html
// file for each Go source file listed in the coverage profile file.
func (rg *reportGenerator) writeCovHTMLFiles(ctx context.Context, progressWriter io.Writer) error {
	if err := ctx.Err(); err != nil { return err }

	rg.covState.cov = make(map[string]coverage, len(rg.profiles))
	units, dirs := rg.buildWorkUnits()

	skippedPkgs := make(map[string]bool) // tracks packages that were not loaded by primeCaches to minimize the "package skipped" warnings emitted downstream
	rg.seedMissingASTs(units, skippedPkgs)

	if err := rg.createDirs(ctx, dirs, progressWriter); err != nil {
		return err
	}

	perFileCov, err := rg.genHTMLFiles(ctx, units, progressWriter)
	if err != nil {
		return err
	}

	for i, cov := range perFileCov {
		rg.covState.cov[units[i].profile.FileName] = cov
	}
	return nil
}

// buildWorkUnits creates one work unit per coverage profile (i.e., per source file)
// and collects the set of output directories that must exist before writing.
func (rg *reportGenerator) buildWorkUnits() (units []workUnit, dirs map[string]struct{}) {
	units = make([]workUnit, 0, len(rg.profiles))
	dirs  = make(map[string]struct{})
	for _, profile := range rg.profiles {
		relPath                    := profile.FileName + ".html"
		units                       = append(units, workUnit{profile: profile, outPath: relPath})
		dirs[filepath.Dir(relPath)] = struct{}{}
	}
	return
}

// seedMissingASTs parses and caches any source files referenced by units
// that are missing from the AST cache (missed by primeCaches).
func (rg *reportGenerator) seedMissingASTs(units []workUnit, skippedPkgs map[string]bool) {
	for _, unit := range units {
		pkgPath := path.Dir(unit.profile.FileName)
		dir, ok := rg.pkgDirCache[pkgPath]
		if !ok {
			if !skippedPkgs[pkgPath] { // warn just once per skipped package
				fmt.Fprintf(rg.warn, "warning: package %q not loaded; skipping\n", pkgPath)
				skippedPkgs[pkgPath] = true
			}
			continue
		}

		srcFile := filepath.Join(dir, path.Base(unit.profile.FileName))
		if _, ok := rg.globalASTs[srcFile]; ok { continue }

		rg.parseAndCache(srcFile)
	}
}

// createDirs creates all required output directories concurrently, bounded by NumCPU.
func (rg *reportGenerator) createDirs(ctx context.Context, dirs map[string]struct{}, progressWriter io.Writer) error {
	if !rg.write { return nil }

	prog := progress.New(ctx, uint64(len(dirs)), progressWriter)
	defer prog.Close()

	group, gCtx := errgroup.WithContext(ctx)
	group.SetLimit(runtime.NumCPU())

	for dir := range dirs {
		if err := gCtx.Err(); err != nil {
			break
		}
		group.Go(func() error {
			if err := rg.outRoot.MkdirAll(dir, 0o700); err != nil {
				return fmt.Errorf("cannot create directory %q: %w", dir, err)
			}
			prog.Report(1, "created " + dir)
			return nil
		})
	}
	return group.Wait()
}

// genHTMLFiles processes all work units concurrently (bounded by NumCPU),
// writing one HTML file per unit and returning per-file coverage counts.
func (rg *reportGenerator) genHTMLFiles(ctx context.Context, units []workUnit, progressWriter io.Writer) ([]coverage, error) {
	perFileCov := make([]coverage, len(units))
	prog       := progress.New(ctx, 0, progressWriter)
	defer prog.Close()

	group, gCtx := errgroup.WithContext(ctx)
	group.SetLimit(runtime.NumCPU())

	for i, unit := range units {
		if err := gCtx.Err(); err != nil { break }
		group.Go(func() error {
			return rg.processUnit(gCtx, prog, unit, &perFileCov[i])
		})
	}
	return perFileCov, group.Wait()
}

// processUnit renders and writes the coverage HTML for a single work unit,
// reports progress, and updates the aggregate coverage atomics.
func (rg *reportGenerator) processUnit(ctx context.Context, prog *progress.Progress, unit workUnit, cov *coverage) error {
	if err := ctx.Err(); err != nil { return err }

	fileStatements, fileCovered := countStatements(unit.profile.Blocks)
	prog.AddTotal(fileStatements)

	pkgPath  := path.Dir( unit.profile.FileName)
	fileName := path.Base(unit.profile.FileName)

	dir, ok := rg.pkgDirCache[pkgPath]
	if !ok {
		prog.Report(float64(fileStatements), unit.profile.FileName)
		rg.covState.totalCovered.Add(fileCovered)
		rg.covState.totalStatements.Add(fileStatements)
		*cov = coverage{covered: fileCovered, total: fileStatements}
		return nil // no HTML file will be rendered
	}

	srcFile  := filepath.Join(dir, fileName)

	src, err := rg.fsys.ReadFile(srcFile)
	if err != nil { return fmt.Errorf("cannot read %q: %w", srcFile, err) }

	buf := new(bytes.Buffer)
	ew  := newErrorWriter(buf)

	relPath := strings.Repeat("../", strings.Count(unit.profile.FileName, "/"))
	writePreamble(ew, relPath, unit.profile.FileName)

	fileAST := rg.globalASTs[srcFile]
	if fileAST == nil {
		prog.Report(float64(fileStatements), unit.profile.FileName)
		rg.covState.totalCovered.Add(fileCovered)
		rg.covState.totalStatements.Add(fileStatements)
		*cov = coverage{covered: fileCovered, total: fileStatements}
		return nil // no HTML file will be rendered
	}
	file := rg.globalFset.File(fileAST.Pos())

	if err := renderCovHTML(ctx, ew, annotateSource(
		fileAST, file, src, rg.globalTypes[srcFile], unit.profile)); err != nil {
		return fmt.Errorf("cannot annotate source file %q: %w", srcFile, err)
	}

	writePostamble(ew, relPath + childJS)

	if rg.write {
		if err := rg.outRoot.WriteFile(unit.outPath, buf.Bytes(), 0o600); err != nil {
			return fmt.Errorf("cannot write HTML file for %q: %w", unit.outPath, err)
		}
	}

	prog.Report(float64(fileStatements), unit.profile.FileName)
	rg.covState.totalCovered.Add(fileCovered)
	rg.covState.totalStatements.Add(fileStatements)
	*cov = coverage{covered: fileCovered, total: fileStatements}
	return nil
}

// renderCovHTML renders the HTML for a single *.go.html file,
// wrapping each function in a collapsible <div class="func"> element,
// and attaching data-line attributes for the line-number gutter.
func renderCovHTML(ctx context.Context, ew stickyWriter, lines []annotatedLine) error {
	if err := ctx.Err(); err != nil { return err }

	prevFunc     := -1
	firstLineIdx := -1 // index of current function's signature

	for i, line := range lines {
		if line.funcIdx >= 0        &&
		   line.funcIdx != prevFunc { // new function starts
			prevFunc     = line.funcIdx
			firstLineIdx = i
			ew.write(`<div class="func"><input type="checkbox" id="func-`)
			ew.write(strconv.Itoa(line.funcIdx))
			ew.write("\" checked/>\n")
		}

		if line.funcIdx < 0 { // outside any function: plain line
			ew.write(`<div class="line" data-line="`)
			ew.write(strconv.Itoa(i + 1))
			ew.write(`">`)
			ew.write(line.text)
			ew.write("</div>\n")
			continue
		}

		if i == firstLineIdx {
			ew.write(`  <label for="func-`)
			ew.write(strconv.Itoa(line.funcIdx))
			ew.write(`" class="line" data-line="`)
			ew.write(strconv.Itoa(i + 1))
			ew.write(`">`)
			ew.write(line.text)
			ew.write("</label>\n")
			if i + 1 < len(lines) && lines[i + 1].funcIdx == line.funcIdx {
				ew.write("  <div class=\"func-body\">\n")
			}
		} else {
			ew.write(`    <div class="line" data-line="`)
			ew.write(strconv.Itoa(i + 1))
			ew.write(`">`)
			ew.write(line.text)
			ew.write("</div>\n")
		}

		if line.isFuncEnd {
			if i > firstLineIdx { // function signature and body span more than one line: close func-body
				ew.write("  </div>\n")
			}
			ew.write("</div>\n")
			prevFunc = -1
		}
	}

	return ew.err()
}

// writePreamble writes the preamble portion of the HTML
// content common to every generated Go source HTML file.
func writePreamble(ew stickyWriter, relPath, srcPath string) {
	ew.write("<!DOCTYPE html>\n")
	ew.write("<html lang=\"en\">\n")
	ew.write("<head>\n")
	ew.write("<meta charset=\"utf-8\">\n")
	ew.write(`<link rel="icon"       href="`)
	ew.write(html.EscapeString(relPath + icon))
	ew.write("\" type=\"image/vnd.microsoft.icon\">\n")
	ew.write(`<link rel="stylesheet" href="`)
	ew.write(html.EscapeString(relPath + styleCSS))
	ew.write("\">\n")
	ew.write(`<link rel="stylesheet" href="`)
	ew.write(html.EscapeString(relPath + syntaxCSS))
	ew.write("\">\n")
	ew.write("<title>")
	ew.write(html.EscapeString(srcPath))
	ew.write("</title>\n")
	ew.write("</head>\n")
	ew.write("<body id=\"code\" class=\"line-numbers\">\n")
}

// writePostamble writes the postamble portion of the HTML
// content common to every generated Go source HTML file.
func writePostamble(ew stickyWriter, childJSPath string) {
	ew.write(`<script src="`)
	ew.write(html.EscapeString(childJSPath)) // DOM-dependent
	ew.write("\"></script>\n")
	ew.write("</body>\n")
	ew.write("</html>")
}

// writeIndexHTMLFile writes the index HTML file, which contains three
// template parameters (Title, HeaderHTML, and TreeHTML), and hosts one
// iframe within which the generated source code HTML files are rendered.
func (rg *reportGenerator) writeIndexHTMLFile(treeHTML string) error {
	title := "Go test coverage"
	var sb strings.Builder
	if len(rg.modPaths) > 1 {
		sb.WriteString("  <div class=\"dropdown-wrapper\">\n")
		sb.WriteString("    <input type=\"checkbox\" id=\"modules-menu\"/>\n")
		sb.WriteString("    <label for=\"modules-menu\" class=\"dropdown-toggle\">modules</label>\n")
		sb.WriteString("    <div class=\"dropdown-menu\">\n")
		for _, mod := range rg.modPaths {
			sb.WriteString(`      <span data-for="module-`)
			sb.WriteString(html.EscapeString(normalizeModID(mod)))
			sb.WriteString(`" class="dropdown-link">`)
			sb.WriteString(html.EscapeString(mod))
			sb.WriteString("</span>\n")
		}
		sb.WriteString("    </div>\n")
		sb.WriteString("  </div>")
	} else {
		title += " // " + rg.modPaths[0]
		sb.WriteString(`<code><a target="_blank" href="`)
		sb.WriteString(html.EscapeString(rg.repoURL))
		sb.WriteString(`">`)
		sb.WriteString(html.EscapeString(rg.modPaths[0]))
		sb.WriteString(`</a></code>`)
	}

	data := struct{
		Title      string
		HeaderHTML template.HTML
		TreeHTML   template.HTML
	}{
		Title:      title,
		HeaderHTML: template.HTML(sb.String()), // #nosec G203 - all interpolated values are escaped above
		TreeHTML:   template.HTML(treeHTML),    // #nosec G203 - tree HTML fragments are escaped during rendering
	}

	return rg.writeTemplateFile(indexHTML, data)
}

// writeTemplateFile writes the specified template file.
func (rg *reportGenerator) writeTemplateFile(file string, data any) error {
	outFile := path.Base(file)
	t, err  := template.ParseFS(rg.embeddedFiles, file)
	if err != nil {
		return fmt.Errorf("cannot parse %q: %w", file, err)
	}

	buf := new(bytes.Buffer)
	if err := t.Execute(buf, data); err != nil {
		return fmt.Errorf("cannot render template: %w", err)
	}

	if err := rg.outRoot.WriteFile(outFile, buf.Bytes(), 0o600); err != nil {
		return fmt.Errorf("cannot write %q: %w", outFile, err)
	}

	return nil
}

// countStatements returns the total and covered statement counts.
// A block is covered if its Count is greater than zero.
func countStatements(blocks []cover.ProfileBlock) (total, covered uint64) {
	for _, b := range blocks {
		total += toUint64(b.NumStmt)
		if b.Count > 0 {
			covered += toUint64(b.NumStmt)
		}
	}
	return
}

// toUint64 safely casts an int to a uint64 by guarding
// against overflow when n is negative.
func toUint64(n int) uint64 {
	if n < 0 { return 0 } // satisfy the gosec linter's overflow conversion check (G115)
	return uint64(n)
}
