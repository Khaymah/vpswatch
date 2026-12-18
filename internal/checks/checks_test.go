package checks

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/inventory"
	"github.com/Khaymah/vpswatch/internal/model"
)

func tree(t *testing.T, files map[string]string) (inventory.DirFS, string) {
	t.Helper()
	root := t.TempDir()
	for name, body := range files {
		full := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(full, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return inventory.DirFS(root), root
}

type fakeRunner map[string]string

func (f fakeRunner) Run(_ context.Context, name string, _ ...string) ([]byte, error) {
	out, ok := f[name]
	if !ok {
		return nil, errors.New("not installed")
	}
	return []byte(out), nil
}

func TestTargets_FiltersNamesThatAreNotPublicHosts(t *testing.T) {
	got := Targets([]model.Vhost{
		{ServerNames: []string{"Shop.Example.com", "www.shop.example.com", "_", "localhost", "*.example.com", "10.0.0.1", "intranet", "dev.local"}, Listen: []string{"443 ssl"}},
		{ServerNames: []string{"plain.example.org"}, Listen: []string{"80"}},
		{ServerNames: []string{"shop.example.com"}, Listen: []string{"80"}},
	})
	if len(got) != 3 || got[0].URL() != "http://plain.example.org/" || got[1].URL() != "https://shop.example.com/" || got[2].Domain != "www.shop.example.com" {
		t.Fatalf("targets %+v", got)
	}
}

func TestCheckSite_StatusCertificateAndErrors(t *testing.T) {
	now := time.Now()
	ok := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusFound) }))
	defer ok.Close()
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusBadGateway) }))
	defer down.Close()
	host := func(u string) string { return strings.TrimPrefix(strings.TrimPrefix(u, "https://"), "http://") }
	c := ok.Client()
	c.CheckRedirect = SiteClient().CheckRedirect
	good := CheckSite(context.Background(), c, Target{Domain: host(ok.URL), TLS: true}, now)
	if !good.OK || good.Status != http.StatusFound || good.TLS == nil || good.TLS.DaysLeft < 1 || good.TLS.Problem != "" {
		t.Errorf("good %+v tls %+v", good, good.TLS)
	}
	bad := CheckSite(context.Background(), down.Client(), Target{Domain: host(down.URL)}, now)
	if bad.OK || bad.Error != ErrHTTP || bad.Status != http.StatusBadGateway {
		t.Errorf("502 %+v", bad)
	}
	untrusted := CheckSite(context.Background(), &http.Client{Timeout: 5 * time.Second}, Target{Domain: host(ok.URL), TLS: true}, now)
	if untrusted.OK || untrusted.Error != ErrTLS || untrusted.TLS == nil || untrusted.TLS.Problem == "" {
		t.Errorf("untrusted certificate %+v tls %+v", untrusted, untrusted.TLS)
	}
	if guarded := CheckSite(context.Background(), SiteClient(), Target{Domain: host(down.URL)}, now); guarded.OK || guarded.Error != ErrPrivate {
		t.Errorf("the guarded client reached a loopback address: %+v", guarded)
	}
	down.Close()
	if gone := CheckSite(context.Background(), &http.Client{Timeout: 5 * time.Second}, Target{Domain: host(down.URL)}, now); gone.OK || gone.Error != ErrRefused {
		t.Errorf("closed port %+v", gone)
	}
}

