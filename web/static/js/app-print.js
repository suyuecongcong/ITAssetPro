// 打印页初始化


function initPrintPage() {
  const tabButtons = qsa('[data-print-tab]');
  const panelLabel = qs('#panelLabel');
  const panelAcceptance = qs('#panelAcceptance');
  const panelOutbound = qs('#panelOutbound');
  const panelChange = qs('#panelChange');
  const refreshBtn = qs('#acceptPrintRefresh');
  // 标签打印元素
  const labelStatusButtons = qsa('[data-label-status]');
  const labelTableBody = qs('#labelTable');
  const labelTotalEl = qs('#labelTotal');
  const labelPageEl = qs('#labelPage');
  const labelTotalPagesEl = qs('#labelTotalPages');
  const labelPrevBtn = qs('#labelPrev');
  const labelNextBtn = qs('#labelNext');
  const labelKeywordInput = qs('#labelKeyword');
  const labelSearchBtn = qs('#labelSearch');
  const labelCheckAll = qs('#labelCheckAll');
  const labelPrintBtn = qs('#labelPrint');
  const labelModal = qs('#labelPreviewModal');
  const labelModalClose = qs('#labelPreviewClose');
  const labelModalCloseFooter = qs('#labelPreviewCloseFooter');
  const labelModalError = qs('#labelPreviewError');
  const labelModalLoading = qs('#labelPreviewLoading');
  const labelModalFrameWrap = qs('#labelPreviewFrameWrap');
  const labelModalFrame = qs('#labelPreviewFrame');
  const labelModalDownload = qs('#labelPreviewDownload');
  const statusButtons = qsa('[data-accept-status]');
  const tableBody = qs('#acceptTable');
  const totalEl = qs('#acceptTotal');
  const pageEl = qs('#acceptPage');
  const totalPagesEl = qs('#acceptTotalPages');
  const prevBtn = qs('#acceptPrev');
  const nextBtn = qs('#acceptNext');
  const keywordInput = qs('#acceptKeyword');
  const startInput = qs('#acceptStart');
  const endInput = qs('#acceptEnd');
  const searchBtn = qs('#acceptSearch');
  const checkAll = qs('#acceptCheckAll');
  const printBtn = qs('#acceptPrint');
  const modal = qs('#acceptPreviewModal');
  const modalClose = qs('#acceptPreviewClose');
  const modalCloseFooter = qs('#acceptPreviewCloseFooter');
  const modalError = qs('#acceptPreviewError');
  const modalLoading = qs('#acceptPreviewLoading');
  const modalFrameWrap = qs('#acceptPreviewFrameWrap');
  const modalFrame = qs('#acceptPreviewFrame');
  const modalDownload = qs('#acceptPreviewDownload');
  const modalTitleEl = qs('#printPreviewTitle');
  const modalSubtitleEl = qs('#printPreviewSubtitle');

  // 固定资产出库
  const outboundStatusButtons = qsa('[data-outbound-status]');
  const outboundTableBody = qs('#outboundTable');
  const outboundTotalEl = qs('#outboundTotal');
  const outboundPageEl = qs('#outboundPage');
  const outboundTotalPagesEl = qs('#outboundTotalPages');
  const outboundPrevBtn = qs('#outboundPrev');
  const outboundNextBtn = qs('#outboundNext');
  const outboundKeywordInput = qs('#outboundKeyword');
  const outboundStartInput = qs('#outboundStart');
  const outboundEndInput = qs('#outboundEnd');
  const outboundSearchBtn = qs('#outboundSearch');
  const outboundCheckAll = qs('#outboundCheckAll');
  const outboundPrintBtn = qs('#outboundPrint');

  // 资产变更表
  const changeFilterButtons = qsa('[data-change-filter]');
  const changeExportBtn = qs('#changeExport');
  const changeStatus = qs('#changeStatus');
  const changeRangeHint = qs('#changeRangeHint');
  const changeTable = qs('#changeTable');
  const changeTotalEl = qs('#changeTotal');
  const changeRefreshBtn = qs('#changeRefresh');
  const changeCheckAll = qs('#changeCheckAll');

  const labelState = {
    status: 'pending',
    keyword: '',
    page: 1,
    pageSize: 50,
    totalPages: 1,
    total: 0,
    rows: [],
    selection: new Set(),
    loading: false,
    printedIds: new Set(),
  };

  const changeState = {
    filter: 'pending',
    history: [], // 展示行
    rows: [], // 展示行
    selection: new Set(),
    pendingEnabled: false, // 仅在点击“获取待打印”后生成待打印行
    printedIds: new Set(),
  };

  const state = {
    status: 'pending',
    keyword: '',
    start: '',
    end: '',
    page: 1,
    totalPages: 1,
    total: 0,
    rows: [],
    selection: new Set(),
    loading: false,
    printedIds: new Set(),
  };

  const outboundState = {
    status: 'pending',
    keyword: '',
    start: '',
    end: '',
    page: 1,
    totalPages: 1,
    total: 0,
    rows: [],
    selection: new Set(),
    loading: false,
    printedIds: new Set(),
  };

  const PRINTED_CACHE_KEY = 'acceptance_printed_ids';
  const LABEL_PRINTED_CACHE_KEY = 'label_printed_ids';
  const OUT_PRINTED_CACHE_KEY = 'outbound_printed_ids';
  const CHANGE_PRINTED_CACHE_KEY = 'change_printed_ids';

  function loadPrintedFromStorage() {
    try {
      const raw = localStorage.getItem(PRINTED_CACHE_KEY);
      if (raw) {
        const arr = JSON.parse(raw);
        if (Array.isArray(arr)) state.printedIds = new Set(arr.map((v) => String(v)));
      }
    } catch (e) { /* ignore */ }

    try {
      const raw = localStorage.getItem(OUT_PRINTED_CACHE_KEY);
      if (raw) {
        const arr = JSON.parse(raw);
        if (Array.isArray(arr)) outboundState.printedIds = new Set(arr.map((v) => String(v)));
      }
    } catch (e) { /* ignore */ }

    try {
      const raw = localStorage.getItem(CHANGE_PRINTED_CACHE_KEY);
      if (raw) {
        const arr = JSON.parse(raw);
        if (Array.isArray(arr)) changeState.printedIds = new Set(arr.map((v) => String(v)));
      }
    } catch (e) { /* ignore */ }
  }

  function loadLabelPrintedFromStorage() {
    try {
      const raw = localStorage.getItem(LABEL_PRINTED_CACHE_KEY);
      if (!raw) return;
      const arr = JSON.parse(raw);
      if (Array.isArray(arr)) {
        labelState.printedIds = new Set(arr.map((v) => String(v)));
      }
    } catch (e) {
      // ignore
    }
  }

  function saveLabelPrintedToStorage() {
    try {
      localStorage.setItem(LABEL_PRINTED_CACHE_KEY, JSON.stringify(Array.from(labelState.printedIds)));
    } catch (e) {
      // ignore
    }
  }

  function savePrintedToStorage() {
    try { localStorage.setItem(PRINTED_CACHE_KEY, JSON.stringify(Array.from(state.printedIds))); } catch (e) { /* ignore */ }
    try { localStorage.setItem(OUT_PRINTED_CACHE_KEY, JSON.stringify(Array.from(outboundState.printedIds))); } catch (e) { /* ignore */ }
    try { localStorage.setItem(CHANGE_PRINTED_CACHE_KEY, JSON.stringify(Array.from(changeState.printedIds || []))); } catch (e) { /* ignore */ }
  }

  let activeTab = 'label';

  function switchTab(target) {
    if (!target || target === activeTab) return;
    activeTab = target;
    tabButtons.forEach((btn) => {
      const active = btn.dataset.printTab === target;
      btn.classList.toggle('tab-active', active);
      btn.classList.toggle('bg-white', active);
      btn.classList.toggle('border', active);
      btn.classList.toggle('border-blue-200', active);
      btn.classList.toggle('text-blue-600', active);
      btn.classList.toggle('shadow-sm', active);
      btn.classList.toggle('text-gray-700', !active);
    });
    if (panelLabel) panelLabel.classList.toggle('hidden', activeTab !== 'label');
    if (panelAcceptance) panelAcceptance.classList.toggle('hidden', activeTab !== 'acceptance');
    if (panelOutbound) panelOutbound.classList.toggle('hidden', activeTab !== 'outbound');
    if (panelChange) panelChange.classList.toggle('hidden', activeTab !== 'change');

    if (activeTab === 'label' && labelState.rows.length === 0) loadLabels(true);
    if (activeTab === 'acceptance' && state.rows.length === 0) loadAcceptance(true);
    if (activeTab === 'outbound' && outboundState.rows.length === 0) loadOutbound(true);
    if (activeTab === 'change' && changeState.rows.length === 0) loadChangeHistory();
  }

  tabButtons.forEach((btn) => {
    btn.addEventListener('click', () => {
      switchTab(btn.dataset.printTab);
    });
  });
  switchTab('label');

  // 支持从 URL 直接预览指定资产标签：/print?tab=label&ids=1,2,3
  // 用于入库第2步接收成功后「打印标签」按钮跳入。
  try {
    const params = new URLSearchParams(window.location.search);
    const urlTab = params.get("tab");
    const urlIds = params.get("ids");
    if (urlTab === "label" && urlIds) {
      const ids = urlIds.split(",").map((s) => s.trim()).filter(Boolean);
      if (ids.length > 0) {
        switchTab("label");
        previewLabels(ids);
      }
    }
  } catch (e) {
    // 参数解析失败不影响页面默认可用性
  }


  function setChangeFilterButtons(target) {
    changeFilterButtons.forEach((btn) => {
      const btnStatus = btn.dataset.changeFilter;
      const active = (btnStatus === target) || 
                    (btnStatus === '' && target === '') ||
                    (btnStatus === undefined && target === '') ||
                    (btnStatus === undefined && target === undefined);
      
      // 清除所有状态相关的类
      btn.classList.remove('bg-blue-600', 'text-white', 'text-gray-600', 'hover:bg-gray-100');
      
      if (active) {
        // 激活状态：bg-blue-600 text-white
        btn.classList.add('bg-blue-600', 'text-white');
      } else {
        // 非激活状态：text-gray-600 hover:bg-gray-100
        btn.classList.add('text-gray-600', 'hover:bg-gray-100');
      }
    });
  }

  function formatDate(t) {
    if (!t) return '';
    const d = new Date(t);
    if (Number.isNaN(d.getTime())) return '';
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    return `${y}-${m}-${day}`;
  }

  function formatDateTime(t) {
    if (!t) return '';
    const d = new Date(t);
    if (Number.isNaN(d.getTime()) || d.getFullYear() < 1970) return '';
    const y = d.getFullYear();
    const m = String(d.getMonth() + 1).padStart(2, '0');
    const day = String(d.getDate()).padStart(2, '0');
    const hh = String(d.getHours()).padStart(2, '0');
    const mm = String(d.getMinutes()).padStart(2, '0');
    return `${y}-${m}-${day} ${hh}:${mm}`;
  }

  function buildChangeRows() {
    const records = changeState.history || [];
    const rows = [];
    // 若开启待打印，最后一条记录视为 pending，其余视为已打印
    let pendingRecord = null;
    if (changeState.pendingEnabled && records.length) {
      pendingRecord = records[records.length - 1];
    }

    const printedRecords = pendingRecord ? records.slice(0, records.length - 1) : records;
    // printed rows (最新在上)
    printedRecords.slice().reverse().forEach((r, idx) => {
      const key = `${r.start_at || ''}-${r.end_at || ''}-${idx}`;
      rows.push({ key, type: 'printed', record: r });
    });

    // pending virtual row仅在获取后显示
    if (pendingRecord) {
      const startLabel = formatDateTime(pendingRecord.start_at) || '首次导出';
      const endLabel = formatDateTime(pendingRecord.end_at) || '现在';
      const pendingRange = `${startLabel} ~ ${endLabel}`;
      rows.unshift({
        key: 'pending',
        type: 'pending',
        record: { start_at: pendingRecord.start_at, end_at: pendingRecord.end_at, created_at: pendingRecord.created_at, snapshot_at: pendingRecord.snapshot_at },
        label: pendingRange,
      });
    }
    changeState.rows = rows;
  }

  function visibleChangeRows() {
    if (changeState.filter === 'pending') return changeState.rows.filter((r) => r.type === 'pending');
    if (changeState.filter === 'printed') return changeState.rows.filter((r) => r.type === 'printed');
    return changeState.rows;
  }

  function renderChangeHistory() {
    if (!changeTable) return;
    const tpl = qs('#changeRowTemplate');
    const rows = visibleChangeRows();
    if (!tpl || !tpl.content) return;
    changeTable.innerHTML = '';

    rows.forEach((row) => {
      const { record, type, key } = row;
      const range = type === 'pending'
        ? (row.label || `${formatDateTime(record.start_at)} ~ 现在`)
        : `${formatDateTime(record.start_at)} ~ ${formatDateTime(record.end_at)}`;
      const snapshotAtRaw = record.snapshot_at || record.end_at || record.created_at;
      const snapshotAt = formatDateTime(snapshotAtRaw) || '--';
      const printedBy = record.printed_by ? record.printed_by : '--';
      const printedAtVal = record.printed_at ? formatDateTime(record.printed_at) : '';
      const printedAt = type === 'pending' ? '--' : (printedAtVal || '--');
      const statusText = type === 'pending' ? '待导出' : '已打印';
      const statusClass = type === 'pending' ? 'text-amber-600' : 'text-emerald-600';
      const checked = changeState.selection.has(key);

      const clone = tpl.content.firstElementChild.cloneNode(true);
      const cb = clone.querySelector('.change-row');
      if (cb) {
        cb.dataset.key = key;
        cb.checked = checked;
      }
      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) {
          el.textContent = text;
          if (text && text !== '-') {
            el.setAttribute('title', text);
          }
        }
      };
      setText('.js-change-range', range);
      setText('.js-change-snapshot', snapshotAt);
      setText('.js-change-printed-by', printedBy);
      setText('.js-change-printed-at', printedAt);
      const statusEl = clone.querySelector('.js-change-status');
      if (statusEl) {
        statusEl.textContent = statusText;
        statusEl.className = `js-change-status ${statusClass}`;
      }

      changeTable.appendChild(clone);
    });

    if (changeTotalEl) changeTotalEl.textContent = rows.length;
    setupChangeRowEvents();
    updateChangeCheckAll();
    updateChangeButtons();
  }

  function setupChangeRowEvents() {
    changeTable.querySelectorAll('.change-row').forEach((cb) => {
      cb.addEventListener('change', () => {
        const key = cb.dataset.key;
        if (!key) return;
        if (cb.checked) changeState.selection.add(key);
        else changeState.selection.delete(key);
        updateChangeCheckAll();
        updateChangeButtons();
      });
    });
  }

  function updateChangeCheckAll() {
    if (!changeCheckAll) return;
    const rows = visibleChangeRows();
    const total = rows.length;
    const selected = rows.filter((r) => changeState.selection.has(r.key)).length;
    changeCheckAll.checked = total > 0 && selected === total;
    changeCheckAll.indeterminate = selected > 0 && selected < total;
  }

  function updateChangeButtons() {
    if (!changeExportBtn) return;
    const rows = visibleChangeRows();
    const selected = rows.filter((r) => changeState.selection.has(r.key)).length;
    const enabled = selected > 0;
    changeExportBtn.disabled = !enabled;
    changeExportBtn.classList.toggle('opacity-60', !enabled);
  }

  async function loadChangeHistory(enablePending) {
    if (!changeStatus) return;
    let success = false;
    try {
      changeStatus.className = 'alert alert-info';
      changeStatus.textContent = '加载中...';
      changeStatus.classList.remove('hidden');

      const historyUrl = `/api/print/asset-change/history?_=${Date.now()}`;
      const { data } = await fetchJSON(historyUrl, { cache: 'no-store' });
      if (!data || data.code !== 0) throw new Error((data && data.message) || '加载失败');

      const resp = data.data || {};
      changeState.history = resp.history || [];
      // 后端返回持久化 pending 状态
      changeState.pendingEnabled = typeof enablePending === 'boolean' ? enablePending : resp.pending;

      success = true;

      const last = changeState.history.length ? changeState.history[changeState.history.length - 1] : null;
      if (changeRangeHint) changeRangeHint.textContent = last ? `上次结束：${formatDateTime(last.end_at)}` : '首次导出（无历史）';

      buildChangeRows();
      renderChangeHistory();
    } catch (err) {
      changeStatus.className = 'alert alert-error';
      changeStatus.textContent = err.message || '加载失败';
      changeStatus.classList.remove('hidden');
    } finally {
      if (success) {
        changeStatus.className = 'alert hidden';
        changeStatus.textContent = '';
      }
    }
  }

  async function setChangePending(enabled) {
    // 将待打印开关持久化到后端
    const { ok, data } = await fetchJSON('/api/print/asset-change/pending', {
      method: 'POST',
      body: JSON.stringify({ pending: enabled }),
    });
    if (!ok || !data || data.code !== 0) {
      throw new Error((data && data.message) || '获取待打印失败');
    }
  }

  async function exportAssetChange() {
    if (!changeExportBtn) return;
    changeExportBtn.disabled = true;
    if (changeStatus) {
      const last = changeState.history.length ? changeState.history[changeState.history.length - 1] : null;
      changeStatus.className = 'alert alert-info';
      changeStatus.textContent = last ? `上次导出结束：${formatDateTime(last.end_at)}，生成中...` : '首次导出，生成中...';
      changeStatus.classList.remove('hidden');
    }
    try {
      const rows = visibleChangeRows();
      const tasks = rows.filter((r) => changeState.selection.has(r.key));
      if (!tasks.length) throw new Error('请先勾选要打印的记录');

      for (const row of tasks) {
        const payload = {};
        if (row.type === 'printed') {
          payload.begin = row.record.start_at;
          payload.end = row.record.end_at;
        }

        const res = await fetch('/api/print/asset-change/export', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify(payload),
        });
        if (!res.ok) throw new Error('生成失败');
        const blob = await res.blob();
        const url = URL.createObjectURL(blob);
        downloadFile(url, '资产变更表.xlsx');
      }

      changeState.selection.clear();
      await loadChangeHistory(false);
      // 导出成功后展示已打印记录
      changeState.filter = 'printed';
      setChangeFilterButtons(changeState.filter);
      renderChangeHistory();
      if (changeStatus) {
        const last = changeState.history.length ? changeState.history[changeState.history.length - 1] : null;
        const beginHeader = last && last.start_at ? formatDateTime(last.start_at) : '';
        const endHeader = last && last.end_at ? formatDateTime(last.end_at) : '';
        changeStatus.className = 'alert alert-success';
        changeStatus.textContent = `导出成功：${(beginHeader || '')} ~ ${(endHeader || '')}`;
        changeStatus.classList.remove('hidden');
      }
    } catch (err) {
      if (changeStatus) {
        changeStatus.className = 'alert alert-error';
        changeStatus.textContent = err.message || '导出失败';
      }
    } finally {
      changeExportBtn.disabled = false;
      updateChangeButtons();
    }
  }

  if (changeExportBtn) {
    changeExportBtn.addEventListener('click', async () => {
      await exportAssetChange();
    });
  }
  if (changeRefreshBtn) changeRefreshBtn.addEventListener('click', async () => {
    changeState.selection.clear();
    changeState.filter = 'pending';
    setChangeFilterButtons(changeState.filter);
    try {
      await setChangePending(true);
      await loadChangeHistory(true);
    } catch (err) {
      changeState.pendingEnabled = false;
      if (changeStatus) {
        changeStatus.className = 'alert alert-error';
        changeStatus.textContent = err.message || '获取待打印失败';
        changeStatus.classList.remove('hidden');
      }
      await loadChangeHistory(false);
    }
  });
  changeFilterButtons.forEach((btn) => {
    btn.addEventListener('click', () => {
      changeState.filter = btn.dataset.changeFilter || '';
      changeState.selection.clear();
      setChangeFilterButtons(changeState.filter);
      renderChangeHistory();
    });
  });
  // 初始化状态按钮样式
  setChangeFilterButtons(changeState.filter);
  if (changeCheckAll) {
    changeCheckAll.addEventListener('change', () => {
      const rows = visibleChangeRows();
      if (changeCheckAll.checked) {
        rows.forEach((r) => changeState.selection.add(r.key));
      } else {
        rows.forEach((r) => changeState.selection.delete(r.key));
      }
      renderChangeHistory();
    });
  }
  setChangeFilterButtons(changeState.filter);
  function toggleStatusButtons(buttons, targetStatus) {
    buttons.forEach((b) => {
      const btnStatus = b.dataset.acceptStatus
        || b.dataset.labelStatus
        || b.dataset.outboundStatus
        || b.dataset.changeFilter;
      // 处理空字符串和undefined，确保"全部"按钮能正确切换
      const active = (btnStatus === targetStatus) || 
                    (btnStatus === '' && targetStatus === '') ||
                    (btnStatus === undefined && targetStatus === '') ||
                    (btnStatus === undefined && targetStatus === undefined);
      
      // 清除所有状态相关的类
      b.classList.remove('bg-blue-600', 'text-white', 'text-gray-600', 'hover:bg-gray-100');
      
      if (active) {
        // 激活状态：bg-blue-600 text-white
        b.classList.add('bg-blue-600', 'text-white');
      } else {
        // 非激活状态：text-gray-600 hover:bg-gray-100
        b.classList.add('text-gray-600', 'hover:bg-gray-100');
      }
    });
  }

  labelStatusButtons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const targetStatus = btn.dataset.labelStatus;
      labelState.status = targetStatus;
      toggleStatusButtons(labelStatusButtons, targetStatus);
      labelState.page = 1;
      loadLabels(true);
    });
  });
  // 初始化状态按钮样式
  toggleStatusButtons(labelStatusButtons, labelState.status);

  if (refreshBtn) {
    refreshBtn.addEventListener('click', () => {
      loadAcceptance(true);
    });
  }

  function renderLabelRows() {
    if (!labelTableBody) return;
    const tpl = qs("#labelRowTemplate");
    if (!labelState.rows.length) {
      labelTableBody.innerHTML = '<tr><td colspan="6" class="px-4 py-8 text-center text-gray-400 text-sm">暂无数据</td></tr>';
      return;
    }
    if (!tpl || !tpl.content) return;

    const frag = document.createDocumentFragment();
    labelState.rows.forEach((row) => {
      const clone = tpl.content.firstElementChild.cloneNode(true);
      const id = row.id_str || row.id;
      const checked = id ? labelState.selection.has(String(id)) : false;
      const printed = row.printed ? '已打印' : '待打印';
      const printedClass = row.printed ? 'bg-gray-100 text-gray-600' : 'bg-amber-50 text-amber-700';
      const assetName = row.asset_name || row.name || '-';
      const assetCode = row.asset_code || row.asset_no || '-';

      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) {
          el.textContent = text;
          if (text && text !== '-') {
            el.setAttribute('title', text);
          }
        }
      };

      const cb = clone.querySelector('.label-row');
      if (cb) {
        cb.dataset.id = String(id || '');
        cb.checked = Boolean(checked);
      }
      setText('.js-label-name', assetName);
      setText('.js-label-workflow', row.workflow_no || '-');
      setText('.js-label-code', assetCode);
      setText('.js-label-model', row.model || '-');
      setText('.js-label-category', row.category_label || row.category || '-');
      const statusEl = clone.querySelector('.js-label-status');
      if (statusEl) {
        statusEl.textContent = printed;
        statusEl.className = `js-label-status inline-flex items-center px-2 py-1 rounded-full text-xs font-semibold ${printedClass}`;
      }

      frag.appendChild(clone);
    });

    labelTableBody.innerHTML = '';
    labelTableBody.appendChild(frag);

    labelTableBody.querySelectorAll('.label-row').forEach((cb) => {
      cb.addEventListener('change', () => {
        const id = cb.dataset.id;
        if (!id) return;
        if (cb.checked) labelState.selection.add(id);
        else labelState.selection.delete(id);
        updateLabelCheckAll();
        updateLabelPrintButton();
      });
    });
    updateLabelCheckAll();
    updateLabelPrintButton();
  }

  function updateLabelCheckAll() {
    if (!labelCheckAll) return;
    const totalRows = labelState.rows.length;
    const selectedRows = labelState.rows.filter((r) => {
      const id = r.id_str || r.id;
      return id ? labelState.selection.has(String(id)) : false;
    }).length;
    labelCheckAll.checked = totalRows > 0 && selectedRows === totalRows;
    labelCheckAll.indeterminate = selectedRows > 0 && selectedRows < totalRows;
  }

  function updateLabelPaginationUI() {
    if (labelPageEl) labelPageEl.textContent = labelState.page;
    if (labelTotalPagesEl) labelTotalPagesEl.textContent = labelState.totalPages;
    if (labelTotalEl) labelTotalEl.textContent = labelState.total;
    if (labelPrevBtn) labelPrevBtn.disabled = labelState.page <= 1;
    if (labelNextBtn) labelNextBtn.disabled = labelState.page >= labelState.totalPages;
  }

  function updateLabelPrintButton() {
    if (!labelPrintBtn) return;
    labelPrintBtn.disabled = labelState.selection.size === 0;
    labelPrintBtn.classList.toggle('opacity-60', labelState.selection.size === 0);
  }

  async function loadLabels(force = false) {
    if (labelState.loading) return;
    labelState.loading = true;
    try {
      const params = new URLSearchParams();
      if (labelState.keyword) params.set('keyword', labelState.keyword);
      params.set('page', String(labelState.page));
      params.set('page_size', String(labelState.pageSize));
      params.set('print_type', 'asset_label');
      if (labelState.status === 'printed' || labelState.status === 'pending') {
        params.set('print_status', labelState.status);
      }
      const { data } = await fetchJSON(`/api/assets?${params.toString()}`);
      if (!data || data.code !== 0) throw new Error((data && data.message) || '加载失败');
      const payload = data;
      const rows = payload.data || payload.items || [];
      labelState.rows = rows;
      const total = typeof payload.total === 'number' ? payload.total : rows.length;
      const totalPages = typeof payload.total_pages === 'number' ? payload.total_pages : Math.max(1, Math.ceil(total / labelState.pageSize));
      labelState.total = total;
      labelState.totalPages = Math.max(1, totalPages);
      if (typeof payload.page === 'number') {
        labelState.page = payload.page;
      }
      if (force) {
        const ids = new Set(labelState.rows.map((r) => String(r.id || r.id_str)));
        labelState.selection.forEach((id) => {
          if (!ids.has(id)) labelState.selection.delete(id);
        });
      }
      renderLabelRows();
      updateLabelPaginationUI();
    } catch (err) {
      console.error(err);
      if (labelTableBody)
        labelTableBody.innerHTML = `<tr><td colspan="6" class="px-4 py-8 text-center text-red-500 text-sm">${escapeHTML(
          err.message || '加载失败',
        )}</td></tr>`;
    } finally {
      labelState.loading = false;
    }
  }

  function toggleLabelModal(show) {
    if (!labelModal) return;
    labelModal.classList.toggle('hidden', !show);
    labelModal.classList.toggle('flex', !!show);
  }

  function resetLabelPreview() {
    if (labelModalError) {
      labelModalError.textContent = '';
      labelModalError.classList.add('hidden');
    }
    if (labelModalLoading) labelModalLoading.classList.remove('hidden');
    if (labelModalFrameWrap) labelModalFrameWrap.classList.add('hidden');
    if (labelModalDownload) {
      labelModalDownload.classList.add('hidden');
      labelModalDownload.href = '#';
    }
    if (labelModalFrame) {
      labelModalFrame.src = '';
    }
  }

  async function previewLabels(ids) {
    if (!ids || !ids.length) return;
    resetLabelPreview();
    toggleLabelModal(true);
    try {
      const params = new URLSearchParams();
      params.set('ids', ids.join(','));
      const res = await fetch(`/api/assets/labels?${params.toString()}`, { method: 'GET' });
      if (!res.ok) throw new Error('生成失败');
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      if (labelModalFrame) {
        labelModalFrame.src = url;
      }
      if (labelModalFrameWrap) labelModalFrameWrap.classList.remove('hidden');
      if (labelModalDownload) {
        labelModalDownload.href = url;
        labelModalDownload.classList.remove('hidden');
      }
      labelState.selection.clear();
      await loadLabels(true);
    } catch (err) {
      if (labelModalError) {
        labelModalError.textContent = err.message || '生成失败';
        labelModalError.classList.remove('hidden');
      }
    } finally {
      if (labelModalLoading) labelModalLoading.classList.add('hidden');
    }
  }

  function renderRows() {
    if (!tableBody) return;
    const tpl = qs('#acceptRowTemplate');
    if (!state.rows.length) {
      tableBody.innerHTML = '<tr><td colspan="6" class="px-4 py-8 text-center text-gray-400 text-sm">暂无数据</td></tr>';
      return;
    }
    if (!tpl || !tpl.content) return;

    const frag = document.createDocumentFragment();
    state.rows.forEach((row) => {
      const clone = tpl.content.firstElementChild.cloneNode(true);
      const checked = state.selection.has(String(row.id));
      const printed = row.printed ? '已打印' : '待打印';
      const printedClass = row.printed
        ? 'bg-gray-100 text-gray-600'
        : 'bg-amber-50 text-amber-700';

      const cb = clone.querySelector('.accept-row');
      if (cb) {
        cb.dataset.id = String(row.id);
        cb.checked = checked;
      }
      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) {
          el.textContent = text;
          if (text && text !== '-') {
            el.setAttribute('title', text);
          }
        }
      };
      const acceptWorkflow = row.workflow_no || '-';
      const acceptAssetCode = (row.asset_code || '').trim();
      const acceptWorkflowDisplay = acceptAssetCode ? `${acceptWorkflow} / ${acceptAssetCode}` : acceptWorkflow;
      setText('.js-accept-workflow', acceptWorkflowDisplay);
      setText('.js-accept-start', row.started_at || '-');
      setText('.js-accept-finish', row.finish_time || '-');
      setText('.js-accept-user', row.print_user || '-');
      const statusEl = clone.querySelector('.js-accept-status');
      if (statusEl) {
        statusEl.textContent = printed;
        statusEl.className = `js-accept-status inline-flex items-center px-2 py-1 rounded-full text-xs font-semibold ${printedClass}`;
      }

      frag.appendChild(clone);
    });

    tableBody.innerHTML = '';
    tableBody.appendChild(frag);

    tableBody.querySelectorAll('.accept-row').forEach((cb) => {
      cb.addEventListener('change', () => {
        const id = cb.dataset.id;
        if (!id) return;
        if (cb.checked) state.selection.add(id);
        else state.selection.delete(id);
        updateCheckAll();
        updatePrintButton();
      });
    });
    updateCheckAll();
    updatePrintButton();
  }

  function updateCheckAll() {
    if (!checkAll) return;
    const totalRows = state.rows.length;
    const selectedRows = state.rows.filter((r) => state.selection.has(String(r.id))).length;
    checkAll.checked = totalRows > 0 && selectedRows === totalRows;
    checkAll.indeterminate = selectedRows > 0 && selectedRows < totalRows;
  }

  function updatePaginationUI() {
    if (pageEl) pageEl.textContent = state.page;
    if (totalPagesEl) totalPagesEl.textContent = state.totalPages;
    if (totalEl) totalEl.textContent = state.total;
    if (prevBtn) prevBtn.disabled = state.page <= 1;
    if (nextBtn) nextBtn.disabled = state.page >= state.totalPages;
  }

  function updatePrintButton() {
    if (!printBtn) return;
    printBtn.disabled = state.selection.size === 0;
    printBtn.classList.toggle('opacity-60', state.selection.size === 0);
  }

  async function loadAcceptance(force = false) {
    if (state.loading) return;
    state.loading = true;
    if (modalError) modalError.classList.add('hidden');
    try {
      const params = new URLSearchParams();
      if (state.keyword) params.set('keyword', state.keyword);
      if (state.start) params.set('start', state.start);
      if (state.end) params.set('end', state.end);
      params.set('status', state.status || '');
      params.set('page', String(state.page));
      params.set('page_size', '10');
      const { data } = await fetchJSON(`/api/print/acceptance-capitalization?${params.toString()}`);
      if (!data || data.code !== 0) throw new Error((data && data.message) || '加载失败');
      const payload = data.data || {};
      const rows = payload.items || [];
      state.rows = rows;
      const total = typeof payload.total === 'number' ? payload.total : rows.length;
      const totalPages = typeof payload.total_pages === 'number' ? payload.total_pages : Math.max(1, Math.ceil(total / 10));
      state.total = total;
      state.totalPages = totalPages;
      if (typeof payload.page === 'number') {
        state.page = payload.page;
      }
      // 如果刷新请求，保持已选项仅限当前页存在
      if (force) {
        const ids = new Set(state.rows.map((r) => String(r.id)));
        state.selection.forEach((id) => {
          if (!ids.has(id)) state.selection.delete(id);
        });
      }
      renderRows();
      updatePaginationUI();
    } catch (err) {
      console.error(err);
      if (tableBody)
        tableBody.innerHTML = `<tr><td colspan="7" class="px-4 py-8 text-center text-red-500 text-sm">${escapeHTML(
          err.message || '加载失败',
        )}</td></tr>`;
    } finally {
      state.loading = false;
    }
  }

  function toggleModal(show) {
    if (!modal) return;
    modal.classList.toggle('hidden', !show);
    modal.classList.toggle('flex', !!show);
  }

  function resetPreview() {
    if (modalError) {
      modalError.textContent = '';
      modalError.classList.add('hidden');
    }
    if (modalLoading) modalLoading.classList.remove('hidden');
    if (modalFrameWrap) modalFrameWrap.classList.add('hidden');
    if (modalDownload) {
      modalDownload.classList.add('hidden');
      modalDownload.href = '#';
    }
    if (modalFrame) {
      modalFrame.src = '';
    }
  }

  // 事件绑定
  statusButtons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const targetStatus = btn.dataset.acceptStatus;
      state.status = targetStatus;
      toggleStatusButtons(statusButtons, targetStatus);
      state.page = 1;
      loadAcceptance(true);
    });
  });
  // 初始化状态按钮样式
  toggleStatusButtons(statusButtons, state.status);

  if (labelSearchBtn) {
    labelSearchBtn.addEventListener('click', () => {
      labelState.keyword = (labelKeywordInput && labelKeywordInput.value.trim()) || '';
      labelState.page = 1;
      loadLabels(true);
    });
  }

  if (labelCheckAll) {
    labelCheckAll.addEventListener('change', () => {
      if (labelCheckAll.checked) {
        labelState.rows.forEach((r) => {
          const id = r.id_str || r.id;
          if (id) labelState.selection.add(String(id));
        });
      } else {
        labelState.rows.forEach((r) => {
          const id = r.id_str || r.id;
          if (id) labelState.selection.delete(String(id));
        });
      }
      renderLabelRows();
    });
  }

  if (labelPrevBtn) {
    labelPrevBtn.addEventListener('click', () => {
      if (labelState.page <= 1) return;
      labelState.page -= 1;
      loadLabels(true);
    });
  }
  if (labelNextBtn) {
    labelNextBtn.addEventListener('click', () => {
      if (labelState.page >= labelState.totalPages) return;
      labelState.page += 1;
      loadLabels(true);
    });
  }

  if (labelPrintBtn) {
    labelPrintBtn.addEventListener('click', () => {
      const ids = Array.from(labelState.selection);
      if (!ids.length) return;
      previewLabels(ids);
    });
  }

  [labelModalClose, labelModalCloseFooter].forEach((btn) => {
    if (btn) {
      btn.addEventListener('click', () => {
        toggleLabelModal(false);
        if (labelModalFrame && labelModalFrame.src) {
          URL.revokeObjectURL(labelModalFrame.src);
          labelModalFrame.src = '';
        }
      });
    }
  });

  if (searchBtn) {
    searchBtn.addEventListener('click', () => {
      state.keyword = (keywordInput && keywordInput.value.trim()) || '';
      state.start = (startInput && startInput.value) || '';
      state.end = (endInput && endInput.value) || '';
      state.page = 1;
      loadAcceptance(true);
    });
  }

  if (checkAll) {
    checkAll.addEventListener('change', () => {
      if (checkAll.checked) {
        state.rows.forEach((r) => state.selection.add(String(r.id)));
      } else {
        state.rows.forEach((r) => state.selection.delete(String(r.id)));
      }
      renderRows();
    });
  }

  if (prevBtn) {
    prevBtn.addEventListener('click', () => {
      if (state.page <= 1) return;
      state.page -= 1;
      loadAcceptance(true);
    });
  }
  if (nextBtn) {
    nextBtn.addEventListener('click', () => {
      if (state.page >= state.totalPages) return;
      state.page += 1;
      loadAcceptance(true);
    });
  }

  if (printBtn) {
    printBtn.addEventListener('click', () => {
      const ids = Array.from(state.selection);
      if (!ids.length) return;
      previewPDF(ids, '/api/print/acceptance-capitalization/export', state, loadAcceptance, { title: '验收转固单打印预览', subtitle: '按所选验收转固流程生成的 PDF。', filename: '验收转固单.pdf' });
    });
  }

  [modalClose, modalCloseFooter].forEach((btn) => {
    if (btn) {
      btn.addEventListener('click', () => {
        toggleModal(false);
        if (modalFrame && modalFrame.src) {
          URL.revokeObjectURL(modalFrame.src);
          modalFrame.src = '';
        }
      });
    }
  });

  // ==== 出库列表 ====
  function renderOutboundRows() {
    if (!outboundTableBody) return;
    const tpl = qs('#outboundRowTemplate');
    if (!outboundState.rows.length) {
      outboundTableBody.innerHTML = '<tr><td colspan="7" class="px-4 py-8 text-center text-gray-400 text-sm">暂无数据</td></tr>';
      return;
    }
    if (!tpl || !tpl.content) return;

    const frag = document.createDocumentFragment();
    outboundState.rows.forEach((row) => {
      const clone = tpl.content.firstElementChild.cloneNode(true);
      const checked = outboundState.selection.has(String(row.id));
      const printed = row.printed ? '已打印' : '待打印';
      const printedClass = row.printed ? 'bg-gray-100 text-gray-600' : 'bg-amber-50 text-amber-700';

      const cb = clone.querySelector('.outbound-row');
      if (cb) {
        cb.dataset.id = String(row.id);
        cb.checked = checked;
      }

      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) {
          el.textContent = text;
          if (text && text !== '-') {
            el.setAttribute('title', text);
          }
        }
      };
      setText('.js-outbound-name', row.name || '-');
      setText('.js-outbound-workflow', row.workflow_no || '-');
      setText('.js-outbound-code', row.asset_no || '-');
      setText('.js-outbound-model', row.model || '-');
      setText('.js-outbound-category', row.category_label || row.category || '-');
      setText('.js-outbound-user', row.responsible_user || '-');
      const statusEl = clone.querySelector('.js-outbound-status');
      if (statusEl) {
        statusEl.textContent = printed;
        statusEl.className = `js-outbound-status inline-flex items-center px-2 py-1 rounded-full text-xs font-semibold ${printedClass}`;
      }

      frag.appendChild(clone);
    });

    outboundTableBody.innerHTML = '';
    outboundTableBody.appendChild(frag);

    outboundTableBody.querySelectorAll('.outbound-row').forEach((cb) => {
      cb.addEventListener('change', () => {
        const id = cb.dataset.id;
        if (!id) return;
        if (cb.checked) outboundState.selection.add(id);
        else outboundState.selection.delete(id);
        updateOutboundCheckAll();
        updateOutboundPrintButton();
      });
    });
    updateOutboundCheckAll();
    updateOutboundPrintButton();
  }

  function updateOutboundCheckAll() {
    if (!outboundCheckAll) return;
    const totalRows = outboundState.rows.length;
    const selectedRows = outboundState.rows.filter((r) => outboundState.selection.has(String(r.id))).length;
    outboundCheckAll.checked = totalRows > 0 && selectedRows === totalRows;
    outboundCheckAll.indeterminate = selectedRows > 0 && selectedRows < totalRows;
  }

  function updateOutboundPaginationUI() {
    if (outboundPageEl) outboundPageEl.textContent = outboundState.page;
    if (outboundTotalPagesEl) outboundTotalPagesEl.textContent = outboundState.totalPages;
    if (outboundTotalEl) outboundTotalEl.textContent = outboundState.total;
    if (outboundPrevBtn) outboundPrevBtn.disabled = outboundState.page <= 1;
    if (outboundNextBtn) outboundNextBtn.disabled = outboundState.page >= outboundState.totalPages;
  }

  function updateOutboundPrintButton() {
    if (!outboundPrintBtn) return;
    outboundPrintBtn.disabled = outboundState.selection.size === 0;
    outboundPrintBtn.classList.toggle('opacity-60', outboundState.selection.size === 0);
  }

  async function loadOutbound(force = false) {
    if (outboundState.loading) return;
    outboundState.loading = true;
    try {
      const params = new URLSearchParams();
      if (outboundState.keyword) params.set('keyword', outboundState.keyword);
      if (outboundState.start) params.set('start', outboundState.start);
      if (outboundState.end) params.set('end', outboundState.end);
      params.set('status', outboundState.status || '');
      params.set('page', String(outboundState.page));
      params.set('page_size', '10');
      const { data } = await fetchJSON(`/api/print/asset-outbound?${params.toString()}`);
      if (!data || data.code !== 0) throw new Error((data && data.message) || '加载失败');
      const payload = data.data || {};
      const rows = payload.items || [];
      outboundState.rows = rows;
      const total = typeof payload.total === 'number' ? payload.total : rows.length;
      const totalPages = typeof payload.total_pages === 'number' ? payload.total_pages : Math.max(1, Math.ceil(total / 10));
      outboundState.total = total;
      outboundState.totalPages = totalPages;
      if (typeof payload.page === 'number') {
        outboundState.page = payload.page;
      }
      if (force) {
        const ids = new Set(outboundState.rows.map((r) => String(r.id)));
        outboundState.selection.forEach((id) => {
          if (!ids.has(id)) outboundState.selection.delete(id);
        });
      }
      renderOutboundRows();
      updateOutboundPaginationUI();
    } catch (err) {
      console.error(err);
      if (outboundTableBody)
        outboundTableBody.innerHTML = `<tr><td colspan="7" class="px-4 py-8 text-center text-red-500 text-sm">${escapeHTML(err.message || '加载失败')}</td></tr>`;
    } finally {
      outboundState.loading = false;
    }
  }

  // 通用 PDF 预览（复用验收弹窗）
  async function previewPDF(ids, url, localState, reloadFn, opts) {
    if (!ids || !ids.length) return;
    const title = (opts && opts.title) || '打印预览';
    const subtitle = (opts && opts.subtitle) || '';
    const filename = (opts && opts.filename) || '打印.pdf';
    if (modalTitleEl) modalTitleEl.textContent = title;
    if (modalSubtitleEl) modalSubtitleEl.textContent = subtitle;
    if (modalDownload) modalDownload.setAttribute('download', filename);
    resetPreview();
    toggleModal(true);
    try {
      const res = await fetch(url, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ids }),
      });
      if (!res.ok) throw new Error('生成失败');
      const blob = await res.blob();
      const pdfUrl = URL.createObjectURL(blob);
      if (modalFrame) modalFrame.src = pdfUrl;
      if (modalFrameWrap) modalFrameWrap.classList.remove('hidden');
      if (modalDownload) {
        modalDownload.href = pdfUrl;
        modalDownload.classList.remove('hidden');
      }
      localState.selection.clear();
      if (typeof reloadFn === 'function') await reloadFn(true);
    } catch (err) {
      if (modalError) {
        modalError.textContent = err.message || '生成失败';
        modalError.classList.remove('hidden');
      }
    } finally {
      if (modalLoading) modalLoading.classList.add('hidden');
    }
  }

  // 事件绑定：出库
  outboundStatusButtons.forEach((btn) => {
    btn.addEventListener('click', () => {
      const targetStatus = btn.dataset.outboundStatus;
      outboundState.status = targetStatus;
      toggleStatusButtons(outboundStatusButtons, targetStatus);
      outboundState.page = 1;
      loadOutbound(true);
    });
  });
  // 初始化状态按钮样式
  toggleStatusButtons(outboundStatusButtons, outboundState.status);
  if (outboundSearchBtn) {
    outboundSearchBtn.addEventListener('click', () => {
      outboundState.keyword = (outboundKeywordInput && outboundKeywordInput.value.trim()) || '';
      outboundState.start = (outboundStartInput && outboundStartInput.value) || '';
      outboundState.end = (outboundEndInput && outboundEndInput.value) || '';
      outboundState.page = 1;
      loadOutbound(true);
    });
  }
  if (outboundCheckAll) {
    outboundCheckAll.addEventListener('change', () => {
      if (outboundCheckAll.checked) outboundState.rows.forEach((r) => outboundState.selection.add(String(r.id)));
      else outboundState.rows.forEach((r) => outboundState.selection.delete(String(r.id)));
      renderOutboundRows();
    });
  }
  if (outboundPrevBtn) {
    outboundPrevBtn.addEventListener('click', () => {
      if (outboundState.page <= 1) return;
      outboundState.page -= 1;
      loadOutbound(true);
    });
  }
  if (outboundNextBtn) {
    outboundNextBtn.addEventListener('click', () => {
      if (outboundState.page >= outboundState.totalPages) return;
      outboundState.page += 1;
      loadOutbound(true);
    });
  }
  if (outboundPrintBtn) {
    outboundPrintBtn.addEventListener('click', () => {
      const ids = Array.from(outboundState.selection);
      if (!ids.length) return;
      previewPDF(ids, '/api/print/asset-outbound/export', outboundState, loadOutbound, { title: '出库单打印预览', subtitle: '按所选资产生成的出库单 PDF。', filename: '出库单.pdf' });
    });
  }

  // 初次加载
  loadLabels();
  loadAcceptance();
  // 其他 tab 延迟到切换时加载
}
if (typeof window.qsa === "undefined") {
  window.qsa = function (selector, scope = document) {
    return Array.from((scope || document).querySelectorAll(selector));
  };
}
if (typeof window.fetchJSON === "undefined") {
  window.fetchJSON = async function (url, options = {}) {
    const opts = { ...options };
    opts.headers = opts.headers || {};
    if (opts.body && !opts.headers["Content-Type"]) {
      opts.headers["Content-Type"] = "application/json";
    }
    const res = await fetch(url, opts);
    const data = await res.json();
    return { data };
  };
}

if (typeof window.escapeHTML === "undefined") {
  window.escapeHTML = function (value) {
    if (value == null) return "";
    return String(value)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;/")
      .replace(/>/g, "&gt;/")
      .replace(/"/g, "&quot;/")
      .replace(/'/g, "&#39;");
  };
}
