package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/validator"
)

type stubTaskRepo struct {
	tasks  map[string]model.Task
	nextID int
}

func newStubTaskRepo() *stubTaskRepo {
	return &stubTaskRepo{tasks: make(map[string]model.Task)}
}

func (r *stubTaskRepo) Create(_ context.Context, userID string, input model.CreateTaskInput) (model.Task, error) {
	r.nextID++
	id := fmt.Sprintf("00000000-0000-0000-0000-%012d", r.nextID)
	now := time.Now().UTC()
	task := model.Task{
		ID:          id,
		UserID:      userID,
		Title:       input.Title,
		Description: input.Description,
		Status:      input.Status,
		Priority:    input.Priority,
		DueDate:     input.DueDate,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	r.tasks[id] = task
	return task, nil
}

func (r *stubTaskRepo) GetByID(_ context.Context, userID, taskID string) (model.Task, error) {
	t, ok := r.tasks[taskID]
	if !ok || t.UserID != userID {
		return model.Task{}, model.ErrNotFound
	}
	return t, nil
}

func (r *stubTaskRepo) List(_ context.Context, userID string, filter model.TaskFilter) ([]model.Task, int, error) {
	var matched []model.Task
	for _, t := range r.tasks {
		if t.UserID != userID {
			continue
		}
		if filter.Status != "" && t.Status != filter.Status {
			continue
		}
		if filter.Priority != "" && t.Priority != filter.Priority {
			continue
		}
		matched = append(matched, t)
	}
	total := len(matched)
	start := (filter.Page - 1) * filter.Limit
	if start >= total {
		return []model.Task{}, total, nil
	}
	end := start + filter.Limit
	if end > total {
		end = total
	}
	return matched[start:end], total, nil
}

func (r *stubTaskRepo) Update(_ context.Context, userID, taskID string, input model.UpdateTaskInput) (model.Task, error) {
	t, ok := r.tasks[taskID]
	if !ok || t.UserID != userID {
		return model.Task{}, model.ErrNotFound
	}
	t.Title = input.Title
	t.Description = input.Description
	t.Status = input.Status
	t.Priority = input.Priority
	t.DueDate = input.DueDate
	t.UpdatedAt = time.Now().UTC()
	r.tasks[taskID] = t
	return t, nil
}

func (r *stubTaskRepo) Delete(_ context.Context, userID, taskID string) error {
	t, ok := r.tasks[taskID]
	if !ok || t.UserID != userID {
		return model.ErrNotFound
	}
	delete(r.tasks, taskID)
	return nil
}

func TestTaskServiceCRUDAndIsolation(t *testing.T) {
	svc := NewTaskService(newStubTaskRepo())
	ctx := context.Background()
	userA := "550e8400-e29b-41d4-a716-446655440001"
	userB := "550e8400-e29b-41d4-a716-446655440002"

	// Create defaults status=todo and priority=medium.
	created, err := svc.Create(ctx, userA, model.CreateTaskInput{Title: "  Ship API  "})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.Title != "Ship API" || created.Status != model.TaskStatusTodo || created.Priority != model.TaskPriorityMedium {
		t.Fatalf("unexpected created task: %+v", created)
	}

	// User B cannot get, update, or delete User A's task.
	if _, err := svc.GetByID(ctx, userB, created.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("cross-user GetByID error = %v, want ErrNotFound", err)
	}
	if err := svc.Delete(ctx, userB, created.ID); !errors.Is(err, model.ErrNotFound) {
		t.Fatalf("cross-user Delete error = %v, want ErrNotFound", err)
	}

	// Update succeeds for owner.
	updated, err := svc.Update(ctx, userA, created.ID, model.UpdateTaskInput{
		Title:    "Shipped API",
		Status:   model.TaskStatusDone,
		Priority: model.TaskPriorityHigh,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.Status != model.TaskStatusDone || updated.Priority != model.TaskPriorityHigh {
		t.Fatalf("unexpected updated task: %+v", updated)
	}

	// List pagination metadata.
	listRes, err := svc.List(ctx, userA, model.TaskFilter{Page: 1, Limit: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if listRes.Total != 1 || listRes.TotalPages != 1 || len(listRes.Tasks) != 1 {
		t.Fatalf("unexpected list result: %+v", listRes)
	}

	// Invalid task ID returns validation error.
	if _, err := svc.GetByID(ctx, userA, "bad-id"); !errors.As(err, &validator.ValidationError{}) {
		t.Fatalf("invalid id error = %v, want ValidationError", err)
	}
}
