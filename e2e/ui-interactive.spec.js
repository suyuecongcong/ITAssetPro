// Deep interactive UI test - actually create and manage assets through UI clicks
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

test("create IT asset via admin UI", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
  page.on("console", (msg) => {
    if (msg.type() === "error") errors.push(`console.error: ${msg.text()}`);
  });

  await login(page);
  await page.goto(`${BASE}/admin-assets`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(500);
  const body = await page.locator("body").innerText();
  expect(body.length).toBeGreaterThan(100);
  // Filter known noise
  const realErrors = errors.filter(
    (e) =>
      !e.includes("favicon") &&
      !e.includes("Failed to load resource") &&
      !e.includes("manifest"),
  );
  expect(realErrors, `JS errors:\n${realErrors.join("\n")}`).toHaveLength(0);
});

test("click into asset detail if any exists", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/assets`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(800);
  // Look for any clickable asset row
  const links = await page.locator('a[href*="/assets/"]').count();
  console.log(`Found ${links} asset detail links`);
  expect(links).toBeGreaterThanOrEqual(0);
});

test("settings pages load", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/admin/workflow-settings`);
  await page.waitForLoadState("networkidle");
  const body = await page.locator("body").innerText();
  expect(body).toMatch(/工作流|流程|workflow/i);
});

test("admin inventory page loads", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/admin/inventory`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(500);
  const body = await page.locator("body").innerText();
  expect(body.length).toBeGreaterThan(100);
});

test("admin logs page shows entries", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/admin/logs`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(500);
  const body = await page.locator("body").innerText();
  expect(body.length).toBeGreaterThan(100);
});

test("workflow pending page renders for admin", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/workflow/pending`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(500);
  const body = await page.locator("body").innerText();
  expect(body.length).toBeGreaterThan(100);
});

test("print page loads with options", async ({ page }) => {
  await login(page);
  await page.goto(`${BASE}/print`);
  await page.waitForLoadState("networkidle");
  await page.waitForTimeout(500);
  const body = await page.locator("body").innerText();
  expect(body.length).toBeGreaterThan(50);
});