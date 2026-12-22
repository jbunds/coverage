package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"testing"
)

func TestClassifierIdentifierSubRoles(t *testing.T) {
	t.Parallel()

	type wantToken struct {
		lit string
		cls string
	}

	tests := []struct {
		name string
		src  string
		want []wantToken
	}{
		{
			name: "generic type and call",
			src: `package p
type Box[T comparable] struct{ V T }
func NewBox[T comparable](v T) Box[T] { return Box[T]{V: v} }
func f() {
	b := NewBox[int](42)
	_ = b.V
}`,
			want: []wantToken{
				{"Box",        "type"},
				{"T",          "type"},
				{"comparable", "type"},
				{"V",          "field"},
				{"NewBox",     "call"},
				{"v",          "arg"},
				{"NewBox",     "call"},
				{"int",        "type"},
				{"b",          "base"},
			},
		},
		{
			name: "multi type arg call and alias",
			src: `package p
type Pair[A, B any] struct{ First A; Second B }
type Map[K comparable, V any] = map[K]V
func NewPair[A, B any](a A, b B) Pair[A, B] { return Pair[A, B]{a, b} }
func f() {
	_ = NewPair[string, int]("x", 1)
}`,
			want: []wantToken{
				{"Pair",    "type"},
				{"Map",     "type"},
				{"NewPair", "call"},
				{"string",  "type"},
				{"int",     "type"},
			},
		},
		{
			name: "method value vs func var call",
			src: `package p
type Counter struct{ n int }
func (c *Counter) Inc() { c.n++ }
func f() {
	c := &Counter{}
	inc := c.Inc
	inc()
}`,
			want: []wantToken{
				{"Counter", "type"},
				{"n",       "field"},
				{"c",       "arg"},
				{"Inc",     "call"},
				{"Inc",     "call"}, // method value selector -> call
				{"inc",     "base"}, // invocation of func-typed variable -> base
			},
		},
		{
			name: "type cast vs func call and builtins",
			src: `package p
type MyInt int
func f(x any) {
	y := MyInt(1)
	p := new(42)
	_ = len("hi")
	_ = y
	_ = p
	_ = x
}`,
			want: []wantToken{
				{"MyInt", "type"}, // type conversion, not a function call
				{"x",     "arg"},
				{"any",   "type"},
				{"MyInt", "type"},
				{"new",   "call"},
				{"len",   "call"},
			},
		},
		{
			name: "range over func yield param",
			src: `package p
func f() {
	seq := func(yield func(int) bool) {
		_ = yield(1)
	}
	for v := range seq {
		_ = v
	}
}`,
			want: []wantToken{
				{"yield", "arg"},  // parameter declaration -> arg
				{"int",   "type"},
				{"yield", "arg"},  // calling parameter variable -> arg (not call)
				{"v",     "base"},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "test.go", tt.src, 0)
			if err != nil { t.Fatal(err) }

			info := &types.Info{
				Types: make(map[ast.Expr]types.TypeAndValue),
				Defs:  make(map[*ast.Ident]types.Object),
				Uses:  make(map[*ast.Ident]types.Object),
			}
			conf := types.Config{Importer: importer.Default()}
			if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
				t.Fatal(err)
			}

			classifier := buildSyntaxClassifier(file, info)

			var got []wantToken
			var sc scanner.Scanner
			toFile := fset.File(file.Pos())
			sc.Init(toFile, []byte(tt.src), nil, 0)
			for {
				pos, tok, lit := sc.Scan()
				if tok == token.EOF { break }
				if tok != token.IDENT || pos == file.Name.Pos() { continue }
				got = append(got, wantToken{lit, classifier.classify(tok, pos)})
			}

			// verify each expected (lit, cls) appears in order
			idx := 0
			for _, g := range got {
				if idx < len(tt.want) && g == tt.want[idx] {
					idx++
				}
			}
			if idx != len(tt.want) {
				t.Errorf("missing expected token %+v\ngot tokens: %+v", tt.want[idx], got)
			}
		})
	}
}
