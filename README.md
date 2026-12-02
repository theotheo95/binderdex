# BinderDex

Plan and track Pokémon TCG **master sets** in a physical binder.

Pick a set and a page format (4, 9 or 12 pockets), and BinderDex lays out every printing (normal, holo, reverse holo, …) in set order. Each card gets a fixed pocket, so you never have to shift cards along when you pull a new one.

## Stack

| Layer | Tech |
|---|---|
| API | Go, [chi](https://github.com/go-chi/chi), structured logging (`log/slog`), graceful shutdown |
| Database | PostgreSQL, [pgx](https://github.com/jackc/pgx), [sqlc](https://sqlc.dev) for type-safe queries, [goose](https://github.com/pressly/goose) migrations (embedded, run at startup) |
| Card data | [TCGdex](https://tcgdex.dev) API, synced into Postgres with concurrent, idempotent, transactional imports |
| Frontend | React, TypeScript, Vite, TanStack Query, Tailwind CSS |
| Tooling | Docker Compose, GitHub Actions (vet, race-enabled tests against real Postgres, sqlc drift check, Docker build) |

## Project layout

```
backend/
  cmd/api/            entrypoint: HTTP server and `sync` command
  internal/binder/    binder layout logic (pure, unit tested)
  internal/catalog/   TCGdex → Postgres import
  internal/db/        migrations
  internal/httpapi/   routes, handlers, middleware
  internal/store/     sqlc-generated query code (do not edit)
  internal/tcgdex/    TCGdex API client
frontend/             React app
```

## Running locally

### With Docker (everything)

Prerequisite: Docker.

```sh
# 1. Build and start Postgres, the API and the web app
docker compose up -d --build

# 2. Import some sets, e.g. Surging Sparks and Stellar Crown (TCGdex set ids)
docker compose run --rm api sync sv08 sv07
```

Then open **http://localhost:3000**. The `web` container serves the built React app with nginx and forwards `/api` to the Go service. Imported data is kept in the `pgdata` volume between restarts. Stop everything with `docker compose down`.

### For development (hot reload)

Prerequisites: Go 1.27+, Node 22+, Docker.

```sh
docker compose up -d db api        # Postgres + API only
cd frontend && npm install && npm run dev   # http://localhost:5173
```

To run the API outside Docker too, start only Postgres (`docker compose up -d db`), then run `go run ./cmd/api` from `backend/`.

## API

| Method | Path | Description |
|---|---|---|
| GET | `/healthz` | Liveness and database check |
| GET | `/api/v1/sets` | All imported sets |
| GET | `/api/v1/sets/{setID}` | One set |
| GET | `/api/v1/sets/{setID}/layout?pocket=9` | Master set laid out over binder pages |

## Development

```sh
cd backend
go test ./...                       # unit tests
TEST_DATABASE_URL=postgres://... go test ./...   # plus integration tests
sqlc generate                       # after editing internal/db/queries or migrations
```

## Roadmap

- [ ] User accounts (JWT auth, argon2 password hashing)
- [ ] Mark cards as owned and track completion per set
- [ ] Drag and drop to rearrange binder pages (dnd-kit)
- [ ] Scheduled background sync of new sets
- [ ] Price tracking for missing cards
- [ ] OpenAPI spec and Swagger UI
- [ ] Deploy (Fly.io + Neon)

Card data and images come from [TCGdex](https://tcgdex.dev). Pokémon and its trademarks belong to Nintendo, Creatures and GAME FREAK. This is an unofficial fan project.
