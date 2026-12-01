#!/usr/bin/env bash
# Security regression checks for the User Age API.
# Runs static checks, unit tests, a vulnerability scan, then boots the real
# server against the local PostgreSQL and probes it over HTTP.
#
# Requires: go, govulncheck, curl, and a PostgreSQL with the users table
# (see db/migrations/000001_create_users_table.up.sql).
# Env: DB_DSN, API_KEY (required); PORT (default 3000), RATE_LIMIT_RPM
# (default 100). A local .env file is sourced if present.
set -u
cd "$(dirname "$0")/.."

if [ -f .env ]; then set -a; # shellcheck disable=SC1091
  . ./.env; set +a; fi

: "${DB_DSN:?DB_DSN is not set (see .env.example)}"
: "${API_KEY:?API_KEY is not set (see .env.example)}"
PORT="${PORT:-3000}"
BASE="http://localhost:${PORT}"
PASS=0; FAIL=0

check() { # check <label> <expected> <actual>
  if [ "$2" = "$3" ]; then PASS=$((PASS+1)); echo "PASS: $1 ($3)";
  else FAIL=$((FAIL+1)); echo "FAIL: $1 (want $2, got $3)"; fi
}
check_contains() { # check_contains <label> <needle> <haystack>
  if printf '%s' "$3" | grep -qF "$2"; then PASS=$((PASS+1)); echo "PASS: $1";
  else FAIL=$((FAIL+1)); echo "FAIL: $1 (missing '$2' in: $3)"; fi
}
check_absent() { # check_absent <label> <needle> <haystack>
  if printf '%s' "$3" | grep -qF "$2"; then FAIL=$((FAIL+1)); echo "FAIL: $1 (found '$2' in: $3)";
  else PASS=$((PASS+1)); echo "PASS: $1"; fi
}

echo "== static checks =="
go vet ./... && PASS=$((PASS+1)) && echo "PASS: go vet" || { FAIL=$((FAIL+1)); echo "FAIL: go vet"; }
go test ./... >/tmp/cisco-p1-tests.log 2>&1 && PASS=$((PASS+1)) && echo "PASS: go test" || { FAIL=$((FAIL+1)); echo "FAIL: go test (see /tmp/cisco-p1-tests.log)"; }
# govulncheck is informational here, not pass/fail: 37 reachable findings
# remain in the Go 1.22.5 stdlib + x/net (fixable only with a Go >= 1.26
# toolchain — see docs/SECURITY.md). The count is reported so regressions
# are visible; the script fails only on vet/test/live-probe failures.
govulncheck ./... >/tmp/cisco-p1-govuln.log 2>&1
VULN_N=$(grep -oP 'affected by \K[0-9]+' /tmp/cisco-p1-govuln.log | head -1)
echo "INFO: govulncheck reports ${VULN_N:-?} reachable vulnerabilities (baseline 37, see docs/SECURITY.md)"

echo "== boot server =="
# Build a real binary (not `go run`): killing the server must kill the
# process actually listening, or a stale server keeps port 3000 and its
# rate-limit counters for the next run.
go build -o /tmp/cisco-p1-check-server ./cmd/server/main.go || { echo "FAIL: go build"; exit 1; }
DB_DSN="$DB_DSN" API_KEY="$API_KEY" PORT="$PORT" RATE_LIMIT_RPM=10 /tmp/cisco-p1-check-server >/tmp/cisco-p1-server.log 2>&1 &
SRV=$!
trap 'kill $SRV 2>/dev/null; wait $SRV 2>/dev/null' EXIT
for _ in $(seq 1 30); do curl -fs -o /dev/null -H "X-API-Key: $API_KEY" "$BASE/users" && break; sleep 1; done

echo "== live probes (RATE_LIMIT_RPM=10 for this run; validation/404 probes run before the limit is spent) =="
NOAUTH=$(curl -s -o /dev/null -w '%{http_code}' -X POST "$BASE/users" -H 'Content-Type: application/json' -d '{"name":"NoAuth","dob":"1990-05-10"}')
check "unauthenticated POST rejected" 401 "$NOAUTH"
WRONG=$(curl -s -o /dev/null -w '%{http_code}' "$BASE/users" -H "X-API-Key: wrong-key")
check "wrong API key rejected" 401 "$WRONG"
AUTH_RESP=$(curl -s -w '\n%{http_code}' -X POST "$BASE/users" -H "X-API-Key: $API_KEY" -H 'Content-Type: application/json' -d '{"name":"Sec Check","dob":"1990-05-10"}')
AUTH_CODE=$(printf '%s' "$AUTH_RESP" | tail -1)
AUTH_BODY=$(printf '%s' "$AUTH_RESP" | head -n 1)
check "authenticated POST works" 201 "$AUTH_CODE"
CREATED_ID=$(printf '%s' "$AUTH_BODY" | python3 -c "import json,sys; print(json.load(sys.stdin).get('id',''))" 2>/dev/null)
HDRS=$(curl -s -D - -o /dev/null -H "X-API-Key: $API_KEY" "$BASE/users")
check_contains "X-Content-Type-Options: nosniff" "X-Content-Type-Options: nosniff" "$HDRS"
check_contains "X-Frame-Options: DENY" "X-Frame-Options: DENY" "$HDRS"
check_contains "Content-Security-Policy present" "Content-Security-Policy:" "$HDRS"
LONGNAME=$(python3 -c "print('A'*101)")
LONG=$(curl -s -w '\n%{http_code}' -X POST "$BASE/users" -H "X-API-Key: $API_KEY" -H 'Content-Type: application/json' -d "{\"name\":\"$LONGNAME\",\"dob\":\"1990-05-10\"}")
check "101-char name rejected" 400 "$(printf '%s' "$LONG" | tail -1)"
check_absent "validation error leaks no internals" "max" "$(printf '%s' "$LONG" | head -1)"
LEAK=$(curl -s -w '\n%{http_code}' "$BASE/does-not-exist")
check "unknown route is 404, not 500" 404 "$(printf '%s' "$LEAK" | tail -1)"
check_absent "404 body leaks no internals" "Cannot GET" "$(printf '%s' "$LEAK" | head -1)"
check_contains "404 body is generic with request_id" "request_id" "$(printf '%s' "$LEAK" | head -1)"
python3 -c "print('{\"name\":\"' + 'B'*100000 + '\",\"dob\":\"1990-05-10\"}')" > /tmp/cisco-p1-big-body.json
BIG=$(curl -s -w '\n%{http_code}' -X POST "$BASE/users" -H "X-API-Key: $API_KEY" -H 'Content-Type: application/json' --data-binary @/tmp/cisco-p1-big-body.json)
check "100KB body rejected" 413 "$(printf '%s' "$BIG" | tail -1)"
# Cleanup probe data by id (before the rate-limit hammer, while budget remains).
if [ -n "${CREATED_ID:-}" ]; then
  DEL_CODE=$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "$BASE/users/$CREATED_ID" -H "X-API-Key: $API_KEY")
  check "cleanup DELETE works" 204 "$DEL_CODE"
fi
# Rate limit: 10/min budget, 9 spent above; hammer until 429.
RL=200; for _ in $(seq 1 10); do RL=$(curl -s -o /dev/null -w '%{http_code}' -H "X-API-Key: $API_KEY" "$BASE/users"); [ "$RL" = 429 ] && break; done
check "rate limit triggers 429" 429 "$RL"

echo "== result: $PASS passed, $FAIL failed =="
[ "$FAIL" = 0 ]
