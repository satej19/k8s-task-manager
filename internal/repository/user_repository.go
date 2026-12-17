package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/satej19/k8s-task-manager/internal/model"
)

// UserRepository defines persistence operations for users.
type UserRepository interface {
	Create(ctx context.Context, email, passwordHash string) (model.User, error)
	GetByEmail(ctx context.Context, email string) (model.User, error)
	GetByID(ctx context.Context, id string) (model.User, error)
}

// PostgresUserRepository stores users in PostgreSQL.
type PostgresUserRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresUserRepository creates a PostgreSQL-backed UserRepository.
func NewPostgresUserRepository(pool *pgxpool.Pool) *PostgresUserRepository {
	return &PostgresUserRepository{pool: pool}
}

const createUserQuery = `
INSERT INTO users (email, password_hash)
VALUES ($1, $2)
RETURNING id::text, email, password_hash, created_at, updated_at`

const getUserByEmailQuery = `
SELECT id::text, email, password_hash, created_at, updated_at
FROM users
WHERE lower(email) = lower($1)`

const getUserByIDQuery = `
SELECT id::text, email, password_hash, created_at, updated_at
FROM users
WHERE id = $1`

// Create inserts a new user and returns the persisted record.
func (r *PostgresUserRepository) Create(ctx context.Context, email, passwordHash string) (model.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	user, err := scanUser(r.pool.QueryRow(ctx, createUserQuery, normalized, passwordHash))
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return model.User{}, model.ErrEmailTaken
		}
		return model.User{}, fmt.Errorf("create user: %w", err)
	}
	return user, nil
}

// GetByEmail fetches a user by case-insensitive email address.
func (r *PostgresUserRepository) GetByEmail(ctx context.Context, email string) (model.User, error) {
	normalized := strings.ToLower(strings.TrimSpace(email))
	user, err := scanUser(r.pool.QueryRow(ctx, getUserByEmailQuery, normalized))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, model.ErrNotFound
		}
		return model.User{}, fmt.Errorf("get user by email: %w", err)
	}
	return user, nil
}

// GetByID fetches a user by UUID.
func (r *PostgresUserRepository) GetByID(ctx context.Context, id string) (model.User, error) {
	user, err := scanUser(r.pool.QueryRow(ctx, getUserByIDQuery, id))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.User{}, model.ErrNotFound
		}
		return model.User{}, fmt.Errorf("get user by id: %w", err)
	}
	return user, nil
}

func scanUser(row pgx.Row) (model.User, error) {
	var user model.User
	err := row.Scan(
		&user.ID,
		&user.Email,
		&user.PasswordHash,
		&user.CreatedAt,
		&user.UpdatedAt,
	)
	return user, err
}