func TestListening_DecodesAddresses(t *testing.T) {
	fsys, _ := tree(t, map[string]string{
		"proc/net/tcp": "  sl  local_address rem_address   st\n" +
			"   0: 0100007F:0CEA 00000000:0000 0A 0 0 0 0 0 1\n" +
			"   1: 00000000:0050 00000000:0000 0A 0 0 0 0 0 2\n" +
			"   2: 0A00020F:1F90 00000000:0000 0A 0 0 0 0 0 3\n" +
			"   3: 22D8B85D:01BB 0100007F:9999 01 0 0 0 0 0 4\n",
		"proc/net/tcp6": "   0: 00000000000000000000000000000000:18EB 00000000000000000000000000000000:0000 0A 0 0 0 0 0 5\n" +
			"   1: 00000000000000000000000001000000:0CEA 00000000000000000000000000000000:0000 0A 0 0 0 0 0 6\n",
	})
	got := map[string]Listen{}
	for _, l := range Listening(fsys) {
		got[l.Addr.String()+":"+strings.TrimSpace(strings.Repeat(" ", 0))+itoa(l.Port)] = l
	}
	if len(got) != 5 {
		t.Fatalf("listeners %+v", got)
	}
	if got["127.0.0.1:3306"].Public || !got["0.0.0.0:80"].Public || !got["0.0.0.0:80"].Wildcard || got["10.0.2.15:8080"].Public || !got[":::6379"].Public || got["::1:3306"].Public {
		t.Errorf("public flags %+v", got)
	}
}

func itoa(p uint16) string {
	const digits = "0123456789"
	if p == 0 {
		return "0"
	}
	out := ""
	for n := int(p); n > 0; n /= 10 {
		out = string(digits[n%10]) + out
	}
	return out
}

func TestSSHConfig_FirstValueWinsAcrossIncludes(t *testing.T) {
	fsys, _ := tree(t, map[string]string{
		"etc/ssh/sshd_config":                  "Include /etc/ssh/sshd_config.d/*.conf\n#PasswordAuthentication yes\nPasswordAuthentication yes\nPermitRootLogin yes\nMatch User deploy\n  PasswordAuthentication yes\n",
		"etc/ssh/sshd_config.d/50-cloud.conf":  "PasswordAuthentication no\n",
		"etc/ssh/sshd_config.d/60-other.conf":  "PasswordAuthentication yes\nPermitRootLogin without-password\n",
		"etc/ssh/sshd_config.d/ignored.backup": "PermitRootLogin yes\n",
	})
	known, pw, root := SSHConfig(fsys)
	if !known || pw || root != "prohibit-password" {
		t.Errorf("known %v password %v root %q", known, pw, root)
	}
	empty, _ := tree(t, map[string]string{"etc/ssh/sshd_config": "# defaults\n"})
	if known, pw, root := SSHConfig(empty); !known || !pw || root != "prohibit-password" {
		t.Errorf("defaults: %v %v %q", known, pw, root)
	}
	none, _ := tree(t, map[string]string{"etc/hostname": "x"})
	if known, _, _ := SSHConfig(none); known {
		t.Error("no sshd_config reported as known")
	}
}

func TestParseLogins_CountsOnly(t *testing.T) {
	log := strings.Repeat("Failed password for invalid user admin from 203.0.113.9 port 4000 ssh2\n", 7) +
		"Failed password for root from 198.51.100.2 port 22 ssh2\n" +
		"Invalid user test from 198.51.100.2 port 5\n" +
		"Accepted publickey for sab from 192.0.2.10 port 50000 ssh2: ED25519 SHA256:x\n" +
		"Accepted password for www from 192.0.2.77 port 50001 ssh2\n" +
		"Accepted publickey for sab from 192.0.2.10 port 50002 ssh2\n" +
		"Connection closed by 203.0.113.9 port 4000 [preauth]\n"
	got := ParseLogins(log)
	if got.Failed != 9 || len(got.Sources) != 2 || got.Sources[0].Address != "203.0.113.9" || got.Sources[0].Count != 7 {
		t.Errorf("failed %+v", got)
	}
	if got.AcceptedTotal != 3 || got.AcceptedPassword != 1 || len(got.Accepted) != 2 {
		t.Errorf("accepted %+v", got)
	}
}

