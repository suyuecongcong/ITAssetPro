import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import test from 'node:test';
import vm from 'node:vm';

const actionScript = readFileSync(new URL('../web/static/js/chat-action-confirmation.js', import.meta.url), 'utf8');
const popupScript = readFileSync(new URL('../web/static/js/chat-popup.js', import.meta.url), 'utf8');
const popupTemplate = readFileSync(new URL('../web/templates/partials/_chat_popup.html', import.meta.url), 'utf8');
const compiledCSS = readFileSync(new URL('../web/static/css/tailwind.css', import.meta.url), 'utf8');

class FakeClassList {
  constructor(element) {
    this.element = element;
    this.tokens = new Set();
  }

  set(value) {
    this.tokens = new Set(String(value || '').split(/\s+/).filter(Boolean));
  }

  add(...tokens) {
    tokens.forEach((token) => this.tokens.add(token));
  }

  remove(...tokens) {
    tokens.forEach((token) => this.tokens.delete(token));
  }

  contains(token) {
    return this.tokens.has(token);
  }

  toggle(token, force) {
    const enabled = force === undefined ? !this.contains(token) : Boolean(force);
    if (enabled) this.add(token);
    else this.remove(token);
    return enabled;
  }

  toString() {
    return [...this.tokens].join(' ');
  }
}

class FakeEvent {
  constructor(type, init = {}) {
    Object.assign(this, init);
    this.type = type;
    this.bubbles = init.bubbles !== false;
    this.defaultPrevented = false;
    this.propagationStopped = false;
    this.target = init.target || null;
    this.currentTarget = null;
    this.path = [];
  }

  preventDefault() {
    this.defaultPrevented = true;
  }

  stopPropagation() {
    this.propagationStopped = true;
  }

  composedPath() {
    return this.path;
  }
}

const matchesSelector = (element, selector) => {
  if (selector === '[data-chat-action-icon]') return element.dataset.chatActionIcon !== undefined;
  if (selector === '[data-step]') return element.dataset.step !== undefined;
  if (selector === '[data-session-open]') return element.dataset.sessionOpen !== undefined;
  if (selector === '[data-modal-overlay]') return element.attributes.has('data-modal-overlay');
  if (selector.startsWith('.')) return element.classList.contains(selector.slice(1));
  if (selector === 'button') return element.tagName === 'BUTTON';
  return false;
};

class FakeElement {
  constructor(document, tagName = 'div', id = '') {
    this.ownerDocument = document;
    this.tagName = tagName.toUpperCase();
    this.id = id;
    this.parentNode = null;
    this.children = [];
    this.dataset = {};
    this.style = {};
    this.attributes = new Map();
    this.listeners = new Map();
    this.classList = new FakeClassList(this);
    this._textContent = '';
    this._innerHTML = '';
    this.disabled = false;
    this.value = '';
    this.tabIndex = 0;
    this.scrollTop = 0;
    this.scrollHeight = 100;
    this.offsetWidth = 448;
    this.offsetHeight = 580;
  }

  get className() {
    return this.classList.toString();
  }

  set className(value) {
    this.classList.set(value);
  }

  get textContent() {
    return this._textContent + this.children.map((child) => child.textContent).join('');
  }

  set textContent(value) {
    this._textContent = String(value ?? '');
    this._innerHTML = '';
    this.children = [];
  }

  get innerHTML() {
    return this._innerHTML;
  }

  set innerHTML(value) {
    this._innerHTML = String(value ?? '');
    this._textContent = '';
    this.children = [];
  }

  appendChild(child) {
    child.parentNode = this;
    this.children.push(child);
    return child;
  }

  append(...children) {
    children.forEach((child) => this.appendChild(child));
  }

  replaceChildren(...children) {
    this.children.forEach((child) => { child.parentNode = null; });
    this.children = [];
    this._textContent = '';
    this._innerHTML = '';
    this.append(...children);
  }

  contains(candidate) {
    if (!candidate) return false;
    if (candidate === this) return true;
    return this.children.some((child) => child.contains(candidate));
  }

  closest(selector) {
    let current = this;
    while (current) {
      if (matchesSelector(current, selector)) return current;
      current = current.parentNode;
    }
    return null;
  }

  querySelector(selector) {
    return this.querySelectorAll(selector)[0] || null;
  }

  querySelectorAll(selector) {
    const matches = [];
    const visit = (node) => {
      node.children.forEach((child) => {
        if (matchesSelector(child, selector)) matches.push(child);
        visit(child);
      });
    };
    visit(this);
    return matches;
  }

  setAttribute(name, value = '') {
    this.attributes.set(name, String(value));
    if (name === 'tabindex') this.tabIndex = Number(value);
  }

  getAttribute(name) {
    return this.attributes.get(name) ?? null;
  }

  removeAttribute(name) {
    this.attributes.delete(name);
  }

  addEventListener(type, listener) {
    const listeners = this.listeners.get(type) || [];
    listeners.push(listener);
    this.listeners.set(type, listeners);
  }

  dispatchEvent(event) {
    if (!(event instanceof FakeEvent)) throw new TypeError('FakeEvent required');
    if (!event.target) event.target = this;
    if (!event.path.length) {
      let current = event.target;
      while (current) {
        event.path.push(current);
        current = current.parentNode;
      }
    }
    for (const current of event.path) {
      event.currentTarget = current;
      const listeners = current.listeners.get(event.type) || [];
      listeners.forEach((listener) => listener.call(current, event));
      const handler = current[`on${event.type}`];
      if (typeof handler === 'function') handler.call(current, event);
      if (event.propagationStopped || !event.bubbles) break;
    }
    return !event.defaultPrevented;
  }

  focus() {
    this.ownerDocument.activeElement = this;
    this.dispatchEvent(new FakeEvent('focusin', { target: this }));
  }

  getBoundingClientRect() {
    return { left: 0, top: 0, width: this.offsetWidth, height: this.offsetHeight };
  }
}

class FakeDocument extends FakeElement {
  constructor() {
    super(null, '#document');
    this.ownerDocument = this;
    this.activeElement = null;
    this.cookie = '';
    this.elements = new Map();
    this.body = this.createElement('body');
    this.body.dataset.page = 'assets';
    this.appendChild(this.body);
  }

