package applog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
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
