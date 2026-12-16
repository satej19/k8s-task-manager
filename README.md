# k8s-task-manager

Task management REST API written in Go. This repository currently contains the application skeleton: configuration, structured logging, HTTP server lifecycle, and health endpoints. Authentication, tasks, and PostgreSQL land in later phases.

## Architecture

Requests enter through Gin in `cmd/api`. Handlers translate HTTP into use cases. Services will own business rules. Repositories will persist those use cases in PostgreSQL. Configuration comes from the environment, and `slog` writes structured logs.

```
cmd/api          process entrypoint, server timeouts, graceful shutdown
internal/handler HTTP routing and JSON responses
internal/middleware request id, access log, panic recovery
internal/config  environment configuration
internal/service application use cases (next phases)
internal/repository persistence (next phases)
internal/database PostgreSQL pool (next phase)
internal/model   domain types (next phases)
internal/validator request validation (next phases)
migrations       SQL migrations (next phase)
```

Dependencies are constructed in `cmd/api` and passed inward. Packages under `internal` are not imported by other modules.

## Project structure

```
cmd/api/main.go
internal/config/
internal/handler/
internal/middleware/
internal/database/
internal/model/
internal/repository/
internal/service/
internal/validator/
migrations/
tests/
```

## Setup

Requires Go 1.25.

```bash
go mod download
go test ./...
go build -o bin/api ./cmd/api
```

## Environment variables

Copy `.env.example` and export the values in your shell. The process does not load `.env` files itself.

| Variable   | Default        | Purpose                                      |
|------------|----------------|----------------------------------------------|
| `APP_ENV`  | `development`  | `development`, `test`, or `production`       |
| `HTTP_ADDR`| `:8080`        | Listen address                               |
| `LOG_LEVEL`| `info`         | `debug`, `info`, `warn`, or `error`          |

`development` and `test` log text. `production` logs JSON.

## Run

```bash
go run ./cmd/api
```

```bash
curl -sS localhost:8080/healthz
curl -sS localhost:8080/readyz
```

`GET /healthz` reports that the process is alive. `GET /readyz` runs dependency checks. No checks are registered yet, so readiness returns `200`. A failing check returns `503` and does not include the internal error text.

```json
{"status":"ok"}
```

```json
{"status":"ready"}
```

Unknown routes:

```json
{"error":{"code":"not_found","message":"route not found"}}
```

Stop the process with Ctrl+C. The server stops accepting connections and waits up to 10 seconds for in-flight requests.

## Testing

```bash
go test ./...
```

Unit tests live next to the packages they cover. `tests/` is reserved for later end-to-end tests.

## Not implemented yet

- PostgreSQL pool and SQL migrations
- Registration, login, bcrypt, and JWT
- Task CRUD, filtering, sorting, and pagination
- Request-body validation

Authentication and task routes listed in the product plan are not served yet.