  createElement(tagName) {
    return new FakeElement(this, tagName);
  }

  register(id, tagName = 'div', parent = this.body) {
    const element = new FakeElement(this, tagName, id);
    this.elements.set(id, element);
    parent.appendChild(element);
    return element;
  }

  getElementById(id) {
    return this.elements.get(id) || null;
  }

  querySelector(selector) {
    if (selector === 'meta[name="csrf-token"]') return null;
    return super.querySelector(selector);
  }
}

const createTemplateDOM = () => {
  const document = new FakeDocument();
  const container = document.register('chatPopupContainer');
  container.className = 'hidden';
  const toggle = document.register('chatToggleBtn', 'button', container);
  const popup = document.register('chatPopup', 'div', container);
  popup.className = 'hidden';

  const popupIDs = [
    ['chatPopupHeader', 'div'], ['chatPopupCloseBtn', 'button'], ['chatPopupMinimizeBtn', 'button'],
    ['chatPopupClearBtn', 'button'], ['chatPopupThread', 'div'], ['chatPopupQuestion', 'textarea'],
    ['chatPopupSendBtn', 'button'], ['chatPopupStatus', 'div'], ['chatPopupSuggestions', 'div'],
    ['chatPopupSuggestionsWrapper', 'div'], ['chatHistorySidebar', 'div'], ['chatHistoryToggleBtn', 'button'],
    ['chatHistoryList', 'div'], ['chatNewSessionBtn', 'button'], ['chatHistoryCloseBtn', 'button'], ['chatFlowSteps', 'div'],
    ['chatFlowHint', 'div'], ['chatFlowDetail', 'div'], ['chatFlowToggle', 'button'],
    ['chatFlowArrow', 'div'], ['chatFlowBody', 'div'], ['chatFlowIndicator', 'div'],
    ['chatCharCount', 'div'], ['chatStatusIndicator', 'div'],
  ];
  popupIDs.forEach(([id, tag]) => {
    const historyParentIDs = new Set(['chatHistoryList', 'chatNewSessionBtn', 'chatHistoryCloseBtn']);
    const parent = historyParentIDs.has(id) ? document.getElementById('chatHistorySidebar') : popup;
    document.register(id, tag, parent);
  });
  document.getElementById('chatHistorySidebar').className = 'hidden';
  document.getElementById('chatPopupSuggestions').className = 'hidden';
  document.getElementById('chatFlowDetail').className = 'hidden';
  document.getElementById('chatFlowBody').className = 'hidden';

  const actionModal = document.register('chatActionModal');
  actionModal.className = 'fixed hidden';
  const actionContent = document.register('chatActionModalContent', 'section', actionModal);
  const actionIDs = [
    ['chatActionModalTitle', 'h2'], ['chatActionModalSummary', 'dl'], ['chatActionModalExpiry', 'p'],
    ['chatActionModalError', 'div'], ['chatActionCancel', 'button'], ['chatActionConfirm', 'button'],
    ['chatActionBusyIcon', 'svg'], ['chatActionConfirmLabel', 'span'],
  ];
  actionIDs.forEach(([id, tag]) => document.register(id, tag, actionContent));
  document.getElementById('chatActionModalError').className = 'hidden';
  document.getElementById('chatActionBusyIcon').className = 'hidden';
  ['default', 'return', 'assign', 'workflow'].forEach((name) => {
    const icon = document.createElement('svg');
    icon.dataset.chatActionIcon = name;
    if (name !== 'default') icon.className = 'hidden';
    actionContent.appendChild(icon);
  });

  const deleteModal = document.register('chatDeleteModal');
  deleteModal.className = 'hidden';
  const deleteOverlay = document.createElement('div');
  deleteOverlay.setAttribute('data-modal-overlay', '');
  deleteModal.appendChild(deleteOverlay);
  const deleteContent = document.register('chatDeleteModalContent', 'div', deleteModal);
  document.register('chatDeleteConfirm', 'button', deleteContent);
  document.register('chatDeleteCancel', 'button', deleteContent);

  return { document, container, toggle, popup, actionModal, actionContent };
};

const sseResponse = (frames) => {
  const bytes = new TextEncoder().encode(frames.map((frame) => `data: ${typeof frame === 'string' ? frame : JSON.stringify(frame)}\n\n`).join(''));
  let read = false;
  return {
    ok: true,
    status: 200,
    body: {
      getReader() {
        return {
          async read() {
            if (read) return { done: true, value: undefined };
            read = true;
            return { done: false, value: bytes };
          },
        };
      },
    },
  };
};

const rawSSEResponse = (status, chunks) => {
  const queue = (Array.isArray(chunks) ? chunks : [chunks]).map((chunk) => new TextEncoder().encode(String(chunk)));
  return {
    ok: status >= 200 && status < 300,
    status,
    headers: {
      get(name) {
        return String(name).toLowerCase() === 'content-type' ? 'text/event-stream; charset=utf-8' : null;
      },
    },
    body: {
      getReader() {
        return {
          async read() {
            if (!queue.length) return { done: true, value: undefined };
            return { done: false, value: queue.shift() };
          },
        };
      },
    },
  };
};

const confirmation = (overrides = {}) => ({
  type: 'action_confirmation',
  session_id: 'session-42001',
  confirmation: {
    proposal_id: 'proposal-001',
    action: 'asset.assign',
    title: 'Assign asset?',
    summary: { asset: 'LT-001', user: 'Ada' },
    expires_at: '2026-09-14T10:00:00Z',
  },
  ...overrides,
});

