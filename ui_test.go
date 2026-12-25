package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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

func TestPrintMarkdownSummary_NoBaseline(t *testing.T) {
	t.Parallel()
	cov := map[string]coverage{
		"foo":     {covered:  10, total: 100},
		"bar/baz": {covered: 180, total: 200},
	}
	var totalCovered, totalStatements uint64
	for _, c := range cov {
		totalCovered    += c.covered
		totalStatements += c.total
	}
	cs     := &coverageState{cov: cov}
	cs.sort = lex.bind(cs)
	cs.totalCovered.Store(totalCovered)
	cs.totalStatements.Store(totalStatements)

	got := new(bytes.Buffer)
	if err := cs.printMarkdownSummary(got, nil); err != nil {
		t.Fatalf("printMarkdownSummary() unexpected error: %v", err)
	}
	want := strings.Join([]string{
		"| File | Coverage |",
		"| :--- | :------- |",
		"| `bar/baz` | 90.00% |",
		"| `foo` | 10.00% |",
		"| **Total** | **63.33%** |\n"}, "\n")
	if diff := cmp.Diff(want, got.String()); diff != "" {
		t.Errorf("printMarkdownSummary() mismatch (-want +got):\n%s", diff)
	}
}

func TestPrintMarkdownSummary_WithBaseline(t *testing.T) {
	t.Parallel()
	cov := map[string]coverage{
		"foo":     {covered:  10, total: 100},
		"bar/baz": {covered: 180, total: 200},
		"new":     {covered:  50, total:  50},
	}
	baseline := map[string]coverage{
		"foo":     {covered:   5, total: 100},
		"bar/baz": {covered: 180, total: 200}, // unchanged
	}
	var totalCovered, totalStatements uint64
	for _, c := range cov {
		totalCovered    += c.covered
		totalStatements += c.total
	}
	cs     := &coverageState{cov: cov}
	cs.sort = lex.bind(cs)
	cs.totalCovered.Store(totalCovered)
	cs.totalStatements.Store(totalStatements)

	got := new(bytes.Buffer)
	if err := cs.printMarkdownSummary(got, baseline); err != nil {
		t.Fatalf("printMarkdownSummary() unexpected error: %v", err)
	}
	want := strings.Join([]string{
		"| File | Prior | Now | Δ |",
		"| :--- | :---- | :-- | :-- |",
		"| `foo` | 5.00% | 10.00% | "              + iconIncreased + " 5.00% |",
		"| `new` | - | 100.00% | "                 + iconNew       + " |",
		"| **Total** | **61.67%** | **68.57%** | " + iconIncreased + " **6.90%** |",
		"",
		"<details><summary>1 file(s) unchanged</summary>",
		"",
		"| File | Coverage |",
		"| :--- | :------- |",
		"| `bar/baz` | 90.00% |",
		"",
		"</details>\n"}, "\n")
	if diff := cmp.Diff(want, got.String()); diff != "" {
		t.Errorf("printMarkdownSummary() mismatch (-want +got):\n%s", diff)
	}
}

func TestPrintMarkdownSummary_DeltaHeader(t *testing.T) {
	// t.Setenv mutates process-global state and will panic if combined with t.Parallel
	t.Setenv(envCovBaselineBranch, "main")
	t.Setenv(envCovBaselineSHASum, "abcdef1234567")

	cov := map[string]coverage{"foo": {covered: 10, total: 100}}
	cs  := &coverageState{cov: cov}
	cs.sort = lex.bind(cs)
	cs.totalCovered.Store(10)
	cs.totalStatements.Store(100)

	baseline := cov // identical to current coverage: all files unchanged, delta == 0

	got := new(bytes.Buffer)
	if err := cs.printMarkdownSummary(got, baseline); err != nil {
		t.Fatalf("printMarkdownSummary() unexpected error: %v", err)
	}
	want := strings.Join([]string{
		"Coverage delta vs. prior successful run on `main` (`abcdef1`)",
		"",
		"| File | Prior | Now | Δ |",
		"| :--- | :---- | :-- | :-- |",
		"| **Total** | **10.00%** | **10.00%** | " + iconUnchanged + " **0.00%** |",
		"",
		"<details><summary>1 file(s) unchanged</summary>",
		"",
		"| File | Coverage |",
		"| :--- | :------- |",
		"| `foo` | 10.00% |",
		"",
		"</details>\n"}, "\n")
	if diff := cmp.Diff(want, got.String()); diff != "" {
		t.Errorf("printMarkdownSummary() mismatch (-want +got):\n%s", diff)
	}
}

