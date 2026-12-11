package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

type Driver string

const (
	DriverSQLite   Driver = "sqlite"
	DriverPostgres Driver = "postgres"
)

type DB struct {
	SQL    *sql.DB
	Driver Driver
}

type Options struct {
	Driver      string
	DatabaseURL string
	DataDir     string
}

func Open(opts Options) (*DB, error) {
	driver := Driver(strings.ToLower(strings.TrimSpace(opts.Driver)))
	if driver == "" {
		if strings.TrimSpace(opts.DatabaseURL) != "" {
			driver = DriverPostgres
		} else {
			driver = DriverSQLite
		}
	}

	var sqldb *sql.DB
	var err error
	switch driver {
	case DriverSQLite:
		dsn := strings.TrimSpace(opts.DatabaseURL)
		if dsn == "" {
			if err := os.MkdirAll(opts.DataDir, 0o700); err != nil {
				return nil, err
			}
			dbPath := filepath.Join(opts.DataDir, "huabutv-canvas.db")
			dsn = fmt.Sprintf("file:%s?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=foreign_keys(ON)&_pragma=synchronous(NORMAL)", filepath.ToSlash(dbPath))
		}
		sqldb, err = sql.Open("sqlite", dsn)
		if err != nil {
			return nil, err
		}
		// Single writer connection prevents SQLITE_BUSY under concurrent Go goroutines.
		sqldb.SetMaxOpenConns(1)
		sqldb.SetMaxIdleConns(1)
		sqldb.SetConnMaxLifetime(0)
	case DriverPostgres:
		if strings.TrimSpace(opts.DatabaseURL) == "" {
			return nil, fmt.Errorf("DATABASE_URL 不能为空（postgres 驱动）")
		}
		sqldb, err = sql.Open("pgx", opts.DatabaseURL)
		if err != nil {
			return nil, err
		}
		sqldb.SetMaxOpenConns(20)
		sqldb.SetMaxIdleConns(8)
		sqldb.SetConnMaxLifetime(30 * time.Minute)
		sqldb.SetConnMaxIdleTime(5 * time.Minute)
	default:
		return nil, fmt.Errorf("不支持的数据库驱动: %s", driver)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := sqldb.PingContext(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("数据库连接失败: %w", err)
	}
	db := &DB{SQL: sqldb, Driver: driver}
	if err := db.Migrate(ctx); err != nil {
		_ = sqldb.Close()
		return nil, fmt.Errorf("数据库迁移失败: %w", err)
	}
	return db, nil
}

func (d *DB) Close() error {
	if d == nil || d.SQL == nil {
		return nil
	}
	return d.SQL.Close()
}

// Rebind translates '?' placeholders to '$1, $2, ...' for PostgreSQL.
func (d *DB) Rebind(query string) string {
	if d.Driver != DriverPostgres {
		return query
	}
	var b strings.Builder
	b.Grow(len(query) + 16)
	idx := 1
	inSingle := false
	for i := 0; i < len(query); i++ {
		ch := query[i]
		if ch == '\'' {
			inSingle = !inSingle
			b.WriteByte(ch)
			continue
		}
		if ch == '?' && !inSingle {
			b.WriteString(fmt.Sprintf("$%d", idx))
			idx++
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func (d *DB) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return d.SQL.ExecContext(ctx, d.Rebind(query), args...)
}

func (d *DB) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return d.SQL.QueryRowContext(ctx, d.Rebind(query), args...)
}

func (d *DB) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return d.SQL.QueryContext(ctx, d.Rebind(query), args...)
}

func (d *DB) WithTx(ctx context.Context, fn func(tx *Tx) error) error {
	rawTx, err := d.SQL.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	tx := &Tx{raw: rawTx, db: d}
	if err := fn(tx); err != nil {
		_ = rawTx.Rollback()
		return err
	}
	return rawTx.Commit()
}

type Tx struct {
	raw *sql.Tx
	db  *DB
}

func (t *Tx) Exec(ctx context.Context, query string, args ...any) (sql.Result, error) {
	return t.raw.ExecContext(ctx, t.db.Rebind(query), args...)
}

func (t *Tx) QueryRow(ctx context.Context, query string, args ...any) *sql.Row {
	return t.raw.QueryRowContext(ctx, t.db.Rebind(query), args...)
}

func (t *Tx) Query(ctx context.Context, query string, args ...any) (*sql.Rows, error) {
	return t.raw.QueryContext(ctx, t.db.Rebind(query), args...)
}
