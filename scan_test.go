package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/cover"
)

func TestAnnotateSourceNilTypeInfo(t *testing.T) {
	t.Parallel()
	src  := []byte(strings.Join([]string{
		"package pkg",
		"",
		"func foo() int {",
		"	return 0",
		"}",
		""}, "\n"))
	fset         := token.NewFileSet()
	fileAST, err := parser.ParseFile(fset, "foo.go", src, 0)
	if err != nil { t.Fatal(err) }
	file := fset.File(fileAST.Pos())

	profile := &cover.Profile{
		FileName: "pkg/foo.go",
		Blocks:   []cover.ProfileBlock{{
			StartLine: 4, StartCol: 2,
			EndLine:   5, EndCol:   1,
			NumStmt:   1, Count:    1,
		}},
	}

	got  := annotateSource(fileAST, file, src, nil, profile)
	want := []annotatedLine{{
		funcIdx: -1,
		text:    `<span class="kw">package</span> pkg`,
	}, {
		funcIdx: -1,
	}, {
		text: `<span class="kw">func</span>`  +
		      ` `                             +
		      `<span class="call">foo</span>` +
		      `() int {`,
	}, {
		text: `<span class="hit">	</span>`         +
		      `<span class="hit kw">return</span>` +
		      `<span class="hit"> </span>`         +
		      `<span class="hit number">0</span>`,
	}, {
		text:      "}",
		isFuncEnd: true,
	}}

	if diff := cmp.Diff(want, got, cmp.AllowUnexported(annotatedLine{})); diff != "" {
		t.Errorf("annotateSource(nil, ...) mismatch (-want +got):\n%s", diff)
	}
}

