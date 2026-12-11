import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { setTimeout as delay } from "node:timers/promises";

const web = `http://127.0.0.1:${process.env.CLOUDPULSE_WEB_PORT ?? "5173"}`;
const collector = `http://127.0.0.1:${process.env.CLOUDPULSE_COLLECTOR_HEALTH_PORT ?? "13133"}`;
const generated = { "X-CloudPulse-Traffic": "generated" };

function compose(...args) {
  const run = spawnSync("docker", ["compose", ...args], {
    stdio: "inherit",
    timeout: 90_000,
  });
  if (run.error) throw run.error;
  assert.equal(run.status, 0, `docker compose ${args[0]} failed`);
}

async function get(path, headers = {}) {
  return fetch(web + path, { headers, signal: AbortSignal.timeout(3000) });
}

async function until(description, check, timeout = 45_000) {
  const end = Date.now() + timeout;
  let issue;
  do {
    try {
      const result = await check();
      if (result) return result;
    } catch (error) {
      issue = error;
    }
    await delay(1000);
  } while (Date.now() < end);
  throw new Error(`Timed out waiting for ${description}`, { cause: issue });
}

async function health() {
  return (await get("/api/telemetry/health")).json();
}

async function liveSummary(seconds = 60) {
  const response = await get(`/api/telemetry/summary?window=${seconds}`);
  return response.ok ? response.json() : null;
}

assert.equal((await fetch(collector, { signal: AbortSignal.timeout(3000) })).status, 200);
assert.equal((await get("/")).status, 200);
assert.deepEqual(await (await get("/api/health")).json(), { status: "ok", service: "cloudpulse-api" });
assert.equal((await get("/api/telemetry/summary?window=61")).status, 400);
await until("pipeline readiness", async () => (await health()).status === "healthy");
const tracked = await get("/api/telemetry/summary?window=60&utm_source=local-smoke");
assert.equal(tracked.status, 200);
assert.equal((await tracked.json()).windowSeconds, 60);
assert.equal((await get("/api/telemetry/summary?window=60&window=1&utm_source=local-smoke")).status, 400);

compose("run", "--rm", "--no-deps", "workload", "-url", "http://api:8080", "-duration", "8s");
assert.equal((await get("/api/workload-missing", generated)).status, 404);
const summary = await until("observable request and runtime metrics", async () => {
  const value = await liveSummary();
  if (value?.generated.requests > 0 && value.generated.errors > 0 &&
      value.generated.meanLatencyMs > 0 && value.generated.errorRatePercent > 0 &&
      value.local.requests > 0 && value.runtime?.goroutines > 0 && value.runtime.heapBytes > 0) {
    return value;
  }
});
console.log("Observed rolling summary:", JSON.stringify(summary));

const beforeMalformed = (await health()).rejectedRecords;
compose("exec", "-T", "kafka", "sh", "-ec",
  "printf '%s\\n' 'invalid OTLP test record' | /opt/kafka/bin/kafka-console-producer.sh --bootstrap-server kafka:9092 --topic cloudpulse.metrics.v1");
await until("malformed Kafka record rejection", async () => (await health()).rejectedRecords > beforeMalformed);
console.log("Malformed Kafka record rejected without interrupting the stream.");

let stopped = false;
try {
  compose("stop", "kafka");
  stopped = true;
  await until("Kafka outage detection", async () => {
    const response = await get("/api/telemetry/health");
    const body = await response.json();
    return response.status === 503 && body.status === "disconnected" && body.kafkaConnected === false;
  });
  assert.equal((await get("/api/health")).status, 200);
  assert.equal((await get("/api/telemetry/summary")).status, 503);
  console.log("Kafka outage detected; API liveness remained available.");
} finally {
  if (stopped) compose("start", "kafka");
}

const restarted = Date.now();
await until("fresh telemetry after Kafka restart", async () => {
  const state = await health();
  return state.status === "healthy" && state.kafkaConnected && Date.parse(state.lastSampleAt) > restarted;
});
await until("older generated traffic to leave the short window", async () =>
  (await liveSummary(8))?.generated.requests === 0);
const processed = (await health()).processedRecords;
assert.equal((await get("/api/health", generated)).status, 200);
await until("new generated requests after recovery", async () => {
  const state = await health();
  const value = await liveSummary(8);
  return state.processedRecords > processed && value?.generated.requests > 0;
});
console.log("Kafka recovered and the API resumed serving fresh telemetry.");
