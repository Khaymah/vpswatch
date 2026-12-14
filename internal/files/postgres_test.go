package files

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestParsePGDatabases_RealCatalogWithARenamedDatabase(t *testing.T) {
	b, err := os.ReadFile("testdata/pg16-global-1262")
	if err != nil {
		t.Fatal(err)
	}
	got := ParsePGDatabases(b)
	want := map[uint32]string{1: "template1", 4: "template0", 5: "postgres", 16388: "shopdb", 16389: "crm_live", 16390: "Acme Reports"}
	if len(got) != len(want) {
		t.Fatalf("got %v", got)
	}
	for oid, name := range want {
		if got[oid] != name {
			t.Errorf("oid %d = %q, want %q", oid, got[oid], name)
		}
	}
}

func TestParsePGDatabases_GarbageIsIgnored(t *testing.T) {
	for _, b := range [][]byte{nil, make([]byte, 10), make([]byte, 8192), []byte(strings.Repeat("\xff", 8192))} {
		if got := ParsePGDatabases(b); len(got) != 0 {
			t.Errorf("garbage gave names: %v", got)
		}
	}
	real, err := os.ReadFile("testdata/pg16-global-1262")
	if err != nil {
		t.Fatal(err)
	}
	for cut := 0; cut < len(real); cut += 97 {
		broken := append([]byte{}, real...)
		for i := cut; i < cut+40 && i < len(broken); i++ {
			broken[i] ^= 0xA5
		}
		for _, name := range ParsePGDatabases(broken) {
			if name != model.PlainText(name, 64) || name == "" {
				t.Errorf("a damaged page produced an unsafe name %q", name)
			}
		}
	}
}

func TestDatabases_PostgresNamesFromTheCatalog(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "var/lib/postgresql/16/main")
	for _, dir := range []string{"base/5", "base/16388", "base/16389", "base/16400", "global"} {
		if err := os.MkdirAll(filepath.Join(data, dir), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	catalog, err := os.ReadFile("testdata/pg16-global-1262")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "global/1262"), catalog, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(data, "base/16388/2619"), make([]byte, 500), 0o600); err != nil {
		t.Fatal(err)
	}
	byName := map[string]model.Database{}
	for _, d := range Databases(context.Background(), DirFS(root)) {
		byName[d.Name] = d
	}
	if d, ok := byName["shopdb"]; !ok || d.System || d.Bytes != 500 || d.Engine != enginePostgres {
		t.Errorf("shopdb %+v (all: %v)", d, byName)
	}
	if _, ok := byName["crm_live"]; !ok {
		t.Error("the renamed database did not get its current name")
	}
	if d, ok := byName["postgres"]; !ok || !d.System {
		t.Errorf("postgres %+v", d)
	}
	if _, ok := byName["oid 16400"]; !ok {
		t.Error("a database missing from the catalog lost its number label")
	}
}

