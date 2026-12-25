package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/cover"
)

func TestWriteCovHTMLFiles(t *testing.T) {
	t.Parallel()
	preamble := strings.Join([]string{
		`<!DOCTYPE html>`,
		`<html lang="en">`,
		`<head>`,
		`<meta charset="utf-8">`,
		`<link rel="icon"       href="../../favicon.ico" type="image/vnd.microsoft.icon">`,
		`<link rel="stylesheet" href="../../style.css">`,
		`<link rel="stylesheet" href="../../syntax.css">`}, "\n")
	postamble := strings.Join([]string{
		`<script src="../../child.js"></script>`,
		`</body>`,
		`</html>`}, "\n")
	tests := []struct {
		name             string
		fsys             fs.FS
		pkgDirCache      map[string]string
		profiles         []*cover.Profile
		skipSeedASTCache bool
		mkdirAllFails    bool
		writeFileFails   bool
		wantFiles        map[string]string
		wantErr          error
	}{{
		name: "succeeds",
		fsys: fstest.MapFS{
			"foo/bar/baz.go": &fstest.MapFile{
				Data: []byte(strings.Join([]string{
					`package hello`,
					``,
					`import (`,
					`	"context"`,
					`	"fmt"`,
					`	"os"`,
					``,
					`	"github.com/jbunds/progress"`,
					`)`,
					``,
					`// line comment`,
					``,
					`/* block`,
					`   comment */`,
					``,
					`func hello() {`,
					``,
					`	// another line comment`,
					``,
					`	/* another`,
					`	   block`,
					`	   comment */`,
					``,
					`	prog := progress.New(context.Background(), 3, os.Stderr)`,
					`	defer prog.Close()`,
					``,
					`	for range 3 {`,
					`		fmt.Println("hello world")`,
					`		prog.Report(float64(1), "said hello")`,
					`	}`,
					``,
					`	// yet another line comment`,
					`}`,
					``,
				}, "\n")),
			},
			"boo/hoo/bug.go": &fstest.MapFile{
				Data: []byte(strings.Join([]string{
					`package pants`,
					``,
					`import "fmt"`,
					``,
					`func pants() { fmt.Println("hello, pants") }`,
					``,
				}, "\n")),
			},
		},
		pkgDirCache: map[string]string{
			"foo/bar": "foo/bar",
			"boo/hoo": "boo/hoo",
		},
		profiles: []*cover.Profile{{
			FileName: "foo/bar/baz.go",
			Blocks:   []cover.ProfileBlock{{
				StartLine: 18, StartCol: 2,
				EndLine:   19, EndCol:   1,
				NumStmt:    1, Count:    1,
			}},
		}, {
			FileName: "boo/hoo/bug.go",
			Blocks:   []cover.ProfileBlock{{
				StartLine: 5, StartCol: 16,
				EndLine:   5, EndCol:   42,
				NumStmt:   1,
			}},
		}},
		wantFiles: map[string]string{
			"foo/bar/baz.go.html": strings.Join([]string{
				preamble,
				`<title>foo/bar/baz.go</title>`,
				`</head>`,
				`<body id="code" class="line-numbers">`,
				`<div class="line" data-line="1"><span class="kw">package</span> <span class="base">hello</span></div>`,
				`<div class="line" data-line="2"></div>`,
				`<div class="line" data-line="3"><span class="kw">import</span> <span class="base">(</span></div>`,
				`<div class="line" data-line="4">	<span class="string">&#34;context&#34;</span></div>`,
				`<div class="line" data-line="5">	<span class="string">&#34;fmt&#34;</span></div>`,
				`<div class="line" data-line="6">	<span class="string">&#34;os&#34;</span></div>`,
				`<div class="line" data-line="7"></div>`,
				`<div class="line" data-line="8">	<span class="string">&#34;github.com/jbunds/</span><span class="base">progress</span><span class="string">&#34;</span></div>`,
				`<div class="line" data-line="9"><span class="base">)</span></div>`,
				`<div class="line" data-line="10"></div>`,
				`<div class="line" data-line="11"><span class="comment">// line comment</span></div>`,
				`<div class="line" data-line="12"></div>`,
				`<div class="line" data-line="13"><span class="comment">/* block</span></div>`,
				`<div class="line" data-line="14"><span class="comment">   comment */</span></div>`,
				`<div class="line" data-line="15"></div>`,
				`<div class="func"><input type="checkbox" id="func-0" checked/>`,
				`  <label for="func-0" class="line" data-line="16"><span class="kw">func</span> <span class="call">hello</span><span class="base">(</span><span class="base">)</span> <span class="base">{</span></label>`,
				`  <div class="func-body">`,
				`    <div class="line" data-line="17"></div>`,
				`    <div class="line" data-line="18"><span class="hit">	</span><span class="hit comment">// another line comment</span></div>`,
				`    <div class="line" data-line="19"></div>`,
				`    <div class="line" data-line="20">	<span class="comment">/* another</span></div>`,
				`    <div class="line" data-line="21"><span class="comment">	   block</span></div>`,
				`    <div class="line" data-line="22"><span class="comment">	   comment */</span></div>`,
				`    <div class="line" data-line="23"></div>`,
				`    <div class="line" data-line="24">	<span class="base">prog</span> <span class="oper">:=</span> <span class="base">progress</span><span class="base">.</span><span class="call">New</span><span class="base">(</span><span class="base">context</span><span class="base">.</span><span class="call">Background</span><span class="base">(</span><span class="base">)</span><span class="base">,</span> <span class="number">3</span><span class="base">,</span> <span class="base">os</span><span class="base">.</span><span class="base">Stderr</span><span class="base">)</span></div>`,
				`    <div class="line" data-line="25">	<span class="kw">defer</span> <span class="base">prog</span><span class="base">.</span><span class="call">Close</span><span class="base">(</span><span class="base">)</span></div>`,
				`    <div class="line" data-line="26"></div>`,
				`    <div class="line" data-line="27">	<span class="kw">for</span> <span class="kw">range</span> <span class="number">3</span> <span class="base">{</span></div>`,
				`    <div class="line" data-line="28">		<span class="base">fmt</span><span class="base">.</span><span class="call">Println</span><span class="base">(</span><span class="string">&#34;hello world&#34;</span><span class="base">)</span></div>`,
				`    <div class="line" data-line="29">		<span class="base">prog</span><span class="base">.</span><span class="call">Report</span><span class="base">(</span><span class="type">float64</span><span class="base">(</span><span class="number">1</span><span class="base">)</span><span class="base">,</span> <span class="string">&#34;said hello&#34;</span><span class="base">)</span></div>`,
				`    <div class="line" data-line="30">	<span class="base">}</span></div>`,
				`    <div class="line" data-line="31"></div>`,
				`    <div class="line" data-line="32">	<span class="comment">// yet another line comment</span></div>`,
				`    <div class="line" data-line="33"><span class="base">}</span></div>`,
				`  </div>`,
				`</div>`,
				postamble}, "\n"),
			"boo/hoo/bug.go.html": strings.Join([]string{
				preamble,
				`<title>boo/hoo/bug.go</title>`,
				`</head>`,
				`<body id="code" class="line-numbers">`,
				`<div class="line" data-line="1"><span class="kw">package</span> <span class="base">pants</span></div>`,
				`<div class="line" data-line="2"></div>`,
				`<div class="line" data-line="3"><span class="kw">import</span> <span class="string">&#34;fmt&#34;</span></div>`,
				`<div class="line" data-line="4"></div>`,
				`<div class="func"><input type="checkbox" id="func-0" checked/>`,
				`  <label for="func-0" class="line" data-line="5"><span class="miss kw">func</span><span class="miss"> </span><span class="miss call">pants</span><span class="miss base">(</span><span class="miss base">)</span><span class="miss"> </span><span class="miss base">{</span><span class="miss"> </span><span class="miss base">fmt</span><span class="miss base">.</span><span class="miss call">Println</span><span class="miss base">(</span><span class="miss string">&#34;hello, pants&#34;</span><span class="base">)</span> <span class="base">}</span></label>`,
				`</div>`,
				postamble}, "\n"),
			},
	}, {
		name: "AST not pre-populated; seedMissingASTs recovers",
		fsys: fstest.MapFS{
			"foo/bar/baz.go": &fstest.MapFile{
				Data: []byte("package bar\n\nfunc hello() {\n\tfmt.Println(\"hello\")\n}\n"),
			},
		},
		pkgDirCache: map[string]string{"foo/bar": "foo/bar"},
		profiles:    []*cover.Profile{{
			FileName: "foo/bar/baz.go",
			Blocks:   []cover.ProfileBlock{{
				StartLine: 3, StartCol: 2,
				EndLine:   4, EndCol:   2,
				NumStmt:   1, Count:    1,
			}},
		}},
		skipSeedASTCache: true,
		wantFiles:        map[string]string{
			"foo/bar/baz.go.html": strings.Join([]string{
				preamble,
				`<title>foo/bar/baz.go</title>`,
				`</head>`,
				`<body id="code" class="line-numbers">`,
				`<div class="line" data-line="1"><span class="kw">package</span> <span class="base">bar</span></div>`,
				`<div class="line" data-line="2"></div>`,
				`<div class="func"><input type="checkbox" id="func-0" checked/>`,
				`  <label for="func-0" class="line" data-line="3"><span class="hit kw">func</span><span class="hit"> </span><span class="hit call">hello</span><span class="hit base">(</span><span class="hit base">)</span><span class="hit"> </span><span class="hit base">{</span></label>`,
				`  <div class="func-body">`,
				`    <div class="line" data-line="4"><span class="hit">	</span><span class="base">fmt</span><span class="base">.</span><span class="base">Println</span><span class="base">(</span><span class="string">&#34;hello&#34;</span><span class="base">)</span></div>`,
				`    <div class="line" data-line="5"><span class="base">}</span></div>`,
				`  </div>`,
				`</div>`,
				postamble}, "\n"),
		},
	}, {
		name:     "source does not exist",
		fsys:     fstest.MapFS{},
		profiles: []*cover.Profile{{FileName: "foo.go"}},
		wantErr:  errors.New(`cannot read "foo.go": open foo.go: file does not exist`),
	}, {
		name:          "MkdirAll fails",
		fsys:          fstest.MapFS{"foo.go": &fstest.MapFile{Data: []byte("package foo")}},
		profiles:      []*cover.Profile{{FileName: "foo.go"}},
		mkdirAllFails: true,
		wantErr:       errors.New(`cannot create directory ".": MkdirAll failed`),
	}, {
		name:           "WriteFile fails",
		fsys:           fstest.MapFS{"foo.go": &fstest.MapFile{Data: []byte("package foo")}},
		profiles:       []*cover.Profile{{FileName: "foo.go"}},
		writeFileFails: true,
		wantErr:        errors.New(`cannot write HTML file for "foo.go.html": WriteFile failed`),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			mfs := &mockFS{
				FS:             tt.fsys,
				files:          make(map[string][]byte),
				mkdirAllFails:  tt.mkdirAllFails,
				writeFileFails: tt.writeFileFails,
			}

			fset := token.NewFileSet()
			asts := make(map[string]*ast.File)
			typs := make(map[string]*types.Info)

			for _, prof := range tt.profiles {
				if tt.skipSeedASTCache { continue }
				src, err           := fs.ReadFile(tt.fsys, prof.FileName);                              if err != nil { continue } // SUT will yield an error on its own read
				fileAST, err       := parser.ParseFile(fset, prof.FileName, src, parser.ParseComments); if err != nil { t.Fatal(err) }
				pkg                := types.NewPackage(fileAST.Name.Name, fileAST.Name.Name)
				typs[prof.FileName] = newTypeInfo(t, fset, pkg, []*ast.File{fileAST})
				asts[prof.FileName] = fileAST
			}

			rg := &reportGenerator{
				warn:        io.Discard,
				write:       true,
				fsys:        mfs,
				outRoot:     mfs,
				covState:    &coverageState{},
				profiles:    tt.profiles,
				globalFset:  fset,
				globalASTs:  asts,
				globalTypes: typs,
				pkgDirCache: tt.pkgDirCache,
			}

			err := rg.writeCovHTMLFiles(t.Context(), io.Discard)

			if got, want := errStr(err), errStr(tt.wantErr); got != want {
				t.Errorf("writeCovHTMLFiles(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, got, want)
			}

			if len(mfs.files) != len(tt.wantFiles) {
				t.Errorf("writeCovHTMLFiles(%q) wrote %d files, want %d", tt.name, len(mfs.files), len(tt.wantFiles))
			}

			for name, data := range tt.wantFiles {
				got       := string(mfs.files[name])
				wantLines := strings.Split(strings.TrimSuffix(data, "\n"), "\n")
				gotLines  := strings.Split(strings.TrimSuffix(got,  "\n"), "\n")
				var rep reporter
				if !cmp.Equal(wantLines, gotLines, cmp.Reporter(&rep)) {
					t.Errorf("writeCovHTMLFiles(%q) mismatch (-want +got):\n%s", tt.name, strings.Join(rep.diffs, "\n"))
				}
			}
		})
	}
}

