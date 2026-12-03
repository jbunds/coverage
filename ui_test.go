package main

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestPrintCoverage(t *testing.T) {
	t.Parallel()
	cov := map[string]coverage{
		"foo":     { covered:  10, total: 100 },
		"bar/baz": { covered: 180, total: 200 },
		"boo":     { covered:  40, total:  40 },
	}
	var totalCovered, totalStatements uint64
	for _, c := range cov {
		totalCovered    += c.covered
		totalStatements += c.total
	}
	tests := []struct{
		name  string
		order sortOrder
		want  string
	}{{
		name:  "sort by shortest path",
		order: shortest,
		want:  strings.Join([]string{
			"File    Coverage",
			"————————————————",
			"boo      100.00%",
			"foo       10.00%",
			"bar/baz   90.00%",
			"————————————————",
			"Total     67.65%\n"}, "\n"),
	}, {
		name:  "sort by longest path",
		order: longest,
		want:  strings.Join([]string{
			"File    Coverage",
			"————————————————",
			"bar/baz   90.00%",
			"boo      100.00%",
			"foo       10.00%",
			"————————————————",
			"Total     67.65%\n"}, "\n"),
	}, {
		name:  "sort by lowest coverage",
		order: lowest,
		want:  strings.Join([]string{
			"File    Coverage",
			"————————————————",
			"foo       10.00%",
			"bar/baz   90.00%",
			"boo      100.00%",
			"————————————————",
			"Total     67.65%\n"}, "\n"),
	}, {
		name:  "sort by highest coverage",
		order: highest,
		want:  strings.Join([]string{
			"File    Coverage",
			"————————————————",
			"boo      100.00%",
			"bar/baz   90.00%",
			"foo       10.00%",
			"————————————————",
			"Total     67.65%\n"}, "\n"),
	}, {
		name:  "sort lexicographically",
		order: lex,
		want:  strings.Join([]string{
			"File    Coverage",
			"————————————————",
			"bar/baz   90.00%",
			"boo      100.00%",
			"foo       10.00%",
			"————————————————",
			"Total     67.65%\n"}, "\n"),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cs     := &coverageState{cov: cov}
			cs.sort = tt.order.bind(cs)
			cs.totalCovered.Store(totalCovered)
			cs.totalStatements.Store(totalStatements)
			got := new(bytes.Buffer)
			if err := cs.printCoverage(got); err != nil {
				t.Fatalf("printCoverage(%q) returned unexpected error: %v", tt.name, err)
			}
			if diff := cmp.Diff(tt.want, got.String()); diff != "" {
				t.Errorf("printCoverage(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestLaunchHTTPServer(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name    string
		runner  runner
		wantErr error
	}{{
		name:   "succeeds",
		runner: &mockRunner{outputs: []mockOutput{
			{}, // Start: coverage -s -outdir ...
			{}, // Run:   openBrowser
		}},
	}, {
		name:   "Start fails",
		runner: &mockRunner{outputs: []mockOutput{
			{err: errors.New("Start failed")}, // Start: coverage -s -outdir ...
		}},
		wantErr: errors.New("Start failed"),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := launchHTTPServer(tt.runner, "foo")
			if gotErr, wantErr := errStr(err), errStr(tt.wantErr); gotErr != wantErr {
				t.Errorf("launchHTTPServer(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, gotErr, wantErr)
			}
		})
	}
}

func TestOpenBrowser(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name    string
		runner  runner
		url     string
		wantErr error
	}{{
		name:   "succeeds",
		runner: &mockRunner{outputs: []mockOutput{{}}},
		url:    "bar",
	}, {
		name:    "fails",
		runner:  &mockRunner{outputs: []mockOutput{{err: errors.New("Run failed")}}},
		url:     "baz",
		wantErr: errors.New("Run failed"),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := openBrowser(tt.runner, tt.url)
			if gotErr, wantErr := errStr(err), errStr(tt.wantErr); gotErr != wantErr {
				t.Errorf("openBrowser(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, gotErr, wantErr)
			}
		})
	}
}

func TestGetFD(t *testing.T) {
	t.Parallel()
	tests := []struct{
		name string
		fd   any
		want int
	}{{
		name: "succeeds",
		fd:   mockFD{fd: 3},
		want: 3,
	}, {
		name: "fails",
		fd:   "not a file",
		want: -1,
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got  := getFD(tt.fd)
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("getFD(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}
