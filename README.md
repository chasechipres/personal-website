# chasechipres.com

Source for [chasechipres.com](https://chasechipres.com): a personal site, a home for my projects,
and a live dashboard for [fine-print](#fine-print-live-dashboard), my news-driven trading agent.

> **Status:** v1 is live. The static site and deploy pipeline are done. The Go API's foundation is
> in the repo but not deployed yet; the database, live feed and dashboard are next. Built in the open: see the [roadmap](#roadmap) and
> [issues](https://github.com/chasechipres/personal-website/issues).

## Stack

| Layer | Tech | Status |
|---|---|---|
| Frontend | Next.js (static export), React, TypeScript | Live |
| Serving | nginx | Live |
| Edge | Cloudflare (DNS, CDN, TLS) | Live |
| Hosting | Oracle Cloud, Ubuntu 24.04 on ARM (VM.Standard.A1.Flex, 1 OCPU / 6 GB) | Live |
| API | Go (standard library, `log/slog`) | In repo, not deployed |
| Database | Postgres | Planned |
| Cache and live fan-out | Redis | Planned |
| Containers | Docker Compose | Planned |
| CI/CD | GitHub Actions | Live |

## Capabilities

What's running today.

**Deploys and operations**
- **Pull-request workflow.** `main` is protected: changes land through squash-merged pull
  requests, and a required CI check (site install, lint and build; API format, vet, tests and an
  arm64 build) must pass first. Force-pushes and
  branch deletion are blocked, and the rules have no admin bypass.
- **No Claude attribution.** A `commit-msg` hook refuses commit messages with Claude
  Co-Authored-By lines, the `noreply@anthropic.com` address, session links or "Generated with Claude
  Code" footers, and the `no-attribution` check runs the same rule on every PR's commits, title and
  description (the title and description become the squash commit on `main`). `.claude/settings.json`
  turns Claude Code's own attribution off.
- **Continuous deployment.** Every merge to `main` that touches the site is linted, built and
  deployed by GitHub Actions. Deploys are serialized, so two merges can't race each other.
- **Atomic releases.** Every deploy uploads to its own `releases/<timestamp>/` folder, then a
  `current` symlink is swapped with a single rename. Visitors get the old site or the new one,
  never a mix.
- **One-click rollback.** Run the Deploy workflow with "rollback" (or `deploy/deploy.sh --rollback`
  locally) to point `current` back at the previous release instantly, with no rebuild or re-upload.
- **Release retention.** The 5 most recent releases are kept on the server; older ones are pruned
  on each deploy.
- **Post-deploy verification.** The deploy script fetches the live page through Cloudflare and
  fails loudly (with the rollback command) if the new content isn't being served.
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
- **Lean media.** The hero photo is resized for the web (1600 px, ~260 KB).

**Frontend**
- **Project cards.** Each card has a screenshot or preview, a one-line pitch, tech tags, and
  GitHub and live demo links. [Whiteboard](https://chasechipres.github.io/whiteboard/)
  (coding interview practice with a hint coach) and [Runway](https://chasechipres.github.io/runway/)
  (a private money overview that runs on your own computer; the demo uses made-up data) open their
  live demos; [playlist-porter](https://chasechipres.github.io/playlist-porter/) (import CSV
  playlists into Spotify) is the real tool, so its button says "Visit site"; fine-print is a "coming soon" preview
  that links to its public code until its dashboard ships. Projects are listed in
  `web/src/content/projects.ts`, and screenshots load lazily as compressed 800×500 JPEGs.
- **Light and dark themes.** Follows the system setting by default; a toggle saves the choice.
  An inline script applies it before first paint, so there's no flash of the wrong theme.
- **Design tokens.** Every color, size, radius and shadow comes from [DESIGN.md](DESIGN.md).
- **Mobile-first.** No horizontal scrolling at 375 px, 44 px minimum tap targets, safe-area
  insets for notched phones.
- **Accessible.** Keyboard focus rings, labeled controls, decorative graphics hidden from screen
  readers, `prefers-reduced-motion` respected.

**Security and privacy**
- **Origin IP kept out of the repo.** Deploys use an SSH alias, so the public source doesn't
  reveal the server's address behind Cloudflare.
- **Least-privilege deploys.** CI deploys as a dedicated `deploy` user that can only write the
  website folder (no sudo, no port forwarding), using its own key stored as a GitHub secret. The
  server's host key is pinned, so CI won't talk to an impostor.
- **Hardened access.** SSH is key-only (no passwords); only ports 22, 80 and 443 are open;
  security updates install automatically.
- **No leaked metadata.** Photos are re-encoded with EXIF data (including GPS location) removed.

## Architecture

The target design. Today the visitor → Cloudflare → nginx → static site path is live; the API,
database and live feed are on the [roadmap](#roadmap).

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

The Go service in [`api/`](api/). It isn't deployed yet: running it on the VM is
[#6](https://github.com/chasechipres/personal-website/issues/6).

| Route | Does |
|---|---|
| `GET /api/health` | Liveness: `200 {"status":"ok","version":"..."}` while the process is up |
| `GET /api/ready` | Readiness: `200` when every dependency check passes, `503` with each check's state if not (Postgres and Redis checks arrive with them) |

- **Standard library only.** `net/http` routing and `log/slog`; no framework or third-party
  modules yet.
- **Structured logs.** One JSON line per request with method, path, status, bytes, duration and a
  request ID. The ID is taken from `X-Request-ID` when it's safe to log, otherwise generated, and
  is echoed back in the response.
- **Fails safe.** A panic in a handler is logged with its stack and returns a plain `500`; error
  details stay in the log, not the response. Health responses are never cached.
- **Timeouts.** Header, read, write and idle timeouts, and a 16 KB header limit, so slow or stuck
  clients can't hold connections open.
- **Graceful shutdown.** On `SIGTERM` (what Docker sends) it stops accepting connections and gives
  in-flight requests `SHUTDOWN_TIMEOUT` to finish.
- **Config from the environment.** Every setting is an env var with a safe default; see
  [`api/.env.example`](api/.env.example). Bad values stop startup with a clear message.

## fine-print live dashboard

Planned. The centerpiece: a live view of the bot's trades and performance.

- **Idempotent ingestion.** The trader sends each trade with an `Idempotency-Key`. A unique
  constraint in Postgres guarantees a retried request is stored exactly once, and the retry gets
  the original response back.
- **Concurrency.** One goroutine subscribes to new events and fans them out to every connected
  dashboard over Server-Sent Events, with backpressure so a slow client can't stall the rest.
- **Caching.** P&L summaries are computed once and cached in Redis, invalidated when a new trade
  arrives. Public read endpoints get short edge caching at Cloudflare.
- **Read-only by design.** The site holds no brokerage credentials and cannot place trades.
  Performance is shown as percentages and normalized values.

## Roadmap

- [x] Design system: tokens, type scale, components, mobile and motion rules ([DESIGN.md](DESIGN.md))
- [x] **v1:** Next.js site with intro, profile links, project cards, light/dark toggle
- [x] Deploy script: atomic releases with one-command rollback
- [x] Deploy on merge to `main` with GitHub Actions ([#1](https://github.com/chasechipres/personal-website/issues/1))
- [ ] Only accept web traffic from Cloudflare ([#2](https://github.com/chasechipres/personal-website/issues/2))
- [ ] Server hygiene: backups, unused user, update cadence ([#3](https://github.com/chasechipres/personal-website/issues/3))
- [ ] Pre-launch quality pass: custom 404, social preview, keyboard and zoom checks ([#4](https://github.com/chasechipres/personal-website/issues/4))
- [x] Go API skeleton: health check, config, structured logging, tests ([#5](https://github.com/chasechipres/personal-website/issues/5))
- [ ] Run the API on the VM with Docker Compose ([#6](https://github.com/chasechipres/personal-website/issues/6))
- [ ] Postgres schema and idempotent trade ingestion ([#7](https://github.com/chasechipres/personal-website/issues/7))
- [ ] Redis caching and SSE live feed ([#8](https://github.com/chasechipres/personal-website/issues/8))
- [ ] Live fine-print dashboard ([#9](https://github.com/chasechipres/personal-website/issues/9))
- [ ] Live GitHub activity card ([#10](https://github.com/chasechipres/personal-website/issues/10))
- [ ] More projects, each with a short write-up

## Repo layout

```
web/      Next.js app (pages, components, project content)
deploy/   deploy script, nginx config and server setup (deploy/server/)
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
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 mise exec -- go build -trimpath -o bin/api ./cmd/api  # for the VM
```

`pnpm install` sets `core.hooksPath` to `.githooks/`, whose `commit-msg` hook refuses Claude
attribution. To turn it on by hand: `git config core.hooksPath .githooks`.

Claude Code commands (in `.claude/skills/`):

| Command | Does |
|---|---|
| `/start-web-server` | Starts the dev server in the background on http://localhost:3000 |
| `/stop-web-server` | Stops whatever node process holds port 3000 |
| `/rollback` | Shows the live and previous releases, then (after you confirm) rolls back through the Deploy workflow |

The VM is ARM (`aarch64`): Go builds use `GOARCH=arm64`, and Docker images will be built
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
