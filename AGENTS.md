# AGENTS.md

This file is the working guide for coding agents in the TradeNest repository.
Read it before changing code.

## Project Summary

TradeNest is a Go web service for recording and reviewing stock trades. The
planned product includes trade journaling, performance statistics, drawdown
analysis, and AI-assisted review. The current repository is a small runnable
HTTP service foundation.

- Go 1.27.3
- Cobra for the command-line entry point
- TOML configuration with `.env` and `TRADENEST_` environment overrides
- Standard-library `net/http` for routing and serving the optional frontend
- `log/slog` for structured JSON logs

## Repository Map

- `cmd/main.go`: Cobra commands, signal handling, logging, and server startup.
- `internal/config/`: TOML and environment loading, duration parsing, and
  validation.
- `internal/app/`: application assembly and lifecycle delegation.
- `internal/server/router.go`: health endpoint, optional static frontend, SPA
  fallback, security headers, request logging, and panic recovery.
- `internal/server/group.go`: listener creation, HTTP serving, and graceful
  shutdown.
- `configs/config.toml`: default local server configuration.
- `Makefile`: common build, test, run, and formatting commands.

Keep responsibilities in their existing packages. Put configuration rules in
`internal/config`, HTTP behavior in `internal/server`, and dependency wiring in
`internal/app` or `cmd`.

## Module Layout

Follow the same layout for business modules under `internal/module/<name>/`
as in `user`, `trade`, and `market`.

- Define the `Service` interface, shared errors, and service input and result
  types in the module root's `service.go`. Define DAO interfaces in `dao.go`.
  Keep the root package independent of the implementation subpackages.
- Put persistence models in `model/` and database operations and migrations
  in `dao/`. DAO constructors return the module's DAO interfaces.
- Define a focused `<Model>DAO` interface for each persisted model. Put its
  private implementation and `New<Model>Dao` constructor in `dao/<model>.go`.
  Keep migration and initialization entry points in `dao/dao.go`.
- Embed `*db.BaseDAO[model.<Model>, model.<Filter>]` and define typed
  `db.F[T]` filters beside the models. Reuse common CRUD methods and
  `db.Option` helpers. Keep custom joins, upserts, and multi-table operations
  in the owning DAO. Use `BaseDAO.Transaction` for atomic writes and pass
  the transaction connection to every participating DAO.
- Put business logic and external provider clients in `service/`. Define the
  implementation and `New(do.Injector) (<name>.Service, error)` in
  `service/service.go`. Resolve dependencies there and use DAO interfaces for
  persistence. Keep tests alongside the implementation they cover.
- Register service constructors with `do.Provide` in `internal/app`. Resolve
  the module's `Service` interface for routes and background jobs. Transport
  handlers accept this interface so tests can inject a mock.
- Keep `//go:generate mockgen` directives with the interfaces. After changing
  a contract, run `go generate ./internal/module/<name>` with `mockgen` on
  PATH. Include the generated `service_mock.go` and `dao_mock.go` in the
  module root and never edit them by hand.

## Development Commands

```bash
go mod tidy
make fmt
make test
make build
make run
```

The service starts at `http://127.0.0.1:8080` by default. Its health check is
`GET /healthz`. To use a frontend build, set `TRADENEST_WEB_STATIC_DIR` to a
directory containing `index.html`.

Run focused tests while iterating, then run the full suite before finishing:

```bash
go test ./internal/config
go test ./internal/server
go test ./...
```

## Go Conventions

- Run `gofmt` on every changed Go file. `make fmt` formats `cmd` and `internal`.
- Prefer standard-library types and existing dependencies before adding a new
  package.
- Return contextual errors with `%w` and preserve errors for callers to inspect.
- Pass `context.Context` through long-running operations and honor cancellation.
- Keep exported APIs small and document new exported identifiers when needed.
- Use table-driven tests for related validation or HTTP cases.
- Use `t.TempDir()` for filesystem fixtures. Do not rely on the developer's
  working directory or machine-specific files.

## Configuration Contract

The default configuration file is `configs/config.toml`. Environment variables
use the `TRADENEST_` prefix, followed by the nested field names, for example
`TRADENEST_SERVER_PORT`, `TRADENEST_SERVER_SHUTDOWN_TIMEOUT`, and
`TRADENEST_WEB_STATIC_DIR`.

Configuration loading must continue to validate the host, port, positive
shutdown timeout, and supported log levels. Preserve the precedence in
`internal/config.Load`: TOML, `.env`, then the process environment.

## HTTP Behavior And Invariants

- Keep `GET /healthz` available even when no static frontend is configured.
- The static handler must require a regular `index.html` file when a web
  directory is configured.
- Preserve SPA fallback for application routes and return 404 for missing
  `assets/` files.
- Keep the security headers, request logging, and panic recovery middleware in
  the request path.
- Preserve graceful shutdown and its configured timeout. Treat an unexpected
  server stop as an error.
- Do not introduce handlers that expose local files outside the configured
  static directory.

## Change And Verification Guidelines

- Add or update tests with behavior changes, especially for config precedence,
  validation, routing, static-file fallback, and shutdown behavior.
- Keep user-facing documentation in `README.md` aligned with commands,
  configuration names, and service endpoints.
- Do not commit `.env`, local data, compiled binaries, coverage output, or
  frontend dependency/build directories.
- Avoid unrelated refactors and generated-file churn.

## Definition Of Done

A change is complete when it follows the package boundaries above, includes
focused regression coverage where behavior changed, is formatted, and passes
`go test ./...` and `go build ./...`.
