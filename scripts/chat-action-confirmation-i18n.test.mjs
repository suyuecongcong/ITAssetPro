import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import test from 'node:test';
import vm from 'node:vm';

const scriptURL = new URL('../web/static/js/chat-action-confirmation.js', import.meta.url);
const source = await readFile(scriptURL, 'utf8');
const context = vm.createContext({ console, encodeURIComponent, globalThis: null });
context.globalThis = context;
vm.runInContext(source, context, { filename: scriptURL.pathname });
const api = context.ITAssetAIAction;

const confirmationResponse = (summary, overrides = {}) => ({
  type: 'action_confirmation',
  session_id: 'session-42001',
  confirmation: {
    proposal_id: 'proposal-001',
    action: 'asset.assign',
    title: 'Assign asset',
    summary,
    expires_at: '2026-09-14T12:00:00Z',
    ...overrides,
  },
});

const rowObject = (normalized) => Object.fromEntries(
  normalized.summary.map(({ label, value }) => [label, value]),
);

const jsonResponse = (status, payload = {}) => ({
  ok: status >= 200 && status < 300,
  status,
  async json() { return payload; },
});

const controllerHarness = ({ status = 200, throwNetwork = false, csrf = 'csrf-token', session = 'session-42001' } = {}) => {
  const errors = [];
  const results = [];
  const controller = api.createController({
    fetchImpl: async () => {
      if (throwNetwork) throw new Error('socket reset: internal-host');
      return jsonResponse(status, { type: 'action_result', action_result: { result_reference: 'REF-1' } });
    },
    getCSRFToken: () => csrf,
    getSessionID: () => session,
    renderModal: () => ({
      setBusy() {},
      setError(message) { errors.push(message); },
    }),
    closeModal() {},
    renderResult(result) { results.push(result); },
  });
  return { controller, errors, results };
};

test('normal: known asset fields, action title, status, ownership, and boolean render as natural Chinese', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    asset_name: 'ThinkPad X1',
    asset_no: 'IT-001',
    current_status: 'idle',
    department_name: '信息技术部',
    location: '上海总部',
    ownership: 'public',
    remark: '分配给新员工',
    forced_recall: true,
  }));

  assert.equal(normalized.title, '分配资产');
  assert.deepEqual(rowObject(normalized), {
    设备名称: 'ThinkPad X1',
    资产编号: 'IT-001',
    当前状态: '闲置',
    部门: '信息技术部',
    存放位置: '上海总部',
    资产归属: '公共资产',
    备注: '分配给新员工',
    是否强制收回: '是',
  });
});

test('normal: user and department names preserve IDs while suppressing internal object fields', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    target_user_id: '42',
    target_user_name: '张三',
    department_id: '7',
    department_name: '运维部',
    responsible_user: { id: '9', username: 'internal-login', name: '李四' },
  }));
  const rows = rowObject(normalized);

  assert.deepEqual(rows, {
    接收人: '张三（用户编号 42）',
    部门: '运维部（部门编号 7）',
    当前使用人: '李四（用户编号 9）',
  });
  assert.doesNotMatch(JSON.stringify(rows), /internal-login|target_user_id|department_id/);
});

test('boundary: workflow object expands into localized type, next role, and progress rows', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    workflow: {
      business_type: 'asset_receive',
      pending_role: 'asset_admin',
      pending_step: 2,
      total_steps: 4,
    },
  }));

  assert.deepEqual(rowObject(normalized), {
    流程类型: '资产领用',
    下一处理角色: '资产管理员',
    流程进度: '第 2 步，共 4 步',
  });
  assert.doesNotMatch(normalized.summary.map((row) => row.value).join('|'), /business_type|pending_role|pending_step|total_steps|[{}]/);
});

test('boundary: workflow status, action, business type, and role enums never expose internal tokens', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    business_type: 'repair',
    status: 'pending',
    current_role: 'it_engineer',
    action: 'approve',
  }, { action: 'workflow.approve', title: 'Approve workflow' }));

  assert.equal(normalized.title, '批准审批');
  assert.deepEqual(rowObject(normalized), {
    流程类型: '维修',
    流程状态: '进行中',
    当前处理角色: 'IT工程师',
    处理动作: '通过',
  });
  assert.doesNotMatch(JSON.stringify(normalized.summary), /repair|pending|it_engineer|approve/);
});

