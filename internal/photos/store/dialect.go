package store

import (
	"context"
	"database/sql"
	"fmt"
	"net"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	mysqldriver "github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib"
)

type Dialect int

const (
	dialectSQLite Dialect = iota
	dialectMySQL
	dialectPostgres
)

func (k Dialect) String() string {
	switch k {
	case dialectMySQL:
		return "mysql"
	case dialectPostgres:
		return "postgres"
	default:
		return "sqlite"
	}
}

type sqlDB struct {
	db   *sql.DB
	kind Dialect
}

type sqlTx struct {
	tx   *sql.Tx
	kind Dialect
}

type sqlStmt struct {
	st   *sql.Stmt
	kind Dialect
}

func newSQLDB(db *sql.DB, kind Dialect) *sqlDB {
	return &sqlDB{db: db, kind: kind}
}

func (d *sqlDB) Close() error { return d.db.Close() }
func (d *sqlDB) Raw() *sql.DB { return d.db }

func (d *sqlDB) Query(q string, args ...any) (*sql.Rows, error) {
	return d.db.Query(rewriteSQL(q, d.kind), args...)
}

func (d *sqlDB) QueryRow(q string, args ...any) *sql.Row {
	return d.db.QueryRow(rewriteSQL(q, d.kind), args...)
}
func (d *sqlDB) PingContext(ctx context.Context) error { return d.db.PingContext(ctx) }
func (d *sqlDB) Driver() string                        { return d.kind.String() }

func (d *sqlDB) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return d.db.ExecContext(ctx, rewriteSQL(q, d.kind), args...)
}

func (d *sqlDB) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return d.db.QueryContext(ctx, rewriteSQL(q, d.kind), args...)
}

func (d *sqlDB) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	return d.db.QueryRowContext(ctx, rewriteSQL(q, d.kind), args...)
}

func (d *sqlDB) BeginTx(ctx context.Context, opts *sql.TxOptions) (*sqlTx, error) {
	tx, err := d.db.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return &sqlTx{tx: tx, kind: d.kind}, nil
}

func (t *sqlTx) ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error) {
	return t.tx.ExecContext(ctx, rewriteSQL(q, t.kind), args...)
}

func (t *sqlTx) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	return t.tx.QueryContext(ctx, rewriteSQL(q, t.kind), args...)
}

func (t *sqlTx) QueryRowContext(ctx context.Context, q string, args ...any) *sql.Row {
	return t.tx.QueryRowContext(ctx, rewriteSQL(q, t.kind), args...)
}

func (t *sqlTx) PrepareContext(ctx context.Context, q string) (*sqlStmt, error) {
	st, err := t.tx.PrepareContext(ctx, rewriteSQL(q, t.kind))
	if err != nil {
		return nil, err
	}
	return &sqlStmt{st: st, kind: t.kind}, nil
}

func (t *sqlTx) Commit() error   { return t.tx.Commit() }
func (t *sqlTx) Rollback() error { return t.tx.Rollback() }

func (s *sqlStmt) ExecContext(ctx context.Context, args ...any) (sql.Result, error) {
	return s.st.ExecContext(ctx, args...)
}

func (s *sqlStmt) Close() error { return s.st.Close() }

var excludedRe = regexp.MustCompile(`excluded\.([a-zA-Z_][a-zA-Z0-9_]*)`)
var likeRe = regexp.MustCompile(`(?i)\b(not\s+)?like\b`)

