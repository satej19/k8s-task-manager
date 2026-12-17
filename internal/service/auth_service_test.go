package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/validator"
)

type stubUserRepo struct {
	byEmail map[string]model.User
	nextID  int
}

func newStubUserRepo() *stubUserRepo {
	return &stubUserRepo{byEmail: make(map[string]model.User)}
}

func (r *stubUserRepo) Create(_ context.Context, email, passwordHash string) (model.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	if _, exists := r.byEmail[normalized]; exists {
		return model.User{}, model.ErrEmailTaken
	}
	r.nextID++
	now := time.Now().UTC()
	u := model.User{
		ID:           "user-" + string(rune('0'+r.nextID)),
		Email:        normalized,
		PasswordHash: passwordHash,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	r.byEmail[normalized] = u
	return u, nil
}

func (r *stubUserRepo) GetByEmail(_ context.Context, email string) (model.User, error) {
	u, ok := r.byEmail[strings.ToLower(strings.TrimSpace(email))]
	if !ok {
		return model.User{}, model.ErrNotFound
	}
	return u, nil
}

func (r *stubUserRepo) GetByID(_ context.Context, id string) (model.User, error) {
	for _, u := range r.byEmail {
		if u.ID == id {
			return u, nil
		}
	}
	return model.User{}, model.ErrNotFound
}

func TestTokenManagerGenerateAndVerify(t *testing.T) {
	tm, err := NewTokenManager("super-secret-key", time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager() error = %v", err)
	}
	baseTime := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	tm.now = func() time.Time { return baseTime }

	user := model.User{ID: "user-123", Email: "alice@example.com"}
	token, err := tm.Generate(user)
	if err != nil {
		t.Fatalf("Generate() error = %v", err)
	}

	claims, err := tm.Verify(token)
	if err != nil {
		t.Fatalf("Verify() error = %v", err)
	}
	if claims.Subject != user.ID || claims.Email != user.Email {
		t.Fatalf("claims = %+v, want sub=%q email=%q", claims, user.ID, user.Email)
	}

	// Advance past TTL.
	tm.now = func() time.Time { return baseTime.Add(2 * time.Hour) }
	if _, err := tm.Verify(token); !errors.Is(err, ErrInvalidToken) {
		t.Fatalf("expired Verify() error = %v, want ErrInvalidToken", err)
	}
}

func TestAuthServiceRegisterAndLogin(t *testing.T) {
	tm, err := NewTokenManager("super-secret-key", time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager() error = %v", err)
	}
	svc := NewAuthService(newStubUserRepo(), tm)
	ctx := context.Background()

	res, err := svc.Register(ctx, "  Alice@Example.com ", "strongpass123")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if res.User.Email != "alice@example.com" {
		t.Fatalf("email = %q, want alice@example.com", res.User.Email)
	}
	if res.User.PasswordHash == "strongpass123" || res.User.PasswordHash == "" {
		t.Fatal("password was not hashed")
	}
	if res.Token == "" {
		t.Fatal("token is empty")
	}

	// Duplicate registration fails with ErrEmailTaken.
	if _, err := svc.Register(ctx, "alice@example.com", "strongpass123"); !errors.Is(err, model.ErrEmailTaken) {
		t.Fatalf("duplicate Register() error = %v, want ErrEmailTaken", err)
	}

	// Login succeeds.
	loginRes, err := svc.Login(ctx, "ALICE@example.com", "strongpass123")
	if err != nil {
		t.Fatalf("Login() error = %v", err)
	}
	if loginRes.Token == "" {
		t.Fatal("login token is empty")
	}

	// Wrong password fails.
	if _, err := svc.Login(ctx, "alice@example.com", "wrongpass"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("wrong password Login() error = %v, want ErrInvalidCredentials", err)
	}

	// Unknown user fails.
	if _, err := svc.Login(ctx, "nobody@example.com", "strongpass123"); !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("unknown user Login() error = %v, want ErrInvalidCredentials", err)
	}
}

func TestAuthServiceValidation(t *testing.T) {
	tm, _ := NewTokenManager("super-secret-key", time.Hour)
	svc := NewAuthService(newStubUserRepo(), tm)
	ctx := context.Background()

	tests := []struct {
		name     string
		email    string
		password string
	}{
		{name: "invalid email", email: "not-an-email", password: "strongpass123"},
		{name: "short password", email: "a@b.com", password: "short"},
		{name: "too long password", email: "a@b.com", password: strings.Repeat("a", 73)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := svc.Register(ctx, tt.email, tt.password)
			var valErr validator.ValidationError
			if !errors.As(err, &valErr) {
				t.Fatalf("Register() error = %v, want validator.ValidationError", err)
			}
		})
	}
}
