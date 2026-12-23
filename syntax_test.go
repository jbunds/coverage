package main

import (
	"go/ast"
	"go/importer"
	"go/parser"
	"go/scanner"
	"go/token"
	"go/types"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestClassifierIdentifierSubRoles(t *testing.T) {
	t.Parallel()

	type wantToken struct {
		lit string
		cls string
	}

	tests := []struct {
		name        string
		src         string
		nilInfo     bool
		want        []wantToken
		wantNilInfo []wantToken
	}{{
		name: "conversions and builtins: type cast vs func call and builtins",
		src:  `package p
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
			{"MyInt", "type"},
			{"int",   "type"},
			{"f",     "call"},
			{"x",     "arg" },
			{"any",   "type"},
			{"y",     "base"},
			{"MyInt", "type"}, // type conversion, not a function call
			{"p",     "base"},
			{"new",   "call"}, // predeclared builtin
			{"len",   "call"},
			{"y",     "base"},
			{"p",     "base"},
			{"x",     "arg" },
		},
	}, {
		name: "qualified: selector call",
		src:  `package p
import "strings"
func f() {
    _ = strings.Count("a/b", "/")
}`,
		want: []wantToken{
			{"f",       "call"},
			{"strings", "base"}, // package qualifier
			{"Count",   "call"}, // SelectorExpr resolving to Func
		},
	}, {
		name: "qualified: type conversion",
		src:  `package p
import "time"
func f(d time.Duration) {
    _ = time.Duration(0)
}`,
		want: []wantToken{
			{"f",        "call"},
			{"d",        "arg" },
			{"time",     "base"}, // package qualifier
			{"Duration", "type"},
			{"time",     "base"},
			{"Duration", "type"}, // SelectorExpr type conversion, not call
		},
	}, {
		name: "methods: interface method",
		src:  `package p
type Reader interface {
    Read(p []byte) (n int, err error)
}
func f(r Reader) {
    _ = r
}`,
		want: []wantToken{
			{"Reader", "type"},
			{"Read",   "call"}, // interface method spec
			{"p",      "arg" }, // interface method parameter
			{"byte",   "type"},
			{"n",      "arg" }, // interface named return
			{"int",    "type"},
			{"err",    "arg" }, // interface named return
			{"error",  "type"},
			{"f",      "call"},
			{"r",      "arg" },
			{"Reader", "type"},
			{"r",      "arg" },
		},
	}, {
		name: "methods: method value vs func var call",
		src:  `package p
type Counter struct{ n int }
func (c *Counter) Inc() { c.n++ }
func f() {
	c := &Counter{}
	inc := c.Inc
	inc()
}`,
		want: []wantToken{
			{"Counter", "type" },
			{"n",       "field"},
			{"int",     "type" },
			{"c",       "arg"  },
			{"Counter", "type" },
			{"Inc",     "call" }, // method declaration
			{"c",       "arg"  },
			{"n",       "field"},
			{"f",       "call" },
			{"c",       "base" },
			{"Counter", "type" },
			{"inc",     "base" },
			{"c",       "base" },
			{"Inc",     "call" }, // method value selector -> call
			{"inc",     "base" }, // invocation of func-typed variable -> base
		},
	}, {
		name: "iterators: range over func yield param",
		src:  `package p
func f() {
	seq := func(yield func(int) bool) {
		_ = yield(1)
	}
	for v := range seq {
		_ = v
	}
}`,
		want: []wantToken{
			{"f",     "call"},
			{"seq",   "base"},
			{"yield", "arg" }, // parameter declaration -> arg
			{"int",   "type"},
			{"bool",  "type"},
			{"yield", "arg" }, // calling parameter variable -> arg (not call)
			{"v",     "base"},
			{"seq",   "base"},
			{"v",     "base"},
		},
	}, {
		name: "indexing: named value index is not type",
		src:  `package p
func f(arr []int, i int) {
    _ = arr[i]
}`,
		want: []wantToken{
			{"f",   "call"},
			{"arr", "arg" },
			{"int", "type"},
			{"i",   "arg" },
			{"int", "type"},
			{"arr", "arg" },
			{"i",   "arg" }, // parameter, used as index - must be "arg", not "type"
		},
	}, {
		name: "generics: generic type and call",
		src:  `package p
type Box[T comparable] struct{ V T }
func NewBox[T comparable](v T) Box[T] { return Box[T]{V: v} }
func f() {
	b := NewBox[int](42)
	_ = b.V
}`,
		want: []wantToken{
			{"Box",        "type" },
			{"T",          "type" },
			{"comparable", "type" },
			{"V",          "field"},
			{"T",          "type" },
			{"NewBox",     "call" },
			{"T",          "type" },
			{"comparable", "type" },
			{"v",          "arg"  },
			{"T",          "type" },
			{"Box",        "type" },
			{"T",          "type" },
			{"Box",        "type" },
			{"T",          "type" },
			{"V",          "field"},
			{"v",          "arg"  },
			{"f",          "call" },
			{"b",          "base" },
			{"NewBox",     "call" }, // generic function call (IndexExpr)
			{"int",        "type" },
			{"b",          "base" }, // local variable
			{"V",          "field"}, // selector field access
		},
	}, {
		name: "generics: generic method",
		src:  `package p
type Box[T comparable] struct{ V T }
func (b Box[T]) Get() T { return b.V }
func f() {
    b := Box[int]{V: 1}
    _ = b.Get()
}`,
		want: []wantToken{
			{"Box",        "type" },
			{"T",          "type" },
			{"comparable", "type" },
			{"V",          "field"},
			{"T",          "type" },
			{"b",          "arg"  },
			{"Box",        "type" },
			{"T",          "type" },
			{"Get",        "call" },
			{"T",          "type" },
			{"b",          "arg"  },
			{"V",          "field"},
			{"f",          "call" },
			{"b",          "base" },
			{"Box",        "type" },
			{"int",        "type" },
			{"V",          "field"},
			{"b",          "base" },
			{"Get",        "call" },
		},
	}, {
		name: "generics: multi type arg call and alias",
		src:  `package p
type Pair[A, B any] struct{ First A; Second B }
type Map[K comparable, V any] = map[K]V
func NewPair[A, B any](a A, b B) Pair[A, B] { return Pair[A, B]{a, b} }
func f() {
	_ = NewPair[string, int]("x", 1)
}`,
		want: []wantToken{
			{"Pair",       "type" },
			{"A",          "type" },
			{"B",          "type" },
			{"any",        "type" },
			{"First",      "field"},
			{"A",          "type" },
			{"Second",     "field"},
			{"B",          "type" },
			{"Map",        "type" }, // generic type alias
			{"K",          "type" },
			{"comparable", "type" },
			{"V",          "type" },
			{"any",        "type" },
			{"K",          "type" },
			{"V",          "type" },
			{"NewPair",    "call" },
			{"A",          "type" },
			{"B",          "type" },
			{"any",        "type" },
			{"a",          "arg"  },
			{"A",          "type" },
			{"b",          "arg"  },
			{"B",          "type" },
			{"Pair",       "type" },
			{"A",          "type" },
			{"B",          "type" },
			{"Pair",       "type" },
			{"A",          "type" },
			{"B",          "type" },
			{"a",          "arg"  },
			{"b",          "arg"  },
			{"f",          "call" },
			{"NewPair",    "call" }, // multi-type-arg generic call (IndexListExpr)
			{"string",     "type" },
			{"int",        "type" },
		},
	}, {
		name: "nil typeInfo: only structural roles are preserved",
		src:  `package p

func foo(x int) *MyType { return &MyType{Field: x} }`,
		nilInfo:     true,
		wantNilInfo: []wantToken{
			{"foo",    "call"},
			{"x",      "arg" },
			{"int",    "base"},
			{"MyType", "base"},
			{"MyType", "base"},
			{"Field",  "base"},
			{"x",      "base"},
		},
	}}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fset      := token.NewFileSet()
			file, err := parser.ParseFile(fset, "test.go", tt.src, 0)
			if err != nil { t.Fatal(err) }

			var classifier *syntaxClassifier

			if tt.nilInfo {
				classifier = buildSyntaxClassifier(file, nil)
			} else {
				info := &types.Info{
					Types: make(map[ ast.Expr ]types.TypeAndValue),
					Defs:  make(map[*ast.Ident]types.Object),
					Uses:  make(map[*ast.Ident]types.Object),
				}
				conf := types.Config{Importer: importer.Default()}
				if _, err := conf.Check("p", fset, []*ast.File{file}, info); err != nil {
					t.Fatal(err)
				}
				classifier = buildSyntaxClassifier(file, info)
			}

			var got []wantToken
			var sc  scanner.Scanner
			sc.Init(fset.File(file.Pos()), []byte(tt.src), nil, 0)
			for {
				pos, tok, lit := sc.Scan()
				if tok == token.EOF { break }
				if tok != token.IDENT     ||
				   pos == file.Name.Pos() ||
				   lit == "_" { continue }
				got = append(got, wantToken{lit, classifier.classify(tok, pos)})
			}

			want := tt.want
			if tt.nilInfo {
				want = tt.wantNilInfo
			}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(wantToken{})); diff != "" {
				t.Errorf("tokens mismatch (-want +got):\n%s", diff)
			}

		})
	}
}
