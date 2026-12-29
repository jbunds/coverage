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