func TestAnnotateSourceMultipleBlocksOnSameLine(t *testing.T) {
	t.Parallel()
	srcPath  := "testdata/golden/coverage.go"
	src, err := os.ReadFile(srcPath)
	if err != nil { t.Fatal(err) }
	fset         := token.NewFileSet()
	fileAST, err := parser.ParseFile(fset, filepath.Base(srcPath), src, 0)
	if err != nil { t.Fatal(err) }
	file := fset.File(fileAST.Pos())

	profile := &cover.Profile{
		FileName: srcPath,
		Blocks:   []cover.ProfileBlock{{
			// line 4: if n <= 0 { return 0 }
			StartLine:  4, StartCol:  2, // if n <= 0
			EndLine:    4, EndCol:   12,
			NumStmt:    1, Count:     1,
		}, {
			StartLine:  4, StartCol: 14, // return 0
			EndLine:    4, EndCol:   24,
			NumStmt:    1, Count:     1,
		}, {
			// line 5: return Inner(n - 1)
			StartLine:  5, StartCol:  2,
			EndLine:    5, EndCol:   21,
			NumStmt:    1, Count:     1,
		}, {
			// line 9: if n <= 0 { return 1 }
			StartLine:  9, StartCol:  2, // if n <= 0
			EndLine:    9, EndCol:   12,
			NumStmt:    1, Count:     1,
		}, {
			StartLine:  9, StartCol: 14, // return 1
			EndLine:    9, EndCol:   24,
			NumStmt:    1, Count:     1,
		}, {
			// line 10: return Outer(n - 1)
			StartLine: 10, StartCol:  2,
			EndLine:   10, EndCol:   21,
			NumStmt:    1, Count:     1,
		}, {
			// lines 14-15: init body
			StartLine: 14, StartCol:  2,
			EndLine:   15, EndCol:    1,
			NumStmt:    1, Count:     1,
		}},
	}

	got  := annotateSource(fileAST, file, src, nil, profile)
	want := []annotatedLine{{
		funcIdx: -1,
		text:    strings.Join([]string{
			`<span class="kw">package</span>` + ` ` + `testdata`}, "\n"),
	}, {
		funcIdx: -1,
	}, {
		text: strings.Join([]string{
			`<span class="kw">func</span> `   +
			`<span class="call">Outer</span>` + `(` +
			`<span class="arg">n</span>`      + ` int) int {`}, "\n"),
	}, {
		text: strings.Join([]string{
			`<span class="hit">	</span>`          +
			`<span class="hit kw">if</span>`      +
			`<span class="hit"> n </span>`        +
			`<span class="hit oper">&lt;=</span>` +
			`<span class="hit"> </span>`          +
			`<span class="hit number">0</span>`   +
			`<span class="hit"> </span>`          + `{` +
			`<span class="hit"> </span>`          +
			`<span class="hit kw">return</span>`  +
			`<span class="hit"> </span>`          +
			`<span class="hit number">0</span>`   +
			`<span class="hit"> }</span>`}, "\n"),
	}, {
		text: strings.Join([]string{
			`<span class="hit">	</span>`          +
			`<span class="hit kw">return</span>`  +
			`<span class="hit"> </span>`          +
			`<span class="hit call">Inner</span>` +
			`<span class="hit">(n </span>`        +
			`<span class="hit oper">-</span>`     +
			`<span class="hit"> </span>`          +
			`<span class="hit number">1</span>`   +
			`<span class="hit">)</span>`}, "\n"),
	}, {
		text:      "}",
		isFuncEnd: true,
	}, {
		funcIdx: -1,
	}, {
		funcIdx: 1,
		text:    strings.Join([]string{
			`<span class="kw">func</span>`    + ` ` +
			`<span class="call">Inner</span>` + `(` +
			`<span class="arg">n</span>`      + ` int) int {`}, "\n"),
	}, {
		funcIdx: 1,
		text:    strings.Join([]string{
			`<span class="hit">	</span>`          +
			`<span class="hit kw">if</span>`      +
			`<span class="hit"> n </span>`        +
			`<span class="hit oper">&lt;=</span>` +
			`<span class="hit"> </span>`          +
			`<span class="hit number">0</span>`   +
			`<span class="hit"> </span>`          + `{` +
			`<span class="hit"> </span>`          +
			`<span class="hit kw">return</span>`  +
			`<span class="hit"> </span>`          +
			`<span class="hit number">1</span>`   +
			`<span class="hit"> }</span>`}, "\n"),
	}, {
		funcIdx: 1,
		text:    strings.Join([]string{
			`<span class="hit">	</span>`          +
			`<span class="hit kw">return</span>`  +
			`<span class="hit"> </span>`          +
			`<span class="hit call">Outer</span>` +
			`<span class="hit">(n </span>`        +
			`<span class="hit oper">-</span>`     +
			`<span class="hit"> </span>`          +
			`<span class="hit number">1</span>`   +
			`<span class="hit">)</span>` + ` `    +
			`<span class="comment">// mutual recursion with Outer</span>`}, "\n"),
	}, {
		funcIdx:   1,
		isFuncEnd: true,
		text:      "}",
	}, {
		funcIdx: -1,
	}, {
		funcIdx: 2,
		text:    strings.Join([]string{
			`<span class="kw">func</span>`   + ` ` +
			`<span class="call">init</span>` + `() {`}, "\n"),
	}, {
		funcIdx: 2,
		text:    strings.Join([]string{
			`<span class="hit">	_ </span>`        +
			`<span class="hit oper">=</span>`     +
			`<span class="hit"> </span>`          +
			`<span class="hit call">Outer</span>` +
			`<span class="hit">(</span>`          +
			`<span class="hit number">0</span>`   +
			`<span class="hit">)</span>`}, "\n"),
	}, {
		funcIdx:   2,
		isFuncEnd: true,
		text:      "}",
  }}

  if diff := cmp.Diff(want, got, cmp.AllowUnexported(annotatedLine{})); diff != "" {
    t.Errorf("annotateSource() mismatch (-want +got):\n%s", diff)
  }
}

func TestAnnotateSourceBlockOutOfRangePanics(t *testing.T) {
	t.Parallel()
	src  := []byte(strings.Join([]string{
		"package pkg",
		"",
		"func foo() int {",
		"	return 0",
		"}",
		""}, "\n"))
	fset         := token.NewFileSet()
	fileAST, err := parser.ParseFile(fset, "foo.go", src, 0)
	if err != nil { t.Fatal(err) }
	file := fset.File(fileAST.Pos())

	profile := &cover.Profile{
		FileName: "pkg/foo.go",
		Blocks:   []cover.ProfileBlock{{
			StartLine: 10, StartCol: 1, // references line 10 - beyond the file's 5 lines
			EndLine:   10, EndCol:  10, // ibidem
			NumStmt:    1, Count:    1,
		}},
	}

	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic")
		}
	}()

	annotateSource(fileAST, file, src, nil, profile)
	t.Fatal("unreachable: expected panic")
}