func rewriteSQL(q string, kind Dialect) string {
	if kind == dialectSQLite {
		return q
	}
	q = strings.ReplaceAll(q, "unixepoch()", kind.nowUnix())
	if strings.Contains(q, "COLLATE NOCASE") {
		q = strings.ReplaceAll(q, " COLLATE NOCASE", "")
	}
	upper := strings.ToUpper(q)
	if strings.Contains(upper, "INSERT OR IGNORE") {
		if kind == dialectMySQL {
			q = strings.ReplaceAll(q, "INSERT OR IGNORE INTO", "INSERT IGNORE INTO")
		} else {
			q = strings.ReplaceAll(q, "INSERT OR IGNORE INTO", "INSERT INTO")
			if !strings.Contains(strings.ToUpper(q), "ON CONFLICT") {
				q = strings.TrimSpace(q) + " ON CONFLICT DO NOTHING"
			}
		}
	}
	if kind == dialectMySQL && strings.Contains(q, "ON CONFLICT(owner) DO UPDATE SET") {
		q = strings.ReplaceAll(q, "ON CONFLICT(owner) DO UPDATE SET", "ON DUPLICATE KEY UPDATE")
		q = excludedRe.ReplaceAllString(q, "VALUES($1)")
	}
	if kind == dialectPostgres {
		q = likeRe.ReplaceAllStringFunc(q, func(m string) string {
			if strings.EqualFold(strings.TrimSpace(m), "like") {
				return "ilike"
			}
			prefix := "NOT "
			if strings.HasPrefix(m, "not") || strings.HasPrefix(m, "NOT") {
				prefix = m[:len(m)-len("like")]
			}
			return prefix + "ilike"
		})
		q = numberedPlaceholders(q)
	}
	return q
}

