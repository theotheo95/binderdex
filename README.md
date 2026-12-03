# BinderDex

Plan and track Pokémon TCG **master sets** in a physical binder.

Pick a set and a page format (4, 9 or 12 pockets), and BinderDex lays out every printing (normal, holo, reverse holo, …) in set order. Each card gets a fixed pocket, so you never have to shift cards along when you pull a new one.

## Features

- **A binder you flip through:** two-page spreads, ring spine, animated page turns, keyboard navigation.
- **Collection tracking:** sign in, click a pocket to mark it owned, track extra copies, add cards to a wishlist. Completion per set is shown in the set picker.
- **Prices:** TCGplayer market price per printing, the value of what you own, and what it would cost to complete the set.
- **Find a card** by name or number and jump straight to its page.
- **Highlight** missing or wishlisted cards across the binder.
- **Missing-cards checklist** with each card's page and pocket, printable, and exportable as CSV.
- **Bulk import** of whole series from TCGdex.
- **Every printing, like tcgcollector.com**: Poké Ball, Master Ball, Energy Symbol and Team Rocket reverse holos, Cosmos and Galaxy holos, gold cards and stamped promos, each with its own price.
- **Play! Pokémon Prize Packs** (Series One to Nine) as sets, numbered by their original set ("JTG 055").

## Stack

| Layer | Tech |
|---|---|
| API | Go, [chi](https://github.com/go-chi/chi), structured logging (`log/slog`), graceful shutdown |
| Auth | Passwordless: one-time email codes (HMAC-hashed, expiring, attempt-limited), HS256 JWT access tokens, per-IP rate limiting; SMTP email with [Mailpit](https://mailpit.axllent.org) locally |
| Database | PostgreSQL, [pgx](https://github.com/jackc/pgx), [sqlc](https://sqlc.dev) for type-safe queries, [goose](https://github.com/pressly/goose) migrations (embedded, run at startup) |
| Card data | [TCGdex](https://tcgdex.dev) API, synced into Postgres with concurrent, idempotent, transactional imports |
| Frontend | React, TypeScript, Vite, TanStack Query, Tailwind CSS |
| Tooling | Docker Compose, GitHub Actions (vet, race-enabled tests against real Postgres, sqlc drift check, Docker build) |

## Project layout

```
backend/
  cmd/api/            entrypoint: HTTP server and `sync` command
  internal/auth/      sign-in codes and access tokens
  internal/mail/      SMTP email (or the log, when unconfigured)
  internal/binder/    binder layout and value stats (pure, unit tested)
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
# 1. Build and start Postgres, the API, the web app and Mailpit
docker compose up -d --build

# 2. Import some sets, e.g. Surging Sparks and Stellar Crown (TCGdex set ids)...
docker compose run --rm api sync sv08 sv07
# ...or a whole series, e.g. all of Scarlet & Violet (takes about a minute)
docker compose run --rm api sync --series sv
# ...and the Play! Pokémon Prize Pack series
docker compose run --rm api sync --prize-packs
```

Then open **http://localhost:3000** and sign in with any email address: there are no passwords. The sign-in code lands in Mailpit at **http://localhost:8025**, which catches every email locally. The `web` container serves the built React app with nginx and forwards `/api` to the Go service. Imported data and accounts are kept in the `pgdata` volume between restarts. Stop everything with `docker compose down`.

Re-running `sync` is safe and refreshes prices. Login tokens and sign-in codes are keyed with `JWT_SECRET`; Compose sets a development value, so set your own anywhere else. Mailpit never delivers to real inboxes. To send real email, copy `.env.example` to `.env` and fill in an SMTP server (Gmail with an app password works for trying it out), then run `docker compose up -d api`. When the API runs without `SMTP_HOST`, codes are written to its log instead.

### For development (hot reload)

Prerequisites: Go 1.27+, Node 22+, Docker.

```sh
docker compose up -d db api        # Postgres + API only
cd frontend && npm install && npm run dev   # http://localhost:5173
```

To run the API outside Docker too, start only Postgres (`docker compose up -d db`), then run `go run ./cmd/api` from `backend/`.

## API

Send `Authorization: Bearer <token>` (from `/auth/verify`) to include your collection. Catalogue routes also work signed out.

| Method | Path | Auth | Description |
|---|---|---|---|
| GET | `/healthz` | | Liveness and database check |
| POST | `/api/v1/auth/code` | | Email a 6-digit sign-in code: `{"email"}` (one per minute per address) |
| POST | `/api/v1/auth/verify` | | `{"email", "code"}` → token; creates the account on first sign-in. Codes last 10 minutes and allow 5 guesses |
| GET | `/api/v1/me` | required | The signed-in user |
| GET | `/api/v1/sets` | optional | All imported sets, with your progress |
| GET | `/api/v1/sets/{setID}` | optional | One set |
| GET | `/api/v1/sets/{setID}/layout?pocket=9` | optional | Master set laid out over binder pages, with ownership and value stats |
| GET | `/api/v1/sets/{setID}/missing.csv` | optional | Printings you don't own yet, as CSV |
| PUT | `/api/v1/collection/{variantID}` | required | Set `{"quantity", "wishlist"}` for one printing |

## Development

```sh
cd backend
go test ./...                       # unit tests
TEST_DATABASE_URL=postgres://... go test ./...   # plus integration tests
sqlc generate                       # after editing internal/db/queries or migrations
go run ./cmd/prizepacks > internal/catalog/prizepacks.json   # refresh the prize pack card lists
```

## Roadmap

- [x] Passwordless accounts (emailed one-time codes, JWT auth)
- [x] Mark cards as owned and track completion per set
- [x] Price tracking for missing cards
- [ ] Price history and alerts for wishlisted cards
- [ ] Shareable read-only binder links
- [ ] Printable binder placeholders (empty-pocket cards)
- [ ] Scheduled background sync of new sets and prices
- [ ] OpenAPI spec and Swagger UI
- [ ] Deploy (Fly.io + Neon)

Card data, images and prices come from [TCGdex](https://tcgdex.dev). The Play! Pokémon Prize Pack card lists are generated from [Bulbapedia](https://bulbapedia.bulbagarden.net) (text available under [CC BY-NC-SA 2.5](https://creativecommons.org/licenses/by-nc-sa/2.5/)). Pokémon and its trademarks belong to Nintendo, Creatures and GAME FREAK. This is an unofficial fan project.
