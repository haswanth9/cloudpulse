import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { setTimeout as delay } from "node:timers/promises";

const origin = `http://127.0.0.1:${process.env.CLOUDPULSE_WEB_PORT ?? "5173"}`;
const generated = { "X-CloudPulse-Traffic": "generated" };

async function request(path, options = {}) {
  return fetch(origin + path, { ...options, signal: AbortSignal.timeout(6000) });
}
async function ops(path, method = "GET", body) {
  const response = await request("/api/operations/" + path, {
    method, headers: body ? { "Content-Type": "application/json" } : undefined,
    body: body ? JSON.stringify(body) : undefined,
  });
  assert.ok(response.ok, `Operations ${path} returned ${response.status}`);
  return response.status === 204 ? null : response.json();
}
async function until(label, fn, ms = 45_000) {
  const end = Date.now() + ms;
  let error;
  while (Date.now() < end) {
    try {
      const result = await fn();
      if (result) return result;
    } catch (cause) { error = cause; }
    await delay(750);
  }
  throw new Error(`Timed out waiting for ${label}`, { cause: error });
}
async function traffic(path, expected, count) {
  for (let i = 0; i < count; i += 8) {
    await Promise.all(Array.from({ length: Math.min(8, count - i) }, async () => {
      const response = await request(path, { headers: generated });
      assert.equal(response.status, expected);
      await response.arrayBuffer();
    }));
  }
}
const config = {
  name: "CloudPulse QA generated error rate", metric: "error_rate", source: "generated",
  severity: "warning", operator: "above", threshold: 10, intervalSeconds: 5,
  sustainSeconds: 6, cooldownSeconds: 120, enabled: true,
};

const restart = spawnSync("docker", ["compose", "restart", "api"], { stdio: "inherit", timeout: 45_000 });
if (restart.error) throw restart.error;
assert.equal(restart.status, 0);
await until("measured dependency readiness", async () => {
  const health = await ops("health");
  return health.components.every((component) => component.status === "healthy");
});
const services = await ops("services");
assert.deepEqual(services.map(({ name }) => name), ["cloudpulse-api"]);
assert.equal((await request("/api/operations/services/unsupported")).status, 404);
assert.equal((await request("/api/operations/events?source=kafka&source=redis")).status, 400);
const prior = (await ops("rules")).find((rule) => rule.name === config.name && rule.source === "generated");
if (prior) await ops("rules/" + prior.id, "PUT", { ...config, enabled: false });
const existing = new Set((await ops("alerts")).map((alert) => alert.id));
const rule = prior ? await ops("rules/" + prior.id, "PUT", config) : await ops("rules", "POST", config);
try {
  await traffic("/api/phase4-qa-missing", 404, 24);
  const opened = await until("alert from sustained measured errors", async () =>
    (await ops("alerts")).find((alert) => alert.ruleId === rule.id && !existing.has(alert.id) && !alert.resolvedAt));
  assert.equal(opened.source, "generated");
  assert.ok(opened.observed > config.threshold);
  await ops(`alerts/${opened.id}/acknowledge`, "POST", {});
  await ops(`alerts/${opened.id}/acknowledge`, "POST", {});
  const acknowledgements = (await ops("events?type=alert_acknowledged&source=alerts&limit=50")).events;
  assert.equal(acknowledgements.filter((event) => event.detail.alertId === opened.id).length, 1);
  await traffic("/api/health", 200, 256);
  await until("alert resolution based on measured recovery", async () =>
    (await ops("alerts")).find((alert) => alert.id === opened.id && alert.resolution === "threshold_recovered"));
  await traffic("/api/phase4-qa-missing", 404, 96);
  await until("breach evaluated again during cooldown", async () =>
    (await ops("rules")).find((entry) => entry.id === rule.id && entry.pendingSince && entry.cooldownUntil));
  await delay(8000);
  assert.equal((await ops("alerts")).filter((alert) => alert.ruleId === rule.id && !existing.has(alert.id)).length, 1);
  const eventPage = await ops("events?source=alerts&q=Alert&limit=1");
  assert.equal(eventPage.events.length, 1);
  assert.ok(eventPage.nextBefore);
  assert.ok((await ops("events?source=alerts&q=Alert&limit=1&before=" + eventPage.nextBefore)).events[0].id < eventPage.events[0].id);
  console.log("Measured generated errors triggered one alert. Acknowledgement, recovery, cooldown, and event pagination passed.");
} finally {
  await ops("rules/" + rule.id, "PUT", { ...config, enabled: false });
}