test('boundary: production workflow action shape keeps its business fields with Chinese labels and one workflow number', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    workflow_id: 'WF-INTERNAL-001',
    display_no: 'WF-2026-001',
    business_type: 'return',
    status: 'pending',
    current_step: 3,
    current_role: 'employee',
    action: 'reject',
    comment: '资料不完整',
  }, { action: 'workflow.reject', title: 'Reject workflow' }));

  assert.deepEqual(rowObject(normalized), {
    流程编号: 'WF-2026-001',
    流程类型: '归还',
    流程状态: '进行中',
    流程进度: '第 3 步',
    当前处理角色: '普通员工',
    处理动作: '驳回',
    处理意见: '资料不完整',
  });
  assert.equal(normalized.title, '驳回审批');
  assert.doesNotMatch(JSON.stringify(normalized.summary), /workflow_id|display_no|current_step|current_role/);
});

test('boundary: every required public enum family maps to a Chinese business value', () => {
  const cases = [
    ['current_status', 'in_use', '在用'],
    ['current_status', 'pending_accept', '待接受'],
    ['current_status', 'pending_return', '待归还确认'],
    ['ownership', 'private', '个人资产'],
    ['ownership', 'personal', '个人资产'],
    ['business_type', 'return', '归还'],
    ['business_type', 'asset_receive', '资产领用'],
    ['action', 'reject', '驳回'],
    ['current_role', 'employee', '普通员工'],
    ['current_role', 'admin', '系统管理员'],
  ];

  cases.forEach(([key, value, expected]) => {
    const normalized = api.normalizeConfirmation(confirmationResponse({ [key]: value }));
    assert.equal(normalized.summary[0].value, expected, `${key}=${value}`);
  });
});

test('boundary: expiry uses a readable Chinese date instead of an ISO timestamp', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({}, {
    expires_at: '2026-09-14T12:00:00Z',
  }));

  assert.match(normalized.expiresAt, /^2026年9月14日\s\d{1,2}:\d{2}$/);
  assert.doesNotMatch(normalized.expiresAt, /T|Z/);
});

test('boundary: empty values, unknown keys, arrays, and deep objects are omitted without raw JSON', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    asset_name: '安全设备',
    remark: '   ',
    unknown_key: 'internal scalar',
    secret_array: ['one', 'two'],
    deep_object: { nested_value: { token: 'secret-token' } },
    location: null,
  }));
  const serialized = JSON.stringify(normalized.summary);

  assert.deepEqual(rowObject(normalized), { 设备名称: '安全设备' });
  assert.doesNotMatch(serialized, /unknown_key|internal scalar|secret_array|deep_object|nested_value|secret-token|\[object Object\]/);
});

test('boundary: extremely long known text is truncated without exposing the full payload', () => {
  const longRemark = `可见说明${'长'.repeat(500)}末尾机密`;
  const normalized = api.normalizeConfirmation(confirmationResponse({ remark: longRemark }));
  const value = normalized.summary[0].value;

  assert.equal(value.length <= 161, true);
  assert.match(value, /…$/);
  assert.doesNotMatch(value, /末尾机密/);
});

test('invalid: malicious HTML remains inert text under a Chinese business label', () => {
  const markup = '<img src=x onerror="globalThis.confirmationMarkupExecuted=true">';
  const normalized = api.normalizeConfirmation(confirmationResponse({ asset_name: markup }));
  let displayed = '';
  const textOnlyNode = {
    set textContent(value) { displayed = String(value); },
    set innerHTML(_) { throw new Error('localized values must not use innerHTML'); },
  };

  textOnlyNode.textContent = normalized.summary[0].value;
  assert.equal(normalized.summary[0].label, '设备名称');
  assert.equal(displayed, markup);
  assert.notEqual(context.confirmationMarkupExecuted, true);
});