const createHarness = ({
  innerWidth = 1280,
  sessions = null,
  histories = {},
  suggestions = null,
  deleteResponse = null,
} = {}) => {
  const dom = createTemplateDOM();
  const calls = [];
  const streamQueue = [];
  const actionQueue = [];
  const timers = [];
  let timerID = 0;

  const setTimeoutFake = (callback, delay = 0) => {
    const id = ++timerID;
    timers.push({ id, callback, delay, cancelled: false });
    return id;
  };
  const clearTimeoutFake = (id) => {
    const timer = timers.find((entry) => entry.id === id);
    if (timer) timer.cancelled = true;
  };
  const runTimersThrough = (maxDelay) => {
    timers.filter((timer) => !timer.cancelled && timer.delay <= maxDelay).forEach((timer) => {
      timer.cancelled = true;
      timer.callback();
    });
  };

  const fetch = async (url, options = {}) => {
    calls.push({ url, options });
    if (url === '/api/chat/suggestions') {
      if (suggestions) {
        return { ok: true, status: 200, async json() { return { data: suggestions }; } };
      }
      return { ok: false, status: 404, async json() { return {}; } };
    }
    if (url === '/api/chat/sessions?page=1&page_size=30' && Array.isArray(sessions)) {
      return { ok: true, status: 200, async json() { return { data: { list: sessions } }; } };
    }
    if (url.startsWith('/api/chat/history?')) {
      const sessionID = new URL(`http://test.local${url}`).searchParams.get('session_id');
      const messages = histories[sessionID];
      if (Array.isArray(messages)) {
        return { ok: true, status: 200, async json() { return { data: { list: messages } }; } };
      }
    }
    if (url === '/api/chat/stream') {
      const fixture = streamQueue.shift();
      if (fixture && fixture.rawSSE) return rawSSEResponse(fixture.status, fixture.chunks);
      return sseResponse(fixture || [{ type: 'answer', answer: 'default' }]);
    }
    if (url.includes('/api/chat/actions/')) {
      return actionQueue.shift() || {
        ok: true,
        status: 200,
        async json() { return { type: 'action_result', action_result: { result_reference: 'REF-001' } }; },
      };
    }
    if (url.startsWith('/api/chat/session/') && options.method === 'DELETE' && deleteResponse) {
      return {
        ok: deleteResponse.ok,
        status: deleteResponse.status,
        async json() { return deleteResponse.body; },
      };
    }
    return { ok: false, status: 404, async json() { return {}; } };
  };

  const context = vm.createContext({
    console,
    document: dom.document,
    fetch,
    TextDecoder,
    TextEncoder,
    setTimeout: setTimeoutFake,
    clearTimeout: clearTimeoutFake,
    confirm: () => true,
    innerWidth,
    innerHeight: 800,
  });
  context.window = context;
  context.globalThis = context;
  context._getCookie = () => 'csrf-test-token';
  vm.runInContext(actionScript, context, { filename: 'web/static/js/chat-action-confirmation.js' });
  vm.runInContext(popupScript, context, { filename: 'web/static/js/chat-popup.js' });

  const click = (element) => element.dispatchEvent(new FakeEvent('click', { target: element }));
  const keydown = (element, key, init = {}) => element.dispatchEvent(new FakeEvent('keydown', { target: element, key, ...init }));
  const settle = async () => {
    for (let index = 0; index < 12; index += 1) await Promise.resolve();
  };
  const open = () => click(dom.toggle);
  const send = async (frames) => {
    streamQueue.push(frames);
    const input = dom.document.getElementById('chatPopupQuestion');
    input.value = 'Please act';
    click(dom.document.getElementById('chatPopupSendBtn'));
    await settle();
  };
  const sendHTTPErrorSSE = async (status, chunks) => {
    streamQueue.push({ rawSSE: true, status, chunks });
    const input = dom.document.getElementById('chatPopupQuestion');
    input.value = '请查询业务数据';
    click(dom.document.getElementById('chatPopupSendBtn'));
    await settle();
  };
  const publicText = () => dom.document.body.textContent;
  const lastAssistantBubble = () => dom.document.getElementById('chatPopupThread').children.at(-1)?.children[0] || null;

  return {
    ...dom,
    calls,
    streamQueue,
    actionQueue,
    click,
    keydown,
    settle,
    runTimersThrough,
    open,
    send,
    sendHTTPErrorSSE,
    publicText,
    lastAssistantBubble,
  };
};

test('normal: excluding the fixed modal from outside-click keeps the confirmed result visible and returns focus', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([confirmation(), '[DONE]']);
  const origin = harness.lastAssistantBubble();

  harness.click(harness.document.getElementById('chatActionConfirm'));
  await harness.settle();

  assert.equal(harness.popup.classList.contains('hidden'), false);
  assert.equal(origin.textContent, '操作已完成，参考编号：REF-001');
  assert.equal(harness.document.activeElement, origin);
});

test('normal: stopping cancel click propagation preserves the open chat and posts only cancel', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([confirmation(), '[DONE]']);

  harness.click(harness.document.getElementById('chatActionCancel'));
  await harness.settle();

  assert.equal(harness.popup.classList.contains('hidden'), false);
  assert.equal(harness.actionModal.classList.contains('hidden'), true);
  assert.equal(harness.calls.filter((call) => call.url.endsWith('/cancel')).length, 1);
  assert.equal(harness.calls.filter((call) => call.url.endsWith('/confirm')).length, 0);
});

test('boundary: clicking an outside input closes chat without stealing its focus', () => {
  const harness = createHarness();
  const outsideInput = harness.document.register('outsideSearchInput', 'input');
  harness.open();

  outsideInput.focus();
  harness.click(outsideInput);

  assert.equal(harness.popup.classList.contains('hidden'), true);
  assert.equal(harness.document.activeElement?.id, outsideInput.id);
});

test('boundary: preserving the session after a modal confirm carries it into the next stream request', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([confirmation(), '[DONE]']);
  harness.click(harness.document.getElementById('chatActionConfirm'));
  await harness.settle();
  harness.runTimersThrough(300);

  await harness.send([{ type: 'answer', session_id: 'session-42001', answer: 'Still here' }, '[DONE]']);
  const streamCalls = harness.calls.filter((call) => call.url === '/api/chat/stream');
  assert.equal(JSON.parse(streamCalls[1].options.body).session_id, 'session-42001');
});

test('boundary: excluding all modal descendants from outside-click keeps the focus trap active', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([confirmation(), '[DONE]']);
  const cancel = harness.document.getElementById('chatActionCancel');
  const confirm = harness.document.getElementById('chatActionConfirm');

  harness.click(harness.document.getElementById('chatActionModalTitle'));
  confirm.focus();
  harness.keydown(confirm, 'Tab');
  assert.equal(harness.document.activeElement?.id, cancel.id);
  harness.keydown(cancel, 'Tab', { shiftKey: true });
  assert.equal(harness.document.activeElement, confirm);
  assert.equal(harness.popup.classList.contains('hidden'), false);
});

