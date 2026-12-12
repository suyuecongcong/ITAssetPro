import { test, expect } from "@playwright/test";
import fs from "node:fs";
import path from "node:path";

const BASE = process.env.BASE_URL || "http://127.0.0.1:8888";
const PASSWORD = "admin123";
const EXPORT_DIR = path.join(process.cwd(), "test-results", "e2e-exports");

async function login(page, username) {
  await page.goto(`${BASE}/login`);
  await page.locator("#loginUsername").fill(username);
  await page.locator("#loginPassword").fill(PASSWORD);
  await page.locator("#loginSubmit").click();
  await page.waitForURL(/\/dashboard(?:$|\?)/);
}

function watchJavaScriptErrors(page) {
  const errors = [];
  page.on("pageerror", (error) => errors.push(`pageerror: ${error.message}`));
  page.on("console", (message) => {
    if (message.type() !== "error") return;
    const text = message.text();
    if (text.includes("Failed to load resource") || text.includes("favicon")) return;
    errors.push(`console.error: ${text}`);
  });
  return () => expect(errors, `浏览器脚本错误：\n${errors.join("\n")}`).toHaveLength(0);
}

async function apiJSON(response, expectedStatus = 200) {
  expect(response.status(), `接口 ${response.url()} 返回 ${response.status()}: ${await response.text()}`).toBe(expectedStatus);
  return response.json();
}

async function listWorkflows(page, status = "pending") {
  const response = await page.request.get(`${BASE}/api/workflow/pending?status=${status}&page=1&page_size=100`);
  const body = await apiJSON(response);
  expect(body.code).toBe(0);
  expect(Array.isArray(body.data)).toBe(true);
  return body.data;
}

async function fillPurchaseForm(page, suffix) {
  const form = page.locator("#purchaseForm");
  await form.locator('[name="contract_name"]').fill(`E2E低值采购合同${suffix}`);
  await form.locator('[name="contract_no"]').fill(`E2E-HT-${suffix}`);
  await form.locator('[name="supplier"]').fill("E2E验收供应商");
  await form.locator('[name="supplier_address"]').fill("武汉市验收路1号");
  await form.locator('[name="supplier_contact"]').fill("测试联系人");
  await form.locator('[name="supplier_phone"]').fill("13800000000");
  for (const name of [
    "check_appearance", "check_attachment", "check_config", "check_safety", "check_aftersale",
    "check_function", "check_performance", "check_compatibility", "check_other",
  ]) {
    await form.locator(`[name="${name}"]`).selectOption("通过");
  }
  const asset = page.locator('#assetListContainer [data-index="0"]');
  await asset.locator('[data-field="name"]').fill(`E2E低值笔记本${suffix}`);
  await asset.locator('[data-field="purchase_request_no"]').fill(`E2E-PR-${suffix}`);
  await asset.locator('[data-field="department_id"]').selectOption("9100");
  await asset.locator('[data-field="location"]').selectOption("武汉");
  await asset.locator('[data-field="asset_type"]').selectOption("fixed");
  await asset.locator('[data-field="brand"]').fill("E2E品牌");
  await asset.locator('[data-field="model"]').fill("E2E-LOW-2000");
}

async function confirmAppModal(page, label) {
  const button = page.locator("#appModalActions button").filter({ hasText: new RegExp(`^${label}$`) });
  await expect(button).toBeVisible();
  await button.click();
}