test('error: HTTP status messages are fixed natural Chinese and never include server details', () => {
  const expected = new Map([
    [401, '登录状态已失效，请刷新页面后重新登录。'],
    [403, '权限或系统开关已发生变化，请刷新后重新发起操作。'],
    [409, '操作内容已发生变化，请刷新后重新核对。'],
    [410, '本次确认已过期或已取消，请重新发起操作。'],
    [429, '操作过于频繁，请稍后再试。'],
    [500, '操作未能完成，请稍后重试。'],
  ]);

  expected.forEach((message, status) => {
    assert.equal(api.formatPublicError(status), message);
    assert.doesNotMatch(api.formatPublicError(status), /[A-Za-z]/);
  });
});

test('error: network failure shows fixed Chinese copy and restores confirmation controls', async () => {
  const harness = controllerHarness({ throwNetwork: true });
  harness.controller.handleResponse(confirmationResponse({ asset_no: 'IT-001' }));

  await harness.controller.confirm();

  assert.equal(harness.errors.at(-1), '网络连接异常，操作未能完成，请稍后重试。');
  assert.doesNotMatch(harness.errors.at(-1), /socket reset|internal-host|[A-Za-z]/);
});

test('error: missing session or CSRF context uses fixed Chinese guidance', async () => {
  const harness = controllerHarness({ csrf: '', session: '' });
  harness.controller.handleResponse(confirmationResponse({ asset_no: 'IT-001' }, { session_id: '' }));

  await harness.controller.confirm();

  assert.equal(harness.errors.at(-1), '页面状态已失效，请刷新后重新发起操作。');
  assert.doesNotMatch(harness.errors.at(-1), /[A-Za-z]/);
});

test('error: invalid confirmation uses fixed Chinese safe-display copy', () => {
  const harness = controllerHarness();

  const handled = harness.controller.handleResponse({
    type: 'action_confirmation',
    confirmation: { proposal_id: '', title: 'raw internal title', summary: { secret_key: { token: 'raw' } } },
  });

  assert.equal(handled, false);
  assert.equal(harness.results[0].error.message, '无法安全显示此响应，请重试。');
  assert.doesNotMatch(harness.results[0].error.message, /raw internal title|secret_key|token|[A-Za-z]/);
});

const workflowTypeValues = (cases) => cases.map(([type]) => {
  const normalized = api.normalizeConfirmation(confirmationResponse({ business_type: type }));
  return normalized.summary[0]?.value;
});

test('normal review: every base and general workflow BusinessType renders its backend Chinese name', () => {
  const cases = [
    ['purchase_entry', '采购入库'], ['asset_receive', '资产领用'], ['it_assign', 'IT分配'],
    ['finance_card', '财务建卡'], ['return', '归还'], ['repair', '维修'], ['scrap', '报废'],
    ['inventory', '资产盘点'], ['transfer', '资产转移'], ['warranty_expiring', '质保到期'],
    ['general_apply', '通用资产领用'], ['general_return', '通用资产退回'],
    ['general_assign', '通用资产分配'], ['general_scrap', '通用资产报废'],
    ['purchase_entry_general', '通用资产采购入库'],
  ];

  assert.deepEqual(workflowTypeValues(cases), cases.map(([, label]) => label));
});

test('normal review: every administrative asset workflow BusinessType renders its backend Chinese name', () => {
  const cases = [
    ['admin_inbound', '行政资产入库'], ['admin_checkout', '行政资产下发'],
    ['admin_scrap', '行政资产报废'], ['admin_return', '行政资产归还'],
    ['admin_repair', '行政资产维修'],
  ];

  assert.deepEqual(workflowTypeValues(cases), cases.map(([, label]) => label));
});

test('boundary review: every administrative consumable BusinessType renders its backend Chinese name', () => {
  const cases = [
    ['admin_consumable_apply', '行政耗材领用'], ['admin_consumable_scrap', '行政耗材报废'],
    ['admin_consumable_inbound', '行政耗材采购入库'], ['admin_consumable_return', '行政耗材退回验收'],
  ];

  assert.deepEqual(workflowTypeValues(cases), cases.map(([, label]) => label));
});

test('boundary review: every intangible asset BusinessType renders its backend Chinese name', () => {
  const cases = [
    ['intangible_inbound', '无形资产入库'], ['intangible_assign', '无形资产授权'],
    ['intangible_return', '无形资产回收'], ['intangible_scrap', '无形资产注销'],
  ];

  assert.deepEqual(workflowTypeValues(cases), cases.map(([, label]) => label));
});

