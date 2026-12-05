import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const source = readFileSync(new URL('../web/static/js/admin-knowledge-base.js', import.meta.url), 'utf8');

class FakeClassList {
  constructor() { this.values = new Set(); }
  add(...values) { values.forEach((value) => this.values.add(value)); }
  remove(...values) { values.forEach((value) => this.values.delete(value)); }
  contains(value) { return this.values.has(value); }
  toggle(value, force) {
    const next = force === undefined ? !this.values.has(value) : Boolean(force);
    if (next) this.values.add(value); else this.values.delete(value);
    return next;
  }
}

class FakeElement {
  constructor(tagName, ownerDocument) {
    this.tagName = tagName.toUpperCase();
    this.ownerDocument = ownerDocument;
    this.children = [];
    this.dataset = {};
    this.attributes = new Map();
    this.classList = new FakeClassList();
    this.listeners = new Map();
    this.textContent = '';
    this.className = '';
    this.id = '';
    this.value = '';
    this.checked = false;
    this.disabled = false;
    this.name = '';
    this.type = '';
  }
  set innerHTML(_) { throw new Error('unsafe innerHTML write'); }
  get innerHTML() { return ''; }
  append(...nodes) { nodes.forEach((node) => this.children.push(node)); }
  appendChild(node) { this.children.push(node); return node; }
  replaceChildren(...nodes) { this.children = [...nodes]; this.textContent = ''; }
  setAttribute(name, value) { this.attributes.set(name, String(value)); }
  getAttribute(name) { return this.attributes.get(name) ?? null; }
  addEventListener(type, listener) {
    const listeners = this.listeners.get(type) || [];
    listeners.push(listener);
    this.listeners.set(type, listeners);
  }
  async dispatch(type) {
    for (const listener of this.listeners.get(type) || []) await listener({ target: this, preventDefault() {} });
  }
  querySelectorAll(selector) {
    const found = [];
    const visit = (node) => {
      for (const child of node.children) {
        if (selector === '[name]' && child.name) found.push(child);
        if (selector.startsWith('[name="') && child.name === selector.slice(7, -2)) found.push(child);
        visit(child);
      }
    };
    visit(this);
    return found;
  }
  get allText() { return [this.textContent, ...this.children.map((child) => child.allText)].join(' '); }
}

class FakeDocument {
  constructor() {
    this.body = new FakeElement('body', this);
    this.body.dataset.page = 'not-admin-knowledge-base';
    this.elements = new Map();
  }
  createElement(tagName) { return new FakeElement(tagName, this); }
  createTextNode(text) { const node = new FakeElement('#text', this); node.textContent = String(text); return node; }
  register(id, tagName = 'div') {
    const element = this.createElement(tagName);
    element.id = id;
    this.elements.set(id, element);
    return element;
  }
  getElementById(id) { return this.elements.get(id) || null; }
  querySelectorAll() { return []; }
}

class FakeFormData {
  constructor(form) {
    this.values = [];
    for (const element of form.querySelectorAll('[name]')) {
      if (element.type === 'checkbox' && !element.checked) continue;
      this.values.push([element.name, element.type === 'checkbox' ? 'on' : element.value]);
    }
  }
  entries() { return this.values[Symbol.iterator](); }
  forEach(callback) { this.values.forEach(([key, value]) => callback(value, key)); }
}

function loadGovernance() {
  const document = new FakeDocument();
  const sandbox = {
    document,
    console: { error() {}, warn() {}, log() {} },
    URLSearchParams,
    FormData: FakeFormData,
    setTimeout() { return 0; },
    clearTimeout() {},
  };
  sandbox.globalThis = sandbox;
  vm.runInNewContext(source, sandbox, { filename: 'admin-knowledge-base.js' });
  assert.equal(typeof sandbox.AdminAIToolGovernance, 'object', 'governance module must be exported');
  return { document, module: sandbox.AdminAIToolGovernance };
}