func numberedPlaceholders(q string) string {
	var b strings.Builder
	b.Grow(len(q) + 8)
	n := 0
	inStr := false
	for i := 0; i < len(q); i++ {
		ch := q[i]
		if ch == '\'' {
			if inStr && i+1 < len(q) && q[i+1] == '\'' {
				b.WriteByte(ch)
				b.WriteByte(q[i+1])
				i++
				continue
			}
			inStr = !inStr
			b.WriteByte(ch)
			continue
		}
		if ch == '?' && !inStr {
			n++
			b.WriteByte('$')
			b.WriteString(strconv.Itoa(n))
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func (k Dialect) nowUnix() string {
	switch k {
	case dialectPostgres:
		return "CAST(EXTRACT(EPOCH FROM NOW()) AS BIGINT)"
	case dialectMySQL:
		return "UNIX_TIMESTAMP()"
	default:
		return "unixepoch()"
	}
}

func (k Dialect) monthExpr(col string) string { return k.datePart("MONTH", "%m", col) }
func (k Dialect) dayExpr(col string) string   { return k.datePart("DAY", "%d", col) }
func (k Dialect) yearExpr(col string) string  { return k.datePart("YEAR", "%Y", col) }

func (k Dialect) datePart(pgPart, sqliteFmt, col string) string {
	switch k {
	case dialectPostgres:
		return fmt.Sprintf("CAST(EXTRACT(%s FROM to_timestamp(%s) AT TIME ZONE 'UTC') AS INTEGER)", pgPart, col)
	case dialectMySQL:
		switch pgPart {
		case "MONTH":
			return fmt.Sprintf("MONTH(FROM_UNIXTIME(%s))", col)
		case "DAY":
			return fmt.Sprintf("DAY(FROM_UNIXTIME(%s))", col)
		default:
			return fmt.Sprintf("YEAR(FROM_UNIXTIME(%s))", col)
		}
	default:
		return fmt.Sprintf("CAST(strftime('%s', %s, 'unixepoch') AS INT)", sqliteFmt, col)
	}
}

func (k Dialect) escapeClause() string {
	if k == dialectMySQL {
		return " ESCAPE '\\\\'"
	}
	return " ESCAPE '\\'"
}

func (k Dialect) positionExpr(haystack, needle string) string {
	switch k {
	case dialectPostgres:
		return fmt.Sprintf("strpos(%s, %s)", haystack, needle)
	case dialectMySQL:
		return fmt.Sprintf("LOCATE(%s, %s)", needle, haystack)
	default:
		return fmt.Sprintf("instr(%s, %s)", haystack, needle)
	}
}

func parseMySQLDSN(connStr string) (string, error) {
	u, err := url.Parse(connStr)
	if err != nil {
		return "", fmt.Errorf("parse mysql url: %w", err)
	}
	if u.Scheme != "mysql" && u.Scheme != "mariadb" {
		return "", fmt.Errorf("unsupported mysql scheme %q", u.Scheme)
	}
	host := u.Host
	if host == "" {
		host = "localhost:3306"
	} else if _, _, err := net.SplitHostPort(host); err != nil {
		h := strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
		host = net.JoinHostPort(h, "3306")
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	if dbName == "" {
		return "", fmt.Errorf("mysql database name missing")
	}
	cfg, err := mysqldriver.ParseDSN(fmt.Sprintf("u:p@tcp(%s)/%s?%s", host, dbName, u.Query().Encode()))
	if err != nil {
		return "", fmt.Errorf("parse mysql options: %w", err)
	}
	cfg.User = ""
	cfg.Passwd = ""
	if u.User != nil {
		cfg.User = u.User.Username()
		if pass, ok := u.User.Password(); ok {
			cfg.Passwd = pass
		}
	}
	cfg.Net = "tcp"
	cfg.Addr = host
	cfg.DBName = dbName
	cfg.ParseTime = true
	cfg.Loc = time.UTC
	cfg.MultiStatements = false
	if cfg.Params == nil {
		cfg.Params = map[string]string{}
	}
	cfg.Params["time_zone"] = "'+00:00'"
	return cfg.FormatDSN(), nil
}

func openRawDB(connStr string) (*sql.DB, Dialect, error) {
	lower := strings.ToLower(strings.TrimSpace(connStr))
	switch {
	case strings.HasPrefix(lower, "mysql:"), strings.HasPrefix(lower, "mariadb:"):
		dsn, err := parseMySQLDSN(connStr)
		if err != nil {
			return nil, dialectMySQL, err
		}
		db, err := sql.Open("mysql", dsn)
		if err != nil {
			return nil, dialectMySQL, err
		}
		if err := db.Ping(); err != nil {
			_ = db.Close()
			return nil, dialectMySQL, err
		}
		return db, dialectMySQL, nil
	case strings.HasPrefix(lower, "postgres:"), strings.HasPrefix(lower, "postgresql:"):
		u, err := url.Parse(connStr)
		if err != nil {
			return nil, dialectPostgres, fmt.Errorf("parse postgres url: %w", err)
		}
		if strings.TrimPrefix(u.Path, "/") == "" {
			return nil, dialectPostgres, fmt.Errorf("postgres database name missing")
		}
		db, err := sql.Open("pgx", connStr)
		if err != nil {
			return nil, dialectPostgres, err
		}
		if err := db.Ping(); err != nil {
			_ = db.Close()
			return nil, dialectPostgres, err
		}
		return db, dialectPostgres, nil
	default:
		return nil, dialectSQLite, fmt.Errorf("unsupported database url scheme (use mysql, postgres or sqlite)")
	}
}

func (s *Store) initDialectSchema() error {
	kind := s.db.kind
	if kind == dialectSQLite {
		return nil
	}
	for _, stmt := range dialectSchema(kind) {
		if _, err := s.db.ExecContext(context.Background(), stmt); err != nil {
			return fmt.Errorf("init %s schema: %w", kind, err)
		}
	}
	return nil
}

func dialectSchema(kind Dialect) []string {
	if kind == dialectPostgres {
		return []string{
			`CREATE TABLE IF NOT EXISTS assets (
				id BIGSERIAL PRIMARY KEY,
				owner TEXT NOT NULL DEFAULT '',
				path TEXT NOT NULL,
				etag TEXT NOT NULL DEFAULT '',
				filename TEXT NOT NULL DEFAULT '',
				media_type TEXT NOT NULL DEFAULT 'image',
				taken_at BIGINT NOT NULL DEFAULT 0,
				exif_done INTEGER NOT NULL DEFAULT 0,
				width INTEGER, height INTEGER,
				camera TEXT, lens TEXT,
				iso INTEGER,
				aperture TEXT, shutter TEXT, focal TEXT,
				lat DOUBLE PRECISION, lon DOUBLE PRECISION,
				size BIGINT NOT NULL DEFAULT 0,
				is_favorite INTEGER NOT NULL DEFAULT 0,
				deleted_at BIGINT,
				created_at BIGINT NOT NULL DEFAULT (CAST(EXTRACT(EPOCH FROM NOW()) AS BIGINT)),
				is_archived INTEGER NOT NULL DEFAULT 0,
				phash TEXT,
				sidecar_etag TEXT NOT NULL DEFAULT '',
				space_id TEXT NOT NULL DEFAULT '',
				space_name TEXT NOT NULL DEFAULT '',
				space_type TEXT NOT NULL DEFAULT '',
				taken_offset INTEGER,
				thumbhash TEXT NOT NULL DEFAULT '',
				live_video_id BIGINT,
				live_of_id BIGINT,
				checksum TEXT NOT NULL DEFAULT '',
				UNIQUE (owner, path)
			)`,
			`CREATE INDEX IF NOT EXISTS assets_owner_taken ON assets (owner, taken_at)`,
			`CREATE INDEX IF NOT EXISTS assets_owner_space_taken ON assets (owner, space_id, taken_at)`,
			`CREATE INDEX IF NOT EXISTS assets_owner_geo ON assets (owner, lat, lon)`,
			`CREATE TABLE IF NOT EXISTS albums (
				id BIGSERIAL PRIMARY KEY,
				owner TEXT NOT NULL DEFAULT '',
				name TEXT NOT NULL,
				created_at BIGINT NOT NULL DEFAULT (CAST(EXTRACT(EPOCH FROM NOW()) AS BIGINT))
			)`,
			`CREATE INDEX IF NOT EXISTS albums_owner_name ON albums (owner, name)`,
			`CREATE TABLE IF NOT EXISTS album_assets (
				album_id BIGINT NOT NULL REFERENCES albums(id) ON DELETE CASCADE,
				asset_id BIGINT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
				added_at BIGINT NOT NULL DEFAULT (CAST(EXTRACT(EPOCH FROM NOW()) AS BIGINT)),
				PRIMARY KEY (album_id, asset_id)
			)`,
			`CREATE INDEX IF NOT EXISTS album_assets_asset ON album_assets (asset_id)`,
			`CREATE TABLE IF NOT EXISTS asset_tags (
				asset_id BIGINT NOT NULL REFERENCES assets(id) ON DELETE CASCADE,
				tag TEXT NOT NULL,
				PRIMARY KEY (asset_id, tag)
			)`,
			`CREATE INDEX IF NOT EXISTS asset_tags_tag ON asset_tags (tag)`,
			`CREATE TABLE IF NOT EXISTS geocode (
				lat_key DOUBLE PRECISION NOT NULL,
				lon_key DOUBLE PRECISION NOT NULL,
				name TEXT NOT NULL,
				ts BIGINT NOT NULL,
				PRIMARY KEY (lat_key, lon_key)
			)`,
			`CREATE TABLE IF NOT EXISTS owner_settings (
				owner TEXT PRIMARY KEY,
				scan_root TEXT NOT NULL DEFAULT '',
				scan_roots TEXT NOT NULL DEFAULT '',
				ignored_folders TEXT NOT NULL DEFAULT '',
				last_scan_at BIGINT,
				updated_at BIGINT NOT NULL DEFAULT (CAST(EXTRACT(EPOCH FROM NOW()) AS BIGINT))
			)`,
		}
	}
	return []string{
		`CREATE TABLE IF NOT EXISTS assets (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			owner VARCHAR(191) NOT NULL DEFAULT '',
			path TEXT NOT NULL,
			path_hash VARCHAR(64) AS (SHA2(path, 256)) STORED,
			etag VARCHAR(255) NOT NULL DEFAULT '',
			filename VARCHAR(512) NOT NULL DEFAULT '',
			media_type VARCHAR(32) NOT NULL DEFAULT 'image',
			taken_at BIGINT NOT NULL DEFAULT 0,
			exif_done INT NOT NULL DEFAULT 0,
			width INT NULL, height INT NULL,
			camera VARCHAR(255) NULL, lens VARCHAR(255) NULL,
			iso INT NULL,
			aperture VARCHAR(64) NULL, shutter VARCHAR(64) NULL, focal VARCHAR(64) NULL,
			lat DOUBLE NULL, lon DOUBLE NULL,
			size BIGINT NOT NULL DEFAULT 0,
			is_favorite INT NOT NULL DEFAULT 0,
			deleted_at BIGINT NULL,
			created_at BIGINT NOT NULL DEFAULT (UNIX_TIMESTAMP()),
			is_archived INT NOT NULL DEFAULT 0,
			phash VARCHAR(64) NULL,
			sidecar_etag VARCHAR(255) NOT NULL DEFAULT '',
			space_id VARCHAR(255) NOT NULL DEFAULT '',
			space_name VARCHAR(255) NOT NULL DEFAULT '',
			space_type VARCHAR(64) NOT NULL DEFAULT '',
			taken_offset INT NULL,
			thumbhash VARCHAR(64) NOT NULL DEFAULT '',
			live_video_id BIGINT NULL,
			live_of_id BIGINT NULL,
			checksum VARCHAR(64) NOT NULL DEFAULT '',
			UNIQUE KEY uq_assets_owner_path (owner, path_hash),
			KEY idx_assets_owner_taken (owner, taken_at),
			KEY idx_assets_owner_space_taken (owner, space_id, taken_at),
			KEY idx_assets_owner_geo (owner, lat, lon)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS albums (
			id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
			owner VARCHAR(191) NOT NULL DEFAULT '',
			name VARCHAR(512) NOT NULL,
			created_at BIGINT NOT NULL DEFAULT (UNIX_TIMESTAMP()),
			KEY idx_albums_owner_name (owner, name)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS album_assets (
			album_id BIGINT NOT NULL,
			asset_id BIGINT NOT NULL,
			added_at BIGINT NOT NULL DEFAULT (UNIX_TIMESTAMP()),
			PRIMARY KEY (album_id, asset_id),
			KEY idx_album_assets_asset (asset_id),
			CONSTRAINT fk_album_assets_album FOREIGN KEY (album_id) REFERENCES albums(id) ON DELETE CASCADE,
			CONSTRAINT fk_album_assets_asset FOREIGN KEY (asset_id) REFERENCES assets(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS asset_tags (
			asset_id BIGINT NOT NULL,
			tag VARCHAR(191) NOT NULL,
			PRIMARY KEY (asset_id, tag),
			KEY idx_asset_tags_tag (tag),
			CONSTRAINT fk_asset_tags_asset FOREIGN KEY (asset_id) REFERENCES assets(id) ON DELETE CASCADE
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS geocode (
			lat_key DOUBLE NOT NULL,
			lon_key DOUBLE NOT NULL,
			name TEXT NOT NULL,
			ts BIGINT NOT NULL,
			PRIMARY KEY (lat_key, lon_key)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
		`CREATE TABLE IF NOT EXISTS owner_settings (
			owner VARCHAR(191) NOT NULL PRIMARY KEY,
			scan_root VARCHAR(1024) NOT NULL DEFAULT '',
			scan_roots TEXT NULL,
			ignored_folders TEXT NULL,
			last_scan_at BIGINT NULL,
			updated_at BIGINT NOT NULL DEFAULT (UNIX_TIMESTAMP())
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci`,
	}
}

func (s *Store) insertID(ctx context.Context, q string, args ...any) (int64, error) {
	if s.db.kind == dialectPostgres {
		var id int64
		err := s.db.QueryRowContext(ctx, q+" RETURNING id", args...).Scan(&id)
		return id, err
	}
	res, err := s.db.ExecContext(ctx, q, args...)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
