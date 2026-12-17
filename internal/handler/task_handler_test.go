package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/service"
)

type memTaskRepo struct {
	tasks  map[string]model.Task
	nextID int
}

func newMemTaskRepo() *memTaskRepo {
	return &memTaskRepo{tasks: make(map[string]model.Task)}
}

func (r *memTaskRepo) Create(_ context.Context, userID string, input model.CreateTaskInput) (model.Task, error) {
	r.nextID++
	id := fmt.Sprintf("11111111-1111-1111-1111-%012d", r.nextID)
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

func (r *memTaskRepo) GetByID(_ context.Context, userID, taskID string) (model.Task, error) {
	t, ok := r.tasks[taskID]
	if !ok || t.UserID != userID {
		return model.Task{}, model.ErrNotFound
	}
	return t, nil
}

func (r *memTaskRepo) List(_ context.Context, userID string, filter model.TaskFilter) ([]model.Task, int, error) {
	var out []model.Task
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
		out = append(out, t)
	}
	return out, len(out), nil
}

func (r *memTaskRepo) Update(_ context.Context, userID, taskID string, input model.UpdateTaskInput) (model.Task, error) {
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

func (r *memTaskRepo) Delete(_ context.Context, userID, taskID string) error {
	t, ok := r.tasks[taskID]
	if !ok || t.UserID != userID {
		return model.ErrNotFound
	}
	delete(r.tasks, taskID)
	return nil
}

func TestTaskEndpoints(t *testing.T) {
	tm, err := service.NewTokenManager("task-handler-secret", time.Hour)
	if err != nil {
		t.Fatalf("NewTokenManager() error = %v", err)
	}
	taskSvc := service.NewTaskService(newMemTaskRepo())
	router := NewRouterWithDeps(testLogger(), RouterDeps{
		Tasks:  taskSvc,
		Tokens: tm,
	})

	tokenA, _ := tm.Generate(model.User{ID: "550e8400-e29b-41d4-a716-446655440001", Email: "a@example.com"})
	tokenB, _ := tm.Generate(model.User{ID: "550e8400-e29b-41d4-a716-446655440002", Email: "b@example.com"})

	// 1. Unauthenticated request returns 401.
	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", rec.Code)
	}

	// 2. Create task (201).
	req = httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewBufferString(`{"title":"Write docs","priority":"high"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokenA)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201 (body: %s)", rec.Code, rec.Body.String())
	}
	var createdEnv struct {
		Message string     `json:"message"`
		Data    model.Task `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &createdEnv); err != nil {
		t.Fatalf("decode task: %v", err)
	}
	created := createdEnv.Data
	if createdEnv.Message != "task created successfully" {
		t.Fatalf("create message = %q, want task created successfully", createdEnv.Message)
	}

	// 3. List tasks with filter (200).
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tasks?priority=high", nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want 200", rec.Code)
	}
	var listEnv struct {
		Message string               `json:"message"`
		Data    model.TaskListResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listEnv); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	listRes := listEnv.Data
	if listEnv.Message != "tasks retrieved successfully" || listRes.Total != 1 || len(listRes.Tasks) != 1 {
		t.Fatalf("unexpected list: %+v", listEnv)
	}

	// 4. Cross-user GET returns 404.
	req = httptest.NewRequest(http.MethodGet, "/api/v1/tasks/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+tokenB)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross-user get status = %d, want 404", rec.Code)
	}

	// 5. Update task (200).
	req = httptest.NewRequest(http.MethodPut, "/api/v1/tasks/"+created.ID, bytes.NewBufferString(`{"title":"Write full docs","status":"done","priority":"medium"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tokenA)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("update status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}

	// 6. Delete task (200) and subsequent GET returns 404.
	req = httptest.NewRequest(http.MethodDelete, "/api/v1/tasks/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("delete status = %d, want 200", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/tasks/"+created.ID, nil)
	req.Header.Set("Authorization", "Bearer "+tokenA)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("deleted get status = %d, want 404", rec.Code)
	}
}
