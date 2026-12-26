package main

import (
	"errors"
	"go/ast"
	"go/token"
	"go/types"
	"io"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"golang.org/x/tools/cover"
	"golang.org/x/tools/go/packages"
)

func TestRegisterModPaths(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name           string
		fsys           fs.FS
		goModFiles     string
		want           []string
		wantGoModFiles []string
		wantErr        error
	}{{
		name:           "single go.mod file",
		fsys:           fstest.MapFS{"go.mod": &fstest.MapFile{Data: []byte("module github.com/foo/bar")}},
		goModFiles:     "go.mod",
		want:           []string{"github.com/foo/bar"},
		wantGoModFiles: []string{"go.mod"},
	}, {
		name:       "cannot read go.mod",
		fsys:       fstest.MapFS{},
		goModFiles: "go.mod",
		wantErr:    errors.New(`cannot read "go.mod": open go.mod: file does not exist`),
	}, {
		name:       "cannot parse go.mod",
		fsys:       fstest.MapFS{"go.mod": &fstest.MapFile{Data: []byte("bad_directive")}},
		goModFiles: "go.mod",
		wantErr:    errors.New(`cannot parse "go.mod": go.mod:1: unknown directive: bad_directive`),
	}, {
		name:           "go.work file",
		fsys:           fstest.MapFS{
			"go.work":    &fstest.MapFile{Data: []byte("use ./foo")},
			"foo/go.mod": &fstest.MapFile{Data: []byte("module foo")},
		},
		goModFiles:     "go.work",
		want:           []string{"foo"},
		wantGoModFiles: []string{"foo/go.mod"},
	}, {
		name:           "multi-module go.work",
		fsys:           fstest.MapFS{
			"go.work":    &fstest.MapFile{Data: []byte("use (\n	.\n	./bar\n)")},
			"go.mod":     &fstest.MapFile{Data: []byte("module github.com/foo/bar")},
			"bar/go.mod": &fstest.MapFile{Data: []byte("module github.com/foo/bar/baz")},
		},
		goModFiles:     "go.work",
		want:           []string{"github.com/foo/bar", "github.com/foo/bar/baz"},
		wantGoModFiles: []string{"go.mod", "bar/go.mod"},
	}, {
		name:       "cannot read go.work",
		fsys:       fstest.MapFS{},
		goModFiles: "go.work",
		wantErr:    errors.New(`cannot read "go.work": open go.work: file does not exist`),
	}, {
		name:       "cannot parse go.work",
		fsys:       fstest.MapFS{"go.work": &fstest.MapFile{Data: []byte("bad_directive")}},
		goModFiles: "go.work",
		wantErr:    errors.New(`cannot parse "go.work": go.work:1: unknown directive: bad_directive`),
	}, {
		name:       "cannot read go.mod file of used module",
		fsys:       fstest.MapFS{
			"go.work": &fstest.MapFile{Data: []byte("use ./foo")},
		},
		goModFiles: "go.work",
		wantErr:    errors.New(`cannot read "foo/go.mod": open foo/go.mod: file does not exist`),
	}, {
		name:       "cannot parse go.mod file of used module",
		fsys:       fstest.MapFS{
			"go.work":    &fstest.MapFile{Data: []byte("use ./foo")},
			"foo/go.mod": &fstest.MapFile{Data: []byte("bad_directive")},
		},
		goModFiles: "go.work",
		wantErr:    errors.New(`cannot parse "foo/go.mod": foo/go.mod:1: unknown directive: bad_directive`),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{
				fsys: &mockFS{FS: tt.fsys},
			}
			err := rg.registerModPaths(tt.goModFiles)
			if got, want := errStr(err), errStr(tt.wantErr); got != want {
				t.Errorf("registerModPaths(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, got, want)
			}
			if diff := cmp.Diff(tt.want, rg.modPaths); diff != "" {
				t.Errorf("registerModPaths(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
			if diff := cmp.Diff(tt.wantGoModFiles, rg.goModFiles); diff != "" {
				t.Errorf("registerModPaths(%q) goModFiles mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestResolveRepoURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		modPaths []string
		runner   runner
		want     string
	}{{
		name:     "local SSH standard (SCP style)",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "local SSH standard (no extension)",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "local SSH explicit protocol",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "ssh://git@github.com:foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "local HTTPS standard",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "GitHub CI runner (token authentication)",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{
			stdout: "https://x-access-token:ghp_0123456789@github.com/foo/bar.git", // #nosec G101 - false positive (hardcoded creds)
		}}},
		want: "https://github.com/foo/bar",
	}, {
		name:     "GitHub CI runner (standard checkout)",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "SSH explicit protocol with port",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "ssh://git@github.com:2222/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "HTTP remote (not upgraded to HTTPS)",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "http://github.com/foo/bar.git"}}},
		want:     "http://github.com/foo/bar",
	}, {
		name:     "git:// protocol",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "git://github.com/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "SCP-style without userinfo",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "github.com:foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "trailing slash",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar/"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "multi-module (early return)",
		modPaths: []string{
			"github.com/foo/bar",
			"github.com/baz/boo",
		},
		runner: &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar.git"}}},
		want:   "",
	}, {
		name:     "git config fails",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{err: errors.New("git config failed")}}},
		want:     "https://github.com/foo/bar",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{
				modPaths:   tt.modPaths,
				goModFiles: []string{"go.mod"},
			}
			rg.resolveRepoURL(tt.runner)
			if diff := cmp.Diff(tt.want, rg.repoURL); diff != "" {
				t.Errorf("resolveRepoURL(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestPkgPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		profiles []*cover.Profile
		want     []string
	}{{
		name:     "succeeds",
		profiles: []*cover.Profile{
			{FileName: "github.com/foo/bar/baz.go"},
			{FileName: "github.com/foo/bar/boo/bug.go"},
		},
		want: []string{
			"github.com/foo/bar",
			"github.com/foo/bar/boo",
		},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg  := &reportGenerator{profiles: tt.profiles}
			got := rg.pkgPaths()
			if diff := cmp.Diff(tt.want, got, cmpopts.SortSlices(strings.Compare)); diff != "" {
				t.Errorf("getAllPkgPaths(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestPrimeCaches(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		tags         string
		fsys         fs.FS
		goModFiles   []string
		modPaths     []string
		profiles     []*cover.Profile
		pkgLoader    pkgLoader
		want         map[string]string
		wantPatterns map[string][]string
		wantASTFiles []string
		wantErr      error
	}{{
		name: "succeeds",
		fsys: &mockFS{FS: fstest.MapFS{
			"github.com/foo/bar":     &fstest.MapFile{Mode: fs.ModeDir},
			"github.com/foo/bar/boo": &fstest.MapFile{Mode: fs.ModeDir},
		}},
		goModFiles: []string{"go.mod"},
		modPaths:   []string{"github.com/foo/bar"},
		profiles:   []*cover.Profile{
			{FileName: "github.com/foo/bar/baz.go"},
			{FileName: "github.com/foo/bar/boo/bug.go"},
		},
		pkgLoader: &mockPkgLoader{
			results: map[string]loadResult{
				".": {pkgs: []*packages.Package{
					{PkgPath: "github.com/foo/bar",     Dir: "github.com/foo/bar",     GoFiles: []string{"github.com/foo/bar/baz.go"}},
					{PkgPath: "github.com/foo/bar/boo", Dir: "github.com/foo/bar/boo", GoFiles: []string{"github.com/foo/bar/boo/bug.go"}},
				}},
			},
		},
		want: map[string]string{
			"github.com/foo/bar":     "github.com/foo/bar",
			"github.com/foo/bar/boo": "github.com/foo/bar/boo",
		},
	}, {
		name: "multi-module accumulation",
		fsys: &mockFS{FS: fstest.MapFS{
			"github.com/foo/bar": &fstest.MapFile{Mode: fs.ModeDir},
			"github.com/foo/baz": &fstest.MapFile{Mode: fs.ModeDir},
		}},
		goModFiles: []string{"go.mod", "other/go.mod"},
		modPaths:   []string{"github.com/foo/bar", "github.com/foo/baz"},
		profiles:   []*cover.Profile{
			{FileName: "github.com/foo/bar/baz.go"},
			{FileName: "github.com/foo/baz/boo.go"},
		},
		pkgLoader: &mockPkgLoader{
			results: map[string]loadResult{
				".":     {pkgs: []*packages.Package{
					{PkgPath: "github.com/foo/bar", Dir: "github.com/foo/bar", GoFiles: []string{"github.com/foo/bar/baz.go"}},
				}},
				"other": {pkgs: []*packages.Package{
					{PkgPath: "github.com/foo/baz", Dir: "github.com/foo/baz", GoFiles: []string{"github.com/foo/baz/boo.go"}},
				}},
			},
		},
		want: map[string]string{
			"github.com/foo/bar": "github.com/foo/bar",
			"github.com/foo/baz": "github.com/foo/baz",
		},
	}, {
		name:       "build flags propagated when tags set",
		fsys:       &mockFS{FS: fstest.MapFS{"github.com/foo/bar": &fstest.MapFile{Mode: fs.ModeDir}}},
		tags:       "integration",
		goModFiles: []string{"go.mod"},
		modPaths:   []string{"github.com/foo/bar"},
		profiles:   []*cover.Profile{{FileName: "github.com/foo/bar/baz.go"}},
		pkgLoader:  &mockPkgLoader{
			results: map[string]loadResult{
				".": {pkgs: []*packages.Package{
					{PkgPath: "github.com/foo/bar", Dir: "github.com/foo/bar", GoFiles: []string{"github.com/foo/bar/baz.go"}},
				}},
			},
		},
		want: map[string]string{"github.com/foo/bar": "github.com/foo/bar"},
	}, {
		name: "nested workspace: longest module prefix wins",
		fsys: &mockFS{FS: fstest.MapFS{
			"github.com/foo/bar":         &fstest.MapFile{Mode: fs.ModeDir},
			"github.com/foo/bar/baz/pkg": &fstest.MapFile{Mode: fs.ModeDir},
		}},
		goModFiles: []string{"go.mod", "baz/go.mod"},
		modPaths:   []string{"github.com/foo/bar", "github.com/foo/bar/baz"},
		profiles:   []*cover.Profile{
			{FileName: "github.com/foo/bar/baz.go"},
			{FileName: "github.com/foo/bar/baz/pkg/foo.go"},
		},
		pkgLoader: &mockPkgLoader{
			results: map[string]loadResult{
				".":   {pkgs: []*packages.Package{
					{PkgPath: "github.com/foo/bar",         Dir: "github.com/foo/bar",         GoFiles: []string{"github.com/foo/bar/baz.go"}},
				}},
				"baz": {pkgs: []*packages.Package{
					{PkgPath: "github.com/foo/bar/baz/pkg", Dir: "github.com/foo/bar/baz/pkg", GoFiles: []string{"github.com/foo/bar/baz/pkg/foo.go"}},
				}},
			},
		},
		want: map[string]string{
			"github.com/foo/bar":         "github.com/foo/bar",
			"github.com/foo/bar/baz/pkg": "github.com/foo/bar/baz/pkg",
		},
		wantPatterns: map[string][]string{
			".":   {"github.com/foo/bar"},
			"baz": {"github.com/foo/bar/baz/pkg"},
		},
	}, {
		name: "build-constraint-excluded file parsed via ReadDir",
		fsys: &mockFS{FS: fstest.MapFS{
			"github.com/foo/bar":             &fstest.MapFile{Mode: fs.ModeDir},
			"github.com/foo/bar/baz.go":      &fstest.MapFile{Data: []byte("package bar")},
			"github.com/foo/bar/excluded.go": &fstest.MapFile{Data: []byte("package bar")},
		}},
		goModFiles: []string{"go.mod"},
		modPaths:   []string{"github.com/foo/bar"},
		profiles:   []*cover.Profile{{FileName: "github.com/foo/bar/baz.go"}},
		pkgLoader:  &mockPkgLoader{
			results: map[string]loadResult{
				".": {pkgs: []*packages.Package{
					{PkgPath: "github.com/foo/bar", Dir: "github.com/foo/bar", GoFiles: []string{"github.com/foo/bar/baz.go"}},
				}},
			},
		},
		want:         map[string]string{"github.com/foo/bar": "github.com/foo/bar"},
		wantASTFiles: []string{"github.com/foo/bar/baz.go", "github.com/foo/bar/excluded.go"},
	}, {
		name:       "packages.Load fails",
		goModFiles: []string{"go.mod"},
		modPaths:   []string{"this/will/fail"},
		profiles:   []*cover.Profile{{FileName: "this/will/fail/foo.go"}},
		pkgLoader:  &mockPkgLoader{
			results: map[string]loadResult{
				".": {err: errors.New("packages.Load failed")},
			},
		},
		wantErr: errors.New("packages.Load failed"),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{
				warn:        io.Discard,
				fsys:        &mockFS{FS: tt.fsys},
				goModFiles:  tt.goModFiles,
				modPaths:    tt.modPaths,
				profiles:    tt.profiles,
				pkgDirCache: make(map[string]string),
				globalTypes: make(map[string]*types.Info),
				globalASTs:  make(map[string]*ast.File),
				globalFset:  token.NewFileSet(),
			}
			err := rg.primeCaches(t.Context(), tt.tags, tt.pkgLoader, io.Discard)
			if gotErr, wantErr := errStr(err), errStr(tt.wantErr); gotErr != wantErr {
				t.Errorf("primeCaches(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, gotErr, wantErr)
			}
			if tt.wantErr != nil { return }
			if diff := cmp.Diff(tt.want, rg.pkgDirCache); diff != "" {
				t.Errorf("primeCaches(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
			gotASTFiles := slices.Collect(maps.Keys(rg.globalASTs))
			if diff := cmp.Diff(tt.wantASTFiles, gotASTFiles, cmpopts.EquateEmpty(), cmpopts.SortSlices(strings.Compare)); diff != "" {
				t.Errorf("rg.globalASTs mismatch (-want +got):\n%s", diff)
			}
			if ml, ok := tt.pkgLoader.(*mockPkgLoader); ok && tt.tags != "" {
				if diff := cmp.Diff([]string{"-tags", tt.tags}, ml.cfg.BuildFlags); diff != "" {
					t.Errorf("BuildFlags mismatch (-want +got):\n%s", diff)
				}
			}
			if ml, ok := tt.pkgLoader.(*mockPkgLoader); ok && tt.wantPatterns != nil {
				if diff := cmp.Diff(tt.wantPatterns, ml.patterns, cmpopts.SortSlices(strings.Compare)); diff != "" {
					t.Errorf("patterns mismatch (-want +got):\n%s", diff)
				}
			}
		})
	}
}
