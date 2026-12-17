package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/satej19/k8s-task-manager/internal/model"
)

// TaskRepository defines persistence operations for tasks.
type TaskRepository interface {
	Create(ctx context.Context, userID string, input model.CreateTaskInput) (model.Task, error)
	GetByID(ctx context.Context, userID, taskID string) (model.Task, error)
	List(ctx context.Context, userID string, filter model.TaskFilter) ([]model.Task, int, error)
	Update(ctx context.Context, userID, taskID string, input model.UpdateTaskInput) (model.Task, error)
	Delete(ctx context.Context, userID, taskID string) error
}

// PostgresTaskRepository stores tasks in PostgreSQL.
type PostgresTaskRepository struct {
	pool *pgxpool.Pool
}

// NewPostgresTaskRepository creates a PostgreSQL-backed TaskRepository.
func NewPostgresTaskRepository(pool *pgxpool.Pool) *PostgresTaskRepository {
	return &PostgresTaskRepository{pool: pool}
}

var allowedSortColumns = map[string]string{
	"created_at": "created_at",
	"updated_at": "updated_at",
	"due_date":   "due_date",
	"priority":   "priority",
	"status":     "status",
	"title":      "title",
}

const createTaskQuery = `
INSERT INTO tasks (user_id, title, description, status, priority, due_date)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id::text, user_id::text, title, description, status, priority, due_date, created_at, updated_at`

const getTaskByIDQuery = `
SELECT id::text, user_id::text, title, description, status, priority, due_date, created_at, updated_at
FROM tasks
WHERE id = $1 AND user_id = $2`

const updateTaskQuery = `
UPDATE tasks
SET title = $3, description = $4, status = $5, priority = $6, due_date = $7
WHERE id = $1 AND user_id = $2
RETURNING id::text, user_id::text, title, description, status, priority, due_date, created_at, updated_at`

const deleteTaskQuery = `
DELETE FROM tasks
WHERE id = $1 AND user_id = $2`

// Create inserts a new task for the given user.
func (r *PostgresTaskRepository) Create(ctx context.Context, userID string, input model.CreateTaskInput) (model.Task, error) {
	task, err := scanTask(r.pool.QueryRow(
		ctx,
		createTaskQuery,
		userID,
		input.Title,
		input.Description,
		string(input.Status),
		string(input.Priority),
		input.DueDate,
	))
	if err != nil {
		return model.Task{}, fmt.Errorf("create task: %w", err)
	}
	return task, nil
}

// GetByID fetches a single task owned by userID.
func (r *PostgresTaskRepository) GetByID(ctx context.Context, userID, taskID string) (model.Task, error) {
	task, err := scanTask(r.pool.QueryRow(ctx, getTaskByIDQuery, taskID, userID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Task{}, model.ErrNotFound
		}
		return model.Task{}, fmt.Errorf("get task by id: %w", err)
	}
	return task, nil
}

// List returns paginated, filtered, and sorted tasks owned by userID along with the total match count.
func (r *PostgresTaskRepository) List(ctx context.Context, userID string, filter model.TaskFilter) ([]model.Task, int, error) {
	whereParts := []string{"user_id = $1"}
	args := []any{userID}
	argPos := 2

	if filter.Status != "" {
		whereParts = append(whereParts, fmt.Sprintf("status = $%d", argPos))
		args = append(args, string(filter.Status))
		argPos++
	}
	if filter.Priority != "" {
		whereParts = append(whereParts, fmt.Sprintf("priority = $%d", argPos))
		args = append(args, string(filter.Priority))
		argPos++
	}
	if filter.Search != "" {
		whereParts = append(whereParts, fmt.Sprintf("(title ILIKE $%d OR description ILIKE $%d)", argPos, argPos))
		args = append(args, "%"+filter.Search+"%")
		argPos++
	}

	whereClause := strings.Join(whereParts, " AND ")

	sortCol, ok := allowedSortColumns[filter.SortBy]
	if !ok {
		sortCol = "created_at"
	}
	sortDir := "DESC"
	if strings.EqualFold(filter.SortOrder, "asc") {
		sortDir = "ASC"
	}

	var total int
	countQuery := "SELECT COUNT(*) FROM tasks WHERE " + whereClause
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count tasks: %w", err)
	}

	offset := (filter.Page - 1) * filter.Limit
	listQuery := fmt.Sprintf(`
SELECT id::text, user_id::text, title, description, status, priority, due_date, created_at, updated_at
FROM tasks
WHERE %s
ORDER BY %s %s, id ASC
LIMIT $%d OFFSET $%d`,
		whereClause, sortCol, sortDir, argPos, argPos+1,
	)
	listArgs := append(args, filter.Limit, offset)

	rows, err := r.pool.Query(ctx, listQuery, listArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("list tasks: %w", err)
	}
	defer rows.Close()

	tasks := make([]model.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan task: %w", err)
		}
		tasks = append(tasks, task)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate tasks: %w", err)
	}

	return tasks, total, nil
}

// Update replaces a task owned by userID and returns the updated record.
func (r *PostgresTaskRepository) Update(ctx context.Context, userID, taskID string, input model.UpdateTaskInput) (model.Task, error) {
	task, err := scanTask(r.pool.QueryRow(
		ctx,
		updateTaskQuery,
		taskID,
		userID,
		input.Title,
		input.Description,
		string(input.Status),
		string(input.Priority),
		input.DueDate,
	))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return model.Task{}, model.ErrNotFound
		}
		return model.Task{}, fmt.Errorf("update task: %w", err)
	}
	return task, nil
}

// Delete removes a task owned by userID.
func (r *PostgresTaskRepository) Delete(ctx context.Context, userID, taskID string) error {
	tag, err := r.pool.Exec(ctx, deleteTaskQuery, taskID, userID)
	if err != nil {
		return fmt.Errorf("delete task: %w", err)
	}
	if tag.RowsAffected() == 0 {
		return model.ErrNotFound
	}
	return nil
}

func scanTask(row pgx.Row) (model.Task, error) {
	var (
		task     model.Task
		status   string
		priority string
	)
	err := row.Scan(
		&task.ID,
		&task.UserID,
		&task.Title,
		&task.Description,
		&status,
		&priority,
		&task.DueDate,
		&task.CreatedAt,
		&task.UpdatedAt,
	)
	if err != nil {
		return model.Task{}, err
	}
	task.Status = model.TaskStatus(status)
	task.Priority = model.TaskPriority(priority)
	return task, nil
}
