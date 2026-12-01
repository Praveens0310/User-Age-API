# Load / Scale Testing — User Age API

k6 load tests for all five endpoints, run against the real API backed by the
real local PostgreSQL database. No mocked services, no invented numbers: every
figure below comes from the k6 runs recorded in `results/`.

## Scripts

| File | Purpose |
| --- | --- |
| `smoke.js` | 1 VU, 3 iterations — one pass over all five endpoints. Run this first to prove the API, auth and DB are wired up. |
| `load.js` | Staged load test: 10 → 50 → 100 VUs over 3 minutes (see profile below). 60% read-only iterations (GET by id + paginated list), 40% full CRUD cycles (POST → GET → PUT → DELETE). `setup()` seeds 200 users for read traffic; `teardown()` removes them, so repeated runs start from a clean table. |
| `per_endpoint.py` | Stdlib-only helper that turns k6 raw JSON output (`--out json=...`) into a per-endpoint p50/p95/p99 table. |

## Running

```bash
# 1. Start the API (needs DB_DSN + API_KEY since the secure-coding hardening)
PORT=3001 \
DB_DSN="postgres://myuser:mypassword@localhost:5432/userdb?sslmode=disable" \
API_KEY="<your key>" \
RATE_LIMIT_RPM=100000 \
go run ./cmd/server

# 2. Smoke test (proves wiring; ~1s)
BASE_URL=http://localhost:3001 API_KEY="<your key>" k6 run load-tests/smoke.js

# 3. Staged load test (~3 min)
BASE_URL=http://localhost:3001 API_KEY="<your key>" \
  k6 run --out json=load-tests/results/load-raw.jsonl load-tests/load.js

# 4. Per-endpoint breakdown from the raw output
python3 load-tests/per_endpoint.py load-tests/results/load-raw.jsonl
```

Environment variables (all read by the scripts, nothing hardcoded):

| Variable | Default | Notes |
| --- | --- | --- |
| `BASE_URL` | `http://localhost:3001` | Base URL of the API under test |
| `API_KEY` | _(none)_ | Sent as the `X-API-Key` header. Omit only if the API has no auth. Never commit a real key. |
| `API_KEY_HEADER` | `X-API-Key` | Header carrying the key, if the server ever changes it |
| `SEED_USERS` | `200` | Users created in `setup()` for read traffic |
| `READ_RATIO` | `0.6` | Fraction of iterations that are read-only |

The raw `--out json` file is ~150 MB for a full run and is **not** committed.
`results/` keeps the k6 summary JSON, the readable summary text and the
per-endpoint table — enough to reproduce and audit the numbers. Re-run step 3
to regenerate the raw file.

## Measured results — definitive run (secured code)

- **Date:** 1 December 2026, ~22:21 IST (16:51 UTC)
- **Measured against commit:** `eb8f383481eaeffc420277552a54da8a5844e42e`
  ("Secure coding: OWASP Top 10 hardening" — API-key auth, per-IP rate
  limiting, Fiber 2.52.9)
- **API under test:** `go build ./cmd/server`, started on `localhost:3001`
  against local PostgreSQL 16 (`userdb`, role `myuser`), same VM as k6
- **Env for the run:** `API_KEY` set (local-only test key, never committed),
  header `X-API-Key`, `RATE_LIMIT_RPM=100000`
- **Why the rate limit was raised:** the limiter is per-IP and all k6 traffic
  comes from `127.0.0.1`, so the default 100/min budget would throttle the
  test itself (the peak rate here is ~15,000 req/min). Raising it isolates
  API + database performance from the limiter; the limiter's own behaviour
  (429s at the default 100/min) is covered by the secure-coding project's
  unit tests, not by this load test.
- **Exact command:**
  `BASE_URL=http://localhost:3001 API_KEY=<key> k6 run --out json=load-tests/results/load-raw.jsonl load-tests/load.js`
- **VU profile (in `load.js`):** 30s ramp to 10 VUs → 1 min ramp to 50 VUs →
  1 min at 100 VUs → 30s ramp-down. Total 3 min.