func TestParsePGSlowLog_RealLinesWithoutStatementText(t *testing.T) {
	now := time.Date(2026, 12, 3, 17, 0, 0, 0, time.UTC)
	log := strings.Join([]string{
		"2026-12-03 16:53:49.927 UTC [4708] postgres@shopdb LOG:  duration: 150.883 ms  statement: SELECT 'someone@example.com' AS e, pg_sleep(0.15)",
		"2026-12-03 16:53:50.243 UTC [4711] appuser@crm_live LOG:  duration: 301.009 ms  statement: SELECT pg_sleep(0.3)",
		"\tWHERE note = 'x' -- 2026-12-03 16:53:51.000 UTC [1] a@shopdb LOG:  duration: 99999.000 ms  statement: forged",
		"2026-12-03 16:53:50.257 UTC [4588] LOG:  checkpoint starting: immediate force wait",
		"2026-12-03 16:53:52.000 UTC [4712] appuser@shopdb ERROR:  syntax error at or near \"LOG:  duration: 88888.000 ms  statement: forged\"",
		"2026-12-03 16:53:52.000 UTC [4712] appuser@shopdb STATEMENT:  SELECT 1 LOG:  duration: 77777.000 ms  statement: forged",
		"2026-12-03 16:54:00.000 UTC [4713] appuser@secretname LOG:  duration: 2000.000 ms  execute <unnamed>: SELECT 1",
		"2026-12-02 10:00:00.000 UTC [4713] appuser@shopdb LOG:  duration: 5000.000 ms  statement: SELECT 'too old'",
		"2026-12-03 16:55:00 +02 [4713] db=shopdb,user=appuser LOG:  duration: 1000.000 ms",
		"no timestamp LOG:  duration: 4000.000 ms  statement: SELECT 1",
	}, "\n") + "\n"
	got := ParsePGSlowLog(strings.NewReader(log), now, map[string]bool{"shopdb": true, "crm_live": true})
	out, _ := json.Marshal(got)
	for _, leak := range []string{"someone@", "SELECT", "pg_sleep", "appuser", "secretname", "forged"} {
		if strings.Contains(string(out), leak) {
			t.Errorf("%q reached the output: %s", leak, out)
		}
	}
	names := map[string]model.SlowDatabase{}
	for _, d := range got.Databases {
		names[d.Name] = d
	}
	if got.Count24h != 4 || got.MaxSeconds != 2 || names["shopdb"].Count != 2 || names["crm_live"].Count != 1 || names[""].Count != 1 || names["shopdb"].MaxSeconds != 1 {
		t.Errorf("summary %+v", got)
	}
}

func TestPGSlowQueries_PicksTheNewestLogNextToTheDataDir(t *testing.T) {
	root := t.TempDir()
	logDir := filepath.Join(root, "var/lib/pgsql/16/data/log")
	if err := os.MkdirAll(logDir, 0o755); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	line := now.Add(-time.Hour).UTC().Format(pgStamp) + ".000 UTC [1] app@shopdb LOG:  duration: 700.000 ms  statement: SELECT 1\n"
	oldFile, newFile := filepath.Join(logDir, "postgresql-Tue.log"), filepath.Join(logDir, "postgresql-Wed.log")
	if err := os.WriteFile(oldFile, []byte(strings.Repeat(line, 9)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newFile, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	past := now.Add(-48 * time.Hour)
	if err := os.Chtimes(oldFile, past, past); err != nil {
		t.Fatal(err)
	}
	dbs := []model.Database{{Engine: enginePostgres, Name: "shopdb", Path: "/var/lib/pgsql/16/data/base/16388"}}
	got := PGSlowQueries(DirFS(root), now, dbs)
	if !got.Known || got.File != "/var/lib/pgsql/16/data/log/postgresql-Wed.log" || got.Count24h != 1 || got.Databases[0].Name != "shopdb" {
		t.Errorf("got %+v", got)
	}
	if none := PGSlowQueries(DirFS(t.TempDir()), now, nil); none.Known || none.Databases == nil {
		t.Errorf("no log: %+v", none)
	}
}

func TestPGSlowQueries_ALinkedLogFolderIsNotFollowed(t *testing.T) {
	root := t.TempDir()
	data := filepath.Join(root, "var/lib/pgsql/16/data")
	elsewhere := filepath.Join(root, "var/log/other")
	for _, d := range []string{data, elsewhere} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	line := now.Add(-time.Hour).UTC().Format(pgStamp) + ".000 UTC [1] app@shopdb LOG:  duration: 700.000 ms  statement: SELECT 1\n"
	if err := os.WriteFile(filepath.Join(elsewhere, "x.log"), []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, filepath.Join(data, "log")); err != nil {
		t.Fatal(err)
	}
	dbs := []model.Database{{Engine: enginePostgres, Name: "shopdb", Path: "/var/lib/pgsql/16/data/base/16388"}}
	if got := PGSlowQueries(DirFS(root), now, dbs); got.Known {
		t.Errorf("a log folder that is a link was read: %+v", got)
	}
}
