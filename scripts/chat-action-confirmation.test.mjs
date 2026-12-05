import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import vm from 'node:vm';
import { fileURLToPath } from 'node:url';

const scriptPath = fileURLToPath(new URL('../web/static/js/chat-action-confirmation.js', import.meta.url));
const source = await readFile(scriptPath, 'utf8').catch(() => '');
const context = vm.createContext({
  console,
  encodeURIComponent,
  globalThis: null,
});
context.globalThis = context;
if (source) vm.runInContext(source, context, { filename: scriptPath });
const api = context.ITAssetAIAction || {};

const confirmationResponse = (overrides = {}) => ({
  type: 'action_confirmation',
  session_id: '42001',
  confirmation: {
    type: 'action_confirmation',
    proposal_id: 'proposal/return-1',
    action: 'asset.return.request',
    title: 'Confirm asset return',
    summary: {
      asset_no: 'IT-0001',
      user: 'Alex Chen',
      location: 'Shanghai HQ',
    },
    expires_at: '2026-09-14T12:00:00Z',
    ...overrides,
  },
});

const actionResultResponse = (overrides = {}) => ({
  type: 'action_result',
  session_id: '42001',
  action_result: {
    type: 'action_result',
    proposal_id: 'proposal/return-1',
    action: 'asset.return.request',
    resource_type: 'it_asset',
    resource_id: '7001',
    status: 'succeeded',
    result_reference: 'WF-7001',
    result: { workflow_id: 'WF-7001' },
    ...overrides,
  },
});

const jsonResponse = (status, payload) => ({
  ok: status >= 200 && status < 300,
  status,
  json: async () => payload,
});

const deferred = () => {
  let resolve;
  let reject;
  const promise = new Promise((resolvePromise, rejectPromise) => {
    resolve = resolvePromise;
    reject = rejectPromise;
  });
  return { promise, resolve, reject };
};

const requireAPI = () => {
  assert.equal(typeof api.createController, 'function', 'createController must be implemented');
  assert.equal(typeof api.normalizeConfirmation, 'function', 'normalizeConfirmation must be implemented');
  assert.equal(typeof api.formatPublicError, 'function', 'formatPublicError must be implemented');
};

const makeTextNode = () => {
  let text = '';
  return {
    get textContent() { return text; },
    set textContent(value) { text = String(value ?? ''); },
    set innerHTML(_) { throw new Error('server values must never use innerHTML'); },
  };
};

const makeHarness = ({ fetchImpl } = {}) => {
  requireAPI();
  const calls = [];
  const origin = { focusCount: 0, focus() { this.focusCount += 1; } };
  const modal = {
    open: false,
    title: makeTextNode(),
    summary: [],
    error: makeTextNode(),
    cancel: { disabled: false, width: 128, height: 40 },
    confirm: { disabled: false, width: 128, height: 40 },
  };
  const results = [];
  const effectiveFetch = fetchImpl || (async (url, options) => {
    calls.push({ url, options });
    return jsonResponse(200, actionResultResponse());
  });
  const controller = api.createController({
    fetchImpl: async (url, options) => {
      if (fetchImpl) calls.push({ url, options });
      return effectiveFetch(url, options);
    },
    getCSRFToken: () => 'csrf-token-1',
    getSessionID: () => '42001',
    renderModal: (confirmation) => {
      modal.open = true;
      modal.title.textContent = confirmation.title;
      modal.summary = confirmation.summary.map(({ label, value }) => {
        const labelNode = makeTextNode();
        const valueNode = makeTextNode();
        labelNode.textContent = label;
        valueNode.textContent = value;
        return { label: labelNode, value: valueNode, wraps: true };
      });
      return {
        setBusy(value) {
          modal.cancel.disabled = value;
          modal.confirm.disabled = value;
        },
        setError(message) {
          modal.error.textContent = message;
        },
      };
    },
    closeModal: () => {
      modal.open = false;
      origin.focus();
    },
    renderResult: (result) => results.push(result),
  });
  return { calls, controller, modal, origin, results };
};

