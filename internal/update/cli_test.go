package update

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

func cliTarball(t *testing.T, top string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: top + "/LICENSE", Mode: 0o644, Size: 2, Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte("ok"))
	if err := tw.WriteHeader(&tar.Header{Name: top + "/vpswatch", Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	_, _ = tw.Write(body)
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

type cliFixture struct {
	rel     Release
	v       Version
	trusted []ssh.PublicKey
	exe     string
}

func newCLIFixture(t *testing.T, tag, reports string, signer ed25519.PrivateKey) cliFixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("shell scripts stand in for binaries")
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	if signer == nil {
		signer = priv
	}
	sshPub, _ := ssh.NewPublicKey(pub)
	v, _ := ParseVersion(tag)
	name := CLIArchiveName(v, "linux", "amd64")
	arc := cliTarball(t, strings.TrimSuffix(name, ".tar.gz"), script(reports))
	sum := sha256.Sum256(arc)
	sums := []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), name))
	files := map[string][]byte{name: arc, ChecksumsAsset: sums, SigAsset: signSSHSIG(t, signer, sums)}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, ok := files[strings.TrimPrefix(r.URL.Path, "/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	rel := Release{Tag: tag}
	for n := range files {
		rel.Assets = append(rel.Assets, Asset{Name: n, URL: srv.URL + "/" + n})
	}
	exe := filepath.Join(t.TempDir(), "vpswatch")
	if err := os.WriteFile(exe, script("v0.0.1"), 0o755); err != nil {
		t.Fatal(err)
	}
	return cliFixture{rel: rel, v: v, trusted: []ssh.PublicKey{sshPub}, exe: exe}
}

func version(t *testing.T, exe string) string {
	t.Helper()
	b, _ := os.ReadFile(exe)
	return strings.TrimSpace(strings.TrimPrefix(string(b), "#!/bin/sh\necho "))
}

func TestApplyCLI_SwapsTheRunningBinaryAndKeepsTheOldOne(t *testing.T) {
	f := newCLIFixture(t, "v0.5.0-rc.7", "v0.5.0-rc.7", nil)
	u := Updater{Allow: func(string) error { return nil }, Client: http.DefaultClient, Arch: "amd64", Trusted: f.trusted}
	if err := u.ApplyCLI(context.Background(), f.rel, f.v, "linux", f.exe); err != nil {
		t.Fatal(err)
	}
	if got := version(t, f.exe); got != "v0.5.0-rc.7" {
		t.Errorf("installed %q", got)
	}
	if got := version(t, f.exe+".old"); got != "v0.0.1" {
		t.Errorf("old binary %q", got)
	}
	if stale, _ := filepath.Glob(filepath.Join(filepath.Dir(f.exe), stagingPrefix+"*")); len(stale) != 0 {
		t.Errorf("staging left behind: %v", stale)
	}
	CleanupCLI(f.exe)
	if _, err := os.Stat(f.exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Error("old binary not removed by cleanup")
	}
}

func TestApplyCLI_RefusesAReleaseSignedWithAnotherKey(t *testing.T) {
	_, other, _ := ed25519.GenerateKey(rand.Reader)
	f := newCLIFixture(t, "v0.5.0-rc.7", "v0.5.0-rc.7", other)
	u := Updater{Allow: func(string) error { return nil }, Client: http.DefaultClient, Arch: "amd64", Trusted: f.trusted}
	if err := u.ApplyCLI(context.Background(), f.rel, f.v, "linux", f.exe); err == nil || !strings.Contains(err.Error(), "untrusted key") {
		t.Fatalf("err %v", err)
	}
	if got := version(t, f.exe); got != "v0.0.1" {
		t.Errorf("binary changed to %q", got)
	}
}

func TestApplyCLI_RefusesABinaryThatReportsAnotherVersion(t *testing.T) {
	f := newCLIFixture(t, "v0.5.0-rc.7", "v0.5.0-rc.6", nil)
	u := Updater{Allow: func(string) error { return nil }, Client: http.DefaultClient, Arch: "amd64", Trusted: f.trusted}
	if err := u.ApplyCLI(context.Background(), f.rel, f.v, "linux", f.exe); err == nil || !strings.Contains(err.Error(), "reports") {
		t.Fatalf("err %v", err)
	}
	if got := version(t, f.exe); got != "v0.0.1" {
		t.Errorf("binary changed to %q", got)
	}
	if _, err := os.Stat(f.exe + ".old"); !errors.Is(err, os.ErrNotExist) {
		t.Error("running binary was moved aside for a failed update")
	}
}

func TestExtractCLI_ReadsTheExeFromAWindowsZip(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range map[string]string{"vpswatch-cli_0.5.0-rc.7_windows_amd64/LICENSE": "license", "vpswatch-cli_0.5.0-rc.7_windows_amd64/vpswatch.exe": "MZ-new"} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = zw.Close()
	v, _ := ParseVersion("v0.5.0-rc.7")
	name := CLIArchiveName(v, "windows", "amd64")
	if name != "vpswatch-cli_0.5.0-rc.7_windows_amd64.zip" {
		t.Fatalf("name %q", name)
	}
	dst := filepath.Join(t.TempDir(), "vpswatch.exe")
	if err := extractCLI(buf.Bytes(), true, strings.TrimSuffix(name, ".zip")+"/vpswatch.exe", dst); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "MZ-new" {
		t.Errorf("extracted %q", b)
	}
	if err := extractCLI(buf.Bytes(), true, "other/vpswatch.exe", dst); err == nil {
		t.Error("extracted a binary from the wrong folder")
	}
}