test('boundary review: current and pending workflow roles use distinct Chinese labels', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    current_role: 'it_engineer',
    pending_role: 'employee',
  }, { action: 'workflow.approve' }));

  assert.equal(JSON.stringify(normalized.summary), JSON.stringify([
    { label: '当前处理角色', value: 'IT工程师' },
    { label: '下一处理角色', value: '普通员工' },
  ]));
});

test('boundary review: target user name preserves its production ID without exposing field names', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    target_user_id: '42',
    target_user_name: '张三',
  }));

  assert.equal(JSON.stringify(normalized.summary), JSON.stringify([{ label: '接收人', value: '张三（用户编号 42）' }]));
  assert.doesNotMatch(JSON.stringify(normalized.summary), /target_user_id|target_user_name/);
});

test('boundary review: department name preserves its production ID without exposing field names', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    department_id: '7',
    department_name: '运维部',
  }));

  assert.equal(JSON.stringify(normalized.summary), JSON.stringify([{ label: '部门', value: '运维部（部门编号 7）' }]));
  assert.doesNotMatch(JSON.stringify(normalized.summary), /department_id|department_name/);
});

test('boundary review: responsible user preserves name and ID while suppressing username', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    responsible_user: { id: '9', username: 'internal-login', name: '李四' },
  }));

  assert.equal(JSON.stringify(normalized.summary), JSON.stringify([{ label: '当前使用人', value: '李四（用户编号 9）' }]));
  assert.doesNotMatch(JSON.stringify(normalized.summary), /internal-login|username|responsible_user/);
});

test('boundary final review: a public workflow number never includes the internal workflow ID', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    workflow_id: 'WF-RAW-001',
    display_no: 'WF-2026-001',
  }, { action: 'workflow.approve' }));

  assert.equal(JSON.stringify(normalized.summary), JSON.stringify([{
    label: '流程编号',
    value: 'WF-2026-001',
  }]));
  assert.doesNotMatch(JSON.stringify(normalized.summary), /workflow_id|display_no|WF-RAW-001|流程标识/);
});

test('boundary final review: workflow_no suppresses the internal workflow ID', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    workflow_id: 'WF-INTERNAL-ONLY-HIDDEN',
    workflow_no: 'WF-2026-0099',
  }, { action: 'workflow.reject' }));

  assert.equal(JSON.stringify(normalized.summary), JSON.stringify([{
    label: '流程编号',
    value: 'WF-2026-0099',
  }]));
  assert.doesNotMatch(JSON.stringify(normalized.summary), /WF-INTERNAL-ONLY-HIDDEN|流程标识/);
});

test('error final review: an internal workflow ID without a public number is omitted', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    workflow_id: 'TASK12-WF-REJECT',
  }, { action: 'workflow.reject' }));

  assert.equal(JSON.stringify(normalized.summary), JSON.stringify([]));
  assert.doesNotMatch(JSON.stringify(normalized.summary), /TASK12-WF-REJECT|流程编号|workflow_id/);
});

test('normal informed approval: applicant and authoritative asset facts use natural Chinese labels', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    workflow_id: 'WF-INTERNAL-2001',
    workflow_no: 'WF-2026-2001',
    workflow_type: 'transfer',
    workflow_type_name: '资产转移',
    workflow_status: 'pending',
    step_no: 2,
    step_name: 'IT审批转移',
    handler_role: 'it_engineer',
    decision: 'approve',
    applicant_id: '18',
    applicant_name: '王小明',
    asset_id: '2001',
    asset_no: 'IT-2001',
    asset_name: '研发笔记本',
    asset_status: 'in_use',
  }, { action: 'workflow.approve' }));

  assert.deepEqual(rowObject(normalized), {
    '流程编号': 'WF-2026-2001',
    '流程类型': '资产转移',
    '流程状态': '进行中',
    '流程进度': '第 2 步',
    '当前步骤': 'IT审批转移',
    '当前处理角色': 'IT工程师',
    '处理动作': '通过',
    '申请人': '王小明（用户编号 18）',
    '资产记录编号': '2001',
    '资产编号': 'IT-2001',
    '设备名称': '研发笔记本',
    '当前状态': '在用',
  });
});