const response = (data) => ({ ok: true, status: 200, async json() { return { code: 0, data }; } });
const failureResponse = (message, status = 500) => ({ ok: false, status, async json() { return { code: status, message }; } });

function toolFixture() {
  return [{
    id: 41,
    logical_key: 'asset.my.list',
    title: 'My assets',
    ai_enabled: true,
    active_version: {
      id: 101, version: 2, implementation_key: 'asset.my.list', operation_type: 'read', risk_level: 'normal',
      required_permissions: ['asset.self.read'], input_schema: { type: 'object' }, parameter_policy: { allowed: ['limit'] },
      output_policy: { allow: ['asset_no'] }, confirmation_required: false, review_status: 'approved', reviewed_by: 7,
      reviewed_at: '2026-09-09T08:00:00Z',
    },
    pending_versions: [{
      id: 102, version: 3, implementation_key: 'asset.my.list', operation_type: 'read', risk_level: 'sensitive',
      required_permissions: ['asset.self.read'], input_schema: { type: 'object' }, parameter_policy: { allowed: [] },
      output_policy: { allow: ['asset_no'] }, confirmation_required: false, review_status: 'pending_review',
    }],
    legacy: { endpoint: '/legacy/assets', method: 'GET' },
  }];
}

function twoToolFixture() {
  const tools = toolFixture();
  const second = JSON.parse(JSON.stringify(tools[0]));
  second.id = '42';
  second.logical_key = 'asset.scoped.list';
  second.title = 'Scoped assets';
  second.active_version.id = '201';
  second.active_version.implementation_key = second.logical_key;
  second.pending_versions[0].id = '202';
  second.pending_versions[0].implementation_key = second.logical_key;
  tools[0].id = '41';
  tools[0].active_version.id = '101';
  tools[0].pending_versions[0].id = '102';
  tools.push(second);
  return tools;
}

function findButtons(root) {
  const buttons = [];
  const visit = (node) => {
    for (const child of node.children) {
      if (child.tagName === 'BUTTON') buttons.push(child);
      visit(child);
    }
  };
  visit(root);
  return buttons;
}

function mountDocument(document) {
  const elements = {
    list: document.register('aiToolGovernanceList'),
    status: document.register('aiToolStatusFilter', 'select'),
    auditList: document.register('aiToolAuditList'),
    versionForm: document.register('aiToolVersionForm', 'form'),
    statusMessage: document.register('aiToolGovernanceStatus', 'p'),
    auditStatus: document.register('aiToolAuditStatus', 'p'),
    readToggle: document.register('aiToolReadEnabled', 'input'),
    writeToggle: document.register('aiToolWriteEnabled', 'input'),
    auditForm: document.register('aiToolAuditFilters', 'form'),
    governanceButton: document.register('aiToolGovernanceViewButton', 'button'),
    auditButton: document.register('aiToolAuditViewButton', 'button'),
    governanceView: document.register('aiToolGovernanceView'),
    auditView: document.register('aiToolAuditView'),
  };
  elements.readToggle.type = 'checkbox';
  elements.writeToggle.type = 'checkbox';
  elements.auditView.classList.add('hidden');
  return elements;
}

async function mountFixture(options = {}) {
  const { document, module } = loadGovernance();
  const elements = mountDocument(document);
  const calls = [];
  const tools = options.tools || twoToolFixture();
  const fetch = options.fetch || (async (url, requestOptions = {}) => {
    calls.push({ url, options: requestOptions });
    if (url === '/admin/api/ai-tool-settings') return response({ read_enabled: true, write_enabled: false });
    if (url.startsWith('/admin/api/ai-tools')) return response(tools);
    if (url.startsWith('/admin/api/ai-tool-audits')) return response([]);
    return response({});
  });
  await module.mount(document, { fetch, confirm: options.confirm || (() => true) });
  return { document, module, elements, calls };
}

