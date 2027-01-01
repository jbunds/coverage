package main

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/cover"
)

func TestReadModPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		fsys    fs.FS
		modFile string
		want    string
		wantErr error
	}{{
		name:    "single go.mod file",
		fsys:    fstest.MapFS{"go.mod": &fstest.MapFile{Data: []byte("module github.com/foo/bar")}},
		modFile: "go.mod",
		want:    "github.com/foo/bar",
	}, {
		name:    "cannot read go.mod",
		fsys:    fstest.MapFS{},
		modFile: "go.mod",
		wantErr: errors.New(`cannot read "go.mod": open go.mod: file does not exist`),
	}, {
		name:    "cannot parse go.mod",
		fsys:    fstest.MapFS{"go.mod": &fstest.MapFile{Data: []byte("bad_directive")}},
		modFile: "go.mod",
		wantErr: errors.New(`cannot parse "go.mod": go.mod:1: unknown directive: bad_directive`),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{fsys: &mockFS{FS: tt.fsys}}
			got, err := rg.readModPath(tt.modFile)
			if got, want := errStr(err), errStr(tt.wantErr); got != want {
				t.Errorf("readModPath(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.modFile, err, tt.wantErr)
			}
			if err == nil && got != tt.want {
				t.Errorf("readModPath(%q) = %q, want %q", tt.modFile, got, tt.want)
			}
		})
	}
}

func TestRegisterModPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		fsys        fs.FS
		modFiles    string
		wantModules []modSpec
		wantErr     error
	}{{
		name:        "single go.mod file",
		fsys:        fstest.MapFS{"go.mod": &fstest.MapFile{Data: []byte("module github.com/foo/bar")}},
		modFiles:    "go.mod",
		wantModules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
	}, {
		name: "go.work file",
		fsys: fstest.MapFS{
			"go.work":    &fstest.MapFile{Data: []byte("use ./foo")},
			"foo/go.mod": &fstest.MapFile{Data: []byte("module foo")},
		},
		modFiles:    "go.work",
		wantModules: []modSpec{{modFile: "foo/go.mod", path: "foo"}},
	}, {
		name: "multi-module go.work",
		fsys: fstest.MapFS{
			"go.work":    &fstest.MapFile{Data: []byte("use .\nuse ./bar")},
			"go.mod":     &fstest.MapFile{Data: []byte("module github.com/foo/bar")},
			"bar/go.mod": &fstest.MapFile{Data: []byte("module github.com/foo/bar/baz")},
		},
		modFiles:    "go.work",
		wantModules: []modSpec{
			{modFile: "go.mod",     path: "github.com/foo/bar"},
			{modFile: "bar/go.mod", path: "github.com/foo/bar/baz"},
		},
	}, {
		name:     "cannot read go.work",
		fsys:     fstest.MapFS{},
		modFiles: "go.work",
		wantErr:  errors.New(`cannot read "go.work": open go.work: file does not exist`),
	}, {
		name:     "cannot parse go.work",
		fsys:     fstest.MapFS{"go.work": &fstest.MapFile{Data: []byte("bad_directive")}},
		modFiles: "go.work",
		wantErr:  errors.New(`cannot parse "go.work": go.work:1: unknown directive: bad_directive`),
	}, {
		name: "cannot read go.mod file of used module",
		fsys: fstest.MapFS{
			"go.work": &fstest.MapFile{Data: []byte("use ./foo")},
		},
		modFiles: "go.work",
		wantErr:  errors.New(`cannot read "foo/go.mod": open foo/go.mod: file does not exist`),
	}, {
		name: "cannot parse go.mod file of used module",
		fsys: fstest.MapFS{
			"go.work":    &fstest.MapFile{Data: []byte("use ./foo")},
			"foo/go.mod": &fstest.MapFile{Data: []byte("bad_directive")},
		},
		modFiles: "go.work",
		wantErr:  errors.New(`cannot parse "foo/go.mod": foo/go.mod:1: unknown directive: bad_directive`),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{fsys: &mockFS{FS: tt.fsys}}
			err := rg.registerModPaths(tt.modFiles)
			if got, want := errStr(err), errStr(tt.wantErr); got != want {
				t.Errorf("registerModPaths(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.modFiles, err, tt.wantErr)
			}
			if err == nil {
				if diff := cmp.Diff(tt.wantModules, rg.modules, cmp.AllowUnexported(modSpec{})); diff != "" {
					t.Errorf("registerModPaths(%q) mismatch (-want +got):\n%s", tt.modFiles, diff)
				}
			}
		})
	}
}

func TestFilterModPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		profiles    []*cover.Profile
		modules     []modSpec
		wantModules []modSpec
		wantErr     string
	}{{
		name:        "single module with coverage",
		profiles:    []*cover.Profile{{FileName: "github.com/foo/bar/pkg/file.go"}},
		modules:     []modSpec{{path: "github.com/foo/bar"}},
		wantModules: []modSpec{{path: "github.com/foo/bar"}},
	}, {
		name:     "multi-module, one has no coverage",
		profiles:    []*cover.Profile{{FileName: "github.com/foo/bar/pkg/file.go"}},
		modules:  []modSpec{{
			path: "github.com/foo/bar",
		}, {
			path: "github.com/foo/tools",
		}},
		wantModules: []modSpec{{path: "github.com/foo/bar"}},
	}, {
		name:     "nested modules, longest prefix wins",
		profiles: []*cover.Profile{
			{FileName: "github.com/foo/bar/pkg/file.go"},
			{FileName: "github.com/foo/bar/cmd/server/main.go"},
		},
		modules:  []modSpec{{
			path: "github.com/foo/bar",
		}, {
			path: "github.com/foo/bar/cmd/server",
		}},
		wantModules: []modSpec{{
			path: "github.com/foo/bar",
		}, {
			path: "github.com/foo/bar/cmd/server",
		}},
	}, {
		name:     "nested modules, inner only",
		profiles: []*cover.Profile{{FileName: "github.com/foo/bar/cmd/server/main.go"}},
		modules:  []modSpec{{
			path: "github.com/foo/bar",
		}, {
			path: "github.com/foo/bar/cmd/server",
		}},
		wantModules: []modSpec{{path: "github.com/foo/bar/cmd/server"}},
	}, {
		name:    "no profiles",
		modules: []modSpec{{path: "github.com/foo/bar"}},
		wantErr: "no coverage profiles found",
	}, {
		name:     "profiles match no module",
		profiles: []*cover.Profile{{FileName: "github.com/other/baz/pkg/file.go"}},
		modules:  []modSpec{{path: "github.com/foo/bar"}},
		wantErr:  "no module has coverage entries",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{
				modules:  tt.modules,
				profiles: tt.profiles,
			}

			err := rg.filterModPaths()

			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Errorf("filterModPaths(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Errorf("filterModPaths(%q) unexpected error: %v", tt.name, err)
			}
			if diff := cmp.Diff(tt.wantModules, rg.modules, cmp.AllowUnexported(modSpec{})); diff != "" {
				t.Errorf("modules mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestResolveRepoURL(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		modules []modSpec
		runner  runner
		want    string
	}{{
		name:    "scp: git@host:path.git",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "scp: no .git suffix",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "scp: no userinfo",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "github.com:foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "scp: vanity import path",
		modules: []modSpec{{modFile: "go.mod", path: "k8s.io/kubernetes"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:kubernetes/kubernetes.git"}}},
		want:    "https://github.com/kubernetes/kubernetes",
	}, {
		name:    "scp: local path",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "/srv/repos/foo"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "https: standard",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "https: CI token auth",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{
			stdout: "https://x-access-token:ghp_0123456789@github.com/foo/bar.git", // #nosec G101 - false positive (hardcoded creds)
		}}},
		want: "https://github.com/foo/bar",
	}, {
		name:    "https: CI standard checkout",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "https: non-standard port",
		modules: []modSpec{{modFile: "go.mod", path: "git.internal/org/repo"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "https://git.internal:8443/org/repo.git"}}},
		want:    "https://git.internal:8443/org/repo",
	}, {
		name:    "https: vanity import path",
		modules: []modSpec{{modFile: "go.mod", path: "k8s.io/kubernetes"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/kubernetes/kubernetes.git"}}},
		want:    "https://github.com/kubernetes/kubernetes",
	}, {
		name:    "http: not upgraded",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "http://github.com/foo/bar.git"}}},
		want:    "http://github.com/foo/bar",
	}, {
		name:    "ssh://: standard",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "ssh://git@github.com:foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "ssh://: with port",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "ssh://git@github.com:2222/foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "git://: standard",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "git://github.com/foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "file: local bare repo",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "file:///srv/repos/foo/bar.git"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "suffix: trailing /",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar/"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "suffix: trailing .git/",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git/"}}},
		want:    "https://github.com/foo/bar",
	}, {
		name:    "guard: multi-module",
		modules: []modSpec{{
			modFile: "go.mod", path: "github.com/foo/bar",
		}, {
			modFile: "go.mod", path: "github.com/baz/boo",
		}},
		runner: &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar.git"}}},
		want:   "",
	}, {
		name:    "guard: git config fails",
		modules: []modSpec{{modFile: "go.mod", path: "github.com/foo/bar"}},
		runner:  &mockRunner{outputs: []mockOutput{{err: errors.New("git config failed")}}},
		want:    "https://github.com/foo/bar",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{modules: tt.modules}
			rg.resolveRepoURL(t.Context(), tt.runner)
			if diff := cmp.Diff(tt.want, rg.repoURL); diff != "" {
				t.Errorf("resolveRepoURL(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestSplitModFiles(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   string
		want []string
	}{{
		name: "single entry",
		in:   "go.mod",
		want: []string{"go.mod"},
	}, {
		name: "multiple entries",
		in:   "go.mod,sub/go.mod",
		want: []string{"go.mod", "sub/go.mod"},
	}, {
		name: "whitespace after comma",
		in:   "go.mod, sub/go.mod",
		want: []string{"go.mod", "sub/go.mod"},
	}, {
		name: "whitespace before comma",
		in:   "go.mod ,sub/go.mod",
		want: []string{"go.mod", "sub/go.mod"},
	}, {
		name: "whitespace around entry",
		in:   "  go.mod  ",
		want: []string{"go.mod"},
	}, {
		name: "empty string",
		in:   "",
		want: []string{},
	}, {
		name: "only commas",
		in:   ",",
		want: []string{},
	}, {
		name: "only whitespace",
		in:   "   ",
		want: []string{},
	}, {
		name: "double comma",
		in:   "go.mod,,sub/go.mod",
		want: []string{"go.mod", "sub/go.mod"},
	}, {
		name: "leading comma",
		in:   ",go.mod",
		want: []string{"go.mod"},
	}, {
		name: "trailing comma",
		in:   "go.mod,",
		want: []string{"go.mod"},
	}, {
		name: "redundant dot segment",
		in:   "./go.mod",
		want: []string{"go.mod"},
	}, {
		name: "redundant separator",
		in:   "sub//go.mod",
		want: []string{"sub/go.mod"},
	}, {
		name: "trailing slash",
		in:   "sub/go.mod/",
		want: []string{"sub/go.mod"},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := splitModFiles(tt.in)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("splitModFiles(%q) mismatch (-want +got):\n%s", tt.in, diff)
			}
		})
	}
}
