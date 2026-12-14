package files

import (
	"context"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/Khaymah/vpswatch/internal/model"
)

const (
	maxDBEntries   = 20000
	maxDatabases   = 200
	topTables      = 5
	firstUserOID   = 16384
	engineMySQL    = "mysql"
	enginePostgres = "postgres"
)

var (
	mysqlDataDirs  = []string{"/var/lib/mysql", "/www/server/data"}
	postgresRoots  = []string{"/var/lib/postgresql", "/var/lib/pgsql"}
	postgresFixed  = []string{"/var/lib/pgsql/data/base", "/www/server/pgsql/data/base"}
	mysqlSystemDBs = map[string]bool{"mysql": true, "sys": true, "performance_schema": true, "information_schema": true}
)

func tableOf(file string) string {
	name := file
	if i := strings.IndexAny(name, ".#"); i > 0 {
		name = name[:i]
	}
	return model.PlainText(name, 64)
}

func dirSize(fsys FS, dir string, budget *int, byTable map[string]uint64) uint64 {
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return 0
	}
	var total uint64
	for _, e := range entries {
		if *budget <= 0 {
			break
		}
		*budget--
		if e.IsDir() {
			continue
		}
		fi, err := e.Info()
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		size := uint64(fi.Size())
		total += size
		if byTable != nil {
			byTable[tableOf(e.Name())] += size
		}
	}
	return total
}

func biggest(byTable map[string]uint64) []model.DBTable {
	out := make([]model.DBTable, 0, len(byTable))
	for name, b := range byTable {
		if name != "" && b > 0 {
			out = append(out, model.DBTable{Name: name, Bytes: b})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Bytes != out[j].Bytes {
			return out[i].Bytes > out[j].Bytes
		}
		return out[i].Name < out[j].Name
	})
	if len(out) > topTables {
		out = out[:topTables]
	}
	return out
}

func mysqlDatabases(fsys FS, dir string, budget *int) []model.Database {
	if _, err := fsys.Stat(path.Join(dir, "ibdata1")); err != nil {
		if _, err := fsys.Stat(path.Join(dir, "mysql")); err != nil {
			return nil
		}
	}
	entries, err := fsys.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []model.Database
	for _, e := range entries {
		name := e.Name()
		if !e.IsDir() || strings.HasPrefix(name, ".") || strings.HasPrefix(name, "#") || *budget <= 0 {
			continue
		}
		byTable := map[string]uint64{}
		size := dirSize(fsys, path.Join(dir, name), budget, byTable)
		out = append(out, model.Database{Engine: engineMySQL, Name: model.PlainText(name, 64), Path: path.Join(dir, name), Bytes: size, System: mysqlSystemDBs[name], Tables: biggest(byTable)})
	}
	return out
}

func postgresDatabases(fsys DirFS, base string, budget *int) []model.Database {
	entries, err := fsys.ReadDir(base)
	if err != nil {
		return nil
	}
	names := pgDatabaseNames(fsys, base)
	var out []model.Database
	for _, e := range entries {
		oid, err := strconv.Atoi(e.Name())
		if err != nil || !e.IsDir() || *budget <= 0 {
			continue
		}
		size := dirSize(fsys, path.Join(base, e.Name()), budget, nil)
		name := names[uint32(oid)]
		if name == "" {
			name = "oid " + e.Name()
		}
		out = append(out, model.Database{Engine: enginePostgres, Name: name, Path: path.Join(base, e.Name()), Bytes: size, System: oid < firstUserOID || pgSystemDBs[name], Tables: []model.DBTable{}})
	}
	return out
}

func Databases(ctx context.Context, fsys DirFS) []model.Database {
	budget := maxDBEntries
	out := []model.Database{}
	for _, d := range mysqlDataDirs {
		if ctx.Err() != nil {
			return out
		}
		out = append(out, mysqlDatabases(fsys, d, &budget)...)
	}
	bases := append([]string{}, postgresFixed...)
	for _, root := range postgresRoots {
		versions, err := fsys.ReadDir(root)
		if err != nil {
			continue
		}
		for _, v := range versions {
			if v.IsDir() {
				bases = append(bases, path.Join(root, v.Name(), "main", "base"), path.Join(root, v.Name(), "data", "base"))
			}
		}
	}
	for _, b := range bases {
		if ctx.Err() != nil {
			return out
		}
		out = append(out, postgresDatabases(fsys, b, &budget)...)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Bytes > out[j].Bytes })
	if len(out) > maxDatabases {
		out = out[:maxDatabases]
	}
	return out
}

func ApplyDatabaseGrowth(dbs []model.Database, weekAgo map[string]uint64) {
	for i := range dbs {
		if old, ok := weekAgo[dbs[i].Path]; ok {
			dbs[i].GrowthBytes7d, dbs[i].HasGrowth = int64(dbs[i].Bytes)-int64(old), true
		}
	}
}
