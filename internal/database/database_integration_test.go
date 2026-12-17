package database

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/satej19/k8s-task-manager/internal/config"
	"github.com/satej19/k8s-task-manager/migrations"
)

func TestMigrateAndConstraints(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	schema, err := randomSchema()
	if err != nil {
		t.Fatalf("schema name: %v", err)
	}

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+quoteIdent(schema)); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		_, _ = admin.Exec(dropCtx, "DROP SCHEMA IF EXISTS "+quoteIdent(schema)+" CASCADE")
		_ = admin.Close(dropCtx)
	})

	db, err := open(ctx, config.Config{
		DatabaseURL:       url,
		DBMaxConns:        4,
		DBMinConns:        0,
		DBMaxConnLifetime: time.Minute,
		DBMaxConnIdleTime: time.Minute,
	}, schema)
	if err != nil {
		t.Fatalf("open() error = %v", err)
	}
	t.Cleanup(db.Close)

	applied, err := db.Migrate(ctx, migrations.FS)
	if err != nil {
		t.Fatalf("Migrate() error = %v", err)
	}
	if len(applied) != 2 {
		t.Fatalf("applied = %v, want 2 migrations", applied)
	}

	again, err := db.Migrate(ctx, migrations.FS)
	if err != nil {
		t.Fatalf("second Migrate() error = %v", err)
	}
	if len(again) != 0 {
		t.Fatalf("second Migrate() applied = %v, want none", again)
	}

	var current string
	if err := db.Pool().QueryRow(ctx, `SELECT current_schema()`).Scan(&current); err != nil {
		t.Fatalf("current_schema: %v", err)
	}
	if current != schema {
		t.Fatalf("current_schema = %q, want %q", current, schema)
	}

	if err := db.Ping(ctx); err != nil {
		t.Fatalf("Ping() error = %v", err)
	}

	var userID string
	err = db.WithinTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (email, password_hash)
			VALUES ($1, $2)
			RETURNING id`, "owner@example.com", "hash").Scan(&userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO tasks (user_id, title, description, status, priority, due_date)
			VALUES ($1, $2, $3, $4, $5, $6)`,
			userID, "Ship migrations", "'); DROP TABLE users; --", "todo", "high", time.Now().UTC().Add(24*time.Hour))
		return err
	})
	if err != nil {
		t.Fatalf("insert user and task: %v", err)
	}

	var users, tasks int
	var description string
	if err := db.Pool().QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&users); err != nil {
		t.Fatalf("count users: %v", err)
	}
	if err := db.Pool().QueryRow(ctx, `SELECT count(*), min(description) FROM tasks`).Scan(&tasks, &description); err != nil {
		t.Fatalf("count tasks: %v", err)
	}
	if users != 1 || tasks != 1 || description != "'); DROP TABLE users; --" {
		t.Fatalf("users=%d tasks=%d description=%q", users, tasks, description)
	}

	err = db.WithinTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `INSERT INTO users (email, password_hash) VALUES ($1, $2)`, "Owner@example.com", "other")
		return err
	})
	assertPGCode(t, err, "23505")

	err = db.WithinTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO tasks (user_id, title, status, priority)
			VALUES ($1, $2, $3, $4)`, "00000000-0000-0000-0000-000000000000", "orphan", "todo", "low")
		return err
	})
	assertPGCode(t, err, "23503")

	err = db.WithinTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO tasks (user_id, title, status, priority)
			VALUES ($1, $2, $3, $4)`, userID, "bad status", "archived", "low")
		return err
	})
	assertPGCode(t, err, "23514")

	err = db.WithinTx(ctx, func(ctx context.Context, tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET email = $1 WHERE id = $2`, "renamed@example.com", userID); err != nil {
			return err
		}
		return errors.New("force rollback")
	})
	if err == nil || err.Error() != "force rollback" {
		t.Fatalf("rollback error = %v", err)
	}
	var email string
	if err := db.Pool().QueryRow(ctx, `SELECT email FROM users WHERE id = $1`, userID).Scan(&email); err != nil {
		t.Fatalf("read email: %v", err)
	}
	if email != "owner@example.com" {
		t.Fatalf("email = %q after rollback, want owner@example.com", email)
	}

	var cascade rune
	if err := db.Pool().QueryRow(ctx, `
		SELECT confdeltype FROM pg_constraint WHERE conname = 'tasks_user_id_fkey'`).Scan(&cascade); err != nil {
		t.Fatalf("foreign key: %v", err)
	}
	if cascade != 'c' {
		t.Fatalf("confdeltype = %q, want cascade", cascade)
	}

	if _, err := db.Pool().Exec(ctx, `DELETE FROM users WHERE id = $1`, userID); err != nil {
		t.Fatalf("delete user: %v", err)
	}
	if err := db.Pool().QueryRow(ctx, `SELECT count(*) FROM tasks`).Scan(&tasks); err != nil {
		t.Fatalf("count tasks after delete: %v", err)
	}
	if tasks != 0 {
		t.Fatalf("tasks = %d after user delete, want 0", tasks)
	}

	changed := cloneMigrations(t)
	edited := append([]byte{}, changed["001_create_users.sql"].Data...)
	edited = append(edited, []byte("\n-- edited\n")...)
	changed["001_create_users.sql"].Data = edited
	if _, err := db.Migrate(ctx, changed); err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("checksum Migrate() error = %v", err)
	}

	bad := cloneMigrations(t)
	bad["003_bad.sql"] = &fstest.MapFile{Data: []byte("SELECT this_function_does_not_exist();")}
	if _, err := db.Migrate(ctx, bad); err == nil {
		t.Fatal("bad Migrate() error = nil")
	}
	var version3 int
	if err := db.Pool().QueryRow(ctx, `SELECT count(*) FROM schema_migrations WHERE version = 3`).Scan(&version3); err != nil {
		t.Fatalf("count version 3: %v", err)
	}
	if version3 != 0 {
		t.Fatalf("version 3 rows = %d, want 0", version3)
	}
}

func TestConnectErrorRedactsPassword(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	_, err := Connect(ctx, config.Config{
		DatabaseURL:       "postgres://task_app:secret@127.0.0.1:1/task_manager?sslmode=disable",
		DBMaxConns:        1,
		DBMinConns:        0,
		DBMaxConnLifetime: time.Minute,
		DBMaxConnIdleTime: time.Minute,
	})
	if err == nil {
		t.Fatal("Connect() error = nil")
	}
	if strings.Contains(err.Error(), "secret") {
		t.Fatalf("error contains password: %v", err)
	}
}

func assertPGCode(t *testing.T, err error, code string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code {
		t.Fatalf("error = %v, want postgres code %s", err, code)
	}
}

func randomSchema() (string, error) {
	var buf [6]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return "task_app_" + hex.EncodeToString(buf[:]), nil
}

func quoteIdent(ident string) string {
	return `"` + strings.ReplaceAll(ident, `"`, `""`) + `"`
}

func cloneMigrations(t *testing.T) fstest.MapFS {
	t.Helper()
	out := fstest.MapFS{}
	err := fs.WalkDir(migrations.FS, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(d.Name(), ".sql") {
			return nil
		}
		body, err := fs.ReadFile(migrations.FS, path)
		if err != nil {
			return err
		}
		out[d.Name()] = &fstest.MapFile{Data: body}
		return nil
	})
	if err != nil {
		t.Fatalf("read migrations: %v", err)
	}
	return out
}
