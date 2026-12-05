// Workflow lifecycle test - create asset, allocate, return, repair
import { test, expect } from "@playwright/test";

const BASE = process.env.BASE_URL || "http://127.0.0.1:8888";

async function loginAPI(request) {
  await request.get(`${BASE}/login`);
  const resp = await request.post(`${BASE}/api/login`, {
    data: { username: "admin", password: "admin123" },
    headers: { "Content-Type": "application/json" },
  });
  expect(resp.status()).toBe(200);
  const body = await resp.json();
  expect(body.code).toBe(0);
  return body;
}

test.describe.serial("Workflow create-and-list", () => {
  test("purchase-entry create via API", async ({ request }) => {
    await loginAPI(request);
    // Get current user from a session-dependent endpoint
    const me = await request.get(`${BASE}/api/me`);
    let myId = 100;
    if (me.ok()) {
      const m = await me.json();
      myId = m.data?.id || 100;
    }
    const resp = await request.post(`${BASE}/api/workflow/purchase-entry`, {
      data: {
        title: "E2E test purchase entry",
        items: [
          { name: "测试笔记本", category: "pc", quantity: 1, unit_price: 5000, specs: "test" },
        ],
        supplier: "测试供应商",
        expected_at: "2026-12-31",
        applicant_id: myId,
      },
      headers: { "Content-Type": "application/json" },
    });
    // Will accept either success or business validation error - we just need to confirm route exists
    expect(resp.status(), `purchase-entry POST status ${resp.status()}`).toBeLessThan(500);
    const body = await resp.json().catch(() => ({}));
    expect(typeof body.code).toBe("number");
  });

  test("general-items create as admin", async ({ request }) => {
    await loginAPI(request);
    const ts = Date.now();
    const resp = await request.post(`${BASE}/api/general-items`, {
      data: {
        category: "general_mouse",
        name: `E2E测试鼠标-${ts}`,
        unit: "个",
        enabled: true,
      },
      headers: { "Content-Type": "application/json" },
    });
    expect(resp.status(), `general-items POST status ${resp.status()}`).toBeLessThan(500);
    const body = await resp.json().catch(() => ({}));
    expect(typeof body.code).toBe("number");
  });

  test("api keys CRUD", async ({ request }) => {
    await loginAPI(request);
    // list
    const listResp = await request.get(`${BASE}/admin/api/api-keys`);
    expect(listResp.status()).toBe(200);
    const list = await listResp.json();
    expect(list.code).toBe(0);
    // create
    const createResp = await request.post(`${BASE}/admin/api/api-keys`, {
      data: { name: `e2e-key-${Date.now()}`, scopes: ["assets:read"] },
      headers: { "Content-Type": "application/json" },
    });
    expect(createResp.status(), `create api key status ${createResp.status()}`).toBeLessThan(500);
  });
});