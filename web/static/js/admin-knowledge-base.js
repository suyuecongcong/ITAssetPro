globalThis.AdminAIToolGovernance = (() => {
  const publicRequestError = '请求失败，请稍后重试。';
  const statusLabels = {
    approved: '已批准',
    pending_review: '待审核',
    rejected: '已拒绝',
    draft: '草稿',
  };

  const requestJSON = async (url, options, dependencies) => {
    try {
      const fetchImpl = dependencies.fetch || globalThis.fetch;
      const response = await fetchImpl(url, options);
      const payload = await response.json();
      if (!response.ok || !payload || payload.code !== 0) throw new Error(publicRequestError);
      return payload.data;
    } catch (_) {
      throw new Error(publicRequestError);
    }
  };

  const appendText = (parent, tagName, text, className = '') => {
    const element = parent.ownerDocument.createElement(tagName);
    if (className) element.className = className;
    element.textContent = String(text ?? '');
    parent.appendChild(element);
    return element;
  };

  const iconButton = (documentRef, icon, label, className) => {
    const fallbacks = { check: '✓', x: '×', power: '⏻', 'octagon-x': '⊘', save: '+', 'file-plus-2': '+' };
    const button = documentRef.createElement('button');
    button.type = 'button';
    button.className = className;
    button.title = label;
    button.setAttribute('aria-label', label);
    const iconElement = documentRef.createElement('i');
    iconElement.setAttribute('data-lucide', icon);
    iconElement.setAttribute('aria-hidden', 'true');
    iconElement.className = 'text-lg leading-none';
    iconElement.textContent = fallbacks[icon] || '';
    button.appendChild(iconElement);
    return button;
  };

  const jsonText = (value) => JSON.stringify(value ?? {}, null, 2);

  const renderVersion = (parent, version, state, dependencies) => {
    const documentRef = dependencies.document || parent.ownerDocument;
    const row = documentRef.createElement('section');
    row.className = 'border-t border-gray-200 py-4 first:border-t-0';
    const heading = documentRef.createElement('div');
    heading.className = 'flex flex-wrap items-center justify-between gap-2';
    const title = documentRef.createElement('div');
    title.className = 'flex flex-wrap items-center gap-2';
    appendText(title, 'strong', `v${version.version}`, 'text-sm text-gray-900');
    appendText(title, 'span', statusLabels[version.review_status] || version.review_status, 'text-xs font-medium text-gray-700');
    appendText(title, 'span', state, 'text-xs text-gray-500');
    heading.appendChild(title);
    if (version.review_status === 'pending_review') {
      const actions = documentRef.createElement('div');
      actions.className = 'flex items-center gap-2';
      const approve = iconButton(documentRef, 'check', '批准版本', 'h-9 w-9 border border-green-300 text-green-700 hover:bg-green-50');
      approve.addEventListener('click', async () => {
        await approveVersion(version.id, dependencies);
        if (dependencies.reload) await dependencies.reload();
      });
      const reject = iconButton(documentRef, 'x', '拒绝版本', 'h-9 w-9 border border-red-300 text-red-700 hover:bg-red-50');
      reject.addEventListener('click', async () => {
        if (await rejectVersion(version.id, dependencies)) {
          if (dependencies.reload) await dependencies.reload();
        }
      });
      actions.append(approve, reject);
      heading.appendChild(actions);
    }
    row.appendChild(heading);

    const facts = documentRef.createElement('dl');
    facts.className = 'mt-3 grid grid-cols-1 gap-x-4 gap-y-2 text-xs sm:grid-cols-2 lg:grid-cols-4';
    [
      ['实现映射', version.implementation_key], ['操作类型', version.operation_type],
      ['风险', version.risk_level], ['所需权限', (version.required_permissions || []).join(', ') || '无'],
      ['执行确认', version.confirmation_required ? '必须确认' : '无需确认'],
      ['审核人', version.reviewed_by || '未审核'], ['审核时间', version.reviewed_at || '未审核'],
      ['审核理由', version.review_reason || '无'],
    ].forEach(([label, value]) => {
      const item = documentRef.createElement('div');
      appendText(item, 'dt', label, 'text-gray-500');
      appendText(item, 'dd', value, 'mt-0.5 break-words text-gray-900');
      facts.appendChild(item);
    });
    row.appendChild(facts);

    const policies = documentRef.createElement('div');
    policies.className = 'mt-3 grid grid-cols-1 gap-3 lg:grid-cols-3';
    [
      ['输入 Schema', version.input_schema], ['参数策略', version.parameter_policy], ['输出白名单', version.output_policy],
    ].forEach(([label, value]) => {
      const panel = documentRef.createElement('div');
      appendText(panel, 'div', label, 'mb-1 text-xs font-medium text-gray-600');
      appendText(panel, 'pre', jsonText(value), 'h-32 overflow-auto border border-gray-200 bg-gray-50 p-3 text-xs text-gray-800');
      policies.appendChild(panel);
    });
    row.appendChild(policies);
    parent.appendChild(row);
  };

  const renderTools = (container, tools, dependencies = {}) => {
    const documentRef = dependencies.document || container.ownerDocument;
    container.replaceChildren();
    if (!Array.isArray(tools) || tools.length === 0) {
      appendText(container, 'p', '暂无治理工具', 'py-10 text-center text-sm text-gray-500');
      return;
    }
    tools.forEach((tool) => {
      const article = documentRef.createElement('article');
      article.className = 'border-b border-gray-300 py-5 last:border-b-0';
      const header = documentRef.createElement('div');
      header.className = 'flex flex-wrap items-start justify-between gap-3';
      const identity = documentRef.createElement('div');
      identity.className = 'min-w-0 flex-1';
      appendText(identity, 'h3', tool.title || tool.logical_key, 'break-words text-base font-semibold text-gray-900');
      appendText(identity, 'p', tool.logical_key, 'mt-0.5 break-all font-mono text-xs text-gray-600');
      appendText(identity, 'p', tool.description || '', 'mt-1 break-words text-sm text-gray-600');
      header.appendChild(identity);
      const controls = documentRef.createElement('div');
      controls.className = 'flex items-center gap-2';
      appendText(controls, 'span', tool.ai_enabled ? '发现已启用' : '发现已停用', 'text-xs font-medium text-gray-700');
      const select = iconButton(documentRef, 'file-plus-2', `新建 ${tool.logical_key} 候选版本`, 'h-9 w-9 border border-blue-300 text-blue-700 hover:bg-blue-50');
      select.addEventListener('click', () => {
        if (dependencies.selectTool) dependencies.selectTool(tool);
      });
      const toggle = iconButton(documentRef, tool.ai_enabled ? 'octagon-x' : 'power', tool.ai_enabled ? '停用工具' : '启用工具', tool.ai_enabled ? 'h-9 w-9 border border-red-300 text-red-700 hover:bg-red-50' : 'h-9 w-9 border border-green-300 text-green-700 hover:bg-green-50');
      toggle.addEventListener('click', async () => {
        if (await setToolEnabled(tool.id, !tool.ai_enabled, dependencies)) {
          if (dependencies.reload) await dependencies.reload();
        }
      });
      controls.append(select, toggle);
      header.appendChild(controls);
      article.appendChild(header);
      if (tool.active_version) renderVersion(article, tool.active_version, '当前生效', dependencies);
      (tool.pending_versions || []).forEach((version) => renderVersion(article, version, '候选版本', dependencies));
      (tool.other_versions || []).forEach((version) => renderVersion(article, version, '历史版本', dependencies));
      container.appendChild(article);
    });
    if (globalThis.lucide && typeof globalThis.lucide.createIcons === 'function') globalThis.lucide.createIcons();
  };

  const approveVersion = (id, dependencies = {}) => requestJSON(
    `/admin/api/ai-tool-versions/${encodeURIComponent(String(id))}/approve`,
    { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }, dependencies,
  );

  const rejectVersion = async (id, dependencies = {}) => {
    const promptImpl = dependencies.prompt || globalThis.prompt;
    const reason = String(promptImpl ? promptImpl('请输入拒绝原因') ?? '' : '').trim();
    if (!reason) return false;
    await requestJSON(`/admin/api/ai-tool-versions/${encodeURIComponent(String(id))}/reject`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ reason }),
    }, dependencies);
    return true;
  };

  const setToolEnabled = async (id, enabled, dependencies = {}) => {
    if (!enabled) {
      const confirmImpl = dependencies.confirm || globalThis.confirm;
      if (!confirmImpl || !confirmImpl('停用后该工具会立即从 AI 发现中移除。确认停用？')) return false;
    }
    await requestJSON(`/admin/api/ai-tools/${encodeURIComponent(String(id))}/${enabled ? 'enable' : 'disable'}`, {
      method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(enabled ? {} : { confirmed: true }),
    }, dependencies);
    return true;
  };

  const bindSettings = async ({ readToggle, writeToggle }, dependencies = {}) => {
    const settings = await requestJSON('/admin/api/ai-tool-settings', undefined, dependencies);
    const applySnapshot = (snapshot) => {
      readToggle.checked = Boolean(snapshot.read_enabled);
      writeToggle.checked = Boolean(snapshot.write_enabled);
    };
    applySnapshot(settings);
    const queue = [];
    let running = false;
    const save = async (desired) => {
      const before = { read_enabled: settings.read_enabled, write_enabled: settings.write_enabled };
      try {
        const updated = await requestJSON('/admin/api/ai-tool-settings', {
          method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(desired),
        }, dependencies);
        settings.read_enabled = Boolean(updated.read_enabled);
        settings.write_enabled = Boolean(updated.write_enabled);
        applySnapshot(settings);
      } catch (err) {
        settings.read_enabled = before.read_enabled;
        settings.write_enabled = before.write_enabled;
        applySnapshot(settings);
        if (dependencies.announce) dependencies.announce(err.message || '保存 AI 工具开关失败');
      }
    };
    const drain = async () => {
      running = true;
      while (queue.length > 0) {
        const task = queue.shift();
        await save(task.desired);
        task.resolve();
      }
      running = false;
    };
    const enqueue = (desired) => new Promise((resolve) => {
      queue.push({ desired, resolve });
      if (!running) drain();
    });
    const persist = () => {
      const desired = { read_enabled: Boolean(readToggle.checked), write_enabled: Boolean(writeToggle.checked) };
      const confirmImpl = dependencies.confirm || globalThis.confirm;
      if (!desired.read_enabled && settings.read_enabled) {
        if (!confirmImpl || !confirmImpl('停用全局读取会立即阻止 AI 读取工具。确认停用？')) {
          applySnapshot(settings);
          return Promise.resolve();
        }
      }
      if (desired.write_enabled && !settings.write_enabled) {
        if (!confirmImpl || !confirmImpl('启用全局写工具会允许经确认的 AI 操作。确认启用？')) {
          applySnapshot(settings);
          return Promise.resolve();
        }
      }
      return enqueue(desired);
    };
    readToggle.addEventListener('change', persist);
    writeToggle.addEventListener('change', persist);
    return settings;
  };

  const loadAudits = (filters = {}, dependencies = {}) => {
    const params = new URLSearchParams();
    ['user_id', 'tool', 'action', 'resource', 'result', 'from', 'to'].forEach((key) => {
      let value = String(filters[key] ?? '').trim();
      if ((key === 'from' || key === 'to') && value && !/(?:Z|[+-]\d\d:\d\d)$/.test(value)) {
        const parsed = new Date(value);
        if (!Number.isNaN(parsed.getTime())) value = parsed.toISOString();
      }
      if (value) params.set(key, value);
    });
    const suffix = params.toString();
    return requestJSON(`/admin/api/ai-tool-audits${suffix ? `?${suffix}` : ''}`, undefined, dependencies);
  };

  const renderAudits = (container, rows, dependencies = {}) => {
    const documentRef = dependencies.document || container.ownerDocument;
    container.replaceChildren();
    if (!Array.isArray(rows) || rows.length === 0) {
      appendText(container, 'p', '暂无审计记录', 'py-10 text-center text-sm text-gray-500');
      return;
    }
    rows.forEach((row) => {
      const item = documentRef.createElement('div');
      item.className = 'grid grid-cols-1 gap-2 border-b border-gray-200 py-3 text-xs sm:grid-cols-2 lg:grid-cols-4';
      [
        ['时间', row.created_at], ['用户', row.user_id], ['工具', `${row.tool_key} v${row.tool_version}`],
        ['动作', row.operation_type], ['资源', `${row.resource_type || '-'} / ${row.resource_id || '-'}`],
        ['结果', row.execution_status], ['策略', row.policy_decision], ['引用', row.result_reference || row.error_code || '-'],
      ].forEach(([label, value]) => appendText(item, 'div', `${label}: ${value}`, 'break-words text-gray-700'));
      container.appendChild(item);
    });
  };

  const renderVersionForm = (container, tool, dependencies = {}) => {
    const documentRef = dependencies.document || container.ownerDocument;
    container.replaceChildren();
    const active = tool.active_version || (tool.pending_versions || [])[0] || {};
    const fields = [
      ['implementation_key', '实现映射', active.implementation_key || tool.logical_key, 'text'],
      ['operation_type', '操作类型', active.operation_type || 'read', 'text'],
      ['risk_level', '风险等级', active.risk_level || 'normal', 'text'],
      ['required_permissions', '所需权限 JSON', jsonText(active.required_permissions || []), 'text'],
      ['input_schema', '输入 Schema', jsonText(active.input_schema || { type: 'object' }), 'textarea'],
      ['parameter_policy', '参数策略', jsonText(active.parameter_policy || { allowed: [], required: [] }), 'textarea'],
      ['output_policy', '输出白名单', jsonText(active.output_policy || { allow: [] }), 'textarea'],
    ];
    fields.forEach(([name, label, value, kind]) => {
      const wrapper = documentRef.createElement('label');
      wrapper.className = 'block';
      appendText(wrapper, 'span', label, 'mb-1 block text-xs font-medium text-gray-700');
      let input;
      if (name === 'operation_type' || name === 'risk_level') {
        input = documentRef.createElement('select');
        const values = name === 'operation_type' ? ['read', 'write'] : ['normal', 'sensitive', 'high'];
        values.forEach((optionValue) => {
          const option = documentRef.createElement('option');
          option.value = optionValue;
          option.textContent = optionValue;
          option.selected = optionValue === value;
          input.appendChild(option);
        });
      } else {
        input = documentRef.createElement(kind === 'textarea' ? 'textarea' : 'input');
      }
      input.name = name;
      input.value = value;
      if (name === 'implementation_key') input.readOnly = true;
      input.className = kind === 'textarea' ? 'h-28 w-full overflow-auto border border-gray-300 p-2 font-mono text-xs' : 'w-full border border-gray-300 px-3 py-2 text-sm';
      wrapper.appendChild(input);
      container.appendChild(wrapper);
    });
    const confirmLabel = documentRef.createElement('label');
    confirmLabel.className = 'flex items-center gap-2 text-sm text-gray-700';
    const confirmation = documentRef.createElement('input');
    confirmation.type = 'checkbox';
    confirmation.name = 'confirmation_required';
    confirmation.checked = Boolean(active.confirmation_required);
    confirmLabel.appendChild(confirmation);
    appendText(confirmLabel, 'span', '执行前必须确认');
    container.appendChild(confirmLabel);
    const submit = iconButton(documentRef, 'save', '提交候选版本', 'h-10 w-10 border border-blue-300 text-blue-700 hover:bg-blue-50');
    submit.type = 'submit';
    container.appendChild(submit);
    container.dataset.toolId = String(tool.id);
  };

  const mount = async (documentRef, dependencies = {}) => {
    const list = documentRef.getElementById('aiToolGovernanceList');
    if (!list) return;
    const status = documentRef.getElementById('aiToolStatusFilter');
    const auditList = documentRef.getElementById('aiToolAuditList');
    const versionForm = documentRef.getElementById('aiToolVersionForm');
    const statusMessage = documentRef.getElementById('aiToolGovernanceStatus');
    const auditStatus = documentRef.getElementById('aiToolAuditStatus');
    const governanceButton = documentRef.getElementById('aiToolGovernanceViewButton');
    const auditButton = documentRef.getElementById('aiToolAuditViewButton');
    const governanceView = documentRef.getElementById('aiToolGovernanceView');
    const auditView = documentRef.getElementById('aiToolAuditView');
    const announce = dependencies.announce || ((message) => { if (statusMessage) statusMessage.textContent = message; });
    const deps = { ...dependencies, announce, document: documentRef };
    let selectedToolID = '';
    const selectTool = (tool) => {
      selectedToolID = String(tool.id);
      if (versionForm) renderVersionForm(versionForm, tool, deps);
      if (statusMessage) statusMessage.textContent = `正在为 ${tool.logical_key} 新建候选版本`;
    };
    const reload = async () => {
      try {
        const suffix = status && status.value ? `?status=${encodeURIComponent(status.value)}` : '';
        const tools = await requestJSON(`/admin/api/ai-tools${suffix}`, undefined, deps);
        renderTools(list, tools, { ...deps, reload, selectTool });
        const selected = tools.find((tool) => String(tool.id) === selectedToolID) || tools[0];
        if (selected) selectTool(selected);
      } catch (err) {
        announce(err.message || '加载 AI 工具失败');
      }
    };
    if (status) status.addEventListener('change', reload);
    try {
      await bindSettings({
        readToggle: documentRef.getElementById('aiToolReadEnabled'),
        writeToggle: documentRef.getElementById('aiToolWriteEnabled'),
      }, deps);
    } catch (err) {
      announce(err.message || '加载 AI 工具开关失败');
    }
    if (versionForm) {
      versionForm.addEventListener('submit', async (event) => {
        event.preventDefault();
        const values = Object.fromEntries(new FormData(versionForm).entries());
        try {
          const request = {
            implementation_key: values.implementation_key,
            operation_type: values.operation_type,
            risk_level: values.risk_level,
            required_permissions: JSON.parse(values.required_permissions),
            input_schema: JSON.parse(values.input_schema),
            parameter_policy: JSON.parse(values.parameter_policy),
            output_policy: JSON.parse(values.output_policy),
            confirmation_required: values.confirmation_required === 'on',
          };
          await requestJSON(`/admin/api/ai-tools/${encodeURIComponent(versionForm.dataset.toolId)}/versions`, {
            method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(request),
          }, deps);
          if (statusMessage) statusMessage.textContent = '候选版本已提交审核';
          await reload();
        } catch (_) {
          if (statusMessage) statusMessage.textContent = '候选版本提交失败，请检查填写内容。';
        }
      });
    }
    await reload();
    const auditForm = documentRef.getElementById('aiToolAuditFilters');
    const refreshAudits = async () => {
      try {
        const filters = {};
        if (auditForm) new FormData(auditForm).forEach((value, key) => { filters[key] = value; });
        renderAudits(auditList, await loadAudits(filters, deps), deps);
        if (auditStatus) auditStatus.textContent = '';
      } catch (err) {
        if (auditStatus) auditStatus.textContent = err.message || '加载 AI 审计失败';
      }
    };
    if (auditForm) auditForm.addEventListener('submit', async (event) => { event.preventDefault(); await refreshAudits(); });
    const showGovernance = () => {
      if (governanceView) governanceView.classList.remove('hidden');
      if (auditView) auditView.classList.add('hidden');
      if (governanceButton) {
        governanceButton.setAttribute('aria-selected', 'true');
        governanceButton.classList.add('border-blue-600', 'text-gray-900');
        governanceButton.classList.remove('border-transparent', 'text-gray-700');
      }
      if (auditButton) {
        auditButton.setAttribute('aria-selected', 'false');
        auditButton.classList.remove('border-blue-600', 'text-gray-900');
        auditButton.classList.add('border-transparent', 'text-gray-700');
      }
    };
    const showAudit = async () => {
      if (governanceView) governanceView.classList.add('hidden');
      if (auditView) auditView.classList.remove('hidden');
      if (governanceButton) {
        governanceButton.setAttribute('aria-selected', 'false');
        governanceButton.classList.remove('border-blue-600', 'text-gray-900');
        governanceButton.classList.add('border-transparent', 'text-gray-700');
      }
      if (auditButton) {
        auditButton.setAttribute('aria-selected', 'true');
        auditButton.classList.add('border-blue-600', 'text-gray-900');
        auditButton.classList.remove('border-transparent', 'text-gray-700');
      }
      await refreshAudits();
    };
    if (governanceButton) governanceButton.addEventListener('click', showGovernance);
    if (auditButton) auditButton.addEventListener('click', showAudit);
    showGovernance();
  };

  return { renderTools, approveVersion, rejectVersion, setToolEnabled, bindSettings, loadAudits, renderAudits, renderVersionForm, mount };
})();

