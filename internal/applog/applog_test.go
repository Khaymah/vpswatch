package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMask_RemovesPersonalAndVariableParts(t *testing.T) {
	cases := map[string]string{
		`2026-12-03T10:15:22.123Z Error: connect ECONNREFUSED 10.0.0.5:5432`:                              `Error: connect ECONNREFUSED <ip>:N`,
		`[2026-12-03 10:15:22] ERROR user ali@example.com failed login from 203.0.113.9`:                  `ERROR user <email> failed login from <ip>`,
		"\x1b[31mUnhandledPromiseRejection: Cannot read properties of undefined (reading 'email')\x1b[0m": `UnhandledPromiseRejection: Cannot read properties of undefined (reading "…")`,
		`Error: GET https://api.pay.example/v1/charge?card=4111111111111111&cvv=123 failed with 502`:      `Error: GET <url> failed with N`,
		`fatal: session 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b expired for order 88213`:                 `fatal: session <token> expired for order N`,
		`Error: duplicate key value "ahmed mohamed" violates unique constraint`:                           `Error: duplicate key value "…" violates unique constraint`,
	}
	for in, want := range cases {
		if got := Mask(in); got != want {
			t.Errorf("Mask(%q)\n got %q\nwant %q", in, got, want)
		}
	}
	leaks := map[string][]string{
		`Error: connect to postgres://app:Hunter22@10.0.0.5/db failed`:     {"Hunter", "app:"},  // allow-secret
		`MongoServerError mongodb://admin:s3cretpass@localhost:27017`:      {"s3cret", "admin"}, // allow-secret
		`fatal: login failed password=hunter2abc for user`:                 {"hunter"},
		`Error: AWS denied AKIAIOSFODNN7EXAMPLE on bucket`:                 {"AKIA"}, // allow-secret
		`Error: bad token eyJhbGciOiJIUzI.eyJzdWIiOiJhbGkifQ.abcDEFghiJKL`: {"eyJ"},  // allow-secret
		`Error: Authorization: Bearer abcdefghij rejected`:                 {"abcdefghij"},
		`Error: ENOENT open /home/ali/apps/shop/.env`:                      {"ali"},
		`Error: peer fe80::1 refused, also 2606::1 and ::1`:                {"fe80", "2606"},
		`Error: api_key: "sk_live_abcdef" invalid`:                         {"sk_live"}, // allow-secret
	}
	for in, banned := range leaks {
		got := Mask(in)
		for _, b := range banned {
			if strings.Contains(got, b) {
				t.Errorf("Mask(%q) = %q still contains %q", in, got, b)
			}
		}
	}
	if got := Mask(strings.Repeat("خطأ ", 200)); len(got) > maxMessage {
		t.Errorf("long line kept %d bytes", len(got))
	}
}

func TestGroup_CountsRepeatsAndSkipsNoise(t *testing.T) {
	log := strings.Repeat("2026-12-03T10:00:01Z Error: connect ECONNREFUSED 10.0.0.5:5432\n    at TCPConnectWrap.afterConnect (node:net:1555:16)\n", 4) +
		"2026-12-03T10:00:02Z Error: connect ECONNREFUSED 10.0.0.9:5432\n" +
		"server listening on 3000\nserver listening on 3000\n" +
		"TypeError: only once\n" +
		strings.Repeat("x", 3*maxLine) + " error error\n" +
		"warning: deprecated call\nwarning: deprecated call\n" +
		"binary\x00line error\nbinary\x00line error\n"
	got := Group(strings.NewReader(log), "pm2")
	if len(got) != 2 || got[0].Count != 5 || got[0].Message != "Error: connect ECONNREFUSED <ip>:N" || got[0].Source != "pm2" || got[1].Message != "warning: deprecated call" {
		t.Fatalf("groups %+v", got)
	}
}

func TestErrors_OnlyReadsTheOwnersRegularFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "err.log")
	if err := os.WriteFile(file, []byte(strings.Repeat("Error: boom 1\n", 3)), 0o640); err != nil {
		t.Fatal(err)
	}
	uid := uint32(os.Getuid())
	got, err := Errors(file, "pm2", uid)
	if err != nil || len(got) != 1 || got[0].Count != 3 || got[0].LastAt.IsZero() {
		t.Fatalf("own file: %+v %v", got, err)
	}
	if _, err := Errors(file, "pm2", uid+1); err == nil {
		t.Error("a file owned by another user was read")
	}
	link := filepath.Join(dir, "link.log")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if _, err := Errors(link, "pm2", uid); err == nil {
		t.Error("a symlink was followed")
	}
	if _, err := Errors(dir, "pm2", uid); err == nil {
		t.Error("a directory was accepted")
	}
}

