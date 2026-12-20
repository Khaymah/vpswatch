package update

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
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

func signSSHSIG(t *testing.T, priv ed25519.PrivateKey, msg []byte) []byte {
	t.Helper()
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	h := sha512.Sum512(msg)
	var signed bytes.Buffer
	signed.WriteString(sigMagic)
	signed.Write(sshString([]byte(Namespace)))
	signed.Write(sshString(nil))
	signed.Write(sshString([]byte("sha512")))
	signed.Write(sshString(h[:]))
	s, err := signer.Sign(rand.Reader, signed.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	var magic [6]byte
	copy(magic[:], sigMagic)
	blob := ssh.Marshal(sshsig{Magic: magic, Version: 1, PublicKey: signer.PublicKey().Marshal(), Namespace: Namespace, HashAlg: "sha512", Signature: ssh.Marshal(s)})
	return []byte(armorBegin + "\n" + base64.StdEncoding.EncodeToString(blob) + "\n" + armorEnd + "\n")
}

func script(version string) []byte {
	return []byte("#!/bin/sh\necho " + version + "\n")
}

func archive(t *testing.T, top, version string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for _, b := range Binaries {
		body := script(version)
		if err := tw.WriteHeader(&tar.Header{Name: top + "/" + b, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write(body)
	}
	_ = tw.Close()
	_ = gz.Close()
	return buf.Bytes()
}

type fixture struct {
	rel     Release
	v       Version
	trusted []ssh.PublicKey
	bin     string
}

func newFixture(t *testing.T, tag string, tamper bool) fixture {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("shell scripts stand in for binaries")
	}
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sshPub, _ := ssh.NewPublicKey(pub)
	v, _ := ParseVersion(tag)
	name := ArchiveName(v, "amd64")
	arc := archive(t, strings.TrimSuffix(name, ".tar.gz"), tag)
	sum := sha256.Sum256(arc)
	sums := []byte(fmt.Sprintf("%s  %s\n", hex.EncodeToString(sum[:]), name))
	sig := signSSHSIG(t, priv, sums)
	if tamper {
		sums = []byte(strings.Replace(string(sums), name, name+"x", 1))
	}
	files := map[string][]byte{name: arc, ChecksumsAsset: sums, SigAsset: sig}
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
	bin := t.TempDir()
	for _, b := range Binaries {
		if err := os.WriteFile(filepath.Join(bin, b), script("v0.0.1"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return fixture{rel: rel, v: v, trusted: []ssh.PublicKey{sshPub}, bin: bin}
}

func installed(t *testing.T, bin string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(bin, "vpswatch"))
	return strings.TrimSpace(strings.TrimPrefix(string(b), "#!/bin/sh\necho "))
}

func TestApply_InstallsAndRestarts(t *testing.T) {
	f := newFixture(t, "v0.2.0-rc.1", false)
	restarts := 0
	u := Updater{Allow: func(string) error { return nil }, Client: http.DefaultClient, BinDir: f.bin, Arch: "amd64", Trusted: f.trusted,
		Restart: func(context.Context) error { restarts++; return nil },
		Healthy: func(_ context.Context, want string) error {
			if installed(t, f.bin) != want {
				return errors.New("wrong version running")
			}
			return nil
		}}
	if err := u.Apply(context.Background(), f.rel, f.v); err != nil {
		t.Fatal(err)
	}
	if installed(t, f.bin) != "v0.2.0-rc.1" || restarts != 1 {
		t.Errorf("installed %q restarts %d", installed(t, f.bin), restarts)
	}
	if _, err := os.Stat(filepath.Join(f.bin, "vpswatch.prev")); err != nil {
		t.Error("previous binary not kept")
	}
}

func TestApply_RollsBackWhenUnhealthy(t *testing.T) {
	f := newFixture(t, "v0.2.0", false)
	restarts := 0
	u := Updater{Allow: func(string) error { return nil }, Client: http.DefaultClient, BinDir: f.bin, Arch: "amd64", Trusted: f.trusted,
		Restart: func(context.Context) error { restarts++; return nil },
		Healthy: func(context.Context, string) error { return errors.New("agent did not come back") }}
	err := u.Apply(context.Background(), f.rel, f.v)
	if err == nil || !strings.Contains(err.Error(), "rolled back") {
		t.Fatalf("err %v", err)
	}
	if installed(t, f.bin) != "v0.0.1" || restarts != 2 {
		t.Errorf("after rollback %q, restarts %d", installed(t, f.bin), restarts)
	}
}

func TestApply_RefusesBadSignatureWithoutTouchingBinaries(t *testing.T) {
	f := newFixture(t, "v0.2.0", true)
	u := Updater{Allow: func(string) error { return nil }, Client: http.DefaultClient, BinDir: f.bin, Arch: "amd64", Trusted: f.trusted,
		Restart: func(context.Context) error { t.Fatal("restart called"); return nil },
		Healthy: func(context.Context, string) error { return nil }}
	if err := u.Apply(context.Background(), f.rel, f.v); !errors.Is(err, ErrBadSignature) {
		t.Fatalf("err %v", err)
	}
	if installed(t, f.bin) != "v0.0.1" {
		t.Error("binaries changed")
	}
}

func TestTrustedURL(t *testing.T) {
	for raw, ok := range map[string]bool{
		"https://github.com/Khaymah/vpswatch/releases/download/v1.0.0/checksums.txt": true,
		"https://objects.githubusercontent.com/x":                                    true,
		"http://github.com/x":               false,
		"https://evil.example.com/x":        false,
		"https://github.com.evil.example/x": false,
	} {
		if err := trustedURL(raw); (err == nil) != ok {
			t.Errorf("%s: %v", raw, err)
		}
	}
	u := Updater{Client: http.DefaultClient}
	if _, err := u.download(context.Background(), Release{Assets: []Asset{{Name: "a", URL: "http://127.0.0.1/a"}}}, "a", 10); err == nil {
		t.Error("default updater downloaded from a non-GitHub URL")
	}
}

func TestSyncFile_FileAndDir(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "vpswatch.exe")
	if err := os.WriteFile(p, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syncFile(p); err != nil {
		t.Fatalf("file: %v", err)
	}
	if err := syncFile(dir); err != nil {
		t.Fatalf("dir: %v", err)
	}
}