(() => {
  const page = document.body.dataset.page;
  if (page !== 'admin-knowledge-base') {
    return;
  }

  // 简单的HTML转义函数，避免未定义报错
  const escapeHtml = (text) => {
    if (!text) return '';
    const div = document.createElement('div');
    div.textContent = text;
    return div.innerHTML;
  };

  // 选项卡切换功能
  const tabButtons = document.querySelectorAll('.tab-button');
  const tabPanels = document.querySelectorAll('.tab-panel');

  const switchTab = (tabName) => {
    tabButtons.forEach(btn => {
      if (btn.dataset.tab === tabName) {
        btn.classList.add('border-blue-500', 'text-blue-600');
        btn.classList.remove('border-transparent', 'text-gray-500');
      } else {
        btn.classList.remove('border-blue-500', 'text-blue-600');
        btn.classList.add('border-transparent', 'text-gray-500');
      }
    });

    tabPanels.forEach(panel => {
      if (panel.id === `${tabName}-panel`) {
        panel.classList.remove('hidden');
      } else {
        panel.classList.add('hidden');
      }
    });
  };

  tabButtons.forEach(btn => {
    btn.addEventListener('click', () => {
      switchTab(btn.dataset.tab);
    });
  });

  // AI配置功能
  const aiConfigForm = document.getElementById('aiConfigForm');
  const aiConfigSave = document.getElementById('aiConfigSave');
  const aiConfigError = document.getElementById('aiConfigError');
  const aiConfigSuccess = document.getElementById('aiConfigSuccess');

  // 加载现有配置
  const loadAIConfig = async () => {
    try {
      const resp = await fetch('/admin/api/ai-config');
      const data = await resp.json();
      if (data.code === 0 && data.data) {
        const cfg = data.data;
        // LLM
        document.getElementById('aiLlmBaseUrl').value = (cfg.llm && cfg.llm.base_url) || '';
        document.getElementById('aiLlmApiKey').value = (cfg.llm && cfg.llm.api_key) || '';
        document.getElementById('aiLlmModel').value = (cfg.llm && cfg.llm.model) || '';
        // Intent
        document.getElementById('aiIntentBaseUrl').value = (cfg.intent && cfg.intent.base_url) || '';
        document.getElementById('aiIntentApiKey').value = (cfg.intent && cfg.intent.api_key) || '';
        document.getElementById('aiIntentModel').value = (cfg.intent && cfg.intent.model) || '';
        // Vector
        document.getElementById('aiVectorBaseUrl').value = (cfg.vector && cfg.vector.base_url) || '';
        document.getElementById('aiVectorApiKey').value = (cfg.vector && cfg.vector.api_key) || '';
        document.getElementById('aiVectorModel').value = (cfg.vector && cfg.vector.model) || '';
        // Shared
        document.getElementById('aiEmbeddingType').value = cfg.embedding_type || 'local';
        document.getElementById('aiTimeout').value = cfg.timeout_seconds || '';
        document.getElementById('aiMaxContext').value = cfg.max_context || '';
        document.getElementById('aiEnableVector').checked = cfg.enable_vector || false;
        document.getElementById('aiAllowAllData').checked = cfg.allow_all_data || false;
      }
    } catch (err) {
      console.error('加载AI配置失败:', err);
    }
  };

  // 显示错误信息
  const showError = (message) => {
    if (aiConfigError) {
      aiConfigError.textContent = message;
      aiConfigError.classList.remove('hidden');
      setTimeout(() => {
        aiConfigError.classList.add('hidden');
      }, 5000);
    }
  };

  // 显示成功信息
  const showSuccess = (message) => {
    if (aiConfigSuccess) {
      aiConfigSuccess.textContent = message;
      aiConfigSuccess.classList.remove('hidden');
      setTimeout(() => {
        aiConfigSuccess.classList.add('hidden');
      }, 3000);
    }
  };

  // 测试单个AI接口连接
  const testAIEndpoint = async (type, btn) => {
    if (!btn) return;
    const origText = btn.textContent;
    btn.disabled = true;
    btn.textContent = '测试中...';
    btn.classList.add('opacity-60');

    const idMap = {
      llm:    { base: 'aiLlmBaseUrl',    key: 'aiLlmApiKey',    model: 'aiLlmModel' },
      intent: { base: 'aiIntentBaseUrl',  key: 'aiIntentApiKey',  model: 'aiIntentModel' },
      vector: { base: 'aiVectorBaseUrl',  key: 'aiVectorApiKey',  model: 'aiVectorModel' },
    };
    const ids = idMap[type];
    if (!ids) { btn.disabled = false; btn.textContent = origText; btn.classList.remove('opacity-60'); return; }

    const baseUrl = document.getElementById(ids.base).value.trim();
    const apiKey  = document.getElementById(ids.key).value.trim();
    const model   = document.getElementById(ids.model).value.trim();

    if (!baseUrl || !model) {
      showError('Base URL 和模型为必填项');
      btn.disabled = false; btn.textContent = origText; btn.classList.remove('opacity-60');
      return;
    }

    try {
      const resp = await fetch('/admin/api/ai-config/test', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ type, base_url: baseUrl, api_key: apiKey, model }),
      });
      const data = await resp.json();
      if (data.code === 0) {
        showSuccess(data.message || '连接测试成功！');
      } else {
        showError(data.message || '连接测试失败');
      }
    } catch (err) {
      showError('连接测试失败：' + err.message);
    } finally {
      btn.disabled = false;
      btn.textContent = origText;
      btn.classList.remove('opacity-60');
    }
  };

  // 保存AI配置
  const saveAIConfig = async (e) => {
    e.preventDefault();

    if (!aiConfigSave) return;

    aiConfigSave.disabled = true;
    aiConfigSave.textContent = '保存中...';
    aiConfigSave.classList.add('opacity-60');

    try {
      const cfg = {
        llm: {
          base_url: document.getElementById('aiLlmBaseUrl').value,
          api_key:  document.getElementById('aiLlmApiKey').value,
          model:    document.getElementById('aiLlmModel').value,
        },
        intent: {
          base_url: document.getElementById('aiIntentBaseUrl').value,
          api_key:  document.getElementById('aiIntentApiKey').value,
          model:    document.getElementById('aiIntentModel').value,
        },
        vector: {
          base_url: document.getElementById('aiVectorBaseUrl').value,
          api_key:  document.getElementById('aiVectorApiKey').value,
          model:    document.getElementById('aiVectorModel').value,
        },
        embedding_type:  document.getElementById('aiEmbeddingType').value || 'local',
        timeout_seconds: parseInt(document.getElementById('aiTimeout').value) || 15,
        max_context:     parseInt(document.getElementById('aiMaxContext').value) || 6,
        enable_vector:   document.getElementById('aiEnableVector').checked,
        allow_all_data:  document.getElementById('aiAllowAllData').checked,
      };

      const resp = await fetch('/admin/api/ai-config', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(cfg),
      });

      const data = await resp.json();
      if (data.code === 0) {
        showSuccess('配置保存成功！');
      } else {
        showError(data.message || '配置保存失败');
      }
    } catch (err) {
      showError('配置保存失败：' + err.message);
    } finally {
      aiConfigSave.disabled = false;
      aiConfigSave.textContent = '保存配置';
      aiConfigSave.classList.remove('opacity-60');
    }
  };

  // 绑定测试按钮事件
  document.querySelectorAll('.ai-test-btn').forEach(btn => {
    btn.addEventListener('click', () => {
      testAIEndpoint(btn.dataset.testType, btn);
    });
  });

  if (aiConfigForm) {
    aiConfigForm.addEventListener('submit', saveAIConfig);
  }

  // 知识库功能
  const knowledgeForm = document.getElementById('knowledgeForm');
  const knowledgeFormTitle = document.getElementById('knowledgeFormTitle');
  const knowledgeFormBadge = document.getElementById('knowledgeFormBadge');
  const knowledgeFormError = document.getElementById('knowledgeFormError');
  const knowledgeFormSuccess = document.getElementById('knowledgeFormSuccess');
  const knowledgeTableBody = document.getElementById('knowledgeTableBody');
  const knowledgeCount = document.getElementById('knowledgeCount');
  const knowledgeSearch = document.getElementById('knowledgeSearch');
  const knowledgeSearchBtn = document.getElementById('knowledgeSearchBtn');
  const knowledgeRefreshBtn = document.getElementById('knowledgeRefreshBtn');
  const knowledgeFormReset = document.getElementById('knowledgeFormReset');
  const knowledgeFormSubmit = document.getElementById('knowledgeFormSubmit');
  const knowledgeFormCancel = document.getElementById('knowledgeFormCancel');

  // 工具API管理
  const toolForm = document.getElementById('toolForm');
  const toolFormTitle = document.getElementById('toolFormTitle');
  const toolFormBadge = document.getElementById('toolFormBadge');
  const toolFormError = document.getElementById('toolFormError');
  const toolFormSuccess = document.getElementById('toolFormSuccess');
  const toolTableBody = document.getElementById('toolTableBody');
  const toolCount = document.getElementById('toolCount');
  const toolSearch = document.getElementById('toolSearch');
  const toolSearchBtn = document.getElementById('toolSearchBtn');
  const toolRefreshBtn = document.getElementById('toolRefreshBtn');
  const toolFormReset = document.getElementById('toolFormReset');
  const toolFormSubmit = document.getElementById('toolFormSubmit');
  const toolFormCancel = document.getElementById('toolFormCancel');

  let editingToolId = null;
  const toolMap = new Map();

  let editingId = null;

  // 显示错误信息
  const showKnowledgeError = (message) => {
    if (knowledgeFormError) {
      knowledgeFormError.textContent = message;
      knowledgeFormError.classList.remove('hidden');
      setTimeout(() => {
        knowledgeFormError.classList.add('hidden');
      }, 5000);
    }
  };

  // 显示成功信息
  const showKnowledgeSuccess = (message) => {
    if (knowledgeFormSuccess) {
      knowledgeFormSuccess.textContent = message;
      knowledgeFormSuccess.classList.remove('hidden');
      setTimeout(() => {
        knowledgeFormSuccess.classList.add('hidden');
      }, 3000);
    }
  };

  // 重置表单
  const resetForm = () => {
    knowledgeForm.reset();
    editingId = null;
    knowledgeFormTitle.textContent = '新增知识条目';
    knowledgeFormBadge.classList.add('hidden');
  };

  const resetToolForm = () => {
    if (!toolForm) return;
    toolForm.reset();
    editingToolId = null;
    toolFormTitle.textContent = '新增工具';
    toolFormBadge.classList.add('hidden');
  };

  const showToolError = (message) => {
    if (toolFormError) {
      toolFormError.textContent = message;
      toolFormError.classList.remove('hidden');
      setTimeout(() => {
        toolFormError.classList.add('hidden');
      }, 5000);
    }
  };

  const showToolSuccess = (message) => {
    if (toolFormSuccess) {
      toolFormSuccess.textContent = message;
      toolFormSuccess.classList.remove('hidden');
      setTimeout(() => {
        toolFormSuccess.classList.add('hidden');
      }, 3000);
    }
  };

  const renderToolTable = (items) => {
    if (!toolTableBody) return;
    toolMap.clear();
    if (!Array.isArray(items) || items.length === 0) {
      toolTableBody.innerHTML = '<tr><td colspan="4" class="px-4 py-8 text-center text-gray-500 text-sm">暂无工具</td></tr>';
      if (toolCount) toolCount.textContent = '0';
      return;
    }
    if (toolCount) toolCount.textContent = String(items.length);
    toolTableBody.innerHTML = items.map(tool => {
      toolMap.set(tool.id, tool);
      const statusBadge = tool.enabled ? '<span class="text-xs px-2 py-1 rounded-full bg-green-100 text-green-700">启用</span>' : '<span class="text-xs px-2 py-1 rounded-full bg-gray-100 text-gray-500">停用</span>';
      return `
        <tr>
          <td class="px-4 py-3">
            <div class="text-sm font-medium text-gray-900">${escapeHtml(tool.title || '')}</div>
            <div class="text-xs text-gray-500">${escapeHtml(tool.name || '')}</div>
          </td>
          <td class="px-4 py-3 text-sm text-gray-700">
            <div class="font-medium">${escapeHtml(tool.method || '')}</div>
            <div class="text-xs text-gray-500">${escapeHtml(tool.endpoint || '')}</div>
          </td>
          <td class="px-4 py-3">${statusBadge}</td>
          <td class="px-4 py-3 text-right text-sm">
            <button class="tool-edit text-blue-600 hover:text-blue-800" data-id="${tool.id}">编辑</button>
            <button class="tool-delete ml-3 text-red-600 hover:text-red-800" data-id="${tool.id}">删除</button>
          </td>
        </tr>
      `;
    }).join('');
  };

  const loadToolDefinitions = async (keyword = '') => {
    if (!toolTableBody) return;
    toolTableBody.innerHTML = '<tr><td colspan="4" class="px-4 py-8 text-center text-gray-500 text-sm">正在加载...</td></tr>';
    try {
      const params = new URLSearchParams();
      if (keyword) params.set('keyword', keyword);
      const resp = await fetch(`/admin/api/tool-definitions?${params.toString()}`);
      const data = await resp.json();
      if (data.code === 0 && data.data) {
        renderToolTable(data.data);
      } else {
        renderToolTable([]);
      }
    } catch (err) {
      showToolError('加载工具失败：' + err.message);
    }
  };

  const saveToolDefinition = async (e) => {
    e.preventDefault();
    if (!toolFormSubmit) return;
    toolFormSubmit.disabled = true;
    toolFormSubmit.textContent = '保存中...';
    toolFormSubmit.classList.add('opacity-60');
    try {
      const payload = {
        id: editingToolId || 0,
        name: document.getElementById('toolName').value.trim(),
        title: document.getElementById('toolTitle').value.trim(),
        endpoint: document.getElementById('toolEndpoint').value.trim(),
        method: document.getElementById('toolMethod').value.trim(),
        description: document.getElementById('toolDescription').value.trim(),
        params_schema: document.getElementById('toolParams').value.trim(),
        response_schema: document.getElementById('toolResponse').value.trim(),
        tags: document.getElementById('toolTags').value.trim(),
        enabled: document.getElementById('toolEnabled').checked,
      };
      const url = editingToolId ? `/admin/api/tool-definitions/${editingToolId}` : '/admin/api/tool-definitions';
      const method = editingToolId ? 'PUT' : 'POST';
      const resp = await fetch(url, {
        method,
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload),
      });
      const data = await resp.json();
      if (data.code === 0) {
        showToolSuccess('保存成功');
        resetToolForm();
        loadToolDefinitions(toolSearch ? toolSearch.value.trim() : '');
      } else {
        showToolError(data.message || '保存失败');
      }
    } catch (err) {
      showToolError('保存失败：' + err.message);
    } finally {
      toolFormSubmit.disabled = false;
      toolFormSubmit.textContent = '保存';
      toolFormSubmit.classList.remove('opacity-60');
    }
  };

  const refreshToolVectors = async () => {
    if (!toolRefreshBtn) return;
    toolRefreshBtn.disabled = true;
    try {
      const resp = await fetch('/admin/api/tool-definitions/refresh', { method: 'POST' });
      const data = await resp.json();
      if (data.code === 0) {
        showToolSuccess('向量刷新完成');
      } else {
        showToolError(data.message || '刷新失败');
      }
    } catch (err) {
      showToolError('刷新失败：' + err.message);
    } finally {
      toolRefreshBtn.disabled = false;
    }
  };

  const deleteToolDefinition = async (id) => {
    if (!id) return;
    if (!confirm('确定删除该工具吗？')) return;
    try {
      const resp = await fetch(`/admin/api/tool-definitions/${id}`, { method: 'DELETE' });
      const data = await resp.json();
      if (data.code === 0) {
        showToolSuccess('删除成功');
        loadToolDefinitions(toolSearch ? toolSearch.value.trim() : '');
      } else {
        showToolError(data.message || '删除失败');
      }
    } catch (err) {
      showToolError('删除失败：' + err.message);
    }
  };

  // 渲染知识条目表格
  const renderKnowledgeTable = (entries) => {
    if (!knowledgeTableBody) return;

    if (!entries || entries.length === 0) {
      knowledgeTableBody.innerHTML = '<tr><td colspan="4" class="px-4 py-8 text-center text-gray-500 text-sm">暂无数据</td></tr>';
      if (knowledgeCount) knowledgeCount.textContent = '0';
      return;
    }

    if (knowledgeCount) knowledgeCount.textContent = entries.length;

    const template = document.getElementById('knowledgeRowTemplate');
    if (!template) return;

    knowledgeTableBody.innerHTML = '';
    entries.forEach((entry, index) => {
      const row = template.content.cloneNode(true).querySelector('tr');
      
      // 设置字段值
      const titleField = row.querySelector('[data-field="title"]');
      const contentField = row.querySelector('[data-field="content"]');
      const tagsField = row.querySelector('[data-field="tags"]');
      const updatedField = row.querySelector('[data-field="updated"]');

      if (titleField) titleField.textContent = typeof entry.title === 'string' ? entry.title : '';
      if (contentField) contentField.textContent = typeof entry.content === 'string' ? entry.content : '';
      if (updatedField) updatedField.textContent = entry.updated_at ? new Date(entry.updated_at).toLocaleString() : '';

      // 渲染标签
      if (tagsField) {
        if (entry.tags && typeof entry.tags === 'string') {
          const tags = entry.tags.split(',').map(tag => tag.trim()).filter(tag => tag);
          tagsField.innerHTML = tags.map(tag => `<span class="inline-block px-2 py-1 text-xs bg-blue-100 text-blue-700 rounded-full">${escapeHtml(tag)}</span>`).join('');
        } else {
          tagsField.innerHTML = '';
        }
      }

      // 绑定操作按钮
      const editBtn = row.querySelector('[data-action="edit"]');
      const deleteBtn = row.querySelector('[data-action="delete"]');

      if (editBtn) {
        editBtn.addEventListener('click', () => {
          editingId = entry.id;
          document.getElementById('knowledgeTitle').value = typeof entry.title === 'string' ? entry.title : '';
          document.getElementById('knowledgeTags').value = typeof entry.tags === 'string' ? entry.tags : '';
          document.getElementById('knowledgeContent').value = typeof entry.content === 'string' ? entry.content : '';
          knowledgeFormTitle.textContent = '编辑知识条目';
          knowledgeFormBadge.classList.remove('hidden');
        });
      }

      if (deleteBtn) {
        deleteBtn.addEventListener('click', async () => {
          if (!confirm('确定要删除这条知识条目吗？')) return;

          try {
            const resp = await fetch(`/admin/api/knowledge-base/${entry.id}`, {
              method: 'DELETE'
            });
            const data = await resp.json();
            if (data.code === 0) {
              showKnowledgeSuccess('删除成功');
              loadKnowledgeList();
            } else {
              showKnowledgeError(data.message || '删除失败');
            }
          } catch (err) {
            showKnowledgeError('删除失败：' + err.message);
          }
        });
      }

      knowledgeTableBody.appendChild(row);
    });
  };

  // 加载知识库列表
  const loadKnowledgeList = async (keyword = '') => {
    try {
      const url = keyword ? `/admin/api/knowledge-base?keyword=${encodeURIComponent(keyword)}` : '/admin/api/knowledge-base';
      const resp = await fetch(url);
      const data = await resp.json();
      if (data.code === 0) {
        renderKnowledgeTable(data.data || []);
      } else {
        showKnowledgeError(data.message || '加载失败');
      }
    } catch (err) {
      showKnowledgeError('加载失败：' + err.message);
    }
  };

  // 保存知识条目
  const saveKnowledge = async (e) => {
    e.preventDefault();

    const title = document.getElementById('knowledgeTitle').value.trim();
    const tags = document.getElementById('knowledgeTags').value.trim();
    const content = document.getElementById('knowledgeContent').value.trim();

    if (!title || !content) {
      showKnowledgeError('标题和内容为必填项');
      return;
    }

    const payload = {
      title,
      tags,
      content
    };

    if (editingId) {
      payload.id = editingId;
    }

    try {
      const resp = await fetch('/admin/api/knowledge-base', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json'
        },
        body: JSON.stringify(payload)
      });
      const data = await resp.json();
      if (data.code === 0) {
        showKnowledgeSuccess(editingId ? '更新成功' : '保存成功');
        resetForm();
        loadKnowledgeList();
      } else {
        showKnowledgeError(data.message || '保存失败');
      }
    } catch (err) {
      showKnowledgeError('保存失败：' + err.message);
    }
  };

  // 刷新向量
  const refreshVectors = async () => {
    if (!knowledgeRefreshBtn) return;

    knowledgeRefreshBtn.disabled = true;
    knowledgeRefreshBtn.textContent = '刷新中...';
    knowledgeRefreshBtn.classList.add('opacity-60');

    try {
      const resp = await fetch('/admin/api/knowledge-base/refresh', {
        method: 'POST'
      });
      const data = await resp.json();
      if (data.code === 0) {
        showKnowledgeSuccess(`向量刷新成功，更新了 ${data.data.updated || 0} 条记录`);
      } else {
        showKnowledgeError(data.message || '刷新失败');
      }
    } catch (err) {
      showKnowledgeError('刷新失败：' + err.message);
    } finally {
      knowledgeRefreshBtn.disabled = false;
      knowledgeRefreshBtn.textContent = '刷新向量';
      knowledgeRefreshBtn.classList.remove('opacity-60');
    }
  };

  // 搜索
  const searchKnowledge = () => {
    const keyword = knowledgeSearch ? knowledgeSearch.value.trim() : '';
    loadKnowledgeList(keyword);
  };

  // 绑定事件
  if (knowledgeForm) {
    knowledgeForm.addEventListener('submit', saveKnowledge);
  }

  if (knowledgeFormReset) {
    knowledgeFormReset.addEventListener('click', resetForm);
  }

  if (knowledgeFormCancel) {
    knowledgeFormCancel.addEventListener('click', resetForm);
  }

  if (toolFormReset) {
    toolFormReset.addEventListener('click', resetToolForm);
  }

  if (toolFormCancel) {
    toolFormCancel.addEventListener('click', resetToolForm);
  }

  if (toolForm) {
    toolForm.addEventListener('submit', saveToolDefinition);
  }

  if (toolSearchBtn) {
    toolSearchBtn.addEventListener('click', () => {
      loadToolDefinitions(toolSearch ? toolSearch.value.trim() : '');
    });
  }

  if (toolRefreshBtn) {
    toolRefreshBtn.addEventListener('click', refreshToolVectors);
  }

  if (toolTableBody) {
    toolTableBody.addEventListener('click', (e) => {
      const editBtn = e.target.closest('.tool-edit');
      const deleteBtn = e.target.closest('.tool-delete');
      if (editBtn) {
        const id = parseInt(editBtn.dataset.id, 10);
        if (!id) return;
        const tool = toolMap.get(id);
        if (!tool) return;
        editingToolId = tool.id;
        toolFormTitle.textContent = '编辑工具';
        toolFormBadge.classList.remove('hidden');
        document.getElementById('toolName').value = tool.name || '';
        document.getElementById('toolTitle').value = tool.title || '';
        document.getElementById('toolEndpoint').value = tool.endpoint || '';
        document.getElementById('toolMethod').value = tool.method || '';
        document.getElementById('toolDescription').value = tool.description || '';
        document.getElementById('toolParams').value = tool.params_schema || '';
        document.getElementById('toolResponse').value = tool.response_schema || '';
        document.getElementById('toolTags').value = tool.tags || '';
        document.getElementById('toolEnabled').checked = !!tool.enabled;
      }
      if (deleteBtn) {
        const id = parseInt(deleteBtn.dataset.id, 10);
        deleteToolDefinition(id);
      }
    });
  }

  if (knowledgeRefreshBtn) {
    knowledgeRefreshBtn.addEventListener('click', refreshVectors);
  }

  if (knowledgeSearchBtn) {
    knowledgeSearchBtn.addEventListener('click', searchKnowledge);
  }

  if (knowledgeSearch) {
    knowledgeSearch.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        searchKnowledge();
      }
    });
  }

  // 初始加载
  loadKnowledgeList();
  loadAIConfig();
  loadToolDefinitions();
  globalThis.AdminAIToolGovernance.mount(document).catch((err) => {
    console.error('加载 AI 工具治理失败:', err);
  });

  // ====== 向量数据库面板 ======
  const vectorSyncForm = document.getElementById('vectorSyncForm');
  const vectorSyncEnabled = document.getElementById('vectorSyncEnabled');
  const vectorSyncMode = document.getElementById('vectorSyncMode');
  const vectorSyncInterval = document.getElementById('vectorSyncInterval');
  const vectorSyncDailyTime = document.getElementById('vectorSyncDailyTime');
  const vectorSyncIntervalGroup = document.getElementById('vectorSyncIntervalGroup');
  const vectorSyncDailyGroup = document.getElementById('vectorSyncDailyGroup');
  const vectorSyncSave = document.getElementById('vectorSyncSave');
  const vectorSyncTrigger = document.getElementById('vectorSyncTrigger');
  const vectorSyncError = document.getElementById('vectorSyncError');
  const vectorSyncSuccess = document.getElementById('vectorSyncSuccess');
  const vectorLogRefresh = document.getElementById('vectorLogRefresh');
  const vectorCollectionModal = document.getElementById('vectorCollectionModal');
  const vectorCollectionTitle = document.getElementById('vectorCollectionTitle');
  const vectorCollectionSubtitle = document.getElementById('vectorCollectionSubtitle');
  const vectorCollectionList = document.getElementById('vectorCollectionList');
  const vectorCollectionQuery = document.getElementById('vectorCollectionQuery');
  const vectorCollectionSearch = document.getElementById('vectorCollectionSearch');
  const vectorCollectionClose = document.getElementById('vectorCollectionClose');

  const showVectorError = (msg) => {
    if (vectorSyncError) {
      vectorSyncError.textContent = msg;
      vectorSyncError.classList.remove('hidden');
      setTimeout(() => vectorSyncError.classList.add('hidden'), 5000);
    }
  };
  const showVectorSuccess = (msg) => {
    if (vectorSyncSuccess) {
      vectorSyncSuccess.textContent = msg;
      vectorSyncSuccess.classList.remove('hidden');
      setTimeout(() => vectorSyncSuccess.classList.add('hidden'), 3000);
    }
  };

  let activeCollection = null;
  let activeCollectionLabel = '';

  const openCollectionModal = (collection, label) => {
    if (!vectorCollectionModal) return;
    activeCollection = collection;
    activeCollectionLabel = label || collection;
    if (vectorCollectionTitle) vectorCollectionTitle.textContent = `${activeCollectionLabel} · 向量数据`;
    if (vectorCollectionSubtitle) vectorCollectionSubtitle.textContent = `集合: ${collection}`;
    if (vectorCollectionQuery) vectorCollectionQuery.value = '';
    vectorCollectionModal.classList.remove('hidden');
    loadCollectionDocs('');
  };

  const closeCollectionModal = () => {
    if (!vectorCollectionModal) return;
    vectorCollectionModal.classList.add('hidden');
  };

  const renderCollectionDocs = (items) => {
    if (!vectorCollectionList) return;
    if (!items || items.length === 0) {
      vectorCollectionList.innerHTML = '<div class="text-gray-500 text-center py-6">暂无数据</div>';
      return;
    }
    vectorCollectionList.innerHTML = items.map(item => {
      const meta = item.metadata || {};
      const metaText = Object.entries(meta)
        .map(([k, v]) => `${k}: ${v}`)
        .join(' · ');
      return `
        <div class="bg-gray-50 rounded-lg border border-gray-200 p-3">
          <div class="text-xs text-gray-400 mb-1">${metaText || ''}</div>
          <div class="text-sm text-gray-700 whitespace-pre-wrap break-all">${item.content || ''}</div>
        </div>
      `;
    }).join('');
  };

  const loadCollectionDocs = async (queryText) => {
    if (!activeCollection || !vectorCollectionList) return;
    vectorCollectionList.innerHTML = '<div class="text-gray-500 text-center py-6">加载中...</div>';
    const query = queryText || '';
    try {
      const resp = await fetch(`/admin/api/vector-collection?collection=${encodeURIComponent(activeCollection)}&query=${encodeURIComponent(query)}&limit=20`);
      const data = await resp.json();
      if (data.code === 0) {
        renderCollectionDocs(data.data || []);
      } else {
        vectorCollectionList.innerHTML = `<div class="text-red-500 text-center py-6">${data.message || '加载失败'}</div>`;
      }
    } catch (err) {
      vectorCollectionList.innerHTML = '<div class="text-red-500 text-center py-6">加载失败</div>';
    }
  };

  // 同步模式切换
  if (vectorSyncMode) {
    vectorSyncMode.addEventListener('change', () => {
      if (vectorSyncMode.value === 'daily') {
        if (vectorSyncIntervalGroup) vectorSyncIntervalGroup.classList.add('hidden');
        if (vectorSyncDailyGroup) vectorSyncDailyGroup.classList.remove('hidden');
      } else {
        if (vectorSyncIntervalGroup) vectorSyncIntervalGroup.classList.remove('hidden');
        if (vectorSyncDailyGroup) vectorSyncDailyGroup.classList.add('hidden');
      }
    });
  }

  // 加载向量数据库状态
  const loadChromemStatus = async () => {
    try {
      const resp = await fetch('/admin/api/chromem/status');
      const data = await resp.json();
      if (data.code === 0 && data.data) {
        const s = data.data;
        const statusEl = document.getElementById('vectorDbStatus');
        const pathEl = document.getElementById('vectorDbPath');
        const totalEl = document.getElementById('vectorDbTotal');
        if (statusEl) statusEl.textContent = s.status || '未知';
        if (pathEl) pathEl.textContent = s.path || '-';
        if (totalEl) totalEl.textContent = s.total_docs || 0;
        if (s.collections) {
          for (const [name, count] of Object.entries(s.collections)) {
            const el = document.getElementById(`col-${name}`);
            if (el) el.textContent = count;
          }
        }
      }
    } catch (err) {
      console.error('加载向量数据库状态失败:', err);
    }
  };

  // 加载同步设置
  const loadVectorSyncSettings = async () => {
    try {
      const resp = await fetch('/admin/api/vector-sync/settings');
      const data = await resp.json();
      if (data.code === 0 && data.data) {
        const s = data.data;
        if (vectorSyncEnabled) vectorSyncEnabled.checked = s.enabled;
        if (vectorSyncMode) {
          vectorSyncMode.value = s.mode || 'interval';
          vectorSyncMode.dispatchEvent(new Event('change'));
        }
        if (vectorSyncInterval) vectorSyncInterval.value = s.interval_minutes || 30;
        if (vectorSyncDailyTime) vectorSyncDailyTime.value = s.daily_time || '02:00';
        const syncChecks = {
          syncAssets: s.sync_assets,
          syncFlows: s.sync_flows,
          syncRepairs: s.sync_repairs,
          syncKnowledge: s.sync_knowledge,
          syncLogs: s.sync_logs,
          syncOperationLogs: s.sync_operation_logs,
          syncMessageQueue: s.sync_message_queue,
          syncInventory: s.sync_inventory,
          syncInventoryTasks: s.sync_inventory_tasks,
          syncToolDefs: s.sync_tool_definitions,
          syncAppSettings: s.sync_app_settings,
          syncSuppliers: s.sync_suppliers,
          syncDepartments: s.sync_departments,
          syncUsers: s.sync_users,
          syncUserRoles: s.sync_user_roles,
          syncAssetCategories: s.sync_asset_categories,
          syncWorkflows: s.sync_workflows,
          syncWorkflowSteps: s.sync_workflow_steps,
          syncWorkflowTemplates: s.sync_workflow_templates,
          syncAssetSnapshots: s.sync_asset_snapshots,
          syncReceiveEvents: s.sync_receive_events,
          syncReceiveBatches: s.sync_receive_batches,
          syncWecomSyncLogs: s.sync_wecom_sync_logs,
          syncWxUsers: s.sync_wx_users,
          syncWxMessages: s.sync_wx_messages,
          syncTodoSettings: s.sync_todo_settings,
          syncSessionTokens: s.sync_session_tokens,
          syncDeptManagers: s.sync_department_managers,
          syncDeptITEngineers: s.sync_department_it_engineers,
          syncVectorDocuments: s.sync_vector_documents
        };
        for (const [id, val] of Object.entries(syncChecks)) {
          const el = document.getElementById(id);
          if (el) el.checked = val !== false;
        }
      }
    } catch (err) {
      console.error('加载同步设置失败:', err);
    }
  };

  // 保存同步设置
  const saveVectorSyncSettings = async (e) => {
    e.preventDefault();
    if (vectorSyncSave) {
      vectorSyncSave.disabled = true;
      vectorSyncSave.textContent = '保存中...';
    }
    try {
      const payload = {
        enabled: vectorSyncEnabled ? vectorSyncEnabled.checked : false,
        mode: vectorSyncMode ? vectorSyncMode.value : 'interval',
        interval_minutes: vectorSyncInterval ? parseInt(vectorSyncInterval.value) || 30 : 30,
        daily_time: vectorSyncDailyTime ? vectorSyncDailyTime.value : '02:00',
        sync_assets: document.getElementById('syncAssets')?.checked !== false,
        sync_flows: document.getElementById('syncFlows')?.checked !== false,
        sync_repairs: document.getElementById('syncRepairs')?.checked !== false,
        sync_knowledge: document.getElementById('syncKnowledge')?.checked !== false,
        sync_logs: document.getElementById('syncLogs')?.checked !== false,
        sync_operation_logs: document.getElementById('syncOperationLogs')?.checked !== false,
        sync_message_queue: document.getElementById('syncMessageQueue')?.checked !== false,
        sync_inventory: document.getElementById('syncInventory')?.checked !== false,
        sync_inventory_tasks: document.getElementById('syncInventoryTasks')?.checked !== false,
        sync_tool_definitions: document.getElementById('syncToolDefs')?.checked !== false,
        sync_app_settings: document.getElementById('syncAppSettings')?.checked !== false,
        sync_suppliers: document.getElementById('syncSuppliers')?.checked !== false,
        sync_departments: document.getElementById('syncDepartments')?.checked !== false,
        sync_users: document.getElementById('syncUsers')?.checked !== false,
        sync_user_roles: document.getElementById('syncUserRoles')?.checked !== false,
        sync_asset_categories: document.getElementById('syncAssetCategories')?.checked !== false,
        sync_workflows: document.getElementById('syncWorkflows')?.checked !== false,
        sync_workflow_steps: document.getElementById('syncWorkflowSteps')?.checked !== false,
        sync_workflow_templates: document.getElementById('syncWorkflowTemplates')?.checked !== false,
        sync_asset_snapshots: document.getElementById('syncAssetSnapshots')?.checked !== false,
        sync_receive_events: document.getElementById('syncReceiveEvents')?.checked !== false,
        sync_receive_batches: document.getElementById('syncReceiveBatches')?.checked !== false,
        sync_wecom_sync_logs: document.getElementById('syncWecomSyncLogs')?.checked !== false,
        sync_wx_users: document.getElementById('syncWxUsers')?.checked !== false,
        sync_wx_messages: document.getElementById('syncWxMessages')?.checked !== false,
        sync_todo_settings: document.getElementById('syncTodoSettings')?.checked !== false,
        sync_session_tokens: document.getElementById('syncSessionTokens')?.checked !== false,
        sync_department_managers: document.getElementById('syncDeptManagers')?.checked !== false,
        sync_department_it_engineers: document.getElementById('syncDeptITEngineers')?.checked !== false,
        sync_vector_documents: document.getElementById('syncVectorDocuments')?.checked !== false
      };
      const resp = await fetch('/admin/api/vector-sync/settings', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(payload)
      });
      const data = await resp.json();
      if (data.code === 0) {
        showVectorSuccess('同步设置保存成功');
      } else {
        showVectorError(data.message || '保存失败');
      }
    } catch (err) {
      showVectorError('保存失败：' + err.message);
    } finally {
      if (vectorSyncSave) {
        vectorSyncSave.disabled = false;
        vectorSyncSave.textContent = '保存设置';
      }
    }
  };

  // 立即同步
  const triggerVectorSync = async () => {
    if (vectorSyncTrigger) {
      vectorSyncTrigger.disabled = true;
      vectorSyncTrigger.textContent = '同步中...';
      vectorSyncTrigger.classList.add('opacity-60');
    }
    try {
      const resp = await fetch('/admin/api/vector-sync/trigger', { method: 'POST' });
      const data = await resp.json();
      if (data.code === 0) {
        showVectorSuccess('同步完成');
        loadChromemStatus();
        loadVectorLogs();
      } else {
        showVectorError(data.message || '同步失败');
      }
    } catch (err) {
      showVectorError('同步失败：' + err.message);
    } finally {
      if (vectorSyncTrigger) {
        vectorSyncTrigger.disabled = false;
        vectorSyncTrigger.textContent = '立即同步';
        vectorSyncTrigger.classList.remove('opacity-60');
      }
    }
  };

  // 加载日志
  const loadVectorLogs = async () => {
    const logList = document.getElementById('vectorLogList');
    if (!logList) return;
    try {
      const resp = await fetch('/admin/api/vector-logs?query=');
      const data = await resp.json();
      if (data.code === 0 && data.data && data.data.length > 0) {
        logList.innerHTML = data.data.map(log => {
          const content = escapeHTML(log.content || '');
          const meta = log.metadata || {};
          return `<div class="bg-white rounded-lg p-3 border border-gray-200">
            <div class="text-xs text-gray-400 mb-1">${escapeHTML(meta.timestamp || '')} · ${escapeHTML(meta.category || '')}</div>
            <div class="text-sm text-gray-700">${content}</div>
          </div>`;
        }).join('');
      } else {
        logList.innerHTML = '<p class="text-gray-500 text-center py-4">暂无日志</p>';
      }
    } catch (err) {
      logList.innerHTML = '<p class="text-red-500 text-center py-4">加载日志失败</p>';
    }
  };

  // 绑定向量数据库事件
  if (vectorSyncForm) {
    vectorSyncForm.addEventListener('submit', saveVectorSyncSettings);
  }
  if (vectorSyncTrigger) {
    vectorSyncTrigger.addEventListener('click', triggerVectorSync);
  }
  if (vectorLogRefresh) {
    vectorLogRefresh.addEventListener('click', loadVectorLogs);
  }
  document.querySelectorAll('.vector-collection-card').forEach(card => {
    card.addEventListener('click', () => {
      const collection = card.dataset.collection;
      const label = card.dataset.label;
      openCollectionModal(collection, label);
    });
  });
  if (vectorCollectionSearch) {
    vectorCollectionSearch.addEventListener('click', () => {
      loadCollectionDocs(vectorCollectionQuery ? vectorCollectionQuery.value.trim() : '');
    });
  }
  if (vectorCollectionQuery) {
    vectorCollectionQuery.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') {
        e.preventDefault();
        loadCollectionDocs(vectorCollectionQuery.value.trim());
      }
    });
  }
  if (vectorCollectionClose) {
    vectorCollectionClose.addEventListener('click', closeCollectionModal);
  }
  if (vectorCollectionModal) {
    const overlay = vectorCollectionModal.querySelector('[data-modal-overlay]');
    if (overlay) overlay.addEventListener('click', closeCollectionModal);
  }

  // 监听tab切换，切到向量数据库tab时加载数据
  tabButtons.forEach(btn => {
    btn.addEventListener('click', () => {
      if (btn.dataset.tab === 'vector-db') {
        loadChromemStatus();
        loadVectorSyncSettings();
        loadVectorLogs();
      }
    });
  });
})();