test.describe.serial("六项资产入库增强：真实浏览器三角色验收", () => {
  test("采购：暂存恢复、价格下界、低值分流及原单撤回重提", async ({ page }) => {
    const assertNoJavaScriptErrors = watchJavaScriptErrors(page);
    const suffix = Date.now().toString();
    await login(page, "e2e_purchase");
    await page.goto(`${BASE}/workflow/purchase-entry`);
    await fillPurchaseForm(page, suffix);

    await page.locator('[data-field="price"]').fill("2000");
    await page.locator("#purchaseDraftSave").click();
    await expect(page.locator("#purchaseSuccess")).toContainText("草稿已暂存");
    await page.reload();
    await expect(page.locator("#purchaseDraftBanner")).toBeVisible();
    await expect(page.locator("#purchaseDraftBannerText")).toContainText(`E2E低值笔记本${suffix}`);
    await page.locator("#purchaseDraftRestore").click();
    await expect(page.locator('[name="contract_no"]')).toHaveValue(`E2E-HT-${suffix}`);
    await expect(page.locator('[data-field="name"]')).toHaveValue(`E2E低值笔记本${suffix}`);
    await expect(page.locator('[data-field="price"]')).toHaveValue("2000");

    await page.locator('[data-field="price"]').fill("999.99");
    await page.locator("#purchaseSubmit").click();
    await expect(page.locator("#purchaseError")).toContainText("单价低于 1000 元");
    await expect(page.locator("#appModalContainer")).toBeHidden();

    await page.locator('[data-field="price"]').fill("2000");
    await page.locator("#purchaseSubmit").click();
    await expect(page.locator("#appModalTitle")).toHaveText("提交前检查");
    await confirmAppModal(page, "确认提交");
    await expect(page.locator("#purchaseSuccess")).toContainText("采购入库申请已提交");
    await page.waitForURL(/\/workflow\/pending/);

    const processed = await listWorkflows(page, "processed");
    const created = processed.find((item) => item.form_data?.contract_no === `E2E-HT-${suffix}`);
    expect(created, "采购已处理列表应包含新建低值流程").toBeTruthy();
    expect(created.business_type).toBe("purchase_entry_low_value");
    expect(created.total_steps).toBe(4);
    expect(created.current_step).toBe(2);
    const workflowId = created.id;

    await page.locator("#tabProcessed").click();
    const withdraw = page.locator(`[data-withdraw-workflow="${workflowId}"]`);
    await expect(withdraw).toBeVisible();
    await withdraw.click();
    await expect(page.locator("#appModalBody")).toContainText("撤回后流程会回到待处理");
    await confirmAppModal(page, "撤回");
    await confirmAppModal(page, "知道了");

    const pendingRow = page.locator("#workflowTableBody tr").filter({ hasText: workflowId });
    await expect(pendingRow).toBeVisible();
    await expect(pendingRow).toContainText("采购申请");
    await pendingRow.getByRole("link", { name: "去处理" }).click();
    await page.waitForURL(new RegExp(`/workflow/${workflowId}/purchase-entry$`));
    await expect(page.locator("body")).toContainText("已撤回到您的待办");
    await expect(page.locator('[name="contract_no"]')).toHaveValue(`E2E-HT-${suffix}`);
    await page.locator('[name="contract_name"]').fill(`E2E低值采购合同${suffix}-撤回后修改`);
    await page.locator('[data-field="price"]').fill("2500");
    await page.locator("#purchaseSubmit").click();
    await confirmAppModal(page, "确认提交");
    await expect(page.locator("#purchaseSuccess")).toContainText("已重新提交");
    await page.waitForURL(/\/workflow\/pending/);

    const detailResponse = await page.request.get(`${BASE}/api/workflow/${workflowId}`);
    const detailBody = await apiJSON(detailResponse);
    expect(detailBody.data.id).toBe(workflowId);
    expect(detailBody.data.business_type).toBe("purchase_entry_low_value");
    expect(detailBody.data.current_step).toBe(2);
    expect(detailBody.data.status).toBe("pending");
    expect(detailBody.data.form_data.contract_name).toContain("撤回后修改");
    expect(detailBody.data.form_data.asset_list[0].price).toBe(2500);
    const processedAfter = await listWorkflows(page, "processed");
    expect(processedAfter.filter((item) => item.form_data?.contract_no === `E2E-HT-${suffix}`)).toHaveLength(1);
    assertNoJavaScriptErrors();
  });

  test("区域与总部：跨区拒绝、邮寄信息留痕及收货更新位置", async ({ page }) => {
    const assertNoJavaScriptErrors = watchJavaScriptErrors(page);
    await login(page, "e2e_beijing");
    const forbidden = await page.evaluate(async () => {
      const response = await fetch("/api/assets/9201/status-change", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ change_type: "repair_return", tracking_no: "SF-E2E-CROSS", reason: "跨区越权测试" }),
      });
      return { status: response.status, body: await response.json() };
    });
    expect(forbidden.status).toBe(403);
    expect(forbidden.body.message).toContain("负责区域");
    await page.goto(`${BASE}/logout`);

    await login(page, "e2e_wuhan");
    await page.goto(`${BASE}/assets/IT-E2E-REGION-001`);
    await expect(page.locator("#statusChangeBtn")).toBeVisible();
    await page.locator("#statusChangeBtn").click();
    await page.locator("#statusChangeType").selectOption("repair_return");
    await page.locator("#statusChangeTrackingNo").fill("SF-E2E-20261208");
    await page.locator("#statusChangeCourier").fill("顺丰速运");
    await page.locator("#statusChangeReason").fill("主板故障，寄回总部维修");
    await page.locator("#statusChangeRemark").fill("E2E区域状态变更验收");
    await page.locator("#statusChangeModalSubmit").click();
    await expect(page.locator("#appModalBody")).toContainText("等待总部确认收货");
    await confirmAppModal(page, "知道了");
    await page.waitForLoadState("domcontentloaded");
    await expect(page.locator("body")).toContainText("寄回中");
    await expect(page.locator("#assetDetailFlowList")).toContainText("SF-E2E-20261208");
    await expect(page.locator("#assetDetailFlowList")).toContainText("主板故障，寄回总部维修");
    await expect(page.locator("#assetDetailFlowList")).toContainText("E2E武汉管理员");

    const processed = await listWorkflows(page, "processed");
    const change = processed.find((item) => item.business_type === "asset_status_change" && item.form_data?.asset_id === 9201);
    expect(change).toBeTruthy();
    expect(change.current_step).toBe(2);
    expect(change.form_data.from_location).toBe("武汉");
    expect(change.form_data.pending_location).toBe("总部");
    expect(change.form_data.operator_name).toBe("E2E武汉管理员");
    const workflowId = change.id;
    await page.goto(`${BASE}/logout`);

    await login(page, "e2e_hq");
    await page.goto(`${BASE}/workflow/pending`);
    const hqRow = page.locator("#workflowTableBody tr").filter({ hasText: workflowId });
    await expect(hqRow).toBeVisible();
    await expect(hqRow).toContainText("总部确认收货");
    await hqRow.getByRole("link", { name: "去处理" }).click();
    await expect(page.locator("#workflowGenericFormData")).toContainText("SF-E2E-20261208");
    await page.locator("#workflowGenericComment").fill("总部已收货，外包装完好");
    await page.locator("#workflowGenericApprove").click();
    await page.waitForURL(/\/workflow\/pending/);

    const assetResponse = await page.request.get(`${BASE}/api/assets/IT-E2E-REGION-001`);
    const assetBody = await apiJSON(assetResponse);
    expect(assetBody.data.status).toBe("maintenance");
    expect(assetBody.data.location).toBe("总部");
    await page.goto(`${BASE}/assets/IT-E2E-REGION-001`);
    await expect(page.locator("body")).toContainText("维修中");
    await expect(page.locator("body")).toContainText("总部");
    assertNoJavaScriptErrors();
  });

  test("财务：低值流程不进财务，按月下载领用与归还Excel", async ({ page }) => {
    const assertNoJavaScriptErrors = watchJavaScriptErrors(page);
    await login(page, "e2e_finance");
    const pending = await listWorkflows(page, "pending");
    expect(pending.filter((item) => item.business_type === "purchase_entry_low_value")).toHaveLength(0);

    await page.goto(`${BASE}/dashboard`);
    await expect(page.locator("#rrExportMonth")).toBeVisible();
    await page.locator("#rrExportMonth").fill("2026-12");
    fs.mkdirSync(EXPORT_DIR, { recursive: true });
    for (const testCase of [
      { button: "#rrExportReceiveBtn", file: "领用记录_202612.xlsx", saved: "receive-202612.xlsx" },
      { button: "#rrExportReturnBtn", file: "归还记录_202612.xlsx", saved: "return-202612.xlsx" },
    ]) {
      const downloadPromise = page.waitForEvent("download");
      await page.locator(testCase.button).click();
      const download = await downloadPromise;
      expect(download.suggestedFilename()).toBe(testCase.file);
      expect(await download.failure()).toBeNull();
      const target = path.join(EXPORT_DIR, testCase.saved);
      await download.saveAs(target);
      const content = fs.readFileSync(target);
      expect(content.length).toBeGreaterThan(1000);
      expect(content.subarray(0, 2).toString()).toBe("PK");
    }
    assertNoJavaScriptErrors();
  });
});
