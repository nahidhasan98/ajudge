# Deploying AJudge v2

AJudge v2 is one container. It holds the API and the React frontend in a
single static binary (`ajudge`) and the v1 importer (`ajudge-import`), and it
needs PostgreSQL. `compose.yml` runs both.

## 1. Configure

```bash
cp .env.example .env
```

Production values in `.env`:

| Variable | Value |
|---|---|
| `POSTGRES_PASSWORD` | a long random password (only for `compose.yml`) |
| `APP_BASE_URL` | the public URL, e.g. `https://ajudge.net` (used in emailed links) |
| `COOKIE_SECURE` | `true` (the site must be served over HTTPS) |
| `TRUST_PROXY_HEADERS` | `true` behind the proxy below, so rate limits and Turnstile see the real client IP |
| `VJUDGE_*`, `TOPH_*` | the bot accounts submissions go through |
| `SMTP_*` | outgoing mail for verification and password reset; without it emails are only logged |
| `TURNSTILE_SITE_KEY`, `TURNSTILE_SECRET` | Cloudflare Turnstile keys to stop sign-up bots (optional) |

`DATABASE_URL`, `HTTP_ADDR` and `LOG_FORMAT` are set by `compose.yml`.
Migrations run on start (`MIGRATE_ON_START=true`).

## 2. Start

```bash
docker compose up -d --build
docker compose ps          # app should become "healthy"
docker compose logs -f app
```

The app listens on `127.0.0.1:8080` only (change with `AJUDGE_PORT`).
Postgres has no published port.

## 3. HTTPS proxy

Any reverse proxy works; it must not buffer the event streams
(`/api/v1/submissions/stream`, `/api/v1/contests/{id}/stream`). With Caddy:

```
ajudge.net {
	reverse_proxy 127.0.0.1:8080 {
		flush_interval -1
	}
}
```

With nginx, add `proxy_buffering off;` and `proxy_read_timeout 1h;` for
`/api/v1/` and pass `X-Forwarded-For`.

## 4. Import v1 data (once)

The target database must be empty apart from migrations. Dump v1 with
`mongodump`, restore it into a Mongo the container can reach, then:

```bash
docker compose run --rm --entrypoint ajudge-import app \
  -mongo "mongodb://host.docker.internal:27017" -db ajudge -dry-run
```

Read the report (renamed usernames, skipped rows), then run again without
`-dry-run`. The import is one transaction: it either all lands or nothing does.
On Linux, add `--add-host=host.docker.internal:host-gateway` or use the Mongo
host's address.

## Upgrades

```bash
git pull
docker compose up -d --build
```

Shutdown is graceful: in-flight requests finish and the verdict worker stops
cleanly. New migrations apply on start.

## Backups

```bash
docker compose exec -T postgres pg_dump -U ajudge -Fc ajudge > ajudge-$(date +%F).dump
```

Restore into an empty database:

```bash
docker compose exec -T postgres pg_restore -U ajudge -d ajudge --clean --if-exists < ajudge-2026-12-01.dump
```

## Health

`GET /healthz` returns `{"status":"ok"}`. The image's `HEALTHCHECK` runs
`ajudge healthcheck`, since the distroless image has no shell or curl.
