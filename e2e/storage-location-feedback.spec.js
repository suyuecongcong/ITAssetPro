import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

test.use({ channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL || undefined });
const source = readFileSync('web/static/js/app-personnel.js', 'utf8');
const script = source.slice(source.indexOf('function initStorageLocationsTabContent()'));
const template = readFileSync('web/templates/personnel/index.html', 'utf8').replace(/\{\{[\s\S]*?\}\}/g, '');

async function openLocationPage(page, { saveError = '', reloadError = '', pauseReload = false } = {}) {
  const locations = [{ name: '机房A', source: 'manual', role_assignments: {} }];
  let loads = 0;
  let resumeReload;
  const pendingReload = new Promise(resolve => { resumeReload = resolve; });
  await page.route('**/personnel-feedback-test', route => route.fulfill({ contentType: 'text/html; charset=utf-8', body: template }));
  await page.route('**/static/css/tailwind.css', route => route.fulfill({ path: 'web/static/css/tailwind.css' }));
  await page.route('**/api/**', async route => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (path === '/api/departments') return route.fulfill({ json: { code: 0, data: [] } });
    if (path === '/api/users') return route.fulfill({ json: {
      code: 0, total: 1, page_size: 1000,
      data: [{ id_str: '2059080946593828901', username: 'engineer', real_name: '测试工程师' }],
    } });
    if (request.method() === 'PUT' && path.endsWith('/roles')) {
      if (saveError) return route.fulfill({ status: 400, json: { code: 400, message: saveError } });
      const { role, user_ids: userIDs } = request.postDataJSON();
      locations[0].role_assignments[role] = userIDs;
      return route.fulfill({ json: { code: 0, message: '存放位置角色分配更新成功', data: locations } });
    }
    if (path === '/api/storage-locations') {
      loads++;
      if (loads > 1 && pauseReload) await pendingReload;
      if (loads > 1 && reloadError) return route.fulfill({ status: 500, json: { code: 500, message: reloadError } });
      return route.fulfill({ json: { code: 0, data: locations } });
    }
    throw new Error(`Unexpected request: ${request.method()} ${request.url()}`);
  });
  await page.goto('/personnel-feedback-test');
  await page.evaluate(script => {
    window.qs = selector => document.querySelector(selector);
    window.qsa = selector => Array.from(document.querySelectorAll(selector));
    window.escapeHTML = value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
    window.fetchJSON = async (url, options) => {
      const response = await fetch(url, options);
      return { ok: response.ok, data: await response.json() };
    };
    new Function(`${script}\ninitDepartmentsTabContent();\ninitStorageLocationsTabContent();`)();
    document.getElementById('storageLocationsContent').classList.remove('hidden');
  }, script);
  await page.locator('#storageLocationTree [data-action="storage-location-role"]').click();
  await expect(page.locator('#deptRoleModal')).toBeVisible();
  await page.locator('#deptRoleSelector [data-role="it_engineer"]').click();
  await page.locator('#deptRoleAvailableList [data-role-action="add"]').click();
  return { resumeReload: () => resumeReload?.() };
}

test('saving a location role reports success on the visible location tab', async ({ page }) => {
  await openLocationPage(page);
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  await expect(page.locator('#storageLocationStatusBox')).toBeVisible();
  await expect(page.locator('#storageLocationStatusBox')).toContainText('机房A 的角色分配已保存');
  await expect(page.locator('#departmentsContent')).toBeHidden();
  await expect(page.locator('#departmentStatusBox')).not.toContainText('机房A');
  await page.locator('#storageLocationTree [data-action="storage-location-role"]').click();
  await page.locator('#deptRoleSelector [data-role="it_engineer"]').click();
  await expect(page.locator('#deptRoleSelectedList')).toContainText('测试工程师');
});

test('a refresh failure after saving clearly reports that the role was saved', async ({ page }) => {
  await openLocationPage(page, { reloadError: '加载位置超时' });
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  await expect(page.locator('#storageLocationStatusBox')).toBeVisible();
  await expect(page.locator('#storageLocationStatusBox')).toContainText('角色分配已保存');
  await expect(page.locator('#storageLocationStatusBox')).toContainText('刷新列表失败');
  await expect(page.locator('#storageLocationStatusBox')).toContainText('加载位置超时');
});

test('save confirmation appears immediately while the location refresh is pending', async ({ page }) => {
  const controls = await openLocationPage(page, { pauseReload: true });
  try {
    await page.locator('#deptRoleSaveBtn').click();
    await expect(page.locator('#deptRoleModal')).toBeHidden();
    await expect(page.locator('#storageLocationStatusBox')).toContainText('角色分配已保存');
  } finally {
    controls.resumeReload();
  }
});

test('a rejected save leaves a visible error inside the open role modal', async ({ page }) => {
  await openLocationPage(page, { saveError: '部分用户不存在' });
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleModal')).toBeVisible();
  await expect(page.locator('#deptRoleFormError')).toBeVisible();
  await expect(page.locator('#deptRoleFormError')).toContainText('部分用户不存在');
  await expect(page.locator('#deptRoleSaveBtn')).toBeEnabled();
  await expect(page.locator('#storageLocationStatusBox')).not.toContainText('角色分配已保存');
});
