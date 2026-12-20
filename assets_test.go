package main

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/google/go-cmp/cmp"
)

func TestWriteStaticFiles(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name           string
		embeddedFiles  fs.FS
		staticFiles    []string
		writeFileFails bool
		wantErr        error
		wantFiles      map[string]string
	}{{
		name:          "succeeds",
		embeddedFiles: fstest.MapFS{
			"foo": &fstest.MapFile{Data: []byte("bar")},
			"baz": &fstest.MapFile{Data: []byte("boo")},
		},
		staticFiles:   []string{"foo", "baz"},
		wantFiles:     map[string]string{
			"foo": "bar",
			"baz": "boo",
		},
	}, {
		name:          "ReadFile fails",
		embeddedFiles: fstest.MapFS{},
		staticFiles:   []string{"foo"},
		wantErr:       errors.New(`cannot read "foo": open foo: file does not exist`),
	}, {
		name:           "WriteFile fails",
		embeddedFiles:  fstest.MapFS{"foo": &fstest.MapFile{Data: []byte("bar")}},
		staticFiles:    []string{"foo"},
		writeFileFails: true,
		wantErr:        errors.New(`cannot write "foo": WriteFile failed`),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mfs := &mockFS{
				files:          make(map[string][]byte),
				writeFileFails: tt.writeFileFails,
			}
			rg := &reportGenerator{
				fsys:          mfs,
				outRoot:       mfs,
				embeddedFiles: tt.embeddedFiles,
				staticFiles:   tt.staticFiles,
			}
			err := rg.writeStaticFiles()
			if got, want := errStr(err), errStr(tt.wantErr); got != want {
				t.Errorf("writeStaticFiles(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, got, want)
			}
			if tt.wantErr != nil { return }
			got := make(map[string]string, len(mfs.files))
			for name, data := range mfs.files {
				got[name] = string(data)
			}
			if diff := cmp.Diff(tt.wantFiles, got); diff != "" {
				t.Errorf("writeStaticFiles(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}
