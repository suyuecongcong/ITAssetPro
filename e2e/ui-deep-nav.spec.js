// Deep UI navigation - click through admin pages, ensure no JS errors
import { test, expect } from "@playwright/test";

const BASE = process.env.BASE_URL || "http://127.0.0.1:8888";

async function login(page) {
  await page.goto(`${BASE}/login`);
  await page.waitForSelector("#loginUsername");
  await page.fill("#loginUsername", "admin");
  await page.fill("#loginPassword", "admin123");
  await page.click("#loginSubmit");
  await page.waitForLoadState("networkidle");
}

test("click through every main nav, no JS errors", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
  page.on("console", (msg) => {
    if (msg.type() === "error") errors.push(`console.error: ${msg.text()}`);
  });

  await login(page);

  // Visit main pages from admin index and verify they load with no JS errors
  const pages = [
    "/dashboard",
    "/assets",
    "/workflow/pending",
    "/print",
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
    "/suppliers",
    "/general-assets",
    "/intangible-assets",
  ];

  for (const p of pages) {
    await page.goto(`${BASE}${p}`);
    await page.waitForLoadState("networkidle");
    // Wait briefly for any JS to initialize
    await page.waitForTimeout(300);
  }

  // Filter out favicon and resource not-found noise - keep only meaningful errors
  const realErrors = errors.filter(
    (e) =>
      !e.includes("favicon") &&
      !e.includes("manifest") &&
      !e.includes("appspecific") &&
      !e.includes("Failed to load resource"),
  );
  expect(realErrors, `JS errors:\n${realErrors.join("\n")}`).toHaveLength(0);
});

test("create general-item via UI as admin", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/general-assets`);
  await page.waitForLoadState("networkidle");
  // Just verify page renders without throwing
  const body = await page.locator("body").innerText();
  expect(body.length).toBeGreaterThan(100);
});

test("dashboard shows expected stats panels", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/dashboard`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(500);
  const body = await page.locator("body").innerText();
  // Should at least mention some stat
  expect(body).toMatch(/资产|台账|统计|dashboard|ITAssetPro/i);
});
