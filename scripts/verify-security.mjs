import assert from "node:assert/strict";

const web = "http://127.0.0.1:" + (process.env.CLOUDPULSE_WEB_PORT ?? "5173");
const api = "http://127.0.0.1:" + (process.env.CLOUDPULSE_API_PORT ?? "8080");
const dashboard = await fetch(web);
assert.equal(dashboard.status, 200);
assert.match(dashboard.headers.get("content-security-policy"), /frame-ancestors 'none'/);
assert.equal(dashboard.headers.get("referrer-policy"), "no-referrer");
await dashboard.body.cancel();

for (const origin of [web, api]) {
  const health = await fetch(origin + "/api/health");
  assert.equal(health.status, 200);
  assert.equal(health.headers.get("x-content-type-options"), "nosniff");
  await health.body.cancel();

  const url = origin + "/api/operations/rules";
  async function post(headers, body = "{}") {
    const response = await fetch(url, {
      method: "POST", headers: { "Content-Type": "application/json", ...headers }, body,
    });
    const status = response.status;
    await response.body.cancel();
    return status;
  }
  assert.equal(await post({ Origin: "http://outside.invalid" }), 403);
  assert.equal(await post({ "Sec-Fetch-Site": "cross-site" }), 403);
  assert.equal(await post({ Origin: origin }), 400);
  assert.equal(await post({ Origin: origin }, " ".repeat(5000)), origin === web ? 413 : 400);
}
console.log("Local origin enforcement, security headers, and mutation body limits passed.");
