package main

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"golang.org/x/term"
)

// deltaEpsilon is the minimum coverage delta (in percentage points)
// to consider a file changed; below this, it is treated as unchanged.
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
// If baseline is non-empty, a delta table is emitted showing
// files with a coverage delta exceeding deltaEpsilon%; the remainder
// are collapsed into a <details> block.
func (cs *coverageState) printMarkdownSummary(w io.Writer, baseline map[string]coverage) error {
	summary := cs.summary()
	ew      := newErrorWriter(w)

	branch := os.Getenv(envCovBaselineBranch)
	shasum := os.Getenv(envCovBaselineSHASum)
	if len(baseline) > 0 && branch != "" && shasum != "" {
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
		priorPct := prior.percent() * 100
		delta    := row.percent - priorPct
		if math.Abs(delta) < deltaEpsilon {
			unchanged++
			continue
		}
		indicator := iconIncreased
		if delta < 0 {
			indicator = iconDecreased
		}
		ew.write(fmt.Sprintf("| `%s` | %.2f%% | %.2f%% | %s %.2f%% |\n", row.path, priorPct, row.percent, indicator, delta))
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
		ew.write(fmt.Sprintf("| `%s` | %.2f%% | - | %s -%.2f%% |\n", path, priorPct, iconDeleted, priorPct))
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
	priorTotal := totalPrior.percent() * 100
	totalDelta := summary.total - priorTotal
	if math.Abs(totalDelta) < deltaEpsilon {
		totalDelta = 0
	}
	indicator := iconUnchanged
	if totalDelta > 0 {
		indicator = iconIncreased
	} else if totalDelta < 0 {
		indicator = iconDecreased
	}
	ew.write(fmt.Sprintf("| **Total** | **%.2f%%** | **%.2f%%** | %s **%.2f%%** |\n", priorTotal, summary.total, indicator, totalDelta))
}

// writeUnchangedDetails renders a collapsible <details> block listing files whose coverage didn't change.
func (cs *coverageState) writeUnchangedDetails(ew *errorWriter, summary coverageSummary, baseline map[string]coverage, count int) {
	ew.write(fmt.Sprintf("\n<details><summary>%d file(s) unchanged</summary>\n\n", count))
	ew.write("| File | Coverage |\n| :--- | :------- |\n")
	for _, row := range summary.rows {
		prior, ok := baseline[row.path]
		if !ok || math.Abs(row.percent - prior.percent() * 100) >= deltaEpsilon {
			continue
		}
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

// maybeOpenBrowser opens the generated index.html file in the
// default browser when stdin is a TTY and -n is not set.
func (rg *reportGenerator) maybeOpenBrowser(fv *flagVals, runner runner) error {
	if fv.noBrowser      ||
	   !rg.write         ||
	   !isTerm(os.Stdin) {
		return nil
	}

	if fv.httpServer {
		return launchHTTPServer(runner, rg.outRoot.Name())
	}

	absPath, err := filepath.Abs(filepath.Join(rg.outRoot.Name(), "index.html"))
	if err != nil { return err }

	if runtime.GOOS == "linux" {
		absPath = "file://" + absPath // Linux requires explicit file:// scheme prefix
	}

	return openBrowser(runner, absPath)
}

// launchHTTPServer launches an HTTP server when -s is set and -n is not set.
func launchHTTPServer(runner runner, outDir string) error {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { return fmt.Errorf("cannot allocate ephemeral port: %w", err) }

	// net.Listen("tcp", ...) returns a *net.TCPListener by contract; see pkg.go.dev/net#ListenTCP
	// (*TCPListener).Addr()  returns a *net.TCPAddr     by contract; see pkg.go.dev/net#TCPListener.Addr
	url := fmt.Sprintf("http://localhost:%d", ln.Addr().(*net.TCPAddr).Port) // nolint:forcetypeassert

	f, err := ln.(*net.TCPListener).File()                                   // nolint:forcetypeassert
	if err != nil { return fmt.Errorf("cannot get listener fd: %w", err) }
	defer f.Close()
	_ = ln.Close() // close parent's copy; child holds its own dup

	exe, err := os.Executable()
	if err != nil { return err }

	cmd           := exec.Command(exe, "-outdir", outDir) // #nosec G204 G702 - exe is os.Executable() (abspath); outDir is confined to outRoot
	cmd.ExtraFiles = []*os.File{f}
	cmd.Env        = append(os.Environ(), "_COVERAGE_LISTEN_FD=3")

	if err := runner.Start(cmd); err != nil { return err }

	if isTerm(os.Stderr) {
		fmt.Fprintf(os.Stderr, "HTTP server listening on %s (PID: %d)\n", url, cmd.Process.Pid)
	}

	return openBrowser(runner, url)
}

// serveFiles serves the generated HTML files until the context is canceled.
func serveFiles(ctx context.Context, ln net.Listener, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("cannot open root %q: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	srv := &http.Server{
		Handler:           http.FileServerFS(root.FS()),
		ReadHeaderTimeout: 10 * time.Second, // satisfy GOSEC G112
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       10 * time.Second,
	}

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			fmt.Fprintf(os.Stderr, "server error: %v\n", err)
		}
	}()

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3 * time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		fmt.Fprintf(os.Stderr, "shutdown error: %v\n", err)
	}

	return nil
}

// inheritedListener checks if file descriptor 3 is an open socket
// passed by a parent process, and assumes that fd 3 is exclusively
// used for the child HTTP server's listening socket.
func inheritedListener() net.Listener {
	fdStr := os.Getenv("_COVERAGE_LISTEN_FD")
	if fdStr == "" { return nil }

	fd, _ := strconv.Atoi(fdStr)
	// probe fd to confirm it's a socket before net.FileListener registers it with the runtime poller
	if _, err := syscall.GetsockoptInt(fd, syscall.SOL_SOCKET, syscall.SO_TYPE); err != nil { return nil }

	f := os.NewFile(uintptr(fd), "listener")
	defer f.Close()

	ln, err := net.FileListener(f)
	if err != nil { return nil }

	return ln
}

// openBrowser opens the default browser with the specified URL.
func openBrowser(runner runner, url string) error {
	var cmd *exec.Cmd

	switch os := runtime.GOOS; os {
	case "darwin":  cmd = exec.Command("open",         url) // #nosec G204 G702 - no shell (no injection); url confined to outRoot (no path escape)
	case "windows": cmd = exec.Command("explorer.exe", url) // #nosec G204 G702 - no shell (no injection); url confined to outRoot (no path escape)
	case "linux":   cmd = exec.Command("xdg-open",     url) // #nosec G204 G702 - no shell (no injection); url confined to outRoot (no path escape)
	default: return fmt.Errorf("unrecognized OS: %s", os)
	}

	return runner.Run(cmd)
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
