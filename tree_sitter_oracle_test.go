package main

import (
	"fmt"
	"go/ast"
	"go/scanner"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"

	"github.com/odvcencio/gotreesitter"
	"github.com/odvcencio/gotreesitter/grammars"
	"golang.org/x/tools/go/packages"
)

// differential smoke test
//
// the oracle (tree-sitter-go) is purely syntactic: all identifiers
// are captured as @variable, so it cannot validate which sub-role
// the classifier assigns (call vs. field vs. arg vs. type).
//
// position and non-identifier classification are fully asserted.
//
// TODO(jbunds): add targeted table-driven cases asserting specific
//               identifier sub-roles (call vs. type vs. arg) for
//               constructs where the oracle is structurally blind
//
//               the differential fixtures (testdata/*.go) verify positions
//               and non-identifier classes for these constructs, but cannot
//               validate sub-role assignment since tree-sitter-go captures
//               all identifiers as @variable

type span struct {
	start, end int
	label      string // oracle: raw capture name; subject: CSS class name
}

func sortSpans(s []span) {
	sort.Slice(s, func(a, b int) bool {
		if s[a].start != s[b].start { return s[a].start < s[b].start }
		if s[a].end   != s[b].end   { return s[a].end   < s[b].end   }
		return s[a].label < s[b].label
	})
}

// permittedClasses maps a tree-sitter-go capture to the set of CSS classes
// the classifier may emit for that span.
//
// the grammar is syntactic and coarse (e.g., all identifiers are @variable),
// while the classifier uses type info to distinguish sub-roles, so it may
// emit a more specific class than the capture implies.
func permittedClasses(capture string) []string {
	switch capture {
	case "variable":         return []string{"base", "call", "arg", "type", "field"} // classify() distinguishes these identifier sub-roles; tree-sitter-go does not
	case "keyword":          return []string{"kw"}
	case "property":         return []string{"base", "field", "call", "type"} // qualified type conversions (pkg.Type(x)) are syntactically identical to calls
	case "type":             return []string{"type", "call"} // generic function calls (NewBox[int]()) are syntactically identical to type instantiations (Pair[string])
	case "operator":         return []string{"oper"}
	case "string":           return []string{"string", "number"} // @string also covers rune_literal in gotreesitter's query version
	case "number":           return []string{"number"}
	case "constant.builtin": return []string{"base"}
	case "comment":          return []string{"comment"}
	default:                 return nil // unmapped -> skip
	}
}

func loadPackage(t *testing.T, dir string) *packages.Package {
	t.Helper()

	pkgs, err := packages.Load(&packages.Config{
		Mode: packages.NeedSyntax | packages.NeedTypesInfo,
		Dir:  dir,
	}, ".")
	if err != nil { t.Fatal(err) }

	if len(pkgs) != 1 {
		t.Fatalf("expected 1 package, got %d", len(pkgs))
	}

	pkg := pkgs[0]
	if len(pkg.Errors) > 0 {
		t.Fatalf("load errors: %v", pkg.Errors)
	}

	return pkg
}

func collectLabelPositions(file *ast.File) map[token.Pos]bool {
	labelPos := make(map[token.Pos]bool)
	ast.Inspect(file, func(n ast.Node) bool {
		if l, ok := n.(*ast.LabeledStmt); ok {
			labelPos[l.Label.Pos()] = true
		}
		if b, ok := n.(*ast.BranchStmt); ok && b.Label != nil {
			labelPos[b.Label.Pos()] = true
		}
		return true
	})
	return labelPos
}

func scanSubjectSpans(fset *token.FileSet, file *ast.File, info *types.Info, src []byte) []span {
	toFile     := fset.File(file.Pos())
	classifier := buildSyntaxClassifier(file, info)
	labelPos   := collectLabelPositions(file)

	var (
		spans []span
		sc    scanner.Scanner
	)

	sc.Init(toFile, src, nil, scanner.ScanComments)

	for {
		pos, tok, lit := sc.Scan()
		if tok == token.EOF { break }
		cls := classifier.classify(tok, pos)
		if cls == "base" && tok != token.IDENT { continue }
		if tok == token.IDENT && cls == "base" && pos == file.Name.Pos() { continue }
		if tok == token.IDENT && cls == "base" && labelPos[pos] { continue }
		text   := lit
		if text == "" { text = tok.String() }
		spans = append(spans, span{int(pos) - toFile.Base(), int(pos) - toFile.Base() + len(text), cls})
	}

	sortSpans(spans)
	return spans
}