test('normal: renders approved active and pending versions with text statuses', () => {
  const { document, module } = loadGovernance();
  const container = document.createElement('div');
  module.renderTools(container, toolFixture(), { document });
  assert.match(container.allText, /v2/);
  assert.match(container.allText, /已批准/);
  assert.match(container.allText, /v3/);
  assert.match(container.allText, /待审核/);
});

test('normal: approve posts to the exact explicit command route', async () => {
  const { module } = loadGovernance();
  const calls = [];
  const fetch = async (url, options) => { calls.push({ url, options }); return response({}); };
  await module.approveVersion(9007199254740993n.toString(), { fetch });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, '/admin/api/ai-tool-versions/9007199254740993/approve');
  assert.equal(calls[0].options.method, 'POST');
});

test('error: reject refuses blank reason without sending a request', async () => {
  const { module } = loadGovernance();
  let calls = 0;
  const result = await module.rejectVersion('12', { fetch: async () => { calls += 1; }, prompt: () => '   ' });
  assert.equal(result, false);
  assert.equal(calls, 0);
});

test('normal: reject sends the supplied reason to the explicit route', async () => {
  const { module } = loadGovernance();
  const calls = [];
  await module.rejectVersion('12', {
    prompt: () => 'unsafe output',
    fetch: async (url, options) => { calls.push({ url, options }); return response({}); },
  });
  assert.equal(calls[0].url, '/admin/api/ai-tool-versions/12/reject');
  assert.deepEqual(JSON.parse(calls[0].options.body), { reason: 'unsafe output' });
});

test('boundary: enable and disable use separate commands and disable requires confirmation', async () => {
  const { module } = loadGovernance();
  const calls = [];
  const fetch = async (url, options) => { calls.push({ url, options }); return response({}); };
  const cancelled = await module.setToolEnabled('44', false, { fetch, confirm: () => false });
  assert.equal(cancelled, false);
  assert.equal(calls.length, 0);
  await module.setToolEnabled('44', false, { fetch, confirm: () => true });
  await module.setToolEnabled('44', true, { fetch, confirm: () => true });
  assert.deepEqual(calls.map((call) => call.url), ['/admin/api/ai-tools/44/disable', '/admin/api/ai-tools/44/enable']);
});

test('boundary: write toggle reflects server value and persists both switches', async () => {
  const { document, module } = loadGovernance();
  const readToggle = document.createElement('input');
  const writeToggle = document.createElement('input');
  const calls = [];
  const fetch = async (url, options = {}) => {
    calls.push({ url, options });
    if (!options.method) return response({ read_enabled: false, write_enabled: true });
    return response({ read_enabled: false, write_enabled: false });
  };
  await module.bindSettings({ readToggle, writeToggle }, { fetch });
  assert.equal(readToggle.checked, false);
  assert.equal(writeToggle.checked, true);
  writeToggle.checked = false;
  await writeToggle.dispatch('change');
  assert.equal(calls[1].url, '/admin/api/ai-tool-settings');
  assert.deepEqual(JSON.parse(calls[1].options.body), { read_enabled: false, write_enabled: false });
});

test('error: governed version form exposes no endpoint, method, header, URL, or SQL field', () => {
  const { document, module } = loadGovernance();
  const container = document.createElement('form');
  module.renderVersionForm(container, toolFixture()[0], { document });
  const names = container.querySelectorAll('[name]').map((element) => element.name);
  for (const forbidden of ['endpoint', 'url', 'method', 'headers', 'sql']) {
    assert.equal(names.includes(forbidden), false, `unexpected executable field ${forbidden}`);
  }
  assert.equal(names.includes('implementation_key'), true);
});