test('boundary: Escape uses the production cancel route, closes the modal, and preserves chat focus', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([confirmation(), '[DONE]']);
  const origin = harness.lastAssistantBubble();

  harness.keydown(harness.actionModal, 'Escape');
  await harness.settle();

  assert.equal(harness.calls.filter((call) => call.url.endsWith('/cancel')).length, 1);
  assert.equal(harness.actionModal.classList.contains('hidden'), true);
  assert.equal(harness.popup.classList.contains('hidden'), false);
  assert.equal(harness.document.activeElement, origin);
});

test('boundary: delta then typed final SSE renders the final answer without exposing attached prompts', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([
    { delta: 'draft ', prompt_system: 'SYSTEM-SECRET', prompt_user: 'USER-SECRET' },
    { type: 'answer', session_id: 'session-42001', answer: 'Safe final answer' },
    '[DONE]',
  ]);

  assert.equal(harness.lastAssistantBubble().textContent, 'Safe final answer');
  assert.doesNotMatch(harness.publicText(), /SYSTEM-SECRET|USER-SECRET/);
});

test('invalid: removing legacy diagnostic rendering suppresses tool, RAG, prompt, parameter, and intent secrets', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([
    {
      intent_hint: 'INTENT-SECRET',
      tools_tried: ['TOOL-TRIED-SECRET'],
      tool_used: 'TOOL-USED-SECRET',
      tool_result: 'TOOL-RESULT-SECRET',
      tool_params: { token: 'PARAM-SECRET' },
      rag_result: 'RAG-SECRET',
      prompt_system: 'PROMPT-SYSTEM-SECRET',
      prompt_user: 'PROMPT-USER-SECRET',
    },
    { type: 'clarification', clarification: { message: 'Please choose safely.', choices: [] } },
    '[DONE]',
  ]);

  assert.match(harness.lastAssistantBubble().textContent, /Please choose safely/);
  assert.doesNotMatch(harness.publicText(), /INTENT-SECRET|TOOL-TRIED-SECRET|TOOL-USED-SECRET|TOOL-RESULT-SECRET|PARAM-SECRET|RAG-SECRET|PROMPT-SYSTEM-SECRET|PROMPT-USER-SECRET/);
});

test('invalid: replacing a legacy raw error string uses fixed public copy and hides server detail', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([{ error: 'database password leaked in stack trace' }, '[DONE]']);

  assert.equal(harness.lastAssistantBubble().textContent, '请求失败，请稍后重试。');
  assert.doesNotMatch(harness.publicText(), /database password|stack trace/);
});

test('invalid: rejecting a diagnostic-only legacy stream produces fixed safe copy instead of an empty/raw bubble', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([{ tool_result: 'RAW-RESULT-SECRET', rag_result: 'RAW-RAG-SECRET' }, '[DONE]']);

  assert.equal(harness.lastAssistantBubble().textContent, '无法安全显示此响应，请重试。');
  assert.doesNotMatch(harness.publicText(), /RAW-RESULT-SECRET|RAW-RAG-SECRET/);
});

const rawTitleConfirmation = (action, title) => ({
  type: 'action_confirmation',
  session_id: 'session-42001',
  confirmation: {
    proposal_id: 'proposal-title-review',
    action,
    title,
    summary: { asset_no: 'IT-001' },
    expires_at: '2026-09-14T10:00:00Z',
  },
});

test('error review: asset confirmation origin bubble uses presenter title instead of malicious raw title', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([
    rawTitleConfirmation('asset.assign', '<img src=x onerror="globalThis.rawTitleExecuted=true">'),
    '[DONE]',
  ]);

  assert.equal(harness.lastAssistantBubble().textContent, '分配资产');
  assert.doesNotMatch(harness.publicText(), /onerror|rawTitleExecuted|<img/);
});

test('error review: workflow confirmation origin bubble uses localized action title instead of English server title', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([
    rawTitleConfirmation('workflow.reject', 'Reject workflow immediately'),
    '[DONE]',
  ]);

  assert.equal(harness.lastAssistantBubble().textContent, '驳回审批');
  assert.doesNotMatch(harness.publicText(), /Reject workflow immediately/);
});

test('error review: unknown action origin bubble uses fixed Chinese title instead of raw internal title', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([
    rawTitleConfirmation('internal.unknown_action', 'RAW_INTERNAL_CONFIRMATION_TITLE'),
    '[DONE]',
  ]);

  assert.equal(harness.lastAssistantBubble().textContent, '确认执行此操作');
  assert.doesNotMatch(harness.publicText(), /RAW_INTERNAL_CONFIRMATION_TITLE|unknown_action/);
});

test('normal product: every stable AI error code renders fixed Chinese business copy', async () => {
  const cases = [
    ['invalid_argument', '请求信息有误，请检查后重试。'],
    ['clarification_required', '请补充必要信息后再继续。'],
    ['unauthenticated', '登录状态已失效，请刷新页面后重新登录。'],
    ['forbidden', '当前账号无权执行此操作，或相关功能已关闭。'],
    ['not_found', '未找到相关数据，请核对后重试。'],
    ['conflict', '数据已发生变化，请刷新后重试。'],
    ['gone', '本次请求已失效，请重新发起。'],
    ['rate_limited', '请求过于频繁，请稍后再试。'],
    ['dependency_bad_gateway', '服务暂时不可用，请稍后重试。'],
    ['dependency_timeout', '服务响应超时，请稍后重试。'],
  ];

  for (const [code, expected] of cases) {
    const harness = createHarness();
    harness.open();
    await harness.send([{ type: 'error', error: { code, message: `RAW-${code}-internal.example` } }, '[DONE]']);
    assert.equal(harness.lastAssistantBubble().textContent, expected, code);
    assert.doesNotMatch(harness.publicText(), /RAW-|internal\.example/);
  }
});

