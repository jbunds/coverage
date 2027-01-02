package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
)

// maybeOpenBrowser opens the generated index.html file in the
// default browser when stdin is a TTY and -n is not set.
func (rg *reportGenerator) maybeOpenBrowser(ctx context.Context, fv *flagVals, runner runner) error {
	if fv.noBrowser      ||
	   !rg.write         ||
	   !isTerm(os.Stdin) {
		return nil
	}

	if fv.httpServer {
		return launchHTTPServer(ctx, runner, rg.outRoot.Name())
	}

	absPath, err := filepath.Abs(filepath.Join(rg.outRoot.Name(), "index.html"))
	if err != nil { return err }

	if runtime.GOOS == "linux" {
		absPath = "file://" + absPath // Linux requires explicit file:// scheme prefix
	}

	return openBrowser(ctx, runner, absPath)
}

// launchHTTPServer launches an HTTP server when -s is set and -n is not set.
func launchHTTPServer(ctx context.Context, runner runner, outDir string) error {
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil { return fmt.Errorf("cannot allocate ephemeral port: %w", err) }

	// net.Listen("tcp", ...) returns a *net.TCPListener by contract; see pkg.go.dev/net#ListenTCP
	// (*TCPListener).Addr()  returns a *net.TCPAddr     by contract; see pkg.go.dev/net#TCPListener.Addr
	url := fmt.Sprintf("http://localhost:%d", ln.Addr().(*net.TCPAddr).Port) // nolint: forcetypeassert

	f, err := ln.(*net.TCPListener).File()                                   // nolint: forcetypeassert
	if err != nil { return fmt.Errorf("cannot get listener fd: %w", err) }
	defer f.Close()
	_ = ln.Close() // close parent's copy; child holds its own dup

	exe, err := os.Executable()
	if err != nil { return err }

	// #nosec G204 G702 - exe is os.Executable() (abspath); outDir is confined to outRoot
	cmd            := exec.Command(exe, "-outdir=" + outDir) // nolint: noctx // child is detached; parent ctx must not kill it
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}     // new session: child survives parent exit without SIGHUP
	cmd.ExtraFiles  = []*os.File{f}
	cmd.Env         = append(os.Environ(), envCovListenFD + "=3")
	cmd.Stdin       = nil
	cmd.Stdout      = nil
	cmd.Stderr      = nil

	if err := runner.Start(cmd); err != nil { return err }

	if isTerm(os.Stderr) {
		fmt.Fprintf(os.Stderr, "HTTP server listening on %s (PID: %d)\n", url, cmd.Process.Pid)
	}

	return openBrowser(ctx, runner, url)
}

// serveFiles serves the generated HTML files until the context is canceled.
func serveFiles(ctx context.Context, ln net.Listener, dir string, warn io.Writer) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		_ = ln.Close()
		return fmt.Errorf("cannot open root %q: %w", dir, err)
	}
	defer func() { _ = root.Close() }()

	srv := &http.Server{
		Handler:           http.FileServerFS(root.FS()),
		ReadHeaderTimeout: 10 * time.Second, // satisfy GOSEC G112
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      10 * time.Second,
		IdleTimeout:       10 * time.Second,
	}

	serveErr := make(chan error, 1) // cap 1: goroutine never blocks
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			fmt.Fprintf(warn, "server error: %v\n", err)
			serveErr <- err
		}
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3 * time.Second)
		defer cancel()
		if err := srv.Shutdown(shutdownCtx); err != nil {
			fmt.Fprintf(warn, "shutdown error: %v\n", err)
		}
		return nil
	case err := <-serveErr:
		_ = ln.Close()
		return err
	}
}

// inheritedListener checks if file descriptor 3 is an open socket
// passed by a parent process, and assumes that fd 3 is exclusively
// used for the child HTTP server's listening socket.
func inheritedListener() net.Listener {
	if os.Getenv(envCovListenFD) != "3" { return nil }

	// probe fd to confirm it's a socket before net.FileListener registers it with the runtime poller
	if _, err := syscall.GetsockoptInt(3, syscall.SOL_SOCKET, syscall.SO_TYPE); err != nil { return nil }

	f := os.NewFile(uintptr(3), "listener")
	defer f.Close()

	ln, err := net.FileListener(f)
	if err != nil { return nil }

	return ln
}

// openBrowser opens the default browser with the specified URL.
func openBrowser(ctx context.Context, runner runner, url string) error {
	var cmd *exec.Cmd

	switch os := runtime.GOOS; os {
	case "darwin":  cmd = exec.CommandContext(ctx, "open",         url) // #nosec G204 G702 - no shell (no injection); url confined to outRoot (no path escape)
	case "windows": cmd = exec.CommandContext(ctx, "explorer.exe", url) // #nosec G204 G702 - no shell (no injection); url confined to outRoot (no path escape)
	case "linux":   cmd = exec.CommandContext(ctx, "xdg-open",     url) // #nosec G204 G702 - no shell (no injection); url confined to outRoot (no path escape)
	default: return fmt.Errorf("unrecognized OS: %s", os)
	}

	return runner.Run(cmd)
}