func TestSiteErrors_NginxLinesWithoutVisitorData(t *testing.T) {
	now := time.Now()
	stamp := func(d time.Duration) string { return now.Add(-d).Format(nginxStamp) }
	php := ` [error] 812#812: *77 FastCGI sent in stderr: "PHP message: PHP Warning:  Undefined variable $total in /www/wwwroot/shop/cart.php on line 42" while reading response header from upstream, client: 203.0.113.9, server: shop.example.com, request: "GET /cart?email=someone@example.com HTTP/1.1", upstream: "fastcgi://unix:/tmp/php-cgi-82.sock:", host: "shop.example.com"`
	up := ` [error] 812#812: *91 connect() failed (111: Connection refused) while connecting to upstream, client: 198.51.100.7, server: shop.example.com, request: "POST /api/pay HTTP/1.1", upstream: "http://127.0.0.1:3001/api/pay", host: "shop.example.com"`
	lines := []string{
		stamp(10*time.Minute) + php, stamp(9*time.Minute) + php, stamp(8*time.Minute) + php,
		stamp(3*time.Hour) + up, stamp(3*time.Hour) + up,
		stamp(time.Minute) + ` [notice] 812#812: signal process started`,
		stamp(30*time.Hour) + up,
		"not an nginx line with error in it",
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "shop.error.log")
	if err := os.WriteFile(file, []byte(strings.Join(lines, "\n")+"\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	groups, hours, err := SiteErrors(file, "nginx error log", now)
	if err != nil || len(groups) != 2 {
		t.Fatalf("groups %+v %v", groups, err)
	}
	if groups[0].Count != 3 || !strings.HasPrefix(groups[0].Message, "PHP: PHP Warning: Undefined variable $total in /www/wwwroot/shop/cart.php on line N") || groups[0].LastAt.IsZero() {
		t.Errorf("php group %+v", groups[0])
	}
	if groups[1].Count != 3 || !strings.Contains(groups[1].Message, "Connection refused") {
		t.Errorf("upstream group %+v", groups[1])
	}
	all := groups[0].Message + groups[1].Message
	for _, leak := range []string{"203.0.113.9", "198.51.100.7", "someone@", "/cart?", "/api/pay", "shop.example.com"} {
		if strings.Contains(all, leak) {
			t.Errorf("%q reached the output: %s", leak, all)
		}
	}
	total := 0
	for _, h := range hours {
		total += h.Count
	}
	if total != 5 || len(hours) < 2 {
		t.Errorf("hours %+v", hours)
	}
	if _, _, err := SiteErrors(filepath.Join(dir, "shadow"), "nginx error log", now); err == nil {
		t.Error("a file that is not a .log was accepted")
	}
	link := filepath.Join(dir, "link.log")
	if err := os.Symlink(file, link); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SiteErrors(link, "nginx error log", now); err == nil {
		t.Error("a symlink was followed")
	}
}

func TestMask_KeepsSourceFilePathsButNotTokens(t *testing.T) {
	cases := map[string]string{
		"TypeError: x is undefined at /var/www/shop-api/src/orders.js:88:14":                                   "TypeError: x is undefined at /var/www/shop-api/src/orders.js:N:N",
		"Error in /srv/app/views/3f9a8b7c6d5e4f3a2b1c0d9e/compiled.php on line 7":                              "Error in /srv/app/views/<token>/compiled.php on line N",
		"Error in /srv/app/cache/3f9a8b7c6d5e4f3a2b1c0d9e/compiled.php on line 7":                              "Error in /srv/app/cache/… on line N",
		"Warning: cannot read /www/wwwroot/site/uploads/john.smith.cv/x.php":                                   "Warning: cannot read /www/wwwroot/site/uploads/…",
		"Warning: include failed for /srv/mirror/10.0.0.1/x.php":                                               "Warning: include failed for /srv/mirror/<ip>/x.php",
		`SQLSTATE[23000]: Integrity constraint violation (SQL: insert into users (name) values (Mohamed Ali))`: "SQLSTATE[N]: Integrity constraint violation (SQL: …)",
		"Error: upload failed for /home/maria/site/storage/app/report.json":                                    "Error: upload failed for /home/<user>/site/storage/…",
		"Error: bad session Zm9vYmFyYmF6cXV4L2FiYy8xMjM0NTY3ODkw rejected":                                     "Error: bad session <token> rejected",
		"Error: token=/etc/keys/prod/private.json could not be read":                                           "Error: token=<secret> could not be read",
		`Error: cannot open "/var/www/clients/acme/secret-plan.php" for reading`:                               `Error: cannot open "…" for reading`,
		"Error: fetch https://api.example.com/v1/users/list.json?key=abc failed twice":                         "Error: fetch <url> failed twice",
	}
	for in, want := range cases {
		if got := Mask(in); got != want {
			t.Errorf("Mask(%q)\n got %q\nwant %q", in, got, want)
		}
	}
}

func TestSiteLogPath_OnlyPerSiteLogsUnderKnownFolders(t *testing.T) {
	for p, want := range map[string]bool{
		"/www/wwwlogs/shop.example.com.error.log": true,
		"/var/log/nginx/shop.error.log":           true,
		"/var/log/nginx/error.log":                false,
		"/www/wwwlogs/nginx_error.log":            false,
		"/var/log/nginx/sub/shop.error.log":       false,
		"/var/log/auth.log":                       false,
		"/etc/shadow":                             false,
		"/var/log/nginx/../auth.log":              false,
		"/www/wwwlogs/shop.error":                 false,
		"":                                        false,
	} {
		if got := SiteLogPath(p); got != want {
			t.Errorf("SiteLogPath(%q) = %v", p, got)
		}
	}
}

func TestParsePHPSlow_CountsThisSitesRequestsAndTheFunctionTheyWaitedIn(t *testing.T) {
	now := time.Now()
	entry := func(ago time.Duration, script, top string) string {
		return "\n[" + now.Add(-ago).Format(phpSlowStamp) + "]  [pool www] pid 4411\n" +
			"script_filename = " + script + "\n" +
			"[0x00007f1e3c2145a0] " + top + " /www/wwwroot/shop.example.com/vendor/lib/Client.php:44\n" +
			"[0x00007f1e3c214500] handle() /www/wwwroot/shop.example.com/app/Http/Kernel.php:120\n"
	}
	log := entry(time.Hour, "/www/wwwroot/shop.example.com/index.php", "curl_exec()") +
		entry(2*time.Hour, "/www/wwwroot/shop.example.com/public/index.php", "curl_exec()") +
		entry(3*time.Hour, "/www/wwwroot/shop.example.com/index.php", "PDOStatement->execute()") +
		entry(4*time.Hour, "/www/wwwroot/other.example.org/index.php", "sleep()") +
		entry(40*time.Hour, "/www/wwwroot/shop.example.com/index.php", "old_call()") +
		entry(5*time.Hour, "/www/wwwroot/shop.example.com/index.php", "weird name with user@example.com()") +
		entry(6*time.Hour, "/www/wwwroot/shop.example.com-evil/index.php", "evil()") +
		entry(7*time.Hour, "/www/wwwroot/shop.example.com/../other.example.org/index.php", "dotdot()") +
		entry(8*time.Hour, "/www/wwwroot/shop.example.com/index.php", "a-->b()") +
		entry(9*time.Hour, "/www/wwwroot/shop.example.com/index.php", `App\Http\Client->send()`)
	got := ParsePHPSlow(strings.NewReader(log), now, []string{"/www/wwwroot/shop.example.com/"})
	if !got.Known || got.Count24h != 6 || len(got.Top) != 3 || got.Top[0].Function != "curl_exec()" || got.Top[0].Count != 2 || got.Top[1].Function != `App\Http\Client->send()` || got.Top[2].Function != "PDOStatement->execute()" {
		t.Errorf("got %+v", got)
	}
	for _, f := range got.Top {
		if strings.ContainsAny(f.Function, " @/") {
			t.Errorf("an unsafe function name reached the output: %q", f.Function)
		}
	}
	if none := ParsePHPSlow(strings.NewReader(log), now, nil); none.Count24h != 0 {
		t.Errorf("no site roots must match nothing: %+v", none)
	}
	if shared := ParsePHPSlow(strings.NewReader(log), now, []string{"/www/wwwroot", "/www"}); shared.Count24h != 0 {
		t.Errorf("a folder shared by every site claimed their requests: %+v", shared)
	}
	merged := MergePHPSlow(got, got)
	if merged.Count24h != 12 || merged.Top[0].Count != 4 {
		t.Errorf("merge %+v", merged)
	}
}
