import { expect, test } from "@playwright/test";
import AxeBuilder from "@axe-core/playwright";

const healthURL = "**/api/health";

test.beforeEach(async ({ page }) => {
  await page.route("**/api/telemetry/summary?*", (route) =>
    route.fulfill({ status: 503, json: { code: "disabled" } }),
  );
});

test("switches chart and range, filters services, and persists theme", async ({
  page,
}) => {
  await page.route(healthURL, (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  await page.goto("/");
  await expect(page.getByText("Simulated data", { exact: true })).toBeVisible();
  await expect(page.locator(".sidebar-health")).toContainText("API connected");
  await page.getByRole("button", { name: /P95 latency/ }).click();
  await expect(
    page.getByRole("heading", { name: "P95 latency" }),
  ).toBeVisible();
  await page.getByRole("button", { name: "6H", exact: true }).click();
  await expect(
    page.getByRole("button", { name: "6H", exact: true }),
  ).toHaveAttribute("aria-pressed", "true");
  await expect(page.locator("figcaption")).toContainText("last 6H");

  await page
    .getByRole("combobox", { name: "Filter service status" })
    .selectOption("Degraded");
  await expect(page.getByRole("row", { name: /events-worker/ })).toBeVisible();
  await expect(page.getByRole("row", { name: /api-gateway/ })).toHaveCount(0);
  await page.getByRole("searchbox", { name: "Find a service" }).fill("missing");
  await expect(page.getByText("No matching services")).toBeVisible();
  await page.getByRole("button", { name: "Clear filters" }).click();
  await expect(page.getByRole("row", { name: /api-gateway/ })).toBeVisible();

  await page.getByRole("button", { name: "Switch to light theme" }).click();
  await page.reload();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
});

test("shows loading, recovers from health errors, and announces refresh", async ({
  page,
}) => {
  let releaseHealth: () => void = () => {};
  const gate = new Promise<void>((resolve) => {
    releaseHealth = resolve;
  });
  await page.route(healthURL, async (route) => {
    await gate;
    await route.fulfill({ status: 503 });
  });
  await page.goto("/");
  await expect(page.locator(".status-skeleton")).toBeVisible();
  releaseHealth();
  await expect(page.getByRole("alert")).toContainText("API is unreachable");
  await page.unroute(healthURL);
  await page.route(healthURL, (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  await page.getByRole("button", { name: "Refresh API status" }).click();
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(
    page.getByRole("status").filter({ hasText: "API health verified." }),
  ).toBeVisible();
});

test("keeps navigation and dashboard accessible on a narrow viewport", async ({
  page,
}) => {
  await page.setViewportSize({ width: 390, height: 844 });
  await page.route(healthURL, (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  await page.goto("/");
  const navigation = page.getByRole("navigation", { name: "Main navigation" });
  await expect(navigation).toBeHidden();
  await page.getByRole("button", { name: "Open navigation" }).click();
  await expect(navigation).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(navigation).toBeHidden();
  await expect(
    page.getByRole("button", { name: "Open navigation" }),
  ).toBeFocused();
  await page.getByRole("button", { name: "Open navigation" }).click();
  await navigation.getByRole("link", { name: "Services" }).click();
  await expect(navigation).toBeHidden();
  await expect(page).toHaveURL(/#services$/);
  await expect(
    page.getByRole("navigation", { name: "Breadcrumb" }),
  ).toContainText("Services");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBe(
    390,
  );
});

test("keeps the breadcrumb, selected section, and history in sync", async ({
  page,
}) => {
  await page.route(healthURL, (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  await page.goto("/#traffic");
  const nav = page.getByRole("navigation", { name: "Main navigation" });
  const breadcrumb = page.getByRole("navigation", { name: "Breadcrumb" });
  await expect(breadcrumb).toContainText("Traffic");
  await expect(nav.getByRole("link", { name: "Traffic" })).toHaveAttribute(
    "aria-current",
    "location",
  );
  await nav.getByRole("link", { name: "Services" }).click();
  await expect(breadcrumb).toContainText("Services");
  await expect(nav.getByRole("link", { name: "Services" })).toHaveAttribute(
    "aria-current",
    "location",
  );
  await page.goBack();
  await expect(breadcrumb).toContainText("Traffic");
  await page.goForward();
  await expect(breadcrumb).toContainText("Services");
  await nav.getByRole("link", { name: "Overview" }).click();
  await expect(breadcrumb).toContainText("Overview");
});

test("supports keyboard chart inspection and both themes pass automated accessibility checks", async ({
  page,
}) => {
  await page.route(healthURL, (route) =>
    route.fulfill({ json: { status: "ok", service: "cloudpulse-api" } }),
  );
  await page.goto("/");
  const plot = page.locator(".chart-plot").getByRole("application");
  await expect(plot).toBeVisible();
  await plot.focus();
  await page.keyboard.press("ArrowRight");
  const tooltip = page.locator(".chart-tooltip");
  await expect(tooltip).toContainText("UTC");
  await expect(tooltip).toContainText("Previous window");
  await expect(tooltip).toContainText("req/s");
  await page.keyboard.press("Escape");

  const analyze = () =>
    new AxeBuilder({ page })
      .withTags(["wcag2a", "wcag2aa", "wcag21a", "wcag21aa"])
      .analyze();
  expect((await analyze()).violations).toEqual([]);
  await page.getByRole("button", { name: "Switch to light theme" }).click();
  await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  expect((await analyze()).violations).toEqual([]);
  await page.setViewportSize({ width: 820, height: 900 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
    .toBe(820);
  await page.setViewportSize({ width: 390, height: 844 });
  await expect
    .poll(() => page.evaluate(() => document.documentElement.scrollWidth))
    .toBe(390);
  expect((await analyze()).violations).toEqual([]);
});
