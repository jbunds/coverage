package main

import (
	"bytes"
	"flag"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestFlags(t *testing.T) {
	t.Parallel()
	usage := getUsage(t)
	tests := []struct{
		name    string
		args    []string
		isChild bool
		wantFV  *flagVals
		wantOut string
		err     string // zero value ("") indicates no error expected
	}{{
		name: "valid",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    lex,
		},
	}, {
		name: "default -gomod value",
		args: []string{
			"-coverprofile", "foo",
			"-outdir",       "bar",
		},
		wantFV: &flagVals{
			goModFiles:   "go.mod",
			coverProfile: "foo",
			outDir:       "bar",
			sortOrder:    lex,
		},
	}, {
		name:    "missing -gomod",
		err:     "no value specified for -coverprofile",
		wantOut: "missing -gomod usage:\n" + usage,
	}, {
		name:    "missing -coverprofile",
		args:    []string{"-gomod", "foo"},
		err:     "no value specified for -coverprofile",
		wantOut: "missing -coverprofile usage:\n" + usage,
	}, {
		name: "missing -outdir",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
		},
		err:     "no value specified for -outdir",
		wantOut: "missing -outdir usage:\n" + usage,
	}, {
		name: "-n set",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-n",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    lex,
			noBrowser:    true,
		},
	}, {
		name: "-s set",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-s",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    lex,
			httpServer:   true,
		},
	}, {
		name: "-s set and -outdir=dev-null",
		args: []string{
			"-coverprofile", "bar",
			"-outdir",       "/dev/null",
			"-s",
		},
		err:     "-s cannot be used when -outdir is not a regular directory",
		wantOut: "-s set and -outdir=dev-null usage:\n" + usage,
	}, {
		name:    "valid child process (no -coverprofile)",
		isChild: true,
		args:    []string{"-outdir", "foo"},
		wantFV:  &flagVals{
			goModFiles: "go.mod",
			outDir:     "foo",
			sortOrder:  lex,
		},
	}, {
		name: "-tags set",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-tags",         "integration,unit",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			tags:         "integration,unit",
			sortOrder:    lex,
		},
	}, {
		name:    "child process missing -outdir",
		isChild: true,
		err:     "no value specified for -outdir",
		wantOut: "child process missing -outdir usage:\n" + usage,
	}, {
		name: "-order lex",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-order",        "lex",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    lex,
		},
	}, {
		name: "-order shallowest",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-order",        "shallowest",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    shallowest,
		},
	}, {
		name: "-order deepest",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-order",        "deepest",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    deepest,
		},
	}, {
		name: "-order lowest",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-order",        "lowest",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    lowest,
		},
	}, {
		name: "-order highest",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-order",        "highest",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    highest,
		},
	}, {
		name: "-order shortest",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-order",        "shortest",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    shortest,
		},
	}, {
		name: "-order longest",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"-order",        "longest",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    longest,
		},
	}, {
		name:    "-order invalid",
		args:    []string{"-order", "invalid"},
		wantOut: strings.Join([]string{
			`invalid value "invalid" for flag -order: must be one of (lex, shallowest, deepest, lowest, highest, shortest, longest)`,
			"-order invalid usage:",
			usage,
		}, "\n"),
		err: strings.Join([]string{
			`invalid value "invalid" for flag -order: must be one of (lex, shallowest, deepest, lowest, highest, shortest, longest)`,
		}, "\n"),
	}, {
		name: "ignored args",
		args: []string{
			"-gomod",        "foo",
			"-coverprofile", "bar",
			"-outdir",       "baz",
			"bug",
			"boo",
		},
		wantFV: &flagVals{
			goModFiles:   "foo",
			coverProfile: "bar",
			outDir:       "baz",
			sortOrder:    lex,
		},
		wantOut: "ignored arguments: bug, boo\n",
	}, {
		name:    "invalid",
		args:    []string{"-invalid"},
		wantOut: strings.Join([]string{
			"flag provided but not defined: -invalid",
			"invalid usage:",
			usage,
		}, "\n"),
		err: "flag provided but not defined: -invalid",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			gotOut := new(bytes.Buffer)
			fs     := flag.NewFlagSet(tt.name, flag.ContinueOnError)
			fs.SetOutput(gotOut)
			gotFV, err := flags(fs, tt.args, tt.isChild)
			if diff := cmp.Diff(tt.wantOut, gotOut.String()); diff != "" {
				t.Errorf("flags(%q) usage message mismatch (-want +got):\n%s", tt.name, diff)
			}
			if tt.err != "" {
				if err == nil {
					t.Errorf("flags(%q) did not fail", tt.name)
				}
				if tt.err != err.Error() {
					t.Errorf("flags(%q) returned %q; expected %q\n", tt.name, err, tt.err)
				}
				return
			}
			if diff := cmp.Diff(tt.wantFV, gotFV, cmp.AllowUnexported(flagVals{})); diff != "" {
				t.Errorf("flags(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestFilterArgs(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name string
		args []string
		want []string
	}{{
		name: "no extra args",
		args: []string{"-gomod", "foo", "-coverfile", "bar", "-outdir", "baz"},
		want: []string{"-gomod", "foo", "-coverfile", "bar", "-outdir", "baz"},
	}, {
		name: "extra args",
		args: []string{"-gomod", "foo", "-coverfile", "bar", "-outdir", "baz", "--", "boo", "hoo"},
		want: []string{"boo", "hoo"},
	}, {
		name: "invalid args",
		args: []string{"foo", "bar", "--", "baz", "boo"},
		want: []string{"baz", "boo"},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := filterArgs(tt.args)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("filterArgs(%v) mismatch (-want +got):\n%s", tt.args, diff)
			}
		})
	}
}

func getUsage(t *testing.T) string {
	t.Helper()
	buf := new(bytes.Buffer)
	fs  := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.SetOutput(buf)
	if _, err := flags(fs, []string{"-invalid"}, false); err == nil {
		t.Fatal("flags() unexpectedly succeeded")
	}
	return strings.SplitN(buf.String(), "\n", 3)[2]
}
