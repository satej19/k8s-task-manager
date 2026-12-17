# k8s-task-manager

Task management REST API written in Go. The process serves health checks, opens a PostgreSQL pool, and applies SQL migrations before it listens. Authentication and task routes are not implemented yet.

## Architecture

Requests enter through Gin in `cmd/api`. That process loads configuration, connects to PostgreSQL, applies migrations, and then serves HTTP. Handlers translate HTTP into use cases. Services will own business rules. Repositories will use the pool in `internal/database`. `slog` writes structured logs.

```
cmd/api                 process entrypoint, pool, migrations, graceful shutdown
internal/handler        HTTP routing and JSON responses
internal/middleware     request id, access log, panic recovery
internal/config         environment configuration
internal/database       pgx pool, transactions, migration runner
migrations              versioned SQL embedded in the binary
internal/service        application use cases (next phases)
internal/repository     persistence (next phases)
internal/model          domain types (next phases)
internal/validator      request validation (next phases)
```

Dependencies are constructed in `cmd/api` and passed inward.

## Project structure

```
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

Requires Go 1.25 and PostgreSQL 14 or newer. `gen_random_uuid()` comes from the server, so pgcrypto is not required.

```bash
go mod download
go test ./...
go build -o bin/api ./cmd/api
```

## Environment variables

Copy `.env.example` and export the values in your shell. The process does not load `.env` files itself.

| Variable | Default | Purpose |
|---|---|---|
| `APP_ENV` | `development` | `development`, `test`, or `production` |
| `HTTP_ADDR` | `:8080` | Listen address |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `DATABASE_URL` | required | PostgreSQL URL. The password is not written to logs. |
| `DB_MAX_CONNS` | `10` | Pool size, from 1 to 100 |
| `DB_MIN_CONNS` | `1` | Idle connections kept open, from 0 to `DB_MAX_CONNS` |
| `DB_MAX_CONN_LIFETIME` | `30m` | Maximum age of a pooled connection |
| `DB_MAX_CONN_IDLE_TIME` | `5m` | Maximum idle time of a pooled connection |
| `DB_CONNECT_TIMEOUT` | `5s` | How long startup waits for the first connection |

`development` and `test` log text. `production` logs JSON.

## Database setup

Create a database the API can own:

```sql
CREATE USER task_app WITH PASSWORD 'change-me';
CREATE DATABASE task_manager OWNER task_app;
```

```bash
export DATABASE_URL='postgres://task_app:change-me@localhost:5432/task_manager?sslmode=disable'
```

Migrations run when the process starts, before it listens. Each file in `migrations/` is applied in version order inside a transaction. Applied versions and SHA-256 checksums are stored in `schema_migrations`. Startup fails if an applied file changes or if a recorded version is missing from the binary. The runner takes a Postgres advisory lock so two processes do not migrate at the same time.

### Tables

`users`

| Column | Notes |
|---|---|
| `id` | UUID primary key, `gen_random_uuid()` |
| `email` | unique case-insensitively |
| `password_hash` | stored for a later authentication phase |
| `created_at`, `updated_at` | `updated_at` is set by a trigger |

`tasks`

| Column | Notes |
|---|---|
| `id` | UUID primary key |
| `user_id` | foreign key to `users`, `ON DELETE CASCADE` |
| `title` | 1–200 characters |
| `description` | up to 5000 characters, default empty |
| `status` | `todo`, `in_progress`, or `done` |
| `priority` | `low`, `medium`, or `high` |
| `due_date` | optional timestamp |
| `created_at`, `updated_at` | `updated_at` is set by a trigger |

Indexes cover `tasks.user_id`, `(user_id, status)`, `(user_id, due_date)`, and `(user_id, created_at DESC)`.

## Run

```bash
go run ./cmd/api
```

```bash
curl -sS localhost:8080/healthz
curl -sS localhost:8080/readyz
```

`GET /healthz` reports that the process is alive and does not check PostgreSQL.

`GET /readyz` pings the pool. The internal error stays in the log.

```json
{"status":"ok"}
```

```json
{"status":"ready","checks":[{"name":"postgres","status":"up"}]}
```

Unknown routes:

```json
{"error":{"code":"not_found","message":"route not found"}}
```

Stop the process with Ctrl+C. The server stops accepting connections, waits up to 10 seconds for in-flight requests, and then closes the pool.

## Testing

```bash
go test ./...
```

Unit tests always run. The database integration test skips unless `TEST_DATABASE_URL` is set. It creates a private schema and drops it afterward.

```bash
TEST_DATABASE_URL='postgres://task_app:change-me@localhost:5432/task_manager?sslmode=disable' go test ./...
```

`tests/` is reserved for later end-to-end tests.

## Not implemented yet

- Registration, login, bcrypt, and JWT
- Task CRUD, filtering, sorting, and pagination
- Request-body validation

Authentication and task routes are not served yet.
