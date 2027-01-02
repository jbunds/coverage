package main

import (
	"errors"
	"io"
	"io/fs"
	"math"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/jbunds/progress"
)

var (
	itemIDRE   = regexp.MustCompile(`tree-item-\d+`)
	uniqueIDRE = regexp.MustCompile(`(<li id=|<input type="checkbox" id=|<label for=)"([^"]+)"(/>|>)`)
)

func normalizeItemIDs(s string) string {
	return itemIDRE.ReplaceAllString(s, "tree-item-*")
}

type element struct {
	tag string // "li", "input", "label"
	id  string // raw value from capturing group 2
}

func assertUniqueItemIDs(t *testing.T, html string) {
	t.Helper()

	byKey := make(map[string][]element)
	for _, match := range uniqueIDRE.FindAllStringSubmatch(html, -1) {
		var tag string
		switch match[1] {
		case `<li id=`:                    tag = "li"
		case `<input type="checkbox" id=`: tag = "input"
		case `<label for=`:                tag = "label"
		}
		key       := strings.TrimPrefix(match[2], "module-")
		byKey[key] = append(byKey[key], element{tag: tag, id: match[2]})
	}

	for key, elements := range byKey {
		switch len(elements) {
		case 3:
			if elements[0].tag != "li"    ||
			   elements[1].tag != "input" ||
			   elements[2].tag != "label" {
				t.Errorf("ID %q: unexpected tag order: %v", key, tagList(elements))
				continue
			}
			if elements[1].id != "module-" + elements[0].id {
				t.Errorf(`ID %q: input id %q != "module-"+li id %q`, key, elements[1].id, elements[0].id)
			}
			if elements[2].id != elements[1].id {
				t.Errorf("ID %q: label for %q != input id %q", key, elements[2].id, elements[1].id)
			}
		case 2:
			if elements[0].tag != "input" ||
			   elements[1].tag != "label" {
				t.Errorf("ID %q: unexpected tag order: %v", key, tagList(elements))
				continue
			}
			if elements[1].id != elements[0].id {
				t.Errorf("ID %q: label for %q != input id %q", key, elements[1].id, elements[0].id)
			}
		default:
			t.Fatalf("ID %q appears %d times; want 3 (root) or 2 (child)", key, len(elements))
		}
	}
}

func tagList(elements []element) []string {
	out := make([]string, len(elements))
	for i, e := range elements {
		out[i] = e.tag
	}
	return out
}

