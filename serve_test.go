package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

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
			err := launchHTTPServer(t.Context(), tt.runner, "foo")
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
			if !slices.Contains(cmd.Args, "-outdir=foo") {
				t.Error("cmd.Args missing -outdir=foo")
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

	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil { t.Fatal(err) }

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan struct{})
	go func() {
		if err := serveFiles(ctx, ln, dir, io.Discard); err != nil {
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

func TestServeFilesFails(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		dir           string
		closeListener bool
		wantErr       error
	}{{
		name:    "bad dir",
		dir:     "/bad_dir",
		wantErr: os.ErrNotExist,
	}, {
		name:          "closed listener",
		closeListener: true,
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var lc net.ListenConfig
			ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
			if err != nil { t.Fatal(err) }
			dir := tt.dir
			if tt.closeListener {
				_ = ln.Close()
				dir = t.TempDir()
			}
			err = serveFiles(t.Context(), ln, dir, io.Discard)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("serveFiles(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, err, tt.wantErr)
				}
			} else if err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestInheritedListener(t *testing.T) {
	tests := []struct {
		name   string
		envVal string
		want   bool // true = non-nil listener returned
	}{{
		name:   "env var unset",
		envVal: "",
	}, {
		name:   "invalid fd string",
		envVal: "abc",
	}, {
		name:   "fd not 3",
		envVal: "4",
	}, {
		name:   "fd 3 not a socket",
		envVal: "3",
	}}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// t.Setenv mutates process-global state and will panic if combined with t.Parallel
			t.Setenv(envCovListenFD, tt.envVal)
			ln := inheritedListener()
			if got := ln != nil; got != tt.want {
				t.Errorf("inheritedListener(%q) = %v, want non-nil = %v", tt.name, ln, tt.want)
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
			err := openBrowser(t.Context(), tt.runner, tt.url)
			if gotErr, wantErr := errStr(err), errStr(tt.wantErr); gotErr != wantErr {
				t.Errorf("openBrowser(%q) returned unexpected error:\ngot:  %v\nwant: %v", tt.name, gotErr, wantErr)
			}
		})
	}
}
