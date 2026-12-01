// Staged load test for the User Age API — covers all five endpoints.
//
// Usage (from the repo root):
//   BASE_URL=http://localhost:3001 API_KEY=<key> API_KEY_HEADER=X-API-Key \
//     k6 run load-tests/load.js
//
// Env vars (all optional except BASE_URL when the API is not on :3001):
//   BASE_URL        Base URL of the API under test (default http://localhost:3001)
//   API_KEY         API key sent on every request (omit when the API has no auth)
//   API_KEY_HEADER  Header carrying the API key (default "X-API-Key")
//   SEED_USERS      Users created in setup() for read traffic (default 200)
//   READ_RATIO      Fraction of iterations that are read-only (default 0.6)
//
// Design:
// - setup() seeds SEED_USERS users so GET/PUT/DELETE-by-id traffic hits real rows.
// - Each VU iteration is either:
//     * read-only (60%): GET /users/:id on a random seeded user + GET /users?page&limit
//     * full CRUD cycle (40%): POST -> GET -> PUT -> DELETE on a user it just created
//   so every endpoint is exercised under load with realistic ids, and the table
//   does not grow unboundedly (CRUD iterations create then delete one row).
// - Every request is tagged with `endpoint` so k6 reports per-endpoint latency
//   and error rates. Thresholds are goals, not pass/fail gates for the report:
//   the numbers in load-tests/results/ are what was actually measured.

import http from 'k6/http';
import { check, sleep } from 'k6';
import { Trend, Rate } from 'k6/metrics';
import { textSummary } from 'https://jslib.k6.io/k6-summary/0.0.1/index.js';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:3001';
const API_KEY = __ENV.API_KEY || '';
const API_KEY_HEADER = __ENV.API_KEY_HEADER || 'X-API-Key';
const SEED_USERS = parseInt(__ENV.SEED_USERS || '200', 10);
const READ_RATIO = parseFloat(__ENV.READ_RATIO || '0.6');

const crudDuration = new Trend('crud_cycle_duration');
const errorRate = new Rate('errors');

export const options = {
  stages: [
    { duration: '30s', target: 10 }, // warm-up
    { duration: '1m', target: 50 }, // ramp
    { duration: '1m', target: 100 }, // peak
    { duration: '30s', target: 0 }, // ramp-down
  ],
  thresholds: {
    http_req_failed: ['rate<0.01'],
    http_req_duration: ['p(95)<1000'],
    // Per-endpoint thresholds: these also make k6 report per-endpoint
    // latency in the end-of-test summary (otherwise only the aggregate is shown).
    'http_req_duration{endpoint:POST /users}': ['p(95)<1000'],
    'http_req_duration{endpoint:GET /users/:id}': ['p(95)<1000'],
    'http_req_duration{endpoint:PUT /users/:id}': ['p(95)<1000'],
    'http_req_duration{endpoint:DELETE /users/:id}': ['p(95)<1000'],
    'http_req_duration{endpoint:GET /users (list)}': ['p(95)<1000'],
  },
};

function headers() {
  const h = { 'Content-Type': 'application/json' };
  if (API_KEY) {
    h[API_KEY_HEADER] = API_KEY;
  }
  return h;
}

function checkOk(res, label) {
  const ok = check(res, { [`${label}: status ${res.status}`]: (r) => r.status >= 200 && r.status < 300 });
  if (!ok) {
    errorRate.add(1);
  }
  return ok;
}

export function setup() {
  const ids = [];
  for (let i = 0; i < SEED_USERS; i++) {
    const payload = JSON.stringify({
      name: `Seed User ${i}`,
      dob: `19${70 + (i % 30)}-0${1 + (i % 9)}-1${i % 9}`,
    });
    const res = http.post(`${BASE_URL}/users`, payload, {
      headers: headers(),
      tags: { endpoint: 'POST /users (seed)' },
    });
    if (res.status === 201) {
      ids.push(JSON.parse(res.body).id);
    }
  }
  console.log(`setup: seeded ${ids.length}/${SEED_USERS} users`);
  return { ids };
}

function readFlow(ids) {
  const id = ids[Math.floor(Math.random() * ids.length)];
  const get = http.get(`${BASE_URL}/users/${id}`, {
    headers: headers(),
    tags: { endpoint: 'GET /users/:id' },
  });
  checkOk(get, 'GET /users/:id');

  const page = 1 + Math.floor(Math.random() * 5);
  const limit = [10, 25, 50][Math.floor(Math.random() * 3)];
  const list = http.get(`${BASE_URL}/users?page=${page}&limit=${limit}`, {
    headers: headers(),
    tags: { endpoint: 'GET /users (list)' },
  });
  checkOk(list, 'GET /users (list)');
}

function crudFlow() {
  const start = Date.now();
  const suffix = `${__VU}-${__ITER}-${Date.now()}`;
  const create = http.post(
    `${BASE_URL}/users`,
    JSON.stringify({ name: `Load User ${suffix}`, dob: '1992-07-04' }),
    { headers: headers(), tags: { endpoint: 'POST /users' } },
  );
  if (!checkOk(create, 'POST /users')) {
    return;
  }
  const id = JSON.parse(create.body).id;

  const get = http.get(`${BASE_URL}/users/${id}`, {
    headers: headers(),
    tags: { endpoint: 'GET /users/:id' },
  });
  checkOk(get, 'GET /users/:id');

  const update = http.put(
    `${BASE_URL}/users/${id}`,
    JSON.stringify({ name: `Load User ${suffix} Updated`, dob: '1993-08-15' }),
    { headers: headers(), tags: { endpoint: 'PUT /users/:id' } },
  );
  checkOk(update, 'PUT /users/:id');

  const del = http.del(`${BASE_URL}/users/${id}`, null, {
    headers: headers(),
    tags: { endpoint: 'DELETE /users/:id' },
  });
  checkOk(del, 'DELETE /users/:id');
  crudDuration.add(Date.now() - start);
}

export default function (data) {
  if (Math.random() < READ_RATIO) {
    readFlow(data.ids);
  } else {
    crudFlow();
  }
  sleep(0.2);
}

export function teardown(data) {
  // Best-effort cleanup of seeded users so repeated runs start from a clean table.
  for (const id of data.ids) {
    http.del(`${BASE_URL}/users/${id}`, null, {
      headers: headers(),
      tags: { endpoint: 'DELETE /users/:id (teardown)' },
    });
  }
  console.log(`teardown: removed ${data.ids.length} seeded users`);
}

export function handleSummary(data) {
  return {
    'load-tests/results/load-summary.json': JSON.stringify(data, null, 2),
    'load-tests/results/load-summary.txt': textSummary(data, { indent: ' ', enableColors: false }),
    stdout: textSummary(data, { indent: ' ', enableColors: false }),
  };
}
