# Security — OWASP Top 10 Hardening

This document records the security hardening applied to the User Age API
(Project 1 — Secure coding, OWASP Top 10) and how each fix was verified.
All verification below was done against the real PostgreSQL database on
`localhost:5432` and the real HTTP server on port 3000 — no mocks.

## OWASP mapping: issue → fix → verification

| # | OWASP / CWE | Issue (before) | Fix (this change) | Verification |
|---|-------------|----------------|-------------------|--------------|
| 1 | A07:2021, A02:2021 | Hardcoded default DB credentials: `config/config.go` defaulted `DB_DSN` to `postgres://myuser:mypassword@localhost:5432/userdb?sslmode=disable`; `docker-compose.yml` committed `POSTGRES_PASSWORD: mypassword` | No default credentials anywhere. `LoadConfig()` fails fast if `DB_DSN` or `API_KEY` is unset. Compose reads secrets from `.env` (`${POSTGRES_PASSWORD:?…}`); `.env` is gitignored, `.env.example` holds placeholders only | Server exits `fatal` without `DB_DSN` / `API_KEY` (log: `Invalid configuration`); `grep -r mypassword --include='*.go' --include='*.yml' .` returns nothing outside git history |
| 2 | A01:2021 | No authentication or authorization — all five endpoints open | `middleware.APIKeyAuth`: `X-API-Key` header, `crypto/subtle` constant-time comparison, generic 401. Key from env `API_KEY` | Unauthenticated `POST /users` → 401; wrong key → 401; correct key → 201 (see evidence) |
| 3 | A07:2021, A04:2021 | No rate limiting | Fiber `limiter` middleware, per-IP budget `RATE_LIMIT_RPM` req/min (default 100, env-configurable for load testing), 429 `{"error":"rate limit exceeded"}` | With `RATE_LIMIT_RPM=5`, requests 1–5 → 200, 6+ → 429 (see evidence) |
| 4 | A05:2021 | No security headers | `middleware.SecurityHeaders` on every response: `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `X-XSS-Protection: 1; mode=block`, `Referrer-Policy`, `Permissions-Policy`, `Content-Security-Policy: default-src 'none'; frame-ancestors 'none'`, `Strict-Transport-Security` | `curl -i` shows all headers on 200 and 401 responses; unit test asserts each header |
| 5 | A05:2021, CWE-209 | Error responses leaked internals: `ErrorHandler` returned `err.Error()` verbatim; `GET /nope` returned `500 {"error":"Cannot GET /nope"}` | Central `ErrorHandler` logs the full error server-side (Zap, with request ID) and returns a generic message + `request_id` only. Handlers return generic messages; validator detail goes to the log, never the client | `GET /does-not-exist` → `404 {"error":"not found","request_id":"…"}`; server log still contains `Cannot GET /does-not-exist` (see evidence) |
| 6 | A04:2021 | Weak input validation: `name` only `validate:"required"` (500-char names accepted); no body-size limit | `name` now `validate:"required,max=100"` (create + update). Body capped at 64 KiB twice: Fiber `BodyLimit` (server level) + `middleware.BodySizeLimit` (Content-Length check) → 413 | 101-char name → 400 `{"error":"Validation failed"}`; 100 KB body → 413 `{"error":"request too large"}` with a non-empty `request_id` |
| 7 | A05:2021 | No server timeouts | Fiber `ReadTimeout: 10s`, `WriteTimeout: 10s`, `IdleTimeout: 60s` | Code inspection (`cmd/server/main.go`); not load-tested — see Limits |
| 8 | A06:2021 | Dependency / base-image age unverified; Dockerfile ran as root on Alpine 3.18 / Go 1.21 | `govulncheck` run (see below). Fixed what the pinned toolchain allows: `brotli` v1.0.5 → v1.2.7, Fiber v2.50.0 → v2.52.9 (fixes BodyParser-crash CVE GO-2025-3845). Dockerfile: `golang:1.22-alpine`, `alpine:3.22`, non-root `app` user (`USER app`) | `go vet` clean, `go build` clean, `go test ./...` passes; govulncheck summary below |

Already safe before this change (verified, not broken): all SQL uses
`$1`/`$2` bound parameters (SQLC); pagination clamped (limit 1–100,
page ≥ 1); IDs parsed via `strconv.Atoi` (non-numeric → 400).

## Running securely

```bash
cp .env.example .env   # then fill in real values; .env is gitignored
# Generate a strong key: openssl rand -hex 32
export DB_DSN="postgres://myuser:<password>@localhost:5432/userdb?sslmode=disable"
export API_KEY="<your key>"
export RATE_LIMIT_RPM=100   # optional; default 100
go run ./cmd/server/main.go
```

Every request must carry the key:

```bash
curl -X POST http://localhost:3000/users \
  -H "X-API-Key: $API_KEY" -H 'Content-Type: application/json' \
  -d '{"name":"Alice","dob":"1990-05-10"}'
