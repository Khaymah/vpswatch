package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/crypto/ssh"
)

const (
	SigAsset       = "checksums.txt.sig"
	ChecksumsAsset = "checksums.txt"
	maxArchive     = 128 << 20
	maxSmall       = 1 << 20
)

var Binaries = []string{"vpswatch-agent", "vpswatch"}

type Updater struct {
	Client  *http.Client
	BinDir  string
	Arch    string
	Trusted []ssh.PublicKey
	Restart func(ctx context.Context) error
	Healthy func(ctx context.Context, want string) error
	Log     func(msg string)
	Allow   func(url string) error
}

func ArchiveName(v Version, arch string) string {
	return fmt.Sprintf("vpswatch_%s_linux_%s.tar.gz", strings.TrimPrefix(v.String(), "v"), arch)
}

func (u Updater) log(format string, args ...any) {
	if u.Log != nil {
		u.Log(fmt.Sprintf(format, args...))
	}
}

func (u Updater) download(ctx context.Context, rel Release, name string, limit int64) ([]byte, error) {
	a, ok := rel.Asset(name)
	if !ok {
		return nil, fmt.Errorf("update: release %s has no %s", rel.Tag, name)
	}
	allow := u.Allow
	if allow == nil {
		allow = trustedURL
	}
	if err := allow(a.URL); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, a.URL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "vpswatch-updater")
	resp, err := u.Client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("update: download %s: %w", name, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update: download %s: HTTP %d", name, resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("update: download %s: %w", name, err)
	}
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("update: %s is larger than %d bytes", name, limit)
	}
	return b, nil
}

func checksumFor(checksums []byte, name string) (string, bool) {
	for _, line := range strings.Split(string(checksums), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			return f[0], true
		}
	}
	return "", false
}

func extract(archive []byte, top string, dir string) error {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return fmt.Errorf("update: archive: %w", err)
	}
	tr := tar.NewReader(io.LimitReader(gz, 4*maxArchive))
	want := map[string]bool{}
	for _, b := range Binaries {
		want[top+"/"+b] = true
	}
	found := 0
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return fmt.Errorf("update: archive: %w", err)
		}
		name := path.Clean(h.Name)
		if !want[name] || h.Typeflag != tar.TypeReg || h.Size > maxArchive {
			continue
		}
		want[name] = false
		f, err := os.OpenFile(filepath.Join(dir, path.Base(name)), os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		_, cerr := io.Copy(f, io.LimitReader(tr, maxArchive))
		if err := errors.Join(cerr, f.Close()); err != nil {
			return fmt.Errorf("update: extract %s: %w", name, err)
		}
		found++
	}
	if found != len(Binaries) {
		return errors.New("update: archive does not contain both binaries")
	}
	return nil
}

func selfTest(ctx context.Context, dir string, want string) error {
	for _, args := range [][]string{{"vpswatch", "version"}, {"vpswatch-agent", "-version"}} {
		if err := reports(ctx, filepath.Join(dir, args[0]), args[1:], want); err != nil {
			return err
		}
	}
	return nil
}

func reports(ctx context.Context, bin string, args []string, want string) error {
	cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, bin, args...).Output()
	if err != nil {
		return fmt.Errorf("update: new %s does not run: %w", filepath.Base(bin), err)
	}
	if got := strings.TrimSpace(string(out)); got != want {
		return fmt.Errorf("update: new %s reports %q, want %q", filepath.Base(bin), got, want)
	}
	return nil
}

func syncFile(p string) error {
	fi, err := os.Stat(p)
	if err != nil {
		return err
	}
	flag := os.O_RDWR
	if fi.IsDir() {
		flag = os.O_RDONLY
	}
	f, err := os.OpenFile(p, flag, 0)
	if err != nil {
		return err
	}
	return errors.Join(f.Sync(), f.Close())
}

func (u Updater) swap(dir string) error {
	for _, b := range Binaries {
		if err := syncFile(filepath.Join(dir, b)); err != nil {
			return fmt.Errorf("update: sync %s: %w", b, err)
		}
	}
	for _, b := range Binaries {
		cur := filepath.Join(u.BinDir, b)
		prev := cur + ".prev"
		if err := os.Remove(prev); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("update: clear previous %s: %w", b, err)
		}
		if err := os.Link(cur, prev); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("update: keep previous %s: %w", b, err)
		}
		if err := os.Rename(filepath.Join(dir, b), cur); err != nil {
			return fmt.Errorf("update: install %s: %w", b, err)
		}
	}
	return syncFile(u.BinDir)
}

func (u Updater) rollback() error {
	var errs []error
	for _, b := range Binaries {
		cur := filepath.Join(u.BinDir, b)
		if err := os.Rename(cur+".prev", cur); err != nil {
			errs = append(errs, err)
		}
	}
	errs = append(errs, syncFile(u.BinDir))
	return errors.Join(errs...)
}

func (u Updater) verified(ctx context.Context, rel Release, name string, limit int64) ([]byte, error) {
	sig, err := u.download(ctx, rel, SigAsset, maxSmall)
	if err != nil {
		return nil, err
	}
	sums, err := u.download(ctx, rel, ChecksumsAsset, maxSmall)
	if err != nil {
		return nil, err
	}
	if err := VerifySSHSig(sig, sums, u.Trusted); err != nil {
		return nil, err
	}
	want, ok := checksumFor(sums, name)
	if !ok {
		return nil, fmt.Errorf("update: %s is not in checksums.txt", name)
	}
	b, err := u.download(ctx, rel, name, limit)
	if err != nil {
		return nil, err
	}
	if got := sha256.Sum256(b); hex.EncodeToString(got[:]) != want {
		return nil, fmt.Errorf("update: checksum mismatch for %s", name)
	}
	return b, nil
}

func (u Updater) SignedAsset(ctx context.Context, rel Release, name string) ([]byte, error) {
	return u.verified(ctx, rel, name, maxSmall)
}

func (u Updater) Apply(ctx context.Context, rel Release, v Version) error {
	name := ArchiveName(v, u.Arch)
	archive, err := u.verified(ctx, rel, name, maxArchive)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(u.BinDir, ".vpswatch-update-")
	if err != nil {
		return fmt.Errorf("update: staging dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if err := extract(archive, strings.TrimSuffix(name, ".tar.gz"), dir); err != nil {
		return err
	}
	if err := selfTest(ctx, dir, v.String()); err != nil {
		return err
	}
	if err := u.swap(dir); err != nil {
		return errors.Join(err, u.rollback())
	}
	u.log("installed %s, restarting services", v)
	if err := u.Restart(ctx); err == nil {
		if err = u.Healthy(ctx, v.String()); err == nil {
			return nil
		}
		u.log("%s is not healthy (%v), rolling back", v, err)
	} else {
		u.log("restart failed (%v), rolling back", err)
	}
	rerr := u.rollback()
	if rerr == nil {
		rerr = u.Restart(ctx)
	}
	if rerr != nil {
		return fmt.Errorf("update: %s failed and rollback failed: %w", v, rerr)
	}
	return fmt.Errorf("update: %s failed its health check and was rolled back", v)
}

var allowedHosts = map[string]bool{
	"github.com":                           true,
	"objects.githubusercontent.com":        true,
	"release-assets.githubusercontent.com": true,
}

func trustedURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || !allowedHosts[u.Hostname()] {
		return fmt.Errorf("update: refusing download from %q", raw)
	}
	return nil
}

func SafeClient(timeout time.Duration) *http.Client {
	return &http.Client{Timeout: timeout, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return errors.New("update: too many redirects")
		}
		return trustedURL(req.URL.String())
	}}
}
