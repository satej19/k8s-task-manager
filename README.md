# k8s-task-manager

Production-oriented Task Management REST API written in Go using Gin, PostgreSQL (`pgx`), JWT authentication, `bcrypt` password hashing, and `slog` structured logging.

## Architecture

The application follows clean architecture with dependency injection from `cmd/api/main.go` inward:

```text
cmd/api                 process entrypoint, config, pool, migrations, graceful shutdown
internal/handler        HTTP routing, request binding, JSON responses, centralized error mapping
internal/middleware     request id, access logging, panic recovery, JWT auth, error response helpers
internal/service        business logic, authorization scoping, JWT token management
internal/repository     PostgreSQL persistence with parameterized pgx queries
internal/model          domain models and sentinel errors
internal/validator      shared request and domain input validation
internal/database       pgxpool setup, transaction helper, embedded SQL migration runner
internal/config         environment-based configuration and validation
migrations              versioned SQL embedded in the binary
tests                   end-to-end integration tests against PostgreSQL
```

## Project Structure

```text
cmd/api/main.go
internal/config/
internal/database/
internal/handler/
internal/middleware/
internal/model/
internal/repository/
internal/service/
internal/validator/
migrations/
tests/
```

## Setup

Requires Go 1.25+ and PostgreSQL 14+ (`gen_random_uuid()` is built into PostgreSQL 13+).

```bash
go mod download
go test -race ./...
go build -o bin/api ./cmd/api
```

## Environment Variables

Copy `.env.example` and export the variables in your shell (the binary reads directly from the process environment):

| Variable | Default | Purpose |
|---|---|---|
| `APP_ENV` | `development` | `development`, `test`, or `production` |
| `HTTP_ADDR` | `:8080` | HTTP listen address |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `DATABASE_URL` | required | PostgreSQL connection URL (credentials are never logged) |
| `DB_MAX_CONNS` | `10` | Pool max connections (`1`–`100`) |
| `DB_MIN_CONNS` | `1` | Pool min idle connections (`0`–`DB_MAX_CONNS`) |
| `DB_MAX_CONN_LIFETIME` | `30m` | Maximum connection lifetime |
| `DB_MAX_CONN_IDLE_TIME` | `5m` | Maximum idle connection time |
| `DB_CONNECT_TIMEOUT` | `5s` | Startup connection timeout |
| `JWT_SECRET` | required | HMAC-SHA256 signing secret (min 32 chars in `production`) |
| `JWT_TTL` | `24h` | JWT expiration duration |

`development` and `test` emit text logs; `production` emits JSON logs.

## Database Setup

```sql
CREATE USER task_app WITH PASSWORD 'change-me';
CREATE DATABASE task_manager OWNER task_app;
```

```bash
export DATABASE_URL='postgres://task_app:change-me@localhost:5432/task_manager?sslmode=disable'
export JWT_SECRET='replace-with-a-32-byte-random-secret'
```

Migrations in `migrations/` run automatically on startup before the HTTP server begins listening.

## API Documentation

### Health
- `GET /healthz` — Liveness probe (`200 OK`)
- `GET /readyz` — Readiness probe checking PostgreSQL connectivity (`200 OK` or `503 Service Unavailable`)

### Authentication
- `POST /api/v1/auth/register` — Register a user (`201 Created`, `400`, `409`)
- `POST /api/v1/auth/login` — Authenticate and receive a JWT (`200 OK`, `400`, `401`)

### Tasks (Requires `Authorization: Bearer <token>`)
Users can only read, update, and delete their own tasks.

- `POST /api/v1/tasks` — Create a task (`status` defaults to `todo`, `priority` defaults to `medium`)
- `GET /api/v1/tasks` — List tasks with optional query params:
  - `status`: `todo`, `in_progress`, `done`
  - `priority`: `low`, `medium`, `high`
  - `q`: case-insensitive search across `title` and `description`
  - `page`: page number (default `1`)
  - `limit`: page size (`1`–`100`, default `20`)
  - `sort_by`: `created_at` (default), `updated_at`, `due_date`, `priority`, `status`, `title`
  - `sort_order`: `desc` (default), `asc`
- `GET /api/v1/tasks/:id` — Get a task by UUID (`200 OK`, `400`, `404`)
- `PUT /api/v1/tasks/:id` — Update a task (`200 OK`, `400`, `404`)
- `DELETE /api/v1/tasks/:id` — Delete a task (`204 No Content`, `400`, `404`)

### Example Requests & Responses

Register:
```bash
curl -s -X POST http://localhost:8080/api/v1/auth/register \
  -H "Content-Type: application/json" \
  -d '{"email":"alice@example.com","password":"strongpassword123"}'
```

Response (`201 Created`):
```json
{
  "user": {
    "id": "550e8400-e29b-41d4-a716-446655440000",
    "email": "alice@example.com",
    "created_at": "2026-12-17T09:00:00Z",
    "updated_at": "2026-12-17T09:00:00Z"
  },
  "token": "<jwt-token>"
}
```

Create task:
```bash
curl -s -X POST http://localhost:8080/api/v1/tasks \
  -H "Authorization: Bearer <jwt-token>" \
  -H "Content-Type: application/json" \
  -d '{"title":"Deploy API","description":"Prepare container image","priority":"high"}'
```

Response (`201 Created`):
```json
{
  "id": "11111111-1111-1111-1111-111111111111",
  "user_id": "550e8400-e29b-41d4-a716-446655440000",
  "title": "Deploy API",
  "description": "Prepare container image",
  "status": "todo",
  "priority": "high",
  "due_date": null,
  "created_at": "2026-12-17T09:01:00Z",
  "updated_at": "2026-12-17T09:01:00Z"
}
```

List tasks:
```bash
curl -s "http://localhost:8080/api/v1/tasks?status=todo&priority=high&page=1&limit=10" \
  -H "Authorization: Bearer <jwt-token>"
```

Error response format:
```json
{
  "error": {
    "code": "validation_error",
    "message": "title must be between 1 and 200 characters"
  }
}
```

## Testing

Run all unit tests with race detection:
```bash
go test -race ./...
```

Run static analysis:
```bash
go vet ./...
```

Run PostgreSQL integration tests (requires a running PostgreSQL instance):
```bash
TEST_DATABASE_URL='postgres://task_app:change-me@localhost:5432/task_manager?sslmode=disable' \
  go test -race -v ./internal/database/... ./tests/...
```
