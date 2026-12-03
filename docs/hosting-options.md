# Hosting BinderDex publicly

Research notes on where to run BinderDex for real: cheap (free to a few dollars a month), low-maintenance and worth showing on a CV. Prices and free-tier limits were checked on **2 December 2026** against the providers' pages (links at the end). Free tiers change often, so re-check before signing up. Where sources disagreed, it's flagged.

**Domain:** `binderdex.dev` (see section 3, step 5).

**Recommendation in one line:** run the existing two containers on **Fly.io** (the `web` nginx container public, the `api` container private on Fly's network), use **Neon** free Postgres, and refresh prices with a **scheduled GitHub Actions job**. Expected cost: **about $0–5 a month** plus a domain. The README roadmap already lists "Deploy (Fly.io + Neon)", and this research supports it.

---

## 1. What the app needs (from the code as it is)

| Piece | Today | Hosting impact |
|---|---|---|
| `backend/Dockerfile` | Static Go binary on `distroless/static:nonroot`, listens on `PORT` (default 8080) | Tiny image and fast start. Fits any container host and scales to zero well. |
| Migrations | `db.Migrate` runs at **every start** (API *and* `sync`), guarded by a **session-level** `pg_advisory_lock` | Safe with several instances. It **needs a direct (non-pooled) Postgres connection**, because session advisory locks don't work through PgBouncer in transaction mode (Neon's `-pooler` host). |
| `api sync …` | Same binary, one-off subcommand, talks to TCGdex and Postgres | Can run anywhere that has `DATABASE_URL`: as a one-off machine, a cron job, or straight from a GitHub Actions runner with `go run`. |
| `frontend/Dockerfile` + `nginx.conf` | Vite build served by nginx, which proxies `/api/` to `http://api:8080` | Same origin, so there's no CORS and `VITE_API_URL` stays empty. The upstream hostname `api` is hard-coded and has to be configurable on a host that isn't Compose. |
| Auth | JWT signed with `JWT_SECRET`. If it's unset, the API **silently uses a random secret** (only a warning in the logs). | It must come from a secrets store. A missing secret signs everyone out on each restart and isn't obvious. |
| Rate limiting | In-memory, per IP, keyed on `r.RemoteAddr` after chi's `middleware.RealIP` | One instance is fine. The IP source is currently spoofable (see the checklist). |
| `/healthz` | Pings the database | If a platform health check calls it every few seconds, Neon **never scales to zero** and the free compute hours run out (see the checklist). |
| Compose | Publishes `5432` and `8080` on the host | Fine locally. Never publish them on a VPS. |

---

## 2. The options

### 2.1 App hosts (where the Go container runs)

