package files

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func slowEntryText(at time.Time, db string, seconds float64, rows int, query string) string {
	use := ""
	if db != "" {
		use = "use " + db + ";\n"
	}
	return fmt.Sprintf("# Time: %s\n# User@Host: shopuser[shopuser] @ localhost [203.0.113.9]  Id: 7\n# Query_time: %.6f  Lock_time: 0.000100 Rows_sent: 1  Rows_examined: %d\n%sSET timestamp=%d;\n%s\n",
		at.UTC().Format("2006-01-02T15:04:05.000000Z"), seconds, rows, use, at.Unix(), query)
}

func TestSlowQueries_AggregatesWithoutQueryText(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	log := "/usr/sbin/mysqld, Version: 8.0.40. started with:\nTcp port: 3306  Unix socket: /tmp/mysql.sock\nTime                 Id Command    Argument\n" +
		slowEntryText(now.Add(-30*time.Hour), "shop", 99, 10, "SELECT 'old entry';") +
		slowEntryText(now.Add(-3*time.Hour), "shop", 12.5, 5000000, "SELECT * FROM orders WHERE email = 'someone@example.com';") +
		slowEntryText(now.Add(-2*time.Hour), "", 4.5, 1000, "SELECT name FROM customers WHERE phone = '0100000000';") +
		slowEntryText(now.Add(-time.Hour), "`crm`", 2, 300, "UPDATE leads SET note = 'call back'\nWHERE id = 9;") +
		slowEntryText(now.Add(time.Hour), "crm", 50, 1, "SELECT 'from the future';")
	root := t.TempDir()
	file := filepath.Join(root, "www/server/data/vps-slow.log")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(log), 0o640); err != nil {
		t.Fatal(err)
	}
	got := SlowQueries(DirFS(root), now)
	if !got.Known || got.File != "/www/server/data/vps-slow.log" || got.Count24h != 3 || got.MaxSeconds != 12.5 || !got.LastAt.Equal(now.Add(-time.Hour)) {
		t.Fatalf("summary %+v", got)
	}
	if len(got.Databases) != 2 || got.Databases[0].Name != "shop" || got.Databases[0].Count != 2 || got.Databases[0].AvgSeconds != 8.5 || got.Databases[0].MaxRowsExamined != 5000000 || got.Databases[1].Name != "crm" || got.Databases[1].Count != 1 {
		t.Errorf("databases %+v", got.Databases)
	}
	out, _ := json.Marshal(got)
	for _, leak := range []string{"SELECT", "orders", "someone@", "0100000000", "shopuser", "203.0.113.9", "call back"} {
		if strings.Contains(string(out), leak) {
			t.Errorf("%q reached the output: %s", leak, out)
		}
	}
}

func TestSlowQueries_NoLogOrALinkMeansUnknown(t *testing.T) {
	root := t.TempDir()
	if got := SlowQueries(DirFS(root), time.Now()); got.Known || got.Count24h != 0 || got.Databases == nil {
		t.Errorf("no log: %+v", got)
	}
	dir := filepath.Join(root, "var/log/mysql")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(root, "secret")
	if err := os.WriteFile(secret, []byte("# Query_time: 5.0 Rows_examined: 1\nSET timestamp=1;\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "mysql-slow.log")); err != nil {
		t.Fatal(err)
	}
	if got := SlowQueries(DirFS(root), time.Now()); got.Known {
		t.Errorf("a symlink was followed: %+v", got)
	}
}
