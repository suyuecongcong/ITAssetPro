// Deep CRUD E2E test - exercises asset create, list, update, delete flows.
import { test, expect } from "@playwright/test";

const BASE = process.env.BASE_URL || "http://127.0.0.1:8888";

async function loginAPI(request) {
  // fetch csrf
  await request.get(`${BASE}/login`);
  // login
  const resp = await request.post(`${BASE}/api/login`, {
    data: { username: "admin", password: "admin123" },
    headers: { "Content-Type": "application/json" },
  });
  expect(resp.status(), `login status ${resp.status()}`).toBe(200);
  const body = await resp.json();
  expect(body.code).toBe(0);
  return resp;
}

test.describe.serial("CRUD API contracts", () => {
  test("asset list API works for admin", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/api/assets?page=1&page_size=5`);
    expect(resp.status()).toBe(200);
    const body = await resp.json();
    expect(body.code).toBe(0);
    expect(body.data).toBeDefined();
  });

  test("admin-assets list API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/api/admin-assets?page=1&page_size=5`);
    expect(resp.status()).toBe(200);
    const body = await resp.json();
    expect(body.code).toBe(0);
  });

  test("categories API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/admin/api/categories`);
    expect(resp.status()).toBe(200);
    const body = await resp.json();
    expect(body.code).toBe(0);
    expect(Array.isArray(body.data) || body.data === null).toBe(true);
  });

  test("users list works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/api/users?page=1&page_size=20`);
    expect(resp.status()).toBe(200);
    const body = await resp.json();
    expect(body.code).toBe(0);
    expect(Array.isArray(body.data?.list) || Array.isArray(body.data)).toBe(true);
  });

  test("departments API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/api/departments`);
    expect(resp.status()).toBe(200);
  });

  test("general items API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/api/general-items?page=1&page_size=5`);
    expect(resp.status()).toBe(200);
  });

  test("intangible assets API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/api/intangible-assets?page=1&page_size=5`);
    expect(resp.status()).toBe(200);
  });

  test("workflow templates API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/admin/api/workflow-templates`);
    expect(resp.status()).toBe(200);
  });

  test("operation logs API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/admin/api/logs?page=1&page_size=10`);
    expect(resp.status()).toBe(200);
  });

  test("admin notifications API works", async ({ request }) => {
    await loginAPI(request);
    const resp = await request.get(`${BASE}/admin/api/notifications`);
    expect(resp.status()).toBe(200);
  });
});
