package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/satej19/k8s-task-manager/internal/middleware"
	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/service"
)

type memUserRepo struct {
	users map[string]model.User
}

func newMemUserRepo() *memUserRepo {
	return &memUserRepo{users: make(map[string]model.User)}
}

func (r *memUserRepo) Create(_ context.Context, email, passwordHash string) (model.User, error) {
	norm := strings.ToLower(strings.TrimSpace(email))
	if _, exists := r.users[norm]; exists {
		return model.User{}, model.ErrEmailTaken
	}
	u := model.User{
		ID:           "00000000-0000-0000-0000-000000000001",
		Email:        norm,
		PasswordHash: passwordHash,
		CreatedAt:    time.Now().UTC(),
		UpdatedAt:    time.Now().UTC(),
	}
	r.users[norm] = u
	return u, nil
}

func (r *memUserRepo) GetByEmail(_ context.Context, email string) (model.User, error) {
	u, ok := r.users[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return model.User{}, model.ErrNotFound
	}
	return u, nil
}

func (r *memUserRepo) GetByID(_ context.Context, id string) (model.User, error) {
	for _, u := range r.users {
		if u.ID == id {
			return u, nil
		}
	}
	return model.User{}, model.ErrNotFound
}

func TestAuthEndpoints(t *testing.T) {
	tm, err := service.NewTokenManager("handler-test-secret", time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager() error = %v", err)
	}
	authSvc := service.NewAuthService(newMemUserRepo(), tm)
	router := NewRouterWithDeps(testLogger(), RouterDeps{Auth: authSvc})

	// 1. Register succeeds (201)
	regBody := `{"email":"user@example.com","password":"password123"}`
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(regBody))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want %d (body: %s)", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var regRes struct {
		Message string             `json:"message"`
		Data    service.AuthResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &regRes); err != nil {
		t.Fatalf("decode register body: %v", err)
	}
	if regRes.Message != "user registered successfully" || regRes.Data.Token == "" || regRes.Data.User.Email != "user@example.com" {
		t.Fatalf("unexpected register response: %+v", regRes)
	}

	// 2. Duplicate register returns 409
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(regBody))
	req.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("duplicate register status = %d, want %d", rec.Code, http.StatusConflict)
	}

	// 3. Invalid register payload returns 400
	badReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/register", bytes.NewBufferString(`{"email":"bad","password":"123"}`))
	badReq.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, badReq)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid register status = %d, want %d", rec.Code, http.StatusBadRequest)
	}

	// 4. Login succeeds (200)
	loginReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(regBody))
	loginReq.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, loginReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d, want %d (body: %s)", rec.Code, http.StatusOK, rec.Body.String())
	}

	// 5. Wrong password returns 401
	wrongReq := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewBufferString(`{"email":"user@example.com","password":"wrongpassword"}`))
	wrongReq.Header.Set("Content-Type", "application/json")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, wrongReq)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong login status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
	var errRes middleware.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errRes); err != nil {
		t.Fatalf("decode error body: %v", err)
	}
	if errRes.Error.Code != "unauthorized" {
		t.Fatalf("error code = %q, want unauthorized", errRes.Error.Code)
	}
}