test('normal: action_confirmation opens fixed modal with title and safe summary', () => {
  const h = makeHarness();
  const handled = h.controller.handleResponse(confirmationResponse(), h.origin);

  assert.equal(handled, true);
  assert.equal(h.modal.open, true);
  assert.equal(h.modal.title.textContent, '申请归还资产');
  assert.equal(
    JSON.stringify(h.modal.summary.map((row) => [row.label.textContent, row.value.textContent])),
    JSON.stringify([['资产编号', 'IT-0001'], ['存放位置', 'Shanghai HQ']]),
  );
});

test('normal: confirm posts proposal route with CSRF and authenticated chat session', async () => {
  const h = makeHarness();
  h.controller.handleResponse(confirmationResponse(), h.origin);

  await h.controller.confirm();

  assert.equal(h.calls.length, 1);
  assert.equal(h.calls[0].url, '/api/chat/actions/proposal%2Freturn-1/confirm');
  assert.equal(h.calls[0].options.method, 'POST');
  assert.equal(h.calls[0].options.headers['X-CSRF-Token'], 'csrf-token-1');
  assert.equal(h.calls[0].options.headers['X-Chat-Session-ID'], '42001');
  assert.equal(Object.hasOwn(h.calls[0].options, 'body'), false);
});

test('normal: cancel posts cancel route and closes modal', async () => {
  const h = makeHarness({
    fetchImpl: async () => jsonResponse(200, { code: 0, data: { status: 'cancelled' } }),
  });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  await h.controller.cancel();

  assert.equal(h.calls[0].url, '/api/chat/actions/proposal%2Freturn-1/cancel');
  assert.equal(h.modal.open, false);
  assert.equal(h.origin.focusCount, 1);
});

test('error final review: cancel closes locally when the network request fails', async () => {
  const h = makeHarness({ fetchImpl: async () => { throw new Error('private network diagnostic'); } });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  const cancelled = await h.controller.cancel();

  assert.equal(cancelled, true);
  assert.equal(h.modal.open, false);
  assert.equal(h.origin.focusCount, 1);
  assert.equal(h.modal.error.textContent, '');
});

test('error final review: cancel closes locally when the server rejects invalidation', async () => {
  const h = makeHarness({
    fetchImpl: async () => jsonResponse(503, { code: 503, message: 'private cancellation failure' }),
  });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  const cancelled = await h.controller.cancel();

  assert.equal(cancelled, true);
  assert.equal(h.modal.open, false);
  assert.equal(h.origin.focusCount, 1);
  assert.equal(h.results.length, 0);
});

test('boundary final review: a slow cancellation never blocks the next confirmation', async () => {
  const cancellation = deferred();
  const h = makeHarness({
    fetchImpl: async (url) => {
      if (url.endsWith('/cancel')) return cancellation.promise;
      return jsonResponse(200, actionResultResponse({ result_reference: 'ASSET-0002' }));
    },
  });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  const cancelling = h.controller.cancel();
  h.controller.handleResponse(confirmationResponse({ proposal_id: 'proposal/assign-2' }), h.origin);
  const confirmed = await h.controller.confirm();

  assert.equal(confirmed, true);
  assert.equal(h.calls.filter((call) => call.url.endsWith('/cancel')).length, 1);
  assert.equal(h.calls.filter((call) => call.url.endsWith('/confirm')).length, 1);
  cancellation.resolve(jsonResponse(200, { code: 0, data: { status: 'cancelled' } }));
  await cancelling;
});

test('boundary: long asset user and location values wrap without resizing controls', () => {
  const long = 'long-unbroken-value-'.repeat(80);
  const h = makeHarness();
  const dimensions = [h.modal.cancel.width, h.modal.cancel.height, h.modal.confirm.width, h.modal.confirm.height];

  h.controller.handleResponse(confirmationResponse({
    summary: { asset_no: long, user: long, location: long },
  }), h.origin);

  assert.equal(h.modal.summary.length, 2);
  assert.equal(h.modal.summary.every((row) => row.value.textContent.length <= 161), true);
  assert.equal(h.modal.summary.every((row) => row.value.textContent.endsWith('…')), true);
  assert.equal(h.modal.summary.every((row) => row.wraps), true);
  assert.deepEqual(
    [h.modal.cancel.width, h.modal.cancel.height, h.modal.confirm.width, h.modal.confirm.height],
    dimensions,
  );
});