func TestBuildTree(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name         string
		fsys         fs.FS
		modules      []modSpec
		cov          map[string]coverage
		readDirFails bool
		want         string
		wantErr      error
	}{{
		name: "succeeds",
		fsys: fstest.MapFS{
			"github.com/user/project/a.go.html":                &fstest.MapFile{},
			"github.com/user/project/dir_one/b.go.html":        &fstest.MapFile{},
			"github.com/user/project/dir_two/c.go.html":        &fstest.MapFile{},
			"github.com/user/project/dir/subdir_one/d.go.html": &fstest.MapFile{},
			"github.com/user/project/dir/subdir_two/e.go.html": &fstest.MapFile{},
		},
		modules: []modSpec{{path: "github.com/user/project"}},
		cov:     map[string]coverage{
			"github.com/user/project/a.go":                {covered: 10, total: 10},
			"github.com/user/project/dir_one/b.go":        {covered:  7, total: 10},
			"github.com/user/project/dir_two/c.go":        {covered:  5, total: 10},
			"github.com/user/project/dir/subdir_one/d.go": {covered:  3, total: 10},
			"github.com/user/project/dir/subdir_two/e.go": {covered:  1, total: 10},
		},
		want: strings.Join([]string{
			`<ul class="tree">`,
			`  <li id="tree-item-1">`,
			`    <input type="checkbox" id="module-tree-item-1"/>`,
			`    <div class="tree-node">`,
			`      <label for="module-tree-item-1"><span class="icon"></span>github.com</label>`,
			`    </div>`,
			`    <ul>`,
			`      <li id="tree-item-2">`,
			`        <input type="checkbox" id="module-tree-item-2"/>`,
			`        <div class="tree-node">`,
			`          <label for="module-tree-item-2"><span class="icon"></span>user</label>`,
			`        </div>`,
			`        <ul>`,
			`          <li id="github%2Ecom%2Fuser%2Fproject">`,
			`            <input type="checkbox" id="module-github%2Ecom%2Fuser%2Fproject"/>`,
			`            <div class="tree-node">`,
			`              <label for="module-github%2Ecom%2Fuser%2Fproject"><span class="icon"></span>project</label>`,
			`              <span class="cov">52.0%</span>`,
			`            </div>`,
			`            <ul>`,
			`              <li><div class="tree-node"><span class="src"><a href="github.com/user/project/a.go.html">a.go</a></span> <span class="cov">100.0%</span></div></li>`,
			`              <li>`,
			`                <input type="checkbox" id="tree-item-3"/>`,
			`                <div class="tree-node">`,
			`                  <label for="tree-item-3"><span class="icon"></span>dir</label>`,
			`                  <span class="cov">20.0%</span>`,
			`                </div>`,
			`                <ul>`,
			`                  <li>`,
			`                    <input type="checkbox" id="tree-item-4"/>`,
			`                    <div class="tree-node">`,
			`                      <label for="tree-item-4"><span class="icon"></span>subdir_one</label>`,
			`                      <span class="cov">30.0%</span>`,
			`                    </div>`,
			`                    <ul>`,
			`                      <li><div class="tree-node"><span class="src"><a href="github.com/user/project/dir/subdir_one/d.go.html">d.go</a></span> <span class="cov">30.0%</span></div></li>`,
			`                    </ul>`,
			`                  </li>`,
			`                  <li>`,
			`                    <input type="checkbox" id="tree-item-5"/>`,
			`                    <div class="tree-node">`,
			`                      <label for="tree-item-5"><span class="icon"></span>subdir_two</label>`,
			`                      <span class="cov">10.0%</span>`,
			`                    </div>`,
			`                    <ul>`,
			`                      <li><div class="tree-node"><span class="src"><a href="github.com/user/project/dir/subdir_two/e.go.html">e.go</a></span> <span class="cov">10.0%</span></div></li>`,
			`                    </ul>`,
			`                  </li>`,
			`                </ul>`,
			`              </li>`,
			`              <li>`,
			`                <input type="checkbox" id="tree-item-6"/>`,
			`                <div class="tree-node">`,
			`                  <label for="tree-item-6"><span class="icon"></span>dir_one</label>`,
			`                  <span class="cov">70.0%</span>`,
			`                </div>`,
			`                <ul>`,
			`                  <li><div class="tree-node"><span class="src"><a href="github.com/user/project/dir_one/b.go.html">b.go</a></span> <span class="cov">70.0%</span></div></li>`,
			`                </ul>`,
			`              </li>`,
			`              <li>`,
			`                <input type="checkbox" id="tree-item-7"/>`,
			`                <div class="tree-node">`,
			`                  <label for="tree-item-7"><span class="icon"></span>dir_two</label>`,
			`                  <span class="cov">50.0%</span>`,
			`                </div>`,
			`                <ul>`,
			`                  <li><div class="tree-node"><span class="src"><a href="github.com/user/project/dir_two/c.go.html">c.go</a></span> <span class="cov">50.0%</span></div></li>`,
			`                </ul>`,
			`              </li>`,
			`            </ul>`,
			`          </li>`,
			`        </ul>`,
			`      </li>`,
			`    </ul>`,
			`  </li>`,
			`</ul>`,
		}, "\n"),
	}, {
		name:    "escapes HTML in module, directory, and file names",
		fsys:    fstest.MapFS{`github.com/user/<proj>&"1"/<dir>/a&"b".go.html`: &fstest.MapFile{}},
		modules: []modSpec{{path: `github.com/user/<proj>&"1"`}},
		cov:     map[string]coverage{`github.com/user/<proj>&"1"/<dir>/a&"b".go`: {covered: 1, total: 2}},
		want:    strings.Join([]string{
			`<ul class="tree">`,
			`  <li id="tree-item-1">`,
			`    <input type="checkbox" id="module-tree-item-1"/>`,
			`    <div class="tree-node">`,
			`      <label for="module-tree-item-1"><span class="icon"></span>github.com</label>`,
			`    </div>`,
			`    <ul>`,
			`      <li id="tree-item-2">`,
			`        <input type="checkbox" id="module-tree-item-2"/>`,
			`        <div class="tree-node">`,
			`          <label for="module-tree-item-2"><span class="icon"></span>user</label>`,
			`        </div>`,
			`        <ul>`,
			`          <li id="github%2Ecom%2Fuser%2F&lt;proj&gt;&amp;&#34;1&#34;">`,
			`            <input type="checkbox" id="module-github%2Ecom%2Fuser%2F&lt;proj&gt;&amp;&#34;1&#34;"/>`,
			`            <div class="tree-node">`,
			`              <label for="module-github%2Ecom%2Fuser%2F&lt;proj&gt;&amp;&#34;1&#34;"><span class="icon"></span>&lt;proj&gt;&amp;&#34;1&#34;</label>`,
			`              <span class="cov">50.0%</span>`,
			`            </div>`,
			`            <ul>`,
			`              <li>`,
			`                <input type="checkbox" id="tree-item-3"/>`,
			`                <div class="tree-node">`,
			`                  <label for="tree-item-3"><span class="icon"></span>&lt;dir&gt;</label>`,
			`                  <span class="cov">50.0%</span>`,
			`                </div>`,
			`                <ul>`,
			`                  <li><div class="tree-node"><span class="src"><a href="github.com/user/&lt;proj&gt;&amp;&#34;1&#34;/&lt;dir&gt;/a&amp;&#34;b&#34;.go.html">a&amp;&#34;b&#34;.go</a></span> <span class="cov">50.0%</span></div></li>`,
			`                </ul>`,
			`              </li>`,
			`            </ul>`,
			`          </li>`,
			`        </ul>`,
			`      </li>`,
			`    </ul>`,
			`  </li>`,
			`</ul>`}, "\n"),
	}, {
		name:         "ReadDir fails",
		fsys:         fstest.MapFS{},
		modules:      []modSpec{{path: "github.com/user/project"}},
		readDirFails: true,
		wantErr:      errors.New("ReadDir failed"),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mfs := &mockFS{
				FS:           tt.fsys,
				readDirFails: tt.readDirFails,
			}
			tb := &treeBuilder{
				outRoot:  mfs,
				modules:  tt.modules,
				covState: &coverageState{cov: tt.cov},
			}
			got, err := tb.buildTree(t.Context(), io.Discard)
			if gotErr, wantErr := errStr(err), errStr(tt.wantErr); gotErr != wantErr {
				t.Errorf("buildTree(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, gotErr, wantErr)
			}
			assertUniqueItemIDs(t, got)
			if diff := cmp.Diff(tt.want, got, cmp.Transformer("normalizeItemIDs", normalizeItemIDs)); diff != "" {
				t.Errorf("buildTree(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestProcessEntry(t *testing.T) {
	t.Parallel()
	prog  := progress.New(t.Context(), 0, io.Discard); t.Cleanup(func() { prog.Close() })
	tests := []struct{
		name         string
		entryName    string
		mode         fs.FileMode
		modules      []modSpec
		fsys         fs.FS
		cov          map[string]coverage
		readDirFails bool
		want         *entryResult
		wantErr      error
	}{{
		name:       "succeeds",
		entryName:  "foo",
		mode:       fs.ModeDir,
		modules:    []modSpec{{path: "github.com/user/project"}},
		fsys:       fstest.MapFS{
			"github.com/user/project/foo/bar/baz.go.html": &fstest.MapFile{},
			"github.com/user/project/foo/boo/hoo.go.html": &fstest.MapFile{},
		},
		cov:        map[string]coverage{
			"github.com/user/project/foo/bar/baz.go": {covered: 17, total: 53},
			"github.com/user/project/foo/boo/hoo.go": {covered: 34, total: 61},
		},
		want:       &entryResult{
			covered:      51, // 17 + 34
			total:       114, // 53 + 61
			pkgPath:     "github.com/user/project/foo",
			srcBasename: "foo",
			html:         strings.Join([]string{
				`<li>`,
				`  <input type="checkbox" id="tree-item-1"/>`,
				`  <div class="tree-node">`,
				`    <label for="tree-item-1"><span class="icon"></span>foo</label>`,
				`    <span class="cov">44.7%</span>`,
				`  </div>`,
				`  <ul>`,
				`    <li>`,
				`      <input type="checkbox" id="tree-item-2"/>`,
				`      <div class="tree-node">`,
				`        <label for="tree-item-2"><span class="icon"></span>bar</label>`,
				`        <span class="cov">32.1%</span>`,
				`      </div>`,
				`      <ul>`,
				`        <li><div class="tree-node"><span class="src"><a href="github.com/user/project/foo/bar/baz.go.html">baz.go</a></span> <span class="cov">32.1%</span></div></li>`,
				`      </ul>`,
				`    </li>`,
				`    <li>`,
				`      <input type="checkbox" id="tree-item-3"/>`,
				`      <div class="tree-node">`,
				`        <label for="tree-item-3"><span class="icon"></span>boo</label>`,
				`        <span class="cov">55.7%</span>`,
				`      </div>`,
				`      <ul>`,
				`        <li><div class="tree-node"><span class="src"><a href="github.com/user/project/foo/boo/hoo.go.html">hoo.go</a></span> <span class="cov">55.7%</span></div></li>`,
				`      </ul>`,
				`    </li>`,
				`  </ul>`,
				`</li>`,
				``}, "\n"),
		},
	}, {
		name:       "directory is a module boundary: skip without recursing",
		entryName:  "bar",
		mode:       fs.ModeDir,
		modules:    []modSpec{{
			path: "github.com/foo",
		}, {
			path: "github.com/foo/bar",
		}},
		fsys:       fstest.MapFS{"github.com/foo/bar/pkg/foo.go.html": &fstest.MapFile{}},
		want:       &entryResult{},
	}, {
		name:      "entry is neither DirEntry nor *.go.html file",
		entryName: "file",
		modules:   []modSpec{{path: "file"}},
		fsys:      fstest.MapFS{"file": &fstest.MapFile{}},
		want:      &entryResult{},
	}, {
		name:         "entry is DirEntry but ReadDir fails",
		entryName:    "dir",
		mode:         fs.ModeDir,
		modules:      []modSpec{{path: "dir"}},
		fsys:         fstest.MapFS{"dir": &fstest.MapFile{Mode: fs.ModeDir}},
		readDirFails: true,
		wantErr:      errors.New("ReadDir failed"),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mfs := &mockFS{
				FS:           tt.fsys,
				readDirFails: tt.readDirFails,
			}
			tb := &treeBuilder{
				outRoot:  mfs,
				modules:  tt.modules,
				covState: &coverageState{cov: tt.cov},
				prog:     prog,
			}
			st := &scanState{
				parentPath: tt.modules[0].path, // walking the first module
				modPath:    tt.modules[0].path, // walking the first module
				entry:      fs.FileInfoToDirEntry(&mockFileInfo{name: tt.entryName, mode: tt.mode}),
			}
			got, err := tb.processEntry(t.Context(), st)
			if gotErr, wantErr := errStr(err), errStr(tt.wantErr); gotErr != wantErr {
				t.Errorf("processEntry(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, gotErr, wantErr)
			}
			if got != nil {
				assertUniqueItemIDs(t, got.html)
			}
			if diff := cmp.Diff(tt.want, got, cmp.AllowUnexported(entryResult{}), cmpopts.IgnoreFields(entryResult{}, "html")); diff != "" {
				t.Errorf("processEntry(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
			if got != nil && tt.want != nil {
				if diff := cmp.Diff(normalizeItemIDs(tt.want.html), normalizeItemIDs(got.html)); diff != "" {
					t.Errorf("processEntry(%q) mismatch (-want +got):\n%s", tt.name, diff)
				}
			}
		})
	}
}

func TestProcessFile(t *testing.T) {
	t.Parallel()
	prog    := progress.New(t.Context(), 0, io.Discard); t.Cleanup(func() { prog.Close() })
	tb      := &treeBuilder{
		covState: &coverageState{},
		prog:     prog,
	}
	pkgPath := "some/package/path/foo"
	st      := &scanState{
		parentPath: "foo",
		entry:      fs.FileInfoToDirEntry(&mockFileInfo{name: "bar.go"}),
	}
	want := &entryResult{
		pkgPath:     pkgPath,
		srcBasename: "bar.go",
		html:        `<li><div class="tree-node"><span class="src"><a href="foo/bar.go">bar.go</a></span> <span class="cov">0.0%</span></div></li>` + "\n",
	}
	got, err := tb.processFile(st, pkgPath, "bar.go")
	if err != nil { t.Fatal(err) }
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(entryResult{})); diff != "" {
		t.Errorf("processFile() mismatch (-want +got):\n%s", diff)
	}
}

func TestSplitBudget(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name    string
		total   float64
		entries int
		want    []float64
	}{{
		name:    "exact split",
		total:   10,
		entries:  2,
		want:    []float64{5, 5},
	}, {
		name:    "single entry absorbs all",
		total:   10,
		entries:  1,
		want:    []float64{10},
	}, {
		name:    "zero entries returns empty slice",
		total:   10,
		entries:  0,
		want:    []float64{},
	}, {
		name:    "zero total",
		total:   0,
		entries: 3,
		want:    []float64{0, 0, 0},
	}, {
		name:    "remainder absorbed by last entry",
		total:   10,
		entries:  3,
		want:    []float64{10.0 / 3.0, 10.0 / 3.0, 10.0 - 2.0 * (10.0 / 3.0)},
	}, {
		name:    "large n",
		total:      1,
		entries: 1000,
		want: func() []float64 {
			per := 1.0 / 1000.0
			s   := make([]float64, 1000)
			for i := range s { s[i] = per }
			s[999] = 1.0 - 999.0 * per
			return s
		}(),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := splitBudget(tt.total, tt.entries)
			// relative tolerance of 1e-13 covers the ~100-ULP cancellation gap at small magnitudes
			if diff := cmp.Diff(tt.want, got, cmpopts.EquateApprox(1e-13, 0)); diff != "" {
				t.Errorf("splitBudget() mismatch (-want +got):\n%s", diff)
			}
			if tt.entries < 1 { return }
			// invariant: sum must equal total (when n > 0)
			tol := float64(tt.entries) * (math.Nextafter(tt.total, math.Inf(1)) - tt.total)
			var sum float64
			for _, v := range got { sum += v }
			if math.Abs(sum - tt.total) > tol {
				t.Errorf("sum = %v, want %v", sum, tt.total)
			}
		})
	}
}

func TestRenderSubDirHTML(t *testing.T) {
	t.Parallel()
	subDirHTML := "subdirectory HTML\n"
	res        := &entryResult{html: subDirHTML, covered: 1, total: 3}
	wantLines  := []string{
		`<li>`,
		`  <input type="checkbox" id="3"/>`,
		`  <div class="tree-node">`,
		`    <label for="3"><span class="icon"></span>foo</label>`,
		`    <span class="cov">33.3%</span>`,
		`  </div>`,
		`  <ul>`,
		strings.TrimRight(subDirHTML, "\n"),
		`  </ul>`,
		`</li>`,
		``,
	}
	hb       := &htmlBuilder{itemID: "3", subDir: "foo"}
	hb.renderSubDirHTML(res)
	got      := res.html
	gotLines := strings.Split(got, "\n")
	if rep := new(reporter); !cmp.Equal(wantLines, gotLines, cmp.Reporter(rep)) {
		t.Errorf("renderSubDirHTML() mismatch (-want +got):\n%s", strings.Join(rep.diffs, "\n"))
	}
}