| Host | Cost at hobby traffic | Sleep / cold start | Migrations and `sync` | Domain + HTTPS | Deploy from GitHub Actions | CV signal |
|---|---|---|---|---|---|---|
| **Fly.io** (Machines) | Usage-billed. shared-cpu-1x 256 MB is **$2.19/mo** if always on (2026 price list). Two such machines (web + api) are about $4.40/mo always on, or much less with autostop. **No free allowance for new orgs**: only a short trial, then a card is needed (sources disagree on the trial terms). | Optional: `auto_stop_machines`/`auto_start_machines`. A stopped machine starts on the next request in about a second for a small Go/nginx image. | Startup migrations work as they are. `sync`: `fly machine run <image> sync … --rm`, or GitHub Actions cron (below). | `fly certs add` gives free Let's Encrypt certificates. Shared IPv4 + IPv6 at no charge. | `superfly/flyctl-actions` + a per-app deploy token, `flyctl deploy --remote-only`. | Good: real containers, private networking, secrets, multi-app setup. Well known among backend teams. |
| **Google Cloud Run** | Free tier per billing account: 2M requests, 180k vCPU-s and 360k GiB-s per month (request-based billing). Hobby traffic is **$0**, plus a few cents for Artifact Registry storage. Needs a billing account. | Scales to zero by default. Cold start is usually 1–2 s for a small Go image. | Startup migrations work. `sync` becomes a **Cloud Run Job** triggered by **Cloud Scheduler**, the most "proper" scheduled-job setup in this list. | Domain mapping or a load balancer. Managed certificates. | `google-github-actions/auth` with Workload Identity Federation (no keys), then `deploy-cloudrun`. | Strongest "cloud" signal (GCP, IAM, OIDC from CI), but the most setup and the most console clicking. |
| **Railway** | Hobby **$5/mo, includes $5 of usage**. A small API plus its own Postgres is usually around or a bit over $5. | Always on by default (optional "serverless" sleep). | Startup migrations work. Built-in cron schedules for a `sync` service. | Free certificates on custom domains. | Git push auto-deploy, or the `railway` CLI in Actions. | Fine, but "PaaS click-ops". Less to talk about. |
| **Render** | Free web service: 750 instance-hours a month. Paid instances start around $7/mo (check the pricing page). **Free Postgres expires after 30 days.** | Free services **spin down after 15 min idle, and spin-up takes about a minute**. That's a poor first impression for someone clicking a CV link. | Startup migrations work. Cron jobs are a paid service type. | Free certificates. | Deploy hook URL or auto-deploy on push. | Fine. The cold start hurts a portfolio piece. |
| **Koyeb** | One free instance per org (0.1 vCPU, 512 MB). Its free Postgres has only **5 compute-hours a month**. | Free instance scales to zero after **1 h idle**, and you can't turn that off. | Startup migrations work. No free scheduler, so use Actions cron. | Free certificates. | CLI or Git deploy. | Low recognition. Owned by Mistral AI since Feb 2026, so the free tier's future is uncertain. |
| **Small VPS + Docker Compose** (Hetzner, DigitalOcean) | **DigitalOcean**: $4/mo (512 MB) or **$6/mo (1 GB)**. **Hetzner**: prices rose in 2026; CAX11 is about **€6.49/mo + €0.50 IPv4**, and some cost-optimised plans were at times unavailable to order. 512 MB is tight for Postgres + Go + nginx, so plan on 1 GB+. | Always on, no cold starts. | `docker compose run --rm api sync …` from a systemd timer or cron. | Add Caddy (automatic HTTPS) in front of `web`, or Cloudflare. | SSH deploy from Actions: build and push to GHCR, then `ssh … docker compose pull && up -d`. | Shows Linux/ops skills, but **you own patching, backups, firewall and uptime**. That's the opposite of low-maintenance. |

### 2.2 Postgres

| Option | Cost | Limits that matter | Notes |
|---|---|---|---|
| **Neon Free** | $0, no card | **100 CU-hours per project per month, 1 GB storage per project**. Compute suspends after 5 min idle and resumes on connect (about half a second). Over the storage cap, writes fail; you aren't billed. | Best fit. The full card catalogue plus prices should sit well under 1 GB, but check with `SELECT pg_database_size(current_database())` after a full sync. Use the **direct** host for this app (advisory lock). Branching is a good CV talking point (preview DBs per PR). |
| **Supabase Free** | $0 | 500 MB DB. **Paused after a week of low activity.** No backups. | The pause is bad for a CV link someone opens months later. You'd have to keep it awake on purpose. |
| **Fly Managed Postgres** | Basic **$38/mo** + $0.28/GB | Highly available, backups, pooling | Too expensive for this. |
| **Render Free Postgres** | $0 | **Expires after 30 days** | Not usable long-term. |
| **Railway Postgres** | Counts against usage | Always on | Fine if you choose Railway. |
| **Postgres on the VPS** | Included | You do the backups | Only with the VPS option. |

### 2.3 Frontend

| Option | What changes | Trade-off |
|---|---|---|
| **Keep the nginx `web` container** (recommended) | Make the upstream configurable (see the checklist). Nothing else. | Same origin: no CORS and no preflight on every authenticated call. `VITE_API_URL` stays empty. nginx is the one public entry point, so the API is never directly exposed. Costs one more small machine. |
| **Static host** (Cloudflare Pages free: 500 builds a month and unlimited bandwidth, or Vercel/Netlify) | Build with `VITE_API_URL=https://api.<domain>`. Set `CORS_ORIGINS=https://<domain>`. The API gets its own **public** hostname. Configure an SPA fallback. | Free global CDN, but **cross-origin**: every request with `Authorization` triggers a CORS preflight. The API is internet-facing, so the client-IP handling must trust the platform's header (e.g. `Fly-Client-IP`), not `X-Forwarded-For`/`True-Client-IP`. One more vendor and account. |

### 2.4 Combinations side by side

