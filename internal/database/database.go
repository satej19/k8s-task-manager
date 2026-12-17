// Package database owns the PostgreSQL connection pool and SQL migrations.
package database

import (
	"context"
	"fmt"
	"regexp"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/satej19/k8s-task-manager/internal/config"
)

var schemaName = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// DB is a PostgreSQL pool shared by the process.
type DB struct {
	pool *pgxpool.Pool
}

// Connect opens a pool and checks that the database accepts connections.
func Connect(ctx context.Context, cfg config.Config) (*DB, error) {
	return open(ctx, cfg, "")
}

// ConnectWithSearchPath opens a pool pinned to a specific PostgreSQL schema (useful for isolated integration tests).
func ConnectWithSearchPath(ctx context.Context, cfg config.Config, searchPath string) (*DB, error) {
	return open(ctx, cfg, searchPath)
}

func open(ctx context.Context, cfg config.Config, searchPath string) (*DB, error) {
	if searchPath != "" && !schemaName.MatchString(searchPath) {
		return nil, fmt.Errorf("invalid search path %q", searchPath)
	}
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse DATABASE_URL: %w", err)
	}
	poolCfg.MaxConns = cfg.DBMaxConns
	poolCfg.MinConns = cfg.DBMinConns
	poolCfg.MaxConnLifetime = cfg.DBMaxConnLifetime
	poolCfg.MaxConnIdleTime = cfg.DBMaxConnIdleTime
	poolCfg.HealthCheckPeriod = 30 * time.Second
	if searchPath != "" {
		poolCfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
			_, err := conn.Exec(ctx, "SELECT set_config('search_path', $1, false)", searchPath)
			return err
		}
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping database: %w", err)
	}
	return &DB{pool: pool}, nil
}

// Close releases every connection in the pool.
func (db *DB) Close() {
	if db.pool != nil {
		db.pool.Close()
	}
}

// Ping reports whether the pool can reach PostgreSQL.
func (db *DB) Ping(ctx context.Context) error {
	if err := db.pool.Ping(ctx); err != nil {
		return fmt.Errorf("ping database: %w", err)
	}
	return nil
}

// Pool exposes the underlying pool for repositories.
func (db *DB) Pool() *pgxpool.Pool {
	return db.pool
}

// WithinTx runs fn in a transaction. The transaction rolls back when fn returns an error.
func (db *DB) WithinTx(ctx context.Context, fn func(context.Context, pgx.Tx) error) error {
	tx, err := db.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin transaction: %w", err)
	}

	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(ctx)
		}
	}()

	if err := fn(ctx, tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit transaction: %w", err)
	}
	committed = true
	return nil
}
