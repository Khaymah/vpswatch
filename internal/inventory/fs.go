package inventory

import (
	"context"
	"fmt"
	"io"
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

const maxFileBytes = 4 << 20

func (d DirFS) ReadFile(name string) ([]byte, error) {
	f, err := openRead(d.path(name))
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() {
		return nil, fmt.Errorf("inventory: %s is not a regular file", name)
	}
	b, err := io.ReadAll(io.LimitReader(f, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxFileBytes {
		return nil, fmt.Errorf("inventory: %s is larger than %d bytes", name, maxFileBytes)
	}
	return b, nil
}

func (d DirFS) ReadDir(name string) ([]fs.DirEntry, error) { return os.ReadDir(d.path(name)) }

func (d DirFS) Stat(name string) (fs.FileInfo, error) { return os.Stat(d.path(name)) }

type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

type ExecRunner struct{}

const maxCommandOutput = 16 << 20

var commandEnv = []string{"PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C", "LANG=C"}

func (ExecRunner) Run(ctx context.Context, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = commandEnv
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("inventory: %s: %w", name, err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("inventory: %s: %w", name, err)
	}
	out, readErr := io.ReadAll(io.LimitReader(pipe, maxCommandOutput+1))
	if len(out) > maxCommandOutput {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return nil, fmt.Errorf("inventory: %s printed more than %d bytes", name, maxCommandOutput)
	}
	if err := cmd.Wait(); err != nil {
		return out, fmt.Errorf("inventory: %s: %w", name, err)
	}
	if readErr != nil {
		return out, fmt.Errorf("inventory: %s: %w", name, readErr)
	}
	return out, nil
}