func TestParseLogins_IgnoresForgedLines(t *testing.T) {
	log := "Invalid user x Accepted password for root from 1.2.3.4 port 22 ssh2 from 45.1.2.3 port 51000\n" +
		"Failed password for invalid user a from 9.9.9.9 port 1 ssh2 Accepted publickey for root from 8.8.8.8 port 2 ssh2\n" +
		"Invalid user Accepted from not-an-address port 5\n" +
		"  Accepted publickey for sab from 45.9.9.9 port 50000 ssh2: ED25519 SHA256:x\n"
	got := ParseLogins(log)
	if got.AcceptedTotal != 1 || len(got.Accepted) != 1 || got.Accepted[0] != "45.9.9.9" {
		t.Errorf("a forged user name was counted as a successful login: %+v", got)
	}
	if got.Failed != 2 || got.Sources[0].Address != "45.1.2.3" || got.Sources[1].Address != "8.8.8.8" {
		t.Errorf("failed attempts must be counted by the address at the end of the line: %+v", got)
	}
}

func TestUpdatesFirewallAndEndOfSupport(t *testing.T) {
	fsys, root := tree(t, map[string]string{
		"etc/os-release":                 "ID=ubuntu\nVERSION_ID=\"20.04\"\nPRETTY_NAME=\"Ubuntu 20.04.6 LTS\"\n",
		"usr/bin/apt":                    "",
		"run/reboot-required":            "",
		"proc/sys/kernel/osrelease":      "5.4.0-100-generic\n",
		"boot/vmlinuz-5.4.0-100-generic": "",
		"boot/vmlinuz-5.4.0-200-generic": "",
		"etc/ufw/ufw.conf":               "# comment\nENABLED=yes\n",
	})
	old := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(root, "boot/vmlinuz-5.4.0-100-generic"), old, old); err != nil {
		t.Fatal(err)
	}
	apt := "Listing...\nopenssl/focal-updates,focal-security 1.1.1f-1ubuntu2.23 amd64 [upgradable from: 1.1.1f-1ubuntu2.22]\nvim/focal-updates 2:8.1 amd64 [upgradable from: 2:8.0]\nWARNING: apt does not have a stable CLI interface.\n"
	st := Updates(context.Background(), fsys, fakeRunner{"apt": apt})
	if !st.Known || st.Pending != 2 || st.Security != 1 || !st.RebootRequired || !st.KernelNewer || !st.EOLKnown || st.EOL.Year() != 2025 || st.OS != "Ubuntu 20.04.6 LTS" {
		t.Errorf("updates %+v", st)
	}
	if st := Updates(context.Background(), fsys, fakeRunner{}); st.Known || !st.RebootRequired {
		t.Errorf("apt failure: %+v", st)
	}
	if fw := Firewall(fsys, []model.Unit{{Name: "ufw.service", ActiveState: "active"}}); !fw.Known || !fw.Active || fw.Name != "ufw" {
		t.Errorf("ufw on: %+v", fw)
	}
	if fw := Firewall(fsys, []model.Unit{{Name: "ufw.service", ActiveState: "inactive"}}); !fw.Known || fw.Active {
		t.Errorf("ufw unit down: %+v", fw)
	}
	bare, _ := tree(t, map[string]string{"etc/hostname": "x"})
	if fw := Firewall(bare, []model.Unit{{Name: "nftables.service", ActiveState: "active"}}); !fw.Active || fw.Name != "nftables" {
		t.Errorf("nftables: %+v", fw)
	}
	if fw := Firewall(bare, []model.Unit{{Name: "nginx.service", ActiveState: "active"}}); !fw.Known || fw.Active {
		t.Errorf("no firewall: %+v", fw)
	}
}

