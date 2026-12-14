package collect

import (
	"io/fs"
	"os"
	"path/filepath"
)

type Source interface {
	ReadFile(name string) ([]byte, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Readlink(name string) (string, error)
}

type DirSource struct {
	Root string
}

func NewDirSource(root string) DirSource { return DirSource{Root: root} }

func (s DirSource) path(name string) string { return filepath.Join(s.Root, name) }

func (s DirSource) ReadFile(name string) ([]byte, error) { return os.ReadFile(s.path(name)) }

func (s DirSource) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(s.path(name)) }

func (s DirSource) Readlink(name string) (string, error) { return os.Readlink(s.path(name)) }