test('normal product: answer sources render deduplicated natural business labels without implementation keys', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([{
    type: 'answer',
    answer: '这台设备配备 32G 内存。',
    sources: [
      { type: 'realtime', name: 'asset.my.detail' },
      { type: 'tool', name: 'asset.scoped.detail' },
      { type: 'knowledge', name: 'knowledge_base' },
      { type: 'knowledge_base', name: 'knowledge_base' },
    ],
  }, '[DONE]']);

  assert.equal(harness.lastAssistantBubble().textContent, '这台设备配备 32G 内存。数据来源：实时业务数据、知识库资料');
  assert.doesNotMatch(harness.publicText(), /realtime|knowledge_base|asset\.my\.detail|asset\.scoped\.detail|\btool\b|RAG|API/);
});

test('normal product: visible flow labels use business language instead of RAG or API terminology', () => {
  const harness = createHarness();

  assert.match(harness.document.getElementById('chatFlowSteps').textContent, /理解问题|查询业务信息|查找相关资料|整理答复/);
  assert.doesNotMatch(harness.document.getElementById('chatFlowSteps').textContent, /意图识别|业务数据查询|知识库检索|大模型|RAG|API/);
  assert.doesNotMatch(popupTemplate, />[^<]*(?:RAG|API)[^<]*</);
});

test('boundary product: whitespace-padded known source is localized while malformed and unknown sources stay hidden', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([{
    type: 'answer',
    answer: '查询完成。',
    sources: [null, {}, { type: ' realtime ', name: 'asset.my.detail' }, { type: 'private_index', name: 'secret-tool-key' }, 'knowledge_base'],
  }, '[DONE]']);

  assert.equal(harness.lastAssistantBubble().textContent, '查询完成。数据来源：实时业务数据');
  assert.doesNotMatch(harness.publicText(), /realtime|private_index|secret-tool-key|asset\.my\.detail|knowledge_base/);
});

test('boundary product: process disclosure button keeps aria-expanded synchronized for pointer and keyboard activation', () => {
  const harness = createHarness();
  const toggle = harness.document.getElementById('chatFlowToggle');
  const body = harness.document.getElementById('chatFlowBody');

  assert.equal(toggle.getAttribute('aria-expanded'), 'false');
  harness.click(toggle);
  assert.equal(toggle.getAttribute('aria-expanded'), 'true');
  assert.equal(body.classList.contains('hidden'), false);
  harness.keydown(toggle, 'Enter');
  harness.click(toggle);
  assert.equal(toggle.getAttribute('aria-expanded'), 'false');
  assert.equal(body.classList.contains('hidden'), true);
});

test('boundary product: 320px history opens as an overlay without forcing a 608px popup', () => {
  const harness = createHarness({ innerWidth: 320 });
  harness.open();
  const historyToggle = harness.document.getElementById('chatHistoryToggleBtn');
  harness.click(historyToggle);

  assert.equal(harness.popup.style.width || '', '');
  assert.equal(harness.document.getElementById('chatHistorySidebar').classList.contains('hidden'), false);
  assert.equal(historyToggle.getAttribute('aria-expanded'), 'true');
  harness.click(harness.document.getElementById('chatHistoryCloseBtn'));
  assert.equal(historyToggle.getAttribute('aria-expanded'), 'false');
  assert.equal(harness.document.activeElement, historyToggle);
});

test('boundary product: 390px history overlay leaves the popup width viewport-constrained', () => {
  const harness = createHarness({ innerWidth: 390 });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));

  assert.equal(harness.popup.style.width || '', '');
  assert.equal(harness.document.getElementById('chatHistorySidebar').classList.contains('hidden'), false);
});

test('error product: an unknown typed error never renders its raw English message or internal code', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([{
    type: 'error',
    error: { code: 'database_connection_failed', message: 'dial tcp private-db.internal:5432' },
  }, '[DONE]']);

  assert.equal(harness.lastAssistantBubble().textContent, '请求失败，请稍后重试。');
  assert.doesNotMatch(harness.publicText(), /database_connection_failed|dial tcp|private-db/);
});

test('error product: a typed error without a usable code never renders its raw message', async () => {
  const harness = createHarness();
  harness.open();
  await harness.send([{
    type: 'error',
    error: { code: '   ', message: 'Unauthorized by internal policy engine' },
  }, '[DONE]']);

  assert.equal(harness.lastAssistantBubble().textContent, '请求失败，请稍后重试。');
  assert.doesNotMatch(harness.publicText(), /Unauthorized|internal policy/);
});

test('error product: icon-only controls expose names, flow uses a real button, and decorative SVGs stay silent', () => {
  const openingTag = (id) => {
    const match = popupTemplate.match(new RegExp(`<([a-z]+)\\b[^>]*\\bid="${id}"[^>]*>`, 'i'));
    assert.ok(match, `missing #${id}`);
    return { tag: match[1].toLowerCase(), source: match[0] };
  };

  const iconButtonIDs = [
    'chatToggleBtn', 'chatNewSessionBtn', 'chatHistoryCloseBtn', 'chatHistoryToggleBtn',
    'chatPopupClearBtn', 'chatPopupMinimizeBtn', 'chatPopupCloseBtn',
  ];
  iconButtonIDs.forEach((id) => {
    const element = openingTag(id);
    assert.equal(element.tag, 'button', id);
    assert.match(element.source, /\baria-label="[^"]+"/, id);
  });

  const flowToggle = openingTag('chatFlowToggle');
  assert.equal(flowToggle.tag, 'button');
  assert.match(flowToggle.source, /\baria-expanded="false"/);
  assert.match(flowToggle.source, /\baria-controls="chatFlowBody"/);
  const flowContent = popupTemplate.match(/<button\b[^>]*id="chatFlowToggle"[^>]*>([\s\S]*?)<\/button>/i);
  assert.ok(flowContent);
  assert.doesNotMatch(flowContent[1], /<div\b/i);

  const svgTags = [...popupTemplate.matchAll(/<svg\b[^>]*>/gi)].map((match) => match[0]);
  assert.ok(svgTags.length >= 10);
  svgTags.forEach((tag) => assert.match(tag, /\baria-hidden="true"/, tag));
});

