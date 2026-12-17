package handler

import (
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/satej19/k8s-task-manager/internal/middleware"
	"github.com/satej19/k8s-task-manager/internal/model"
	"github.com/satej19/k8s-task-manager/internal/service"
)

type createTaskRequest struct {
	Title       string     `json:"title" binding:"required"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    string     `json:"priority"`
	DueDate     *time.Time `json:"due_date"`
}

type updateTaskRequest struct {
	Title       string     `json:"title" binding:"required"`
	Description string     `json:"description"`
	Status      string     `json:"status" binding:"required"`
	Priority    string     `json:"priority" binding:"required"`
	DueDate     *time.Time `json:"due_date"`
}

// TaskHandler serves authenticated task CRUD endpoints.
type TaskHandler struct {
	tasks  *service.TaskService
	logger *slog.Logger
}

func newTaskHandler(tasks *service.TaskService, logger *slog.Logger) *TaskHandler {
	return &TaskHandler{
		tasks:  tasks,
		logger: logger,
	}
}

func (h *TaskHandler) create(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var req createTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "bad_request", "invalid request payload")
		return
	}

	task, err := h.tasks.Create(c.Request.Context(), userID, model.CreateTaskInput{
		Title:       req.Title,
		Description: req.Description,
		Status:      model.TaskStatus(req.Status),
		Priority:    model.TaskPriority(req.Priority),
		DueDate:     req.DueDate,
	})
	if err != nil {
		writeServiceError(c, h.logger, "create task", err)
		return
	}

	middleware.WriteSuccess(c, http.StatusCreated, "task created successfully", task)
}

func (h *TaskHandler) list(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	page, ok := parseOptionalIntQuery(c, "page")
	if !ok {
		return
	}
	limit, ok := parseOptionalIntQuery(c, "limit")
	if !ok {
		return
	}

	res, err := h.tasks.List(c.Request.Context(), userID, model.TaskFilter{
		Status:    model.TaskStatus(c.Query("status")),
		Priority:  model.TaskPriority(c.Query("priority")),
		Search:    c.Query("q"),
		Page:      page,
		Limit:     limit,
		SortBy:    c.Query("sort_by"),
		SortOrder: c.Query("sort_order"),
	})
	if err != nil {
		writeServiceError(c, h.logger, "list tasks", err)
		return
	}

	middleware.WriteSuccess(c, http.StatusOK, "tasks retrieved successfully", res)
}

func (h *TaskHandler) getByID(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	task, err := h.tasks.GetByID(c.Request.Context(), userID, c.Param("id"))
	if err != nil {
		writeServiceError(c, h.logger, "get task", err)
		return
	}

	middleware.WriteSuccess(c, http.StatusOK, "task retrieved successfully", task)
}

func (h *TaskHandler) update(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	var req updateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "bad_request", "invalid request payload")
		return
	}

	task, err := h.tasks.Update(c.Request.Context(), userID, c.Param("id"), model.UpdateTaskInput{
		Title:       req.Title,
		Description: req.Description,
		Status:      model.TaskStatus(req.Status),
		Priority:    model.TaskPriority(req.Priority),
		DueDate:     req.DueDate,
	})
	if err != nil {
		writeServiceError(c, h.logger, "update task", err)
		return
	}

	middleware.WriteSuccess(c, http.StatusOK, "task updated successfully", task)
}

func (h *TaskHandler) delete(c *gin.Context) {
	userID, ok := middleware.UserID(c)
	if !ok {
		middleware.WriteError(c, http.StatusUnauthorized, "unauthorized", "authentication required")
		return
	}

	if err := h.tasks.Delete(c.Request.Context(), userID, c.Param("id")); err != nil {
		writeServiceError(c, h.logger, "delete task", err)
		return
	}

	middleware.WriteSuccess(c, http.StatusOK, "task deleted successfully", nil)
}

func parseOptionalIntQuery(c *gin.Context, key string) (int, bool) {
	raw := c.Query(key)
	if raw == "" {
		return 0, true
	}
	v, err := strconv.Atoi(raw)
	if err != nil {
		middleware.WriteError(c, http.StatusBadRequest, "validation_error", key+" must be an integer")
		return 0, false
	}
	return v, true
}
