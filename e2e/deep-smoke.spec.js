// Deep E2E test for ITAssetPro. Exercises real user journeys across all major pages.
// Designed to be run with --headed so the user can watch the browser.
import { test, expect } from "@playwright/test";

const BASE = process.env.BASE_URL || "http://127.0.0.1:8888";

async function loginAsAdmin(page) {
  await page.goto(`${BASE}/login`);
  await page.waitForSelector("#loginUsername", { timeout: 15000 });
  await page.fill("#loginUsername", "admin");
  await page.fill("#loginPassword", "admin123");
  await page.click("#loginSubmit");
  await page.waitForLoadState("networkidle");
}

test.describe.serial("ITAssetPro deep smoke", () => {
  test("login + dashboard loads", async ({ page }) => {
    const errors = [];
    page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
    page.on("console", (msg) => {
      if (msg.type() === "error") errors.push(`console.error: ${msg.text()}`);
    });
    await loginAsAdmin(page);
    expect(page.url()).toMatch(/dashboard|admin/);
    await expect(page.locator("body")).toBeVisible();
    expect(errors, `JS errors: ${errors.join("\n")}`).toHaveLength(0);
  });

  test("admin pages reachable without 404 or 500", async ({ page }) => {
    await loginAsAdmin(page);

    const targets = [
      "/admin",
      "/admin-assets",
      "/admin/categories",
      "/admin/personnel",
      "/admin/inventory",
      "/admin/logs",
      "/admin/notifications",
      "/admin/workflow-settings",
      "/admin/permissions",
      "/admin/wecom-sync",
      "/admin/knowledge-base",
      "/admin/print-settings",
      "/admin/database",
      "/admin/license",
      "/admin/message-queue",
      "/admin/api-store",
      "/assets",
      "/dashboard",
      "/suppliers",
      "/general-assets",
      "/intangible-assets",
      "/print",
    ];
    const failures = [];
    for (const path of targets) {
      const resp = await page.goto(`${BASE}${path}`);
      const status = resp.status();
      if (status >= 400) failures.push(`${path} -> ${status}`);
    }
    expect(failures, failures.join("\n")).toHaveLength(0);
  });

  test("user list page shows existing users", async ({ page }) => {
    await loginAsAdmin(page);
    await page.goto(`${BASE}/admin/personnel`);
    await page.waitForLoadState("networkidle");
    const body = await page.locator("body").innerText();
    expect(body.length).toBeGreaterThan(100);
    // personnel page renders admin user in some context
    expect(body).toMatch(/admin|系统管理员|人员管理/);
  });

  test("asset list loads with content", async ({ page }) => {
    await loginAsAdmin(page);
    await page.goto(`${BASE}/assets`);
    await page.waitForLoadState("networkidle");
    const body = await page.locator("body").innerText();
    expect(body.length).toBeGreaterThan(50);
  });

  test("workflow pending list accessible", async ({ page }) => {
    await loginAsAdmin(page);
    const resp = await page.goto(`${BASE}/workflow/pending`);
    expect(resp.status()).toBeLessThan(400);
    await page.waitForLoadState("networkidle");
  });

  test("invalid login is rejected", async ({ page }) => {
    await page.goto(`${BASE}/login`);
    await page.waitForSelector("#loginUsername");
    await page.fill("#loginUsername", "admin");
    await page.fill("#loginPassword", "wrongpassword");
    await page.click("#loginSubmit");
    await page.waitForLoadState("networkidle");
    // Should NOT have navigated to dashboard
    expect(page.url()).not.toMatch(/dashboard$/);
  });

  test("static assets load (css)", async ({ page }) => {
    const css = await page.request.get(`${BASE}/static/css/tailwind.css`);
    expect(css.status()).toBe(200);
    expect(css.headers()["content-type"]).toMatch(/css/);
  });

  test("workflow creation: purchase entry page reachable", async ({ page }) => {
    await loginAsAdmin(page);
    const resp = await page.goto(`${BASE}/workflow/purchase-entry`);
    expect(resp.status()).toBeLessThan(400);
  });

  test("admin api health endpoints respond", async ({ page }) => {
    await loginAsAdmin(page);
    const checks = [
      "/api/assets?page=1&page_size=5",
      "/api/admin-assets?page=1&page_size=5",
      "/api/admin-flows",
    ];
    for (const url of checks) {
      const resp = await page.request.get(`${BASE}${url}`);
      expect(resp.status(), `${url} returned ${resp.status()}`).toBeLessThan(400);
    }
  });
});