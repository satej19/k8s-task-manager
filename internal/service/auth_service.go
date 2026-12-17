package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/repository"
	"github.com/satej19/k8s-task-manager/internal/validator"
	"golang.org/x/crypto/bcrypt"
)

// AuthResult is returned after successful registration or login.
type AuthResult struct {
	User  model.User `json:"user"`
	Token string     `json:"token"`
}

// AuthService handles user registration and authentication.
type AuthService struct {
	users  repository.UserRepository
	tokens *TokenManager
}

// NewAuthService creates an AuthService.
func NewAuthService(users repository.UserRepository, tokens *TokenManager) *AuthService {
	return &AuthService{
		users:  users,
		tokens: tokens,
	}
}

// Register creates a new user account and returns a signed JWT.
func (s *AuthService) Register(ctx context.Context, email, password string) (AuthResult, error) {
	normalizedEmail, err := validator.ValidateEmail(email)
	if err != nil {
		return AuthResult{}, err
	}
	if err := validator.ValidatePassword(password); err != nil {
		return AuthResult{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return AuthResult{}, fmt.Errorf("hash password: %w", err)
	}

	user, err := s.users.Create(ctx, normalizedEmail, string(hash))
	if err != nil {
		return AuthResult{}, err
	}

	token, err := s.tokens.Generate(user)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{User: user, Token: token}, nil
}

// Login verifies user credentials and returns a signed JWT.
func (s *AuthService) Login(ctx context.Context, email, password string) (AuthResult, error) {
	normalizedEmail, err := validator.ValidateEmail(email)
	if err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}
	if password == "" {
		return AuthResult{}, ErrInvalidCredentials
	}

	user, err := s.users.GetByEmail(ctx, normalizedEmail)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return AuthResult{}, ErrInvalidCredentials
		}
		return AuthResult{}, err
	}

	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return AuthResult{}, ErrInvalidCredentials
	}

	token, err := s.tokens.Generate(user)
	if err != nil {
		return AuthResult{}, err
	}
	return AuthResult{User: user, Token: token}, nil
}
