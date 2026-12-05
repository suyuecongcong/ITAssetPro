import { test, expect } from '@playwright/test';
import { readFileSync } from 'node:fs';

test.use({ channel: process.env.PLAYWRIGHT_CHROMIUM_CHANNEL || undefined });
const source = readFileSync('web/static/js/app-personnel.js', 'utf8');
const script = source.slice(source.indexOf('function initStorageLocationsTabContent()'), source.indexOf('function initDepartmentsTabContent()'));
const template = readFileSync('web/templates/personnel/index.html', 'utf8');
const markup = template.slice(template.indexOf('<div id="storageLocationsContent"'), template.indexOf('</main>'));

async function showLocations(page, { confirmed = true, error = '' } = {}) {
  const locations = [
    { name: '手动机房', source: 'manual' },
    { name: '苏州内置机房', source: 'builtin' },
  ];
  const deletes = [];
  await page.route('**/storage-location-test', route => route.fulfill({ contentType: 'text/html; charset=utf-8', body: markup }));
  await page.route(/\/api\/storage-locations(?:\/.*)?$/, async route => {
    if (route.request().method() === 'DELETE') {
      const name = decodeURIComponent(new URL(route.request().url()).pathname.split('/').pop());
      deletes.push(name);
      if (error) return route.fulfill({ status: 400, json: { code: 400, message: error } });
      locations.splice(locations.findIndex(item => item.name === name), 1);
    }
    await route.fulfill({ json: { code: 0, message: '存放位置已删除', data: locations } });
  });
  await page.goto('/storage-location-test');
  await page.evaluate(({ script, confirmed }) => {
    window.qs = selector => document.querySelector(selector);
    window.escapeHTML = value => String(value).replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
    window.confirmations = [];
    window.modalConfirm = async message => { window.confirmations.push(message); return confirmed; };
    window.fetchJSON = async (url, options) => { const response = await fetch(url, options); return { data: await response.json() }; };
    document.getElementById('storageLocationsContent').classList.remove('hidden');
    new Function(`${script}\ninitStorageLocationsTabContent();`)();
  }, { script, confirmed });
  await expect(page.locator('[data-storage-location]')).toHaveCount(2);
  return deletes;
}

test('manual and built-in locations can be deleted with refreshed tree and parent choices', async ({ page }) => {
  const deletes = await showLocations(page);
  for (const name of ['手动机房', '苏州内置机房']) {
    const node = page.locator('[data-storage-location]').filter({ hasText: name });
    await node.getByRole('button', { name: '删除', exact: true }).click();
    await expect(node).toHaveCount(0);
    await expect(page.locator('#storageLocationParentSelect')).not.toContainText(name);
  }
  expect(deletes).toEqual(['手动机房', '苏州内置机房']);
  expect(await page.evaluate(() => window.confirmations.length)).toBe(2);
  await expect(page.locator('#storageLocationStatusBox')).toContainText('删除');
});

test('canceling location deletion sends no delete request', async ({ page }) => {
  const deletes = await showLocations(page, { confirmed: false });
  await page.locator('[data-storage-location]').first().getByRole('button', { name: '删除', exact: true }).click();
  await expect.poll(() => page.evaluate(() => window.confirmations.length)).toBe(1);
  await expect(page.locator('[data-storage-location]')).toHaveCount(2);
  expect(deletes).toEqual([]);
});

test('a location still in use remains visible and reports the server reason', async ({ page }) => {
  await showLocations(page, { error: '该存放位置仍被资产使用，请先迁移资产' });
  const button = page.locator('[data-storage-location]').first().getByRole('button', { name: '删除', exact: true });
  await button.click();
  await expect(page.locator('#storageLocationStatusBox')).toContainText('请先迁移资产');
  await expect(page.locator('[data-storage-location]')).toHaveCount(2);
  await expect(button).toBeEnabled();
});
