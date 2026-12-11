import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

test("selects a historical range and handles storage availability in both themes", async ({
  page,
}) => {
  await page.route("**/api/health", (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  await page.route("**/api/telemetry/summary?*", (route) =>
    route.fulfill({ status: 503, json: { code: "disabled" } }),
  );
  let state: "data" | "empty" | "offline" | "error" = "data";
  let release: () => void = () => {};
  const gate = new Promise<void>((resolve) => {
    release = resolve;
  });
  await page.route("**/api/telemetry/history?*", async (route) => {
    await gate;
    const query = new URL(route.request().url()).searchParams;
    const from = query.get("from");
    const to = query.get("to");
    const interval = query.get("interval") === "5m" ? 300 : 60;
    if (state === "offline" || state === "error") {
      await route.fulfill({
        status: state === "offline" ? 503 : 500,
        json: {},
      });
      return;
    }
    await route.fulfill({
      json: {
        from,
        to,
        intervalSeconds: interval,
        buckets:
          state === "empty"
            ? []
            : [
                {
                  from,
                  local: null,
                  generated: {
                    requests: 31,
                    errors: 2,
                    errorRatePercent: 6.45,
                    meanLatencyMs: 2.5,
                  },
                  runtime: { meanGoroutines: 15, meanHeapBytes: 1048576 },
                },
              ],
      },
    });
  });
  await page.goto("/#live-telemetry");
  const panel = page.getByRole("region", { name: "Historical telemetry" });
  await expect(panel.getByText("Loading stored measurements…")).toBeVisible();
  release();
  await expect(
    panel.getByRole("cell", { name: "31", exact: true }),
  ).toBeVisible();
  await expect(
    panel.getByRole("cell", { name: "6.45% / 2.5 ms" }),
  ).toBeVisible();
  const audit = () =>
    new AxeBuilder({ page })
      .include(".history-panel")
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
  expect((await audit()).violations).toEqual([]);
  await page.getByRole("button", { name: "Switch to light theme" }).click();
  expect((await audit()).violations).toEqual([]);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
    .toBe(390);

  state = "empty";
  const nextRequest = page.waitForRequest(
    (req) =>
      req.url().includes("/api/telemetry/history?") &&
      req.url().includes("interval=5m"),
  );
  await panel
    .getByRole("combobox", { name: "Historical time range" })
    .selectOption("360");
  const next = new URL((await nextRequest).url());
  expect(next.searchParams.get("service")).toBe("cloudpulse-api");
  expect(
    Date.parse(next.searchParams.get("to")!) -
      Date.parse(next.searchParams.get("from")!),
  ).toBe(6 * 3600_000);
  await expect(
    panel.getByText("No stored measurements in this range."),
  ).toBeVisible();
  state = "offline";
  const refresh = panel.getByRole("button", {
    name: "Refresh historical telemetry",
  });
  await refresh.click();
  await expect(
    panel.getByText(/Historical storage is unavailable/),
  ).toBeVisible();
  state = "error";
  await refresh.click();
  await expect(panel.getByRole("alert")).toContainText(
    "Historical data could not be read",
  );
});
