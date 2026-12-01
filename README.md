# User Age API

A RESTful API built with Go for managing users. The API stores user data (name, dob) in a PostgreSQL database and dynamically calculates their age when requested.

## Features

- **Architecture:** Layered design with handlers, services, repositories, and models.
- **Dynamic Calculation:** Age is calculated at runtime without being persisted in the database.
- **Database Access:** Typesafe database queries generated using SQLC.
- **Logging:** Structured logging implemented with Uber Zap.
- **Validation:** Input payload validation using go-playground/validator.
- **Middleware:** Custom middleware for request ID injection and request duration logging.
- **Pagination:** Supported on the list users endpoint.

## Tech Stack

- Go 1.22
- GoFiber v2.52.9
- PostgreSQL
- SQLC
- Uber Zap
- go-playground/validator

## Getting Started

> **Security:** the API now requires an API key on every request
> (`X-API-Key` header) and refuses to start without `DB_DSN` and `API_KEY`
> set — there are no default credentials. See [docs/SECURITY.md](docs/SECURITY.md)
> for the full OWASP hardening notes. Copy `.env.example` to `.env` and fill
> in real values first.

### Running with Docker Compose (Recommended)

To start both the PostgreSQL database and the API server, run:

```bash
docker-compose up --build
```

The database migrations will run automatically on startup. The API will be available at `http://localhost:3000`.

### Running Locally (Without Docker)

1. Start a local PostgreSQL database instance and create a database named `userdb`.
2. Apply the migration located in `db/migrations/000001_create_users_table.up.sql`.
3. Set your environment variables (required — no defaults for secrets):
   ```bash
   export DB_DSN="postgres://myuser:<password>@localhost:5432/userdb?sslmode=disable"
   export API_KEY="<a long random key, e.g. output of: openssl rand -hex 32>"
   export PORT="3000"              # optional, default 3000
   export RATE_LIMIT_RPM="100"     # optional, default 100 requests/minute/IP
   ```
4. Run the server:
   ```bash
   go run cmd/server/main.go
   ```

### Running Tests

To execute the unit tests for the dynamic age calculation logic:

```bash
go test ./internal/service/... -v
```

### Load Testing

k6 scripts covering all five endpoints live in `load-tests/` (staged profile:
10 → 50 → 100 VUs). See `load-tests/README.md` for how to run them and for
the measured results (local-only: 252 req/s, p95 413 ms, 0% errors at
100 VUs against the secured build).

To run the full security regression suite (vet, tests, govulncheck, and live
probes against a locally running server):

```bash
bash scripts/security_checks.sh
```

## API Endpoints

All endpoints require the `X-API-Key` header (see [Security](#security)).

### 1. Create a User
**POST** `/users`

**Request:**
```json
{
  "name": "Alice",
  "dob": "1990-05-10"
}
```

**Response:** (`201 Created`)
```json
{
  "id": 1,
  "name": "Alice",
  "dob": "1990-05-10"
}
```

### 2. Get User by ID
**GET** `/users/:id`

**Response:** (`200 OK`)
```json
{
  "id": 1,
  "name": "Alice",
  "dob": "1990-05-10",
  "age": 36
}
```

### 3. Update a User
**PUT** `/users/:id`

**Request:**
```json
{
  "name": "Alice Updated",
  "dob": "1991-03-15"
}
```

**Response:** (`200 OK`)
```json
{
  "id": 1,
  "name": "Alice Updated",
  "dob": "1991-03-15"
}
```

### 4. Delete a User
**DELETE** `/users/:id`

**Response:** (`204 No Content`)

### 5. List All Users
**GET** `/users?page=1&limit=10`

**Response:** (`200 OK`)
```json
[
  {
    "id": 1,
    "name": "Alice Updated",
    "dob": "1991-03-15",
    "age": 35
  }
]
```

## Security

Hardened against the OWASP Top 10 — see [docs/SECURITY.md](docs/SECURITY.md)
for the full issue → fix → verification mapping, curl before/after evidence,
and honest limits:

- **No default credentials** — the server fails fast without `DB_DSN` and `API_KEY`; secrets live in `.env` (gitignored), never in code or compose files.
- **API-key auth** on all endpoints (`X-API-Key`, constant-time comparison).
- **Rate limiting** — 100 req/min/IP by default, via `RATE_LIMIT_RPM`.
- **Security headers** on every response (CSP, `X-Frame-Options`, HSTS, …).
- **Generic error responses** with a `request_id`; internals stay in server logs.
- **Input validation** — `name` max 100 chars, 64 KiB body limit, server timeouts.
- **Dependency scanning** — `govulncheck` run; Fiber and brotli upgraded to fixed versions (see `docs/SECURITY.md` for the residual stdlib findings, which need a newer Go toolchain).

## Project Structure

```text
/cmd/server/main.go       # Entry point
/config/                  # Configuration loading
/db/migrations/           # SQL migration files
/db/sqlc/                 # Auto-generated SQLC code
/db/query/                # SQL queries used by SQLC
/internal/
├── handler/              # HTTP handlers
├── repository/           # Database abstraction layer
├── service/              # Core business logic
├── routes/               # API route definitions
├── middleware/           # Fiber middlewares
├── models/               # Request/Response DTOs
└── logger/               # Uber Zap logger setup
```
