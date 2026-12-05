import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

test.use({ channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL || undefined });

const source = readFileSync('web/static/js/app-assets.js', 'utf8');
const renderer = source.slice(source.indexOf('  function renderTable(assets)'), source.indexOf('  function updateSelectionUI()'));
const core = readFileSync('web/static/js/app-core.js', 'utf8');
const departmentHelpers = core.slice(core.indexOf('function getDepartmentDisplayName('), core.indexOf('function toggle('));
const css = readFileSync('web/static/css/tailwind.css', 'utf8');

async function showAssets(page, assets, privileged = true) {
  await page.setContent('<table><tbody id="rows"></tbody></table><template id="row"><tr class="hover:bg-gray-50"><td data-field="asset_no"></td><td data-field="responsible"></td><td data-field="department"></td><td data-field="anomaly"></td></tr></template>');
  await page.addStyleTag({ content: css });
  await page.evaluate(({ renderer, departmentHelpers, assets, privileged }) => {
    const bindings = {
      tableBody: document.getElementById('rows'), assetRowTemplate: document.getElementById('row'),
      canViewAssetAnomalies: privileged, STATUS_CLASS: {}, STATUS_NAME: {}, selectedIds: new Set(),
      getCategoryName: () => '笔记本',
      formatDate: () => '-', getOwnershipName: () => '公司',
      escapeHTML: value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;'),
      updateSelectionUI() {}, bindAssetDeleteHandlers() {}, state: { total: assets.length, page: 1, pageSize: 50 },
      totalSpan: null, pageSpan: null, totalPagesSpan: null, totalPagesDisplay: null, pageSizeSelect: null, prevBtn: null, nextBtn: null,
    };
    new Function(...Object.keys(bindings), `${departmentHelpers}\n${renderer}\nrenderTable(${JSON.stringify(assets)});`)(...Object.values(bindings));
  }, { renderer, departmentHelpers, assets, privileged });
}

const departed = { id_str: '9007199254740993', asset_no: 'NB-001', status: 'in_use', responsible_user: { real_name: '离职同事' }, has_anomaly: true, anomaly_flags: ['responsible_user_departed'], anomaly_labels: ['责任人已离职 · 设备待交接'] };

test('departed owner devices stand out in red while other anomalies remain amber', async ({ page }) => {
  await showAssets(page, [departed, { ...departed, id_str: '2', anomaly_flags: ['region_department_mismatch'], anomaly_labels: ['区域归属异常'] }]);
  const rows = page.locator('#rows tr');
  await expect(rows.nth(0)).toHaveClass(/bg-red-50/);
  await expect(rows.nth(0)).toHaveCSS('background-color', 'rgb(254, 242, 242)');
  await expect(rows.nth(0).getByText('责任人已离职 · 设备待交接')).toHaveClass(/bg-red-100/);
  await expect(rows.nth(1)).toHaveClass(/bg-amber-50/);
});

test('departure emphasis clears when ownership is resolved and stays hidden without permission', async ({ page }) => {
  await showAssets(page, [{ ...departed, has_anomaly: false, anomaly_flags: [], anomaly_labels: [] }]);
  await expect(page.locator('#rows tr')).not.toHaveClass(/bg-red-50/);
  await expect(page.locator('#rows')).not.toContainText('设备待交接');
  await showAssets(page, [departed], false);
  await expect(page.locator('#rows tr')).not.toHaveClass(/bg-red-50/);
  await expect(page.locator('#rows')).not.toContainText('设备待交接');
});

test('asset department cells display only the current primary department and follow recipient changes', async ({ page }) => {
  const primary = { id: 92, name: '测试部' };
  const secondary = { id: 7, name: '运维部' };
  const owner = { real_name: '测试员工', department_id: 92, departments: [secondary, primary] };
  const asset = { id_str: '1', asset_no: 'NB-PRIMARY', status: 'in_use', responsible_user: owner, responsible_department: secondary };
  await showAssets(page, [asset]);
  await expect(page.locator('#rows [data-field="department"]')).toHaveText('测试部');
  owner.department_id = 7;
  await showAssets(page, [asset]);
  await expect(page.locator('#rows [data-field="department"]')).toHaveText('运维部');
  asset.pending_user = { real_name: '新领用人', department_id: 92, departments: [secondary, primary] };
  await showAssets(page, [asset]);
  await expect(page.locator('#rows [data-field="department"]')).toHaveText('测试部');
});

test('department hierarchy shows parent and primary department with the full path available on hover', async ({ page }) => {
  const primary = { id: 112, name: 'Sysplorer组', full_path: '苏州同元软控/平台研发部/Sysplorer组' };
  const secondary = { id: 98, name: '平台研发部' };
  await showAssets(page, [{
    id_str: '1', asset_no: 'PATH-001', status: 'in_use',
    responsible_user: { real_name: '测试员工', department_id: 112, department: primary, departments: [secondary, primary] },
    responsible_department: primary,
  }]);
  const cell = page.locator('#rows [data-field="department"]');
  await expect(cell).toHaveText('平台研发部 / Sysplorer组');
  await expect(cell).toHaveAttribute('title', '苏州同元软控 / 平台研发部 / Sysplorer组');
});
