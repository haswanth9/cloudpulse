import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const endpoint = "**/api/telemetry/summary?*";
const empty = {
  requests: 0,
  errors: 0,
  errorRatePercent: null,
  meanLatencyMs: null,
};
const summary = {
  windowSeconds: 60,
  asOf: "2026-01-01T12:00:00Z",
  local: { requests: 8, errors: 0, errorRatePercent: 0, meanLatencyMs: 2.7 },
  generated: {
    requests: 20,
    errors: 2,
    errorRatePercent: 10,
    meanLatencyMs: 3.4,
  },
  runtime: { goroutines: 15, heapBytes: 1048576 },
};

test("labels actual and generated telemetry, and clears values on disconnect", async ({
  page,
}) => {
  await page.route("**/api/health", (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  let respond: () => void = () => {};
  let payload: { status?: number; json: unknown } = { json: summary };
  const gate = new Promise<void>((resolve) => {
    respond = resolve;
  });
  await page.route(endpoint, async (route) => {
    await gate;
    await route.fulfill(payload);
  });
  await page.goto("/");
  await expect(page.getByText("Simulated data", { exact: true })).toBeVisible();
  await expect(
    page.getByRole("region", { name: "Live telemetry preview" }),
  ).toHaveCount(0);
  await page.getByRole("link", { name: "Live telemetry" }).click();
  const panel = page.getByRole("region", { name: "Live telemetry preview" });
  await expect(panel.getByText("Loading", { exact: true })).toBeVisible();
  respond();
  await expect(page.getByText("Simulated data", { exact: true })).toHaveCount(
    0,
  );
  await expect(page.getByRole("main")).toBeFocused();
  await expect(
    page.getByRole("navigation", { name: "Breadcrumb" }),
  ).toContainText("Live telemetry");
  await expect(panel.getByText("Local requests")).toBeVisible();
  await expect(panel.getByText("Generated test traffic")).toBeVisible();
  await expect(panel.getByText("10%", { exact: true })).toBeVisible();
  await expect(panel.getByText("1 MiB", { exact: true })).toBeVisible();
  const audit = () =>
    new AxeBuilder({ page })
      .include("#live-telemetry")
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
  expect((await audit()).violations).toEqual([]);
  await page.getByRole("button", { name: "Switch to light theme" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  expect((await audit()).violations).toEqual([]);

  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
    .toBe(390);
  await expect(panel.getByText("Generated test traffic")).toBeVisible();
  expect((await audit()).violations).toEqual([]);

  const refresh = panel.getByRole("button", { name: "Refresh live telemetry" });
  payload = { status: 503, json: { code: "disconnected" } };
  await refresh.click();
  await expect(panel.getByText("Disconnected", { exact: true })).toBeVisible();
  await expect(panel.getByText("10%", { exact: true })).toHaveCount(0);
  payload = { json: { ...summary, local: empty, generated: empty } };
  await refresh.click();
  await expect(
    panel.getByText("No HTTP requests were collected in the last 60 seconds."),
  ).toBeVisible();
  payload = { status: 500, json: {} };
  await refresh.click();
  await expect(panel.getByRole("alert")).toContainText("could not be read");
});

test("opens live telemetry directly on mobile and returns to the simulated overview", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route("**/api/health", (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  await page.route(endpoint, (route) => route.fulfill({ json: summary }));
  await page.goto("/#live-telemetry");
  const heading = page.getByRole("heading", {
    name: "Live telemetry preview",
    level: 1,
  });
  await expect(heading).toBeInViewport();
  await expect(page.getByRole("main")).toBeFocused();
  await expect(
    page.getByRole("heading", { name: "Infrastructure overview" }),
  ).toHaveCount(0);
  await expect(page.getByText("Simulated data", { exact: true })).toHaveCount(
    0,
  );
  await page.getByRole("button", { name: "Open navigation" }).click();
  await page.getByRole("link", { name: "Overview", exact: true }).click();
  await expect(
    page.getByRole("heading", { name: "Infrastructure overview" }),
  ).toBeInViewport();
  await expect(page.getByText("Simulated data", { exact: true })).toBeVisible();
  await page.goBack();
  await expect(heading).toBeInViewport();
});
