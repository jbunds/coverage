package main

import (
	"errors"
	"io/fs"
	"os"
	"strconv"
	"sync/atomic"

	"golang.org/x/tools/cover"
)

// coverage tracks per-file coverage.
type coverage struct {
	covered uint64
	total   uint64
}

// coverageState accumulates coverage data.
type coverageState struct {
	cov             map[string]coverage // per-file coverage data
	totalCovered    atomic.Uint64       // module-wide total number of statements covered
	totalStatements atomic.Uint64       // module-wide total number of statements
	sort            func() []string     // returns file paths in the order they are printed to stdout
}

type errNoBaseline struct{}

func (errNoBaseline) Error()          string {                                  return "no baseline exists" }
func (errNoBaseline) Is(target error) bool   { _, ok := target.(errNoBaseline); return ok                   }

// loadBaseline reads the baseline coverage file specified by the
// COVERAGE_BASELINE environment variable (set by the CI workflow).
// Returns errNoBaseline if the variable is unset or the file does not exist.
func loadBaseline() (map[string]coverage, error) {
	path := os.Getenv(envCovBaseline)
	if path == "" { return nil, errNoBaseline{} }
	if _, err := os.Stat(path); err != nil { // #nosec G703 - path set by CI workflow per GITHUB_ENV
		if !errors.Is(err, fs.ErrNotExist) { return nil, err }
		return nil, errNoBaseline{}
	}
	return parseBaseline(path)
}

// parseBaseline reads a coverage profile file and returns per-file coverage statement counts.
func parseBaseline(path string) (map[string]coverage, error) {
	profiles, err := cover.ParseProfiles(path)
	if err != nil { return nil, err }

	files := make(map[string]coverage, len(profiles))
	for _, profile := range profiles {
		total, covered         := countStatements(profile.Blocks)
		files[profile.FileName] = coverage{total: total, covered: covered}
	}
	return files, nil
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

// formatCov returns covered/total as a one-decimal percentage
// string (e.g. "12.3%", or "0.0%" if total is zero).
func formatCov(covered, total uint64) string {
	if total == 0 {
		return "0.0%"
	}
	return strconv.FormatFloat(float64(covered) / float64(total) * 100, 'f', 1, 64) + "%"
}

// toUint64 safely casts an int to a uint64 by guarding
// against overflow when n is negative.
func toUint64(n int) uint64 {
	if n < 0 { return 0 } // satisfy the gosec linter's overflow conversion check (G115)
	return uint64(n)
}