func TestWriteSimpleTable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		summary coverageSummary
		want    string
	}{{
		name: "single row",
		summary: coverageSummary{
			rows:  []coverageRow{{path: "foo", percent: 50.0}},
			total: 50.0,
		},
		want: strings.Join([]string{
			"| File | Coverage |",
			"| :--- | :------- |",
			"| `foo` | 50.00% |",
			"| **Total** | **50.00%** |\n"}, "\n"),
	}, {
		name: "empty",
		summary: coverageSummary{
			rows:  []coverageRow{},
			total: 0,
		},
		want: strings.Join([]string{
			"| File | Coverage |",
			"| :--- | :------- |",
			"| **Total** | **0.00%** |\n"}, "\n"),
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			buf := new(bytes.Buffer)
			ew  := newErrorWriter(buf)
			cs  := &coverageState{}
			if err := cs.writeSimpleTable(ew, tt.summary); err != nil {
				t.Fatalf("writeSimpleTable(%q) unexpected error: %v", tt.name, err)
			}
			if diff := cmp.Diff(tt.want, buf.String()); diff != "" {
				t.Errorf("writeSimpleTable(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestWriteDeltaTable(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		summary       coverageSummary
		baseline      map[string]coverage
		want          string
		wantUnchanged int
	}{{
		name: "all changed",
		summary: coverageSummary{
			rows: []coverageRow{
				{path: "a", percent: 80.0},
				{path: "b", percent: 20.0},
			},
		},
		baseline: map[string]coverage{
			"a": {covered: 40, total: 100},
			"b": {covered: 30, total: 100},
		},
		want: strings.Join([]string{
			"| File | Prior | Now | Δ |",
			"| :--- | :---- | :-- | :-- |",
			"| `a` | 40.00% | 80.00% | " + iconIncreased + " 40.00% |",
			"| `b` | 30.00% | 20.00% | " + iconDecreased + " -10.00% |\n"}, "\n"),
		wantUnchanged: 0,
	}, {
		name: "new file",
		summary: coverageSummary{
			rows: []coverageRow{
				{path: "a", percent: 50.0},
				{path: "new", percent: 100.0},
			},
		},
		baseline: map[string]coverage{
			"a": {covered: 25, total: 100},
		},
		want: strings.Join([]string{
			"| File | Prior | Now | Δ |",
			"| :--- | :---- | :-- | :-- |",
			"| `a` | 25.00% | 50.00% | " + iconIncreased + " 25.00% |",
			"| `new` | - | 100.00% | "   + iconNew       + " |\n"}, "\n"),
		wantUnchanged: 0,
	}, {
		name: "unchanged file skipped",
		summary: coverageSummary{
			rows: []coverageRow{
				{path: "a", percent: 50.0},
				{path: "b", percent: 75.0},
			},
		},
		baseline: map[string]coverage{
			"a": {covered: 50, total: 100},
			"b": {covered: 75, total: 100},
		},
		want: strings.Join([]string{
			"| File | Prior | Now | Δ |",
			"| :--- | :---- | :-- | :-- |\n"}, "\n"),
		wantUnchanged: 2,
	}, {
		name: "deleted files",
		summary: coverageSummary{
			rows: []coverageRow{
				{path: "intact one", percent: 10.0},
				{path: "intact two", percent: 30.0},
			},
		},
		baseline: map[string]coverage{
			"intact one":  {covered: 10, total: 100},
			"deleted one": {covered: 20, total: 100},
			"intact two":  {covered: 30, total: 100},
			"deleted two": {covered: 40, total: 100},
		},
		want: strings.Join([]string{
			"| File | Prior | Now | Δ |",
			"| :--- | :---- | :-- | :-- |",
			"| `deleted one` | 20.00% | - | " + iconDeleted + " -20.00% |",
			"| `deleted two` | 40.00% | - | " + iconDeleted + " -40.00% |\n"}, "\n"),
			wantUnchanged: 2,
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			buf := new(bytes.Buffer)
			ew  := newErrorWriter(buf)
			cs  := &coverageState{}
			got := cs.writeDeltaTable(ew, tt.summary, tt.baseline)
			if got != tt.wantUnchanged {
				t.Errorf("unchanged = %d, want %d", got, tt.wantUnchanged)
			}
			if diff := cmp.Diff(tt.want, buf.String()); diff != "" {
				t.Errorf("writeDeltaTable(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestWriteTotalRow(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		summary  coverageSummary
		baseline map[string]coverage
		want     string
	}{{
		name:    "increased",
		summary: coverageSummary{
			rows:  []coverageRow{{path: "a", percent: 80.0}},
			total: 80.0,
		},
		baseline: map[string]coverage{"a": {covered: 40, total: 100}},
		want:     "| **Total** | **40.00%** | **80.00%** | " + iconIncreased + " **40.00%** |\n",
	}, {
		name:    "decreased",
		summary: coverageSummary{
			rows:  []coverageRow{{path: "a", percent: 30.0}},
			total: 30.0,
		},
		baseline: map[string]coverage{"a": {covered: 60, total: 100}},
		want:     "| **Total** | **60.00%** | **30.00%** | " + iconDecreased + " **-30.00%** |\n",
	}, {
		name:    "unchanged",
		summary: coverageSummary{
			rows:  []coverageRow{{path: "a", percent: 50.0}},
			total: 50.0,
		},
		baseline: map[string]coverage{"a": {covered: 50, total: 100}},
		want:     "| **Total** | **50.00%** | **50.00%** | " + iconUnchanged + " **0.00%** |\n",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			buf := new(bytes.Buffer)
			ew  := newErrorWriter(buf)
			cs  := &coverageState{}
			cs.writeTotalRow(ew, tt.summary, tt.baseline)
			if diff := cmp.Diff(tt.want, buf.String()); diff != "" {
				t.Errorf("writeTotalRow(%q) mismatch (-want +got):\n%s", tt.name, diff)
			}
		})
	}
}

func TestWriteUnchangedDetails(t *testing.T) {
	t.Parallel()
	summary := coverageSummary{
		rows: []coverageRow{
			{path: "a", percent: 50.0},
			{path: "b", percent: 75.0},
			{path: "c", percent: 10.0}, // changed
		},
	}
	baseline := map[string]coverage{
		"a": {covered: 50, total: 100},
		"b": {covered: 75, total: 100},
		"c": {covered: 90, total: 100},
	}
	buf  := new(bytes.Buffer)
	ew   := newErrorWriter(buf)
	cs   := &coverageState{}
	want := strings.Join([]string{
		"\n<details><summary>2 file(s) unchanged</summary>",
		"",
		"| File | Coverage |",
		"| :--- | :------- |",
		"| `a` | 50.00% |",
		"| `b` | 75.00% |",
		"",
		"</details>\n"}, "\n")
	cs.writeUnchangedDetails(ew, summary, baseline, 2)
	if diff := cmp.Diff(want, buf.String()); diff != "" {
		t.Errorf("writeUnchangedDetails() mismatch (-want +got):\n%s", diff)
	}
}

func TestSummary(t *testing.T) {
	t.Parallel()
	cov := map[string]coverage{
		"foo":     {covered:  10, total: 100},
		"bar/baz": {covered: 180, total: 200},
		"boo":     {covered:  40, total:  40},
	}
	tests := []struct {
		name  string
		order sortOrder
		want  coverageSummary
	}{{
		name:  "lex",
		order: lex,
		want: coverageSummary{
			rows: []coverageRow{
				{path: "bar/baz", percent:  90.0},
				{path: "boo",     percent: 100.0},
				{path: "foo",     percent:  10.0},
			},
			total: 230.0 / 340.0 * 100,
		},
	}, {
		name:  "lowest",
		order: lowest,
		want: coverageSummary{
			rows: []coverageRow{
				{path: "foo",     percent:  10.0},
				{path: "bar/baz", percent:  90.0},
				{path: "boo",     percent: 100.0},
			},
			total: 230.0 / 340.0 * 100,
		},
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			cs     := &coverageState{cov: cov}
			cs.sort = tt.order.bind(cs)
			cs.totalCovered.Store(230)
			cs.totalStatements.Store(340)
			got := cs.summary()
			if diff := cmp.Diff(tt.want, got,
				cmp.AllowUnexported(coverageRow{}, coverageSummary{}),
				cmp.Comparer(func(a, b float64) bool { return math.Abs(a - b) < 1e-9 }),
			); diff != "" {
				t.Errorf("summary(%q) mismatch (-want +got):\n%s", tt.name, diff)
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
			if tt.wantErr != nil { return }

			mr, ok := tt.runner.(*mockRunner)
			if !ok { t.Fatal("runner is not a *mockRunner") }
			cmd := mr.cmd
			if cmd == nil { t.Fatal("Start was not called") }

			if len(cmd.ExtraFiles) != 1 {
				t.Errorf("cmd.ExtraFiles has %d entries, want 1", len(cmd.ExtraFiles))
			}
			if !slices.Contains(cmd.Env, "_COVERAGE_LISTEN_FD=3") {
				t.Error("cmd.Env missing _COVERAGE_LISTEN_FD=3")
			}
			if !slices.Contains(cmd.Args, "-outdir") {
				t.Error("cmd.Args missing -outdir")
			}
			if !slices.Contains(cmd.Args, "foo") {
				t.Error("cmd.Args missing outDir value")
			}
		})
	}
}

func TestServeFiles(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.txt"), []byte("howdy, partner"), 0o600); err != nil {
		t.Fatal(err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	done := make(chan struct{})
	go func() {
		if err := serveFiles(ctx, ln, dir); err != nil {
			t.Errorf("serveFiles returned an unexpected error: %v", err)
		}
		close(done)
	}()

	client   := &http.Client{Timeout: 5 * time.Second}
	req, err := http.NewRequestWithContext(t.Context(),
		http.MethodGet, "http://" + ln.Addr().String() + "/hello.txt", nil)
	if err != nil { t.Fatal(err) }
	resp, err := client.Do(req)
	if err != nil { t.Fatal(err) }
	defer resp.Body.Close() // nolint: errcheck

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading body: %v", err)
	}
	if resp.StatusCode != http.StatusOK || string(body) != "howdy, partner" {
		t.Fatalf("got %d %q, want 200 \"howdy, partner\"", resp.StatusCode, body)
	}

	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("serveFiles did not return after ctx cancel")
	}
}

func TestServeFiles_BadDir(t *testing.T) {
	t.Parallel()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }
	err = serveFiles(t.Context(), ln, "/baddir")
	if err == nil {
		t.Fatal("expected error")
	}
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected error: %v", err)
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
