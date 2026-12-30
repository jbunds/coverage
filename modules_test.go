package main

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/tools/cover"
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

func TestFilterModPaths(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		modPaths []string
		profiles []*cover.Profile
		wantMod  []string
		wantErr  string
	}{{
		name:     "single module with coverage",
		modPaths: []string{"github.com/foo/bar"},
		profiles: []*cover.Profile{{FileName: "github.com/foo/bar/pkg/file.go"}},
		wantMod:  []string{"github.com/foo/bar"},
	}, {
		name:     "multi-module, one has no coverage",
		modPaths: []string{"github.com/foo/bar", "github.com/foo/tools"},
		profiles: []*cover.Profile{{FileName: "github.com/foo/bar/pkg/file.go"}},
		wantMod:  []string{"github.com/foo/bar"},
	}, {
		name:     "nested modules, longest prefix wins",
		modPaths: []string{"github.com/foo/bar", "github.com/foo/bar/cmd/server"},
		profiles: []*cover.Profile{
			{FileName: "github.com/foo/bar/pkg/file.go"},
			{FileName: "github.com/foo/bar/cmd/server/main.go"},
		},
		wantMod: []string{"github.com/foo/bar", "github.com/foo/bar/cmd/server"},
	}, {
		name:     "nested modules, inner only",
		modPaths: []string{"github.com/foo/bar", "github.com/foo/bar/cmd/server"},
		profiles: []*cover.Profile{{FileName: "github.com/foo/bar/cmd/server/main.go"}},
		wantMod:  []string{"github.com/foo/bar/cmd/server"},
	}, {
		name:     "no profiles",
		modPaths: []string{"github.com/foo/bar"},
		profiles: nil,
		wantErr:  "no coverage profiles found",
	}, {
		name:     "profiles match no module",
		modPaths: []string{"github.com/foo/bar"},
		profiles: []*cover.Profile{{FileName: "github.com/other/baz/pkg/file.go"}},
		wantErr:  "no module has coverage entries",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			rg := &reportGenerator{
				modPaths: tt.modPaths,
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
			if diff := cmp.Diff(tt.wantMod, rg.modPaths); diff != "" {
				t.Errorf("modPaths mismatch (-want +got):\n%s", diff)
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
		name:     "scp: git@host:path.git",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "scp: no .git suffix",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "scp: no userinfo",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "github.com:foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "scp: local path",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "/srv/repos/foo"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "https: standard",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "https: CI token auth",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{
			stdout: "https://x-access-token:ghp_0123456789@github.com/foo/bar.git", // #nosec G101 - false positive (hardcoded creds)
		}}},
		want: "https://github.com/foo/bar",
	}, {
		name:     "https: CI standard checkout",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "https: non-standard port",
		modPaths: []string{"git.internal/org/repo"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://git.internal:8443/org/repo.git"}}},
		want:     "https://git.internal:8443/org/repo",
	}, {
		name:     "http: not upgraded",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "http://github.com/foo/bar.git"}}},
		want:     "http://github.com/foo/bar",
	}, {
		name:     "ssh://: standard",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "ssh://git@github.com:foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "ssh://: with port",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "ssh://git@github.com:2222/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "git://: standard",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "git://github.com/foo/bar.git"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "suffix: trailing /",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar/"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "suffix: trailing .git/",
		modPaths: []string{"github.com/foo/bar"},
		runner:   &mockRunner{outputs: []mockOutput{{stdout: "https://github.com/foo/bar.git/"}}},
		want:     "https://github.com/foo/bar",
	}, {
		name:     "guard: multi-module",
		modPaths: []string{
			"github.com/foo/bar",
			"github.com/baz/boo",
		},
		runner: &mockRunner{outputs: []mockOutput{{stdout: "git@github.com:foo/bar.git"}}},
		want:   "",
	}, {
		name:     "guard: git config fails",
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
			rg.resolveRepoURL(t.Context(), tt.runner)
			if diff := cmp.Diff(tt.want, rg.repoURL); diff != "" {
				t.Errorf("resolveRepoURL(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}
