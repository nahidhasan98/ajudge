# AJudge v2 backend

The rewrite lives beside the old code until it reaches feature parity; then the old packages are removed.

## Layout

```
cmd/ajudge/            main: config, wiring, graceful shutdown
internal/config/       settings from environment variables (.env in development)
internal/domain/       core types and errors, no dependencies
internal/judge/        Judge interface + Registry (which adapter serves which OJ)
  webclient/           per-judge HTTP client: cookies, rate limit, circuit breaker
  statement/           sanitizing third-party statement HTML, KaTeX → TeX
  vjudge/  toph/       adapters; parsers tested against saved pages in testdata/
  livetest/            real submissions, only with `-tags live`
internal/service/      business rules (search fan-out, routing to adapters)
internal/handler/      HTTP: JSON in/out, error → status mapping
```

Dependencies point inwards: handler → service → judge → domain.

## Run

```bash
cp .env.example .env   # fill in the bot accounts
go run ./cmd/ajudge     # listens on :8080
```

## API (so far)

| Method | Path | Notes |
|---|---|---|
| GET | `/healthz` | |
| GET | `/api/v1/judges` | origin judges we can serve |
| GET | `/api/v1/problems?q=&oj=` | search; `unavailable` lists judges that failed |
| GET | `/api/v1/problems/{oj}/{id}` | statement: sections (sanitized HTML), samples, limits, `submitAllowed` |
| GET | `/api/v1/problems/{oj}/{id}/languages` | |

Errors look like `{"error": {"code": "not_found", "message": "..."}}`.

## Tests

```bash
go test ./internal/...                     # offline, uses saved pages
go test -tags live -v ./internal/judge/livetest/   # real submissions; needs the env vars
```