test('error product: compiled mobile CSS makes history a full-width overlay without changing desktop layout', () => {
  assert.match(compiledCSS, /@media\s*\(max-width:\s*639px\)/);
  assert.match(compiledCSS, /#chatHistorySidebar\{[^}]*position:absolute[^}]*inset:0[^}]*width:100%[^}]*z-index:/);
  assert.match(compiledCSS, /@media\s*\(min-width:\s*640px\)/);
});

const errorFinalEvent = (code, message, lineEnding = '\n') => [
  'event: final',
  `data: ${JSON.stringify({ type: 'error', error: { code, message }, session_id: 'session-error' })}`,
  '',
  '',
].join(lineEnding);

test('normal non-2xx SSE: 401 final event renders the fixed login guidance', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(401, errorFinalEvent('unauthenticated', 'Authentication is required. PRIVATE'));

  assert.equal(harness.lastAssistantBubble().textContent, '登录状态已失效，请刷新页面后重新登录。');
  assert.doesNotMatch(harness.publicText(), /Authentication|PRIVATE|unauthenticated/);
});

test('normal non-2xx SSE: 403 final event renders governed permission guidance', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(403, errorFinalEvent('forbidden', 'You do not have permission. INTERNAL'));

  assert.equal(harness.lastAssistantBubble().textContent, '当前账号无权执行此操作，或相关功能已关闭。');
  assert.doesNotMatch(harness.publicText(), /permission|INTERNAL|forbidden/i);
});

test('boundary non-2xx SSE: 409 CRLF final event renders stale-data guidance', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(409, errorFinalEvent('conflict', 'The resource changed. RAW', '\r\n'));

  assert.equal(harness.lastAssistantBubble().textContent, '数据已发生变化，请刷新后重试。');
  assert.doesNotMatch(harness.publicText(), /resource changed|RAW|conflict/i);
});

test('boundary non-2xx SSE: 410 final event renders expired-request guidance', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(410, errorFinalEvent('gone', 'The proposal is gone. RAW'));

  assert.equal(harness.lastAssistantBubble().textContent, '本次请求已失效，请重新发起。');
  assert.doesNotMatch(harness.publicText(), /proposal|gone|RAW/i);
});

test('boundary non-2xx SSE: chunked 422 final event preserves the stable validation code', async () => {
  const harness = createHarness();
  harness.open();
  const event = errorFinalEvent('invalid_argument', 'Invalid tool parameters. RAW');
  await harness.sendHTTPErrorSSE(422, [event.slice(0, 17), event.slice(17, 53), event.slice(53)]);

  assert.equal(harness.lastAssistantBubble().textContent, '请求信息有误，请检查后重试。');
  assert.doesNotMatch(harness.publicText(), /Invalid tool|RAW|invalid_argument/);
});

test('error non-2xx SSE: 429 final event renders fixed throttling guidance', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(429, errorFinalEvent('rate_limited', 'private bucket key'));

  assert.equal(harness.lastAssistantBubble().textContent, '请求过于频繁，请稍后再试。');
  assert.doesNotMatch(harness.publicText(), /bucket|rate_limited/);
});

test('error non-2xx SSE: 503 final event renders dependency guidance without raw details', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(503, errorFinalEvent('dependency_bad_gateway', 'dial tcp model.internal:443'));

  assert.equal(harness.lastAssistantBubble().textContent, '服务暂时不可用，请稍后重试。');
  assert.doesNotMatch(harness.publicText(), /dial tcp|model\.internal|dependency_bad_gateway/);
});

test('error non-2xx SSE: missing final event falls back safely and ignores raw delta data', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(503, 'event: delta\ndata: {"delta":"RAW-PRIVATE-DELTA"}\n\n');

  assert.equal(harness.lastAssistantBubble().textContent, '请求失败，请稍后重试。');
  assert.doesNotMatch(harness.publicText(), /RAW-PRIVATE-DELTA|delta/);
});

test('error non-2xx SSE: malformed final event falls back safely without exposing its body', async () => {
  const harness = createHarness();
  harness.open();
  await harness.sendHTTPErrorSSE(503, 'event: final\ndata: {not-json RAW-PRIVATE-BODY}\n\n');

  assert.equal(harness.lastAssistantBubble().textContent, '请求失败，请稍后重试。');
  assert.doesNotMatch(harness.publicText(), /not-json|RAW-PRIVATE-BODY/);
});

const keyboardSession = (overrides = {}) => ({
  id: 'session-keyboard-1',
  title: '设备配置查询',
  updated_at: '2026-09-14T08:00:00Z',
  ...overrides,
});

test('normal keyboard: every process step is a native button', () => {
  const harness = createHarness();
  const steps = harness.document.getElementById('chatFlowSteps').children;

  assert.equal(steps.length, 5);
  steps.forEach((step) => assert.equal(step.tagName, 'BUTTON'));
});

test('normal keyboard: activating a process-step button reveals its detail', () => {
  const harness = createHarness();
  const detail = harness.document.getElementById('chatFlowDetail');
  const step = harness.document.getElementById('chatFlowSteps').children[2];

  harness.click(step);
  assert.equal(detail.classList.contains('hidden'), false);
  assert.match(detail.textContent, /查询业务信息/);
});

test('boundary keyboard: process-step buttons expose type, names, and visible focus styles', () => {
  const harness = createHarness();
  const steps = harness.document.getElementById('chatFlowSteps').children;

  assert.equal(steps.length, 5);
  steps.forEach((step) => {
    assert.equal(step.getAttribute('type'), 'button');
    assert.match(step.getAttribute('aria-label') || '', /(?:等待处理|处理中|已完成)，查看处理详情/);
    assert.match(step.className, /focus:/);
  });
});

test('boundary keyboard: active history session is a native current-page button', async () => {
  const session = keyboardSession();
  const harness = createHarness({ sessions: [session], histories: { [session.id]: [] } });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const openButton = harness.document.getElementById('chatHistoryList').querySelector('[data-session-open]');

  assert.ok(openButton);
  harness.click(openButton);
  await harness.settle();
  assert.equal(openButton.tagName, 'BUTTON');
  assert.equal(openButton.getAttribute('aria-current'), 'page');
});

