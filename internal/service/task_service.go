package service

import (
	"context"
	"math"

	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/repository"
	"github.com/satej19/k8s-task-manager/internal/validator"
)

// TaskService implements task business rules and user authorization scoping.
type TaskService struct {
	tasks repository.TaskRepository
}

// NewTaskService creates a TaskService.
func NewTaskService(tasks repository.TaskRepository) *TaskService {
	return &TaskService{tasks: tasks}
}

// Create validates and creates a new task for userID.
func (s *TaskService) Create(ctx context.Context, userID string, input model.CreateTaskInput) (model.Task, error) {
	if err := validator.ValidateUUID(userID, "user_id"); err != nil {
		return model.Task{}, err
	}
	title, err := validator.ValidateTaskTitle(input.Title)
	if err != nil {
		return model.Task{}, err
	}
	if err := validator.ValidateTaskDescription(input.Description); err != nil {
		return model.Task{}, err
	}

	status, err := validator.ValidateTaskStatus(string(input.Status), true)
	if err != nil {
		return model.Task{}, err
	}
	if status == "" {
		status = model.TaskStatusTodo
	}

	priority, err := validator.ValidateTaskPriority(string(input.Priority), true)
	if err != nil {
		return model.Task{}, err
	}
	if priority == "" {
		priority = model.TaskPriorityMedium
	}

	return s.tasks.Create(ctx, userID, model.CreateTaskInput{
		Title:       title,
		Description: input.Description,
		Status:      status,
		Priority:    priority,
		DueDate:     input.DueDate,
	})
}

// GetByID fetches a task by ID if it belongs to userID.
func (s *TaskService) GetByID(ctx context.Context, userID, taskID string) (model.Task, error) {
	if err := validator.ValidateUUID(userID, "user_id"); err != nil {
		return model.Task{}, err
	}
	if err := validator.ValidateUUID(taskID, "task_id"); err != nil {
		return model.Task{}, err
	}
	return s.tasks.GetByID(ctx, userID, taskID)
}

// List returns paginated, filtered, and sorted tasks belonging to userID.
func (s *TaskService) List(ctx context.Context, userID string, filter model.TaskFilter) (model.TaskListResult, error) {
	if err := validator.ValidateUUID(userID, "user_id"); err != nil {
		return model.TaskListResult{}, err
	}
	cleanFilter, err := validator.ValidateTaskFilter(filter)
	if err != nil {
		return model.TaskListResult{}, err
	}

	items, total, err := s.tasks.List(ctx, userID, cleanFilter)
	if err != nil {
		return model.TaskListResult{}, err
	}

	totalPages := 0
	if total > 0 {
		totalPages = int(math.Ceil(float64(total) / float64(cleanFilter.Limit)))
	}

	return model.TaskListResult{
		Tasks:      items,
		Total:      total,
		Page:       cleanFilter.Page,
		Limit:      cleanFilter.Limit,
		TotalPages: totalPages,
	}, nil
}

// Update validates and replaces a task belonging to userID.
func (s *TaskService) Update(ctx context.Context, userID, taskID string, input model.UpdateTaskInput) (model.Task, error) {
	if err := validator.ValidateUUID(userID, "user_id"); err != nil {
		return model.Task{}, err
	}
	if err := validator.ValidateUUID(taskID, "task_id"); err != nil {
		return model.Task{}, err
	}
	title, err := validator.ValidateTaskTitle(input.Title)
	if err != nil {
		return model.Task{}, err
	}
	if err := validator.ValidateTaskDescription(input.Description); err != nil {
		return model.Task{}, err
	}
	status, err := validator.ValidateTaskStatus(string(input.Status), false)
	if err != nil {
		return model.Task{}, err
	}
	priority, err := validator.ValidateTaskPriority(string(input.Priority), false)
	if err != nil {
		return model.Task{}, err
	}

	return s.tasks.Update(ctx, userID, taskID, model.UpdateTaskInput{
		Title:       title,
		Description: input.Description,
		Status:      status,
		Priority:    priority,
		DueDate:     input.DueDate,
	})
}

// Delete removes a task belonging to userID.
func (s *TaskService) Delete(ctx context.Context, userID, taskID string) error {
	if err := validator.ValidateUUID(userID, "user_id"); err != nil {
		return err
	}
	if err := validator.ValidateUUID(taskID, "task_id"); err != nil {
		return err
	}
	return s.tasks.Delete(ctx, userID, taskID)
}