test('boundary: audit filters are encoded without string concatenation ambiguity', async () => {
  const { module } = loadGovernance();
  let requested = '';
  await module.loadAudits({ user_id: '7', tool: 'asset.my.list & x', action: 'read', resource: 'A/1', result: 'succeeded', from: '2026-09-09T00:00:00Z', to: '2026-09-10T00:00:00Z' }, {
    fetch: async (url) => { requested = url; return response([]); },
  });
  const parsed = new URL(requested, 'https://example.test');
  assert.equal(parsed.pathname, '/admin/api/ai-tool-audits');
  assert.equal(parsed.searchParams.get('tool'), 'asset.my.list & x');
  assert.equal(parsed.searchParams.get('resource'), 'A/1');
  assert.equal([...parsed.searchParams].length, 7);
});

test('error: all server strings render as text without HTML execution', () => {
  const { document, module } = loadGovernance();
  const container = document.createElement('div');
  const tools = toolFixture();
  tools[0].title = '<img src=x onerror=globalThis.attacked=true>';
  tools[0].pending_versions[0].implementation_key = '<script>globalThis.attacked=true</script>';
  assert.doesNotThrow(() => module.renderTools(container, tools, { document }));
  assert.match(container.allText, /<img src=x/);
  assert.equal(globalThis.attacked, undefined);
});

test('boundary: icon commands use aria labels without visible text overflow', () => {
  const { document, module } = loadGovernance();
  const container = document.createElement('div');
  module.renderTools(container, toolFixture(), { document });
  const buttons = [];
  const visit = (node) => {
    for (const child of node.children) {
      if (child.tagName === 'BUTTON') buttons.push(child);
      visit(child);
    }
  };
  visit(container);
  const approve = buttons.find((button) => button.getAttribute('aria-label') === '批准版本');
  assert.ok(approve);
  assert.doesNotMatch(approve.allText, /批准版本/);
});

test('normal: icon commands remain visibly identifiable without an optional icon runtime', () => {
  const { document, module } = loadGovernance();
  const container = document.createElement('div');
  module.renderTools(container, toolFixture(), { document });
  const buttons = [];
  const visit = (node) => {
    for (const child of node.children) {
      if (child.tagName === 'BUTTON') buttons.push(child);
      visit(child);
    }
  };
  visit(container);
  for (const label of ['批准版本', '拒绝版本', '停用工具']) {
    const button = buttons.find((candidate) => candidate.getAttribute('aria-label') === label);
    assert.ok(button, `missing ${label} command`);
    assert.notEqual(button.allText.trim(), '', `${label} must have a visible icon`);
  }
});

test('boundary: long logical tool content can shrink within a mobile viewport', () => {
  const { document, module } = loadGovernance();
  const container = document.createElement('div');
  const tools = toolFixture();
  tools[0].title = 'an-extremely-long-logical-tool-name-that-must-not-force-horizontal-scrolling';
  module.renderTools(container, tools, { document });
  const identity = container.children[0].children[0].children[0];
  assert.match(identity.className, /(?:^|\s)min-w-0(?:\s|$)/);
});

test('normal fix1: explicit candidate command selects the requested logical tool', async () => {
  const { elements } = await mountFixture();
  const select = findButtons(elements.list).find((button) => button.getAttribute('aria-label') === '新建 asset.scoped.list 候选版本');
  assert.ok(select, 'second logical tool needs an explicit candidate command');
  await select.dispatch('click');
  assert.equal(elements.versionForm.dataset.toolId, '42');
  assert.equal(elements.versionForm.querySelectorAll('[name="implementation_key"]')[0].value, 'asset.scoped.list');
});

test('normal fix1: audit is a separate lazy-loaded subview', async () => {
  const { elements, calls } = await mountFixture();
  assert.equal(calls.filter((call) => call.url.startsWith('/admin/api/ai-tool-audits')).length, 0);
  assert.equal(elements.governanceView.classList.contains('hidden'), false);
  assert.equal(elements.auditView.classList.contains('hidden'), true);
  await elements.auditButton.dispatch('click');
  assert.equal(elements.governanceView.classList.contains('hidden'), true);
  assert.equal(elements.auditView.classList.contains('hidden'), false);
  assert.equal(calls.filter((call) => call.url.startsWith('/admin/api/ai-tool-audits')).length, 1);
});

