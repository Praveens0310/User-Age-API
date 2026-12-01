// Smoke test for the User Age API — one pass over all five endpoints.
// Validates that the scripts, the API and the DB are wired up before a full
// load run. Not a load test: 1 VU, a handful of requests.
//
// Usage (from the repo root):
//   BASE_URL=http://localhost:3001 API_KEY=<key> API_KEY_HEADER=X-API-Key \
//     k6 run load-tests/smoke.js

import http from 'k6/http';
import { check } from 'k6';

const BASE_URL = __ENV.BASE_URL || 'http://localhost:3001';
const API_KEY = __ENV.API_KEY || '';
const API_KEY_HEADER = __ENV.API_KEY_HEADER || 'X-API-Key';

export const options = {
  vus: 1,
  iterations: 3,
  thresholds: {
    http_req_failed: ['rate==0'],
  },
};

function headers() {
  const h = { 'Content-Type': 'application/json' };
  if (API_KEY) {
    h[API_KEY_HEADER] = API_KEY;
  }
  return h;
}

export default function () {
  // 1. POST /users
  const create = http.post(
    `${BASE_URL}/users`,
    JSON.stringify({ name: `Smoke ${__VU}-${__ITER}`, dob: '1990-05-10' }),
    { headers: headers(), tags: { endpoint: 'POST /users' } },
  );
  check(create, { 'POST /users: 201': (r) => r.status === 201 });
  if (create.status !== 201) {
    console.error(`POST failed: ${create.status} ${create.body}`);
    return;
  }
  const id = JSON.parse(create.body).id;

  // 2. GET /users/:id
  const get = http.get(`${BASE_URL}/users/${id}`, {
    headers: headers(),
    tags: { endpoint: 'GET /users/:id' },
  });
  check(get, {
    'GET /users/:id: 200': (r) => r.status === 200,
    'GET /users/:id: age present': (r) => JSON.parse(r.body).age !== undefined,
  });

  // 3. PUT /users/:id
  const update = http.put(
    `${BASE_URL}/users/${id}`,
    JSON.stringify({ name: `Smoke ${__VU}-${__ITER} Updated`, dob: '1991-03-15' }),
    { headers: headers(), tags: { endpoint: 'PUT /users/:id' } },
  );
  check(update, { 'PUT /users/:id: 200': (r) => r.status === 200 });

  // 4. GET /users?page=1&limit=10 (list with pagination)
  const list = http.get(`${BASE_URL}/users?page=1&limit=10`, {
    headers: headers(),
    tags: { endpoint: 'GET /users (list)' },
  });
  check(list, {
    'GET /users (list): 200': (r) => r.status === 200,
    'GET /users (list): array': (r) => Array.isArray(JSON.parse(r.body)),
  });

  // 5. DELETE /users/:id
  const del = http.del(`${BASE_URL}/users/${id}`, null, {
    headers: headers(),
    tags: { endpoint: 'DELETE /users/:id' },
  });
  check(del, { 'DELETE /users/:id: 204': (r) => r.status === 204 });
}
