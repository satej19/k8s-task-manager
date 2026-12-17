package tests

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/satej19/k8s-task-manager/internal/config"
	"github.com/satej19/k8s-task-manager/internal/database"
	"github.com/satej19/k8s-task-manager/internal/handler"
	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/repository"
	"github.com/satej19/k8s-task-manager/internal/service"
	"github.com/satej19/k8s-task-manager/migrations"
)

func TestAPIEndToEndWithPostgres(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	t.Cleanup(cancel)

	schema := randomSchema(t)
	admin, err := pgx.Connect(ctx, dbURL)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = admin.Close(ctx)
		t.Fatalf("create schema: %v", err)
	}
	t.Cleanup(func() {
		dropCtx, dropCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer dropCancel()
		_, _ = admin.Exec(dropCtx, "DROP SCHEMA IF EXISTS "+schema+" CASCADE")
		_ = admin.Close(dropCtx)
	})

	cfg := config.Config{
		AppEnv:            config.EnvTest,
		DatabaseURL:       dbURL,
		DBMaxConns:        4,
		DBMinConns:        1,
		DBMaxConnLifetime: 5 * time.Minute,
		DBMaxConnIdleTime: time.Minute,
		DBConnectTimeout:  5 * time.Second,
		JWTSecret:         "integration-test-secret-0123456789",
		JWTTTL:            time.Hour,
	}

	db, err := database.ConnectWithSearchPath(ctx, cfg, schema)
	if err != nil {
		t.Fatalf("ConnectWithSearchPath: %v", err)
	}
	t.Cleanup(db.Close)

	if _, err := db.Migrate(ctx, migrations.FS); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	tm, err := service.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		t.Fatalf("NewTokenManager: %v", err)
	}
	authSvc := service.NewAuthService(repository.NewPostgresUserRepository(db.Pool()), tm)
	taskSvc := service.NewTaskService(repository.NewPostgresTaskRepository(db.Pool()))

	router := handler.NewRouterWithDeps(logger, handler.RouterDeps{
		Auth:   authSvc,
		Tasks:  taskSvc,
		Tokens: tm,
	}, handler.Check{Name: "postgres", Func: db.Ping})

	// Register User A
	regRes := doJSON[service.AuthResult](t, router, http.MethodPost, "/api/v1/auth/register", "", `{"email":"alice@example.com","password":"password123"}`, http.StatusCreated)
	// Register User B
	regResB := doJSON[service.AuthResult](t, router, http.MethodPost, "/api/v1/auth/register", "", `{"email":"bob@example.com","password":"password123"}`, http.StatusCreated)

	// Create Task for User A
	created := doJSON[model.Task](t, router, http.MethodPost, "/api/v1/tasks", regRes.Token, `{"title":"Deploy k8s","description":"Phase 6","priority":"high"}`, http.StatusCreated)

	// User A lists tasks
	listRes := doJSON[model.TaskListResult](t, router, http.MethodGet, "/api/v1/tasks?priority=high&sort_by=created_at&sort_order=desc", regRes.Token, "", http.StatusOK)
	if listRes.Total != 1 || len(listRes.Tasks) != 1 || listRes.Tasks[0].ID != created.ID {
		t.Fatalf("unexpected list result: %+v", listRes)
	}

	// User B cannot access User A's task
	rec := doRequest(router, http.MethodGet, "/api/v1/tasks/"+created.ID, regResB.Token, "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user get status = %d, want 404", rec.Code)
	}

	// User A updates and deletes task
	updated := doJSON[model.Task](t, router, http.MethodPut, "/api/v1/tasks/"+created.ID, regRes.Token, `{"title":"Deploy k8s","description":"Done","status":"done","priority":"medium"}`, http.StatusOK)
	if updated.Status != model.TaskStatusDone {
		t.Fatalf("updated status = %q, want done", updated.Status)
	}

	rec = doRequest(router, http.MethodDelete, "/api/v1/tasks/"+created.ID, regRes.Token, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", rec.Code)
	}
}

func doRequest(router http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func doJSON[T any](t *testing.T, router http.Handler, method, path, token, body string, wantStatus int) T {
	t.Helper()
	rec := doRequest(router, method, path, token, body)
	if rec.Code != wantStatus {
		t.Fatalf("%s %s status = %d, want %d (body: %s)", method, path, rec.Code, wantStatus, rec.Body.String())
	}
	var env struct {
		Message string `json:"message"`
		Data    T      `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
		t.Fatalf("decode %s %s: %v", method, path, err)
	}
	return env.Data
}

func randomSchema(t *testing.T) string {
	t.Helper()
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		t.Fatalf("rand.Read: %v", err)
	}
	return "it_" + hex.EncodeToString(b)
}
