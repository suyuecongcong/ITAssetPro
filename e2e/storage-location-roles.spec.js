import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

test.use({ channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL || undefined });
const source = readFileSync('web/static/js/app-personnel.js', 'utf8');
const script = source.slice(source.indexOf('  // ==================== 四角色分配弹窗'), source.indexOf('  // ==================== 事件绑定', source.indexOf('  // ==================== 四角色分配弹窗')));
const template = readFileSync('web/templates/personnel/index.html', 'utf8');
const markup = template.slice(template.indexOf('    <!-- 四角色分配 Modal -->'), template.indexOf('    <!-- 部门 IT 工程师设置 Modal -->'));
const roles = ['purchase', 'asset_admin', 'it_engineer', 'finance'];
const assignments = {
  purchase: ['2059080946593828901'],
  asset_admin: ['2059080946593828902'],
  it_engineer: ['2059080946593828903'],
  finance: ['2059080946593828904'],
};

async function showRoleModal(page, initialAssignments = {}) {
  await page.route('**/storage-location-roles-test', route => route.fulfill({
    contentType: 'text/html; charset=utf-8',
    body: `<style>.hidden { display: none; }</style>${markup}`,
  }));
  await page.goto('/storage-location-roles-test');
  await page.evaluate(({ script, initialAssignments }) => {
    window.qs = selector => document.querySelector(selector);
    window.qsa = selector => Array.from(document.querySelectorAll(selector));
    window.escapeHTML = value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
    window.setModalVisible = (modal, visible) => modal.classList.toggle('hidden', !visible);
    window.statuses = [];
    window.showStatus = (type, message) => window.statuses.push({ type, message });
    window.savedLocation = { name: '总部-机房', source: 'manual', role_assignments: initialAssignments };
    window.users = [1, 2, 3, 4].map(index => ({
      id_str: `205908094659382890${index}`,
      username: `user${index}`,
      real_name: `负责人${index}`,
    }));
    window.requests = [];
    window.failRole = '';
    window.reloadCount = 0;
    window.reloadPersonnelStorageLocations = async () => { window.reloadCount++; };
    // The handler reads the whole location setting before writing its updated copy.
    // Yielding after the read makes overlapping requests deterministically share
    // a stale snapshot, as they can with real database/network latency.
    window.fetchJSON = async (url, options) => {
      if (url === '/api/users?page=1&page_size=1000') return { data: { code: 0, data: window.users } };
      if (url !== '/api/storage-locations/' + encodeURIComponent('总部-机房') + '/roles' || options.method !== 'PUT') {
        throw new Error(`Unexpected request: ${url}`);
      }
      const { role, user_ids: userIDs } = JSON.parse(options.body);
      window.requests.push({ role, userIDs });
      const snapshot = structuredClone(window.savedLocation);
      if (window.pauseNextWrite) {
        window.pauseNextWrite = false;
        await new Promise(resolve => { window.resumeWrite = resolve; });
      }
      await Promise.resolve();
      if (window.failRole === role) return { data: { code: 500, message: '保存存放位置角色失败' } };
      if (userIDs.length) snapshot.role_assignments[role] = userIDs;
      else delete snapshot.role_assignments[role];
      window.savedLocation = snapshot;
      return { data: { code: 0, data: [snapshot] } };
    };
    new Function(script)();
    return window.openStorageLocationRoleModal(structuredClone(window.savedLocation));
  }, { script, initialAssignments });
}

async function selectUser(page, role, userIndex) {
  await page.locator(`#deptRoleSelector [data-role="${role}"]`).click();
  await page.locator(`#deptRoleAvailableList [data-uid="205908094659382890${userIndex}"]`).click();
}

async function expectSavedAssignments(page, expected) {
  expect(await page.evaluate(() => window.savedLocation.role_assignments)).toEqual(expected);
  await page.evaluate(() => window.openStorageLocationRoleModal(structuredClone(window.savedLocation)));
  for (const role of roles) {
    await page.locator(`#deptRoleSelector [data-role="${role}"]`).click();
    const selected = page.locator('#deptRoleSelectedList [data-role-action="remove"]');
    await expect(selected).toHaveCount(expected[role]?.length || 0);
    if (expected[role]?.length) await expect(selected.first()).toHaveAttribute('data-uid', expected[role][0]);
  }
}

