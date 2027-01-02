package main

import (
	"cmp"
	"fmt"
	"io"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/term"
)

// deltaEpsilon is the threshold below which a deleted file's prior
// coverage is displayed as 0.00% rather than a negative delta.
const deltaEpsilon = 0.005

const (
	iconNew       = "\U0001F195" // 🆕
	iconUnchanged = "\u2796"     // ➖
	iconIncreased = "\U0001F4C8" // 📈
	iconDecreased = "\U0001F4C9" // 📉
	iconDeleted   = "\U0001F5D1" // 🗑️
)

// coverageRow holds the coverage percentage for a single file.
type coverageRow struct {
	path    string
	percent float64
}

// coverageSummary holds per-file coverage rows and the aggregate total.
type coverageSummary struct {
	rows  []coverageRow
	total float64
}

// errorWriter tracks the first encountered I/O failure to allow multiple
// sequential string writes without repetitive inline error checking.
type errorWriter struct {
	w        io.Writer
	e        error
	useColor bool
}

// write performs a sticky-error write.
func (w *errorWriter) write(s string) {
	if w.e != nil { return }
	_, w.e  = io.WriteString(w.w, s)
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

// printCoverage prints per-file coverage percentages to stdout.
func (cs *coverageState) printCoverage(w io.Writer) error {
	summary := cs.summary()

	// len() is byte count, not display width, so non-ASCII filenames may be rendered misaligned
	maxPathLen := len(slices.MaxFunc(summary.rows, func(a, b coverageRow) int {
		return cmp.Compare(len(a.path), len(b.path))
	}).path)

	maxPathLen = max(maxPathLen, 5) // 5 == len("Total")

	divider := strings.Repeat("—", maxPathLen + 9) + "\n" // 9 == 2 spaces + len("100.00%")

	ew := newErrorWriter(w)
	ew.write("File")
	ew.write(strings.Repeat(" ", maxPathLen - 4 + 1))
	ew.write("Coverage\n")
	ew.write(divider)

	for _, row := range summary.rows {
		writeRow(ew, row.path, row.percent, maxPathLen)
	}

	ew.write(divider)
	writeRow(ew, "Total", summary.total, maxPathLen)

	return ew.err()
}

// printMarkdownSummary prints a Markdown-formatted coverage table to w,
// intended for use in CI workflows (e.g., appended to GITHUB_STEP_SUMMARY).
//
// If baseline is non-empty, a delta table is emitted showing files whose
// rounded (to 2 decimal places) coverage differs from the prior run;
// the remainder are collapsed into a <details> block.
func (cs *coverageState) printMarkdownSummary(w io.Writer, baseline map[string]coverage) error {
	summary := cs.summary()
	ew      := newErrorWriter(w)

	branch := os.Getenv(envCovBaselineBranch)
	shasum := os.Getenv(envCovBaselineSHASum)
	if len(baseline) > 0 && branch != "" && len(shasum) >= 7 {
		ew.write(fmt.Sprintf("Coverage delta vs. prior successful run on `%s` (`%s`)\n\n", branch, shasum[:7]))
	}

	if len(baseline) == 0 {
		return cs.writeSimpleTable(ew, summary)
	}

	unchanged := cs.writeDeltaTable(ew, summary, baseline)
	cs.writeTotalRow(ew, summary, baseline)
	if unchanged > 0 {
		cs.writeUnchangedDetails(ew, summary, baseline, unchanged)
	}
	return ew.err()
}

// writeSimpleTable renders the no-baseline case: a single column of per-file coverage.
func (cs *coverageState) writeSimpleTable(ew *errorWriter, summary coverageSummary) error {
	ew.write("| File | Coverage |\n")
	ew.write("| :--- | :------- |\n")
	for _, row := range summary.rows {
		ew.write(fmt.Sprintf("| `%s` | %.2f%% |\n", row.path, row.percent))
	}
	ew.write(fmt.Sprintf("| **Total** | **%.2f%%** |\n", summary.total))
	return ew.err()
}

// writeDeltaTable renders per-file prior/now/delta rows and returns the count of unchanged files.
func (cs *coverageState) writeDeltaTable(ew *errorWriter, summary coverageSummary, baseline map[string]coverage) int {
	ew.write("| File | Prior | Now | Δ |\n")
	ew.write("| :--- | :---- | :-- | :-- |\n")

	unchanged := 0
	for _, row := range summary.rows {
		prior, ok := baseline[row.path]
		if !ok {
			ew.write(fmt.Sprintf("| `%s` | - | %.2f%% | %s |\n", row.path, row.percent, iconNew))
			continue
		}

		priorPct     := prior.percent() * 100
		priorRounded := math.Round(priorPct    * 100) / 100
		nowRounded   := math.Round(row.percent * 100) / 100
		if priorRounded == nowRounded {
			unchanged++
			continue
		}

		delta := nowRounded - priorRounded
		indicator := iconIncreased
		if delta < 0 {
			indicator = iconDecreased
		}
		ew.write(fmt.Sprintf("| `%s` | %.2f%% | %.2f%% | %s %+.2f%% |\n", row.path, priorPct, row.percent, indicator, delta))
	}

	current := make(map[string]struct{}, len(summary.rows))
	for _, row := range summary.rows {
		current[row.path] = struct{}{}
	}

	deletedPaths := make([]string, 0, len(baseline))
	for path := range baseline {
		if _, ok := current[path]; !ok {
			deletedPaths = append(deletedPaths, path)
		}
	}

	slices.Sort(deletedPaths)
	for _, path := range deletedPaths {
		priorPct := baseline[path].percent() * 100
		if priorPct < deltaEpsilon {
			ew.write(fmt.Sprintf("| `%s` | 0.00%% | - | %s |\n", path, iconDeleted))
		} else {
			ew.write(fmt.Sprintf("| `%s` | %.2f%% | - | %s -%.2f%% |\n", path, priorPct, iconDeleted, priorPct))
		}
	}

	return unchanged
}

// writeTotalRow renders the aggregate total row with a directional indicator.
func (cs *coverageState) writeTotalRow(ew *errorWriter, summary coverageSummary, baseline map[string]coverage) {
	var totalPrior coverage
	for _, cov := range baseline {
		totalPrior.covered += cov.covered
		totalPrior.total   += cov.total
	}
	priorTotal   := totalPrior.percent() * 100
	priorRounded := math.Round(priorTotal    * 100) / 100
	nowRounded   := math.Round(summary.total * 100) / 100
	totalDelta   := nowRounded - priorRounded
	indicator    := iconUnchanged
	deltaStr     := fmt.Sprintf("%.2f%%", totalDelta)
	if totalDelta > 0 {
		deltaStr = "+" + deltaStr
		indicator = iconIncreased
	} else if totalDelta < 0 {
		indicator = iconDecreased
	}
	ew.write(fmt.Sprintf("| **Total** | **%.2f%%** | **%.2f%%** | %s **%s** |\n", priorTotal, summary.total, indicator, deltaStr))
}

// writeUnchangedDetails renders a collapsible <details> block listing files whose coverage didn't change.
func (cs *coverageState) writeUnchangedDetails(ew *errorWriter, summary coverageSummary, baseline map[string]coverage, count int) {
	ew.write(fmt.Sprintf("\n<details><summary>%d file(s) unchanged</summary>\n\n", count))
	ew.write("| File | Coverage |\n| :--- | :------- |\n")
	for _, row := range summary.rows {
		prior, ok := baseline[row.path]
		if !ok { continue }
		priorPct     := prior.percent() * 100
		priorRounded := math.Round(priorPct    * 100) / 100
		nowRounded   := math.Round(row.percent * 100) / 100
		if priorRounded != nowRounded { continue }
		ew.write(fmt.Sprintf("| `%s` | %.2f%% |\n", row.path, row.percent))
	}
	ew.write("\n</details>\n")
}

// summary returns the sorted per-file coverage rows and the aggregate total percentage.
func (cs *coverageState) summary() coverageSummary {
	paths := cs.sort()
	rows  := make([]coverageRow, 0, len(paths))
	for _, path := range paths {
		rows = append(rows, coverageRow{path, cs.cov[path].percent() * 100})
	}
	total := coverage{cs.totalCovered.Load(), cs.totalStatements.Load()}
	return coverageSummary{rows, total.percent() * 100}
}

// writeRow writes a single padded, color-coded (green ≥ 50%, red < 50%) coverage row.
func writeRow(ew *errorWriter, path string, percent float64, maxPathLen int) {
	const (
		green = "\033[32m"
		red   = "\033[31m"
	)
	ew.write(path)
	ew.write(strings.Repeat(" ", maxPathLen - len(path) + 2))
	pct       := strconv.FormatFloat(percent, 'f', 2, 64) + "%"
	colorCode := green
	if percent < 50 { colorCode = red }
	ew.write(strings.Repeat(" ", 7 - len(pct))) // 7 == len("100.00%")
	ew.writeColor(pct, colorCode)
	ew.write("\n")
}

// isTerm determines if the specified writer is connected to a terminal.
func isTerm(v any) bool {
	if testing.Testing()                     ||
	   os.Getenv(envGitHubActions) == "true" || // https://docs.github.com/actions/reference/workflows-and-actions/variables
	   os.Getenv("CI"            ) == "true" { return false }
	fd := getFD(v)
	if fd < 0 { return false }
	return term.IsTerminal(fd)
}

// getFD returns the file descriptor of the provided argument.
func getFD(v any) int {
	if f, ok := v.(interface{ Fd() uintptr }); ok { return int(f.Fd()) }
	return -1
}
