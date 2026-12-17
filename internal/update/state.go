package update

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"time"
)

type State struct {
	CheckedAt time.Time `json:"checked_at"`
	Current   string    `json:"current,omitempty"`
	Latest    string    `json:"latest,omitempty"`
	Installed string    `json:"installed,omitempty"`
	Channel   string    `json:"channel,omitempty"`
	Error     string    `json:"error,omitempty"`
	Failed    string    `json:"failed,omitempty"`
}

const maxStateBytes = 64 << 10

func ReadState(path string) (State, bool) {
	var st State
	f, err := os.Open(path)
	if err != nil {
		return st, false
	}
	defer func() { _ = f.Close() }()
	b, err := io.ReadAll(io.LimitReader(f, maxStateBytes))
	if err != nil || json.Unmarshal(b, &st) != nil {
		return State{}, false
	}
	return st, true
}

func WriteState(path string, st State, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".update-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer func() { _ = os.Remove(name) }()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, path)
}
