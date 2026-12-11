import AxeBuilder from "@axe-core/playwright";
import { expect, test } from "@playwright/test";

const sample = "2026-01-01T12:00:00Z";
const rule = {
  id: 1,
  name: "Generated errors",
  metric: "error_rate",
  source: "generated",
  severity: "warning",
  operator: "above",
  threshold: 5,
  intervalSeconds: 10,
  sustainSeconds: 20,
  cooldownSeconds: 60,
  enabled: true,
};
const dependencies = [
  "Go API",
  "PostgreSQL",
  "Redis",
  "Kafka",
  "OpenTelemetry Collector",
].map((name) => ({
  id: name,
  name,
  status: "healthy",
  detail: "Connection verified",
}));

test("uses the keyboard palette, filters measured services, and checks mobile infrastructure", async ({
  page,
}) => {
  await page.route("**/api/operations/services", (route) =>
    route.fulfill({
      json: [
        {
          name: "cloudpulse-api",
          status: "healthy",
          pipeline: "healthy",
          lastSampleAt: sample,
        },
      ],
    }),
  );
  await page.route("**/api/operations/health", (route) =>
    route.fulfill({
      json: {
        checkedAt: sample,
        components: dependencies,
        pipeline: { processedRecords: 4 },
        cache: { status: "healthy", hits: 2, misses: 1, failures: 0 },
      },
    }),
  );
  await page.goto("/");
  await page.keyboard.press("Control+k");
  const dialog = page.getByRole("dialog");
  await expect(dialog.getByRole("textbox")).toBeFocused();
  await dialog.getByRole("textbox").fill("service monitoring");
  await page.keyboard.press("ArrowDown");
  await page.keyboard.press("Enter");
  await expect(
    page.getByRole("heading", { name: "Service monitoring" }),
  ).toBeVisible();
  const search = page.getByRole("textbox", {
    name: "Search monitored services",
  });
  await search.fill("unknown");
  await expect(page.getByText("No matching services.")).toBeVisible();
  await search.clear();
  await page.getByRole("link", { name: /cloudpulse-api/ }).click();
  await expect(
    page.getByRole("heading", { name: "cloudpulse-api", exact: true }),
  ).toBeVisible();
  await page.goto("/#infrastructure");
  await expect(
    page.getByRole("heading", { name: "PostgreSQL", exact: true }),
  ).toBeVisible();
  for (const theme of ["dark", "light"]) {
    await expect(page.locator("html")).toHaveAttribute("data-theme", theme);
    expect(
      (
        await new AxeBuilder({ page })
          .include("main")
          .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
          .analyze()
      ).violations,
    ).toEqual([]);
    if (theme === "dark")
      await page.getByRole("button", { name: "Switch to light theme" }).click();
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
    .toBe(390);
  await page.getByRole("button", { name: "Open command palette" }).click();
  await page.keyboard.press("Escape");
  await expect(dialog).toHaveCount(0);
});

test("creates and edits alert rules, acknowledges incidents, and filters events", async ({
  page,
}) => {
  let current: typeof rule | undefined;
  let acknowledged: string | null = null;
  await page.route("**/api/operations/**", async (route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    if (path.endsWith("/rules") && req.method() === "GET")
      return route.fulfill({ json: current ? [current] : [] });
    if (path.endsWith("/rules") || path.endsWith("/rules/1")) {
      current = { id: 1, ...req.postDataJSON() };
      return route.fulfill({ json: current });
    }
    if (path.endsWith("/alerts"))
      return route.fulfill({
        json: [
          {
            id: 1,
            ruleId: 1,
            name: rule.name,
            metric: "error_rate",
            source: "generated",
            severity: "warning",
            observed: 12,
            openedAt: sample,
            acknowledgedAt: acknowledged,
            resolvedAt: null,
          },
        ],
      });
    if (path.endsWith("/acknowledge")) {
      acknowledged = sample;
      return route.fulfill({ status: 204 });
    }
    return route.fulfill({
      json: {
        events: [
          {
            id: 1,
            at: sample,
            severity: "warning",
            source: "alerts",
            type: "alert_triggered",
            message: "Alert threshold triggered",
            detail: { trafficSource: "generated" },
          },
        ],
      },
    });
  });
  await page.goto("/#alerts");
  await page.getByRole("button", { name: "New rule" }).click();
  await expect(
    page.getByRole("region", { name: "Alert rule editor" }),
  ).toBeVisible();
  const audit = () =>
    new AxeBuilder({ page })
      .include("main")
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
  expect((await audit()).violations).toEqual([]);
  await page.getByLabel("Rule name").fill(rule.name);
  await page.getByRole("button", { name: "Save rule" }).click();
  await page.getByRole("button", { name: "Edit Generated errors" }).click();
  await page.getByLabel("Evaluate this rule").uncheck();
  await page.getByRole("button", { name: "Save rule" }).click();
  await expect(page.getByText("disabled", { exact: true })).toBeVisible();
  await page
    .getByRole("button", { name: "Acknowledge Generated errors" })
    .click();
  await expect(page.getByText("acknowledged", { exact: true })).toBeVisible();
  await page.getByRole("link", { name: "Event explorer" }).click();
  const next = page.waitForRequest((req) =>
    req.url().includes("severity=warning"),
  );
  await page
    .getByRole("combobox", { name: "Event severity" })
    .selectOption("warning");
  await next;
  await page.getByText("Alert threshold triggered", { exact: true }).click();
  await expect(page.getByText("generated", { exact: true })).toBeVisible();
  expect((await audit()).violations).toEqual([]);
});