func extractOracleSpans(entry grammars.LangEntry, src []byte) ([]span, error) {
	// gotreesitter.Highlighter embeds a Parser, which is not safe for concurrent use;
	// allocate one per file rather than hoisting it across t.Parallel() subtests
	// (each file runs concurrently in its own goroutine, keeping total runtime ~1s)
	h, err := gotreesitter.NewHighlighter(entry.Language(), entry.HighlightQuery)
	if err != nil { return nil, err }

	oracleRanges := h.Highlight(src)
	oracle       := make([]span, 0, len(oracleRanges))
	for _, r := range oracleRanges {
		if permittedClasses(r.Capture) == nil { continue }
		oracle = append(oracle, span{int(r.StartByte), int(r.EndByte), r.Capture})
	}

	sortSpans(oracle)

	// tree-sitter-go splits string literals containing escape sequences into multiple nodes
	//
	// merge adjacent string spans to compensate
	merged := make([]span, 0, len(oracle))
	for _, s := range oracle {
		if len(merged)                   >  0        &&
		   s.label                       == "string" &&
		   merged[len(merged) - 1].label == "string" &&
		   merged[len(merged) - 1].end   == s.start {
			merged[len(merged) - 1].end = s.end
			continue
		}
		merged = append(merged, s)
	}

	return merged, nil
}

func compareSpans(oracle, spans []span) []error {
	var (
		diverged bool
		errors   []error
	)

	i, j := 0, 0
	for i < len(oracle) && j < len(spans) {
		if oracle[i].start == spans[j].start &&
		   oracle[i].end   == spans[j].end   {
			allowed := permittedClasses(oracle[i].label)
			if !slices.Contains(allowed, spans[j].label) {
				errors = append(errors, fmt.Errorf("span at [%d %d] class mismatch (allowed %v):\n  oracle:  %v\n  subject: %v",
					oracle[i].start, oracle[i].end, allowed, oracle[i], spans[j]))
			}
			i++; j++
			continue
		}

		// subject has a span the oracle doesn't (e.g., package qualifier in a type expr
		// or a similar unclassified identifier that tree-sitter silently skips)
		//
		// skip it if it's "base"; otherwise it's a genuine divergence
		if spans[j].start < oracle[i].start {
			if spans[j].label == "base" {
				j++
				continue
			}
		}

		// oracle string span covers multiple subject string spans
		// (tree-sitter-go merges multi-line import blocks into one node)
		if oracle[i].start == spans[j].start &&
		   oracle[i].end   >  spans[j].end   &&
		   oracle[i].label == "string" {
			for j < len(spans) && spans[j].start < oracle[i].end { j++ }
			i++
			continue
		}

		// subject string span covers multiple oracle string fragments
		// (tree-sitter-go splits strings at escape sequences)
		if oracle[i].start == spans[j].start &&
		   oracle[i].end   <  spans[j].end   &&
		   oracle[i].label == "string" {
			for i < len(oracle) && oracle[i].start < spans[j].end { i++ }
			j++
			continue
		}

		// position mismatch: print a small window surrounding the divergence (split / merge)
		loO := max(0,           i - 2)
		hiO := min(len(oracle), i + 3)
		loS := max(0,           j - 2)
		hiS := min(len(spans),  j + 3)
		errors = append(errors, fmt.Errorf("divergence at oracle[%d]=%v vs subject[%d]=%v\noracle:  %v\nsubject: %v",
			i, oracle[i], j, spans[j], oracle[loO:hiO], spans[loS:hiS]))
		diverged = true
		break
	}

	// one exhausted before the other
	if !diverged {
		if i < len(oracle) {
			errors = append(errors, fmt.Errorf("oracle has %d extra span(s) starting at: %v", len(oracle) - i, oracle[i:min(len(oracle), i + 3)]))
		} else if j < len(spans) {
			errors = append(errors, fmt.Errorf("subject has %d extra span(s) starting at: %v", len(spans) - j, spans[j:min(len(spans), j + 3)]))
		}
	}

	return errors
}

func verifyFileMatchesOracle(t *testing.T, entry grammars.LangEntry, pkg *packages.Package, file *ast.File) {
	t.Helper()

	name := pkg.Fset.File(file.Pos()).Name()
	src, err := os.ReadFile(name); if err != nil { t.Fatal(err) } // #nosec G304 - path comes from go/packages AST FileSet

	oracle, err := extractOracleSpans(entry, src)
	if err != nil { t.Fatal(err) }

	spans := scanSubjectSpans(pkg.Fset, file, pkg.TypesInfo, src)

	for _, e := range compareSpans(oracle, spans) {
		t.Error(e)
	}
}

func TestClassifierMatchesTreeSitter(t *testing.T) {
	t.Parallel()

	entry := grammars.DetectLanguageByName("go")

	tests := []struct{
		name string
		root string
	}{
		{"sut",    "."         },
		{"golden", "./testdata"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			pkg := loadPackage(t, tt.root)

			for _, file := range pkg.Syntax {
				name := pkg.Fset.File(file.Pos()).Name()
				t.Run(filepath.Base(name), func(t *testing.T) {
					t.Parallel()
					verifyFileMatchesOracle(t, *entry, pkg, file)
				})
			}
		})
	}
}