func TestWriteIndexHTMLFile(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name          string
		embeddedFiles fs.FS
		modPaths      []string
		repoURL       string
		treeHTML      string
		wantFiles     map[string]string
		wantErr       error
	}{{
		name:          "single go.mod file",
		embeddedFiles: fstest.MapFS{indexHTML: &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"title:      {{ .Title      }}",
				"headerHTML: {{ .HeaderHTML }}",
				"treeHTML:   {{ .TreeHTML   }}"}, "\n"),
			),
		}},
		modPaths:  []string{"github.com/foo/bar"},
		repoURL:   "https://github.com/foo/bar",
		treeHTML:  "foo",
		wantFiles: map[string]string{
			"index.html": strings.Join([]string{
				"title:      Go test coverage // github.com/foo/bar",
				`headerHTML: <code><a target="_blank" href="https://github.com/foo/bar">github.com/foo/bar</a></code>`,
				`treeHTML:   foo`}, "\n",
			),
		},
	}, {
		name:          "multiple go.mod files",
		embeddedFiles: fstest.MapFS{indexHTML: &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				`<title>{{ .Title }}</title>`,
				"<div class=\"centered\">\n{{ .HeaderHTML }}\n</div>",
				"<div id=\"tree\">\n{{ .TreeHTML }}\n</div>",
			}, "\n")),
		}},
		modPaths:  []string{"github.com/foo/bar", "github.com/baz/boo"},
		treeHTML:  "tree HTML",
		wantFiles: map[string]string{
			"index.html": strings.Join([]string{
				`<title>Go test coverage</title>`,
				`<div class="centered">`,
				`  <div class="dropdown-wrapper">`,
				`    <input type="checkbox" id="modules-menu"/>`,
				`    <label for="modules-menu" class="dropdown-toggle">modules</label>`,
				`    <div class="dropdown-menu">`,
				`      <span data-for="module-github%2Ecom%2Ffoo%2Fbar" class="dropdown-link">github.com/foo/bar</span>`,
				`      <span data-for="module-github%2Ecom%2Fbaz%2Fboo" class="dropdown-link">github.com/baz/boo</span>`,
				`    </div>`,
				`  </div>`,
				`</div>`,
				`<div id="tree">`,
				`tree HTML`,
				`</div>`}, "\n",
			),
		},
	}, {
		name:          "escapes HTML in single go.mod file",
		embeddedFiles: fstest.MapFS{indexHTML: &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				"<title>{{ .Title }}</title>",
				"{{ .HeaderHTML }}",
				"{{ .TreeHTML }}"}, "\n"),
			),
		}},
		modPaths:  []string{`github.com/foo/<bar>&"baz"`},
		repoURL:   `https://github.com/foo/bar?a=1&b="2"`,
		treeHTML:  "<ul></ul>",
		wantFiles: map[string]string{
			"index.html": strings.Join([]string{
				`<title>Go test coverage // github.com/foo/&lt;bar&gt;&amp;&#34;baz&#34;</title>`,
				`<code><a target="_blank" href="https://github.com/foo/bar?a=1&amp;b=&#34;2&#34;">github.com/foo/&lt;bar&gt;&amp;&#34;baz&#34;</a></code>`,
				`<ul></ul>`}, "\n",
			),
		},
	}, {
		name:          "escapes HTML in multiple go.mod files",
		embeddedFiles: fstest.MapFS{indexHTML: &fstest.MapFile{
			Data: []byte(strings.Join([]string{
				`<title>{{ .Title }}</title>`,
				"{{ .HeaderHTML }}",
				"{{ .TreeHTML }}",
			}, "\n")),
		}},
		modPaths:  []string{`github.com/foo/<bar>`, `github.com/baz/"boo"&qux`},
		treeHTML:  "<ul></ul>",
		wantFiles: map[string]string{
			"index.html": strings.Join([]string{
				`<title>Go test coverage</title>`,
				`  <div class="dropdown-wrapper">`,
				`    <input type="checkbox" id="modules-menu"/>`,
				`    <label for="modules-menu" class="dropdown-toggle">modules</label>`,
				`    <div class="dropdown-menu">`,
				`      <span data-for="module-github%2Ecom%2Ffoo%2F&lt;bar&gt;" class="dropdown-link">github.com/foo/&lt;bar&gt;</span>`,
				`      <span data-for="module-github%2Ecom%2Fbaz%2F&#34;boo&#34;&amp;qux" class="dropdown-link">github.com/baz/&#34;boo&#34;&amp;qux</span>`,
				`    </div>`,
				`  </div>`,
				`<ul></ul>`}, "\n",
			),
		},
	}, {
		name:          "template.ParseFS fails because index file does not exist",
		modPaths:      []string{"github.com/foo/bar", "github.com/baz/boo"},
		embeddedFiles: fstest.MapFS{},
		wantErr:       fmt.Errorf("cannot parse %q: template: pattern matches no files: `%s`", indexHTML, indexHTML),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mfs := &mockFS{
				files: make(map[string][]byte),
			}
			rg := &reportGenerator{
				fsys:          mfs,
				outRoot:       mfs,
				modPaths:      tt.modPaths,
				repoURL:       tt.repoURL,
				embeddedFiles: tt.embeddedFiles,
			}
			gotErr := rg.writeIndexHTMLFile(tt.treeHTML)
			if got, want := errStr(gotErr), errStr(tt.wantErr); got != want {
				t.Errorf("writeIndexHTMLFile(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, got, want)
			}
			if tt.wantErr != nil { return }
			got := make(map[string]string, len(mfs.files))
			for name, data := range mfs.files {
				got[name] = string(data)
			}
			if diff := cmp.Diff(tt.wantFiles, got); diff != "" {
				t.Errorf("writeIndexHTMLFile(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestWriteTemplateFile(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name          string
		embeddedFiles fs.FS
		fileName      string
		tmplData      struct{ SomeVar string }
		wantFiles     map[string]string
		wantErr       error
	}{{
		name:          "succeeds",
		fileName:      "foo",
		embeddedFiles: fstest.MapFS{"foo": &fstest.MapFile{Data: []byte("someVar: {{ .SomeVar }}") }},
		tmplData:      struct{ SomeVar string }{SomeVar: "some var value"},
		wantFiles:     map[string]string{"foo": "someVar: some var value"},
	}, {
		name:          "template.Execute fails",
		fileName:      "bar",
		embeddedFiles: fstest.MapFS{"bar": &fstest.MapFile{Data: []byte("NoSuchField: {{ .NoSuchField }}") }},
		wantErr:       errors.New(
			`cannot render template: `            +
			`template: bar:1:16: `                +
			`executing "bar" at <.NoSuchField>: ` +
			`can't evaluate field NoSuchField in type struct { SomeVar string }`),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mfs := &mockFS{files: make(map[string][]byte)}
			rg  := &reportGenerator{
				fsys:          mfs,
				outRoot:       mfs,
				embeddedFiles: tt.embeddedFiles,
			}
			err := rg.writeTemplateFile(tt.fileName, tt.tmplData)
			if got, want := errStr(err), errStr(tt.wantErr); got != want {
				t.Errorf("writeTemplateFile(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, got, want)
			}
			if tt.wantErr != nil {
				if len(mfs.files) != 0 {
					t.Errorf("writeTemplateFile(%q) wrote files despite error", tt.name)
				}
				return
			}
			got := make(map[string]string, len(mfs.files))
			for name, data := range mfs.files {
				got[name] = string(data)
			}
			if diff := cmp.Diff(tt.wantFiles, got); diff != "" {
				t.Errorf("writeTemplateFile(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestWritePreambleAndPostamble(t *testing.T) {
	t.Parallel()
	sb := new(strings.Builder)
	ew := newErrorWriter(sb)
	writePreamble(ew, `../"evil"/`, `pkg/<script>&"x".go`)
	writePostamble(ew, `../"evil"/child.js`)
	if err := ew.err(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := strings.Join([]string{
		`<!DOCTYPE html>`,
		`<html lang="en">`,
		`<head>`,
		`<meta charset="utf-8">`,
		`<link rel="icon"       href="../&#34;evil&#34;/favicon.ico" type="image/vnd.microsoft.icon">`,
		`<link rel="stylesheet" href="../&#34;evil&#34;/style.css">`,
		`<link rel="stylesheet" href="../&#34;evil&#34;/syntax.css">`,
		`<title>pkg/&lt;script&gt;&amp;&#34;x&#34;.go</title>`,
		`</head>`,
		`<body id="code" class="line-numbers">`,
		`<script src="../&#34;evil&#34;/child.js"></script>`,
		`</body>`,
		`</html>`,
	}, "\n")
	if diff := cmp.Diff(want, sb.String()); diff != "" {
		t.Errorf("writePreamble / writePostamble mismatch (-want +got):\n%s", diff)
	}
}

func TestSeedMissingASTs(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name       string
		src        []byte
		workUnit   workUnit
		wantStderr string
	}{{
		name:     "missing AST cache entry",
		src:      []byte("package pkg\n\nfunc foo() int { return 0 }\n"),
		workUnit: workUnit{
			profile: &cover.Profile{
				FileName: "pkg/foo.go",
				Blocks:   []cover.ProfileBlock{{
					StartLine: 3, StartCol:  1,
					EndLine:   3, EndCol:   20,
					NumStmt:   1, Count:     1,
				}},
			},
			outPath: "foo.go.html",
		},
		wantStderr: `warning: source file "pkg/foo.go" not in AST cache; parsing for basic annotations` + "\n",
	}, {
		name:       "missing AST cache entry; src parsing fails",
		src:        []byte("this will not parse"),
		workUnit:   workUnit{profile: &cover.Profile{FileName: "pkg/foo.go"}},
		wantStderr: strings.Join([]string{
			`warning: source file "pkg/foo.go" not in AST cache; parsing for basic annotations`,
			`warning: cannot parse "pkg/foo.go": pkg/foo.go:1:1: expected 'package', found this`}, "\n") + "\n",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			buf := new(bytes.Buffer)
			rg  := &reportGenerator{
				write:       false,
				warn:        buf,
				globalASTs:  make(map[string]*ast.File), // empty: file not in cache
				globalFset:  token.NewFileSet(),
				pkgDirCache: map[string]string{"pkg": "pkg"},
				fsys:        &mockFS{FS: fstest.MapFS{
					"pkg/foo.go": &fstest.MapFile{Data: tt.src}},
				},
			}
			rg.seedMissingASTs([]workUnit{tt.workUnit})
			if diff := cmp.Diff(tt.wantStderr, buf.String()); diff != "" {
				t.Errorf("warning mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func newTypeInfo(t *testing.T, fset *token.FileSet, pkg *types.Package, files []*ast.File) *types.Info {
	t.Helper()
	info := &types.Info{
		Defs:       make(map[*ast.Ident       ]types.Object),
		Uses:       make(map[*ast.Ident       ]types.Object),
		Types:      make(map[ast.Expr         ]types.TypeAndValue),
		Instances:  make(map[*ast.Ident       ]types.Instance),
		Implicits:  make(map[ast.Node         ]types.Object),
		Selections: make(map[*ast.SelectorExpr]*types.Selection),
		Scopes:     make(map[ast.Node         ]*types.Scope),
	}
	if err := types.NewChecker(&types.Config{
		Importer: importer.ForCompiler(fset, "source", nil)}, fset, pkg, info).Files(files); err != nil {
		t.Fatal(err)
	}
	return info
}
