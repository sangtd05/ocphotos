package store

import (
	"os"
	"strings"
	"testing"
)

func TestRewriteSQLPostgres(t *testing.T) {
	got := rewriteSQL("SELECT a FROM t WHERE owner=? AND name LIKE ? AND x=? COLLATE NOCASE", dialectPostgres)
	want := "SELECT a FROM t WHERE owner=$1 AND name ilike $2 AND x=$3"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	got = rewriteSQL("INSERT OR IGNORE INTO album_assets (album_id, asset_id) VALUES (?,?)", dialectPostgres)
	if got != "INSERT INTO album_assets (album_id, asset_id) VALUES ($1,$2) ON CONFLICT DO NOTHING" {
		t.Fatalf("insert or ignore: %q", got)
	}
	got = rewriteSQL("INSERT OR REPLACE INTO geocode (lat_key, lon_key, name, ts) VALUES (?,?,?,unixepoch())", dialectPostgres)
	if !strings.Contains(got, "CAST(EXTRACT(EPOCH FROM NOW()) AS BIGINT)") {
		t.Fatalf("unixepoch not rewritten: %q", got)
	}
	if strings.Contains(got, "?") {
		t.Fatalf("placeholders left: %q", got)
	}
	got = rewriteSQL("SELECT 1 FROM t WHERE name NOT LIKE ? ESCAPE '\\'", dialectPostgres)
	if !strings.Contains(got, "NOT ilike $1") {
		t.Fatalf("not like: %q", got)
	}
}

func TestRewriteSQLMySQL(t *testing.T) {
	got := rewriteSQL("INSERT INTO owner_settings (owner, scan_root, updated_at) VALUES (?, ?, ?) ON CONFLICT(owner) DO UPDATE SET scan_root = excluded.scan_root, updated_at = excluded.updated_at", dialectMySQL)
	want := "INSERT INTO owner_settings (owner, scan_root, updated_at) VALUES (?, ?, ?) ON DUPLICATE KEY UPDATE scan_root = VALUES(scan_root), updated_at = VALUES(updated_at)"
	if got != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
	got = rewriteSQL("INSERT OR IGNORE INTO album_assets (album_id, asset_id) VALUES (?,?)", dialectMySQL)
	if got != "INSERT IGNORE INTO album_assets (album_id, asset_id) VALUES (?,?)" {
		t.Fatalf("insert or ignore: %q", got)
	}
	got = rewriteSQL("SELECT unixepoch()", dialectMySQL)
	if got != "SELECT UNIX_TIMESTAMP()" {
		t.Fatalf("unixepoch: %q", got)
	}
}

func TestRewriteSQLSQLiteNoop(t *testing.T) {
	q := "SELECT unixepoch() WHERE name LIKE ? COLLATE NOCASE"
	if got := rewriteSQL(q, dialectSQLite); got != q {
		t.Fatalf("sqlite must be untouched: %q", got)
	}
}

func TestDateExpressions(t *testing.T) {
	for _, k := range []Dialect{dialectSQLite, dialectMySQL, dialectPostgres} {
		if k.monthExpr("taken_at") == "" || k.dayExpr("taken_at") == "" || k.yearExpr("taken_at") == "" {
			t.Fatalf("%s: empty date expression", k)
		}
		if k.positionExpr("p", "'/'") == "" {
			t.Fatalf("%s: empty position expression", k)
		}
	}
	if !strings.Contains(dialectPostgres.monthExpr("taken_at"), "AT TIME ZONE 'UTC'") {
		t.Fatal("postgres month expression must be UTC")
	}
}

func TestParseMySQLDSN(t *testing.T) {
	dsn, err := parseMySQLDSN("mysql://alice:s%40cret@db.local:3307/photos?charset=utf8mb4")
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"alice", "s@cret", "tcp(db.local:3307)", "/photos", "time_zone=%27%2B00%3A00%27"} {
		if !strings.Contains(dsn, part) {
			t.Fatalf("dsn %q missing %q", dsn, part)
		}
	}
	if _, err := parseMySQLDSN("postgres://u:p@h/db"); err == nil {
		t.Fatal("non mysql url must fail")
	}
}

func dialectTestURLs() map[string]string {
	out := map[string]string{}
	for name, env := range map[string]string{"mysql": "OCPHOTOS_TEST_MYSQL", "postgres": "OCPHOTOS_TEST_POSTGRES"} {
		if v := os.Getenv(env); v != "" {
			out[name] = v
		}
	}
	return out
}
