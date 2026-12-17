package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/satej19/k8s-task-manager/internal/config"
	"github.com/satej19/k8s-task-manager/internal/database"
	"github.com/satej19/k8s-task-manager/internal/handler"
	"github.com/satej19/k8s-task-manager/internal/repository"
	"github.com/satej19/k8s-task-manager/internal/service"
	"github.com/satej19/k8s-task-manager/migrations"
)

const shutdownTimeout = 10 * time.Second

func main() {
	cfg, err := config.Load()
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}
	logger := newLogger(cfg)
	if err := run(cfg, logger); err != nil {
		logger.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

func run(cfg config.Config, logger *slog.Logger) error {
	// slog writes the access log. Release mode stops Gin's debug route printer.
	gin.SetMode(gin.ReleaseMode)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	connectCtx, cancelConnect := context.WithTimeout(ctx, cfg.DBConnectTimeout)
	db, err := database.Connect(connectCtx, cfg)
	cancelConnect()
	if err != nil {
		return err
	}
	defer db.Close()

	applied, err := db.Migrate(ctx, migrations.FS)
	if err != nil {
		return err
	}
	logger.Info("database ready", "target", cfg.DatabaseTarget(), "applied_migrations", applied)

	tokenManager, err := service.NewTokenManager(cfg.JWTSecret, cfg.JWTTTL)
	if err != nil {
		return err
	}
	userRepo := repository.NewPostgresUserRepository(db.Pool())
	authService := service.NewAuthService(userRepo, tokenManager)
	taskRepo := repository.NewPostgresTaskRepository(db.Pool())
	taskService := service.NewTaskService(taskRepo)

	srv := &http.Server{
		Addr: cfg.HTTPAddr,
		Handler: handler.NewRouterWithDeps(logger, handler.RouterDeps{
			Auth:   authService,
			Tasks:  taskService,
			Tokens: tokenManager,
		}, handler.Check{Name: "postgres", Func: db.Ping}),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("http server listening", "addr", cfg.HTTPAddr, "env", cfg.AppEnv)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return err
	}
	logger.Info("http server stopped")
	return nil
}

func newLogger(cfg config.Config) *slog.Logger {
	opts := &slog.HandlerOptions{Level: cfg.SlogLevel()}
	var h slog.Handler
	if cfg.AppEnv == config.EnvDevelopment || cfg.AppEnv == config.EnvTest {
		h = slog.NewTextHandler(os.Stdout, opts)
	} else {
		h = slog.NewJSONHandler(os.Stdout, opts)
	}
	return slog.New(h)
}