test('normal informed approval: transfer target facts remain explicit and readable', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    transfer_target_user_id: '42',
    transfer_target_user_name: '张三',
    transfer_target_department_id: '7',
    transfer_target_department_name: '运维部',
    transfer_target_location: '上海总部 A-12',
    transfer_remark: '岗位调整',
  }, { action: 'workflow.approve' }));

  assert.deepEqual(rowObject(normalized), {
    '转移接收人': '张三（用户编号 42）',
    '转移目标部门': '运维部（部门编号 7）',
    '转移后位置': '上海总部 A-12',
    '转移说明': '岗位调整',
  });
});

test('boundary informed approval: applicant ID remains visible when the name is unavailable', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({ applicant_id: 18 }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), { '申请人编号': '18' });
});

test('boundary informed approval: return location and remark use business language', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    return_location: '上海归还库',
    return_remark: '外观正常',
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), { '归还位置': '上海归还库', '归还说明': '外观正常' });
});

test('boundary informed approval: repair and warranty facts are fully localized', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    repair_category: 'repair',
    fault_description: '无法开机',
    warranty_end_date: '2026-12-31',
    remaining_days: 108,
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), {
    '维修类型': '维修',
    '故障描述': '无法开机',
    '质保到期日': '2026-12-31',
    '剩余天数': '108 天',
  });
});

test('boundary informed approval: pending asset recipient facts use distinct business labels', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    receive_target_user_id: '52',
    receive_target_user_name: '李四',
    receive_target_department_id: '9',
    receive_target_department_name: '研发部',
    receive_target_location: '北京总部 B-08',
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), {
    '领用人': '李四（用户编号 52）',
    '领用部门': '研发部（部门编号 9）',
    '领用后位置': '北京总部 B-08',
  });
});

test('error informed approval: malformed safe fields are omitted while a scalar applicant ID survives', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    applicant_id: 18,
    applicant_name: { raw: '内部账号' },
    transfer_target_department_name: ['不应展示'],
    transfer_target_location: { raw: '内部库位' },
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), { '申请人编号': '18' });
  assert.doesNotMatch(JSON.stringify(normalized.summary), /内部账号|不应展示|内部库位|\[object Object\]/);
});

test('error informed approval: malicious applicant and fault text remain inert display values', () => {
  const markup = '<img src=x onerror=alert(1)>';
  const normalized = api.normalizeConfirmation(confirmationResponse({
    applicant_name: markup,
    fault_description: markup,
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), { '申请人': markup, '故障描述': markup });
  assert.equal(context.confirmationMarkupExecuted, undefined);
});

test('error informed approval: raw form data and private keys stay hidden beside approved facts', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    applicant_name: '王小明',
    form_data: { secret_token: 'PRIVATE-TOKEN', return_location: '私密库位' },
    asset_receive_correction: { cpu: '内部修正' },
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), { '申请人': '王小明' });
  assert.doesNotMatch(JSON.stringify(normalized.summary), /PRIVATE-TOKEN|私密库位|内部修正|form_data/);
});

test('error informed approval: disposal label is shown while unknown internal type is suppressed', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    disposal_type: 'private_disposal_v9',
    disposal_type_name: '供应商回收',
    scrap_reason: '无维修价值',
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), { '处置方式': '供应商回收', '处置原因': '无维修价值' });
  assert.doesNotMatch(JSON.stringify(normalized.summary), /private_disposal_v9|disposal_type|disposal_label/);
});

test('boundary informed approval: purchase summary shows only fixed department and item count facts', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({
    purchase_department_id: '11',
    purchase_department_name: '信息技术部',
    purchase_item_count: 3,
  }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), {
    '采购申请部门': '信息技术部（部门编号 11）',
    '采购明细数量': '3 项',
  });
});

test('boundary informed approval: inventory summary renders the task identifier naturally', () => {
  const normalized = api.normalizeConfirmation(confirmationResponse({ inventory_task_id: 'INV-2026-09' }, { action: 'workflow.reject' }));

  assert.deepEqual(rowObject(normalized), { '盘点任务编号': 'INV-2026-09' });
});