```

With Docker Compose, set `POSTGRES_PASSWORD` and `API_KEY` in `.env` first —
compose refuses to start without them (`${VAR:?…}`).

## Verification evidence (captured 1 Dec 2026)

### BEFORE — original code (commit `7a46b6f`)

```
$ curl -i -X POST http://localhost:3000/users -d '{"name":"Before Test","dob":"1990-05-10"}'
HTTP/1.1 201 Created                      # no auth required
$ curl -i http://localhost:3000/nope
HTTP/1.1 500 Internal Server Error
{"error":"Cannot GET /nope"}              # internal detail leaked, wrong status
$ curl -X POST ... -d '{"name":"<500 A's>","dob":"1990-05-10"}'
HTTP 201                                  # 500-char name accepted
# Response headers: only Date, Content-Type, Content-Length, X-Request-Id
```

### AFTER — this change

```
$ curl -i -X POST http://localhost:3000/users -d '{"name":"NoAuth",...}'
HTTP/1.1 401 Unauthorized
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
X-Xss-Protection: 1; mode=block
{"error":"unauthorized","request_id":"c75e8f39-..."}
$ curl -i -X POST http://localhost:3000/users -H "X-API-Key: $API_KEY" -d '{"name":"After Test","dob":"1990-05-10"}'
HTTP/1.1 201 Created
X-Content-Type-Options: nosniff
X-Frame-Options: DENY
X-Xss-Protection: 1; mode=block
Referrer-Policy: strict-origin-when-cross-origin
Permissions-Policy: camera=(), microphone=(), geolocation=()
Content-Security-Policy: default-src 'none'; frame-ancestors 'none'
Strict-Transport-Security: max-age=31536000; includeSubDomains
X-Ratelimit-Limit: 100
{"id":5979,"name":"After Test","dob":"1990-05-10"}
$ curl ... -d '{"name":"<101 A's>",...}'   # → 400 {"error":"Validation failed","request_id":"…"}
$ curl http://localhost:3000/does-not-exist # → 404 {"error":"not found","request_id":"…"}
$ curl --data-binary @100KB.json ...        # → 413 {"error":"request too large","request_id":"…"}
# RATE_LIMIT_RPM=5: requests 1–5 → 200, 6–8 → 429 {"error":"rate limit exceeded"}
# Full CRUD re-verified with auth: GET by id 200 (age 36), PUT 200, LIST 200, DELETE 204, GET deleted 404.
# Server log still records internals, e.g.:
# {"msg":"Fiber error","request_id":"81cdbc95-…","status":404,"error":"Cannot GET /does-not-exist",…}
```

### Automated checks

```bash
bash scripts/security_checks.sh   # go vet + go test + govulncheck + live probes
go test ./...                      # config, handler, middleware, service — all pass
```

New tests: `config/config_test.go` (fail-fast without `DB_DSN`/`API_KEY`,
`RATE_LIMIT_RPM` parsing), `internal/middleware/middleware_test.go`
(auth allow/deny, every security header, body-size 413, limiter 429),
`internal/handler/user_handler_test.go` (101-char name → 400 generic,
100-char name → 201, future DOB → 400, error bodies carry `request_id`).

### govulncheck (1 Dec 2026, Go 1.22.5 toolchain)

- Before fixes: **39** reachable vulnerabilities.
- After fixes: **37** reachable vulnerabilities — all in the Go 1.22.5
  standard library (32: `crypto/x509`, `crypto/tls`, `net/http`, `net/url`,
  `encoding/*`, …) and `golang.org/x/net` v0.17.0 (5).
- Fixed in this change: `GO-2026-6888` (brotli → v1.2.7) and `GO-2025-3845`
  (Fiber BodyParser crash → v2.52.9).
- Remaining fixes require a newer Go toolchain: stdlib issues are fixed in
  Go 1.24.8–1.26.x; `x/net` is fixed in v0.60.0, which itself requires
  Go 1.26 (verified: upgrading `x/net` pulled the go1.26.0 toolchain, so
  the upgrade was reverted to keep the pinned Go 1.22.5 toolchain).
  Rebuild with Go ≥ 1.26 to clear them, and bump the Dockerfile builder
  from `golang:1.22-alpine` to `golang:1.26-alpine` at the same time.

## Honest limits — what this does NOT do

- **API-key auth is not user auth.** One shared secret, no per-user
  accounts, roles, rotation, or revocation. It is the right fit for a
  single-service demo API; it is not a substitute for OAuth2/JWT with
  per-user authorization if this API ever serves multiple users.
- **No TLS.** The server listens on plain HTTP; `Strict-Transport-Security`
  is set but only takes effect behind TLS. Terminate TLS at a reverse proxy
  or load balancer in any non-local deployment, and switch the DSN to
  `sslmode=require` (or `verify-full`) — `sslmode=disable` is local-dev only.
- **In-memory rate limiting.** The Fiber limiter keeps counters in process
  memory: limits do not survive restarts and are per-instance, so they do
  not hold across replicas. Use a shared store (e.g. Redis) for multi-instance
  deployments.
- **Docker image not build-verified.** Docker is unavailable on the build VM,
  so the `Dockerfile` (newer bases, non-root user) and `docker-compose.yml`
  (env-based secrets) were reviewed but never built or run. Verify with
  `docker compose up --build` before relying on them, and scan the image
  (e.g. `docker scout` / Trivy) — the Alpine base was not vulnerability-scanned here.
- **Timeouts not load-tested.** Read/write/idle timeouts are set in code but
  slow-client behaviour was not measured (see the load-testing project).
- **Residual known vulnerabilities.** 37 reachable govulncheck findings remain
  (stdlib + `x/net`), fixable only with a Go ≥ 1.26 toolchain — see above.
- **No WAF, audit log shipping, or secret rotation.** Logs go to stdout via
  Zap; there is no centralised audit trail, intrusion detection, or key
  rotation process.
