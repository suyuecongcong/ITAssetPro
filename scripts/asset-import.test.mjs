import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const source = readFileSync(new URL('../web/static/js/app-assets.js', import.meta.url), 'utf8');
const uploadSource = source.slice(source.indexOf('  async function uploadImportFile(file)'), source.indexOf('  async function finalizeAssetImport(result)'));

function setup() {
  const requests = [];
  const context = vm.createContext({
    FormData,
    fetch: async (url, options) => {
      requests.push(new Request(`http://localhost${url}`, options));
      return { ok: true, json: async () => ({ code: 0, data: {} }) };
    },
  });
  vm.runInContext(uploadSource, context);
  return { context, requests };
}

test('preview and large selection commit both upload the original Excel in a bounded multipart form', async () => {
  const { context, requests } = setup();
  const file = new File(['original workbook bytes'], '资产.xlsx', { type: 'application/vnd.openxmlformats-officedocument.spreadsheetml.sheet' });
  const selectedRows = Array.from({ length: 2200 }, (_, i) => i + 2);
  await context.uploadImportFile(file);
  await context.uploadImportFileWithConfirm(file, { replace_rows: selectedRows });

  for (const [index, request] of requests.entries()) {
    const boundary = request.headers.get('content-type').split('boundary=')[1];
    const encoded = await request.clone().text();
    const parts = encoded.split(`--${boundary}\r\n`).length - 1;
    assert.ok(parts < 10, `request has ${parts} multipart parts; Go rejects more than 1000`);
    const form = await request.formData();
    const uploaded = form.get('file');
    assert.equal(uploaded.name, file.name);
    assert.equal(await uploaded.text(), await file.text());
    assert.equal(form.get('mode'), index === 0 ? 'preview' : 'commit');
    if (index === 1) {
      const rows = form.getAll('change_rows').flatMap(value => value.split(',')).map(Number);
      assert.deepEqual(rows, selectedRows);
      assert.equal(form.get('confirm_changes'), null, 'selecting visible rows must not enable unrestricted replacement');
    }
  }
});

test('commit preserves partial selection and new-only semantics', async () => {
  for (const selectedRows of [[], [2, 7, 1002]]) {
    const { context, requests } = setup();
    await context.uploadImportFileWithConfirm(new File(['xlsx'], 'assets.xlsx'), { replace_rows: selectedRows });
    const form = await requests[0].formData();
    const rows = form.getAll('change_rows').flatMap(value => value.split(',')).map(Number);
    assert.deepEqual(rows, selectedRows);
    assert.equal(form.get('confirm'), '1');
    assert.equal(form.get('confirm_changes'), null);
  }
});
