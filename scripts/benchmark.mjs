import { performance } from "node:perf_hooks";
import { setTimeout as delay } from "node:timers/promises";

const port = Number(process.env.CLOUDPULSE_WEB_PORT ?? 5173);
if (!Number.isInteger(port) || port < 1 || port > 65535) throw new Error("Invalid local web port");
const origin = "http://127.0.0.1:" + port;
const historyTo = new Date(process.env.CLOUDPULSE_BENCHMARK_TO ?? Math.floor(Date.now() / 60_000) * 60_000);
if (!Number.isFinite(+historyTo) || +historyTo > Date.now()) throw new Error("Invalid historical end time");
const historyFrom = new Date(+historyTo - 900_000);
const endpoints = {
  summary: "/api/telemetry/summary?window=60",
  history: "/api/telemetry/history?service=cloudpulse-api&interval=1m&from=" +
    encodeURIComponent(historyFrom.toISOString()) + "&to=" + encodeURIComponent(historyTo.toISOString()),
  service: "/api/operations/services/cloudpulse-api",
  health: "/api/operations/health",
  alerts: "/api/operations/alerts",
  events: "/api/operations/events?hours=1&limit=25",
};

async function request(path) {
  const start = performance.now();
  try {
    const response = await fetch(origin + path, {
      headers: { "X-CloudPulse-Traffic": "generated" },
      signal: AbortSignal.timeout(5000),
      redirect: "error",
    });
    await response.arrayBuffer();
    return { ms: performance.now() - start, status: response.status, cache: response.headers.get("x-cloudpulse-cache") };
  } catch {
    return { ms: performance.now() - start, status: 0, cache: null };
  }
}

async function measure(path, concurrency, count) {
  const samples = [];
  let next = 0;
  // Pace each worker to a maximum of 50 starts/s.
  const start = performance.now();
  await Promise.all(Array.from({ length: concurrency }, async () => {
    while (next++ < count) {
      const sample = await request(path);
      samples.push(sample);
      await delay(Math.max(0, 20 - sample.ms));
    }
  }));
  const seconds = (performance.now() - start) / 1000;
  const durations = samples.map(({ ms }) => ms).sort((a, b) => a - b);
  const percentile = (p) => +durations[Math.ceil(durations.length * p) - 1].toFixed(3);
  const countBy = (field, value) => samples.filter((sample) => sample[field] === value).length;
  return {
    seconds: +seconds.toFixed(3), requests: samples.length,
    requestsPerSecond: +(samples.length / seconds).toFixed(2),
    p50: percentile(.5), p95: percentile(.95), p99: percentile(.99),
    errors: samples.filter(({ status }) => status < 200 || status >= 300).length,
    hits: countBy("cache", "HIT"), misses: countBy("cache", "MISS"),
    bypasses: countBy("cache", "BYPASS"),
  };
}

console.log(JSON.stringify({ origin, historyFrom, historyTo, endpoints, node: process.version }));
for (const concurrency of [1, 4, 8]) {
  for (const [name, path] of Object.entries(endpoints)) {
    const warmup = await measure(path, concurrency, 16);
    if (warmup.errors) throw new Error(name + " warm-up failed");
    for (let repeat = 1; repeat <= 2; repeat++) {
      const result = await measure(path, concurrency, 96);
      console.log(JSON.stringify({ name, concurrency, repeat, ...result }));
      if (result.errors) process.exitCode = 1;
    }
  }
}
const paired = [];
for (let i = 0; i < 20; i++) {
  const path = endpoints.history.replace(encodeURIComponent(historyTo.toISOString()),
    encodeURIComponent(new Date(+historyTo - 1000 * (i + 1)).toISOString()));
  const miss = await request(path);
  const hit = await request(path);
  if (miss.cache !== "MISS" || hit.cache !== "HIT" || miss.status !== 200 || hit.status !== 200) {
    throw new Error("Expected sequential MISS/HIT pair. Wait for cache expiration and ensure Redis is healthy.");
  }
  paired.push({ miss: +miss.ms.toFixed(3), hit: +hit.ms.toFixed(3) });
}
console.log(JSON.stringify({ pairedHistoryLatencyMs: paired }));
