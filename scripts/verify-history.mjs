import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { setTimeout as delay } from "node:timers/promises";

const web = `http://127.0.0.1:${process.env.CLOUDPULSE_WEB_PORT ?? "5173"}`;
function compose(...args) {
  const result = spawnSync("docker", ["compose", ...args], { stdio: "inherit", timeout: 90_000 });
  if (result.error) throw result.error;
  assert.equal(result.status, 0, `docker compose ${args[0]} failed`);
}
function get(path) {
  return fetch(web + path, { signal: AbortSignal.timeout(5000) });
}
async function until(description, check) {
  const end = Date.now() + 50_000;
  let issue;
  do {
    try {
      const value = await check();
      if (value) return value;
    } catch (error) { issue = error; }
    await delay(1000);
  } while (Date.now() < end);
  throw new Error(`Timed out waiting for ${description}`, { cause: issue });
}
function history(from, to, service = "cloudpulse-api") {
  return "/api/telemetry/history?" + new URLSearchParams({
    from: new Date(from).toISOString(),
    to: new Date(to).toISOString(),
    interval: "1m",
    service,
  });
}
function generated(result) {
  return result.buckets.reduce((total, bucket) => total + (bucket.generated?.requests ?? 0), 0);
}
function clock() { return Math.floor(Date.now() / 1000) * 1000; }
async function storage() { return (await get("/api/telemetry/storage/health")).json(); }

await until("PostgreSQL migration and Redis readiness", async () => {
  const health = await storage();
  return health.postgresql === "healthy" && health.redis.status === "healthy";
});
const from = clock();
compose("run", "--rm", "--no-deps", "workload", "-url", "http://api:8080", "-duration", "5s");
const to = clock() + 6000;
const path = history(from, to);
await until("persisted workload and runtime metrics", async () => {
  const response = await get(path);
  if (!response.ok) return false;
  const result = await response.json();
  return generated(result) > 0 && result.buckets.some((bucket) => bucket.runtime?.meanGoroutines > 0);
});
assert.equal((await get(history(from, to, "cloudpulse-api' OR 1=1"))).status, 400);
assert.equal((await get(path + "&interval=5m")).status, 400);

await delay(8500);
const miss = await get(path);
assert.equal(miss.headers.get("x-cloudpulse-cache"), "MISS");
const before = await miss.json();
const hit = await get(path);
assert.equal(hit.headers.get("x-cloudpulse-cache"), "HIT");
assert.deepEqual(await hit.json(), before);
await delay(8500);
assert.equal((await get(path)).headers.get("x-cloudpulse-cache"), "MISS");
const stats = await storage();
assert.ok(stats.redis.hits > 0 && stats.redis.misses > 0);
console.log(`Redis hits, misses, and expiration verified. Stored generated requests: ${generated(before)}.`);

compose("restart", "api");
await until("historical data after API restart", async () => {
  const response = await get(history(from - 1000, to));
  return response.ok && response.headers.get("x-cloudpulse-cache") !== "HIT" &&
    generated(await response.json()) >= generated(before);
});
console.log("Stored historical measurements remained available after API restart.");

try {
  compose("stop", "redis");
  await until("Redis outage detection", async () => (await storage()).redis.status === "unavailable");
  const fallback = await get(path);
  assert.equal(fallback.status, 200);
  assert.equal(fallback.headers.get("x-cloudpulse-cache"), "BYPASS");
  assert.ok(generated(await fallback.json()) >= generated(before));
  assert.equal((await get("/api/health")).status, 200);
  console.log("Redis outage verified: historical queries fell back to PostgreSQL and liveness stayed available.");
} finally {
  compose("start", "redis");
}
await until("Redis recovery", async () => (await storage()).redis.status === "healthy");

let during;
try {
  compose("stop", "postgres");
  await until("PostgreSQL outage detection", async () => (await storage()).postgresql === "unavailable");
  assert.equal((await get("/api/health")).status, 200);
  during = clock();
  const uncached = await get(history(during, during + 1000));
  assert.equal(uncached.status, 503);
  compose("run", "--rm", "--no-deps", "workload", "-url", "http://api:8080", "-duration", "3s");
} finally {
  compose("start", "postgres");
}
await until("buffered telemetry persisted after PostgreSQL returned", async () => {
  const response = await get(history(during, during + 20_000));
  return response.ok && generated(await response.json()) > 0;
});
console.log("PostgreSQL outage and recovery verified. Generated traffic from the outage became queryable.");