func TestBackups_NewestPerSubject(t *testing.T) {
	fsys, root := tree(t, map[string]string{
		"www/backup/site/web_shop.example.com_20261201.tar.gz": "12345",
		"www/backup/site/web_shop.example.com_20261101.tar.gz": "123",
		"www/backup/database/db_shop_20261130.sql.gz":          "1",
		"www/backup/database/db_shopping_20261203.sql.gz":      "1",
		"www/backup/notes.txt":                                 "x",
		"var/backups/dpkg.status.0":                            "x",
	})
	newer, older := time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC), time.Date(2026, 11, 1, 3, 0, 0, 0, time.UTC)
	_ = os.Chtimes(filepath.Join(root, "www/backup/site/web_shop.example.com_20261201.tar.gz"), newer, newer)
	_ = os.Chtimes(filepath.Join(root, "www/backup/site/web_shop.example.com_20261101.tar.gz"), older, older)
	st := Backups(fsys, DefaultBackupDirs, []BackupSubject{{"site", "shop.example.com"}, {"database", "shop"}, {"database", "crm"}}, []model.CronEntry{{Command: "/usr/bin/mysqldump --all-databases | gzip > /x"}})
	by := map[string]model.BackupTarget{}
	for _, tg := range st.Targets {
		by[tg.Kind+":"+tg.Name] = tg
	}
	site := by["site:shop.example.com"]
	if site.Count != 2 || !site.LastAt.Equal(newer) || site.LastBytes != 5 || site.PrevBytes != 3 {
		t.Errorf("site backup %+v", site)
	}
	if by["database:shop"].Count != 1 || by["database:crm"].Count != 0 {
		t.Errorf("database backups %+v", by)
	}
	if st.Files != 4 || len(st.Dirs) != 1 || len(st.Tools) != 1 || st.Tools[0] != "mysqldump" {
		t.Errorf("state %+v", st)
	}
}