test('boundary fix1: disabling global read requires confirmation and cancel restores it', async () => {
  const { document, module } = loadGovernance();
  const readToggle = document.createElement('input');
  const writeToggle = document.createElement('input');
  const calls = [];
  const confirmations = [];
  await module.bindSettings({ readToggle, writeToggle }, {
    fetch: async (url, options = {}) => { calls.push({ url, options }); return response({ read_enabled: true, write_enabled: false }); },
    confirm: (message) => { confirmations.push(message); return false; },
  });
  readToggle.checked = false;
  await readToggle.dispatch('change');
  assert.equal(confirmations.length, 1);
  assert.match(confirmations[0], /全局读取/);
  assert.equal(readToggle.checked, true);
  assert.equal(calls.filter((call) => call.options.method === 'PUT').length, 0);
});

test('boundary fix1: cancelling global write enablement restores the full server snapshot', async () => {
  const { document, module } = loadGovernance();
  const readToggle = document.createElement('input');
  const writeToggle = document.createElement('input');
  await module.bindSettings({ readToggle, writeToggle }, {
    fetch: async () => response({ read_enabled: true, write_enabled: false }),
    confirm: () => false,
  });
  readToggle.checked = false;
  writeToggle.checked = true;
  await writeToggle.dispatch('change');
  assert.equal(readToggle.checked, true);
  assert.equal(writeToggle.checked, false);
});

test('boundary fix1: concurrent setting changes are serialized in user order', async () => {
  const { document, module } = loadGovernance();
  const readToggle = document.createElement('input');
  const writeToggle = document.createElement('input');
  const putBodies = [];
  const releases = [];
  const fetch = async (url, options = {}) => {
    if (!options.method) return response({ read_enabled: true, write_enabled: false });
    putBodies.push(JSON.parse(options.body));
    return new Promise((resolve) => releases.push(resolve));
  };
  await module.bindSettings({ readToggle, writeToggle }, { fetch, confirm: () => true });
  readToggle.checked = false;
  const first = readToggle.dispatch('change');
  readToggle.checked = true;
  writeToggle.checked = true;
  const second = writeToggle.dispatch('change');
  assert.equal(putBodies.length, 1, 'second write started before the first completed');
  releases[0](response({ read_enabled: false, write_enabled: false }));
  for (let index = 0; index < 10 && putBodies.length < 2; index += 1) await Promise.resolve();
  assert.equal(putBodies.length, 2);
  releases[1](response({ read_enabled: true, write_enabled: true }));
  await Promise.all([first, second]);
  assert.deepEqual(putBodies, [
    { read_enabled: false, write_enabled: false },
    { read_enabled: true, write_enabled: true },
  ]);
});

test('boundary fix1: selected candidate tool survives a status-filter reload', async () => {
  const { elements } = await mountFixture();
  const select = findButtons(elements.list).find((button) => button.getAttribute('aria-label') === '新建 asset.scoped.list 候选版本');
  assert.ok(select);
  await select.dispatch('click');
  elements.status.value = 'approved';
  await elements.status.dispatch('change');
  assert.equal(elements.versionForm.dataset.toolId, '42');
});

test('error final review: rejected settings persistence restores toggles without exposing server text', async () => {
  const { document, module } = loadGovernance();
  const readToggle = document.createElement('input');
  const writeToggle = document.createElement('input');
  const messages = [];
  let requestCount = 0;
  await module.bindSettings({ readToggle, writeToggle }, {
    fetch: async (_url, options = {}) => {
      if (!options.method) return response({ read_enabled: true, write_enabled: false });
      requestCount += 1;
      return failureResponse('settings rejected');
    },
    confirm: () => true,
    announce: (message) => messages.push(message),
  });
  readToggle.checked = false;
  await assert.doesNotReject(() => readToggle.dispatch('change'));
  assert.equal(requestCount, 1);
  assert.equal(readToggle.checked, true);
  assert.equal(writeToggle.checked, false);
  assert.equal(messages.at(-1), '请求失败，请稍后重试。');
  assert.doesNotMatch(messages.join(' '), /settings rejected/);
});