test('saving all four location roles retains every assignee after reopening', async ({ page }) => {
  await showRoleModal(page);
  for (const [index, role] of roles.entries()) await selectUser(page, role, index + 1);
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  expect(await page.evaluate(() => window.reloadCount)).toBe(1);
  await expectSavedAssignments(page, assignments);
});

test('clearing one location role preserves the other three', async ({ page }) => {
  await showRoleModal(page, assignments);
  await page.locator('#deptRoleSelectedList [data-role-action="remove"]').click();
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  await expectSavedAssignments(page, {
    asset_admin: assignments.asset_admin,
    it_engineer: assignments.it_engineer,
    finance: assignments.finance,
  });
});

test('changing one role submits it once without validating unchanged roles', async ({ page }) => {
  await showRoleModal(page, assignments);
  await page.locator('#deptRoleSelector [data-role="it_engineer"]').click();
  await page.locator('#deptRoleSelectedList [data-role-action="remove"]').click();
  await selectUser(page, 'it_engineer', 1);
  await page.evaluate(() => { window.failRole = 'finance'; });
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleSaveBtn')).toBeEnabled();
  expect(await page.evaluate(() => window.requests)).toEqual([
    { role: 'it_engineer', userIDs: ['2059080946593828901'] },
  ]);
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  await expectSavedAssignments(page, { ...assignments, it_engineer: ['2059080946593828901'] });
});

test('assigning only finance does not submit the empty purchase tab', async ({ page }) => {
  await showRoleModal(page);
  await selectUser(page, 'finance', 4);
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  expect(await page.evaluate(() => window.requests)).toEqual([
    { role: 'finance', userIDs: ['2059080946593828904'] },
  ]);
  await expectSavedAssignments(page, { finance: assignments.finance });
});

test('a failed save stays open without success and can be retried with all selections', async ({ page }) => {
  await showRoleModal(page);
  for (const [index, role] of roles.entries()) await selectUser(page, role, index + 1);
  await page.evaluate(() => { window.failRole = 'asset_admin'; });
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleFormError')).toContainText('保存存放位置角色失败');
  await expect(page.locator('#deptRoleModal')).toBeVisible();
  await expect(page.locator('#deptRoleSaveBtn')).toBeEnabled();
  expect(await page.evaluate(() => window.statuses)).toEqual([]);
  expect(await page.evaluate(() => window.reloadCount)).toBe(0);
  await page.evaluate(() => { window.failRole = ''; });
  await page.locator('#deptRoleSaveBtn').click();
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  await expectSavedAssignments(page, assignments);
});

test('an in-flight save uses the assignees selected when Save was clicked', async ({ page }) => {
  await showRoleModal(page);
  for (const [index, role] of roles.entries()) await selectUser(page, role, index + 1);
  await page.evaluate(() => { window.pauseNextWrite = true; });
  await page.locator('#deptRoleSaveBtn').click();
  await expect.poll(() => page.evaluate(() => typeof window.resumeWrite)).toBe('function');
  await page.locator('#deptRoleSelector [data-role="finance"]').click();
  await page.locator('#deptRoleSelectedList [data-role-action="remove"]').click();
  await selectUser(page, 'finance', 1);
  await page.evaluate(() => window.resumeWrite());
  await expect(page.locator('#deptRoleModal')).toBeHidden();
  await expectSavedAssignments(page, assignments);
});

test('opening another location does not redirect the pending role writes', async ({ page }) => {
  await showRoleModal(page);
  for (const [index, role] of roles.entries()) await selectUser(page, role, index + 1);
  await page.evaluate(() => { window.pauseNextWrite = true; });
  await page.locator('#deptRoleSaveBtn').click();
  await expect.poll(() => page.evaluate(() => typeof window.resumeWrite)).toBe('function');
  await page.locator('[data-close-dept-role-modal]').first().click();
  await page.evaluate(() => window.openStorageLocationRoleModal({ name: '另一个机房', role_assignments: {} }));
  await page.evaluate(() => window.resumeWrite());
  await expect(page.locator('#deptRoleSaveBtn')).toBeEnabled();
  expect(await page.evaluate(() => window.savedLocation.role_assignments)).toEqual(assignments);
});
