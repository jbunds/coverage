package main

import (
	"errors"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestParseBaseline(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		content string
		want    map[string]coverage
		wantErr bool
	}{{
		name:    "single file, partial coverage",
		content: strings.Join([]string{
			"mode: set",
			"foo.go:1.1,2.2 1 5",
			"foo.go:3.1,4.2 2 0"}, "\n"),
		want: map[string]coverage{
			"foo.go": {total: 3, covered: 1},
		},
	}, {
		name:    "multiple files",
		content: strings.Join([]string{
			"mode: set",
			"foo.go:1.1,2.2 1 5",
			"bar.go:1.1,2.2 3 2",
			"bar.go:3.1,4.2 1 0"}, "\n"),
		want: map[string]coverage{
			"foo.go": {total: 1, covered: 1},
			"bar.go": {total: 4, covered: 3},
		},
	}, {
		name:    "empty file",
		content: "",
		want:    map[string]coverage{},
	}, {
		name:    "invalid content",
		content: "not a valid profile\n",
		wantErr: true,
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			path := filepath.Join(t.TempDir(), "baseline.out")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := parseBaseline(path)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error, got nil")
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if diff := cmp.Diff(tt.want, got, cmp.AllowUnexported(coverage{})); diff != "" {
				t.Errorf("parseBaseline(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestParseBaseline_NonExistent(t *testing.T) {
	t.Parallel()
	_, err := parseBaseline(filepath.Join(t.TempDir(), "missing.out"))
	if err == nil {
		t.Fatal("expected error for non-existent file")
	}
}

func TestLoadBaseline(t *testing.T) {
	tests := []struct {
		name    string
		envVal  string
		setup   func(t *testing.T, dir string)
		want    map[string]coverage
		wantErr error
	}{{
		name:    "env var unset",
		envVal:  "",
		want:    nil,
		wantErr: errNoBaseline{},
	}, {
		name:    "file does not exist",
		envVal:  "missing.out",
		want:    nil,
		wantErr: errNoBaseline{},
	}, {
		name:   "valid baseline file",
		envVal: "baseline.out",
		setup:  func(t *testing.T, dir string) {
			t.Helper()
			content := strings.Join([]string{
				"mode: set",
				"foo.go:1.1,2.2 2 7",
				"foo.go:3.1,4.2 1 0"}, "\n")
			if err := os.WriteFile(filepath.Join(dir, "baseline.out"), []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		},
		want: map[string]coverage{"foo.go": {total: 3, covered: 2}},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			if tt.setup != nil {
				tt.setup(t, dir)
			}
			// t.Setenv mutates process-global state and will panic if combined with t.Parallel
			t.Setenv(envCovBaseline, tt.envVal)
			if tt.envVal != "" {
				t.Setenv(envCovBaseline, filepath.Join(dir, tt.envVal))
			}

			got, err := loadBaseline()
			if !errors.Is(err, tt.wantErr) {
				t.Errorf("loadBaseline(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, err, tt.wantErr)
			}
			if tt.wantErr != nil {
				return
			}
			if diff := cmp.Diff(tt.want, got, cmp.AllowUnexported(coverage{})); diff != "" {
				t.Errorf("loadBaseline(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestErrNoBaseline_Is(t *testing.T) {
	t.Parallel()
	if !(errNoBaseline{}).Is(errNoBaseline{}) {
		t.Error("Is: expected true for matching type")
	}
	if (errNoBaseline{}).Is(errors.New("other")) {
		t.Error("Is: expected false for non-matching type")
	}
	if got, want := (errNoBaseline{}).Error(), "no baseline exists"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func TestToUint64(t *testing.T) {
	t.Parallel()
	tests := []struct {
		n    int
		want uint64
	}{
		{n:           0, want: 0},
		{n:           1, want: 1},
		{n:          -1, want: 0},
		{n: math.MinInt, want: 0},
	}
	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.n), func(t *testing.T) {
			t.Parallel()
			if got := toUint64(tt.n); got != tt.want {
				t.Errorf("toUint64(%d) = %d, want %d", tt.n, got, tt.want)
			}
		})
	}
}
