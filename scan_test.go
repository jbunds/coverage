package main

import (
	"go/parser"
	"go/token"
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
		text:    `<span class="kw">package</span> pkg`,
		funcIdx: -1,
	}, {
		funcIdx: -1,
	}, {
		text:    `<span class="kw">func</span>`  +
		         ` `                             +
		         `<span class="call">foo</span>` +
		         `() int {`,
		funcIdx: 0,
	}, {
		text:    `<span class="hit">	</span>`        +
		         `<span class="hit kw">return</span>` +
		         `<span class="hit"> </span>`         +
		         `<span class="hit number">0</span>`,
		funcIdx: 0,
	}, {
		text:      "}",
		funcIdx:   0,
		isFuncEnd: true,
	}}

	if diff := cmp.Diff(want, got, cmp.AllowUnexported(annotatedLine{})); diff != "" {
		t.Errorf("annotateSource(nil, ...) mismatch (-want +got):\n%s", diff)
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
			EndLine:   10, EndCol:  10, // ..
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