| # | Setup | ≈ Monthly cost | Cold start | Effort | Verdict |
|---|---|---|---|---|---|
| **A** | **Fly.io (web + private api) + Neon Free + Actions cron** | **$0.50–4.40** (autostop vs. always on), plus about $1/mo for the domain | ~1 s (Fly) + ~0.5 s (Neon wake), on the first hit only | Low | **Recommended** |
| B | Cloud Run (api) + Cloudflare Pages (frontend) + Neon + Cloud Scheduler/Job | ~$0–1 | 1–2 s | Medium–high (GCP IAM, WIF, registry) | Best "big cloud" story. Pick it if you're targeting GCP roles. |
| C | Railway (api + web + Postgres + cron) | ~$5–8 | None | Lowest | Simplest, least to talk about. |
| D | VPS (Hetzner/DO) running the existing Compose + Caddy | ~$6–8 | None | Medium, and ongoing ops | Good for an ops story. Not low-maintenance. |
| E | Render free + Neon | $0 | **~60 s after 15 min idle** | Low | Avoid for a CV link. |
| F | Koyeb free + Neon | $0 | After 1 h idle | Low | Possible, but a fragile free tier. |

### 2.5 Strictly $0: the free-only stacks

Fly.io (no free allowance for new orgs) and Railway ($5 minimum) are out at $0. **Neon Free is the only free Postgres that lasts**: Supabase pauses after a week, Render's expires after 30 days and Koyeb's has 5 compute-hours. So every free stack below uses Neon, plus the GitHub Actions cron for `sync`.

