package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
)

const stagingPrefix = ".vpswatch-update-"

func CLIArchiveName(v Version, goos, arch string) string {
	ext := ".tar.gz"
	if goos == "windows" {
		ext = ".zip"
	}
	return fmt.Sprintf("vpswatch-cli_%s_%s_%s%s", strings.TrimPrefix(v.String(), "v"), goos, arch, ext)
}

func CLIBinary(goos string) string {
	if goos == "windows" {
		return "vpswatch.exe"
	}
	return "vpswatch"
}

func (u Updater) ApplyCLI(ctx context.Context, rel Release, v Version, goos, exe string) error {
	name := CLIArchiveName(v, goos, u.Arch)
	archive, err := u.verified(ctx, rel, name, maxArchive)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(exe), stagingPrefix)
	if err != nil {
		return fmt.Errorf("update: staging dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	bin := CLIBinary(goos)
	top := strings.TrimSuffix(strings.TrimSuffix(name, ".zip"), ".tar.gz")
	fresh := filepath.Join(dir, bin)
	if err := extractCLI(archive, goos == "windows", top+"/"+bin, fresh); err != nil {
		return err
	}
	if err := reports(ctx, fresh, []string{"version"}, v.String()); err != nil {
		return err
	}
	if err := syncFile(fresh); err != nil {
		return fmt.Errorf("update: sync %s: %w", bin, err)
	}
	old := exe + ".old"
	if err := os.Remove(old); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("update: clear %s: %w", old, err)
	}
	if err := os.Rename(exe, old); err != nil {
		return fmt.Errorf("update: move the running binary aside: %w", err)
	}
	if err := os.Rename(fresh, exe); err != nil {
		return errors.Join(fmt.Errorf("update: install %s: %w", bin, err), os.Rename(old, exe))
	}
	return nil
}

func CleanupCLI(exe string) {
	_ = os.Remove(exe + ".old")
	stale, _ := filepath.Glob(filepath.Join(filepath.Dir(exe), stagingPrefix+"*"))
	for _, d := range stale {
		_ = os.RemoveAll(d)
	}
}

func extractCLI(archive []byte, isZip bool, want, dst string) error {
	var src io.Reader
	if isZip {
		zr, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
		if err != nil {
			return fmt.Errorf("update: archive: %w", err)
		}
		for _, f := range zr.File {
			if path.Clean(f.Name) != want || !f.Mode().IsRegular() || f.UncompressedSize64 > maxArchive {
				continue
			}
			rc, err := f.Open()
			if err != nil {
				return fmt.Errorf("update: archive: %w", err)
			}
			defer func() { _ = rc.Close() }()
			src = rc
			break
		}
	} else {
		gz, err := gzip.NewReader(bytes.NewReader(archive))
		if err != nil {
			return fmt.Errorf("update: archive: %w", err)
		}
		tr := tar.NewReader(io.LimitReader(gz, 4*maxArchive))
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				return fmt.Errorf("update: archive: %w", err)
			}
			if path.Clean(h.Name) == want && h.Typeflag == tar.TypeReg && h.Size <= maxArchive {
				src = tr
				break
			}
		}
	}
	if src == nil {
		return fmt.Errorf("update: archive does not contain %s", want)
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, cerr := io.Copy(f, io.LimitReader(src, maxArchive))
	if err := errors.Join(cerr, f.Close()); err != nil {
		return fmt.Errorf("update: extract %s: %w", want, err)
	}
	return nil
}