test('boundary keyboard: a long history title remains the accessible button name', async () => {
  const title = '查询研发部门保修即将到期且仍在使用中的笔记本设备配置明细';
  const harness = createHarness({ sessions: [keyboardSession({ title })] });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const openButton = harness.document.getElementById('chatHistoryList').querySelector('[data-session-open]');

  assert.ok(openButton);
  assert.equal(openButton.getAttribute('aria-label'), `打开会话：${title}`);
  assert.match(openButton.textContent, new RegExp(title));
});

test('boundary keyboard: history open buttons carry stable string session identifiers', async () => {
  const sessions = [keyboardSession({ id: '9007199254740993' }), keyboardSession({ id: 'session-text-2', title: '第二个会话' })];
  const harness = createHarness({ sessions });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const buttons = harness.document.getElementById('chatHistoryList').querySelectorAll('[data-session-open]');

  assert.deepEqual(buttons.map((button) => button.dataset.sessionOpen), ['9007199254740993', 'session-text-2']);
  buttons.forEach((button) => assert.equal(button.tagName, 'BUTTON'));
});

test('error keyboard: malicious history title stays inert inside an accessible button', async () => {
  const title = '<img src=x onerror=alert(1)>私有会话';
  const harness = createHarness({ sessions: [keyboardSession({ title })] });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const openButton = harness.document.getElementById('chatHistoryList').querySelector('[data-session-open]');

  assert.ok(openButton);
  assert.equal(openButton.getAttribute('aria-label'), `打开会话：${title}`);
  assert.equal(openButton.textContent.includes(title), true);
  assert.equal(openButton.innerHTML.includes('<img'), false);
});

test('error keyboard: delete remains a separate focus-visible button and never opens the session', async () => {
  const session = keyboardSession();
  const harness = createHarness({ sessions: [session], histories: { [session.id]: [{ id: 1, question: '不应加载' }] } });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const history = harness.document.getElementById('chatHistoryList');
  const openButton = history.querySelector('[data-session-open]');
  const deleteButton = history.querySelector('.chat-history-delete');

  assert.ok(openButton);
  assert.ok(deleteButton);
  assert.equal(openButton.contains(deleteButton), false);
  assert.match(deleteButton.className, /focus:opacity-100/);
  harness.click(deleteButton);
  await harness.settle();
  assert.equal(harness.calls.some((call) => call.url.startsWith('/api/chat/history?')), false);
});

test('error keyboard: missing history title uses a safe accessible fallback button', async () => {
  const session = keyboardSession({ title: null });
  const harness = createHarness({ sessions: [session] });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const openButton = harness.document.getElementById('chatHistoryList').querySelector('[data-session-open]');

  assert.ok(openButton);
  assert.equal(openButton.tagName, 'BUTTON');
  assert.equal(openButton.getAttribute('aria-label'), '打开会话：未命名会话');
  assert.match(openButton.textContent, /未命名会话/);
});

const openDeleteDialog = async (harness) => {
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const trigger = harness.document.getElementById('chatHistoryList').querySelector('.chat-history-delete');
  assert.ok(trigger);
  harness.document.activeElement = trigger;
  harness.click(trigger);
  return trigger;
};

test('normal popup hardening: trusted recommendations render as native text buttons', async () => {
  const harness = createHarness({ suggestions: { default: ['查询我的资产', '查看设备配置'] } });
  await harness.settle();
  const wrapper = harness.document.getElementById('chatPopupSuggestionsWrapper');

  assert.equal(wrapper.children.length, 3);
  assert.deepEqual(wrapper.children.slice(0, 2).map((child) => child.textContent), ['查询我的资产', '查看设备配置']);
  assert.equal(wrapper.children.every((child) => child.tagName === 'BUTTON'), true);
});

test('normal popup hardening: successful session deletion reports fixed natural Chinese', async () => {
  const harness = createHarness({
    sessions: [keyboardSession(), keyboardSession({ id: 'delete-me', title: '待删除会话' })],
    deleteResponse: { ok: true, status: 200, body: { code: 0, message: 'raw success' } },
  });
  await openDeleteDialog(harness);
  harness.click(harness.document.getElementById('chatDeleteConfirm'));
  harness.runTimersThrough(100);
  await harness.settle();

  assert.equal(harness.document.getElementById('chatPopupStatus').textContent, '已删除会话');
});

test('boundary popup hardening: chat input and asynchronous output have persistent accessible names', () => {
  assert.match(popupTemplate, /id="chatPopupQuestion"[^>]+aria-label="输入问题"/);
  assert.match(popupTemplate, /id="chatPopupThread"[^>]+role="log"[^>]+aria-live="polite"/);
  assert.match(popupTemplate, /id="chatPopupStatus"[^>]+role="status"[^>]+aria-live="polite"/);
  assert.match(popupTemplate, /id="chatFlowHint"[^>]+role="status"[^>]+aria-live="polite"/);
});

test('boundary popup hardening: delete confirmation exposes complete dialog semantics', () => {
  assert.match(popupTemplate, /id="chatDeleteModal"[^>]+aria-hidden="true"/);
  assert.match(popupTemplate, /id="chatDeleteModalContent"[^>]+role="dialog"[^>]+aria-modal="true"/);
  assert.match(popupTemplate, /id="chatDeleteModalContent"[^>]+aria-labelledby="chatDeleteModalTitle"/);
  assert.match(popupTemplate, /id="chatDeleteModalContent"[^>]+aria-describedby="chatDeleteModalDescription"/);
});

test('boundary popup hardening: delete confirmation fits 320px and 390px viewports', () => {
  const contentTag = popupTemplate.match(/<div[^>]+id="chatDeleteModalContent"[^>]*>/)?.[0] || '';
  assert.match(contentTag, /w-full/);
  assert.match(contentTag, /max-w-sm/);
  assert.doesNotMatch(contentTag, /(?:^|\s)w-96(?:\s|$)/);
});

