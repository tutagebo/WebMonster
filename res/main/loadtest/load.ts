import { check } from 'k6';
import execution from 'k6/execution';
import { SharedArray } from 'k6/data';
import http from 'k6/http';
import { Counter, Rate } from 'k6/metrics';
import type { Options } from 'k6/options';

type Workload = 'events' | 'frontend' | 'mixed' | 'history';
type Endpoint = 'events' | 'frontend' | 'attendance_summary' | 'attendance_history' | 'workout_summary' | 'workout_records';
type Dataset = {
  users: number; days: number; events: number; seed: number;
  baseDate: string; generatorVersion: string; recordCount: number;
};
type Account = { email: string; token: string };
type SessionFile = { schemaVersion: number; dataset: Dataset; expiresAt: string; accounts: Account[] };
type Summary = {
  metrics: Record<string, {
    values: Record<string, number>;
    thresholds?: Record<string, { ok: boolean }>;
  }>;
};

function numberEnv(name: string, fallback: number, integer = false): number {
  const value = Number(__ENV[name] ?? fallback);
  if (!Number.isFinite(value) || value <= 0 || (integer && !Number.isSafeInteger(value))) {
    throw new Error(`${name} must be a positive ${integer ? 'integer' : 'number'}`);
  }
  return value;
}

