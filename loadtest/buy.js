// 1000 buyers compete for 1 item at the same moment.
//   k6 run -e MODE=unsafe loadtest/buy.js
//   k6 run -e MODE=safe   loadtest/buy.js
import http from 'k6/http';
import { sleep } from 'k6';
import { Counter, Trend } from 'k6/metrics';

const MODE = __ENV.MODE;
if (MODE !== 'unsafe' && MODE !== 'safe') {
  throw new Error('Set MODE to unsafe or safe');
}
const BASE = __ENV.BASE_URL || 'http://127.0.0.1:8080';
const BUYERS = 1000;
const STOCK = 1;
const JSON_HEADERS = { headers: { 'Content-Type': 'application/json' } };

// 409 means sold out, not a failed request.
http.setResponseCallback(http.expectedStatuses(200, 201, 409));

const sold = new Counter('buyers_succeeded');
const soldOut = new Counter('buyers_rejected');
const failed = new Counter('request_errors');
const buyTime = new Trend('buy_duration', true);

export const options = {
  scenarios: {
    flash_sale: { executor: 'per-vu-iterations', vus: BUYERS, iterations: 1, maxDuration: '60s' },
  },
  summaryTrendStats: ['med', 'p(95)', 'max'],
  // Passes only if exactly the available stock is sold. Unsafe mode is expected to fail.
  thresholds: {
    buyers_succeeded: [`count==${STOCK}`],
    request_errors: ['count==0'],
  },
};

export function setup() {
  const res = http.post(`${BASE}/reset`, JSON.stringify({ stock: STOCK }), JSON_HEADERS);
  if (res.status !== 200) throw new Error(`Reset failed, is the server running? status=${res.status}`);
  return { startAt: Date.now() + 5000 };
}

export default function (data) {
  // Open connections gradually over 3 seconds so the OS accept queue does not
  // overflow, then hold every buyer until the same moment.
  sleep((__VU * 3) / BUYERS);
  http.get(`${BASE}/stats`);
  sleep(Math.max(0, data.startAt - Date.now()) / 1000);

  const res = http.post(`${BASE}/buy-${MODE}`, JSON.stringify({ user_id: __VU }), JSON_HEADERS);
  buyTime.add(res.timings.duration);
  sold.add(res.status === 201 ? 1 : 0);
  soldOut.add(res.status === 409 ? 1 : 0);
  failed.add(res.status !== 201 && res.status !== 409 ? 1 : 0);
}

export function teardown() {
  const s = http.get(`${BASE}/stats`).json();
  console.log(`[${MODE}] initial stock=${STOCK} | orders in database=${s.orders} | final stock=${s.stock}`);
}