test('boundary popup hardening: delete dialog traps focus between its actions', async () => {
  const harness = createHarness({ sessions: [keyboardSession(), keyboardSession({ id: 'delete-me' })] });
  await openDeleteDialog(harness);
  const cancel = harness.document.getElementById('chatDeleteCancel');
  const confirm = harness.document.getElementById('chatDeleteConfirm');

  assert.equal(harness.document.activeElement?.id, cancel.id);
  confirm.focus();
  harness.keydown(confirm, 'Tab');
  assert.equal(harness.document.activeElement, cancel);
  harness.keydown(cancel, 'Tab', { shiftKey: true });
  assert.equal(harness.document.activeElement?.id, confirm.id);
});

test('boundary popup hardening: Escape closes delete dialog and restores its trigger', async () => {
  const harness = createHarness({ sessions: [keyboardSession(), keyboardSession({ id: 'delete-me' })] });
  const trigger = await openDeleteDialog(harness);

  harness.keydown(harness.document.getElementById('chatDeleteCancel'), 'Escape');
  harness.runTimersThrough(300);

  assert.equal(harness.document.getElementById('chatDeleteModal').classList.contains('hidden'), true);
  assert.equal(harness.document.activeElement?.id, trigger.id);
});

test('boundary popup hardening: mobile history behaves as a focus-contained dialog', async () => {
  const harness = createHarness({ innerWidth: 320, sessions: [keyboardSession(), keyboardSession({ id: 'second' })] });
  const toggle = harness.document.getElementById('chatHistoryToggleBtn');
  toggle.focus();
  harness.open();
  harness.click(toggle);
  await harness.settle();
  const sidebar = harness.document.getElementById('chatHistorySidebar');
  const buttons = sidebar.querySelectorAll('button');

  assert.equal(sidebar.getAttribute('role'), 'dialog');
  assert.equal(sidebar.getAttribute('aria-modal'), 'true');
  buttons.at(-1).focus();
  harness.keydown(buttons.at(-1), 'Tab');
  assert.equal(harness.document.activeElement?.id, buttons[0].id);
  harness.keydown(buttons[0], 'Tab', { shiftKey: true });
  assert.equal(harness.document.activeElement?.id, buttons.at(-1).id);
});

test('error popup hardening: malicious recommendation markup stays inert', async () => {
  const payload = '<img src=x onerror="globalThis.suggestionExecuted=true">查询设备';
  const harness = createHarness({ suggestions: { default: [payload] } });
  await harness.settle();
  const wrapper = harness.document.getElementById('chatPopupSuggestionsWrapper');

  assert.equal(wrapper.children.length, 3);
  assert.equal(wrapper.children[0].textContent, payload);
  assert.equal(wrapper.innerHTML.includes('<img'), false);
  assert.notEqual(harness.suggestionExecuted, true);
});

test('error popup hardening: business delete errors never reveal server diagnostics', async () => {
  const secret = 'database shard internal-7 refused delete';
  const harness = createHarness({
    sessions: [keyboardSession(), keyboardSession({ id: 'delete-me' })],
    deleteResponse: { ok: true, status: 200, body: { code: 50001, message: secret } },
  });
  await openDeleteDialog(harness);
  harness.click(harness.document.getElementById('chatDeleteConfirm'));
  harness.runTimersThrough(100);
  await harness.settle();
  const status = harness.document.getElementById('chatPopupStatus').textContent;

  assert.equal(status, '删除失败，请稍后重试。');
  assert.doesNotMatch(status, /database|internal-7|refused/);
});

test('error popup hardening: HTTP delete failures use the same fixed Chinese copy', async () => {
  const harness = createHarness({
    sessions: [keyboardSession(), keyboardSession({ id: 'delete-me' })],
    deleteResponse: { ok: false, status: 503, body: { message: 'upstream timeout at private-host' } },
  });
  await openDeleteDialog(harness);
  harness.click(harness.document.getElementById('chatDeleteConfirm'));
  harness.runTimersThrough(100);
  await harness.settle();

  assert.equal(harness.document.getElementById('chatPopupStatus').textContent, '删除失败，请稍后重试。');
});

test('error popup hardening: Escape exits mobile history and returns focus to its toggle', async () => {
  const harness = createHarness({ innerWidth: 390, sessions: [keyboardSession()] });
  const toggle = harness.document.getElementById('chatHistoryToggleBtn');
  toggle.focus();
  harness.open();
  harness.click(toggle);
  await harness.settle();

  harness.keydown(harness.document.getElementById('chatHistoryCloseBtn'), 'Escape');

  assert.equal(harness.document.getElementById('chatHistorySidebar').classList.contains('hidden'), true);
  assert.equal(harness.document.activeElement?.id, toggle.id);
});

test('boundary chat ID: adjacent 64-bit history IDs retain server chronology without numeric coercion', async () => {
  const session = keyboardSession({ id: '9007199254740993' });
  const harness = createHarness({
    sessions: [session],
    histories: {
      [session.id]: [
        { id: '9007199254740993', question: '较新的问题', answer: '较新的回答' },
        { id: '9007199254740992', question: '较早的问题', answer: '较早的回答' },
      ],
    },
  });
  harness.open();
  harness.click(harness.document.getElementById('chatHistoryToggleBtn'));
  await harness.settle();
  const openButton = harness.document.getElementById('chatHistoryList').querySelector('[data-session-open]');
  harness.click(openButton);
  await harness.settle();
  const text = harness.document.getElementById('chatPopupThread').textContent;

  assert.ok(text.indexOf('较早的问题') < text.indexOf('较新的问题'));
});

test('boundary final review: closing chat restores focus to the launcher', () => {
  const harness = createHarness();
  harness.open();
  assert.equal(harness.document.activeElement?.id, 'chatPopupQuestion');

  harness.click(harness.document.getElementById('chatPopupCloseBtn'));

  assert.equal(harness.popup.classList.contains('hidden'), true);
  assert.equal(harness.document.activeElement?.id, 'chatToggleBtn');
});

test('boundary final review: minimizing chat restores focus to the launcher', () => {
  const harness = createHarness();
  harness.open();
  assert.equal(harness.document.activeElement?.id, 'chatPopupQuestion');

  harness.click(harness.document.getElementById('chatPopupMinimizeBtn'));

  assert.equal(harness.popup.classList.contains('hidden'), true);
  assert.equal(harness.document.activeElement?.id, 'chatToggleBtn');
});
