package files

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type FS interface {
	ReadFile(name string) ([]byte, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Readlink(name string) (string, error)
	Stat(name string) (fs.FileInfo, error)
	Open(name string) (io.ReadSeekCloser, error)
	OpenDir(name string) (DirReader, error)
	RealPath(name string) (string, error)
}

type DirReader interface {
	ReadDir(n int) ([]fs.DirEntry, error)
	Close() error
}

type DirFS string

func (d DirFS) path(name string) string { return filepath.Join(string(d), name) }

func (d DirFS) ReadFile(name string) ([]byte, error) { return os.ReadFile(d.path(name)) }

func (d DirFS) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(d.path(name)) }

func (d DirFS) Readlink(name string) (string, error) { return os.Readlink(d.path(name)) }

func (d DirFS) Stat(name string) (fs.FileInfo, error) { return os.Stat(d.path(name)) }

func (d DirFS) Open(name string) (io.ReadSeekCloser, error) { return os.Open(d.path(name)) }

func (d DirFS) OpenDir(name string) (DirReader, error) { return os.Open(d.path(name)) }

func (d DirFS) RealPath(name string) (string, error) {
	real, err := filepath.EvalSymlinks(d.path(name))
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(filepath.Clean(string(d)), real)
	if err != nil || rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fs.ErrNotExist
	}
	return "/" + strings.TrimPrefix(filepath.ToSlash(rel), "."), nil
}