- **Totals:** 16,071 iterations, 45,454 requests, **0 failed requests
  (0.00%)**, 45,054/45,054 checks passed. Full CRUD cycle (4 requests):
  median 297 ms, p95 1,391 ms.
- **Throughput:** 252.1 req/s sustained over the 180 s window.
- **Thresholds:** all passed — overall `http_req_duration` p95 413 ms
  (< 1,000 ms goal) and every per-endpoint p95 < 1,000 ms.

### Per-endpoint breakdown (from `results/load-raw.jsonl`, via `per_endpoint.py`)

| Endpoint | Reqs | Req/s | Err % | p50 (ms) | p95 (ms) | p99 (ms) | Max (ms) |
| --- | --- | --- | --- | --- | --- | --- | --- |
| GET /users/:id | 16,071 | 89.1 | 0.00 | 13.4 | 407.5 | 597.8 | 1,076.1 |
| GET /users (list, page/limit) | 9,615 | 53.3 | 0.00 | 11.4 | 401.5 | 583.2 | 912.6 |
| POST /users | 6,456 | 35.8 | 0.00 | 15.8 | 407.7 | 591.1 | 970.8 |
| PUT /users/:id | 6,456 | 35.8 | 0.00 | 25.3 | 486.3 | 689.1 | 1,070.9 |
| DELETE /users/:id | 6,456 | 35.8 | 0.00 | 21.4 | 485.5 | 680.4 | 970.8 |
| **Overall** | **45,454** | **252.1** | **0.00** | **14.3** | **413.4** | **604.2** | **1,076.1** |

(Seed/teardown requests — 200 POSTs + 200 DELETEs at 1 VU, outside the load
window — are excluded from the table above; they ran at < 1 ms median.)

### What the numbers actually show

- **No failures under load.** Zero 4xx/5xx, zero timeouts, zero failed checks
  at 100 VUs. The API did not error — it slowed.
- **Heavy latency tail, not a slow median.** Median latency is ~11–25 ms per
  endpoint, but p95 is ~400–490 ms and p99 ~580–690 ms. The same requests at
  1 VU (seed/teardown) complete in under 1 ms, so the tail grows with
  concurrency. Writes (PUT/DELETE) tail slightly worse than reads.
- **Most likely cause (evidence, not proof):** everything runs on one small
  shared VM — the Go server, PostgreSQL 16 and k6 itself share ~1.5 CPUs and
  ~6 GB RAM, and another build job was running concurrently during the test.
  Under 100 VUs the server, the database and the load generator contend for
  the same CPU. This is a property of the test environment, not a proven
  bottleneck in the code: no single endpoint, query or handler stands out
  (all five endpoints degrade together and by a similar factor), and there
  were no DB errors or connection failures. Separating the load generator
  from the API/DB host, and profiling server CPU vs. Postgres wait time at
  peak VU, are the next steps before blaming any component.
- **Auth/rate-limit overhead is negligible here:** an identical-profile run
  against the pre-hardening commit `7a46b6f` (no auth, no limiter) measured
  227 req/s, p95 590 ms, 0 errors — the secured build measured slightly
  *better* (252 req/s, p95 413 ms), within run-to-run variation on a shared
  VM. The X-API-Key check and limiter do not measurably slow the API.

## Honest limits

- **Local-only.** Single VM, loopback network, one PostgreSQL instance, no
  TLS, no reverse proxy. These numbers say nothing about production
  throughput or latency.
- **Small scale.** Peak is 100 VUs / ~250 req/s for 3 minutes. No soak test,
  no spike test, no test of the default `RATE_LIMIT_RPM=100` behaviour
  (that would just measure the limiter returning 429s).
- **Shared host noise.** k6, the API and PostgreSQL share the same CPU, and
  other work ran on the VM during the test, so repeat runs will vary.
  Re-run before quoting these numbers anywhere.
- **Seeded data is tiny.** Read traffic hits 200 seeded rows; the list
  endpoint was tested with `limit` 10/25/50 only, on a near-empty table.
  Behaviour on a large table (index use, pagination cost) is untested.
