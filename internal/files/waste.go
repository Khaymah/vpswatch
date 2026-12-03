package files

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	mib              = 1 << 20
	bigLogBytes      = 100 * mib
	bigBackupBytes   = 50 * mib
	nodeModulesBytes = 100 * mib
	subDirMinBytes   = 1 * mib
	topSubDirs       = 5
	duplicateBytes   = 50 * mib
	sampleBytes      = 1 * mib

	WasteUnrotatedLog = "unrotated_log"
	WasteBackup       = "backup"
	WasteNodeModules  = "node_modules"
	WasteDuplicate    = "duplicate"
	WasteDeletedOpen  = "deleted_open"
)

var backupSuffixes = []string{".bak", ".old", ".orig", ".sql", ".sql.gz", ".dump", ".tar", ".tar.gz", ".tgz", ".zip", ".7z", ".backup"}

func classifyFile(h FileHit, exists func(string) bool) (model.Waste, bool) {
	name := path.Base(h.Path)
	if strings.HasSuffix(name, ".log") && h.Size >= bigLogBytes {
		rotated := exists(h.Path+".1") || exists(h.Path+".1.gz") || exists(h.Path+".gz")
		if !rotated {
			return model.Waste{Kind: WasteUnrotatedLog, Path: h.Path, Bytes: h.Size, Detail: "large log with no rotated siblings; add a logrotate rule"}, true
		}
	}
	if h.Size >= bigBackupBytes {
		for _, suf := range backupSuffixes {
			if strings.HasSuffix(name, suf) {
				return model.Waste{Kind: WasteBackup, Path: h.Path, Bytes: h.Size, Detail: fmt.Sprintf("backup/archive last written %s; move off-host or delete if obsolete", h.ModAt.Format("2006-01-02"))}, true
			}
		}
	}
	return model.Waste{}, false
}

func sampledHash(fsys FS, p string, size uint64) (string, error) {
	f, err := fsys.Open(strings.TrimPrefix(p, "/"))
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.CopyN(h, f, sampleBytes); err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if size > 2*sampleBytes {
		if _, err := f.Seek(-sampleBytes, io.SeekEnd); err != nil {
			return "", err
		}
		if _, err := io.CopyN(h, f, sampleBytes); err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
	}
	return fmt.Sprintf("%x-%d", h.Sum(nil), size), nil
}

func Duplicates(ctx context.Context, fsys FS, candidates []FileHit) []model.Waste {
	bySize := map[uint64][]string{}
	seenInode := map[[2]uint64]bool{}
	for _, c := range candidates {
		if c.Size < duplicateBytes {
			continue
		}
		if c.Ino != 0 {
			id := [2]uint64{c.Dev, c.Ino}
			if seenInode[id] {
				continue
			}
			seenInode[id] = true
		}
		bySize[c.Size] = append(bySize[c.Size], c.Path)
	}
	var out []model.Waste
	for size, paths := range bySize {
		if ctx.Err() != nil {
			break
		}
		if len(paths) < 2 {
			continue
		}
		byHash := map[string][]string{}
		for _, p := range paths {
			if h, err := sampledHash(fsys, p, size); err == nil {
				byHash[h] = append(byHash[h], p)
			}
		}
		for _, same := range byHash {
			if len(same) < 2 {
				continue
			}
			sort.Strings(same)
			for _, p := range same[1:] {
				out = append(out, model.Waste{Kind: WasteDuplicate, Path: p, Bytes: size, Detail: "likely copy of " + same[0] + " (same size, first and last 1 MiB match); compare fully before deleting"})
			}
		}
	}
	return out
}

func DeletedOpen(ctx context.Context, fsys FS, pidGroup map[int32]string) []model.Waste {
	pids, err := fsys.ReadDir("proc")
	if err != nil {
		return nil
	}
	var out []model.Waste
	for _, e := range pids {
		if ctx.Err() != nil {
			break
		}
		pid, err := strconv.ParseInt(e.Name(), 10, 32)
		if err != nil {
			continue
		}
		dir := "proc/" + e.Name() + "/fd"
		fds, err := fsys.ReadDir(dir)
		if err != nil {
			continue
		}
		for _, fd := range fds {
			target, err := fsys.Readlink(dir + "/" + fd.Name())
			if err != nil || !strings.HasSuffix(target, " (deleted)") || !strings.HasPrefix(target, "/") || strings.HasPrefix(target, "/memfd:") || strings.HasPrefix(target, "/dev/") {
				continue
			}
			fi, err := fsys.Stat(dir + "/" + fd.Name())
			if err != nil || !fi.Mode().IsRegular() || fi.Size() < mib {
				continue
			}
			out = append(out, model.Waste{Kind: WasteDeletedOpen, Path: strings.TrimSuffix(target, " (deleted)"), GroupKey: pidGroup[int32(pid)], Bytes: uint64(fi.Size()),
				Detail: fmt.Sprintf("deleted but still held open by pid %d; space returns when it closes the file or restarts", pid)})
		}
	}
	return out
}
