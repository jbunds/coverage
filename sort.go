package main

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// sortOrder selects the order in which rows of file paths
// and their coverage stats are printed to stdout.
type sortOrder int

const ( // must cohere with `allowedSortOrders` in flags.go
	// lex sorts file paths lexicographically (default).
	lex sortOrder = iota

	// shallowest sorts file paths by path depth (shallowest to deepest).
	shallowest

	// deepest sorts file paths by path depth (deepest to shallowest).
	deepest

	// lowest sorts file paths by coverage (lowest to highest).
	lowest

	// highest sorts file paths by coverage (highest to lowest).
	highest

	// shortest sorts file paths by path length (shortest to longest).
	shortest

	// longest sorts file paths by path length (longest to shortest).
	longest
)

// byKey returns a comparator that sorts by the extracted key,
// breaking ties lexicographically.
//
// If desc is true, the primary key is compared in descending order.
//
// Integer keys (path depth, string length) are passed as float64;
// the conversion is lossless for all realistic values (well under 2^53).
func byKey(key func(string) float64, desc bool) func(a, b string) int {
	return func(a, b string) int {
		c := cmp.Compare(key(a), key(b))
		if desc { c = -c }
		if c != 0 { return c }
		return strings.Compare(a, b)
	}
}

// percent returns the coverage ratio in [0, 1].
func (c coverage) percent() float64 {
	if c.total == 0 { return 0 }
	return float64(c.covered) / float64(c.total)
}

// sortLex sorts file paths lexicographically.
func (cs *coverageState) sortLex() []string {
	return slices.SortedFunc(maps.Keys(cs.cov), strings.Compare)
}

// sortByShallowPath first sorts file paths by path depth (shallowest first) and then lexicographically.
func (cs *coverageState) sortByShallowPath() []string {
	depth := func(s string) float64 { return float64(strings.Count(s, "/")) }
	return slices.SortedFunc(maps.Keys(cs.cov), byKey(depth, false))
}

// sortByDeepPath first sorts file paths by path depth (deepest first) and then lexicographically.
func (cs *coverageState) sortByDeepPath() []string {
	depth := func(s string) float64 { return float64(strings.Count(s, "/")) }
	return slices.SortedFunc(maps.Keys(cs.cov), byKey(depth, true))
}

// sortByLowCov first sorts file paths by coverage (lowest first) and then lexicographically.
func (cs *coverageState) sortByLowCov() []string {
	pct := func(s string) float64 { return cs.cov[s].percent() }
	return slices.SortedFunc(maps.Keys(cs.cov), byKey(pct, false))
}

// sortByHighCov first sorts file paths by coverage (highest first) and then lexicographically.
func (cs *coverageState) sortByHighCov() []string {
	pct := func(s string) float64 { return cs.cov[s].percent() }
	return slices.SortedFunc(maps.Keys(cs.cov), byKey(pct, true))
}

// sortByShortPath first sorts file paths by path length (shortest first) and then lexicographically.
func (cs *coverageState) sortByShortPath() []string {
	return slices.SortedFunc(maps.Keys(cs.cov), byKey(func(s string) float64 { return float64(len(s)) }, false))
}

// sortByLongPath first sorts file paths by path length (longest first) and then lexicographically.
func (cs *coverageState) sortByLongPath() []string {
	return slices.SortedFunc(maps.Keys(cs.cov), byKey(func(s string) float64 { return float64(len(s)) }, true))
}

// bind returns the sort function for the given order; unrecognized orders default to lex.
func (o sortOrder) bind(cs *coverageState) func() []string {
	switch o {
	case shallowest: return cs.sortByShallowPath
	case deepest:    return cs.sortByDeepPath
	case lowest:     return cs.sortByLowCov
	case highest:    return cs.sortByHighCov
	case shortest:   return cs.sortByShortPath
	case longest:    return cs.sortByLongPath
	default:         return cs.sortLex
	}
}