test('error final review: network failure restores toggles without exposing diagnostics', async () => {
  const { document, module } = loadGovernance();
  const readToggle = document.createElement('input');
  const writeToggle = document.createElement('input');
  const messages = [];
  await module.bindSettings({ readToggle, writeToggle }, {
    fetch: async (_url, options = {}) => {
      if (!options.method) return response({ read_enabled: true, write_enabled: false });
      throw new Error('network unavailable');
    },
    confirm: () => true,
    announce: (message) => messages.push(message),
  });
  writeToggle.checked = true;
  await assert.doesNotReject(() => writeToggle.dispatch('change'));
  assert.equal(readToggle.checked, true);
  assert.equal(writeToggle.checked, false);
  assert.equal(messages.at(-1), '请求失败，请稍后重试。');
  assert.doesNotMatch(messages.join(' '), /network unavailable/);
});

test('error final review: tool loading failure uses fixed Chinese and keeps controls mounted', async () => {
  const { document, module } = loadGovernance();
  const elements = mountDocument(document);
  const fetch = async (url) => {
    if (url === '/admin/api/ai-tool-settings') return response({ read_enabled: true, write_enabled: false });
    if (url.startsWith('/admin/api/ai-tools')) return failureResponse('tool list unavailable');
    return response([]);
  };
  await assert.doesNotReject(() => module.mount(document, { fetch, confirm: () => true }));
  assert.equal(elements.statusMessage.textContent, '请求失败，请稍后重试。');
  assert.doesNotMatch(elements.statusMessage.textContent, /tool list unavailable/);
  assert.equal(elements.readToggle.checked, true);
});

test('error final review: audit loading failure stays local and hides server diagnostics', async () => {
  const { document, module } = loadGovernance();
  const elements = mountDocument(document);
  const fetch = async (url) => {
    if (url === '/admin/api/ai-tool-settings') return response({ read_enabled: true, write_enabled: false });
    if (url.startsWith('/admin/api/ai-tools')) return response(twoToolFixture());
    if (url.startsWith('/admin/api/ai-tool-audits')) return failureResponse('audit unavailable');
    return response({});
  };
  await module.mount(document, { fetch, confirm: () => true });
  await assert.doesNotReject(() => elements.auditButton.dispatch('click'));
  assert.equal(elements.auditStatus.textContent, '请求失败，请稍后重试。');
  assert.doesNotMatch(elements.auditStatus.textContent, /audit unavailable/);
  assert.equal(elements.auditView.classList.contains('hidden'), false);
  assert.ok(elements.list.children.length > 0, 'governance view was lost after audit failure');
});

test('error final review: version commands never reject with raw backend validation text', async () => {
  const { module } = loadGovernance();
  await assert.rejects(
    () => module.approveVersion('12', {
      fetch: async () => failureResponse('implementation_key is not registered for operation_type', 422),
    }),
    (error) => error.message === '请求失败，请稍后重试。'
      && !error.message.includes('implementation_key'),
  );
});

test('error final review: malformed candidate JSON uses natural Chinese instead of parser diagnostics', async () => {
  const { elements } = await mountFixture();
  elements.versionForm.querySelectorAll('[name="required_permissions"]')[0].value = '{';

  await elements.versionForm.dispatch('submit');

  assert.equal(elements.statusMessage.textContent, '候选版本提交失败，请检查填写内容。');
  assert.doesNotMatch(elements.statusMessage.textContent, /JSON|position|property|syntax/i);
});
