// Package validator provides request and domain input validation helpers.
package validator

import (
	"net/mail"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/satej19/k8s-task-manager/internal/model"
)

const (
	minPasswordBytes   = 8
	maxPasswordBytes   = 72
	maxEmailLength     = 320
	maxTitleLength     = 200
	maxDescLength      = 5000
	DefaultPage        = 1
	DefaultLimit       = 20
	MaxLimit           = 100
	DefaultSortBy      = "created_at"
	DefaultSortOrder   = "desc"
)

var uuidRegex = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// ValidationError represents an input validation failure.
type ValidationError struct {
	Message string
}

func (e ValidationError) Error() string {
	return e.Message
}

// ValidateUUID checks that s is a valid UUID string.
func ValidateUUID(s, field string) error {
	if !uuidRegex.MatchString(strings.TrimSpace(s)) {
		return ValidationError{Message: field + " must be a valid UUID"}
	}
	return nil
}

// ValidateEmail normalizes and validates an email address.
func ValidateEmail(raw string) (string, error) {
	trimmed := strings.ToLower(strings.TrimSpace(raw))
	if len(trimmed) < 3 || len(trimmed) > maxEmailLength {
		return "", ValidationError{Message: "email must be between 3 and 320 characters"}
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed || !strings.Contains(trimmed, ".") {
		return "", ValidationError{Message: "email must be a valid email address"}
	}
	return trimmed, nil
}

// ValidatePassword checks password byte length for bcrypt compatibility.
func ValidatePassword(password string) error {
	if len(password) < minPasswordBytes {
		return ValidationError{Message: "password must be at least 8 characters"}
	}
	if len(password) > maxPasswordBytes {
		return ValidationError{Message: "password must be at most 72 bytes"}
	}
	return nil
}

// ValidateTaskTitle trims and validates a task title.
func ValidateTaskTitle(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	n := utf8.RuneCountInString(trimmed)
	if n < 1 || n > maxTitleLength {
		return "", ValidationError{Message: "title must be between 1 and 200 characters"}
	}
	return trimmed, nil
}

// ValidateTaskDescription validates a task description length.
func ValidateTaskDescription(desc string) error {
	if utf8.RuneCountInString(desc) > maxDescLength {
		return ValidationError{Message: "description must be at most 5000 characters"}
	}
	return nil
}

// ValidateTaskStatus validates a task status, optionally allowing empty string.
func ValidateTaskStatus(raw string, allowEmpty bool) (model.TaskStatus, error) {
	s := strings.TrimSpace(raw)
	if s == "" && allowEmpty {
		return "", nil
	}
	switch model.TaskStatus(s) {
	case model.TaskStatusTodo, model.TaskStatusInProgress, model.TaskStatusDone:
		return model.TaskStatus(s), nil
	default:
		return "", ValidationError{Message: "status must be one of: todo, in_progress, done"}
	}
}

// ValidateTaskPriority validates a task priority, optionally allowing empty string.
func ValidateTaskPriority(raw string, allowEmpty bool) (model.TaskPriority, error) {
	p := strings.TrimSpace(raw)
	if p == "" && allowEmpty {
		return "", nil
	}
	switch model.TaskPriority(p) {
	case model.TaskPriorityLow, model.TaskPriorityMedium, model.TaskPriorityHigh:
		return model.TaskPriority(p), nil
	default:
		return "", ValidationError{Message: "priority must be one of: low, medium, high"}
	}
}

// ValidateTaskFilter normalizes and validates task list filtering, sorting, and pagination.
func ValidateTaskFilter(filter model.TaskFilter) (model.TaskFilter, error) {
	status, err := ValidateTaskStatus(string(filter.Status), true)
	if err != nil {
		return model.TaskFilter{}, err
	}
	priority, err := ValidateTaskPriority(string(filter.Priority), true)
	if err != nil {
		return model.TaskFilter{}, err
	}

	page := filter.Page
	if page == 0 {
		page = DefaultPage
	}
	if page < 1 {
		return model.TaskFilter{}, ValidationError{Message: "page must be at least 1"}
	}

	limit := filter.Limit
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit < 1 || limit > MaxLimit {
		return model.TaskFilter{}, ValidationError{Message: "limit must be between 1 and 100"}
	}

	sortBy := strings.TrimSpace(filter.SortBy)
	if sortBy == "" {
		sortBy = DefaultSortBy
	}
	switch sortBy {
	case "created_at", "updated_at", "due_date", "priority", "status", "title":
	default:
		return model.TaskFilter{}, ValidationError{Message: "sort_by must be one of: created_at, updated_at, due_date, priority, status, title"}
	}

	sortOrder := strings.ToLower(strings.TrimSpace(filter.SortOrder))
	if sortOrder == "" {
		sortOrder = DefaultSortOrder
	}
	switch sortOrder {
	case "asc", "desc":
	default:
		return model.TaskFilter{}, ValidationError{Message: "sort_order must be one of: asc, desc"}
	}

	return model.TaskFilter{
		Status:    status,
		Priority:  priority,
		Search:    strings.TrimSpace(filter.Search),
		Page:      page,
		Limit:     limit,
		SortBy:    sortBy,
		SortOrder: sortOrder,
	}, nil
}