| Stack | Card needed | Sleep / first-hit delay | Same origin? | Risks | Verdict |
|---|---|---|---|---|---|
| **Cloud Run (api) + Cloudflare Pages (frontend) + Neon** | Yes (GCP billing account) | API scales to zero, cold start ~1–2 s, plus Neon wake ~0.5 s | No: needs `VITE_API_URL` and `CORS_ORIGINS`, and the API is public | Free tier is per billing account and generous (2M requests a month). A runaway bill is unlikely but possible, so set a budget alert. | **Best free option.** No meaningful sleep penalty, and the strongest CV signal. |
| **Koyeb free (api) + Cloudflare Pages + Neon** | Unclear (check at signup) | Scales to zero after 1 h idle (can't be disabled). Wake time not documented, expect seconds. 0.1 vCPU is slow. | No | One free instance per org. Free tier's future is uncertain after the Mistral acquisition. | OK fallback if you won't give Google a card. |
| **Northflank Sandbox** (web + api services, Postgres addon, cron job) | Sources conflict | Not documented | **Yes**: the only free option that runs the whole Compose shape (2 services, 1 DB, 2 jobs) | Northflank's docs say the Sandbox **isn't for production**. Its Postgres replaces Neon, so check backups and limits. | Interesting for a demo. Read the terms before relying on it. |
| **Oracle Cloud Always Free VM + Compose + Caddy** | Yes | None (always on) | Yes | Idle instances get reclaimed. 2026 reports say A1 limits were cut (2 OCPU / 12 GB, unconfirmed) and over-limit instances disabled. You run the OS, backups and firewall. | Most power for $0, least predictable. Not low-maintenance. |
| **Render free (api + static site) + Neon** | No | **~60 s wake after 15 min idle** | No (static site on its own subdomain) | Nothing serious except the cold start. | Avoid: a reviewer clicking a CV link waits a minute. |

What changes when the frontend moves to a static host (Cloud Run, Koyeb and Render stacks):
- **Build:** build with `VITE_API_URL=https://<api-host>` and set `CORS_ORIGINS=https://<site-host>` on the API.
- **CORS preflight:** every authenticated call sends a preflight first. That's an extra round trip, worst right after a cold start.
- **The API is internet-facing:** checklist item 2 becomes mandatory. Without nginx in front, read the client IP the way that platform sets it: `ClientIPFromXFFTrustedProxies(n)` with the right hop count for Cloud Run, Render or Koyeb, checked by sending a request from a known IP. Never use `RealIP`.
- **Keeping it same-origin:** on Cloudflare Pages, a small Pages Function can proxy `/api/*` to the API. That avoids CORS, but the API URL stays public.

**Bottom line:** if it must be $0, use **Cloud Run + Cloudflare Pages + Neon** with a GCP budget alert. Paying the ~$1–2/mo for Fly (section 3) buys keeping the app exactly as it is (same origin, nginx in front, private API) and less setup.

### 2.6 Paid options: what a few dollars a month buys

Paying mostly buys **no cold starts** and **less setup**. Hobby traffic needs very little capacity. Estimates assume one small API instance, the nginx frontend (or a static host) and the Neon free tier unless the stack says otherwise.

| Stack | ≈ Monthly | What you get | Watch out for |
|---|---|---|---|
| **Fly.io web + api (autostop) + Neon Free** | **$0.50–2** | App unchanged: same origin, private API, nginx in front | About 1 s wake on the first request. A card is needed after the trial. |
| Fly.io web + api (always on) + Neon Free | **~$4.40** (2 × $2.19) | No app-side cold start (Neon still wakes in ~0.5 s) | The Neon health-check trap (checklist item 3) |
| Railway Hobby (api + web + Railway Postgres + cron) | **$5, likely $5–10** (my estimate; usage-billed above the included $5) | Everything in one dashboard, built-in cron, always on | Usage billing is less predictable. Less infrastructure to talk about. |
| Render: Starter api ($7) + static site (free) + Neon Free | **~$7** | Always on, simple Git deploys | Cross-origin (CORS, `VITE_API_URL`). Running the nginx container as a second service instead is ~$14. Render Postgres Basic-256mb ($6, 0.1 CPU) instead of Neon brings it to ~$13. |
| VPS: DigitalOcean 1 GB ($6, +20% for backups) or Hetzner CAX11 (~€6.49 + €0.50 IPv4) running Compose + Caddy | **~$7–8** | Cheapest always-on with Postgres included. Full control, no cold starts at all. | You own patching, firewall, Postgres backups and uptime. 1 GB RAM is the practical minimum. |
| Cloud Run with min-instances=1 | Well above the free tier (an always-warm instance is billed all month; see the GCP calculator) | No cold start on GCP | Poor value at this scale. Use the free scale-to-zero setup instead. |
| Neon Launch (paid DB, if the free tier is outgrown) | **~$1–5** at hobby use (compute $0.106/CU-h, storage $0.35/GB-month, no minimum). Always on at 0.25 CU would be ~$19. | Higher limits, longer restore window | Only needed if the 100 CU-h or 1 GB free limits are hit. |
| Managed Postgres elsewhere | DigitalOcean from **$15**, Fly MPG **$38** | High availability and backups taken care of | Overkill for a portfolio app. |
| Koyeb Pro | **$29** + compute | Higher limits | Too expensive for this. |

**Paid ranking for BinderDex:**
1. **Fly.io + Neon, $1–5.** Cheapest paid option that keeps the architecture as it is. Recommended (section 3).
2. **Railway, ~$5–10.** If you want the least setup and don't mind less to talk about.
3. **VPS + Compose, ~$7–8.** If you want to show Linux/ops skills and accept the upkeep.
4. **Render, $7–14.** Fine, but it costs more than Fly for the same result.

There's no reason to pay for managed Postgres until Neon Free runs out.

---

## 3. Recommended setup: Fly.io + Neon + GitHub Actions

```
browser ──HTTPS──▶ Fly proxy ──▶ binderdex-web (nginx, public)
                                   │  /api/*  (Flycast, private)
                                   ▼
                                 binderdex-api (Go, no public IP) ──TLS──▶ Neon Postgres (direct host)
GitHub Actions: CI ─▶ deploy api ─▶ deploy web        cron ─▶ `go run ./cmd/api sync …` ─▶ Neon
```

Why:
- **It fits the app as it is.** Both Dockerfiles deploy unchanged, nginx stays the only public entry point, and the API's port 8080 is never exposed.
- **It's cheap.** Two 256 MB machines with autostop, Neon free. Under $5/mo even if left always on.
- **It's low-maintenance.** No OS to patch. Certificates renew themselves. Deploys happen on merge to `main`.
- **It reads well on a CV.** "Containerised Go API on Fly.io with private networking, serverless Postgres (Neon), CI/CD via GitHub Actions, scheduled data sync."

### Step-by-step outline

Nothing below has been done. It's the plan.

1. **Neon**
   - Create a project in the region closest to the Fly region (e.g. Frankfurt with Fly `fra`, or `ams`/`lhr`).
   - Copy the **direct** connection string (host *without* `-pooler`), with `sslmode=require` (or `verify-full`). The pool is small and traffic is low, so a direct connection is fine and the advisory lock works.
2. **Code prep** (separate PR, see the [checklist](#4-pre-launch-checklist)): configurable nginx upstream, a proper client-IP middleware, a DB-free liveness route, and `JWT_SECRET` required in production.
3. **Fly API app** (`backend/fly.toml`)
   - `fly launch --no-deploy` in `backend/` (app `binderdex-api`).
   - **Remove** the `[http_service]` block so there's no public port. Instead, use a `[[services]]` block on internal port 8080 and give it only a private Flycast address: `fly ips allocate-v6 --private`. Release any public IPs `fly launch` allocated.
   - `auto_stop_machines = "stop"`, `auto_start_machines = true`, `min_machines_running = 0`.
   - `fly secrets set DATABASE_URL=… JWT_SECRET=$(openssl rand -base64 48) CORS_ORIGINS=https://binderdex.dev`.
   - Keep one machine (`fly scale count 1`): the rate limiter is in memory.
4. **Fly web app** (`frontend/fly.toml`)
   - App `binderdex-web`, `[http_service]` on internal port 80, `force_https = true`, autostop as above.
   - Env `API_UPSTREAM=http://binderdex-api.flycast:8080`. It's `.flycast`, not `.internal`, because only Flycast traffic goes through the proxy and wakes a stopped API machine.
5. **Domain: `binderdex.dev`** (decided 3 Dec 2026; unregistered when checked via RDAP that day)
   - Register it at Cloudflare Registrar (at cost: about $8–9 the first year, then about $12–13/yr) or Porkbun (similar). Turn on auto-renew.
   - `.dev` is HSTS-preloaded, so it only works over HTTPS. That's fine: Fly issues the certificate.
   - Certificates: `fly certs add binderdex.dev -a binderdex-web` and `fly certs add www.binderdex.dev -a binderdex-web`.
   - DNS records:
     - Apex `binderdex.dev`: the **A + AAAA** records that `fly certs add` prints (`fly ips list -a binderdex-web`).
     - `www`: a **CNAME** to `binderdex-web.fly.dev`.
   - Redirect `www` to the apex in nginx (a `server_name www.binderdex.dev` block returning `301 https://binderdex.dev$request_uri`), so there's one canonical URL.
   - If DNS is at Cloudflare, keep both records **DNS-only (grey cloud)** so Fly can issue and renew the certificates.
   - Check with `fly certs show binderdex.dev -a binderdex-web`, then open https://binderdex.dev.
   - Rejected alternatives:
     - `binderdex.com`: taken.
     - `.io`: about $50–75/yr.
     - `.ai`: 2-year minimum of about $160+, and misleading for an app with no AI.
6. **First data load**
   - `fly machine run <api-image> sync --series sv --rm -a binderdex-api`, or run the Actions job from step 8 by hand.
7. **Deploy from CI**: add a `deploy` job to `.github/workflows/ci.yml`:
   - `needs: [backend, frontend]`, `if: github.ref == 'refs/heads/main' && github.event_name == 'push'`.
   - `uses: superfly/flyctl-actions/setup-flyctl@master`, then `flyctl deploy --remote-only` in `backend/`, then in `frontend/`.
   - Use per-app deploy tokens (`fly tokens create deploy -a <app>`) stored as Actions secrets `FLY_API_TOKEN_API` / `FLY_API_TOKEN_WEB`. Use a GitHub *environment* (`production`) so the secrets are scoped.
   - Migrations run when the new API machine starts. A failed migration fails the health check and Fly keeps the old version.
8. **Scheduled price refresh**: new workflow `.github/workflows/sync.yml`:
   - `on: schedule: - cron: "17 4 * * *"` plus `workflow_dispatch`.
   - Steps: checkout, setup-go, `go run ./cmd/api sync --series sv` (add other series as you import them) with `DATABASE_URL` from a secret, again the direct host.
   - This runs on GitHub's free runners, needs no Fly machine, and is visible in the repo. That's useful on a CV.
   - Gotcha: GitHub **disables scheduled workflows after 60 days with no repository activity**, so check it now and then. The Fly alternative is `fly machine run … --schedule daily`.
9. **Smoke test**: register, log in, wrong password ×11 (expect `429`), open a set, check `fly logs` for JSON request logs.
10. **README**: add the live URL and a short "Deployment" section, and tick the roadmap item.

### Estimated monthly cost

| Item | Autostop (typical hobby) | Always on |
|---|---|---|
| Fly `binderdex-web`, shared-cpu-1x 256 MB | ~$0.20–1 (running time + about $0.15/GB rootfs while stopped) | $2.19 |
| Fly `binderdex-api`, shared-cpu-1x 256 MB | ~$0.20–1 | $2.19 |
| Shared IPv4 / IPv6 / certificate | $0 | $0 |
| Neon Free | $0 | $0 (but see the health-check item) |
| GitHub Actions (public repo) | $0 | $0 |
| Domain | ~$10–15/yr | ~$10–15/yr |
| **Total** | **≈ $0.50–2/mo + domain** | **≈ $4.40/mo + domain** |

A Fly card is required once the trial ends. Set a spending limit or alert in the Fly dashboard.

---

## 4. Pre-launch checklist

Items found by reading the code. Items 1–6 should be done before the URL goes on a CV.

1. **`JWT_SECRET` from the secrets store.** Set it with `fly secrets set` (never in `fly.toml`). `tokenSecret` in `backend/cmd/api/main.go` silently falls back to a random secret, so a forgotten secret only signs everyone out on every restart or autostop wake. With autostop that would happen constantly. Make startup **fail** when it's unset outside development (e.g. when `APP_ENV=production`), and require a minimum length.
2. **Client IP / rate limiter is spoofable today.** `Routes` uses chi's `middleware.RealIP`. In chi v5.5.0 it's **deprecated as vulnerable to IP spoofing** (GHSA-3fxj-6jh8-hvhx, GHSA-rjr7-jggh-pgcp, GHSA-9g5q-2w5x-hmxf). It trusts `True-Client-IP` first, then `X-Real-IP`, then the *leftmost* `X-Forwarded-For`. The current nginx config sets `X-Real-IP` but **passes a client-sent `True-Client-IP` straight through**, so anyone can send a new fake IP each time and dodge the login limit, even in Compose today. Fix it on both sides:
   - nginx: `proxy_set_header True-Client-IP "";` and `proxy_set_header X-Real-IP $http_fly_client_ip;` on Fly (`$remote_addr` in Compose). Fly's proxy sets `Fly-Client-IP` itself.
   - Go: replace `middleware.RealIP` with `middleware.ClientIPFromHeader("X-Real-IP")` and make `ipRateLimiter.Middleware` key on `middleware.GetClientIP(r.Context())` instead of `r.RemoteAddr`.
   - Keep the API **without a public IP** (Flycast only) so every request comes through nginx. Never publish 8080.
3. **Health check must not wake the database.** `/healthz` pings Postgres. A Fly check every 15 s keeps Neon awake around the clock: 0.25 CU × 720 h = 180 CU-h, more than the **100 CU-h free allowance**, so the database would stop mid-month. Add a DB-free `/livez` (or make `/healthz?db=0` cheap) for platform checks, and keep the DB ping for manual or deploy checks only. Also check that machine checks don't keep autostop from stopping the machines.
4. **Database connection string.** Use Neon's **direct** host. `db.Migrate` takes a *session* advisory lock, which is not supported on Neon's PgBouncer (`-pooler`, transaction mode) endpoint. The pgx statement cache is another reason. Use `sslmode=require` or stricter (the Compose default is `sslmode=disable`). The in-code fallback DSN points at localhost, which is harmless but means a missing secret fails at connect time. Consider failing fast with a clear message instead.
5. **nginx upstream is hard-coded** (`proxy_pass http://api:8080`). Move `nginx.conf` to `/etc/nginx/templates/default.conf.template` (the official nginx image runs `envsubst` on it at start) with `proxy_pass ${API_UPSTREAM};`. Set `API_UPSTREAM=http://api:8080` in `docker-compose.yml` and `http://binderdex-api.flycast:8080` on Fly.
6. **CORS origins.** With the same-origin setup, set `CORS_ORIGINS` to the public site origin (or leave it unused). Don't ship the `http://localhost:5173` default to production. If you ever split the frontend onto a static host, list exactly `https://binderdex.dev`, never `*`. Bearer tokens don't need `AllowCredentials`.
7. **Security headers in nginx.** Add `server_tokens off;` and `X-Content-Type-Options: nosniff`, `Referrer-Policy: strict-origin-when-cross-origin`, `X-Frame-Options: DENY`, and a **Content-Security-Policy** allowing TCGdex image hosts. The session token lives in `localStorage` (`frontend/src/api.ts`), so XSS would leak it, and a CSP is the cheap mitigation. Add HSTS once the domain works over HTTPS.
8. **One API instance.** The rate limiter is in memory. Keep `count = 1`, or move the limit to Postgres/Redis before scaling out. Note it in the README as a known limitation; it's a good interview talking point.
9. **Server timeouts.** `http.Server` sets only `ReadHeaderTimeout`. Add `ReadTimeout`, `WriteTimeout` (≥ the 30 s middleware timeout) and `IdleTimeout`.
10. **Open registration.** Anyone can create accounts (10 attempts a minute per IP). That's acceptable for a demo. Consider a simple cap or a "demo account" button so reviewers don't have to sign up.
11. **Backups.** Neon free keeps a short point-in-time restore window. Optionally add a weekly `pg_dump` job in Actions that uploads an artifact. Card data can be re-synced, but user collections can't.
12. **Attribution and disclaimer in the UI.** The README credits TCGdex and the trademark owners. Put the same line in the site footer, since the public page is what people see.
13. **VPS only:** remove `ports:` from `db` and `api` in Compose (only the reverse proxy is public), and enable a firewall plus unattended upgrades.

---

## 5. Sources (checked 2 December 2026)

- Fly.io pricing: <https://fly.io/docs/about/pricing/>, <https://fly.io/pricing>, 2026 pricing update <https://fly.io/pricing-update/>
- Fly.io free trial: <https://fly.io/docs/about/free-trial/>. Third-party summaries disagree on the trial terms: <https://temps.sh/blog/fly-io-pricing-2026>
- Fly.io autostop/autostart: <https://fly.io/docs/launch/autostop-autostart/>. App config reference: <https://fly.io/docs/reference/configuration/>
- Fly Managed Postgres: <https://fly.io/docs/mpg/>
- Neon plans and limits: <https://neon.com/pricing>, <https://neon.com/faqs/free-plan-limits-and-quotas>, <https://neon.com/docs/introduction/limits>
- Neon connection pooling (session advisory locks unsupported on pooled connections): <https://neon.com/docs/connect/connection-pooling>
- Supabase pricing and pausing: <https://supabase.com/pricing>, <https://supabase.com/docs/guides/platform/free-project-pausing>
- Render free tier: <https://render.com/docs/free>, pricing <https://render.com/pricing>. Starter $7 per <https://pricingsaas.com/companies/render>
- Neon paid usage rates: <https://neon.com/pricing>, <https://neon.com/blog/new-usage-based-pricing>
- DigitalOcean managed databases and App Platform: <https://www.digitalocean.com/pricing/managed-databases>, <https://docs.digitalocean.com/products/app-platform/details/pricing/>
- Railway plans: <https://docs.railway.com/reference/pricing/plans>
- Google Cloud Run pricing and free tier: <https://cloud.google.com/run/pricing>
- Koyeb pricing and scale-to-zero: <https://www.koyeb.com/pricing>, <https://www.koyeb.com/docs/run-and-scale/scale-to-zero>
- Hetzner 2026 price adjustment: <https://docs.hetzner.com/general/infrastructure-and-availability/price-adjustment/>, cost-optimised plans <https://www.hetzner.com/cloud/cost-optimized>. Current CAX11/CX23 prices were inconsistent across sources, so confirm in the console.
- DigitalOcean Droplets: <https://www.digitalocean.com/pricing/droplets>
- Cloudflare Pages limits: <https://developers.cloudflare.com/pages/platform/limits/>
- Oracle Cloud Always Free resources and idle reclamation: <https://docs.oracle.com/iaas/Content/FreeTier/resourceref.htm>. 2026 A1 limit report: <https://infoq.com/news/2026/07/oracle-cloud-free-tier-limits/>
- Northflank pricing (Sandbox tier): <https://northflank.com/pricing>, <https://northflank.com/docs/v1/application/billing/pricing-on-northflank>
- chi `RealIP` deprecation and `ClientIPFromHeader`: `github.com/go-chi/chi/v5@v5.5.0/middleware/realip.go` and `client_ip.go` (module source)
