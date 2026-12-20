package main

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// sortOrder selects the order in which rows of file paths
// and their coverage stats are printed to stdout.
type sortOrder int

const (
	lex sortOrder = iota // lex        sorts file paths lexicographically (default)
	shallowest           // shallowest sorts file paths by path depth     (shallowest to deepest)
	deepest              // deepest    sorts file paths by path depth     (deepest    to shallowest)
	lowest               // lowest     sorts file paths by coverage       (lowest     to highest)
	highest              // highest    sorts file paths by coverage       (highest    to lowest)
	shortest             // shortest   sorts file paths by path length    (shortest   to longest)
	longest              // longest    sorts file paths by path length    (longest    to shortest)
)

// String returns the name of the sort order.
func (o sortOrder) String() string {
	return sortOrderNames()[o]
}

// Set parses val and sets o to the corresponding sort order.
func (o *sortOrder) Set(val string) error {
	names := sortOrderNames()
	if idx := slices.Index(names, val); idx != -1 {
		*o = sortOrder(idx)
		return nil
	}
	return fmt.Errorf("must be one of (%s)", strings.Join(names, ", "))
}

// sortOrderNames returns the display names for each sortOrder constant,
// indexed by value.
//
// Allocated twice per invocation per the String (flag registration)
// and Set (per fs.Parse) methods above.
func sortOrderNames() []string {
	return []string{
		lex:        "lex",
		shallowest: "shallowest",
		deepest:    "deepest",
		lowest:     "lowest",
		highest:    "highest",
		shortest:   "shortest",
		longest:    "longest",
	}
}

// bind returns the sort function for the given order; unrecognized orders default to lex.
func (o sortOrder) bind(cs *coverageState) func() []string {
	length := func(s string) int     { return len(s)                }
	depth  := func(s string) int     { return strings.Count(s, "/") }
	pct    := func(s string) float64 { return cs.cov[s].percent()   }

	switch o {
	case shallowest: return func() []string { return sortBy(cs, depth,  false) }
	case deepest:    return func() []string { return sortBy(cs, depth,  true ) }
	case lowest:     return func() []string { return sortBy(cs, pct,    false) }
	case highest:    return func() []string { return sortBy(cs, pct,    true ) }
	case shortest:   return func() []string { return sortBy(cs, length, false) }
	case longest:    return func() []string { return sortBy(cs, length, true ) }
	default:         return func() []string { return sortBy(cs, func(s string) string { return s }, false) }
	}
}

// sortBy returns file paths sorted by key(path), breaking ties lexicographically.
func sortBy[K cmp.Ordered](cs *coverageState, key func(string) K, desc bool) []string {
	// TODO(jbunds): revert sortBy to a method with a *coverageState receiver once gotreesitter
	//               integrates upstream support for Go 1.27 generic method declarations
	//               (github.com/tree-sitter/tree-sitter-go/issues/200):
	//
	//                 func (cs *coverageState) sortBy[K cmp.Ordered](key func(string) K, desc bool) []string
	//
	//               this workaround was chosen to allow the TestClassifierMatchesTreeSitter
	//               test to maintain high fidelity rather than working around the gotreesitter
	//               limitation by degrading that test's permittedClasses helper
	//
	//               see also github.com/zed-industries/zed/pull/64562
	return slices.SortedFunc(maps.Keys(cs.cov), func(a, b string) int {
		c := cmp.Compare(key(a), key(b))
		if desc { c = -c }
		if c != 0 { return c }
		return strings.Compare(a, b)
	})
}

// percent returns the coverage ratio in [0, 1].
func (c coverage) percent() float64 {
	if c.total == 0 { return 0 }
	return float64(c.covered) / float64(c.total)
}
