package main

import (
	"go/parser"
	"go/token"
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/cover"
)

func TestAnnotateSourceNilTypeInfo(t *testing.T) {
	t.Parallel()
	src  := []byte("package p\n\nfunc foo() int { return 0 }\n")
	fset := token.NewFileSet()
	fileAST, err := parser.ParseFile(fset, "foo.go", src, 0)
	if err != nil { t.Fatal(err) }
	file := fset.File(fileAST.Pos())

	profile := &cover.Profile{
		FileName: "p/foo.go",
		Blocks:   []cover.ProfileBlock{{
			StartLine: 3, StartCol:  1,
			EndLine:   3, EndCol:   20,
			NumStmt:   1, Count:     1,
		}},
	}

	got  := annotateSource(fileAST, file, src, nil, profile)
	want := []annotatedLine{{
		text:    `<span class="kw">package</span> <span class="base">p</span>`,
		funcIdx: -1,
	}, {
		text:    "",
		funcIdx: -1,
	}, {
		text:      `<span class="hit kw">func</span>`  +
		           `<span class="hit"> </span>`        +
		           `<span class="hit call">foo</span>` +
		           `<span class="hit base">(</span>`   +
		           `<span class="hit base">)</span>`   +
		           `<span class="hit"> </span>`        +
		           `<span class="hit base">int</span>` +
		           `<span class="hit"> </span>`        +
		           `<span class="hit base">{</span>`   +
		           `<span class="hit"> </span>`        +
		           `<span class="kw">return</span> `   +
		           `<span class="number">0</span> `    +
		           `<span class="base">}</span>`,
		funcIdx:   0,
		isFuncEnd: true,
	}}

	if diff := cmp.Diff(want, got, cmp.AllowUnexported(annotatedLine{})); diff != "" {
		t.Errorf("annotateSource(nil, ...) mismatch (-want +got):\n%s", diff)
	}
}
