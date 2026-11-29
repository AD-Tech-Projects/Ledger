# Project Context

Ledger — a financial system in Go built around a double-entry bookkeeping ledger, with multi-asset wallets and financial operations (deposits, withdrawals, transfers, yields, fees, reserves, holds and reversals). This document centralizes the technical information an agent needs to work on the project.

Project-wide references:

- [`docs/project-overview.md`](../docs/project-overview.md) (English) and [`docs/project-overview.pt-br.md`](../docs/project-overview.pt-br.md) (Portuguese) — purpose, domain concepts, implemented and planned features, and the feature checklist.
- [`docs/chart-of-accounts.md`](../docs/chart-of-accounts.md) (English) and [`docs/chart-of-accounts.pt-br.md`](../docs/chart-of-accounts.pt-br.md) (Portuguese) — initial chart of accounts, code ranges and posting of each operation.
- [`README.md`](../README.md) — how to run the project.
- [`packages/domain/doc.go`](../packages/domain/doc.go) — meaning of each domain entity (`go doc ./packages/domain`).
- [`packages/api/doc.go`](../packages/api/doc.go) — HTTP routes, request fields, transaction rules, ledger posting and error codes (`go doc ./packages/api`).

### Documentation Languages (Hard Rule)

Every document in `docs/` has two versions: English (`<name>.md`) and Portuguese (`<name>.pt-br.md`).

- **Whenever one version is changed, all the other versions of the same document must be updated in the same change**, including the checklist marks (`[x]`/`[ ]`), tables, section numbers and links. A change to a single version is incomplete.
- The versions must have the same content and structure, and each one must link to the other at the top.
- Links between documents point to the same language (`.pt-br.md` links to `.pt-br.md`). Heading anchors differ between languages, so update the links when a heading changes.
- Names of entities, constants, fields, functions and files are not translated.
- A new document must be created in both languages.

---

## System Overview

### Main Technologies

| Technology            | Role                                                        |
| --------------------- | ----------------------------------------------------------- |
| **Go**                | Language and runtime (version in `go.mod`)                  |
| **Gin**               | HTTP framework                                              |
| **GORM**              | ORM — PostgreSQL driver                                     |
| **PostgreSQL**        | Relational (SQL) database                                   |
| **Atlas**             | Versioned migrations generated from the GORM models         |
| **Go-Libs/logger**    | Shared logging library (`github.com/AD-Tech-Projects/Go-Libs`) |
| **Redis**             | Cache — provisioned in `docker-compose.yml`, not used yet   |

## Execution

Full reference: [`README.md`](../README.md)

### Quick Start

```shell
cp .env.local .env
docker compose up -d database
make tidy
make migrate-apply
make run
```

Register the supported assets and the initial chart of accounts with `make seed` (after `make migrate-apply`).

### Useful Commands

| Command                              | Purpose                                                        |
| ------------------------------------ | -------------------------------------------------------------- |
| `make run`                           | Run the application (`go run ./main.go`)                       |
| `make build`                         | Build the binary into `out/app`                                |
| `make test`                          | Run all tests (`go test -v ./...`)                             |
| `make test-coverage`                 | Generate `coverage.out` and open the HTML report               |
| `make migrate-create name=<name>`    | Generate a migration from the GORM models (`atlas migrate diff`) |
| `make migrate-hash`                  | Recompute `migrations/atlas.sum` after a manual migration edit |
| `make migrate-apply`                 | Apply the migrations to the database configured in `.env`      |
| `make seed`                          | Seed the supported assets, their USD reference prices and the initial chart of accounts (`seeds/`) |
| `gofmt -l .` / `go vet ./...`        | Formatting and static checks                                   |

`DB_*` variables exported in the shell take precedence over `.env` for `docker compose` and for the application (`godotenv` does not override them). Only `make` reads `.env` directly.

---

## Go Architecture

Architecture rules, layer definitions, naming conventions, and code quality hard rules are defined in [`architecture-flow-and-code-style.rule.md`](./rules/architecture-flow-and-code-style.rule.md).

The mandatory execution order is: `api (routes) → handlers → services → repositories`. Handlers live in `packages/handlers` and the wiring in `packages/container`.

### Go Usage Patterns

