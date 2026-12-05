import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

test.use({ channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL || undefined });

const template = readFileSync('web/templates/assets/index.html', 'utf8');
const markup = template.replace(/{{[\s\S]*?}}/g, '')
  .replace(/<script\b[^>]*\bsrc=[^>]*><\/script>/g, '')
  .replace(/<link\b[^>]*>/g, '');
const locations = [{ name: '总部仓库' }, { name: '总部 / 二楼机房' }, { name: '研发 "A&B" <库房>' }];

async function showAssets(page, location) {
  const asset = { id_str: '9007199254740993', asset_no: 'NB-001', model: 'ThinkPad', category: 'laptop', status: 'idle', ownership: 'public', location };
  const updates = [];
  await page.route('**/asset-edit-location-test', route => route.fulfill({ contentType: 'text/html; charset=utf-8', body: markup }));
  await page.route('**/api/**', async route => {
    const url = new URL(route.request().url());
    let data;
    if (url.pathname === '/api/assets' && route.request().method() === 'GET') {
      data = { code: 0, data: [asset], total: 1 };
    } else if (url.pathname === `/api/assets/${asset.id_str}` && route.request().method() === 'PUT') {
      const payload = route.request().postDataJSON();
      updates.push(payload);
      Object.assign(asset, payload);
      data = { code: 0 };
    } else if (url.pathname === '/api/storage-locations') {
      data = { code: 0, data: locations };
    } else if (['/api/assets/assignable/users', '/api/assets/assignable/departments'].includes(url.pathname)) {
      data = { code: 0, data: [] };
    } else {
      throw new Error(`Unexpected request: ${route.request().method()} ${url.pathname}`);
    }
    await route.fulfill({ json: data });
  });
  await page.goto('/asset-edit-location-test');
  await page.addStyleTag({ path: 'web/static/css/tailwind.css' });
  await page.addScriptTag({ path: 'web/static/js/app-core.js' });
  await page.addScriptTag({ path: 'web/static/js/app-assets.js' });
  await page.evaluate(() => {
    document.body.dataset.role = 'admin';
    // Repair dialogs and global notices are outside this asset-edit fixture.
    window.initRepairsPage = () => {};
    window.modalAlert = async () => {};
    initAssetsListPage();
  });
  await expect(page.locator('#assetTableBody tr[data-asset-id]')).toHaveCount(1);
  return updates;
}

async function openEdit(page) {
  await page.locator('#assetTableBody tr[data-asset-id] [data-field="asset_no"]').click({ button: 'right' });
  await page.locator('#assetContextEdit').click();
  await expect(page.locator('#editAssetModal')).toBeVisible();
}

test('right-click edit offers managed locations and persists the selected location', async ({ page }) => {
  const updates = await showAssets(page, '总部仓库');
  await openEdit(page);
  const select = page.locator('select#editAssetLocation');
  await expect(select).toBeVisible();
  await expect(select).toHaveValue('总部仓库');
  await expect(select.locator('option')).toHaveText(['请选择', '总部仓库', '总部 / 二楼机房', '研发 "A&B" <库房>']);
  await select.selectOption('研发 "A&B" <库房>');
  await page.locator('#editAssetSubmit').click();
  await expect(page.locator('#editAssetModal')).toBeHidden();
  expect(updates).toHaveLength(1);
  expect(updates[0].location).toBe('研发 "A&B" <库房>');
  await expect(page.locator('#assetTableBody [data-field="location"]')).toHaveText('研发 "A&B" <库房>');
  await openEdit(page);
  await expect(select).toHaveValue('研发 "A&B" <库房>');
});

test('editing another field preserves an existing location outside the managed list', async ({ page }) => {
  const updates = await showAssets(page, '历史位置-工位A01');
  await openEdit(page);
  const select = page.locator('select#editAssetLocation');
  await expect(select).toHaveValue('历史位置-工位A01');
  await expect(select.locator('option')).toHaveText(['请选择', '总部仓库', '总部 / 二楼机房', '研发 "A&B" <库房>', '历史位置-工位A01']);
  await page.locator('#editAssetModel').fill('ThinkPad X13');
  await page.locator('#editAssetSubmit').click();
  await expect(page.locator('#editAssetModal')).toBeHidden();
  expect(updates[0].location).toBe('历史位置-工位A01');
});

test('an asset without a location keeps the placeholder until a managed location is selected', async ({ page }) => {
  const updates = await showAssets(page, '');
  await openEdit(page);
  const select = page.locator('select#editAssetLocation');
  await expect(select).toHaveValue('');
  await select.selectOption('总部 / 二楼机房');
  await page.locator('#editAssetSubmit').click();
  await expect(page.locator('#editAssetModal')).toBeHidden();
  expect(updates[0].location).toBe('总部 / 二楼机房');
});