const baseUrl = (__ENV.BASE_URL ?? 'http://127.0.0.1:8088').replace(/\/+$/, '');
if (!/^https?:\/\/[^/?#\s@]+(?:\/[^?#\s]*)?$/.test(baseUrl)) {
  throw new Error('BASE_URL must be an http(s) URL without credentials, query or fragment');
}
const workload = (__ENV.WORKLOAD ?? 'events') as Workload;
if (!['events', 'frontend', 'mixed', 'history'].includes(workload)) {
  throw new Error('WORKLOAD must be events, frontend, mixed or history');
}
function sessionFile(): SessionFile {
  if (!__ENV.SESSIONS_FILE) throw new Error('history requires SESSIONS_FILE from res/testdata/seed.py --sessions-file');
  const file = JSON.parse(open(__ENV.SESSIONS_FILE)) as SessionFile;
  const d = file.dataset;
  if (file.schemaVersion !== 1 || !d || d.generatorVersion !== 'v2'
    || !Number.isSafeInteger(d.users) || d.users < 1 || d.users > 10000
    || !Number.isSafeInteger(d.days) || d.days < 1 || d.days > 365
    || !Number.isSafeInteger(d.events) || d.events < 1 || d.events > 100
    || !Number.isSafeInteger(d.seed) || d.seed < 0 || d.seed > 4294967295
    || !Number.isSafeInteger(d.recordCount) || d.recordCount < 1
    || !/^\d{4}-\d{2}-\d{2}$/.test(d.baseDate)
    || !Number.isFinite(Date.parse(d.baseDate))
    || !Number.isFinite(Date.parse(file.expiresAt)) || Date.parse(file.expiresAt) <= Date.now()
    || !Array.isArray(file.accounts) || file.accounts.length !== d.users) {
    throw new Error('Invalid or expired session file; prepare a new file for this dataset');
  }
  const emails = new Set<string>();
  const tokens = new Set<string>();
  for (const account of file.accounts) {
    if (!account || !/^demo\d{5}@example\.test$/.test(account.email) || !/^[0-9a-f]{64}$/.test(account.token)
      || emails.has(account.email) || tokens.has(account.token)) {
      throw new Error('Invalid or duplicate demo account in session file');
    }
    emails.add(account.email);
    tokens.add(account.token);
  }
  return file;
}
// SharedArray prevents a full copy of 10,000 credentials per VU.
const metadata = new SharedArray<{ dataset: Dataset; expiresAt: string }>('dataset', () => {
  if (!__ENV.SESSIONS_FILE && workload !== 'history') return [];
  const file = sessionFile();
  return [{ dataset: file.dataset, expiresAt: file.expiresAt }];
});
const accounts = new SharedArray<Account>('demo accounts', () =>
  workload === 'history' ? sessionFile().accounts : []);
const dataset = metadata[0]?.dataset;
const repeatIndex = numberEnv('REPEAT_INDEX', 1, true);
const repeatCount = numberEnv('REPEAT_COUNT', 1, true);
if (repeatIndex > repeatCount) throw new Error('REPEAT_INDEX must not exceed REPEAT_COUNT');
const rate = numberEnv('RATE', 5, true);
const duration = __ENV.DURATION ?? '1m';
const timeout = __ENV.REQUEST_TIMEOUT ?? '5s';
const preAllocatedVUs = numberEnv('PRE_ALLOCATED_VUS', 20, true);
const maxVUs = numberEnv('MAX_VUS', 200, true);
const p95ms = numberEnv('P95_MS', 500);
const maxErrorRate = Number(__ENV.MAX_ERROR_RATE ?? 0.01);
if (!Number.isFinite(maxErrorRate) || maxErrorRate < 0 || maxErrorRate >= 1) {
  throw new Error('MAX_ERROR_RATE must be between 0 (inclusive) and 1 (exclusive)');
}
if (maxVUs < preAllocatedVUs) {
  throw new Error('MAX_VUS must be at least PRE_ALLOCATED_VUS');
}
for (const [name, value] of [['DURATION', duration], ['REQUEST_TIMEOUT', timeout]]) {
  if (!/^(?:\d+(?:\.\d+)?(?:ms|s|m|h))+$/.test(value) || !/[1-9]/.test(value)) {
    throw new Error(`${name} must be a positive duration, for example 30s or 5m`);
  }
}

const historyEndpoints: Endpoint[] = ['attendance_summary', 'attendance_history', 'workout_summary', 'workout_records'];
const endpoints: Endpoint[] = workload === 'mixed' ? ['events', 'frontend']
  : workload === 'history' ? historyEndpoints : [workload];
const thresholds: NonNullable<Options['thresholds']> = {
  http_reqs: ['count>0'],
  http_req_failed: [`rate<=${maxErrorRate}`],
  request_errors: [`rate<=${maxErrorRate}`],
  checks: [`rate>=${1 - maxErrorRate}`],
  dropped_iterations: ['count==0'],
};
for (const endpoint of endpoints) {
  thresholds[`http_req_duration{endpoint:${endpoint},expected_response:true}`] = [`p(95)<=${p95ms}`];
}

export const options: Options = {
  scenarios: {
    load: {
      executor: 'constant-arrival-rate',
      rate,
      timeUnit: '1s',
      duration,
      preAllocatedVUs,
      maxVUs,
      gracefulStop: '10s',
    },
  },
  thresholds,
  maxRedirects: 0,
  summaryTrendStats: ['avg', 'min', 'med', 'max', 'p(95)', 'p(99)'],
};

// Count 200 only as an HTTP success: redirects must not hide a wrong target.
http.setResponseCallback(http.expectedStatuses(200));
const rateLimited = new Counter('responses_429');
const serverErrors = new Counter('responses_5xx');
const clientErrors = new Counter('responses_other_4xx');
const transportErrors = new Counter('transport_errors');
const bodyErrors = new Counter('response_body_errors');
const requestErrors = new Rate('request_errors');

export default function (): void {
  // One iteration sends one request, so RATE is the offered total RPS.
  // Mixed mode is deterministic: four DB reads followed by one HTML request.
  const iteration = execution.scenario.iterationInTest;
  const endpoint: Endpoint = workload === 'mixed' ? (iteration % 5 === 4 ? 'frontend' : 'events')
    : workload === 'history'
      ? historyEndpoints[(iteration + Math.floor(iteration / accounts.length)) % historyEndpoints.length]
      : workload;
  const paths: Record<Endpoint, string> = {
    events: '/api/v1/events', frontend: '/',
    attendance_summary: '/api/v1/attendances/me/summary',
    attendance_history: `/api/v1/attendances/me?month=${dataset?.baseDate.slice(0, 7)}`,
    workout_summary: '/api/v1/workouts/me/summary', workout_records: '/api/v1/workouts/me/records',
  };
  // Visit every user before repeating; shift endpoint choice on each complete pass.
  const account = workload === 'history' ? accounts[iteration % accounts.length] : undefined;
  const path = paths[endpoint];
  const response = http.get(`${baseUrl}${path}`, {
    timeout,
    responseType: 'text',
    tags: { endpoint, name: endpoint },
    cookies: account ? { binbin_session: { value: account.token, replace: true } } : undefined,
  });

  let correctBody = false;
  if (response.status === 200) {
    const contentType = String(response.headers['Content-Type'] ?? '').toLowerCase();
    if (endpoint === 'events' && contentType.includes('application/json')) {
      try { correctBody = Array.isArray(response.json()); } catch { /* Bad JSON fails the check. */ }
    } else if (endpoint === 'frontend' && contentType.includes('text/html')) {
      correctBody = /<!doctype html|<html(?:\s|>)/i.test(String(response.body));
    } else if (workload === 'history' && contentType.includes('application/json')) {
      try {
        const body = response.json() as Record<string, unknown> | unknown[];
        if (endpoint === 'attendance_history' || endpoint === 'workout_records') {
          correctBody = Array.isArray(body) && body.length > 0;
        } else if (body && !Array.isArray(body)) {
          correctBody = endpoint === 'workout_summary'
            ? body.recordCount === dataset!.days * 2 && Array.isArray(body.exercises)
            : body.totalDays === dataset!.days;
        }
      } catch { /* Bad JSON fails the check. */ }
    }
  }
  check(response, {
    'status and response body are correct': () => response.status === 200 && correctBody,
  }, { endpoint });
  requestErrors.add(response.status !== 200 || !correctBody, { endpoint });
  rateLimited.add(response.status === 429 ? 1 : 0);
  serverErrors.add(response.status >= 500 && response.status <= 599 ? 1 : 0);
  clientErrors.add(response.status >= 400 && response.status < 500 && response.status !== 429 ? 1 : 0);
  transportErrors.add(response.status === 0 ? 1 : 0);
  bodyErrors.add(response.status === 200 && !correctBody ? 1 : 0);
}

export function handleSummary(data: Summary): Record<string, string> {
  const value = (name: string, key: string): number | undefined => data.metrics[name]?.values[key];
  const format = (n: number | undefined, suffix = ''): string =>
    n === undefined ? 'n/a' : `${n.toFixed(2)}${suffix}`;
  const gates = Object.values(data.metrics).flatMap(metric => Object.values(metric.thresholds ?? {}));
  const passed = gates.length > 0 && gates.every(gate => gate.ok);
  const lines = [
    `PowerID load test: ${passed ? 'PASS' : 'FAIL'}`,
    `Target: ${baseUrl} | workload=${workload} | offered=${rate} RPS | duration=${duration}`,
    `Requests: ${format(value('http_reqs', 'count'))} | achieved RPS: ${format(value('http_reqs', 'rate'))}`,
    `HTTP failures: ${format(value('http_req_failed', 'rate') === undefined ? undefined : value('http_req_failed', 'rate')! * 100, '%')}`,
    `Request error rate (HTTP or body): ${format(value('request_errors', 'rate') === undefined ? undefined : value('request_errors', 'rate')! * 100, '%')}`,
    `Checks passed: ${format(value('checks', 'rate') === undefined ? undefined : value('checks', 'rate')! * 100, '%')}`,
    `Dropped iterations: ${value('dropped_iterations', 'count') ?? 0}`,
    `HTTP 429: ${value('responses_429', 'count') ?? 0} | HTTP 5xx: ${value('responses_5xx', 'count') ?? 0}`,
    `Other HTTP 4xx: ${value('responses_other_4xx', 'count') ?? 0} | transport: ${value('transport_errors', 'count') ?? 0} | invalid body: ${value('response_body_errors', 'count') ?? 0}`,
  ];
  for (const endpoint of endpoints) {
    const metric = `http_req_duration{endpoint:${endpoint},expected_response:true}`;
    lines.push(`${endpoint} HTTP 200 requests: avg=${format(value(metric, 'avg'), 'ms')}, p95=${format(value(metric, 'p(95)'), 'ms')}`);
  }
  const output: Record<string, string> = { stdout: lines.join('\n') + '\n' };
  if (__ENV.SUMMARY_JSON) {
    output[__ENV.SUMMARY_JSON] = JSON.stringify({
      finishedAt: new Date().toISOString(),
      configuration: {
        baseUrl, workload, rate, duration, timeout, preAllocatedVUs, maxVUs, p95ms, maxErrorRate,
        revision: __ENV.REVISION ?? 'unknown',
        workingTree: __ENV.WORKING_TREE ?? 'unknown',
        dataset: dataset ?? null, repeatIndex, repeatCount,
        experimentLabel: __ENV.EXPERIMENT_LABEL ?? '',
      },
      passed,
      summary: data,
    }, null, 2) + '\n';
  }
  return output;
}
