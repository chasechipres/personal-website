# chasechipres.com

Source for [chasechipres.com](https://chasechipres.com): a personal site, a home for my projects,
and a live dashboard for [fine-print](#fine-print-live-dashboard), my news-driven trading agent.

> **Status:** v1 is live. The static site and deploy pipeline are done. The backend (Go API,
> Postgres, Redis live feed) is live on the VM; the dashboard is next. Built in the open: see the [roadmap](#roadmap) and
> [issues](https://github.com/chasechipres/personal-website/issues).

## Stack

| Layer | Tech | Status |
|---|---|---|
| Frontend | Next.js (static export), React, TypeScript | Live |
| Serving | nginx | Live |
| Edge | Cloudflare (DNS, CDN, TLS) | Live |
| Hosting | Oracle Cloud, Ubuntu 24.04 on ARM (VM.Standard.A1.Flex, 1 OCPU / 6 GB) | Live |
| API | Go (standard library, `log/slog`) | Live |
| Database | Postgres 18 (pgx driver) | Live |
| Cache and live fan-out | Redis 8 (go-redis), Server-Sent Events | Live |
| Containers | Docker Compose, distroless API image | Live |
| CI/CD | GitHub Actions | Live |

## Capabilities

What's running today.

**Deploys and operations**
- **Pull-request workflow.** `main` is protected: changes land through squash-merged pull
  requests, and a required CI check (site install, lint and build; API format, vet, tests and an
  arm64 build; compose file and shell script checks) must pass first. A second job builds the
  API's arm64 container image. Force-pushes and
  branch deletion are blocked, and the rules have no admin bypass.
- **No Claude attribution.** A `commit-msg` hook refuses commit messages with Claude
  Co-Authored-By lines, the `noreply@anthropic.com` address, session links or "Generated with Claude
  Code" footers, and the `no-attribution` check runs the same rule on every PR's commits, title and
  description (the title and description become the squash commit on `main`). A `pre-push` hook checks
  commits before they leave the computer. The footer Claude's cloud sessions add to a PR description by
  themselves is removed by the check. `.claude/settings.json` turns Claude Code's own attribution off.
- **Continuous deployment.** Every merge to `main` that touches the site is linted, built and
  deployed by GitHub Actions. Every merge that changes the API is tested again on `main`, then deployed the
  same way. Deploys are serialized, so two merges can't race each other.
- **Atomic releases.** Every deploy uploads to its own `releases/<timestamp>/` folder, then a
  `current` symlink is swapped with a single rename. Visitors get the old site or the new one,
  never a mix.
- **One-click rollback.** Run the Deploy workflow with "rollback" (or `deploy/deploy.sh --rollback`
  locally) to point `current` back at the previous release instantly, with no rebuild or re-upload.
- **Release retention.** The 5 most recent releases are kept on the server; older ones are pruned
  on each deploy.
- **Post-deploy verification.** Every release carries a `release.txt` with its timestamp. The deploy
  script fetches the home page and that file through Cloudflare, and fails loudly (with the rollback
  command) if the new release isn't the one being served.
- **Pinned actions, monthly updates.** GitHub Actions are pinned to commit SHAs, and Dependabot opens
  one grouped pull request a month each for the actions, the site's packages and the API's modules. A new
  major version of a package or module gets its own.
- **Zero-downtime config changes.** nginx config is versioned in the repo, validated with
  `nginx -t` before every reload, and the server's old config is kept as a backup.
- **Automatic TLS renewal.** Let's Encrypt certificates renew on a systemd timer; renewal is
  verified with a dry run after config changes.
- **Reproducible tooling.** Node, pnpm and Go versions are pinned with `mise`, and line endings are
  normalized to LF, so builds match on Windows and macOS.

**Performance**
- **Static export.** Pages are pre-rendered HTML; there's no Node server in production.
- **Split cache strategy.** Content-hashed build assets are served with
  `Cache-Control: public, max-age=31536000, immutable`; HTML is `no-cache`, so deploys show up
  immediately while assets stay cached at the edge and in browsers.
- **Lean media.** The hero photo comes as WebP in three widths and the browser picks one, so a phone
  downloads about 80 KB (a 1600 px JPEG of ~260 KB is the fallback). The files have hashed names, so
  they're cached for a year. To change the photo, replace `hero.jpg` and the three `hero-*.webp` files in
  `web/src/images/` (640, 1100 and 1600 px wide, EXIF removed).

**Frontend**
- **Project cards.** Each card has a screenshot or preview, a one-line pitch, tech tags, and
  short link buttons: "Demo" (a sample version), "Try it" (the one you can really use) and "GitHub".
  In the order they appear: [canyon-sim](https://chasechipres.github.io/canyon-sim/) (a 3D map of
  Tollgate Canyon, Utah, to explore in its current weather or any you pick, with roads to drive and 13 kinds of animals to find) has a
  "Try it" button that opens the live site.
  [apartment-designer](https://chasechipres.github.io/apartment-designer/) (a living room to walk through in 3D,
  with styles, colors and a budget to set, and a way to look for real furniture to match) has a live demo, and its "Try it" opens
  [Apartment designer](https://claude.ai/artifact/EDEtEeDN8fmFXZS6FXjPkv), a public Claude page with the same room. Only there
  can you tell Claude what to change. It also searches the shops for people in the page owner's organization; everyone else gets a
  shop's own search, as in the demo.
  [whiteboard](https://chasechipres.github.io/whiteboard/) (coding interview practice with a hint coach) has a live
  demo, and its "Try it" opens [Whiteboard live coach](https://claude.ai/artifact/MBa3khqjmSqYHX2zAomfZv), a public
  Claude page version you run with your own Claude account. [playlist-porter](https://chasechipres.github.io/playlist-porter/)
  (import CSV playlists into Spotify) is the real tool, so its button is "Try it". fine-print
  (a paper trading agent that buys stocks on good news) is a
  "coming soon" preview, with its badge above the title, that links to its public code until its dashboard ships. Projects are listed in
  `web/src/content/projects.ts`, and screenshots load lazily as compressed 800×500 JPEGs.
- **Light and dark themes.** Follows the system setting by default; a toggle saves the choice.
  An inline script applies it before first paint, so there's no flash of the wrong theme.
- **Design tokens.** Every color, size, radius and shadow comes from [DESIGN.md](DESIGN.md).
- **Mobile-first.** No horizontal scrolling at 375 px, 44 px minimum tap targets, safe-area
  insets for notched phones.
- **Accessible.** Keyboard focus rings, a skip link, labeled controls, links that say when they open a
  new tab, decorative graphics hidden from screen readers, `prefers-reduced-motion` respected.
- **Link previews.** Shared links show a title, description and card image
  (`web/src/app/opengraph-image.png`, 1200×630), and the home page names `https://chasechipres.com/` as its
  canonical address.
- **Own 404 page.** Broken links, and folders with no page of their own like `/projects/`, land on a page in the
  site's style with a way home.
- **Tab icon.** The CC monogram as an SVG, with a `favicon.ico` for browsers that can't use SVG icons, like Safari
  before version 26. If the monogram changes, change both files in `web/src/app/`.

**Security and privacy**
- **Origin IP kept out of the repo.** Deploys use an SSH alias, so the public source doesn't
  reveal the server's address behind Cloudflare.
- **Least-privilege deploys.** CI deploys as a dedicated `deploy` user that can only write the
  website folder (no sudo, no port forwarding), using its own key stored as a GitHub secret. The
  server's host key is pinned, so CI won't talk to an impostor.
- **Hardened access.** SSH is key-only (no passwords); only ports 22, 80 and 443 are open,
  and 80 and 443 only accept Cloudflare; the unused default `opc` login is locked; security
  updates install automatically and a full upgrade runs monthly.
- **Security headers.** nginx sends HSTS, a Content-Security-Policy that only allows the site's own scripts,
  styles and images, plus Cloudflare's Web Analytics script, and forbids framing, `nosniff`, a referrer
  policy and a permissions policy.
  Inline scripts stay allowed because Next.js writes page data as inline scripts that change every build.
  nginx's own error pages don't show its version number.
- **Encrypted nightly backups.** The database, nginx, firewall and certificates are encrypted on
  the server and copied to a second VM every night, keeping 7 nights, at no extra cost.
- **No leaked metadata.** Photos are re-encoded with EXIF data (including GPS location) removed.

## Architecture

Everything below is live; fine-print doesn't send trades yet, and the dashboard page is
[#9](https://github.com/chasechipres/personal-website/issues/9).

```
visitors (HTTPS, SSE)        fine-print (separate host)
        │                        │ POST /api/ingest/trades
        │                        │ bearer token + Idempotency-Key
        ▼                        │
   Cloudflare ◄──────────────────┘
        │        CDN cache for static files, no cache for /api
        │
        ▼
      nginx ──────► static site (Next.js export)
        │
        └─ /api ──► Go API ──► Postgres   source of truth
                      │
                      └─────► Redis       cache + pub/sub
```

nginx, the static site, the Go API, Postgres and Redis all run on one VM.

- **The site** is static HTML/CSS/JS served by nginx and cached at Cloudflare's edge.
- **The API** is a single Go binary. It never connects to the trader; the trader pushes events to it.
- **Postgres** stores every trade. **Redis** caches computed summaries and fans live events out
  to every open dashboard.

## API

The Go service in [`api/`](api/), live at `https://chasechipres.com/api/`.

| Route | Does |
|---|---|
| `GET /api/health` | Liveness: `200 {"status":"ok","version":"..."}` while the process is up |
| `GET /api/ready` | Readiness: `200` when every dependency check passes, `503` with each check's state if not |
| `POST /api/ingest/trades` | fine-print reports a fill. Bearer token and `Idempotency-Key` required; see [Trade ingestion](#trade-ingestion) |
| `GET /api/summary?mode=paper` | P&L summary as percentages and counts (`mode` is `paper` or `live`); see [Live feed and summary cache](#live-feed-and-summary-cache) |
| `GET /api/live/trades` | Server-Sent Events stream: one `trade` event per new fill, a heartbeat every 25 seconds |

- **Small dependency list.** `net/http` routing and `log/slog` from the standard library; the
  only direct third-party modules are the [pgx](https://github.com/jackc/pgx) Postgres driver and
  the [go-redis](https://github.com/redis/go-redis) client.
- **Structured logs.** One JSON line per request with method, path, status, bytes, duration and a
  request ID. The ID is taken from `X-Request-ID` when it's safe to log, otherwise generated, and
  is echoed back in the response.
- **Fails safe.** A panic in a handler is logged with its stack and returns a plain `500`; error
  details stay in the log, not the response. Health responses are never cached.
- **Timeouts.** Header, read, write and idle timeouts, and a 16 KB header limit, so slow or stuck
  clients can't hold connections open.
- **Query time limit.** Postgres stops any query after 5 seconds, except during migrations.
- **Graceful shutdown.** On `SIGTERM` (what Docker sends) it stops accepting connections, ends open
  live streams (browsers reconnect to the new process on their own) and gives in-flight requests
  `SHUTDOWN_TIMEOUT` to finish.
- **Config from the environment.** Every setting is an env var with a safe default; see
  [`api/.env.example`](api/.env.example). Bad values stop startup with a clear message.
- **Small, locked-down container.** [`api/Dockerfile`](api/Dockerfile) cross-compiles a static
  binary into a distroless image (about 4 MB) with no shell, running as a non-root user. Docker's
  health check runs the binary itself (`/api -healthcheck`).

## Backend on the VM

[`deploy/docker-compose.yml`](deploy/docker-compose.yml) runs the API, Postgres and Redis.

- **Nothing new faces the internet.** Postgres and Redis are on an internal Docker network with no
  published ports and no route out. The API is published on `127.0.0.1:8080` only, and nginx
  proxies `/api/` to it, so every request still comes through Cloudflare and nginx.
- **Hardened containers.** Read-only filesystems where possible, all Linux capabilities dropped
  from the API, `no-new-privileges`, memory and process limits, and rotated logs.
- **nginx.** `/api/` gets a 64 KB body limit, short timeouts, the visitor's real IP from
  Cloudflare, and nginx's request ID passed to the API so both logs share it. `/api/live/` is set
  up for Server-Sent Events: no buffering and hour-long timeouts. One visitor can make 20 API requests a
  second, with bursts of 100; past that the answer is `429`.
- **One address.** `www.chasechipres.com` redirects to `chasechipres.com`.
- **Safe API releases.** Images are built off the VM (the VM's 1 OCPU stays free) and uploaded as
  a file. A root-owned script on the VM, the only thing the `deploy` user may run with sudo, loads
  the image, keeps the old one as `previous`, and switches over only if the new container passes
  its health check within 60 seconds; otherwise it puts the old one back by itself. Rollback is
  one command.
- **Redis holds nothing that matters.** It keeps no data on disk and evicts only cached summaries when
  it's full; Postgres is the source of truth.

## Trade ingestion

fine-print pushes each fill to `POST /api/ingest/trades`; the site never connects to the trader.

```http
POST /api/ingest/trades
Authorization: Bearer <INGEST_TOKEN>
Idempotency-Key: <unique per fill, 1-128 of A-Z a-z 0-9 . _ : ->
Content-Type: application/json

{"instrument": "NVDA 2026-12-24 200C", "symbol": "NVDA", "asset": "option", "side": "buy",
 "quantity": 2, "price": 3.45, "multiplier": 100, "filled_at": "2026-12-18T14:31:00Z", "mode": "paper"}
```

`instrument` is fine-print's position key: a stock symbol, a contract (`NVDA 2026-12-24 200C`) or
a debit spread (`NVDA 2026-12-24 200/210C`). `mode` is `paper` (default) or `live`. The answer is
`201 {"id", "idempotency_key", "received_at"}`.

- **Exactly once.** `idempotency_key` is unique in Postgres. A retry with the same key and the
  same trade gets the original `201` response back with `Idempotent-Replayed: true` and stores
  nothing new, even when many copies arrive at once. The same key with a different trade is
  refused with `422`.
- **Strict input.** One JSON object of at most 16 KB, no unknown fields, every field checked
  (sides, assets, symbol and contract format, positive quantity, multiplier 1 for stock and 100
  for options, fill time not in the future). All problems come back together in a `422`.
  Database constraints repeat the key rules.
- **Auth.** The token is compared in constant time; a missing or wrong one gets `401`. Without
  `INGEST_TOKEN` set, ingestion answers `503`.
- **Migrations** are SQL files in [`api/internal/store/migrations/`](api/internal/store/migrations/),
  embedded in the binary and applied in order at startup under a lock.
- **Tests** cover duplicates, 25 concurrent copies of one request, a reused key, malformed and
  oversized bodies, auth, and that error details never reach the response. The database tests
  run against a real Postgres in CI.

## Live feed and summary cache

What the dashboard ([#9](https://github.com/chasechipres/personal-website/issues/9)) will read.
Both are public, so neither ever shows a position's size, a price or a dollar amount.

```
fine-print ─POST─► API ─► Postgres (commit)
                    │
                    └─► Redis: INCR summary:gen:<mode> + PUBLISH trades:new   (one round trip)
                                          │
                     one listener goroutine per API process
                                          │
                                   hub ─► every open /api/live/trades stream
```

**Summary** (`GET /api/summary?mode=paper`):

```json
{"mode": "paper", "trades": 42, "closed_trades": 17, "open_positions": 3, "win_rate": 0.588,
 "realized_return_pct": 6.42, "last_trade_at": "2026-12-18T14:31:00Z", "computed_at": "..."}
```

- **P&L math.** Fills are matched first-in, first-out per instrument, longs and shorts, with the
  option multiplier. `realized_return_pct` is realized P&L over the cost basis of what was
  closed; `win_rate` is the share of closing fills that made money.
- **Cached until the next trade.** The summary is computed once and kept in Redis under a key that
  includes a per-mode generation number. Each new trade bumps the number in the same round trip
  that announces it, so the old entry is never served again, and a summary computed from older
  data while a trade lands can't overwrite the newer one. Entries also expire after 10 minutes.
  `X-Cache: hit` or `miss` says which happened.
- **No stampede.** When every open dashboard refetches right after a trade, one request queries
  Postgres and the rest wait for its result.
- **Works without Redis.** If Redis is down, even when the API starts, the summary is computed from
  Postgres every time, and the live feed picks up by itself once Redis is back.

**Live feed** (`GET /api/live/trades`):

```
retry: 5000

id: 43
event: trade
data: {"id":43,"instrument":"NVDA 2026-12-24 200C","symbol":"NVDA","asset":"option","side":"buy","mode":"paper","filled_at":"2026-12-18T14:31:00Z"}

: ping
```

- **One fan-out goroutine.** A single goroutine reads new trades from Redis pub/sub and hands each
  to every connected stream. Only new trades are announced, never replays of a retried request.
- **Announcements are retried.** fine-print never resends a stored trade, so if telling Redis about one
  fails, the API keeps it in memory (up to 1,000, in order) and tries again with growing waits. A trade
  can be announced twice if Redis answers too late, so readers should ignore an `id` they've seen.
- **Backpressure.** Each stream has a 32-event buffer, and handing an event over never waits. A
  client that falls that far behind (a phone in a tunnel) is disconnected instead of slowing
  everyone else; its browser reconnects after 5 seconds and refetches the summary. Each write
  also has a 10-second deadline.
- **Heartbeat.** A comment line every 25 seconds keeps idle streams open through Cloudflare, which
  closes connections after about 100 seconds of silence.
- **Limits.** At most 2,000 open streams (`LIVE_MAX_CLIENTS`), and 8 from one visitor address
  (`LIVE_MAX_PER_IP`); over either, the answer is `503` or `429` with `Retry-After`.
- **Logged on both ends.** Opening a stream (with the number open) and refusing one are logged right
  away; the request's own log line comes when the stream ends.
- **Outlives the server's timeouts.** Streams lift the normal 15-second read and 30-second write
  timeouts for themselves and use the per-write deadline instead.
- **Load tested.** [`api/internal/live/live_test.go`](api/internal/live/live_test.go) opens 1,000
  real HTTP streams plus 20 clients that connect and never read, and sends 100 events at 50 a
  second. Every reader gets every event (p99 about 16 ms on a 4-core machine), and exactly the 20
  stalled clients are dropped. Through nginx with TLS and Redis in Docker Compose, 1,000 streams
  got all 20 test trades with p50 13 ms and p99 22 ms from the ingest request to arrival.

## fine-print live dashboard

Planned. The centerpiece: a live view of the bot's trades and performance. The API side above is
built; the page is [#9](https://github.com/chasechipres/personal-website/issues/9).

- **Idempotent ingestion.** The trader sends each trade with an `Idempotency-Key`. A unique
  constraint in Postgres guarantees a retried request is stored exactly once, and the retry gets
  the original response back.
- **Concurrency.** One goroutine subscribes to new events and fans them out to every connected
  dashboard over Server-Sent Events, with backpressure so a slow client can't stall the rest.
- **Caching.** P&L summaries are computed once and cached in Redis, invalidated when a new trade
  arrives.
- **Read-only by design.** The site holds no brokerage credentials and cannot place trades.
  Performance is shown as percentages and normalized values.

## Roadmap

- [x] Design system: tokens, type scale, components, mobile and motion rules ([DESIGN.md](DESIGN.md))
- [x] **v1:** Next.js site with intro, profile links, project cards, light/dark toggle
- [x] Deploy script: atomic releases with one-command rollback
- [x] Deploy on merge to `main` with GitHub Actions ([#1](https://github.com/chasechipres/personal-website/issues/1))
- [x] Only accept web traffic from Cloudflare ([#2](https://github.com/chasechipres/personal-website/issues/2))
- [x] Server hygiene: backups, unused user, update cadence ([#3](https://github.com/chasechipres/personal-website/issues/3))
- [x] Custom 404 page and link previews ([#4](https://github.com/chasechipres/personal-website/issues/4))
- [ ] Rest of the quality pass: keyboard walkthrough, 200% text zoom, all links, light and dark mode on a real phone ([#4](https://github.com/chasechipres/personal-website/issues/4))
- [x] Go API skeleton: health check, config, structured logging, tests ([#5](https://github.com/chasechipres/personal-website/issues/5))
- [x] Run the API on the VM with Docker Compose ([#6](https://github.com/chasechipres/personal-website/issues/6))
- [x] Postgres schema and idempotent trade ingestion ([#7](https://github.com/chasechipres/personal-website/issues/7))
- [x] Redis caching and SSE live feed ([#8](https://github.com/chasechipres/personal-website/issues/8))
- [ ] Live fine-print dashboard ([#9](https://github.com/chasechipres/personal-website/issues/9))
- [ ] More projects, each with a short write-up

## Repo layout

```
web/      Next.js app (pages, components, project content)
deploy/   site deploy script, nginx config, server setup (deploy/server/), backend compose file and
          API deploy scripts (deploy/api/)
api/      Go API (cmd/api entry point, internal/ packages)
```

## Development

Tool versions are pinned in `mise.toml` so Windows and macOS builds match.

```bash
mise install                      # Node, pnpm and Go at the pinned versions
mise exec -C web -- pnpm install  # also turns on the git hooks in .githooks/
mise exec -C web -- pnpm dev      # http://localhost:3000
```

The API, from `api/`:

```bash
mise exec -- go run ./cmd/api                 # http://localhost:8080/api/health
LOG_FORMAT=text mise exec -- go run ./cmd/api # readable logs
mise exec -- go test -race ./...              # tests (CI also runs gofmt and go vet)

# The database tests need a Postgres; without TEST_DATABASE_URL they're skipped
docker run -d --rm --name api-test-db -p 127.0.0.1:55432:5432 -e POSTGRES_PASSWORD=test postgres:18-alpine
TEST_DATABASE_URL='postgres://postgres:test@127.0.0.1:55432/postgres?sslmode=disable' mise exec -- go test -race ./...
# Same for the Redis tests and TEST_REDIS_URL (they use database 15 and empty it)
docker run -d --rm --name api-test-redis -p 127.0.0.1:56379:6379 redis:8-alpine
TEST_REDIS_URL=redis://127.0.0.1:56379/15 mise exec -- go test -race ./internal/rdb/
mise exec -- go test -short ./...             # skips the 1,000-stream load test
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 mise exec -- go build -trimpath -o bin/api ./cmd/api  # for the VM
```

`pnpm install` sets `core.hooksPath` to `.githooks/`, whose `commit-msg` and `pre-push` hooks refuse Claude
attribution. To turn it on by hand: `git config core.hooksPath .githooks`.

[CLAUDE.md](CLAUDE.md) has the rules for Claude Code in this repo, including how it should test, report
progress and treat other agents, and [Ponytail](https://github.com/DietrichGebert/ponytail)'s rules for keeping
changes small.

Claude Code commands (in `.claude/skills/`):

| Command | Does |
|---|---|
| `/start-web-server` | Starts the dev server in the background on http://localhost:3000 |
| `/stop-web-server` | Stops whatever node process holds port 3000 |
| `/rollback` | Shows the live and previous releases, then (after you confirm) rolls back through the Deploy workflow |

The VM is ARM (`aarch64`): Go builds use `GOARCH=arm64`, and Docker images are built
for `linux/arm64`.

## Deploy

**Automatic:** open a pull request; once the [CI check](.github/workflows/ci.yml) passes, squash-merge
it. The [Deploy workflow](.github/workflows/deploy.yml) then runs lint, build, deploy and a live
check. To roll back, open Actions → Deploy → Run workflow →
`rollback`.

**From a laptop** (fallback, same script CI uses):

```bash
deploy/deploy.sh             # build web/, upload a new release, switch to it, verify
deploy/deploy.sh --rollback  # switch back to the previous release
```

- Each deploy lands in `/var/www/chasechipres/releases/<timestamp>/`; a `current` symlink is
  swapped in one atomic rename, so visitors never see a half-uploaded site. The last 5 releases
  are kept.
- nginx config lives in [`deploy/nginx/chasechipres.conf`](deploy/nginx/chasechipres.conf):
  hashed assets are cached for a year, HTML always revalidates.
- `DEPLOY_HOST` (default `chasechipres-deploy`) is an SSH host for the `deploy` user, usually an
  alias in `~/.ssh/config`. The server's IP is intentionally kept out of this repo so Cloudflare
  can't be bypassed; CI reads it from the `DEPLOY_HOST_IP` secret.
- Needs `mise`, `ssh`, `tar` and `curl`. On Windows, run it from Git Bash.

## API deploy

**Set up on the VM** (Dec 18, 2026). The one-time steps below are kept for rebuilding the server.

**One-time server setup** (over SSH as an admin user):

```bash
# 1. Docker Engine and the compose plugin, from Docker's apt repository
#    (https://docs.docker.com/engine/install/ubuntu/). Check with: sudo docker compose version

# 2. The compose file and its secrets, readable by root only
sudo install -d -m 750 /opt/chasechipres
sudo install -m 644 deploy/docker-compose.yml /opt/chasechipres/
sudo install -m 600 deploy/.env.example /opt/chasechipres/.env
sudoedit /opt/chasechipres/.env          # set POSTGRES_PASSWORD and INGEST_TOKEN, each to the output of:
                                         #   openssl rand -hex 32
                                         # (INGEST_TOKEN also goes into fine-print's config)

# 3. Start Postgres and Redis
sudo docker compose --project-directory /opt/chasechipres up -d --wait postgres redis

# 4. Let the deploy user upload images and run the update script, and nothing else
sudo install -d -o deploy -g deploy -m 750 /var/www/chasechipres/api-images
sudo install -m 755 deploy/api/update.sh /usr/local/sbin/chasechipres-api-update
echo 'deploy ALL=(root) NOPASSWD: /usr/local/sbin/chasechipres-api-update "", /usr/local/sbin/chasechipres-api-update --rollback' \
  | sudo tee /etc/sudoers.d/chasechipres-api >/dev/null
sudo chmod 440 /etc/sudoers.d/chasechipres-api && sudo visudo -cf /etc/sudoers.d/chasechipres-api

# 5. First API release: run Actions → Deploy API (or deploy/api/deploy.sh from a laptop)

# 6. nginx: proxy /api/ to the API
sudo cp /etc/nginx/sites-available/chasechipres /etc/nginx/sites-available/chasechipres.bak
sudo install -m 644 deploy/nginx/chasechipres.conf /etc/nginx/sites-available/chasechipres
sudo nginx -t && sudo systemctl reload nginx
curl -fsS https://chasechipres.com/api/health

# 7. nginx: room for live-feed viewers. Each viewer holds two connections (visitor and API), and
#    Ubuntu's default of 768 per worker on this 1-core VM caps the feed at about 380 viewers.
sudoedit /etc/nginx/nginx.conf           # in events { }: worker_connections 4096;
                                         # at the top level: worker_rlimit_nofile 8192;
sudo nginx -t && sudo systemctl reload nginx
```

8. **Cloudflare:** Caching → Cache Rules → create a rule: *URI Path starts with `/api/`* →
   *Bypass cache*. (Cloudflare doesn't cache JSON by default and the API sends `no-store`; the
   rule makes it explicit and covers the live feed.)

The `deploy` user's sudo rule allows exactly the two commands above (`""` means "with no
arguments"). The script only accepts an
image named `chasechipres-api:<git sha>`, and the compose file runs the API as a non-root user
with no capabilities, whatever the image says.

**Deploying the API:** merging a change in `api/` does it. The [Deploy API workflow](.github/workflows/api-deploy.yml)
runs the CI checks on `main`, builds the image for linux/arm64, uploads it, switches over (the API is away
for a few seconds) and checks `https://chasechipres.com/api/health` reports the new commit. If a check fails,
nothing ships; if the new version isn't healthy, the old one is put back and the run fails.

- Site-only changes, and changes to only the API's tests or `api/.env.example`, don't start it.
- A merged Dependabot pull request for the API's Go modules changes `api/go.mod`, so it deploys too.
- Merges close together deploy one at a time. If several are waiting, only the newest runs, and it includes the others.
- New migrations run when the new version starts, and going back to the old version doesn't undo them. Keep
  each one compatible with the version before it.
- To deploy `main` by hand: Actions → Deploy API → Run workflow → `deploy`, or `deploy/api/deploy.sh` from a
  laptop (which skips the checks).

**Rolling back:** the same workflow with `rollback`, or `deploy/api/deploy.sh --rollback`. On the
VM itself: `sudo chasechipres-api-update --rollback`. Revert the bad change on `main` too, or the next API
merge ships it again.

**After changing the nginx config, the compose file, `deploy/api/update.sh` or the settings in `.env`:** nothing
installs these on the VM by itself. If an API change needs one of them, install it before merging the API
change, because the merge deploys against what's on the VM. As an admin user, from an up-to-date clone:

```bash
# nginx: look at the difference first, and keep any line certbot added
diff /etc/nginx/sites-available/chasechipres deploy/nginx/chasechipres.conf
sudo cp /etc/nginx/sites-available/chasechipres /etc/nginx/chasechipres.bak-$(date +%Y%m%d%H%M%S)
sudo install -m 644 deploy/nginx/chasechipres.conf /etc/nginx/sites-available/chasechipres
sudo nginx -t && sudo systemctl reload nginx
sudo certbot renew --dry-run

# compose: recreates only the services whose settings changed
sudo diff /opt/chasechipres/docker-compose.yml deploy/docker-compose.yml
sudo cp /opt/chasechipres/docker-compose.yml /opt/chasechipres/docker-compose.yml.bak
sudo install -m 644 deploy/docker-compose.yml /opt/chasechipres/
sudo docker compose --project-directory /opt/chasechipres up -d --wait

# .env: edit it, then run the compose "up" line above
sudoedit /opt/chasechipres/.env

# update.sh
sudo install -m 755 deploy/api/update.sh /usr/local/sbin/chasechipres-api-update
```

**Operating it** on the VM: `cd /opt/chasechipres && sudo docker compose ps` for status, and
`sudo docker compose logs -f api` for logs.

## Server setup

One-time steps on the VM, run by hand over SSH. Nothing here is applied by CI.

**Cloudflare-only web traffic** ([#2](https://github.com/chasechipres/personal-website/issues/2)).
[`deploy/server/cloudflare-only.sh`](deploy/server/cloudflare-only.sh) firewalls ports 80 and 443
so only Cloudflare's published ranges can connect; SSH and other ports are untouched. A systemd
service applies it at boot and a timer refreshes the ranges daily. If a download fails or looks
wrong it keeps the last good list, and new rules are fully built before traffic switches to them.

```bash
sudo install -m 755 deploy/server/cloudflare-only.sh /usr/local/sbin/cloudflare-only
sudo install -m 644 deploy/server/cloudflare-only.{service,timer} /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now cloudflare-only.service cloudflare-only.timer
sudo cloudflare-only --status            # show the active rules
sudo cloudflare-only --off               # undo: open 80 and 443 to everyone again
```

The nginx config also has a catch-all default server, so a request that doesn't name
chasechipres.com (for example a scan of the bare IP) is refused even if the firewall is off.
Let's Encrypt already reaches the server through Cloudflare, since the domain resolves to
Cloudflare, so renewals keep working; check with `sudo certbot renew --dry-run`.

**Server hygiene** ([#3](https://github.com/chasechipres/personal-website/issues/3)). These live on
the VMs, not in this repo, and use only free resources.
- **Nightly backups.** A systemd timer (`chasechipres-backup.timer`, 03:30 UTC) dumps Postgres
  and archives `/etc/nginx`, the firewall script, units and saved rules, `/etc/letsencrypt` and the
  API's `/opt/chasechipres/.env`.
  The archive is encrypted with [age](https://age-encryption.org) to a public key, then pushed
  over the private network to a second VM, whose receiving key can only run the receive script.
  The newest 7 are kept. The decryption key never sits on the web server; keep a copy of it
  somewhere safe. A restore into a throwaway Postgres container matched the live row counts.
- **Unused login locked.** The image's default `opc` user was never used, so it's locked
  (`usermod -L -e 1 -s /usr/sbin/nologin opc`), not deleted. Undo with
  `sudo usermod -U -e '' -s /bin/sh opc`.
- **Monthly updates.** `monthly-update.timer` runs `apt-get full-upgrade` on the first Sunday of
  each month at 11:00 UTC, keeping edited config files, and reboots only if a package asks for it.
  Docker, nginx, the firewall and the compose stack are all set to start again after a reboot.
  Undo with `sudo systemctl disable --now monthly-update.timer`.
