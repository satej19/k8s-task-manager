package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

const advisoryLockKey int64 = 591837264

var migrationFile = regexp.MustCompile(`^(\d+)_([a-z0-9_]+)\.sql$`)

type migration struct {
	Version  int
	Name     string
	SQL      string
	Checksum string
}

type appliedMigration struct {
	Version  int
	Name     string
	Checksum string
}

// Migrate applies embedded SQL files that are not yet recorded in schema_migrations.
// Each file runs in one transaction on a connection that holds an advisory lock.
// A file that was already applied must keep the same checksum.
func (db *DB) Migrate(ctx context.Context, fsys fs.FS) ([]string, error) {
	migrations, err := readMigrations(fsys)
	if err != nil {
		return nil, err
	}

	conn, err := db.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("acquire connection: %w", err)
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock($1)`, advisoryLockKey); err != nil {
		return nil, fmt.Errorf("lock migrations: %w", err)
	}
	defer func() {
		_, _ = conn.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, advisoryLockKey)
	}()

	if err := ensureSchemaMigrations(ctx, conn); err != nil {
		return nil, err
	}
	applied, err := loadApplied(ctx, conn)
	if err != nil {
		return nil, err
	}
	if err := checkApplied(migrations, applied); err != nil {
		return nil, err
	}

	names := make([]string, 0)
	for _, m := range migrations {
		if _, ok := applied[m.Version]; ok {
			continue
		}
		if err := applyMigration(ctx, conn, m); err != nil {
			return names, err
		}
		names = append(names, fmt.Sprintf("%03d_%s", m.Version, m.Name))
	}
	return names, nil
}

func readMigrations(fsys fs.FS) ([]migration, error) {
	var list []migration
	seen := map[int]string{}

	err := fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".sql") {
			return nil
		}
		match := migrationFile.FindStringSubmatch(d.Name())
		if match == nil {
			return fmt.Errorf("migration file %s: name must look like 001_create_users.sql", d.Name())
		}
		version, err := strconv.Atoi(match[1])
		if err != nil || version < 1 {
			return fmt.Errorf("migration file %s: version must be a positive integer", d.Name())
		}
		if previous, ok := seen[version]; ok {
			return fmt.Errorf("migration version %d is used by %s and %s", version, previous, d.Name())
		}
		seen[version] = d.Name()

		body, err := fs.ReadFile(fsys, path)
		if err != nil {
			return fmt.Errorf("read %s: %w", d.Name(), err)
		}
		sum := sha256.Sum256(body)
		list = append(list, migration{
			Version:  version,
			Name:     match[2],
			SQL:      string(body),
			Checksum: hex.EncodeToString(sum[:]),
		})
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(list, func(i, j int) bool {
		return list[i].Version < list[j].Version
	})
	return list, nil
}

func ensureSchemaMigrations(ctx context.Context, conn *pgxpool.Conn) error {
	_, err := conn.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version integer PRIMARY KEY,
			name text NOT NULL,
			checksum text NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`)
	if err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}
	return nil
}

func loadApplied(ctx context.Context, conn *pgxpool.Conn) (map[int]appliedMigration, error) {
	rows, err := conn.Query(ctx, `SELECT version, name, checksum FROM schema_migrations`)
	if err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	defer rows.Close()

	applied := map[int]appliedMigration{}
	for rows.Next() {
		var row appliedMigration
		if err := rows.Scan(&row.Version, &row.Name, &row.Checksum); err != nil {
			return nil, fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[row.Version] = row
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read schema_migrations: %w", err)
	}
	return applied, nil
}

func checkApplied(migrations []migration, applied map[int]appliedMigration) error {
	byVersion := make(map[int]migration, len(migrations))
	for _, m := range migrations {
		byVersion[m.Version] = m
	}
	for version, row := range applied {
		m, ok := byVersion[version]
		if !ok {
			return fmt.Errorf("database has migration %d (%s) that is not in the migration files", version, row.Name)
		}
		if row.Checksum != m.Checksum {
			return fmt.Errorf("migration %d (%s) checksum mismatch: the file changed after it was applied", version, m.Name)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, conn *pgxpool.Conn, m migration) error {
	statements, err := splitSQL(m.SQL)
	if err != nil {
		return fmt.Errorf("migration %03d_%s: %w", m.Version, m.Name, err)
	}
	if len(statements) == 0 {
		return fmt.Errorf("migration %03d_%s: file has no statements", m.Version, m.Name)
	}

	tx, err := conn.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migration %03d_%s: begin: %w", m.Version, m.Name, err)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	for _, stmt := range statements {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("migration %03d_%s: %w", m.Version, m.Name, err)
		}
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO schema_migrations (version, name, checksum)
		VALUES ($1, $2, $3)`, m.Version, m.Name, m.Checksum); err != nil {
		return fmt.Errorf("migration %03d_%s: record version: %w", m.Version, m.Name, err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migration %03d_%s: commit: %w", m.Version, m.Name, err)
	}
	return nil
}
