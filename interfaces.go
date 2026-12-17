package main

import (
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"

	"golang.org/x/tools/go/packages"
)

// wrappers to facilitate test injection

// rootedFS wraps *os.Root to satisfy rootHandle: it adds ReadDir (absent from
// *os.Root) and shadows Open and Create to return interface types (fs.File,
// io.WriteCloser, respectively) rather than the concrete *os.File type.
type rootedFS struct {
	*os.Root
}

func (r *rootedFS) Open   (name string) (fs.File,        error) { return r.Root.Open  (name) }
func (r *rootedFS) Create (name string) (io.WriteCloser, error) { return r.Root.Create(name) }
func (r *rootedFS) ReadDir(name string) ([]fs.DirEntry,  error) {
	f, err := r.Root.Open(name)
	if err != nil { return nil, err }
	defer f.Close()
	return f.ReadDir(-1)
}

// rootHandle is the subset of *os.Root methods the SUT calls.
type rootHandle interface {
	io.Closer

	Name()                                                string
	Open     (name string)                                (fs.File,        error)
	Create   (name string)                                (io.WriteCloser, error)
	MkdirAll (name string, perm fs.FileMode)                               error
	ReadDir  (name string)                                ([]fs.DirEntry,  error)
	ReadFile (name string)                                ([]byte,         error)
	WriteFile(name string, data []byte, perm fs.FileMode)                  error
	Stat     (name string)                                (fs.FileInfo,    error)
}

type pkgLoader func(cfg *packages.Config, patterns ...string) ([]*packages.Package, error)

type runner interface {
	Run   (*exec.Cmd)          error
	Start (*exec.Cmd)          error
	Output(*exec.Cmd) ([]byte, error)
}

type realRunner struct{}

func (*realRunner) Run   (cmd *exec.Cmd)          error  { return cmd.Run()    }
func (*realRunner) Start (cmd *exec.Cmd)          error  { return cmd.Start()  }
func (*realRunner) Output(cmd *exec.Cmd) ([]byte, error) { return cmd.Output() }

// writeFS defines an interface that extends fs.FS with writing capabilities.
// This abstraction is necessary to allow for mocking the file system within
// unit tests, as the standard "os" package cannot be directly mocked.
type writeFS interface {
	fs.FS
	Create   (string)                      (io.WriteCloser, error)
	MkdirAll (string,         fs.FileMode)                  error
	ReadDir  (string)                      ([]fs.DirEntry,  error)
	ReadFile (string)                      ([]byte,         error)
	WriteFile(string, []byte, fs.FileMode)                  error
	OpenRoot (string)                      (rootHandle,     error)
	Open     (string)                      (fs.File,        error)
	Stat     (string)                      (fs.FileInfo,    error)
}

// localFS provides a concrete implementation of the writeFS
// interface by wrapping the standard "os" package. This allows
// the SUT to perform actual system operations while remaining
// easily testable via alternative implementations.
type localFS struct{}

func (lfs *localFS) OpenRoot(name string) (rootHandle, error) {
	root, err := os.OpenRoot(name)
	if err != nil { return nil, err }
	return &rootedFS{root}, nil
}

func (lfs *localFS) Open(name string) (fs.File, error) {
	return os.Open(filepath.Clean(name))
}

func (lfs *localFS) Create(name string) (io.WriteCloser, error) {
	return os.Create(filepath.Clean(name))
}

func (lfs *localFS) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (lfs *localFS) ReadDir(name string) ([]fs.DirEntry, error) {
	return os.ReadDir(name)
}

func (lfs *localFS) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(name))
}

func (lfs *localFS) WriteFile(name string, data []byte, perm fs.FileMode) error {
	return os.WriteFile(name, data, perm)
}

func (lfs *localFS) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(filepath.Clean(name))
}
