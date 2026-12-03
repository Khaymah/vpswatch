package inventory

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
)

type FS interface {
	ReadFile(name string) ([]byte, error)
	ReadDir(name string) ([]fs.DirEntry, error)
	Stat(name string) (fs.FileInfo, error)
}

type DirFS string

func (d DirFS) path(name string) string { return filepath.Join(string(d), name) }

func (d DirFS) ReadFile(name string) ([]byte, error) { return os.ReadFile(d.path(name)) }

func (d DirFS) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(d.path(name)) }

func (d DirFS) Stat(name string) (fs.FileInfo, error) { return os.Stat(d.path(name)) }

type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type ExecRunner struct{}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	out, err := exec.CommandContext(ctx, name, args...).Output()
	if err != nil {
		return out, fmt.Errorf("inventory: %s: %w", name, err)
	}
	return out, nil
}