test('boundary: second confirm click while pending issues no second request', async () => {
  const pending = deferred();
  const h = makeHarness({ fetchImpl: () => pending.promise });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  const first = h.controller.confirm();
  const second = h.controller.confirm();
  assert.equal(h.calls.length, 1);
  assert.equal(h.modal.confirm.disabled, true);

  pending.resolve(jsonResponse(200, actionResultResponse()));
  await Promise.all([first, second]);
  assert.equal(h.calls.length, 1);
});

test('boundary: successful confirmation replaces message with action result', async () => {
  const result = actionResultResponse({ result_reference: 'WF-REPLACED' });
  const h = makeHarness({ fetchImpl: async () => jsonResponse(200, result) });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  await h.controller.confirm();

  assert.equal(h.modal.open, false);
  assert.equal(h.results.length, 1);
  assert.equal(h.results[0].type, 'action_result');
  assert.equal(h.results[0].action_result.result_reference, 'WF-REPLACED');
});

test('boundary: 409 closes stale confirmation and prompts refresh', async () => {
  const h = makeHarness({
    fetchImpl: async () => jsonResponse(409, { code: 409, message: 'stored conflict details' }),
  });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  await h.controller.confirm();

  assert.equal(h.modal.open, false);
  assert.equal(h.results[0].error.message, '操作内容已发生变化，请刷新后重新核对。');
  assert.doesNotMatch(h.results[0].error.message, /stored conflict details/);
});

test('error: 403 renders permission change without retrying', async () => {
  const h = makeHarness({
    fetchImpl: async () => jsonResponse(403, { code: 403, message: 'internal permission details' }),
  });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  await h.controller.confirm();

  assert.equal(h.calls.length, 1);
  assert.equal(h.modal.error.textContent, '权限或系统开关已发生变化，请刷新后重新发起操作。');
  assert.equal(h.modal.confirm.disabled, false);
  assert.equal(h.results.length, 0);
});

test('error: 410 renders expired or cancelled state', async () => {
  const h = makeHarness({
    fetchImpl: async () => jsonResponse(410, { code: 410, message: 'raw expiry details' }),
  });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  await h.controller.confirm();

  assert.equal(h.modal.open, false);
  assert.equal(h.results[0].error.message, '本次确认已过期或已取消，请重新发起操作。');
  assert.doesNotMatch(h.results[0].error.message, /raw expiry details/);
});

test('error: network failure restores controls and never claims success', async () => {
  const h = makeHarness({ fetchImpl: async () => { throw new Error('socket secret'); } });
  h.controller.handleResponse(confirmationResponse(), h.origin);

  await h.controller.confirm();

  assert.equal(h.modal.open, true);
  assert.equal(h.modal.confirm.disabled, false);
  assert.equal(h.modal.cancel.disabled, false);
  assert.equal(h.modal.error.textContent, '网络连接异常，操作未能完成，请稍后重试。');
  assert.equal(h.results.length, 0);
});

test('error: server script markup is assigned as text and never executes', () => {
  const script = '<script>globalThis.serverMarkupExecuted = true</script>';
  const h = makeHarness();

  h.controller.handleResponse(confirmationResponse({
    title: script,
    summary: { asset_no: script },
  }), h.origin);

  assert.equal(h.modal.title.textContent, '申请归还资产');
  assert.equal(h.modal.summary[0].value.textContent, script);
  assert.notEqual(context.serverMarkupExecuted, true);
});

test('error: unknown response type falls back to safe generic error', () => {
  const h = makeHarness();

  const handled = h.controller.handleResponse({
    type: 'model_invented_type',
    error: { message: '<script>secret server output</script>' },
  }, h.origin);

  assert.equal(handled, false);
  assert.equal(h.results.length, 1);
  assert.equal(h.results[0].type, 'error');
  assert.equal(h.results[0].error.message, '无法安全显示此响应，请重试。');
  assert.doesNotMatch(h.results[0].error.message, /secret server output/);
});
