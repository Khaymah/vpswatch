package files

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/Khaymah/vpswatch/internal/model"
)

func TestDatabases_SizesTablesAndSystemSchemas(t *testing.T) {
	root := t.TempDir()
	write := func(rel string, size int) {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, make([]byte, size), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	write("www/server/data/ibdata1", 10)
	write("www/server/data/shop/orders.ibd", 5000)
	write("www/server/data/shop/orders#p#p2026.ibd", 3000)
	write("www/server/data/shop/users.ibd", 1000)
	write("www/server/data/shop/db.opt", 10)
	write("www/server/data/mysql/user.MYD", 200)
	write("www/server/data/#innodb_temp/temp_1.ibt", 900)
	write("var/lib/postgresql/16/main/base/1/1259", 300)
	write("var/lib/postgresql/16/main/base/16384/2619", 7000)
	write("var/lib/postgresql/16/main/base/pgsql_tmp/x", 50)
	write("var/lib/mysql-not-a-datadir/x/y.ibd", 99999)
	dbs := Databases(context.Background(), DirFS(root))
	byName := map[string]model.Database{}
	for _, d := range dbs {
		byName[d.Engine+":"+d.Name] = d
	}
	shop := byName["mysql:shop"]
	if shop.Bytes != 9010 || shop.System || len(shop.Tables) != 3 || shop.Tables[0].Name != "orders" || shop.Tables[0].Bytes != 8000 {
		t.Errorf("shop %+v", shop)
	}
	if !byName["mysql:mysql"].System || byName["postgres:oid 16384"].Bytes != 7000 || byName["postgres:oid 16384"].System || !byName["postgres:oid 1"].System {
		t.Errorf("system flags or sizes wrong: %+v", byName)
	}
	if len(dbs) != 4 || dbs[0].Name != "shop" {
		t.Errorf("got %d databases, biggest %q", len(dbs), dbs[0].Name)
	}
	ApplyDatabaseGrowth(dbs, map[string]uint64{"/www/server/data/shop": 9000})
	if !dbs[0].HasGrowth || dbs[0].GrowthBytes7d != 10 {
		t.Errorf("growth %+v", dbs[0])
	}
}