- Build dependencies explicitly with constructors (`NewXService`, `NewXHandler`) and wire them in `packages/container` (composition root, no DI framework). `main.go` builds the `container.Container` once from the database connection; `API()` returns the handlers of the router and `Consumers()` the future queue consumers, both lazily built once (`sync.OnceValue`) over the same repositories and services.
- Pass `context.Context` as the first parameter of every service and repository method that does IO.
- Canonicalize every identifier received (`helpers.CanonicalUUID`) before comparing or locking it, and reject control characters in free text (`helpers.IsCleanText`). `500` responses carry a generic text (`writeInternalServerError`); the real error is only logged and no 4xx may carry a database error. Never log personal or banking data (see `packages/api/log_masking.go`).
- Return errors instead of panicking. Wrap them with `fmt.Errorf("...: %w", err)` and compare with `errors.Is` / `errors.As`.
- Services expose sentinel errors (`ErrInvalidTransaction`, `ErrWalletNotFound`, `ErrTransactionFailed`, `ErrOwnerAlreadyExists`, `ErrLedgerNotConfigured`); handlers map them to HTTP status codes (400, 404, 409, 422, 500). Unique violations are exposed by the repositories as `repositories.ErrDuplicatedKey`, so services never import the database driver.
- Database transactions are opened in the service with `repository.Transaction(ctx, func(tx *gorm.DB) error { ... })`, and every repository used inside it is rebound with `WithDB(tx)`.
- Rows that must not change concurrently are locked with the `repositories.ForUpdate[M]()` query option, always in the same (sorted) order.
- Associations are joined through typed values, never strings. Each model declares the associations that can be joined in a `<Model>Associations` variable next to the model (e.g. `models.WalletAssociations.Asset`, of type `repositories.Association[WalletModel, AssetModel]`), built with `repositories.MustAssociation[M, T]("Field")`. `repositories.Join(models.WalletAssociations.Asset)` only accepts associations of the repository model, so joining an association of another model is a compile error. Chained associations use `repositories.Nested` (e.g. `repositories.Nested(models.TransactionAssociations.SourceWallet, models.WalletAssociations.Owner)`). Only pointer (belongs-to) fields can be declared, since GORM `Joins` does not load has-many associations.
- `MustAssociation` checks by reflection that the model has the field with type `*T` and panics otherwise. It is the only accepted panic: the declarations run when the `models` package is loaded, so a wrong declaration fails on startup and on `go test ./...`, never during a query.
- Every completed transaction is posted to the ledger in the same database transaction (`LedgerService`: `ledger_operations.go` builds the entries, `validateLedgerEntries` checks that debits equal credits per asset).
- Monetary amounts are `int64` in the smallest unit of the asset — never floats, and amounts of different assets are never combined.
- The OpenAPI specification is built at startup (`packages/api/openapi.go`) from the `handlers.RouteDocs` of each route and, by reflection, from the request structs and domain entities. Every route is registered with its docs (`documentedRoutes.handle`). Constants of documented enumerations are listed in `openAPIEnums`. The Swagger UI (`/docs`) is only registered when `APP_ENV` is exactly `dev`.
- Read environment variables only at startup (`main.go`, `database/connection.go`), never inside services.

---

## Infrastructure

| Path                  | Purpose                                                         |
| --------------------- | --------------------------------------------------------------- |
| `docker-compose.yml`  | Local services: `database` (PostgreSQL) and `cache` (Redis)     |
| `atlas.hcl`           | Atlas configuration (`gorm` env, dev database in a temporary container) |
| `packages/container`  | Composition root: repositories, services, API handlers and consumers, shared by the entry points |
| `loader/main.go`      | Exports the GORM models schema for Atlas — every new model must be registered here |
| `migrations/`         | Versioned SQL migrations and `atlas.sum`                        |
| `seeds/`              | SQL scripts to seed database                                    |
| `.vscode/launch.json` | **Go: Debug** configuration                                     |

### Docker

- Local development uses `docker-compose.yml` at the project root.
- Atlas needs Docker running to generate migrations (it diffs against a temporary Postgres container).
- The database is dedicated to the Ledger: Atlas refuses to apply migrations to a database with tables from other projects.