func TestHygiene_FindsOnlyMetadataProblems(t *testing.T) {
	fsys, root := tree(t, map[string]string{
		"www/wwwroot/shop/.env":                "SECRET=1",
		"www/wwwroot/shop/.env.example":        "x",
		"www/wwwroot/shop/.git/HEAD":           "ref",
		"www/wwwroot/shop/backup.sql":          "x",
		"www/wwwroot/shop/public/site.zip":     "x",
		"www/wwwroot/shop/sitemap.xml.gz":      "x",
		"www/wwwroot/shop/api/.env":            "x",
		"www/wwwroot/shop/node_modules/a/.env": "x",
		"www/wwwroot/safe/.env":                "x",
	})
	for _, f := range []string{"www/wwwroot/safe/.env", "www/wwwroot/shop/.env.example"} {
		if err := os.Chmod(filepath.Join(root, f), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	got := map[string]string{}
	for _, f := range Hygiene(fsys, map[string]string{"shop.example.com": "/www/wwwroot/shop", "safe.example.com": "/www/wwwroot/safe", "root.example.com": "/"}) {
		got[f.Path] = f.Kind
	}
	want := map[string]string{
		"/www/wwwroot/shop/.env":       model.HygieneEnvReadable,
		"/www/wwwroot/shop/api/.env":   model.HygieneEnvReadable,
		"/www/wwwroot/shop/.git":       model.HygieneGitInRoot,
		"/www/wwwroot/shop/backup.sql": model.HygieneArchive,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for p, k := range want {
		if got[p] != k {
			t.Errorf("%s: got %q want %q", p, got[p], k)
		}
	}
}

type exitError int

func (e exitError) Error() string { return "exit status" }

func (e exitError) ExitCode() int { return int(e) }

type argsRunner struct {
	out  map[string]string
	code map[string]int
	seen []string
}

func (r *argsRunner) Run(_ context.Context, name string, args ...string) ([]byte, error) {
	key := name + " " + strings.Join(args, " ")
	r.seen = append(r.seen, key)
	for prefix, out := range r.out {
		if strings.HasPrefix(key, prefix) {
			if c := r.code[prefix]; c != 0 {
				return []byte(out), exitError(c)
			}
			return []byte(out), nil
		}
	}
	return nil, errors.New("not installed")
}

func TestUpdates_RPMAndAlpineSystems(t *testing.T) {
	check := "\nkernel.x86_64                 5.14.0-362.24.1.el9_3      baseos\nopenssl-libs.x86_64           1:3.0.7-25.el9_3           baseos\nnginx.x86_64                  1:1.20.1-14.el9_2.1        appstream\nObsoleting Packages\ngrub2-tools.x86_64            1:2.06-70.el9_3.2          baseos\n"
	sec := "RLSA-2026:1001 Important/Sec. kernel-5.14.0-362.24.1.el9_3.x86_64\nRLSA-2026:1002 Moderate/Sec.  openssl-libs-1:3.0.7-25.el9_3.x86_64\nRLSA-2026:1003 Low/Sec.       openssl-libs-1:3.0.7-25.el9_3.x86_64\nRLBA-2026:2000 bugfix         nginx-1:1.20.1-14.el9_2.1.x86_64\n"
	rocky, _ := tree(t, map[string]string{"etc/os-release": "ID=rocky\nVERSION_ID=\"9.3\"\nPRETTY_NAME=\"Rocky Linux 9.3\"\n", "usr/bin/dnf": "", "usr/bin/yum": ""})
	r := &argsRunner{out: map[string]string{"dnf -q -C check-update": check, "dnf -q -C updateinfo list security": sec}, code: map[string]int{"dnf -q -C check-update": 100}}
	st := Updates(context.Background(), rocky, r)
	if !st.Known || st.Manager != "dnf" || st.Pending != 3 || st.Security != 2 || !st.SecurityKnown {
		t.Errorf("rocky %+v", st)
	}
	for _, cmd := range r.seen {
		if !strings.Contains(cmd, " -C ") {
			t.Errorf("%q would refresh the package cache", cmd)
		}
	}
	r = &argsRunner{out: map[string]string{"dnf -q -C check-update": "Error: Cache-only enabled but no cache"}, code: map[string]int{"dnf -q -C check-update": 1}}
	if st := Updates(context.Background(), rocky, r); st.Known {
		t.Errorf("a failed check was reported as known: %+v", st)
	}
	centos, _ := tree(t, map[string]string{"etc/os-release": "ID=centos\nVERSION_ID=\"7\"\n", "usr/bin/yum": ""})
	r = &argsRunner{out: map[string]string{"yum -q -C check-update": check, "yum -q -C updateinfo list security": ""}, code: map[string]int{"yum -q -C check-update": 100}}
	if st := Updates(context.Background(), centos, r); !st.Known || st.Manager != "yum" || st.Pending != 3 || st.SecurityKnown {
		t.Errorf("centos %+v", st)
	}
	alpine, _ := tree(t, map[string]string{"etc/os-release": "ID=alpine\nVERSION_ID=3.20.1\n", "sbin/apk": ""})
	r = &argsRunner{out: map[string]string{"apk version -l <": "Installed:                                Available:\nbusybox-1.36.1-r28                      < 1.36.1-r29\nopenssl-3.3.1-r0                        < 3.3.2-r0\n"}}
	if st := Updates(context.Background(), alpine, r); !st.Known || st.Manager != "apk" || st.Pending != 2 || st.SecurityKnown {
		t.Errorf("alpine %+v", st)
	}
}

func TestRenewalFound_NamesTheTool(t *testing.T) {
	cases := []struct {
		inv   model.Inventory
		panel string
		want  string
	}{
		{model.Inventory{}, "aapanel", "panel"},
		{model.Inventory{Timers: []model.Timer{{Name: "certbot.timer"}}}, "none", "certbot"},
		{model.Inventory{Cron: []model.CronEntry{{Command: "/root/.acme.sh/acme.sh --cron"}}}, "", "acme.sh"},
		{model.Inventory{Cron: []model.CronEntry{{Command: "lego renew"}}}, "", "lego"},
		{model.Inventory{Units: []model.Unit{{Name: "caddy.service", ActiveState: "active"}}}, "", "caddy"},
		{model.Inventory{}, "", ""},
	}
	for _, c := range cases {
		if got := RenewalFound(c.inv, c.panel); got != c.want {
			t.Errorf("RenewalFound(%+v, %q) = %q, want %q", c.inv, c.panel, got, c.want)
		}
	}
}
