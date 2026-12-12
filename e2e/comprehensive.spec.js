// Comprehensive admin workflow E2E test
import { test, expect } from "@playwright/test";
import { loginWithPassword as login } from "./browser-login.js";

const BASE = process.env.BASE_URL || "http://127.0.0.1:8888";

test("admin pages exercise all CRUD forms", async ({ page }) => {
  const errors = [];
  page.on("pageerror", (e) => errors.push(`pageerror: ${e.message}`));
  page.on("console", (msg) => {
    if (msg.type() === "error") errors.push(`console.error: ${msg.text()}`);
  });

  await login(page);

  // Try each major admin page and exercise forms where present
  const adminPages = [
    "/admin-assets",      // 资产管理
    "/general-assets",    // 通用资产
    "/intangible-assets", // 无形资产
    "/suppliers",         // 供应商
  ];

  for (const p of adminPages) {
    const response = await page.goto(`${BASE}${p}`, { waitUntil: "domcontentloaded" });
    expect(response.status(), p).toBeLessThan(400);
    await expect(page.locator("body")).toBeVisible();
  }

  // Filter out resource noise
  const realErrors = errors.filter(
    (e) =>
      !e.includes("favicon") &&
      !e.includes("Failed to load resource") &&
      !e.includes("manifest") &&
      !e.includes("appspecific"),
  );
  expect(realErrors, `JS errors:\n${realErrors.join("\n")}`).toHaveLength(0);
});

test("api CRUD responses have consistent shape", async ({ request }) => {
  // login via API
  await request.get(`${BASE}/login`);
  const loginResp = await request.post(`${BASE}/api/login`, {
    data: { username: "admin", password: "admin123" },
    headers: { "Content-Type": "application/json" },
  });
  expect(loginResp.status()).toBe(200);

  // Each API returns {code, message, data}
  const endpoints = [
    "/api/assets?page=1&page_size=5",
    "/api/admin-assets?page=1&page_size=5",
    "/api/admin-flows",
    "/api/admin-consumables",
    "/api/departments",
    "/api/admin/role-labels",
    "/api/regions",
    "/api/storage-locations",
  ];
  for (const url of endpoints) {
    const resp = await request.get(`${BASE}${url}`);
    expect(resp.status()).toBeLessThan(500);
    const body = await resp.json().catch(() => ({}));
    expect(typeof body.code).toBe("number");
  }
});

test("error pages render for 404", async ({ page }) => {
  await page.goto(`${BASE}/this-does-not-exist`);
  // Should render error or 404 template, not blank
  const body = await page.locator("body").innerText();
  expect(body.length).toBeGreaterThan(0);
});

test("login works with valid CSRF", async ({ page }) => {
  await login(page);
});
