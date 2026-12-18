package main

import (
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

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
	entries, err := f.ReadDir(-1)
	if err != nil { return nil, err }
	slices.SortFunc(entries, func(a, b fs.DirEntry) int {
		return strings.Compare(a.Name(), b.Name())
	})
	return entries, nil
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

type pkgLoader interface {
	Load(*packages.Config, ...string) ([]*packages.Package, error)
}

type stdPkgLoader struct{}

func (stdPkgLoader) Load(cfg *packages.Config, patterns ...string) ([]*packages.Package, error) {
	return packages.Load(cfg, patterns...)
}

type runner interface {
	Run   (*exec.Cmd)          error
	Start (*exec.Cmd)          error
	Output(*exec.Cmd) ([]byte, error)
}

type realRunner struct{}

func (*realRunner) Run   (cmd *exec.Cmd)          error  { return cmd.Run()    }
func (*realRunner) Start (cmd *exec.Cmd)          error  { return cmd.Start()  }
func (*realRunner) Output(cmd *exec.Cmd) ([]byte, error) { return cmd.Output() }

// fsHandle covers unconfined filesystem operations:
// source-tree reads and pre-root output-directory setup.
type fsHandle interface {
	MkdirAll(string, fs.FileMode)                  error
	ReadFile(string)              ([]byte,         error)
	OpenRoot(string)              (rootHandle,     error)
	Open    (string)              (fs.File,        error)
	Stat    (string)              (fs.FileInfo,    error)
}

// localFS provides a concrete implementation of fsHandle by wrapping
// the standard "os" package.
type localFS struct{}

func (lfs *localFS) MkdirAll(path string, perm fs.FileMode) error {
	return os.MkdirAll(path, perm)
}

func (lfs *localFS) ReadFile(name string) ([]byte, error) {
	return os.ReadFile(filepath.Clean(name))
}

func (lfs *localFS) OpenRoot(name string) (rootHandle, error) {
	root, err := os.OpenRoot(name)
	if err != nil { return nil, err }
	return &rootedFS{root}, nil
}

func (lfs *localFS) Open(name string) (fs.File, error) {
	return os.Open(filepath.Clean(name))
}

func (lfs *localFS) Stat(name string) (fs.FileInfo, error) {
	return os.Stat(filepath.Clean(name))
}
