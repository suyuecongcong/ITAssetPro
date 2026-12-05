// 后台盘点管理页


function initAdminInventoryPage() {

  const root = qs("#adminInventoryPage");
  const statusEl = qs("#inventoryPlanStatus");
  const reloadBtn = qs("#inventoryPlanReload");
  const createBtn = qs("#inventoryPlanCreateBtn");
  const planListEl = qs("#inventoryPlanList");
  const planCountEl = qs("#inventoryPlanCount");
  const planSearchInput = qs("#inventoryPlanSearch");
  const planFiltersWrap = qs("#inventoryPlanFilters");
  const titleEl = qs("#inventoryPlanTitle");
  const metaEl = qs("#inventoryPlanMeta");
  const summaryEls = {
    total: qs("#inventoryStatTotal"),
    pending: qs("#inventoryStatPending"),
    completed: qs("#inventoryStatCompleted"),
    expired: qs("#inventoryStatExpired"),
  };
  const summaryFilters = document.querySelectorAll(".task-summary-filter");
  const taskBody = qs("#inventoryTaskBody");
  const taskCountEl = qs("#inventoryTaskCount");
  const viewTasksBtn = qs("#inventoryPlanViewTasks");
  const downloadPhotosBtn = qs("#inventoryPlanDownloadPhotos");
  const editBtn = qs("#inventoryPlanEdit");
  const cancelBtn = qs("#inventoryPlanCancelBtn");
  const taskFilterStatus = qs("#inventoryTaskFilterStatus");
  const taskSortSelect = qs("#inventoryTaskSort");
  const taskKeywordInput = qs("#inventoryTaskKeyword");
  const taskFilterClear = qs("#inventoryTaskFilterClear");
  const taskExportBtn = qs("#inventoryTaskExport");
  const inventoryAdminPagination = qs("#inventoryAdminPagination");
  const inventoryAdminTotalEl = qs("#inventoryAdminTotal");
  const inventoryAdminTotalPagesEl = qs("#inventoryAdminTotalPages");
  const inventoryAdminCurrentPageEl = qs("#inventoryAdminCurrentPage");
  const inventoryAdminTotalPagesDisplayEl = qs("#inventoryAdminTotalPagesDisplay");
  const inventoryAdminPrevPageBtn = qs("#inventoryAdminPrevPage");
  const inventoryAdminNextPageBtn = qs("#inventoryAdminNextPage");
  const inventoryAdminPageSizeSelect = qs("#inventoryAdminPageSize");
  const inventoryAdminGotoPageInput = qs("#inventoryAdminGotoPage");
  const inventoryAdminGotoBtn = qs("#inventoryAdminGotoBtn");
  const healthCompletionEl = qs("#inventoryHealthCompletion");
  const healthCompletionMetaEl = qs("#inventoryHealthCompletionMeta");
  const healthOverdueEl = qs("#inventoryHealthOverdue");
  const healthOverdueMetaEl = qs("#inventoryHealthOverdueMeta");
  const healthExceptionEl = qs("#inventoryHealthException");
  const healthExceptionMetaEl = qs("#inventoryHealthExceptionMeta");
  const healthCoverageEl = qs("#inventoryHealthCoverage");
  const healthCoverageMetaEl = qs("#inventoryHealthCoverageMeta");
  const historyDrawer = qs("#inventoryHistoryDrawer");
  const historyDrawerTitle = qs("#inventoryHistoryTitle");
  const historyDrawerClose = qs("#inventoryHistoryClose");
  const historyResultFilter = qs("#inventoryHistoryResultFilter");
  const historyExportBtn = qs("#inventoryHistoryExport");
  const historyStatusEl = qs("#inventoryHistoryStatus");
  const historyListEl = qs("#inventoryHistoryList");
  const tplPlanEmpty = document.getElementById("tpl-inventory-plan-empty")?.innerHTML || "";
  const tplTaskEmpty = document.getElementById("tpl-inventory-task-empty")?.innerHTML || "";
  const tplHistoryLoading = document.getElementById("tpl-inventory-history-loading")?.innerHTML || "";
  const tplHistoryEmpty = document.getElementById("tpl-inventory-history-empty")?.innerHTML || "";

  function parseSortValue(value) {
    const [by, order] = (value || "").split(".");
    return {
      by: by || "status",
      order: order === "desc" ? "desc" : "asc",
    };
  }

  function applySummaryFilter(status) {
    state.taskFilter.status = status || "all";
    if (taskFilterStatus) taskFilterStatus.value = state.taskFilter.status;
    state.page = 1;
    loadTasks(state.currentPlanID);
    summaryFilters.forEach((card) => {
      const active = card.dataset.status === state.taskFilter.status;
      card.classList.toggle("ring-2", active);
      card.classList.toggle("ring-blue-200", active);
    });
  }

  const modal = qs("#inventoryPlanModal");
  const modalCloseBtn = qs("#inventoryPlanModalClose");
  const modalCancelBtn = qs("#inventoryPlanCancel");
  const modalSubmitBtn = qs("#inventoryPlanSubmit");
  const modalForm = qs("#inventoryPlanForm");
  const modalTitle = qs("#inventoryPlanModalTitle");
  const modalSubtitle = qs("#inventoryPlanModalSubtitle");
  const nameInput = qs("#inventoryPlanName");
  const dueDateInput = qs("#inventoryPlanDueDate");
  const descInput = qs("#inventoryPlanDescription");
  const planTypeRadios = qsa('input[name="plan_type"]');
  const categoryOptionsEl = qs("#inventoryCategoryOptions");
  const categorySelectAllBtn = qs("#inventoryCategorySelectAll");
  const categoryClearBtn = qs("#inventoryCategoryClear");
  const categoryErrorEl = qs("#inventoryCategoryError");
  const selectAssetsBtn = qs("#inventorySelectAssets");
  const selectedAssetsWrap = qs("#inventorySelectedAssets");
  const assetSummary = qs("#inventoryAssetSummary");
  const formError = qs("#inventoryPlanFormError");
  const formInfo = qs("#inventoryPlanFormInfo");

  const assetModal = qs("#inventoryAssetModal");
  const assetModalCloseBtn = qs("#inventoryAssetModalClose");
  const assetSearchInput = qs("#inventoryAssetSearch");
  const assetStatusFilter = qs("#inventoryAssetStatusFilter");
  const assetDeptFilter = qs("#inventoryAssetDeptFilter");
  const assetTableBody = qs("#inventoryAssetTable");
  const assetSelectAll = qs("#inventoryAssetSelectAll");
  const assetSelectionCount = qs("#inventoryAssetSelectionCount");
  const assetClearBtn = qs("#inventoryAssetClear");
  const assetApplyBtn = qs("#inventoryAssetApply");

  const state = {
    plans: [],
    filteredPlans: [],
    currentPlanID: null,
    editingPlanId: null,
    tasks: [],
    assets: [],
    categories: [],
    selectedCategories: new Set(),
    assetDepartments: [],
    assetSelection: new Set(),
    loadingPlans: false,
    loadingTasks: false,
    creatingPlan: false,
    page: 1,
    pageSize: inventoryAdminPageSizeSelect ? parseInt(inventoryAdminPageSizeSelect.value, 10) || 20 : 20,
    total: 0,
    planFilter: "all",
    health: null,
    taskFilter: {
      status: "all",
      keyword: "",
      sortBy: "status",
      sortOrder: "asc",
    },
    history: {
      assetId: null,
      assetName: "-",
      loading: false,
      filter: "all",
      records: [],
    },
  };
  const categoryLabelMap = {};

  function bindTaskHistoryButtons() {
    if (!taskBody || !historyDrawer) return;
    taskBody.querySelectorAll('[data-task-history]').forEach((btn) => {
      btn.addEventListener("click", () => {
        const assetId = btn.dataset.assetId;
        if (!assetId) {
          modalAlert("该任务缺少资产编号，无法查看历史");
          return;
        }
        const assetName = btn.dataset.assetName || "-";
        openHistoryDrawer(assetId, assetName);
      });
    });
  }

  function bindTaskRollbackButtons() {
    if (!taskBody) return;
    taskBody.querySelectorAll('[data-task-rollback]').forEach((btn) => {
      btn.addEventListener("click", async () => {
        const taskId = btn.dataset.taskId;
        const taskStatus = String(btn.dataset.taskStatus || "").trim();
        if (!taskId) return;
        const confirmText =
          taskStatus === "expired"
            ? "确定要重新下发该逾期盘点任务吗？重新下发后，员工会重新收到盘点待办。"
            : "确定要重新下发该已完成盘点任务吗？重新下发后，将回退本次盘点结果并要求员工重新盘点。";
        if (!confirm(confirmText)) return;
        btn.disabled = true;
        btn.textContent = "下发中...";
        try {
          const { data } = await fetchJSON(`/admin/api/inventory/tasks/${taskId}/rollback`, {
            method: "POST",
          });
          if (!data || data.code !== 0) {
            throw new Error((data && data.message) || "重新下发失败");
          }
          showStatus("success", data.message || "重新下发成功");
          if (state.currentPlanID) loadTasks(state.currentPlanID);
        } catch (err) {
          showStatus("error", err.message || "重新下发失败");
          btn.disabled = false;
          btn.textContent = "重新下发";
        }
      });
    });
  }

  function openHistoryDrawer(assetId, assetName) {
    if (!historyDrawer) return;
    state.history.assetId = assetId;
    state.history.assetName = assetName;
    if (historyDrawerTitle) historyDrawerTitle.textContent = assetName || "-";
    historyDrawer.classList.remove("hidden");
    historyDrawer.classList.add("is-open");
    historyDrawer.setAttribute("aria-hidden", "false");
    loadHistoryRecords(assetId);
  }

  function closeHistoryDrawer() {
    if (!historyDrawer) return;
    historyDrawer.classList.remove("is-open");
    historyDrawer.classList.add("hidden");
    historyDrawer.setAttribute("aria-hidden", "true");
    state.history.assetId = null;
    state.history.records = [];
    if (historyListEl) {
      historyListEl.innerHTML = '<p class="text-sm text-gray-400">尚未加载记录</p>';
    }
    setHistoryStatus("", "");
  }

  async function loadHistoryRecords(assetId) {
    if (!assetId || !historyListEl) return;
    state.history.loading = true;
    setHistoryStatus("info", "加载中...");
    historyListEl.innerHTML = tplHistoryLoading;
    try {
      const params = new URLSearchParams();
      if (state.history.filter && state.history.filter !== "all") {
        params.set("result", state.history.filter);
      }
      const { data } = await fetchJSON(`/admin/api/inventory/assets/${assetId}/history?${params.toString()}`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载历史失败");
      }
      const payload = data.data || data;
      const records = Array.isArray(payload.records) ? payload.records : Array.isArray(payload) ? payload : [];
      state.history.records = records;
      renderHistoryList(records);
      setHistoryStatus("", "");
    } catch (err) {
      renderHistoryList([]);
      setHistoryStatus("error", err.message || "加载历史失败");
    } finally {
      state.history.loading = false;
    }
  }

  function renderHistoryList(records) {
    if (!historyListEl) return;
    if (!records.length) {
      historyListEl.innerHTML = tplHistoryEmpty;
      return;
    }
    const tpl = document.getElementById("tpl-inventory-history-item")?.innerHTML || "";
    const map = {
      matched: { label: "正常", className: "text-emerald-600" },
      missing: { label: "缺失", className: "text-rose-600" },
      mismatch: { label: "异常", className: "text-amber-600" },
    };
    historyListEl.innerHTML = records
      .map((record) => {
        const meta = map[record.result] || { label: record.result || "-", className: "text-gray-600" };
        const executor = escapeHTML(record.checked_by_name || record.checked_by || "-");
        const ip = escapeHTML(record.client_ip || "-");
        const remark = escapeHTML(record.message || record.remark || "-");
        const when = formatDateShort(record.checked_at || record.created_at);
        const photoLinks = buildInventoryHistoryPhotoLinks(record);
        return renderTemplate(tpl, {
          executor,
          ip,
          resultClass: meta.className,
          resultLabel: escapeHTML(meta.label),
          when: escapeHTML(when),
          remark,
          photoLinks,
        });
      })
      .join("");
  }

  function buildInventoryHistoryPhotoLinks(record) {
    if (!record || typeof record !== "object") return "";
    const links = [
      { label: "资产标签", url: record.label_photo_url },
      { label: "序列号", url: record.serial_photo_url },
      { label: "总体", url: record.overview_photo_url },
    ].filter((item) => typeof item.url === "string" && item.url.trim());
    if (!links.length) return "";
    return links
      .map((item) => {
        const href = escapeHTML(item.url.trim());
        const text = escapeHTML(item.label);
        return `<a href="${href}" target="_blank" rel="noopener" class="text-blue-600 hover:text-blue-800 underline mr-2">${text}</a>`;
      })
      .join("");
  }

  function setHistoryStatus(type, message) {
    if (!historyStatusEl) return;
    if (!message) {
      historyStatusEl.className = "alert hidden";
      historyStatusEl.textContent = "";
      return;
    }
    const map = { info: "alert alert-info", success: "alert alert-success", error: "alert alert-error" };
    historyStatusEl.className = map[type] || "alert alert-info";
    historyStatusEl.textContent = message;
    historyStatusEl.classList.remove("hidden");
  }

  function exportHistoryRecords() {
    if (!state.history.records || !state.history.records.length) {
      modalAlert("暂无记录可导出");
      return;
    }
    const rows = state.history.records.map((record) => [
      record.asset_no || "",
      record.asset_name || state.history.assetName || "",
      record.result || "",
      record.checked_by_name || record.checked_by || "",
      formatDateShort(record.checked_at || record.created_at) || "",
      record.message || record.remark || "",
      record.client_ip || "",
      record.label_photo_url || "",
      record.serial_photo_url || "",
      record.overview_photo_url || "",
    ]);
    const header = ["资产编号", "资产名称", "结果", "执行人", "时间", "备注", "IP", "资产标签照片", "设备序列号照片", "总体照片"];
    const csv = [header, ...rows]
      .map((cols) =>
        cols
          .map((col) => {
            const val = (col || "").replace(/"/g, '""');
            return `"${val}"`;
          })
          .join(",")
      )
      .join("\n");
    downloadBlob(new Blob(["\ufeff" + csv], { type: "text/csv;charset=utf-8;" }), `资产盘点历史_${Date.now()}.csv`);
  }

  async function ensureCategoriesLoaded() {
    if (state.categories && state.categories.length) {
      renderCategoryOptions();
      return;
    }
    if (!categoryOptionsEl) return;
    categoryOptionsEl.innerHTML = '<div class="text-sm text-gray-400">加载类别...</div>';
    try {
      const { data } = await fetchJSON("/admin/api/categories");
      const list = (data && data.data) || data || [];
      state.categories = list;
      categoryLabelMap.clear && categoryLabelMap.clear();
      list.forEach((item) => {
        categoryLabelMap[item.value] = item.label || item.name || item.value;
      });
      renderCategoryOptions();
    } catch (err) {
      categoryOptionsEl.innerHTML = `<div class="text-sm text-rose-500">${escapeHTML(err.message || "加载类别失败")}</div>`;
    }
  }


  function renderCategoryOptions() {
    if (!categoryOptionsEl) return;
    if (!state.categories.length) {
      categoryOptionsEl.innerHTML = '<div class="text-sm text-gray-400">暂无类别</div>';
      return;
    }
    const tpl = document.getElementById("tpl-inventory-category-option")?.innerHTML || "";
    categoryOptionsEl.innerHTML = state.categories
      .map((cat) =>
        renderTemplate(tpl, {
          value: escapeHTML(cat.value),
          label: escapeHTML(cat.label || cat.name || cat.value),
        }),
      )
      .join("");

    categoryOptionsEl.querySelectorAll("input[type=checkbox][data-category-value]").forEach((checkbox) => {
      const val = checkbox.dataset.categoryValue;
      checkbox.checked = state.selectedCategories.has(val);
      checkbox.disabled = Boolean(state.editingPlanId);
      checkbox.addEventListener("input", () => {
        if (!val) return;
        if (checkbox.checked) state.selectedCategories.add(val);
        else state.selectedCategories.delete(val);
        renderAssetTable();
      });
    });
  }

  function selectAllInventoryCategories() {
    state.selectedCategories.clear();
    (state.categories || []).forEach((cat) => {
      const value = String((cat && cat.value) || "").trim();
      if (value) state.selectedCategories.add(value);
    });
    renderCategoryOptions();
    renderAssetTable();
  }

  function clearInventoryCategories() {
    state.selectedCategories.clear();
    renderCategoryOptions();
    renderAssetTable();
  }

  function parseInitialPlans() {
    try {
      const attr = (root && root.dataset && root.dataset.initPlans) || null;
      if (!attr) return;
      const parsed = JSON.parse(attr);
      if (Array.isArray(parsed)) {
        state.plans = parsed;
        state.filteredPlans = parsed.slice();
      }
    } catch (err) {
      console.warn("failed to parse initial plans", err);
    } finally {
      root && root.dataset && delete root.dataset.initPlans;
    }
  }

  function showStatus(type, message) {
    if (!statusEl) return;
    if (!message) {
      statusEl.classList.add("hidden");
      statusEl.textContent = "";
      return;
    }
    statusEl.classList.remove("hidden");
    statusEl.classList.remove("alert-info", "alert-success", "alert-error");
    const map = { info: "alert-info", success: "alert-success", error: "alert-error" };
    statusEl.classList.add(map[type] || "alert-info");
    statusEl.textContent = message;
  }

  function hideStatus() {
    showStatus("", "");
  }

  function formatDateShort(value) {
    if (!value) return "-";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return "-";
    return date.toLocaleDateString("zh-CN");
  }

  function formatStatus(status) {
    const map = {
      draft: { label: "草稿", className: "bg-gray-100 text-gray-600" },
      running: { label: "进行中", className: "bg-blue-100 text-blue-700" },
      completed: { label: "已完成", className: "bg-emerald-100 text-emerald-700" },
      cancelled: { label: "已撤销", className: "bg-red-100 text-red-700" },
    };
    return map[status] || { label: status || "-", className: "bg-gray-100 text-gray-600" };
  }

  function formatTaskStatus(status) {
    const map = {
      pending: { label: "待盘点", className: "bg-amber-50 text-amber-600" },
      completed: { label: "已完成", className: "bg-emerald-50 text-emerald-600" },
      expired: { label: "已逾期", className: "bg-rose-50 text-rose-600" },
    };
    return map[status] || { label: status || "-", className: "bg-gray-50 text-gray-600" };
  }

  function renderPlanList() {
    if (!planListEl) return;
    if (!state.filteredPlans.length) {
      planListEl.innerHTML = tplPlanEmpty;
      planCountEl && (planCountEl.textContent = "");
      return;
    }

    planCountEl && (planCountEl.textContent = `共 ${state.filteredPlans.length} 个计划`);

    const tpl = document.getElementById("tpl-inventory-plan-card")?.innerHTML || "";
    planListEl.innerHTML = state.filteredPlans
      .map((plan) => {
        const selected = state.currentPlanID && String(state.currentPlanID) === String(plan.id);
        const statusMeta = formatStatus(plan.status);
        return renderTemplate(tpl, {
          activeClass: selected ? "border-blue-400 bg-blue-50 shadow-sm" : "border-gray-200 hover:border-blue-200",
          planId: escapeHTML(plan.id),
          planName: escapeHTML(plan.name || "-"),
          statusClass: escapeHTML(statusMeta.className),
          statusLabel: escapeHTML(statusMeta.label),
          dueDate: escapeHTML(formatDateShort(plan.due_date)),
          taskTotal: escapeHTML((plan.task_stats && plan.task_stats.total) || 0),
          taskPending: escapeHTML((plan.task_stats && plan.task_stats.pending) || 0),
          taskExpired: escapeHTML((plan.task_stats && plan.task_stats.expired) || 0),
        });
      })
      .join("");

    planListEl.querySelectorAll("[data-plan-id]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const planID = btn.dataset.planId;
        selectPlan(planID);
      });
    });
  }

  // 绑定盘点分页事件（管理端）
  bindInventoryAdminPaginationEvents();

  function updateSummary(stats) {
    const total = stats ? stats.total : "-";
    summaryEls.total && (summaryEls.total.textContent = total);
    summaryEls.pending && (summaryEls.pending.textContent = stats ? stats.pending : "-");
    summaryEls.completed && (summaryEls.completed.textContent = stats ? stats.completed : "-");
    summaryEls.expired && (summaryEls.expired.textContent = stats ? stats.expired : "-");
  }

  function renderTaskTable(tasks) {
    if (!taskBody) return;
    const tpl = qs('#inventoryTaskRowTemplate');
    if (!tasks || !tasks.length) {
      taskBody.innerHTML = tplTaskEmpty;
      taskCountEl && (taskCountEl.textContent = "0 条任务");
      updateInventoryAdminPaginationUI();
      return;
    }
    if (!tpl || !tpl.content) return;

    const frag = document.createDocumentFragment();
    tasks.forEach((task) => {
      const clone = tpl.content.firstElementChild.cloneNode(true);
      const assetNo = task.asset_no || "";
      const assetModel = task.asset_model || "-";
      const assetCategory = task.asset_category || "-";
      const dueDate = formatDateShort(task.due_date);
      const remark = task.remark ? task.remark : "-";
      const lastResult = task.last_result || "-";
      const lastMessage = task.last_message || "";
      const checkedBy = task.checked_by_name || "-";
      const clientIP = task.client_ip || "-";
      const checkedAt = task.checked_at ? formatDateShort(task.checked_at) : "-";

      const statusMeta = formatTaskStatus(task.status);

      const resultLabelMap = {
        matched: { label: "正常", className: "bg-emerald-50 text-emerald-600" },
        missing: { label: "缺失", className: "bg-rose-50 text-rose-600" },
        mismatch: { label: "异常", className: "bg-amber-50 text-amber-700" },
      };
      const resultMeta = resultLabelMap[lastResult] || { label: lastResult || "-", className: "bg-gray-50 text-gray-600" };

      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) el.textContent = text;
      };
      setText('.js-task-asset', task.asset_name || '-');
      setText('.js-task-asset-model', assetModel);
      setText('.js-task-asset-no', assetNo);
      setText('.js-task-asset-category', assetCategory);
      setText('.js-task-responsible', task.assignee_name || '-');
      setText('.js-task-due', dueDate);
      setText('.js-task-result', resultMeta.label || '-');
      setText('.js-task-message', lastMessage || '');
      setText('.js-task-checked-by', checkedBy);
      setText('.js-task-ip', clientIP ? `IP: ${clientIP}` : '');
      setText('.js-task-checked-at', checkedAt);
      setText('.js-task-workflow', task.workflow_id || '-');
      setText('.js-task-remark', remark);

      const statusEl = clone.querySelector('.js-task-status');
      if (statusEl) {
        statusEl.textContent = statusMeta.label;
        statusEl.className = `js-task-status inline-flex text-xs font-medium px-2 py-1 rounded-full ${statusMeta.className}`;
      }

      if (task.status === "expired") {
        clone.classList.add("bg-rose-50/70");
      }

      const resultEl = clone.querySelector('.js-task-result');
      if (resultEl) {
        resultEl.className = `js-task-result inline-flex text-xs font-medium px-2 py-1 rounded-full ${resultMeta.className}`;
      }

      const msgEl = clone.querySelector('.js-task-message');
      if (msgEl) {
        msgEl.textContent = lastMessage || '';
        msgEl.classList.toggle('hidden', !lastMessage);
      }

      const historyBtn = clone.querySelector('[data-task-history]');
      if (historyBtn) {
        historyBtn.dataset.assetId = task.asset_id || task.assetId || '';
        historyBtn.dataset.assetName = task.asset_name || task.name || '-';
      }

      // 已完成任务显示回退按钮
      const rollbackBtn = clone.querySelector('[data-task-rollback]');
      if (rollbackBtn) {
        if (task.status === 'completed' || task.status === 'expired') {
          rollbackBtn.classList.remove('hidden');
          rollbackBtn.dataset.taskId = task.id || '';
          rollbackBtn.dataset.taskStatus = task.status || '';
          rollbackBtn.textContent = "重新下发";
        }
      }

      // 存储任务数据供照片预览使用
      clone.taskData = task;

      frag.appendChild(clone);
    });

    taskBody.innerHTML = '';
    taskBody.appendChild(frag);
    taskCountEl && (taskCountEl.textContent = `${state.total || tasks.length} 条任务`);
    bindTaskHistoryButtons();
    bindTaskPhotoPreviews();
    bindTaskRollbackButtons();
    updateInventoryAdminPaginationUI();
  }

  // 照片统计功能
  async function loadPhotoStats(planID) {
    if (!planID) return;
    try {
      const { data } = await fetchJSON(`/admin/api/inventory/plans/${planID}/photos/stats`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载照片统计失败");
      }
      const stats = data.data;
      renderPhotoStats(stats);
    } catch (err) {
      console.error("loadPhotoStats failed", err);
      hidePhotoStats();
    }
  }

  function renderPhotoStats(stats) {
    const photoStatsEl = qs("#inventoryPhotoStats");
    if (!photoStatsEl || !stats) return;

    photoStatsEl.classList.remove("hidden");
    qs("#photoStatsTotal") && (qs("#photoStatsTotal").textContent = stats.total_tasks || 0);
    qs("#photoStatsCompleted") && (qs("#photoStatsCompleted").textContent = stats.completed_tasks || 0);
    qs("#photoStatsWithPhotos") && (qs("#photoStatsWithPhotos").textContent = stats.tasks_with_photos || 0);
    qs("#photoStatsWithoutPhotos") && (qs("#photoStatsWithoutPhotos").textContent = stats.tasks_without_photos || 0);
    qs("#photoStatsTotalPhotos") && (qs("#photoStatsTotalPhotos").textContent = stats.total_photos || 0);
    qs("#photoStatsLabel") && (qs("#photoStatsLabel").textContent = stats.label_photos || 0);
    qs("#photoStatsSerial") && (qs("#photoStatsSerial").textContent = stats.serial_photos || 0);
    qs("#photoStatsOverview") && (qs("#photoStatsOverview").textContent = stats.overview_photos || 0);

    const completenessEl = qs("#inventoryPhotoStatsCompleteness");
    if (completenessEl) {
      const completeness = stats.photo_completeness || 0;
      completenessEl.textContent = `${completeness.toFixed(1)}% 完整度`;
    }
  }

  function hidePhotoStats() {
    const photoStatsEl = qs("#inventoryPhotoStats");
    if (photoStatsEl) {
      photoStatsEl.classList.add("hidden");
    }
  }

  // 任务表格照片缩略图
  function bindTaskPhotoPreviews() {
    const photoCells = taskBody?.querySelectorAll('.js-task-photos');
    if (!photoCells) return;

    photoCells.forEach(cell => {
      const taskData = cell.closest('tr')?.taskData;
      if (!taskData || !taskData.last_photos) return;

      const photos = taskData.last_photos;
      let html = '';

      // 资产标签照片缩略图
      if (photos.label_photo_url) {
        html += `<img src="${photos.label_photo_url}" class="w-8 h-8 rounded object-cover cursor-pointer hover:opacity-80" data-photo-type="label" data-photo-url="${escapeHTML(photos.label_photo_url)}" alt="标签">`;
      }

      // 序列号照片缩略图
      if (photos.serial_photo_url) {
        html += `<img src="${photos.serial_photo_url}" class="w-8 h-8 rounded object-cover cursor-pointer hover:opacity-80" data-photo-type="serial" data-photo-url="${escapeHTML(photos.serial_photo_url)}" alt="序列号">`;
      }

      // 总体照片缩略图
      if (photos.overview_photo_url) {
        html += `<img src="${photos.overview_photo_url}" class="w-8 h-8 rounded object-cover cursor-pointer hover:opacity-80" data-photo-type="overview" data-photo-url="${escapeHTML(photos.overview_photo_url)}" alt="总体">`;
      }

      if (!html) {
        html = '<span class="text-xs text-gray-400">暂无照片</span>';
      }

      cell.innerHTML = html;

      // 绑定点击事件
      const thumbnails = cell.querySelectorAll('img[data-photo-url]');
      thumbnails.forEach(img => {
        img.addEventListener('click', (e) => {
          e.stopPropagation();
          const url = img.dataset.photoUrl;
          const type = img.dataset.photoType;
          openPhotoPreview(taskData, type);
        });
      });
    });
  }

  // 照片预览弹窗
  function openPhotoPreview(taskData, focusType) {
    const modal = qs("#inventoryPhotoPreviewModal");
    if (!modal || !taskData?.last_photos) return;

    const photos = taskData.last_photos;

    // 设置标题
    const titleEl = qs("#inventoryPhotoPreviewTitle");
    const subtitleEl = qs("#inventoryPhotoPreviewSubtitle");
    if (titleEl) titleEl.textContent = `${taskData.asset_name || taskData.asset_no || '资产'} 照片预览`;
    if (subtitleEl) subtitleEl.textContent = `盘点人：${taskData.checked_by_name || '-'} · 时间：${formatDateShort(taskData.checked_at)}`;

    // 显示照片
    setupPhotoImage("label", photos.label_photo_url);
    setupPhotoImage("serial", photos.serial_photo_url);
    setupPhotoImage("overview", photos.overview_photo_url);

    modal.classList.remove("hidden");
    modal.classList.add("flex");
  }

  function setupPhotoImage(type, url) {
    const img = qs(`#inventoryPhoto${capitalize(type)}Img`);
    const placeholder = qs(`#inventoryPhoto${capitalize(type)}Placeholder`);
    const container = qs(`#inventoryPhoto${capitalize(type)}Container`);

    if (url) {
      if (img) {
        img.src = url;
        img.classList.remove("hidden");
        img.onclick = () => openPhotoZoom(url);
      }
      if (placeholder) placeholder.classList.add("hidden");
    } else {
      if (img) img.classList.add("hidden");
      if (placeholder) placeholder.classList.remove("hidden");
    }
  }

  function closePhotoPreview() {
    const modal = qs("#inventoryPhotoPreviewModal");
    if (modal) {
      modal.classList.add("hidden");
      modal.classList.remove("flex");
    }
  }

  // 照片放大查看
  function openPhotoZoom(url) {
    const modal = qs("#inventoryPhotoZoomModal");
    const img = qs("#inventoryPhotoZoomImg");
    if (modal && img && url) {
      img.src = url;
      modal.classList.remove("hidden");
      modal.classList.add("flex");
    }
  }

  function closePhotoZoom() {
    const modal = qs("#inventoryPhotoZoomModal");
    if (modal) {
      modal.classList.add("hidden");
      modal.classList.remove("flex");
      const img = qs("#inventoryPhotoZoomImg");
      if (img) img.src = "";
    }
  }

  function capitalize(str) {
    return str ? str.charAt(0).toUpperCase() + str.slice(1) : "";
  }

  function selectPlan(planID) {
    if (!planID) {
      state.currentPlanID = null;
      titleEl && (titleEl.textContent = "请选择盘点计划");
      metaEl && (metaEl.textContent = "");
      viewTasksBtn && viewTasksBtn.classList.add("hidden");
      downloadPhotosBtn && downloadPhotosBtn.classList.add("hidden");
      editBtn && editBtn.classList.add("hidden");
      cancelBtn && cancelBtn.classList.add("hidden");
      updateSummary(null);
      hidePhotoStats();
      renderTaskTable([]);
      renderPlanList();
      return;
    }
    const plan = state.plans.find((p) => String(p.id) === String(planID));
    if (!plan) {
      showStatus("error", "未找到该计划");
      return;
    }
    state.currentPlanID = plan.id;
    state.page = 1;
    state.total = 0;
    viewTasksBtn && viewTasksBtn.classList.remove("hidden");
    downloadPhotosBtn && downloadPhotosBtn.classList.remove("hidden");
    editBtn && editBtn.classList.remove("hidden");
    cancelBtn && cancelBtn.classList.toggle("hidden", plan.status === "cancelled" || plan.status === "completed");
    loadPhotoStats(plan.id);
    titleEl && (titleEl.textContent = plan.name || "-");
    metaEl &&
      (metaEl.textContent = `截止 ${formatDateShort(plan.due_date)} · 创建人：${plan.created_by ? plan.created_by.real_name || plan.created_by.username || "-" : "-"}`);
    updateSummary(plan.task_stats || { total: "-", pending: "-", completed: "-", expired: "-" });
    renderHealthOverview();
    renderPlanList();
    loadTasks(plan.id);
  }

  function filterPlans(keyword) {
    const kw = (keyword || "").trim().toLowerCase();
    state.filteredPlans = state.plans.filter((plan) => {
      const name = (plan.name || "").toLowerCase();
      const desc = (plan.description || "").toLowerCase();
      const statusMatch = state.planFilter === "all" || plan.status === state.planFilter;
      if (!statusMatch) return false;
      if (!kw) return true;
      return name.includes(kw) || desc.includes(kw);
    });
    renderPlanList();
  }

  async function loadPlans() {
    state.loadingPlans = true;
    showStatus("info", "正在加载计划...");
    try {
      const { data } = await fetchJSON("/admin/api/inventory/plans");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载计划失败");
      }
      const plans = data.data || [];
      state.plans = plans;
      state.filteredPlans = plans.slice();
      renderPlanList();
      if (plans.length && !state.currentPlanID) {
        selectPlan(plans[0].id);
      } else if (!plans.length) {
        selectPlan(null);
      } else {
        selectPlan(state.currentPlanID);
      }
      showStatus("success", "计划已更新");
      setTimeout(hideStatus, 2000);
    } catch (err) {
      showStatus("error", err.message || "加载计划失败");
    } finally {
      state.loadingPlans = false;
    }
  }

  async function loadHealthOverview() {
    if (!healthCompletionEl) return;
    try {
      const { data } = await fetchJSON('/admin/api/inventory/health');
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || '加载健康度失败');
      }
      const metrics = data.data || data || {};
      state.health = metrics;
      renderHealthOverview();
    } catch (err) {
      console.warn('load health overview failed', err);
    }
  }

  function renderHealthOverview() {
    if (!state.health && !state.plans.length) return;
    const fmtPercent = (val) => {
      if (typeof val !== 'number') return '-';
      return `${(val * 100).toFixed(1).replace(/\.0$/, '')}%`;
    };

    let metrics = state.health || {};
    const plan = state.currentPlanID
      ? state.plans.find((p) => String(p.id) === String(state.currentPlanID))
      : state.plans[0];

    if (plan && plan.task_stats) {
      const total = plan.task_stats.total || 0;
      const completed = plan.task_stats.completed || 0;
      const expired = plan.task_stats.expired || 0;
      const completionRate = total > 0 ? completed / total : 0;
      metrics = {
        ...metrics,
        completion_rate: completionRate,
        completion_meta: `完成 ${completed} / ${total}`,
        overdue_tasks: expired,
        overdue_meta: `逾期 ${expired} 条`,
      };
    }

    if (healthCompletionEl) healthCompletionEl.textContent = fmtPercent(metrics.completion_rate);
    if (healthCompletionMetaEl) healthCompletionMetaEl.textContent = metrics.completion_meta || '—';
    if (healthOverdueEl) healthOverdueEl.textContent = metrics.overdue_tasks ?? '-';
    if (healthOverdueMetaEl) healthOverdueMetaEl.textContent = metrics.overdue_meta || '—';
    if (healthExceptionEl) healthExceptionEl.textContent = metrics.exceptions ?? '-';
    if (healthExceptionMetaEl) healthExceptionMetaEl.textContent = metrics.exception_meta || '—';
    if (healthCoverageEl) healthCoverageEl.textContent = fmtPercent(metrics.coverage_rate);
    if (healthCoverageMetaEl) healthCoverageMetaEl.textContent = metrics.coverage_meta || '—';
  }

  function updateInventoryAdminPaginationUI() {
    if (!inventoryAdminPagination) return;
    const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
    const currentPage = state.page;
    const prevDisabled = currentPage <= 1;
    const nextDisabled = currentPage >= totalPages;
    inventoryAdminTotalEl && (inventoryAdminTotalEl.textContent = state.total || 0);
    inventoryAdminTotalPagesEl && (inventoryAdminTotalPagesEl.textContent = totalPages);
    inventoryAdminTotalPagesDisplayEl && (inventoryAdminTotalPagesDisplayEl.textContent = totalPages);
    inventoryAdminCurrentPageEl && (inventoryAdminCurrentPageEl.textContent = currentPage);
    inventoryAdminPrevPageBtn && (inventoryAdminPrevPageBtn.disabled = prevDisabled);
    inventoryAdminNextPageBtn && (inventoryAdminNextPageBtn.disabled = nextDisabled);
    const shouldShow = state.total > 0;
    inventoryAdminPagination.classList.toggle("hidden", !shouldShow);
  }

  function bindInventoryAdminPaginationEvents() {
    if (inventoryAdminPageSizeSelect) {
      inventoryAdminPageSizeSelect.addEventListener("change", () => {
        const size = parseInt(inventoryAdminPageSizeSelect.value, 10);
        if (!Number.isNaN(size) && size > 0) {
          state.pageSize = size;
          state.page = 1;
          loadTasks(state.currentPlanID);
        }
      });
    }
    if (inventoryAdminPrevPageBtn) {
      inventoryAdminPrevPageBtn.addEventListener("click", () => {
        if (state.page > 1) {
          loadTasks(state.currentPlanID, state.page - 1);
        }
      });
    }
    if (inventoryAdminNextPageBtn) {
      inventoryAdminNextPageBtn.addEventListener("click", () => {
        const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
        if (state.page < totalPages) {
          loadTasks(state.currentPlanID, state.page + 1);
        }
      });
    }
    if (inventoryAdminGotoBtn && inventoryAdminGotoPageInput) {
      const handler = () => {
        const target = parseInt(inventoryAdminGotoPageInput.value, 10);
        if (!Number.isNaN(target) && target > 0) {
          loadTasks(state.currentPlanID, target);
        }
      };
      inventoryAdminGotoBtn.addEventListener("click", handler);
      inventoryAdminGotoPageInput.addEventListener("keydown", (e) => {
        if (e.key === "Enter") {
          e.preventDefault();
          handler();
        }
      });
    }
  }

  function exportTasks(planID) {
    if (!planID || !taskExportBtn) return;
    const url = `/admin/api/inventory/plans/${encodeURIComponent(planID)}/tasks/export?ts=${Date.now()}`;
    taskExportBtn.disabled = true;
    taskExportBtn.classList.add("opacity-60", "cursor-not-allowed");
    // 与项目其他导出一致：直接跳转触发下载，避免 iframe 静默吞错
    window.location.href = url;
    setTimeout(() => {
      taskExportBtn.disabled = false;
      taskExportBtn.classList.remove("opacity-60", "cursor-not-allowed");
    }, 1000);
  }

  async function loadTasks(planID, page = state.page) {
    if (!planID) return;
    state.loadingTasks = true;
    state.page = page;
    taskBody.innerHTML = '<tr><td colspan="9" class="px-4 py-6 text-center text-gray-400">任务加载中...</td></tr>';
    try {
      const params = new URLSearchParams({
        page: state.page,
        page_size: state.pageSize,
        sort_by: state.taskFilter.sortBy,
        order: state.taskFilter.sortOrder,
      });
      if (state.taskFilter.status && state.taskFilter.status !== "all") {
        params.set("status", state.taskFilter.status);
      }
      if (state.taskFilter.keyword) {
        params.set("keyword", state.taskFilter.keyword);
      }
      const { data } = await fetchJSON(`/admin/api/inventory/plans/${planID}/tasks?${params.toString()}`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载任务失败");
      }
      const tasks = data.data && data.data.tasks ? data.data.tasks : data.tasks || [];
      const total = data.data && typeof data.data.total === "number" ? data.data.total : data.total || 0;
      const pageSize = data.data && typeof data.data.page_size === "number" ? data.data.page_size : data.page_size || state.pageSize;
      const currentPage = data.data && typeof data.data.page === "number" ? data.data.page : data.page || state.page;
      state.pageSize = pageSize || state.pageSize;
      state.page = currentPage || state.page;
      state.total = total || 0;
      state.tasks = tasks;
      renderTaskTable(tasks);
    } catch (err) {
      renderTaskTable([]);
      showStatus("error", err.message || "加载任务失败");
    } finally {
      state.loadingTasks = false;
    }
  }

  function openPlanModal(mode = "create") {
    if (!modal) return;
    state.editingPlanId = mode === "edit" ? state.currentPlanID : null;
    modal.classList.remove("hidden");
    modal.style.display = "flex";
    modalForm && modalForm.reset();
    if (planTypeRadios && typeof planTypeRadios.forEach === "function") {
      planTypeRadios.forEach((radio) => {
        if (radio.value === "mixed") {
          radio.checked = true;
        }
      });
    }
    state.selectedCategories.clear();
    renderCategoryOptions();
    state.assetSelection.clear();
    renderSelectedAssets();
    setFormInfo("");
    setFormError("");
    modalSubmitBtn && (modalSubmitBtn.disabled = false);
    if (mode === "edit" && state.currentPlanID) {
      const plan = state.plans.find((p) => String(p.id) === String(state.currentPlanID));
      if (plan) {
        modalTitle && (modalTitle.textContent = "编辑盘点计划");
        modalSubtitle && (modalSubtitle.textContent = "仅修改计划名称、说明和截止日期。已分配任务不会重建，未完成任务会按新截止日期继续盘点。");
        if (nameInput) nameInput.value = plan.name || "";
        if (dueDateInput) dueDateInput.value = plan.due_date ? plan.due_date.slice(0, 10) : "";
        if (descInput) descInput.value = plan.description || "";
        setFormInfo("编辑模式下不支持修改盘点类型、盘点类别和资产范围；系统会沿用当前计划任务并续期未完成项。");
        selectAssetsBtn && selectAssetsBtn.setAttribute("disabled", "disabled");
        if (planTypeRadios && typeof planTypeRadios.forEach === "function") {
          planTypeRadios.forEach((radio) => {
            radio.disabled = true;
          });
        }
      }
    } else {
      modalTitle && (modalTitle.textContent = "新建盘点计划");
      modalSubtitle && (modalSubtitle.textContent = "选择资产并自动分配到责任人名下。");
      selectAssetsBtn && selectAssetsBtn.removeAttribute("disabled");
      if (planTypeRadios && typeof planTypeRadios.forEach === "function") {
        planTypeRadios.forEach((radio) => {
          radio.disabled = false;
        });
      }
      setFormInfo("");
    }
    ensureCategoriesLoaded();
  }

  function closePlanModal() {
    if (!modal) return;
    state.editingPlanId = null;
    if (planTypeRadios && typeof planTypeRadios.forEach === "function") {
      planTypeRadios.forEach((radio) => {
        radio.disabled = false;
      });
    }
    modal.classList.add("hidden");
    modal.style.display = "none";
  }

  function openAssetModal() {
    // 资产选择已禁用：提示后直接返回
    setFormInfo("当前盘点按类别执行，无需手动选择资产。");
    return;
  }

  function closeAssetModal() {
    if (!assetModal) return;
    assetModal.classList.add("hidden");
    assetModal.style.display = "none";
  }

  function setFormError(message) {
    if (!formError) return;
    if (!message) {
      formError.classList.add("hidden");
      formError.textContent = "";
    } else {
      formError.classList.remove("hidden");
      formError.textContent = message;
    }
  }

  function setFormInfo(message) {
    if (!formInfo) return;
    if (!message) {
      formInfo.classList.add("hidden");
      formInfo.textContent = "";
    } else {
      formInfo.classList.remove("hidden");
      formInfo.textContent = message;
    }
  }

  async function loadAssetOptions() {
    // 资产选择已禁用：不再加载资产列表
    return;
  }

  function renderAssetDepartments() {
    // 资产选择已禁用：保持空实现
  }

  function formatAssetStatus(status) {
    const map = {
      in_use: "在用",
      idle: "闲置",
      maintenance: "维修中",
      pending_return: "待归还",
    };
    return map[status] || status || "-";
  }

  function renderAssetTable() {
    if (!assetTableBody) return;
    assetTableBody.innerHTML =
      '<tr><td colspan="4" class="px-4 py-8 text-center text-gray-400 text-sm">资产选择已禁用（按类别自动生成）</td></tr>';
    updateAssetSelectionCount();
  }

  function updateAssetSelectionCount() {
    assetSelectionCount && (assetSelectionCount.textContent = "资产选择已禁用");
  }

  function applyAssetSelection() {
    renderSelectedAssets();
    closeAssetModal();
  }

  function renderSelectedAssets() {
    if (!selectedAssetsWrap) return;
    selectedAssetsWrap.innerHTML = "";
    assetSummary && (assetSummary.textContent = "无需选择资产，系统将按类别生成盘点任务");
    assetSelectionCount && (assetSelectionCount.textContent = "资产选择已禁用");
  }

  function getSelectedInventoryCategories() {
    if (!categoryOptionsEl) {
      return Array.from(state.selectedCategories || []);
    }
    const values = new Set();
    qsa('input[type="checkbox"][data-category-value]:checked', categoryOptionsEl).forEach((checkbox) => {
      const value = String((checkbox.dataset && checkbox.dataset.categoryValue) || "").trim();
      if (value) values.add(value);
    });
    if (!values.size && state.selectedCategories && state.selectedCategories.size) {
      state.selectedCategories.forEach((value) => {
        const normalized = String(value || "").trim();
        if (normalized) values.add(normalized);
      });
    }
    return Array.from(values);
  }

  async function submitPlan(evt) {
    evt.preventDefault();
    if (!modalForm || state.creatingPlan) return;
    const name = nameInput ? nameInput.value.trim() : "";
    const dueDate = dueDateInput ? dueDateInput.value : "";
    const description = descInput ? descInput.value.trim() : "";
    const planType =
      (Array.from(planTypeRadios || []).find((r) => r.checked) || {}).value || "mixed";
    const categories = getSelectedInventoryCategories();
    state.selectedCategories = new Set(categories);
    if (!name) {
      setFormError("请输入计划名称");
      return;
    }
    if (!dueDate) {
      setFormError("请选择截止日期");
      return;
    }
    if (!state.editingPlanId && !categories.length) {
      setFormError("请选择至少一个盘点类别");
      return;
    }
    // 按类别盘点，无需选择具体资产
    setFormError("");
    state.creatingPlan = true;
    modalSubmitBtn && (modalSubmitBtn.textContent = "保存中...");
    modalSubmitBtn && (modalSubmitBtn.disabled = true);
    try {
      const todayStr = new Date().toISOString().slice(0, 10);
      if (dueDate < todayStr) {
        throw new Error("截止日期需为今天或之后");
      }
      const payload = {
        name,
        due_date: dueDate,
        description,
        type: planType,
        categories,
        asset_ids: [], // 资产选择功能禁用
      };
      const isEditMode = Boolean(state.editingPlanId);
      const endpoint = isEditMode
        ? `/admin/api/inventory/plans/${state.editingPlanId}`
        : "/admin/api/inventory/plans";
      const requestBody = isEditMode
        ? JSON.stringify({
            name,
            due_date: dueDate,
            description,
          })
        : JSON.stringify(payload);
      const { data } = await fetchJSON(endpoint, {
        method: isEditMode ? "PUT" : "POST",
        body: requestBody,
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || (isEditMode ? "更新计划失败" : "创建计划失败"));
      }
      const skipped = (data.data && data.data.skipped_asset_ids && data.data.skipped_asset_ids.length) || 0;
      const assigned = (data.data && data.data.assigned_task_count) || (data.data && data.data.plan && data.data.plan.task_stats && data.data.plan.task_stats.total) || 0;
      const msg = isEditMode
        ? "计划已更新，未完成盘点任务会按新截止日期继续执行。"
        : skipped
          ? `计划已创建，生成任务 ${assigned} 条；有 ${skipped} 台资产未分派，请补充责任人或选择管理员兜底。`
          : `计划已创建，生成任务 ${assigned} 条。`;
      showStatus("success", msg);
      closePlanModal();
      await loadPlans();
      if (data.data && data.data.plan && data.data.plan.id) {
        selectPlan(data.data.plan.id);
      }
    } catch (err) {
      setFormError(err.message || "保存失败");
    } finally {
      state.creatingPlan = false;
      modalSubmitBtn && (modalSubmitBtn.textContent = "保存");
      modalSubmitBtn && (modalSubmitBtn.disabled = false);
    }
  }

  function attachEvents() {
    reloadBtn && reloadBtn.addEventListener("click", () => loadPlans());
    createBtn &&
      createBtn.addEventListener("click", () => {
        openPlanModal("create");
      });
    selectAssetsBtn &&
      selectAssetsBtn.addEventListener("click", (e) => {
        e.preventDefault();
        setFormInfo("当前盘点按类别执行，无需手动选择资产。");
      });
    cancelBtn &&
      cancelBtn.addEventListener("click", async () => {
        if (!state.currentPlanID) return;
        const ok = await window.modalConfirm("确认撤销该盘点计划？未完成任务将标记为过期。", { danger: true, confirmText: "撤销" });
        if (!ok) return;
        showStatus("info", "正在撤销计划...");
        try {
          const { data } = await fetchJSON(`/admin/api/inventory/plans/${state.currentPlanID}/cancel`, { method: "POST" });
          if (!data || data.code !== 0) {
            throw new Error((data && data.message) || "撤销失败");
          }
          showStatus("success", "计划已撤销");
          await loadPlans();
        } catch (err) {
          showStatus("error", err.message || "撤销失败");
        } finally {
          setTimeout(hideStatus, 2000);
        }
      });
    viewTasksBtn &&
      viewTasksBtn.addEventListener("click", () => {
        if (state.currentPlanID) {
          loadTasks(state.currentPlanID);
        }
      });
    editBtn &&
      editBtn.addEventListener("click", () => {
        if (!state.currentPlanID) return;
        openPlanModal("edit");
      });
    planSearchInput &&
      planSearchInput.addEventListener("input", () => {
        filterPlans(planSearchInput.value);
      });
    if (planFiltersWrap) {
      planFiltersWrap.querySelectorAll('[data-plan-filter]').forEach((btn) => {
        btn.addEventListener('click', () => {
          const target = btn.dataset.planFilter || 'all';
          state.planFilter = target;
          planFiltersWrap.querySelectorAll('[data-plan-filter]').forEach((node) => {
            node.classList.toggle('pill-active', node === btn);
          });
          filterPlans(planSearchInput ? planSearchInput.value : '');
        });
      });
    }
    modalCloseBtn && modalCloseBtn.addEventListener("click", closePlanModal);
    modalCancelBtn && modalCancelBtn.addEventListener("click", closePlanModal);
    modalForm && modalForm.addEventListener("submit", submitPlan);
    selectAssetsBtn && selectAssetsBtn.addEventListener("click", openAssetModal);
    categorySelectAllBtn && categorySelectAllBtn.addEventListener("click", (e) => {
      e.preventDefault();
      selectAllInventoryCategories();
    });
    categoryClearBtn && categoryClearBtn.addEventListener("click", (e) => {
      e.preventDefault();
      clearInventoryCategories();
    });
    assetModalCloseBtn && assetModalCloseBtn.addEventListener("click", closeAssetModal);
    assetSearchInput && assetSearchInput.addEventListener("input", renderAssetTable);
    assetStatusFilter && assetStatusFilter.addEventListener("change", renderAssetTable);
    assetDeptFilter && assetDeptFilter.addEventListener("change", renderAssetTable);
    assetSelectAll &&
      assetSelectAll.addEventListener("input", () => {
        const checkboxes = assetTableBody.querySelectorAll(".inventoryAssetCheckbox");
        checkboxes.forEach((checkbox) => {
          const assetId = checkbox.dataset.assetId;
          if (!assetId) return;
          if (assetSelectAll.checked) {
            checkbox.checked = true;
            state.assetSelection.add(assetId);
          } else {
            checkbox.checked = false;
            state.assetSelection.delete(assetId);
          }
        });
        updateAssetSelectionCount();
      });
    assetClearBtn &&
      assetClearBtn.addEventListener("click", () => {
        state.assetSelection.clear();
        renderAssetTable();
        renderSelectedAssets();
      });
    assetApplyBtn && assetApplyBtn.addEventListener("click", applyAssetSelection);
    document.addEventListener("keydown", (evt) => {
      if (evt.key === "Escape") {
        if (modal && !modal.classList.contains("hidden")) closePlanModal();
        if (assetModal && !assetModal.classList.contains("hidden")) closeAssetModal();
      }
    });
    modal &&
      modal.addEventListener("click", (evt) => {
        if (evt.target === modal) closePlanModal();
      });
    assetModal &&
      assetModal.addEventListener("click", (evt) => {
        if (evt.target === assetModal) closeAssetModal();
      });
    if (historyDrawerClose) {
      historyDrawerClose.addEventListener('click', closeHistoryDrawer);
    }
    if (historyResultFilter) {
      historyResultFilter.addEventListener('change', () => {
        state.history.filter = historyResultFilter.value || 'all';
        if (state.history.assetId) {
          loadHistoryRecords(state.history.assetId, state.history.assetName);
        }
      });
    }
    if (historyExportBtn) {
      historyExportBtn.addEventListener('click', exportHistoryRecords);
    }

    // 照片下载按钮
    if (downloadPhotosBtn) {
      downloadPhotosBtn.addEventListener('click', async () => {
        if (!state.currentPlanID) return;
        try {
          downloadPhotosBtn.disabled = true;
          downloadPhotosBtn.textContent = '下载中...';

          const url = `/admin/api/inventory/plans/${state.currentPlanID}/photos/download`;
          const response = await fetch(url);
          if (!response.ok) {
            throw new Error('下载失败');
          }

          const blob = await response.blob();
          const downloadUrl = window.URL.createObjectURL(blob);
          const a = document.createElement('a');
          a.href = downloadUrl;
          const contentDisposition = response.headers.get('Content-Disposition') || '';
          const utf8Name = contentDisposition.match(/filename\*=UTF-8''([^;]+)/i);
          const plainName = contentDisposition.match(/filename="?([^";]+)"?/i);
          let resolvedName = 'photos.zip';
          if (utf8Name && utf8Name[1]) {
            try {
              resolvedName = decodeURIComponent(utf8Name[1]);
            } catch {
              resolvedName = utf8Name[1];
            }
          } else if (plainName && plainName[1]) {
            resolvedName = plainName[1];
          }
          a.download = resolvedName;
          document.body.appendChild(a);
          a.click();
          document.body.removeChild(a);
          window.URL.revokeObjectURL(downloadUrl);

          showStatus('success', '照片下载成功');
        } catch (err) {
          console.error('downloadPhotos failed', err);
          showStatus('error', err.message || '照片下载失败');
        } finally {
          downloadPhotosBtn.disabled = false;
          downloadPhotosBtn.textContent = '📦 下载照片';
        }
      });
    }

    // 照片预览弹窗关闭
    const photoPreviewClose = qs("#inventoryPhotoPreviewClose");
    const photoPreviewCloseBtn = qs("#inventoryPhotoPreviewCloseBtn");
    const photoZoomClose = qs("#inventoryPhotoZoomClose");

    photoPreviewClose && photoPreviewClose.addEventListener('click', closePhotoPreview);
    photoPreviewCloseBtn && photoPreviewCloseBtn.addEventListener('click', closePhotoPreview);
    photoZoomClose && photoZoomClose.addEventListener('click', closePhotoZoom);

    // ESC键关闭照片弹窗
    document.addEventListener('keydown', (evt) => {
      if (evt.key === 'Escape') {
        closePhotoPreview();
        closePhotoZoom();
      }
    });

    // 点击照片预览弹窗背景关闭
    const photoPreviewModal = qs("#inventoryPhotoPreviewModal");
    const photoZoomModal = qs("#inventoryPhotoZoomModal");

    photoPreviewModal && photoPreviewModal.addEventListener('click', (evt) => {
      if (evt.target === photoPreviewModal) closePhotoPreview();
    });

    photoZoomModal && photoZoomModal.addEventListener('click', (evt) => {
      if (evt.target === photoZoomModal) closePhotoZoom();
    });
  }

  function bootstrap() {
    parseInitialPlans();
    attachEvents();
    bindTaskFilters();
    ensureCategoriesLoaded();
    loadHealthOverview();
    if (!state.plans.length) {
      loadPlans();
    } else {
      renderPlanList();
      selectPlan(state.plans[0] && state.plans[0].id);
    }
  }

  function bindTaskFilters() {
    if (taskFilterStatus) {
      taskFilterStatus.addEventListener("change", () => {
        state.taskFilter.status = taskFilterStatus.value || "all";
        state.page = 1;
        loadTasks(state.currentPlanID);
      });
    }
    if (taskSortSelect) {
      taskSortSelect.addEventListener("change", () => {
        const parsed = parseSortValue(taskSortSelect.value);
        state.taskFilter.sortBy = parsed.by;
        state.taskFilter.sortOrder = parsed.order;
        state.page = 1;
        loadTasks(state.currentPlanID);
      });
    }
    if (taskKeywordInput) {
      taskKeywordInput.addEventListener("input", () => {
        state.taskFilter.keyword = taskKeywordInput.value.trim();
        state.page = 1;
        loadTasks(state.currentPlanID);
      });
    }
    if (taskFilterClear) {
      taskFilterClear.addEventListener("click", () => {
        state.taskFilter = { status: "all", keyword: "", sortBy: "status", sortOrder: "asc" };
        if (taskFilterStatus) taskFilterStatus.value = "all";
        if (taskSortSelect) taskSortSelect.value = "status.asc";
        if (taskKeywordInput) taskKeywordInput.value = "";
        state.page = 1;
        loadTasks(state.currentPlanID);
      });
    }
    if (taskExportBtn) {
      taskExportBtn.addEventListener("click", () => {
        if (!state.currentPlanID) {
          modalAlert("请选择盘点计划后导出");
          return;
        }
        console.debug("inventory export click", state.currentPlanID);
        exportTasks(state.currentPlanID);
      });
    }
  }

  bootstrap();
}


// 后台消息队列页


function initAdminMessageQueuePage() {
  const triggerLabels = {
    immediate: "即时提醒",
    overdue: "逾期提醒",
    asset_receive_confirmed: "资产接收确认",
    asset_receive_admin: "资产接收-资产管理员",
    asset_receive_it_engineer: "资产接收-IT工程师",
    asset_receive_employee: "资产接收-员工确认",
    purchase_entry_asset_admin: "采购入库-资产接收提醒",
    purchase_entry_it_engineer: "采购入库-IT确认提醒",
    purchase_entry_finance: "采购入库-财务建卡提醒",
    scrap_it_engineer: "报废-IT评估提醒",
    scrap_asset_admin: "报废-资产管理员提醒",
    scrap_finance: "报废-财务确认提醒",
    scrap_purchase: "报废-采购处理提醒",
    repair_created: "维修申请提醒",
    upgrade_created: "扩容申请提醒",
    asset_return_created: "资产回收提醒",
    transfer_completed: "资产转移完成提醒",
    purchase_entry_completed: "采购入库完成提醒",
    inventory_overdue: "盘点任务逾期提醒",
    inventory_assigned: "盘点任务下发提醒",
  };
  const roleLabels = {
    purchase: "采购",
    asset_admin: "资产管理员",
    it_engineer: "IT工程师",
    finance: "财务",
    employee: "员工",
    assignee: "负责人",
  };

  const tableBody = qs("#mqTableBody");
  if (!tableBody) return;

  const filterTrigger = qs("#mqFilterTrigger");
  const filterStatus = qs("#mqFilterStatus");
  const filterKeyword = qs("#mqFilterKeyword");
  const searchBtn = qs("#mqSearchBtn");
  const resetBtn = qs("#mqResetBtn");
  const reloadBtn = qs("#mqReloadBtn");

  const totalCountSpan = qs("#mqTotal");
  const totalPagesSpan = qs("#mqTotalPages");
  const totalPagesDisplaySpan = qs("#mqTotalPagesDisplay");
  const currentPageSpan = qs("#mqCurrentPage");
  const totalCardCount = qs("#mqTotalCount");
  const filterSummary = qs("#mqFilterSummary");
  const lastLoadedAt = qs("#mqLastLoadedAt");

  const templateList = qs("#mqTemplateList");
  const templateTitle = qs("#mqTemplateTitle");
  const templateDesc = qs("#mqTemplateDesc");
  const templateBadge = qs("#mqTemplateBadge");
  const templatePreview = qs("#mqTemplatePreview");
  const templateReload = qs("#mqTemplateReload");

  const pageSizeSelect = qs("#mqPageSize");
  const prevBtn = qs("#mqPrevPage");
  const nextBtn = qs("#mqNextPage");
  const gotoPageInput = qs("#mqGotoPage");
  const gotoPageBtn = qs("#mqGotoBtn");

  const state = { page: 1, pageSize: 50, total: 0 };
  const templateState = { items: [], activeId: "" };

  function buildTemplateId(item, index) {
    const raw = item && (item.trigger_type || item.TriggerType);
    return raw || `template-${index}`;
  }

  function formatTemplateLabel(item) {
    return (
      (item && (item.label || item.Label)) || (item && (item.trigger_type || item.TriggerType)) || "未知模板"
    );
  }

  function formatTemplateDesc(item) {
    return (item && (item.description || item.Description)) || "";
  }

  function renderTemplateCard(card) {
    if (!templatePreview) return;
    if (!card) {
      templatePreview.innerHTML =
        '<div class="px-4 py-10 text-center text-gray-400 text-sm">暂无可预览的模板数据</div>';
      return;
    }
    const tpl = document.getElementById("tpl-mq-template-card")?.innerHTML || "";
    const sourceDesc = (card.source && card.source.desc) || (card.Source && card.Source.Desc) || "-";
    const mainTitle = (card.main_title && card.main_title.title) || (card.MainTitle && card.MainTitle.Title) || "-";
    const subTitle = card.sub_title_text || card.SubTitleText || "";
    const cardType = card.card_type || card.CardType || "template";
    const rows = card.horizontal_content_list || card.HorizontalContentList || [];
    const horizontalRows = rows
      .map((row) => {
        const key = (row && (row.keyname || row.KeyName)) || "";
        const value =
          (row && (row.value || row.Value)) ||
          (row && (row.url || row.URL)) ||
          (row && (row.userid || row.UserID)) ||
          "-";
        return `<div class="flex items-center justify-between text-sm"><span class="text-gray-500">${escapeHTML(
          key,
        )}</span><span class="text-gray-900 font-medium">${escapeHTML(value)}</span></div>`;
      })
      .join("");
    let cardAction = "";
    const actionURL = (card.card_action && card.card_action.url) || (card.CardAction && card.CardAction.URL) || "";
    if (actionURL) {
      cardAction = `<a class="inline-flex items-center text-sm text-blue-600 hover:underline" href="${escapeHTML(
        actionURL,
      )}" target="_blank" rel="noopener">查看详情</a>`;
    }
    templatePreview.innerHTML = renderTemplate(tpl, {
      source: escapeHTML(sourceDesc),
      mainTitle: escapeHTML(mainTitle),
      subTitle: escapeHTML(subTitle || "-"),
      cardType: escapeHTML(cardType),
      horizontalRows: horizontalRows || '<div class="text-xs text-gray-400">暂无详情</div>',
      cardAction,
    });
  }

  function selectTemplate(id) {
    const item = templateState.items.find((tpl) => buildTemplateId(tpl, 0) === id);
    if (!item) return;
    templateState.activeId = id;
    if (templateTitle) templateTitle.textContent = formatTemplateLabel(item);
    if (templateDesc) templateDesc.textContent = formatTemplateDesc(item) || "暂无描述";
    if (templateBadge) templateBadge.classList.remove("hidden");
    const card = item.card || item.Card || {};
    renderTemplateCard(card);
    renderTemplateList();
  }

  function renderTemplateList() {
    if (!templateList) return;
    if (!templateState.items.length) {
      templateList.innerHTML = '<div class="px-4 py-6 text-center text-gray-400 text-sm">暂无模板</div>';
      return;
    }
    const tpl = document.getElementById("tpl-mq-template-item")?.innerHTML || "";
    templateList.innerHTML = templateState.items
      .map((item, index) => {
        const id = buildTemplateId(item, index);
        const isActive = id === templateState.activeId;
        return renderTemplate(tpl, {
          id: escapeHTML(id),
          title: escapeHTML(formatTemplateLabel(item)),
          desc: escapeHTML(formatTemplateDesc(item) || "—"),
          tag: escapeHTML(item.trigger_type || item.TriggerType || ""),
          activeClass: isActive ? "bg-blue-50" : "",
        });
      })
      .join("");

    templateList.querySelectorAll("[data-template-id]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const id = btn.getAttribute("data-template-id");
        if (id) selectTemplate(id);
      });
    });
  }

  async function loadTemplates() {
    if (!templateList) return;
    templateList.innerHTML = '<div class="px-4 py-6 text-center text-gray-400 text-sm">加载中...</div>';
    try {
      const { data } = await fetchJSON("/admin/api/message-queue/templates");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载模板失败");
      }
      const payload = Array.isArray(data.data) ? data.data : [];
      templateState.items = payload;
      if (!templateState.activeId && payload.length) {
        templateState.activeId = buildTemplateId(payload[0], 0);
      }
      renderTemplateList();
      if (templateState.activeId) {
        selectTemplate(templateState.activeId);
      }
    } catch (err) {
      templateList.innerHTML =
        `<div class="px-4 py-6 text-center text-red-500 text-sm">${escapeHTML(err.message || "加载失败")}</div>`;
      if (templatePreview) {
        templatePreview.innerHTML = '<div class="px-4 py-10 text-center text-gray-400 text-sm">暂无预览</div>';
      }
    }
  }

  function getFilterSummaryText() {
    const parts = [];
    const triggerText =
      filterTrigger && filterTrigger.value
        ? (filterTrigger.selectedOptions && filterTrigger.selectedOptions[0]
            ? filterTrigger.selectedOptions[0].textContent
            : filterTrigger.value)
        : "全部触发";
    const statusText =
      filterStatus && filterStatus.value
        ? filterStatus.value === "success"
          ? "成功"
          : "失败"
        : "全部状态";
    const keyword = filterKeyword && filterKeyword.value ? filterKeyword.value.trim() : "";
    parts.push(triggerText);
    parts.push(statusText);
    if (keyword) parts.push(`关键词:${keyword}`);
    return parts.filter(Boolean).join(" / ") || "全部";
  }

  function updatePagination() {
    const totalPages = Math.ceil(state.total / state.pageSize) || 1;
    if (currentPageSpan) currentPageSpan.textContent = state.page;
    if (totalPagesSpan) totalPagesSpan.textContent = totalPages;
    if (totalPagesDisplaySpan) totalPagesDisplaySpan.textContent = totalPages;
    if (totalCountSpan) totalCountSpan.textContent = state.total;
    if (prevBtn) prevBtn.disabled = state.page <= 1;
    if (nextBtn) nextBtn.disabled = state.page >= totalPages;
  }

  function renderRows(items) {
    if (!items || !items.length) {
      tableBody.innerHTML =
        '<tr><td colspan="7" class="px-4 py-8 text-center text-gray-400">暂无日志记录</td></tr>';
      return;
    }
    const tpl = document.getElementById("tpl-mq-row")?.innerHTML || "";
    tableBody.innerHTML = items
      .map((log) => {
        const time = log.created_at ? new Date(log.created_at).toLocaleString("zh-CN") : "-";
        const triggerRaw = log.trigger_type || "";
        const trigger = triggerLabels[triggerRaw] || triggerRaw || "-";
        const workflow = log.workflow_id || trigger || "-";
        const role = (() => {
          const raw = log.role || "";
          if (!raw) return "-";
          const parts = raw.split(",").map((r) => r.trim()).filter(Boolean);
          if (!parts.length) return raw || "-";
          return parts
            .map((r) => roleLabels[r] || r)
            .filter(Boolean)
            .join("、");
        })();
        const status =
          log.status === "success"
            ? '<span class="px-2 py-1 text-xs bg-green-100 text-green-700 rounded-full">成功</span>'
            : '<span class="px-2 py-1 text-xs bg-red-100 text-red-700 rounded-full">失败</span>';
        let recipients = log.recipients || "-";
        if (Array.isArray(log.recipient_users) && log.recipient_users.length) {
          recipients = log.recipient_users
            .map((u) => u.real_name || u.username || u.id || "")
            .filter(Boolean)
            .join(", ");
        } else if (typeof recipients === "string") {
          // 尝试截断长的 ID 列表
          if (recipients.length > 80) {
            recipients = recipients.slice(0, 80) + "…";
          }
        }
        if (Array.isArray(log.recipient_users) && log.recipient_users.length === 1) {
          const u = log.recipient_users[0];
          if (u.real_name) recipients = u.real_name;
          else if (u.username) recipients = u.username;
        }
        // 如果依旧没有中文名，fallback 保留原始 recipients
        if (!recipients || recipients === "-") {
          recipients = log.recipients || "-";
        }
        // 再次防止超长
        if (recipients.length > 120) {
          recipients = recipients.slice(0, 117) + "…";
        }
        if (Array.isArray(log.recipient_users) && log.recipient_users.length) {
          // 确保显示姓名优先
          recipients = log.recipient_users
            .map((u) => u.real_name || u.username || u.id || "")
            .filter(Boolean)
            .join(", ");
        }
        const err = log.error_msg || "-";
        return renderTemplate(tpl, {
          time: escapeHTML(time),
          trigger: escapeHTML(trigger),
          workflow: escapeHTML(workflow),
          recipients: escapeHTML(recipients),
          role: escapeHTML(role),
          status,
          err: escapeHTML(err),
        });
      })
      .join("");
  }

  async function loadAutoLogs(page = wecomState.autoLogPage || 1) {
    if (!wecomPanel) return;
    const pageSize = wecomState.autoLogPageSize || 10;
    try {
      const res = await fetchJSON(`/admin/api/wecom-sync/logs?page=${page}&page_size=${pageSize}`);
      if (!res.data || res.data.code !== 0) {
        throw new Error((res.data && res.data.message) || "加载日志失败");
      }
      const payload = res.data.data || {};
      renderAutoLogs({
        logs: payload.items || payload.logs || payload.data || [],
        total: payload.total || 0,
        page: payload.page || page,
        pageSize: payload.page_size || pageSize,
      });
    } catch (err) {
      showWeComStatus("error", err.message || "加载日志失败");
    }
  }

  async function loadWeComMembers(deptId, includeChildren = false) {
    if (!wecomPanel || !deptId) return;
    try {
      showWeComStatus("info", "正在获取企业微信成员...");
      const resp = await fetchJSON(`/api/wecom/departments/${deptId}/members?include_children=${includeChildren ? 1 : 0}`);
      if (!resp.data || resp.data.code !== 0) {
        throw new Error((resp.data && resp.data.message) || "获取成员失败");
      }
      const payload = resp.data.data || {};
      wecomState.members = payload.users || [];
      wecomState.lastDepartmentID = deptId;
      renderWeComMembers();
      showWeComStatus("success", `已获取 ${wecomState.members.length || 0} 位成员`);
    } catch (err) {
      wecomState.members = [];
      renderWeComMembers();
      showWeComStatus("error", err.message || "获取成员失败");
    }
  }

  async function fetchWeComMembers() {
    if (!wecomPanel || !wecomDeptSelect) return;
    const deptId = Number(wecomDeptSelect.value);
    if (!deptId) {
      showWeComStatus("error", "请选择要同步的部门");
      return;
    }
    const includeChildren = !!(wecomIncludeChildren && wecomIncludeChildren.checked);
    const button = wecomFetchBtn;
    try {
      if (button) button.disabled = true;
      showWeComStatus("info", "正在同步企业微信成员...");
      const resp = await fetchJSON(`/api/wecom/departments/${deptId}/sync`, {
        method: "POST",
        body: JSON.stringify({
          department_id: deptId,
          include_children: includeChildren,
        }),
      });
      if (!resp.data || resp.data.code !== 0) {
        throw new Error((resp.data && resp.data.message) || "同步失败");
      }
      const result = resp.data.data || {};
      const summary = `同步完成：新增 ${result.synced || 0}，更新 ${result.updated || 0}，跳过 ${result.skipped || 0}`;
      showWeComStatus("success", summary);
      if (wecomLastSyncAt) {
        wecomLastSyncAt.textContent = new Date().toLocaleString("zh-CN");
      }
      await loadWeComMembers(deptId, includeChildren);
    } catch (err) {
      showWeComStatus("error", err.message || "同步失败");
    } finally {
      if (button) button.disabled = false;
    }
  }

  function showWecomTreeStatus(type, message) {
    if (!wecomDeptTreeStatus) return;
    if (!message) {
      wecomDeptTreeStatus.classList.add("hidden");
      wecomDeptTreeStatus.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    wecomDeptTreeStatus.className = `mb-2 text-xs px-3 py-2 rounded-lg ${styles[type] || styles.info}`;
    wecomDeptTreeStatus.textContent = message;
    wecomDeptTreeStatus.classList.remove("hidden");
  }

  function renderWecomDeptTree() {
    if (!wecomDeptTreeEl) return;

    const tplRoot = document.getElementById("tpl-wecom-dept-root")?.innerHTML || "";
    const tplChildren = document.getElementById("tpl-wecom-dept-children")?.innerHTML || "";
    const tplNode = document.getElementById("tpl-wecom-dept-node")?.innerHTML || "";
    const tplEmpty = document.getElementById("tpl-wecom-dept-empty")?.innerHTML || "";
    const tplTag = document.getElementById("tpl-wecom-dept-tag")?.innerHTML || "";
    const tplCaret = document.getElementById("tpl-wecom-dept-caret")?.innerHTML || "";
    const tplCaretLeaf = document.getElementById("tpl-wecom-dept-caret-leaf")?.innerHTML || "";
    const tplLoading = document.getElementById("tpl-wecom-dept-loading")?.innerHTML || "";

    const childCount = new Map();
    const flat = Array.isArray(state.wecomDepartments) ? state.wecomDepartments : [];
    flat.forEach((d) => {
      const pid = Number(d.parent_id ?? d.ParentID ?? d.parentid ?? 0) || 0;
      if (!childCount.has(pid)) childCount.set(pid, 0);
      childCount.set(pid, childCount.get(pid) + 1);
    });

    const tree = buildTreeFromFlat(flat);
    if (!tree.length) {
      wecomDeptTreeEl.innerHTML = tplEmpty;
      if (wecomDeptTreeCount) wecomDeptTreeCount.textContent = "";
      return;
    }

    const renderTag = (level = 0) => {
      const meta =
        level === 0
          ? { tagClass: "ml-2 text-xs px-2 py-0.5 rounded-full bg-slate-100 text-slate-700", tagText: "一级" }
          : level === 1
          ? { tagClass: "ml-2 text-xs px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-700", tagText: "二级" }
          : { tagClass: "ml-2 text-xs px-2 py-0.5 rounded-full bg-blue-100 text-blue-700", tagText: "子级" };
      return tplTag ? renderTemplate(tplTag, meta) : "";
    };

    const renderCaret = (id, expanded, hasChildren) => {
      if (!hasChildren) return tplCaretLeaf;
      return renderTemplate(tplCaret, {
        id: escapeHTML(id),
        rotate: expanded ? "rotate-90" : "",
      });
    };

    const renderNode = (node, level = 0) => {
      const label = escapeHTML(node.name || `部门 ${node.id}`);
      const children = Array.isArray(node.children) ? node.children : [];
      const expanded = !!state.wecomExpandedIds[node.id];
      const hasChildren = children.length > 0 || (childCount.get(Number(node.id)) || 0) > 0;

      const childList = hasChildren && expanded
        ? renderTemplate(tplChildren, {
            children: [
              children.map((child) => renderNode(child, level + 1)).join(""),
              !children.length && childCount.get(Number(node.id)) ? tplLoading : "",
            ]
              .filter(Boolean)
              .join(""),
          })
        : "";

      return renderTemplate(tplNode, {
        caret: renderCaret(node.id, expanded, hasChildren),
        label,
        tag: renderTag(level),
        id: escapeHTML(node.id),
        indent: String(level * 8),
        childList,
      });
    };

    wecomDeptTreeEl.innerHTML = renderTemplate(tplRoot, {
      children: tree.map((n) => renderNode(n, 0)).join(""),
    });
    if (wecomDeptTreeCount) wecomDeptTreeCount.textContent = `共 ${state.wecomDepartments.length} 个部门`;

    const toggle = (id) => {
      const num = Number(id);
      if (!Number.isFinite(num)) return;
      state.wecomExpandedIds[num] = !state.wecomExpandedIds[num];
      renderWecomDeptTree();
    };

    wecomDeptTreeEl.querySelectorAll(".wecom-tree-toggle").forEach((btn) => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        toggle(btn.dataset.toggleId);
      });
    });

    wecomDeptTreeEl.querySelectorAll(".wecom-tree-row").forEach((row) => {
      row.addEventListener("click", (e) => {
        if (e.target && e.target.closest(".wecom-tree-toggle")) return;
        toggle(row.dataset.toggleId);
      });
    });
  }

  async function loadWecomDeptTree(force = false) {
    if (!wecomDeptTreeEl) return;
    try {
      showWecomTreeStatus("info", "正在加载企业微信部门树...");
      if (!force && state.wecomDepartmentsTree.length) {
        renderWecomDeptTree();
        showWecomTreeStatus("success", "已加载企业微信部门树");
        return;
      }
      const response = await fetchJSON("/api/wecom/departments");
      if (!response.data || response.data.code !== 0) {
        throw new Error((response.data && response.data.message) || "加载企业微信部门失败");
      }
      const payload = response.data.data || {};
      state.wecomDepartments = Array.isArray(payload.departments)
        ? payload.departments
        : Array.isArray(payload.data)
        ? payload.data
        : Array.isArray(payload.department)
        ? payload.department
        : [];
      // 始终使用扁平部门构建树，避免接口返回树结构缺少 children
      state.wecomDepartmentsTree = buildTreeFromFlat(state.wecomDepartments);
      console.debug("WeCom departments loaded", {
        total: state.wecomDepartments.length,
        roots: state.wecomDepartmentsTree.length,
        firstRoot: state.wecomDepartmentsTree[0],
      });
      // 默认展开顶层，其他收起
      state.wecomExpandedIds = {};
      state.wecomDepartmentsTree.forEach((node) => {
        if (node && node.id !== undefined && node.parent_id === 0) {
          state.wecomExpandedIds[node.id] = true;
        }
      });
      renderWecomDeptTree();
      showWecomTreeStatus("success", `已加载 ${state.wecomDepartments.length} 个部门`);
    } catch (err) {
      state.wecomDepartments = [];
      state.wecomDepartmentsTree = [];
      renderWecomDeptTree();
      showWecomTreeStatus("error", err.message || "企业微信部门加载失败");
    }
  }

  async function loadLogs() {
    const params = new URLSearchParams({
      page: state.page,
      page_size: state.pageSize,
      trigger_type: filterTrigger ? filterTrigger.value : "",
      status: filterStatus ? filterStatus.value : "",
      q: filterKeyword ? filterKeyword.value.trim() : "",
    });
    tableBody.innerHTML =
      '<tr><td colspan="7" class="px-4 py-8 text-center text-gray-400">加载中...</td></tr>';
    try {
      const { data } = await fetchJSON(`/admin/api/message-queue/logs?${params.toString()}`);
      const items = data && data.data ? data.data : [];
      state.total = data && typeof data.total === "number" ? data.total : 0;
      state.page = data && typeof data.page === "number" ? data.page : 1;
      renderRows(items);
      updatePagination();
      if (pageSizeSelect) pageSizeSelect.value = String(state.pageSize);
      if (totalCardCount) totalCardCount.textContent = String(state.total || 0);
      if (totalCountSpan) totalCountSpan.textContent = String(state.total || 0);
      if (filterSummary) filterSummary.textContent = getFilterSummaryText();
      if (lastLoadedAt) lastLoadedAt.textContent = new Date().toLocaleString("zh-CN");
    } catch (e) {
      tableBody.innerHTML =
        '<tr><td colspan="7" class="px-4 py-8 text-center text-red-500">加载失败</td></tr>';
    }
  }

  if (pageSizeSelect) {
    const initial = Number(pageSizeSelect.value);
    if (Number.isFinite(initial) && initial > 0) state.pageSize = initial;
    pageSizeSelect.addEventListener("change", () => {
      const v = Number(pageSizeSelect.value);
      state.pageSize = Number.isFinite(v) && v > 0 ? v : 50;
      state.page = 1;
      loadLogs();
    });
  }

  if (prevBtn) {
    prevBtn.addEventListener("click", () => {
      if (state.page <= 1) return;
      state.page -= 1;
      loadLogs();
    });
  }
  if (nextBtn) {
    nextBtn.addEventListener("click", () => {
      const totalPages = Math.ceil(state.total / state.pageSize) || 1;
      if (state.page >= totalPages) return;
      state.page += 1;
      loadLogs();
    });
  }
  if (gotoPageBtn && gotoPageInput) {
    gotoPageBtn.addEventListener("click", () => {
      const val = Number(gotoPageInput.value);
      const totalPages = Math.ceil(state.total / state.pageSize) || 1;
      if (Number.isFinite(val) && val >= 1 && val <= totalPages) {
        state.page = val;
        loadLogs();
      }
    });
  }

  if (searchBtn) {
    searchBtn.addEventListener("click", () => {
      state.page = 1;
      loadLogs();
    });
  }
  if (resetBtn) {
    resetBtn.addEventListener("click", () => {
      if (filterTrigger) filterTrigger.value = "";
      if (filterStatus) filterStatus.value = "";
      if (filterKeyword) filterKeyword.value = "";
      state.page = 1;
      loadLogs();
    });
  }
  if (reloadBtn) {
    reloadBtn.addEventListener("click", () => loadLogs());
  }

  if (templateReload) {
    templateReload.addEventListener("click", () => loadTemplates());
  }

  loadLogs();
  loadTemplates();
}


// 后台权限管理页


function initAdminPermissionsPage() {
  const guestView = document.getElementById("permissionsGuestView");
  const redirectScope = document.getElementById("permissionsRedirectScope");
  const assignableScope = document.getElementById("permissionsAssignableUserScope");
  const idleTimeoutInput = document.getElementById("permissionsIdleTimeout");
  const rolePermissionSections = {
    assign: qsa('[data-permission-role="assign"] input[type="checkbox"]'),
    export: qsa('[data-permission-role="export"] input[type="checkbox"]'),
    import: qsa('[data-permission-role="import"] input[type="checkbox"]'),
    assetEdit: qsa('[data-permission-role="asset-edit"] input[type="checkbox"]'),
    assetDelete: qsa('[data-permission-role="asset-delete"] input[type="checkbox"]'),
    dashboardFinanceTrend: qsa('[data-permission-role="dashboard-finance-trend"] input[type="checkbox"]'),
    dashboardDepartmentCost: qsa('[data-permission-role="dashboard-department-cost"] input[type="checkbox"]'),
    dashboardRecord: qsa('[data-permission-role="dashboard-record"] input[type="checkbox"]'),
    supplierManage: qsa('[data-permission-role="supplier-manage"] input[type="checkbox"]'),
    print: qsa('[data-permission-role="print"] input[type="checkbox"]'),
    repairHandle: qsa('[data-permission-role="repair-handle"] input[type="checkbox"]'),
    returnApprove: qsa('[data-permission-role="return-approve"] input[type="checkbox"]'),
  };
  const reloadBtn = document.getElementById("permissionsReload");
  const saveBtn = document.getElementById("permissionsSave");
  const statusDiv = document.getElementById("permissionsStatus");

  if (!guestView || !saveBtn || !redirectScope || !assignableScope || !idleTimeoutInput) {
    return;
  }

  let lastLoaded = null;

  function showStatus(type, message) {
    if (!statusDiv) return;
    if (!message) {
      statusDiv.classList.add("hidden");
      statusDiv.textContent = "";
      return;
    }
    const styles = {
      success: "alert alert-success",
      error: "alert alert-error",
      info: "alert alert-info",
    };
    statusDiv.className = `${styles[type] || styles.info}`;
    statusDiv.textContent = message;
    statusDiv.classList.remove("hidden");
  }

  async function loadPermissions() {
    return new Promise((resolve, reject) => {
      fetchJSON("/admin/api/permissions")
        .then(({ data }) => {
          if (!data || data.code !== 0) {
            throw new Error((data && data.message) || "加载权限配置失败");
          }
          const cfg = data.data || {};
          guestView.checked = !!cfg.guest_view_asset_detail;
          const scopeVal = (cfg.dashboard_redirect_scope || "").toString().toLowerCase() === "all" ? "all" : "admins";
          redirectScope.value = scopeVal;
          const assignVal = (cfg.assignable_user_scope || "").toString().toLowerCase() === "all" ? "all" : "department";
          assignableScope.value = assignVal;
          const idleVal = Number(cfg.idle_timeout_minutes || 0);
          idleTimeoutInput.value = Number.isFinite(idleVal) && idleVal >= 0 ? String(Math.floor(idleVal)) : "0";

          const assignRoles = new Set((cfg.assign_roles || []).map((r) => String(r)));
          const exportRoles = new Set((cfg.export_roles || []).map((r) => String(r)));
          const importRoles = new Set((cfg.import_roles || []).map((r) => String(r)));
          const assetEditRoles = new Set((cfg.asset_edit_roles || []).map((r) => String(r)));
          const assetDeleteRoles = new Set((cfg.asset_delete_roles || []).map((r) => String(r)));
          const dashboardFinanceTrendRoles = new Set((cfg.dashboard_finance_trend_roles || []).map((r) => String(r)));
          const dashboardDepartmentCostRoles = new Set((cfg.dashboard_department_cost_roles || []).map((r) => String(r)));
          const dashboardRecordRoles = new Set((cfg.dashboard_record_roles || []).map((r) => String(r)));

          rolePermissionSections.assign.forEach((cb) => {
            cb.checked = assignRoles.has(cb.value);
          });
          rolePermissionSections.export.forEach((cb) => {
            cb.checked = exportRoles.has(cb.value);
          });
          rolePermissionSections.import.forEach((cb) => {
            cb.checked = importRoles.has(cb.value);
          });
          rolePermissionSections.assetEdit.forEach((cb) => {
            cb.checked = assetEditRoles.has(cb.value);
          });
          rolePermissionSections.assetDelete.forEach((cb) => {
            cb.checked = assetDeleteRoles.has(cb.value);
          });
          rolePermissionSections.dashboardFinanceTrend.forEach((cb) => {
            cb.checked = dashboardFinanceTrendRoles.has(cb.value);
          });
          rolePermissionSections.dashboardDepartmentCost.forEach((cb) => {
            cb.checked = dashboardDepartmentCostRoles.has(cb.value);
          });
          rolePermissionSections.dashboardRecord.forEach((cb) => {
            cb.checked = dashboardRecordRoles.has(cb.value);
          });
          const supplierManageRoles = new Set((cfg.supplier_manage_roles || []).map((r) => String(r)));
          const printRoles = new Set((cfg.print_roles || []).map((r) => String(r)));
          const repairHandleRoles = new Set((cfg.repair_handle_roles || []).map((r) => String(r)));
          const returnApproveRoles = new Set((cfg.return_approve_roles || []).map((r) => String(r)));
          rolePermissionSections.supplierManage.forEach((cb) => { cb.checked = supplierManageRoles.has(cb.value); });
          rolePermissionSections.print.forEach((cb) => { cb.checked = printRoles.has(cb.value); });
          rolePermissionSections.repairHandle.forEach((cb) => { cb.checked = repairHandleRoles.has(cb.value); });
          rolePermissionSections.returnApprove.forEach((cb) => { cb.checked = returnApproveRoles.has(cb.value); });

          lastLoaded = cfg;
          resolve();
        })
    });
  }

  async function reload() {
    showStatus("info", "正在加载...");
    try {
      await loadPermissions();
      showStatus("success", "已加载");
    } catch (e) {
      showStatus("error", e.message || "加载失败");
    }
  }

  async function save() {
    if (saveBtn) saveBtn.disabled = true;
    showStatus("info", "正在保存...");
    try {
      const collectRoles = (list) => Array.from(list || []).filter((cb) => cb.checked).map((cb) => cb.value);
      const payload = {
        guest_view_asset_detail: !!guestView.checked,
        asset_edit_user_ids: [],
        dashboard_redirect_scope: redirectScope.value,
        assignable_user_scope: assignableScope.value,
        idle_timeout_minutes: Math.max(0, Math.floor(Number(idleTimeoutInput.value || 0) || 0)),
        assign_roles: collectRoles(rolePermissionSections.assign),
        export_roles: collectRoles(rolePermissionSections.export),
        import_roles: collectRoles(rolePermissionSections.import),
        asset_edit_roles: collectRoles(rolePermissionSections.assetEdit),
        asset_delete_roles: collectRoles(rolePermissionSections.assetDelete),
        dashboard_finance_trend_roles: collectRoles(rolePermissionSections.dashboardFinanceTrend),
        dashboard_department_cost_roles: collectRoles(rolePermissionSections.dashboardDepartmentCost),
        dashboard_record_roles: collectRoles(rolePermissionSections.dashboardRecord),
        supplier_manage_roles: collectRoles(rolePermissionSections.supplierManage),
        print_roles: collectRoles(rolePermissionSections.print),
        repair_handle_roles: collectRoles(rolePermissionSections.repairHandle),
        return_approve_roles: collectRoles(rolePermissionSections.returnApprove),
      };
      const { data } = await fetchJSON("/admin/api/permissions", {
        method: "PUT",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "保存失败");
      }
      const cfg = data.data || {};
      guestView.checked = !!cfg.guest_view_asset_detail;
      const scopeVal = (cfg.dashboard_redirect_scope || "").toString().toLowerCase() === "all" ? "all" : "admins";
      redirectScope.value = scopeVal;
      const assignVal = (cfg.assignable_user_scope || "").toString().toLowerCase() === "all" ? "all" : "department";
      assignableScope.value = assignVal;
      const idleVal = Number(cfg.idle_timeout_minutes || 0);
      idleTimeoutInput.value = Number.isFinite(idleVal) && idleVal >= 0 ? String(Math.floor(idleVal)) : "0";
      const assignRoles = new Set((cfg.assign_roles || []).map((r) => String(r)));
      const exportRoles = new Set((cfg.export_roles || []).map((r) => String(r)));
      const importRoles = new Set((cfg.import_roles || []).map((r) => String(r)));
      const assetEditRoles = new Set((cfg.asset_edit_roles || []).map((r) => String(r)));
      const assetDeleteRoles = new Set((cfg.asset_delete_roles || []).map((r) => String(r)));
      const dashboardFinanceTrendRoles = new Set((cfg.dashboard_finance_trend_roles || []).map((r) => String(r)));
      const dashboardDepartmentCostRoles = new Set((cfg.dashboard_department_cost_roles || []).map((r) => String(r)));
      const dashboardRecordRoles = new Set((cfg.dashboard_record_roles || []).map((r) => String(r)));
      rolePermissionSections.assign.forEach((cb) => {
        cb.checked = assignRoles.has(cb.value);
      });
      rolePermissionSections.export.forEach((cb) => {
        cb.checked = exportRoles.has(cb.value);
      });
      rolePermissionSections.import.forEach((cb) => {
        cb.checked = importRoles.has(cb.value);
      });
      rolePermissionSections.assetEdit.forEach((cb) => {
        cb.checked = assetEditRoles.has(cb.value);
      });
      rolePermissionSections.assetDelete.forEach((cb) => {
        cb.checked = assetDeleteRoles.has(cb.value);
      });
      rolePermissionSections.dashboardFinanceTrend.forEach((cb) => {
        cb.checked = dashboardFinanceTrendRoles.has(cb.value);
      });
      rolePermissionSections.dashboardDepartmentCost.forEach((cb) => {
        cb.checked = dashboardDepartmentCostRoles.has(cb.value);
      });
      rolePermissionSections.dashboardRecord.forEach((cb) => {
        cb.checked = dashboardRecordRoles.has(cb.value);
      });
      const supplierManageRoles = new Set((cfg.supplier_manage_roles || []).map((r) => String(r)));
      const printRoles = new Set((cfg.print_roles || []).map((r) => String(r)));
      const repairHandleRoles = new Set((cfg.repair_handle_roles || []).map((r) => String(r)));
      const returnApproveRoles = new Set((cfg.return_approve_roles || []).map((r) => String(r)));
      rolePermissionSections.supplierManage.forEach((cb) => { cb.checked = supplierManageRoles.has(cb.value); });
      rolePermissionSections.print.forEach((cb) => { cb.checked = printRoles.has(cb.value); });
      rolePermissionSections.repairHandle.forEach((cb) => { cb.checked = repairHandleRoles.has(cb.value); });
      rolePermissionSections.returnApprove.forEach((cb) => { cb.checked = returnApproveRoles.has(cb.value); });
      lastLoaded = cfg;
      showStatus("success", "保存成功");
    } catch (e) {
      showStatus("error", e.message || "保存失败");
    } finally {
      if (saveBtn) saveBtn.disabled = false;
    }
  }

  if (reloadBtn) reloadBtn.addEventListener("click", reload);
  saveBtn.addEventListener("click", save);

  reload();
}

// 页面加载时初始化导航栏


// 后台分类管理页


function initAdminCategoriesPage() {
  const form = qs("#categoryForm");
  if (!form) return;
  const labelInput = qs("#categoryLabel");
  const valueInput = qs("#categoryValue");
  const scopeInput = qs("#categoryScope");
  const sortInput = qs("#categorySort");
  const descInput = qs("#categoryDescription");
  const resetBtn = qs("#categoryFormReset");
  const cancelBtn = qs("#categoryFormCancel");
  const submitBtn = qs("#categoryFormSubmit");
  const titleEl = qs("#categoryFormTitle");
  const badgeEl = qs("#categoryFormBadge");
  const errorBox = qs("#categoryFormError");
  const successBox = qs("#categoryFormSuccess");
  const tableBody = qs("#categoryTableBody");
  const countSpan = qs("#categoryCount");

  let editingId = null;
  let editingBuiltIn = false;
  let categories = [];

  function setLoadingRow(message = "正在加载类别...") {
    if (tableBody) {
      tableBody.innerHTML = `<tr><td colspan="7" class="px-4 py-6 text-center text-gray-400 text-sm">${escapeHTML(
        message
      )}</td></tr>`;
    }
  }

  function showMessage(box, message) {
    if (!box) return;
    if (!message) {
      box.classList.add("hidden");
      box.textContent = "";
      return;
    }
    box.textContent = message;
    box.classList.remove("hidden");
  }

  function resetForm() {
    editingId = null;
    editingBuiltIn = false;
    form.reset();
    if (labelInput) labelInput.value = "";
    if (valueInput) {
      valueInput.value = "";
      valueInput.disabled = false;
    }
    if (scopeInput) scopeInput.value = "";
    if (sortInput) sortInput.value = "";
    if (descInput) descInput.value = "";
    if (titleEl) titleEl.textContent = "新增类别";
    if (badgeEl) badgeEl.classList.add("hidden");
    if (submitBtn) submitBtn.textContent = "保存";
    showMessage(errorBox, "");
    showMessage(successBox, "");
  }

  function fillForm(category) {
    editingId = category.id;
    editingBuiltIn = !!category.built_in;
    if (titleEl) titleEl.textContent = editingBuiltIn ? "编辑内置类别" : "编辑类别";
    if (badgeEl) badgeEl.classList.remove("hidden");
    if (labelInput) labelInput.value = category.label || "";
    if (valueInput) {
      valueInput.value = category.value || "";
      valueInput.disabled = editingBuiltIn;
    }
    if (scopeInput) scopeInput.value = category.scope || "";
    if (sortInput) sortInput.value = category.sort_order ?? "";
    if (descInput) descInput.value = category.description || "";
    if (submitBtn) submitBtn.textContent = "更新";
    showMessage(errorBox, "");
    showMessage(successBox, "");
  }

  function renderTable() {
    if (!tableBody) return;
    if (!categories.length) {
      setLoadingRow("尚未配置资产类别");
      return;
    }

    const template = qs('#categoryRowTemplate');
    if (!template || !template.content) return;

    const fragment = document.createDocumentFragment();

    categories.forEach((item) => {
      const row = template.content.firstElementChild.cloneNode(true);
      row.dataset.categoryRow = item.id;

      const setText = (selector, text) => {
        const nodes = row.querySelectorAll(selector);
        nodes.forEach((el) => {
          const truncate = el.querySelector && el.querySelector('.truncate');
          if (truncate) {
            truncate.textContent = text;
            truncate.title = text;
          } else {
            el.textContent = text;
            if (el instanceof HTMLElement) {
              el.title = text;
            }
          }
        });
      };

      setText('[data-field="label"]', item.label || "-");
      setText('[data-field="value"]', item.value || "-");
      setText('[data-field="scope"]', item.scope || "-");
      setText('[data-field="description"]', item.description || "-");
      setText('[data-field="sort"]', item.sort_order ?? "-");

      const builtInBadge = row.querySelector('[data-badge="built-in"]');
      const customBadge = row.querySelector('[data-badge="custom"]');
      if (builtInBadge) builtInBadge.classList.toggle('hidden', !item.built_in);
      if (customBadge) customBadge.classList.toggle('hidden', !!item.built_in);

      const editBtn = row.querySelector('[data-action="edit"]');
      const deleteBtn = row.querySelector('[data-action="delete"]');
      if (editBtn) editBtn.dataset.id = item.id;
      if (deleteBtn) {
        deleteBtn.dataset.id = item.id;
        deleteBtn.classList.toggle('hidden', !!item.built_in);
      }

      fragment.appendChild(row);
    });

    tableBody.innerHTML = '';
    tableBody.appendChild(fragment);
  }

  async function loadCategories() {
    setLoadingRow();
    showMessage(errorBox, "");
    showMessage(successBox, "");
    try {
      const { data } = await fetchJSON("/admin/api/categories");
      categories = (data && data.data) || [];
      if (countSpan) countSpan.textContent = String(categories.length);
      renderTable();
    } catch (err) {
      setLoadingRow("加载类别失败");
      showMessage(errorBox, err.message || "加载失败");
    }
  }

  async function submitForm(event) {
    event.preventDefault();
    showMessage(errorBox, "");
    showMessage(successBox, "");
    if (!labelInput || !valueInput) return;
    const payload = {
      label: labelInput.value.trim(),
      value: valueInput.value.trim(),
      scope: scopeInput ? scopeInput.value.trim() : "",
      description: descInput ? descInput.value.trim() : "",
    };
    const sortVal = sortInput && sortInput.value.trim() !== "" ? Number(sortInput.value) : null;
    if (sortVal !== null && !Number.isNaN(sortVal)) {
      payload.sort_order = sortVal;
    }

    const url = editingId ? `/admin/api/categories/${editingId}` : "/admin/api/categories";
    const method = editingId ? "PUT" : "POST";
    const valuePayload = editingBuiltIn ? { ...payload, value: undefined } : payload;

    try {
      const { data } = await fetchJSON(url, {
        method,
        body: JSON.stringify(valuePayload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "保存失败");
      }
      showMessage(successBox, editingId ? "类别已更新" : "类别已创建");
      await loadCategories();
      resetForm();
    } catch (err) {
      showMessage(errorBox, err.message || "保存失败");
    }
  }

  async function deleteCategory(id) {
    const ok = await modalConfirm("确认删除该类别？", { danger: true, confirmText: "删除" });
    if (!ok) return;
    try {
      const { data } = await fetchJSON(`/admin/api/categories/${id}`, { method: "DELETE" });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "删除失败");
      }
      if (editingId === id) {
        resetForm();
      }
      await loadCategories();
    } catch (err) {
      showMessage(errorBox, err.message || "删除失败");
    }
  }

  if (form) {
    form.addEventListener("submit", submitForm);
  }
  if (cancelBtn) {
    cancelBtn.addEventListener("click", resetForm);
  }
  if (resetBtn) {
    resetBtn.addEventListener("click", () => {
      resetForm();
      labelInput && labelInput.focus();
    });
    resetBtn.classList.remove("hidden");
  }

  if (tableBody) {
    tableBody.addEventListener("click", (event) => {
      const actionBtn = event.target.closest("[data-action]");
      if (!actionBtn) return;
      const id = Number(actionBtn.dataset.id);
      if (!id) return;
      if (actionBtn.dataset.action === "edit") {
        const category = categories.find((item) => Number(item.id) === id);
        if (category) {
          fillForm(category);
        }
      } else if (actionBtn.dataset.action === "delete") {
        deleteCategory(id);
      }
    });
  }

  resetForm();
  loadCategories();
}


// 后台知识库页


function initAdminKnowledgeBasePage() {
  const form = qs("#knowledgeForm");
  if (!form) return;
  const titleInput = qs("#knowledgeTitle");
  const tagsInput = qs("#knowledgeTags");
  const contentInput = qs("#knowledgeContent");
  const resetBtn = qs("#knowledgeFormReset");
  const cancelBtn = qs("#knowledgeFormCancel");
  const submitBtn = qs("#knowledgeFormSubmit");
  const formTitle = qs("#knowledgeFormTitle");
  const badgeEl = qs("#knowledgeFormBadge");
  const errorBox = qs("#knowledgeFormError");
  const successBox = qs("#knowledgeFormSuccess");
  const tableBody = qs("#knowledgeTableBody");
  const countSpan = qs("#knowledgeCount");
  const searchInput = qs("#knowledgeSearch");
  const searchBtn = qs("#knowledgeSearchBtn");
  const refreshBtn = qs("#knowledgeRefreshBtn");

  let editingId = null;
  let entries = [];

  function showMessage(box, message) {
    if (!box) return;
    if (!message) {
      box.classList.add("hidden");
      box.textContent = "";
      return;
    }
    box.textContent = message;
    box.classList.remove("hidden");
  }

  function setLoadingRow(message = "正在加载...") {
    if (tableBody) {
      tableBody.innerHTML = `<tr><td colspan="4" class="px-4 py-6 text-center text-gray-400 text-sm">${escapeHTML(
        message
      )}</td></tr>`;
    }
  }

  function resetForm() {
    editingId = null;
    form.reset();
    if (titleInput) titleInput.value = "";
    if (tagsInput) tagsInput.value = "";
    if (contentInput) contentInput.value = "";
    if (formTitle) formTitle.textContent = "新增知识条目";
    if (badgeEl) badgeEl.classList.add("hidden");
    if (submitBtn) submitBtn.textContent = "保存";
    showMessage(errorBox, "");
    showMessage(successBox, "");
  }

  function fillForm(entry) {
    editingId = entry.id;
    if (formTitle) formTitle.textContent = "编辑知识条目";
    if (badgeEl) badgeEl.classList.remove("hidden");
    if (titleInput) titleInput.value = entry.title || "";
    if (tagsInput) tagsInput.value = Array.isArray(entry.tags) ? entry.tags.join(",") : "";
    if (contentInput) contentInput.value = entry.content || "";
    if (submitBtn) submitBtn.textContent = "更新";
    showMessage(errorBox, "");
    showMessage(successBox, "");
  }

  function formatTime(value) {
    if (!value) return "-";
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return value;
    return date.toLocaleString("zh-CN");
  }

  function renderTable() {
    if (!tableBody) return;
    if (!entries.length) {
      setLoadingRow("暂无知识条目");
      return;
    }

    const template = qs("#knowledgeRowTemplate");
    if (!template || !template.content) return;

    const fragment = document.createDocumentFragment();
    entries.forEach((item) => {
      const row = template.content.firstElementChild.cloneNode(true);
      row.dataset.knowledgeRow = item.id;
      const setText = (selector, text) => {
        const el = row.querySelector(selector);
        if (el) el.textContent = text;
      };
      setText('[data-field="title"]', item.title || "-");
      setText('[data-field="content"]', item.content ? item.content.slice(0, 120) : "-");
      setText('[data-field="tags"]', Array.isArray(item.tags) && item.tags.length ? item.tags.join(", ") : "-");
      setText('[data-field="updated"]', formatTime(item.updated_at));

      const editBtn = row.querySelector('[data-action="edit"]');
      const deleteBtn = row.querySelector('[data-action="delete"]');
      if (editBtn) editBtn.dataset.id = item.id;
      if (deleteBtn) deleteBtn.dataset.id = item.id;
      fragment.appendChild(row);
    });

    tableBody.innerHTML = "";
    tableBody.appendChild(fragment);
  }

  async function loadEntries(keyword = "") {
    setLoadingRow();
    showMessage(errorBox, "");
    showMessage(successBox, "");
    try {
      const params = new URLSearchParams();
      if (keyword) params.set("keyword", keyword);
      const { data } = await fetchJSON(`/admin/api/knowledge-base?${params.toString()}`);
      entries = (data && data.data) || [];
      if (countSpan) countSpan.textContent = String(entries.length);
      renderTable();
    } catch (err) {
      setLoadingRow("加载失败");
      showMessage(errorBox, err.message || "加载失败");
    }
  }

  async function submitForm(event) {
    event.preventDefault();
    showMessage(errorBox, "");
    showMessage(successBox, "");
    if (!titleInput || !contentInput) return;
    const payload = {
      title: titleInput.value.trim(),
      content: contentInput.value.trim(),
      tags: (tagsInput ? tagsInput.value : "")
        .split(",")
        .map((item) => item.trim())
        .filter(Boolean),
    };
    if (!payload.title || !payload.content) {
      showMessage(errorBox, "标题与内容不能为空");
      return;
    }
    const url = editingId ? `/admin/api/knowledge-base/${editingId}` : "/admin/api/knowledge-base";
    const method = editingId ? "PUT" : "POST";
    try {
      const { data } = await fetchJSON(url, {
        method,
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "保存失败");
      }
      showMessage(successBox, "保存成功");
      resetForm();
      await loadEntries(searchInput ? searchInput.value.trim() : "");
    } catch (err) {
      showMessage(errorBox, err.message || "保存失败");
    }
  }

  async function deleteEntry(entryId) {
    if (!entryId) return;
    const confirmFn = window.modalConfirm || ((msg) => Promise.resolve(window.confirm(msg)));
    const ok = await confirmFn("确定删除该知识条目？", { danger: true, title: "删除确认" });
    if (!ok) return;
    try {
      const { data } = await fetchJSON(`/admin/api/knowledge-base/${entryId}`, { method: "DELETE" });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "删除失败");
      }
      await loadEntries(searchInput ? searchInput.value.trim() : "");
    } catch (err) {
      showMessage(errorBox, err.message || "删除失败");
    }
  }

  async function refreshEmbeddings() {
    if (refreshBtn) refreshBtn.disabled = true;
    showMessage(errorBox, "");
    showMessage(successBox, "正在刷新向量...");
    try {
      const { data } = await fetchJSON("/admin/api/knowledge-base/refresh", { method: "POST" });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "刷新失败");
      }
      showMessage(successBox, `刷新完成，更新 ${data.data?.updated ?? 0} 条`);
    } catch (err) {
      showMessage(errorBox, err.message || "刷新失败");
    } finally {
      if (refreshBtn) refreshBtn.disabled = false;
    }
  }

  form.addEventListener("submit", submitForm);
  if (resetBtn) resetBtn.addEventListener("click", resetForm);
  if (cancelBtn) cancelBtn.addEventListener("click", resetForm);
  if (searchBtn) searchBtn.addEventListener("click", () => loadEntries(searchInput ? searchInput.value.trim() : ""));
  if (searchInput) {
    searchInput.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        loadEntries(searchInput.value.trim());
      }
    });
  }
  if (refreshBtn) refreshBtn.addEventListener("click", refreshEmbeddings);

  if (tableBody) {
    tableBody.addEventListener("click", (event) => {
      const target = event.target;
      if (!(target instanceof HTMLElement)) return;
      const action = target.dataset.action;
      const id = target.dataset.id;
      if (!action || !id) return;
      const entry = entries.find((item) => String(item.id) === String(id));
      if (action === "edit" && entry) {
        fillForm(entry);
      }
      if (action === "delete") {
        deleteEntry(id);
      }
    });
  }

  resetForm();
  loadEntries();
}

// ========== 管理员通知设置页面 ==========


// 后台通知页


function initAdminNotificationsPage() {
  const form = document.getElementById("notificationForm");
  const idField = document.getElementById("notificationId");
  const nameField = document.getElementById("notificationName");
  const triggerTypeField = document.getElementById("notificationTriggerType");
  const intervalField = document.getElementById("notificationInterval");
  const overdueField = document.getElementById("notificationOverdue");
  const enabledField = document.getElementById("notificationEnabled");
  const webhookField = document.getElementById("notificationWebhook");
  const rolesContainer = document.getElementById("notificationRoles");
  const tableBody = document.getElementById("notificationTableBody");
  const countSpan = document.getElementById("notificationCount");
  const summaryTotal = document.getElementById("notificationSummaryTotal");
  const summaryEnabled = document.getElementById("notificationSummaryEnabled");
  const summaryDisabled = document.getElementById("notificationSummaryDisabled");
  const lastLoadedAt = document.getElementById("notificationLastLoadedAt");
  const reloadBtn = document.getElementById("notificationReloadBtn");
  const toolbarReloadBtn = document.getElementById("notificationToolbarReload");
  const formTitle = document.getElementById("notificationFormTitle");
  const formBadge = document.getElementById("notificationFormBadge");
  const errorDiv = document.getElementById("notificationFormError");
  const successDiv = document.getElementById("notificationFormSuccess");
  const resetBtn = document.getElementById("notificationFormReset");
  const cancelBtn = document.getElementById("notificationFormCancel");

  const baseUrlField = document.getElementById("serverBaseUrl");
  const baseUrlSaveBtn = document.getElementById("serverBaseUrlSave");
  const baseUrlReloadBtn = document.getElementById("serverBaseUrlReload");
  const baseUrlStatus = document.getElementById("serverBaseUrlStatus");
  const wecomAutoLoginField = document.getElementById("wecomAutoLogin");
  const wecomOAuthLoginField = document.getElementById("wecomOAuthLogin");
  const passwordEnabledField = document.getElementById("passwordEnabled");
  const wecomWebLoginField = document.getElementById("wecomWebLogin");
  const systemNameField = document.getElementById("systemName");
  const systemNameSaveBtn = document.getElementById("systemNameSave");
  const systemNameReloadBtn = document.getElementById("systemNameReload");

	const logsModal = document.getElementById("notificationLogsModal");
	const logsTitle = document.getElementById("notificationLogsTitle");
	const logsClose = document.getElementById("notificationLogsClose");
	const logsError = document.getElementById("notificationLogsError");
	const logsTableBody = document.getElementById("notificationLogsTableBody");
	const tplRow = document.getElementById("tpl-notification-row")?.innerHTML || "";
	const tplEmpty = document.getElementById("tpl-notification-empty")?.innerHTML || "";
	const tplLogRow = document.getElementById("tpl-notification-log-row")?.innerHTML || "";
	const tplLogEmpty = document.getElementById("tpl-notification-log-empty")?.innerHTML || "";

  const triggerLabels = { immediate: "即时提醒", overdue: "逾期提醒" };
  const roleLabels = { purchase: "采购", asset_admin: "资产管理员", it_engineer: "IT工程师", finance: "财务", employee: "普通员工" };

	function renderTemplate(tpl, replacements = {}) {
	  if (!tpl) return "";
	  let html = tpl;
	  Object.entries(replacements).forEach(([key, value]) => {
	    html = html.replace(new RegExp(`\\[\\[${key}\\]\\]`, "g"), value ?? "");
	  });
	  return html;
	}

  function showBaseUrlStatus(type, message) {
    if (!baseUrlStatus) return;
    if (!message) {
      baseUrlStatus.classList.add("hidden");
      baseUrlStatus.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    baseUrlStatus.className = `text-sm px-3 py-2 rounded-lg mt-3 border ${styles[type] || styles.info}`;
    baseUrlStatus.textContent = message;
    baseUrlStatus.classList.remove("hidden");
  }

  async function loadServerSettings() {
    if (!baseUrlField) return;
    showBaseUrlStatus("info", "正在加载 BaseURL...");
    try {
      const { data } = await fetchJSON("/admin/api/server-settings");
      const baseUrl = data && data.data ? data.data.base_url : "";
      const wecomAutoLogin = data && data.data ? !!data.data.wecom_auto_login : false;
      const wecomOAuthLogin = data && data.data ? !!data.data.wecom_oauth_login : true;
      const passwordEnabled = data && data.data ? !!data.data.password_enabled : true;
      const wecomWebLogin = data && data.data ? !!data.data.wecom_web_login : true;
      const systemName = data && data.data ? data.data.system_name : "";
      baseUrlField.value = baseUrl || "";
      if (wecomAutoLoginField) wecomAutoLoginField.checked = wecomAutoLogin;
      if (wecomOAuthLoginField) wecomOAuthLoginField.checked = wecomOAuthLogin;
      if (passwordEnabledField) passwordEnabledField.checked = passwordEnabled;
      if (wecomWebLoginField) wecomWebLoginField.checked = wecomWebLogin;
      if (systemNameField) systemNameField.value = systemName || "";
      showBaseUrlStatus("success", "BaseURL 已加载");
    } catch (e) {
      showBaseUrlStatus("error", "BaseURL 加载失败");
    }
  }

  async function saveServerSettings() {
    if (!baseUrlField) return;
    const baseURL = (baseUrlField.value || "").trim();
    if (!baseURL) {
      showBaseUrlStatus("error", "BaseURL 不能为空");
      return;
    }
    const systemName = (systemNameField ? systemNameField.value : "").trim();
    showBaseUrlStatus("info", "正在保存 BaseURL...");
    if (baseUrlSaveBtn) baseUrlSaveBtn.disabled = true;
    try {
      const wecomAutoLogin = wecomAutoLoginField ? !!wecomAutoLoginField.checked : false;
      const wecomOAuthLogin = wecomOAuthLoginField ? !!wecomOAuthLoginField.checked : true;
      const passwordEnabled = passwordEnabledField ? !!passwordEnabledField.checked : true;
      const wecomWebLogin = wecomWebLoginField ? !!wecomWebLoginField.checked : true;
      const { data } = await fetchJSON("/admin/api/server-settings", {
        method: "PUT",
        body: JSON.stringify({
          base_url: baseURL,
          wecom_auto_login: wecomAutoLogin,
          wecom_oauth_login: wecomOAuthLogin,
          password_enabled: passwordEnabled,
          wecom_web_login: wecomWebLogin,
          system_name: systemName,
        }),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "保存失败");
      }
      const saved = data.data ? data.data.base_url : baseURL;
      baseUrlField.value = saved || baseURL;
      if (wecomAutoLoginField && data.data) {
        wecomAutoLoginField.checked = !!data.data.wecom_auto_login;
      }
      if (wecomOAuthLoginField && data.data) {
        wecomOAuthLoginField.checked = data.data.wecom_oauth_login !== false;
      }
      if (passwordEnabledField && data.data) {
        passwordEnabledField.checked = data.data.password_enabled !== false;
      }
      if (wecomWebLoginField && data.data) {
        wecomWebLoginField.checked = data.data.wecom_web_login !== false;
      }
      if (systemNameField && data.data) {
        systemNameField.value = data.data.system_name || systemName;
      }
      showBaseUrlStatus("success", "保存成功，后续推送链接将使用此地址");
    } catch (e) {
      showBaseUrlStatus("error", e.message || "保存失败");
    } finally {
      if (baseUrlSaveBtn) baseUrlSaveBtn.disabled = false;
    }
  }

  if (baseUrlReloadBtn) {
    baseUrlReloadBtn.addEventListener("click", loadServerSettings);
  }
  if (baseUrlSaveBtn) {
    baseUrlSaveBtn.addEventListener("click", saveServerSettings);
  }
  if (systemNameSaveBtn) {
    systemNameSaveBtn.addEventListener("click", saveServerSettings);
  }
  if (systemNameReloadBtn) {
    systemNameReloadBtn.addEventListener("click", loadServerSettings);
  }

  function showError(msg) {
    errorDiv.textContent = msg;
    errorDiv.classList.remove("hidden");
    successDiv.classList.add("hidden");
  }
  function showSuccess(msg) {
    successDiv.textContent = msg;
    successDiv.classList.remove("hidden");
    errorDiv.classList.add("hidden");
    setTimeout(() => successDiv.classList.add("hidden"), 3000);
  }
  function hideMessages() {
    errorDiv.classList.add("hidden");
    successDiv.classList.add("hidden");
  }

  function resetForm() {
    form.reset();
    idField.value = "";
    formTitle.textContent = "新增配置";
    formBadge.classList.add("hidden");
    hideMessages();
  }

  function fillForm(item) {
    idField.value = item.id;
    nameField.value = item.name || "";
    triggerTypeField.value = item.trigger_type || "immediate";
    intervalField.value = item.interval_minutes || 0;
    overdueField.value = item.overdue_minutes || "";
    enabledField.checked = !!item.enabled;
    webhookField.value = item.webhook_url || "";
    rolesContainer.querySelectorAll('input[name="target_roles"]').forEach((cb) => {
      cb.checked = (item.target_roles || []).includes(cb.value);
    });
    formTitle.textContent = "编辑配置";
    formBadge.classList.remove("hidden");
    hideMessages();
  }

  function getFormData() {
    const roles = [];
    rolesContainer.querySelectorAll('input[name="target_roles"]:checked').forEach((cb) => roles.push(cb.value));
    return {
      name: nameField.value.trim(),
      trigger_type: triggerTypeField.value,
      interval_minutes: parseInt(intervalField.value, 10) || 0,
      overdue_minutes: parseInt(overdueField.value, 10) || 0,
      enabled: enabledField.checked,
      target_roles: roles,
      target_user_ids: [],
      webhook_url: webhookField.value.trim(),
    };
  }

  function formatDate(dateStr) {
    if (!dateStr || dateStr === "0001-01-01T00:00:00Z") return "-";
    const d = new Date(dateStr);
    return d.toLocaleString("zh-CN");
  }

  function renderTable(items) {
    countSpan.textContent = items.length;
    if (!items.length) {
      tableBody.innerHTML = tplEmpty;
      return;
    }
    tableBody.innerHTML = items
      .map((item) => {
        const rolesText = (item.target_roles || []).map((r) => roleLabels[r] || r).join(", ") || "全部";
        const statusBadge = item.enabled
          ? '<span class="px-2 py-0.5 rounded-full text-xs bg-green-100 text-green-700">启用</span>'
          : '<span class="px-2 py-0.5 rounded-full text-xs bg-gray-100 text-gray-500">禁用</span>';
        return renderTemplate(tplRow, {
          id: escapeHTML(item.id),
          name: escapeHTML(item.name || ""),
          trigger: escapeHTML(triggerLabels[item.trigger_type] || item.trigger_type || ""),
          interval: escapeHTML(`${item.interval_minutes || 0} 分钟`),
          overdue: escapeHTML(`${item.overdue_minutes || 0} 分钟`),
          roles: escapeHTML(rolesText),
          status: statusBadge,
          lastRunAt: escapeHTML(formatDate(item.last_run_at)),
        });
      })
      .join("");
  }

	function showLogsError(msg) {
		if (!logsError) return;
		logsError.textContent = msg;
		logsError.classList.remove("hidden");
	}
	function hideLogsError() {
		if (!logsError) return;
		logsError.classList.add("hidden");
		logsError.textContent = "";
	}
	function openLogsModal() {
		if (!logsModal) return;
		logsModal.classList.remove("hidden");
		logsModal.classList.add("flex");
	}
	function closeLogsModal() {
		if (!logsModal) return;
		logsModal.classList.add("hidden");
		logsModal.classList.remove("flex");
	}

	function renderLogs(logs) {
		if (!logsTableBody) return;
		if (!logs || !logs.length) {
			logsTableBody.innerHTML = tplLogEmpty;
			return;
		}
		logsTableBody.innerHTML = logs
			.map((log) => {
				const time = log.created_at ? new Date(log.created_at).toLocaleString("zh-CN") : "-";
				const trigger = triggerLabels[log.trigger_type] || log.trigger_type || "-";
				const entity = log.workflow_id ? String(log.workflow_id) : "-";
				const channel = log.channel || "-";
				let recipientsText = "-";
				if (channel === "wechat") {
					const users = log.recipient_users || [];
					if (users.length) {
						recipientsText = users.map((u) => (u.real_name || u.username || String(u.id))).join(", ");
					} else {
						recipientsText = log.recipients || "-";
					}
				} else {
					recipientsText = log.recipients || "-";
				}
				const status = log.status === "success"
					? '<span class="px-2 py-0.5 rounded-full text-xs bg-green-100 text-green-700">成功</span>'
					: '<span class="px-2 py-0.5 rounded-full text-xs bg-red-100 text-red-700">失败</span>';
				const err = log.error_msg ? escapeHTML(log.error_msg) : "-";
				return renderTemplate(tplLogRow, {
					time: escapeHTML(time),
					trigger: escapeHTML(trigger),
					entity: escapeHTML(entity),
					channel: escapeHTML(channel),
					recipients: escapeHTML(recipientsText),
					recipientsFull: escapeHTML(recipientsText),
					status,
					error: err,
					errorFull: err,
				});
			})
			.join("");
	}

	async function openLogsForSetting(settingId, settingName) {
		if (!settingId) return;
		hideLogsError();
		if (logsTitle) logsTitle.textContent = `${settingName || ""} (#${settingId})`;
		if (logsTableBody) {
			logsTableBody.innerHTML = '<tr><td colspan="7" class="px-4 py-6 text-center text-gray-400 text-sm">正在加载...</td></tr>';
		}
		openLogsModal();
		try {
			const { data } = await fetchJSON(`/admin/api/notifications/${settingId}/logs?page=1&page_size=50`);
			const items = data && data.data ? data.data : [];
			renderLogs(items);
		} catch (e) {
			showLogsError("加载失败");
		}
	}

  function updateSummary(items) {
    const list = Array.isArray(items) ? items : [];
    const total = list.length;
    const enabled = list.filter((it) => !!it.enabled).length;
    const disabled = total - enabled;
    if (countSpan) countSpan.textContent = String(total);
    if (summaryTotal) summaryTotal.textContent = String(total);
    if (summaryEnabled) summaryEnabled.textContent = String(enabled);
    if (summaryDisabled) summaryDisabled.textContent = String(disabled);
    if (lastLoadedAt) lastLoadedAt.textContent = new Date().toLocaleString("zh-CN");
  }

  async function loadList() {
    try {
      const res = await fetch("/admin/api/notifications");
      const json = await res.json();
      if (json.code === 0) {
        const items = json.data || [];
        renderTable(items);
        updateSummary(items);
      } else {
        showError(json.message || "加载失败");
      }
    } catch (e) {
      showError("请求失败: " + e.message);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    hideMessages();
    const data = getFormData();
    if (!data.name) {
      showError("请填写配置名称");
      return;
    }
    const id = idField.value;
    const isEdit = !!id;
    const url = isEdit ? `/admin/api/notifications/${id}` : "/admin/api/notifications";
    const method = isEdit ? "PUT" : "POST";
    try {
      const res = await fetch(url, {
        method,
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(data),
      });
      const json = await res.json();
      if (json.code === 0) {
        showSuccess(isEdit ? "更新成功" : "创建成功");
        resetForm();
        loadList();
      } else {
        showError(json.message || "操作失败");
      }
    } catch (e) {
      showError("请求失败: " + e.message);
    }
  });

  tableBody.addEventListener("click", async (e) => {
    const row = e.target.closest("tr");
    if (!row) return;
    const id = row.dataset.id;
    if (!id) return;

    const editBtn = e.target.closest(".edit-btn");
    const deleteBtn = e.target.closest(".delete-btn");
    const logsBtn = e.target.closest(".logs-btn");

    if (logsBtn) {
      try {
        const res = await fetch("/admin/api/notifications");
        const json = await res.json();
        const item = (json.data || []).find((i) => String(i.id) === String(id));
        openLogsForSetting(id, item ? item.name : "");
      } catch (err) {
        openLogsForSetting(id, "");
      }
      return;
    }

    if (editBtn) {
      e.preventDefault();
      try {
        const res = await fetch("/admin/api/notifications");
        const json = await res.json();
        const item = (json.data || []).find((i) => String(i.id) === String(id));
        if (item) {
          fillForm(item);
          // 滚动到表单顶部
          form?.scrollIntoView({ behavior: 'smooth', block: 'start' });
        } else {
          showError("未找到该配置");
        }
      } catch (err) {
        console.error("加载通知配置失败:", err);
        showError("加载配置失败: " + err.message);
      }
      return;
    }

    if (deleteBtn) {
      e.preventDefault();
      const ok = await modalConfirm("确定删除此配置？", { danger: true, confirmText: "删除" });
      if (!ok) return;
      try {
        const res = await fetch(`/admin/api/notifications/${id}`, { method: "DELETE" });
        const json = await res.json();
        if (json.code === 0) {
          showSuccess("删除成功");
          loadList();
        } else {
          showError(json.message || "删除失败");
        }
      } catch (err) {
        showError("请求失败: " + err.message);
      }
      return;
    }
  });


  if (reloadBtn) {
    reloadBtn.addEventListener("click", loadList);
  }
  if (toolbarReloadBtn) {
    toolbarReloadBtn.addEventListener("click", loadList);
  }

  resetBtn.addEventListener("click", resetForm);
  cancelBtn.addEventListener("click", resetForm);
	if (logsClose) logsClose.addEventListener("click", closeLogsModal);
	if (logsModal) {
		logsModal.addEventListener("click", (e) => {
			if (e.target === logsModal) closeLogsModal();
		});
	}

  loadList();
  loadServerSettings();
}


// 后台数据库管理页


function initAdminDatabasePage() {
  const form = document.getElementById("dbSettingsForm");
  if (!form) return;

  const sqliteInput = document.getElementById("sqliteFile");
  const pgHostInput = document.getElementById("pgHost");
  const pgPortInput = document.getElementById("pgPort");
  const pgUserInput = document.getElementById("pgUsername");
  const pgPasswordInput = document.getElementById("pgPassword");
  const pgDatabaseInput = document.getElementById("pgDatabase");
  const postgresFields = document.getElementById("postgresFields");
  const modeRadios = Array.from(document.querySelectorAll('input[name="db_mode"]'));

  const alerts = {
    info: document.getElementById("dbInfoAlert"),
    error: document.getElementById("dbErrorAlert"),
    success: document.getElementById("dbSuccessAlert"),
  };

  const summary = {
    activeMode: document.getElementById("dbActiveMode"),
    configuredMode: document.getElementById("dbConfiguredMode"),
    configuredDesc: document.getElementById("dbConfiguredDesc"),
    latencyValue: document.getElementById("dbLatencyValue"),
    latencyTimestamp: document.getElementById("dbLatencyTimestamp"),
    restartBadge: document.getElementById("dbRestartBadge"),
  };

  const buttons = {
    save: document.getElementById("dbSaveBtn"),
    cancel: document.getElementById("dbCancelBtn"),
    reload: document.getElementById("dbReloadBtn"),
    latency: document.getElementById("dbLatencyBtn"),
  };

  const state = {
    settings: null,
  };

  function setAlert(el, message) {
    if (!el) return;
    if (!message) {
      el.classList.add("hidden");
      el.textContent = "";
      return;
    }
    el.textContent = message;
    el.classList.remove("hidden");
  }

  function formatModeLabel(mode) {
    if (String(mode).toLowerCase() === "postgresql") return "PostgreSQL";
    return "SQLite";
  }

  function getSelectedMode() {
    const checked = form.querySelector('input[name="db_mode"]:checked');
    return checked ? checked.value : "sqlite";
  }

  function togglePostgresFields(mode) {
    if (!postgresFields) return;
    const isPg = mode === "postgresql";
    postgresFields.classList.toggle("hidden", !isPg);
    postgresFields.querySelectorAll("input").forEach((input) => {
      input.disabled = !isPg;
    });
  }

  function describeConfig(settings) {
    if (!settings || String(settings.mode).toLowerCase() !== "postgresql") {
      return `SQLite 文件：${settings && settings.sqlite_file ? settings.sqlite_file : "-"}`;
    }
    const host = settings.postgres_host || "-";
    const port = settings.postgres_port || 5432;
    const database = settings.postgres_database || "-";
    return `${host}:${port}/${database}`;
  }

  function formatLatency(ms) {
    if (typeof ms !== "number" || ms <= 0) return "-";
    return `${ms.toFixed(1)} ms`;
  }

  function formatTimestamp(ts) {
    if (!ts) return "尚未检测";
    const parsed = new Date(ts);
    if (Number.isNaN(parsed.getTime())) return "尚未检测";
    return `上次检测：${parsed.toLocaleString("zh-CN")}`;
  }

  function setRestartBadge(needsRestart) {
    if (!summary.restartBadge) return;
    const baseClass = "inline-flex items-center px-2 py-1 rounded-lg text-xs font-semibold border";
    if (needsRestart) {
      summary.restartBadge.className = `${baseClass} bg-amber-50 text-amber-700 border-amber-200`;
      summary.restartBadge.textContent = "需重启应用";
    } else {
      summary.restartBadge.className = `${baseClass} bg-emerald-50 text-emerald-700 border-emerald-200`;
      summary.restartBadge.textContent = "已生效";
    }
  }

  function fillForm(settings) {
    const mode = String(settings.mode || "sqlite").toLowerCase() === "postgresql" ? "postgresql" : "sqlite";
    modeRadios.forEach((radio) => {
      radio.checked = radio.value === mode;
    });
    togglePostgresFields(mode);

    if (sqliteInput) {
      sqliteInput.value = settings.sqlite_file || "";
    }
    if (pgHostInput) pgHostInput.value = settings.postgres_host || "";
    if (pgPortInput) {
      pgPortInput.value = settings.postgres_port > 0 ? settings.postgres_port : "";
    }
    if (pgUserInput) pgUserInput.value = settings.postgres_username || "";
    if (pgPasswordInput) pgPasswordInput.value = settings.postgres_password || "";
    if (pgDatabaseInput) pgDatabaseInput.value = settings.postgres_database || "";
  }

  function updateSummary(settings) {
    if (summary.activeMode) summary.activeMode.textContent = formatModeLabel(settings.active_mode || settings.mode);
    if (summary.configuredMode) summary.configuredMode.textContent = formatModeLabel(settings.mode);
    if (summary.configuredDesc) summary.configuredDesc.textContent = describeConfig(settings);

    const currentLatency =
      typeof settings.current_latency_ms === "number" && settings.current_latency_ms > 0
        ? settings.current_latency_ms
        : settings.last_latency_ms;
    if (summary.latencyValue) summary.latencyValue.textContent = formatLatency(currentLatency);
    if (summary.latencyTimestamp) {
      summary.latencyTimestamp.textContent =
        typeof settings.current_latency_ms === "number" && settings.current_latency_ms > 0
          ? "实时检测成功"
          : formatTimestamp(settings.last_latency_at);
    }
    setRestartBadge(Boolean(settings.needs_restart));
  }

  function applySettings(settings) {
    state.settings = settings || {};
    fillForm(state.settings);
    updateSummary(state.settings);
    if (alerts.info) {
      setAlert(alerts.info, state.settings.message || alerts.info.textContent);
    }
  }

  function collectPayload() {
    const mode = getSelectedMode();
    const payload = {
      mode,
      sqlite_file: sqliteInput ? sqliteInput.value.trim() : "",
    };
    if (mode === "postgresql") {
      const host = (pgHostInput && pgHostInput.value.trim()) || "";
      const username = (pgUserInput && pgUserInput.value.trim()) || "";
      const database = (pgDatabaseInput && pgDatabaseInput.value.trim()) || "";
      const portValue = pgPortInput && pgPortInput.value ? Number(pgPortInput.value) : 0;
      if (!host || !username || !database) {
        setAlert(alerts.error, "PostgreSQL 主机、用户名、数据库名称均不能为空");
        return null;
      }
      payload.postgres_host = host;
      payload.postgres_username = username;
      payload.postgres_password = pgPasswordInput ? pgPasswordInput.value : "";
      payload.postgres_database = database;
      payload.postgres_port = portValue > 0 ? portValue : 5432;
    }
    return payload;
  }

  async function loadSettings(options = {}) {
    const { reason = "init", silent = false } = options;
    const buttonToDisable =
      reason === "latency" ? buttons.latency : reason === "reload" ? buttons.reload : null;
    if (buttonToDisable) buttonToDisable.disabled = true;
    if (!silent) {
      const msg = reason === "latency" ? "正在检测数据库连接..." : "正在加载数据库配置...";
      setAlert(alerts.info, msg);
    }
    setAlert(alerts.error, "");
    if (reason !== "refresh") setAlert(alerts.success, "");

    try {
      const { data } = await fetchJSON("/admin/api/database-settings");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载失败");
      }
      const payload = data.data || {};
      applySettings(payload);
      if (!silent) {
        const tip =
          payload.message ||
          (reason === "latency" ? "延迟检测完成" : reason === "reload" ? "已刷新配置" : "");
        setAlert(alerts.info, tip);
      } else if (!payload.message) {
        setAlert(alerts.info, "");
      }
    } catch (err) {
      setAlert(alerts.error, err.message || "加载失败");
    } finally {
      if (buttonToDisable) buttonToDisable.disabled = false;
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    setAlert(alerts.error, "");
    setAlert(alerts.success, "");
    const payload = collectPayload();
    if (!payload) return;
    if (buttons.save) buttons.save.disabled = true;
    setAlert(alerts.info, "正在保存并同步数据，请稍候...");
    try {
      const { data } = await fetchJSON("/admin/api/database-settings", {
        method: "PUT",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "保存失败");
      }
      const resp = data.data || {};
      setAlert(alerts.success, data.message || "保存成功");
      setAlert(alerts.info, resp.message || "配置已保存，请稍后重启服务以应用更改");
      await loadSettings({ reason: "refresh", silent: true });
    } catch (err) {
      setAlert(alerts.error, err.message || "保存失败");
    } finally {
      if (buttons.save) buttons.save.disabled = false;
    }
  });

  if (buttons.cancel) {
    buttons.cancel.addEventListener("click", (e) => {
      e.preventDefault();
      if (state.settings) {
        fillForm(state.settings);
        setAlert(alerts.info, "已恢复为最近一次保存的配置");
      } else {
        loadSettings({ reason: "reload" });
      }
    });
  }

  if (buttons.reload) {
    buttons.reload.addEventListener("click", () => loadSettings({ reason: "reload" }));
  }
  if (buttons.latency) {
    buttons.latency.addEventListener("click", () => loadSettings({ reason: "latency" }));
  }

  modeRadios.forEach((radio) => {
    radio.addEventListener("change", () => togglePostgresFields(getSelectedMode()));
  });

  togglePostgresFields(getSelectedMode());
  loadSettings({ reason: "init" });
}


// 后台日志页


function initAdminLogsPage() {
  const tableBody = qs("#logTableBody");
  if (!tableBody) return;

  const logRowTpl = qs('#logRowTemplate');

  const logsTotalCount = qs("#logsTotalCount");
  const logsFilterSummary = qs("#logsFilterSummary");
  const logsLastLoadedAt = qs("#logsLastLoadedAt");
  const logsReloadBtn = qs("#logsReloadBtn");

  const pageSizeSelect = qs("#logsPageSize");

  const filterOpType = qs("#filterOpType");
  const filterRole = qs("#filterRole");
  const filterKeyword = qs("#filterKeyword");
  const filterStartDate = qs("#filterStartDate");
  const filterEndDate = qs("#filterEndDate");
  const searchBtn = qs("#searchBtn");
  const resetFilterBtn = qs("#resetFilterBtn");
  const prevBtn = qs("#prevPage");
  const nextBtn = qs("#nextPage");
  const currentPageSpan = qs("#currentPage");
  const totalPagesSpan = qs("#totalPages");
  const totalPagesDisplaySpan = qs("#totalPagesDisplay");
  const totalCountSpan = qs("#totalCount");

  const gotoPageInput = qs("#gotoPageInput");
  const gotoPageBtn = qs("#gotoPageBtn");

  const state = { page: 1, pageSize: 50, total: 0 };

  function formatDateInput(date) {
    if (!(date instanceof Date) || Number.isNaN(date.getTime())) return "";
    const year = date.getFullYear();
    const month = String(date.getMonth() + 1).padStart(2, "0");
    const day = String(date.getDate()).padStart(2, "0");
    return `${year}-${month}-${day}`;
  }

  function setDefaultDateRange() {
    if (!filterStartDate || !filterEndDate) return;
    const end = new Date();
    const start = new Date();
    start.setDate(end.getDate() - 6);
    filterStartDate.value = formatDateInput(start);
    filterEndDate.value = formatDateInput(end);
  }

  if (pageSizeSelect) {
    const initial = Number(pageSizeSelect.value);
    if (Number.isFinite(initial) && initial > 0) {
      state.pageSize = initial;
    }
    pageSizeSelect.addEventListener("change", () => {
      const value = Number(pageSizeSelect.value);
      state.pageSize = Number.isFinite(value) && value > 0 ? value : 50;
      state.page = 1;
      loadLogs();
    });
  }

  function getFilterSummaryText() {
    const parts = [];
    const opTypeText =
      filterOpType && filterOpType.value
        ? (filterOpType.selectedOptions && filterOpType.selectedOptions[0]
            ? filterOpType.selectedOptions[0].textContent
            : filterOpType.value)
        : "全部类型";
    const roleText =
      filterRole && filterRole.value
        ? (filterRole.selectedOptions && filterRole.selectedOptions[0]
            ? filterRole.selectedOptions[0].textContent
            : filterRole.value)
        : "全部角色";
    const keyword = filterKeyword && filterKeyword.value ? filterKeyword.value.trim() : "";
    const start = filterStartDate && filterStartDate.value ? filterStartDate.value : "";
    const end = filterEndDate && filterEndDate.value ? filterEndDate.value : "";

    parts.push(opTypeText);
    parts.push(roleText);
    if (keyword) parts.push(`关键词:${keyword}`);
    if (start || end) parts.push(`${start || "-"}~${end || "-"}`);
    return parts.filter(Boolean).join(" / ") || "全部";
  }

  async function loadOpTypes() {
    try {
      const { data } = await fetchJSON("/admin/api/logs/op-types");
      const types = data && data.data ? data.data : [];
      if (filterOpType) {
        filterOpType.innerHTML = '<option value="">全部类型</option>' +
          types.map(t => `<option value="${t.value}">${escapeHTML(t.label)}</option>`).join("");
      }
    } catch (e) { console.error(e); }
  }

  async function loadRoles() {
    try {
      const { data } = await fetchJSON("/admin/api/logs/roles");
      const roles = data && data.data ? data.data : [];
      if (filterRole) {
        filterRole.innerHTML = '<option value="">全部角色</option>' +
          roles.map(r => `<option value="${r.value}">${escapeHTML(r.label)}</option>`).join("");
      }
    } catch (e) { console.error(e); }
  }

  async function loadLogs() {
    const params = new URLSearchParams({
      page: state.page,
      page_size: state.pageSize,
      op_type: filterOpType ? filterOpType.value : "",
      user_role: filterRole ? filterRole.value : "",
      keyword: filterKeyword ? filterKeyword.value : "",
      start_date: filterStartDate ? filterStartDate.value : "",
      end_date: filterEndDate ? filterEndDate.value : "",
    });

    try {
      const { data } = await fetchJSON(`/admin/api/logs?${params.toString()}`);
      const logs = data && data.data ? data.data : [];
      state.total = data && typeof data.total === "number" ? data.total : 0;
      state.page = data && typeof data.page === "number" ? data.page : 1;

      renderLogs(logs);
      updatePagination();
      if (pageSizeSelect) {
        pageSizeSelect.value = String(state.pageSize);
      }
      if (logsTotalCount) logsTotalCount.textContent = String(state.total || 0);
      if (logsFilterSummary) logsFilterSummary.textContent = getFilterSummaryText();
      if (logsLastLoadedAt) logsLastLoadedAt.textContent = new Date().toLocaleString("zh-CN");
    } catch (e) {
      tableBody.innerHTML = '<tr><td colspan="7" class="px-4 py-8 text-center text-red-500">加载失败</td></tr>';
    }
  }

  function renderLogs(logs) {
    if (!logRowTpl || !logRowTpl.content) return;
    if (!logs.length) {
      tableBody.innerHTML = '<tr><td colspan="7" class="px-4 py-8 text-center text-gray-400">暂无日志记录</td></tr>';
      return;
    }

    const frag = document.createDocumentFragment();
    logs.forEach((log) => {
      const clone = logRowTpl.content.firstElementChild.cloneNode(true);
      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) el.textContent = text;
      };
      const time = log.created_at ? new Date(log.created_at).toLocaleString("zh-CN") : "-";
      setText('.js-log-time', time);
      setText('.js-log-user', log.username || '-');
      const roleEl = clone.querySelector('.js-log-role');
      if (roleEl) roleEl.textContent = log.user_role_name || log.user_role || '-';
      const opEl = clone.querySelector('.js-log-op');
      if (opEl) opEl.textContent = log.op_type_name || log.op_type || '-';
      setText('.js-log-target', log.target_name || '-');
      const descEl = clone.querySelector('.js-log-desc');
      if (descEl) {
        descEl.textContent = log.description || '-';
        descEl.title = log.description || '';
      }
      setText('.js-log-ip', log.ip || '-');

      frag.appendChild(clone);
    });

    tableBody.innerHTML = '';
    tableBody.appendChild(frag);
  }

  function updatePagination() {
    const totalPages = Math.ceil(state.total / state.pageSize) || 1;
    if (currentPageSpan) currentPageSpan.textContent = state.page;
    if (totalPagesSpan) totalPagesSpan.textContent = totalPages;
    if (totalPagesDisplaySpan) totalPagesDisplaySpan.textContent = totalPages;
    if (totalCountSpan) totalCountSpan.textContent = state.total;
    if (prevBtn) prevBtn.disabled = state.page <= 1;
    if (nextBtn) nextBtn.disabled = state.page >= totalPages;
  }

  function gotoPage() {
    const totalPages = Math.ceil(state.total / state.pageSize) || 1;
    if (!gotoPageInput) return;
    const raw = Number(gotoPageInput.value);
    if (!Number.isFinite(raw) || raw <= 0) return;
    const target = Math.max(1, Math.min(totalPages, Math.floor(raw)));
    if (target === state.page) return;
    state.page = target;
    loadLogs();
  }

  if (searchBtn) {
    searchBtn.addEventListener("click", () => {
      state.page = 1;
      loadLogs();
    });
  }

  if (logsReloadBtn) {
    logsReloadBtn.addEventListener("click", () => {
      loadLogs();
    });
  }

  if (resetFilterBtn) {
    resetFilterBtn.addEventListener("click", () => {
      if (filterOpType) filterOpType.value = "";
      if (filterRole) filterRole.value = "";
      if (filterKeyword) filterKeyword.value = "";
      setDefaultDateRange();
      state.page = 1;
      loadLogs();
    });
  }

  if (prevBtn) {
    prevBtn.addEventListener("click", () => {
      if (state.page > 1) {
        state.page--;
        loadLogs();
      }
    });
  }

  if (nextBtn) {
    nextBtn.addEventListener("click", () => {
      const totalPages = Math.ceil(state.total / state.pageSize) || 1;
      if (state.page < totalPages) {
        state.page++;
        loadLogs();
      }
    });
  }

  if (gotoPageBtn) {
    gotoPageBtn.addEventListener("click", gotoPage);
  }
  if (gotoPageInput) {
    gotoPageInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        gotoPage();
      }
    });
  }

  loadOpTypes();
  loadRoles();
  setDefaultDateRange();
  loadLogs();
}


// 后台工作流设置页


function initAdminWorkflowSettingsPage() {
  if (typeof window.initWorkflowEditor === 'function') {
    window.initWorkflowEditor();
  }
}


// 后台打印设置页


function initAdminPrintSettingsPage() {
  const canvas = qs("#printTplCanvas");
  const rowLabels = qs("#printTplRowLabels");
  const colLabels = qs("#printTplColLabels");
  const selectionMask = qs("#printTplSelectionMask");
  const fieldListWrap = qs("#printTplFieldList");
  const statusEl = qs("#printTplStatus");
  const saveBtn = qs("#printTplSave");
  const reloadBtn = qs("#printTplReload");
  const restoreBtn = qs("#printTplRestore");
  const tabLabel = qs("#printTplTabLabel");
  const tabAcceptanceCapitalization = qs("#printTplTabAcceptanceCapitalization");
  const tabOutbound = qs("#printTplTabOutbound");
  const tabAssetChange = qs('#printTplTabAssetChange');
  const pageLabel = qs("#printTplPageLabel");
  const inpPageWidth = qs("#printTplPageWidth");
  const inpPageHeight = qs("#printTplPageHeight");
  const inpBorder = qs("#printTplBorder");
  const zoomRange = qs("#printTplZoom");
  const zoomLabel = qs("#printTplZoomLabel");
  const typeBtns = document.querySelectorAll("[data-add-row]");
  const gridBtns = document.querySelectorAll("[data-grid-action]");
  const mergeBtns = document.querySelectorAll("[data-merge-action]");
  const inspector = qs("#printTplInspector");
  const inspectorEmpty = qs("#printTplInspectorEmpty");
  const deleteBtn = qs("#printTplDeleteSelected");
  const inpType = qs("#printTplInpType");
  const inpLabel = qs("#printTplInpLabel");
  const inpField = qs("#printTplInpField");
  const inpRowSpan = qs("#printTplInpRowSpan");
  const inpColSpan = qs("#printTplInpColSpan");
  const inpAlign = qs("#printTplInpAlign");
  const inpFontSize = qs("#printTplInpFontSize");
  const inpBold = qs("#printTplInpBold");
  const assetChangeFieldList = qs('#assetChangeFieldList');
  const assetChangeStatus = qs('#assetChangeStatus');
  const assetChangeSave = qs('#assetChangeSave');
  const assetChangeReload = qs('#assetChangeReload');
  if (!canvas || !fieldListWrap || !inspector || !inspectorEmpty) return;

  const state = {
    active: "label",
    options: [],
    grid: { rows: 6, cols: 4, cells: [] },
    page: { width: 60, height: 40 },
    border: "all",
    zoom: 100,
  };
  const assetChangeState = {
    fields: [],
    options: [],
  };
  let selected = { r: 0, c: 0 };

  // 资产变更表字段配置（管理页）
  function renderAssetChangeFields() {
    if (!assetChangeFieldList) return;
    assetChangeFieldList.innerHTML = '';
    if (!assetChangeState.options.length) {
      assetChangeFieldList.innerHTML = '<div class="text-gray-400 text-sm">暂无字段</div>';
      return;
    }
    assetChangeState.options.forEach((opt) => {
      const id = `chg-${opt.key}`;
      const checked = assetChangeState.fields.includes(opt.key);
      const item = document.createElement('label');
      item.className = 'flex items-center gap-2 rounded-lg border border-gray-200 bg-white px-3 py-2 text-sm text-gray-800 hover:border-blue-300';
      item.innerHTML = `<input type="checkbox" id="${id}" class="form-checkbox h-4 w-4 text-blue-600" ${checked ? 'checked' : ''} data-key="${opt.key}"> <span>${escapeHTML(opt.label || opt.key)}</span>`;
      const input = item.querySelector('input');
      input.addEventListener('change', () => {
        const key = input.dataset.key;
        if (input.checked) {
          if (!assetChangeState.fields.includes(key)) assetChangeState.fields.push(key);
        } else {
          assetChangeState.fields = assetChangeState.fields.filter((k) => k !== key);
        }
      });
      assetChangeFieldList.appendChild(item);
    });
  }

  async function loadAssetChangeTemplate() {
    if (!assetChangeFieldList) return;
    if (assetChangeStatus) {
      assetChangeStatus.className = 'alert alert-info';
      assetChangeStatus.textContent = '加载中...';
      assetChangeStatus.classList.remove('hidden');
    }
    try {
      const { data } = await fetchJSON('/admin/api/print-asset-change-template');
      if (!data || data.code !== 0) throw new Error((data && data.message) || '加载失败');
      const tpl = data.data.template || data.template || {};
      const opts = data.data.options || data.options || [];
      assetChangeState.options = opts;
      assetChangeState.fields = Array.isArray(tpl.fields) && tpl.fields.length ? tpl.fields : opts.map((o) => o.key);
      renderAssetChangeFields();
      if (assetChangeStatus) assetChangeStatus.className = 'alert hidden';
    } catch (err) {
      if (assetChangeStatus) {
        assetChangeStatus.className = 'alert alert-error';
        assetChangeStatus.textContent = err.message || '加载失败';
      }
    }
  }

  async function saveAssetChangeTemplate() {
    if (!assetChangeFieldList) return;
    if (assetChangeStatus) {
      assetChangeStatus.className = 'alert alert-info';
      assetChangeStatus.textContent = '保存中...';
      assetChangeStatus.classList.remove('hidden');
    }
    assetChangeSave && (assetChangeSave.disabled = true);
    try {
      const { data } = await fetchJSON('/admin/api/print-asset-change-template', {
        method: 'PUT',
        body: JSON.stringify({ fields: assetChangeState.fields }),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || '保存失败');
      if (assetChangeStatus) {
        assetChangeStatus.className = 'alert alert-success';
        assetChangeStatus.textContent = data.message || '保存成功';
      }
    } catch (err) {
      if (assetChangeStatus) {
        assetChangeStatus.className = 'alert alert-error';
        assetChangeStatus.textContent = err.message || '保存失败';
      }
    } finally {
      assetChangeSave && (assetChangeSave.disabled = false);
    }
  }

  function setStatus(type, msg) {
    if (!statusEl) return;
    if (!msg) {
      statusEl.className = "status-message hidden";
      statusEl.textContent = "";
      return;
    }
    statusEl.className = `status-message ${type}`;
    statusEl.textContent = msg;
  }

  function emptyCell() {
    return { type: "empty", label: "", key: "", align: "left", font_size: 0, bold: false, row_span: 1, col_span: 1, hidden: false, root_row: 0, root_col: 0 };
  }

  function ensureGrid(grid) {
    const rows = grid?.rows && grid.rows > 0 ? grid.rows : 6;
    const cols = grid?.cols && grid.cols > 0 ? grid.cols : 4;
    const cells = Array.from({ length: rows }).map(() => Array.from({ length: cols }).map(() => emptyCell()));
    if (grid && Array.isArray(grid.cells)) {
      for (let r = 0; r < Math.min(rows, grid.cells.length); r++) {
        for (let c = 0; c < Math.min(cols, grid.cells[r].length); c++) {
          const merged = { ...emptyCell(), ...grid.cells[r][c] };
          if (!merged.align) merged.align = "left";
          cells[r][c] = merged;
        }
      }
    }
    return { rows, cols, cells };
  }

  function reapplyMergeMask() {
    const { rows, cols, cells } = state.grid;
    // reset
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        const cell = { ...cells[r][c] };
        cell.hidden = false;
        cell.root_row = 0;
        cell.root_col = 0;
        cells[r][c] = cell;
      }
    }
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        const cell = cells[r][c];
        if ((cell.row_span || 1) <= 1 && (cell.col_span || 1) <= 1) continue;
        for (let rr = r; rr < Math.min(rows, r + (cell.row_span || 1)); rr++) {
          for (let cc = c; cc < Math.min(cols, c + (cell.col_span || 1)); cc++) {
            if (rr === r && cc === c) continue;
            cells[rr][cc] = { type: "empty", label: "", key: "", hidden: true, root_row: r, root_col: c, row_span: 1, col_span: 1 };
          }
        }
      }
    }
  }

  function renderFieldList() {
    fieldListWrap.innerHTML = "";

    const emptyTpl = document.getElementById("tplPrintFieldEmpty");
    const itemTpl = document.getElementById("tplPrintFieldItem");
    const optionTpl = document.getElementById("tplPrintFieldOption");

    if (!state.options.length) {
      if (emptyTpl?.content) {
        fieldListWrap.appendChild(emptyTpl.content.cloneNode(true));
      } else {
        fieldListWrap.innerHTML = '<div class="text-gray-400 text-sm">暂无字段</div>';
      }
      return;
    }

    if (inpField) {
      inpField.innerHTML = "";
      const frag = document.createDocumentFragment();
      state.options.forEach((opt) => {
        if (optionTpl?.content) {
          const node = optionTpl.content.firstElementChild.cloneNode(true);
          node.value = opt.key;
          node.textContent = escapeHTML(opt.label);
          frag.appendChild(node);
        } else {
          const optEl = document.createElement("option");
          optEl.value = opt.key;
          optEl.textContent = escapeHTML(opt.label);
          frag.appendChild(optEl);
        }
      });
      inpField.appendChild(frag);
    }

    const options = [...state.options, { label: "二维码", key: "__qr__" }];
    const listFrag = document.createDocumentFragment();

    options.forEach((opt) => {
      let itemNode;
      if (itemTpl?.content) {
        itemNode = itemTpl.content.firstElementChild.cloneNode(true);
        itemNode.textContent = opt.label;
      } else {
        itemNode = document.createElement("div");
        itemNode.className = "field-item";
        
        // Create icon
        const icon = document.createElement("div");
        icon.className = "field-item-icon";
        icon.textContent = opt.key === "__qr__" ? "QR" : "F";
        
        // Create text
        const text = document.createElement("div");
        text.className = "field-item-text";
        text.textContent = opt.label;
        
        itemNode.appendChild(icon);
        itemNode.appendChild(text);
      }

      itemNode.addEventListener("click", () => {
        if (selected.r == null || selected.c == null) {
          setStatus("info", "请先点击右侧单元格再设置字段");
          return;
        }
        if (opt.key === "__qr__") {
          updateSelectedCell({ type: "qr", label: "二维码", row_span: 1, col_span: 1 });
        } else {
          updateSelectedCell({ type: "field", key: opt.key, label: opt.label, row_span: 1, col_span: 1 });
        }
      });

      listFrag.appendChild(itemNode);
    });

    fieldListWrap.appendChild(listFrag);
  }

  function renderCanvas() {
    const { rows, cols, cells } = state.grid;
    const { width: canvasWidth, height: canvasHeight } = computeCanvasSize();
    canvas.style.width = `${canvasWidth}px`;
    canvas.style.height = `${canvasHeight}px`;
    const colWidth = canvasWidth / cols;
    const rowHeight = canvasHeight / rows;

    // Set CSS variables for dynamic grid background
    canvas.style.setProperty('--cell-width', `${colWidth}px`);
    canvas.style.setProperty('--cell-height', `${rowHeight}px`);

    const borderMode = (state.border || "all").toLowerCase();
    const showAll = borderMode === "all";
    const showOuter = borderMode === "outer";
    
    // Update canvas classes for modern styling
    canvas.className = "template-canvas";
    if (showAll) {
      canvas.classList.add("grid-all");
    } else if (showOuter) {
      canvas.classList.add("grid-outer");
    } else {
      canvas.classList.add("grid-none");
    }

    if (colLabels) {
      colLabels.style.gridTemplateColumns = `repeat(${cols}, ${colWidth}px)`;
      colLabels.style.width = `${canvasWidth}px`;
      colLabels.innerHTML = "";
      for (let c = 0; c < cols; c++) {
        const lab = document.createElement("div");
        lab.className = "col-label";
        lab.style.width = `${colWidth}px`;
        lab.style.height = "16px";
        lab.textContent = c + 1;
        colLabels.appendChild(lab);
      }
    }
    if (rowLabels) {
      rowLabels.style.height = `${canvasHeight}px`;
      rowLabels.innerHTML = "";
      for (let r = 0; r < rows; r++) {
        const lab = document.createElement("div");
        lab.className = "row-label";
        lab.style.height = `${rowHeight}px`;
        lab.style.width = "16px";
        lab.textContent = r + 1;
        rowLabels.appendChild(lab);
      }
    }

    canvas.innerHTML = "";
    canvas.style.display = "grid";
    canvas.style.gridTemplateColumns = `repeat(${cols}, 1fr)`;
    canvas.style.gridTemplateRows = `repeat(${rows}, 1fr)`;

    const selectedCell = selected.r != null && selected.c != null ? cells[selected.r][selected.c] : null;
    for (let r = 0; r < rows; r++) {
      for (let c = 0; c < cols; c++) {
        const cell = cells[r][c];
        if (cell.hidden) continue;
        const block = document.createElement("div");
        // Base cell class
        block.className = "canvas-cell";
        
        // Add type-specific classes
        if (cell.type === "field") {
          block.classList.add("field");
        } else if (cell.type === "text") {
          block.classList.add("text");
        } else if (cell.type === "qr") {
          block.classList.add("qr");
        } else if (cell.type === "empty") {
          block.classList.add("empty");
        }
        
        // Add alignment class
        const align = (cell.align || "left").toLowerCase();
        block.classList.add(`align-${align}`);
        
        const inSelectedSpan =
          selectedCell &&
          r >= selected.r &&
          r < selected.r + (selectedCell.row_span || 1) &&
          c >= selected.c &&
          c < selected.c + (selectedCell.col_span || 1);
        if (inSelectedSpan) block.classList.add("in-selection");
        if (selected.r === r && selected.c === c) block.classList.add("selected");
        block.dataset.r = r;
        block.dataset.c = c;
        block.style.gridRow = `${r + 1} / span ${Math.max(cell.row_span || 1, 1)}`;
        block.style.gridColumn = `${c + 1} / span ${Math.max(cell.col_span || 1, 1)}`;
        
        // Set cell content based on type
        const typeLabel = cell.type === "field" ? (cell.label || cell.key || "字段") : 
                        cell.type === "qr" ? "QR" : 
                        cell.type === "text" ? (cell.label || "文本") : 
                        "";
        
        // Create content wrapper for better text handling
        const contentWrapper = document.createElement("span");
        contentWrapper.style.overflow = "hidden";
        contentWrapper.style.textOverflow = "ellipsis";
        contentWrapper.style.whiteSpace = "nowrap";
        contentWrapper.style.width = "100%";
        if (cell.font_size && Number(cell.font_size) > 0) {
          contentWrapper.style.fontSize = `${Number(cell.font_size)}px`;
        } else {
          contentWrapper.style.removeProperty("font-size");
        }
        contentWrapper.style.fontWeight = cell.bold ? "700" : "400";
        contentWrapper.textContent = typeLabel;
        
        block.innerHTML = "";
        block.appendChild(contentWrapper);
        block.addEventListener("click", () => setSelection(r, c));
        canvas.appendChild(block);
      }
    }
    updateSelectionMask();
    renderPageLabel();
  }

  function renderPageLabel() {
    if (!pageLabel) return;
    const { width, height } = state.page || {};
    if (!width || !height) {
      pageLabel.textContent = "";
      return;
    }
    pageLabel.textContent = `${Number(width).toFixed(1).replace(/\.0$/, "")}×${Number(height).toFixed(1).replace(/\.0$/, "")}mm`;
  }

  function syncZoomLabel() {
    if (zoomLabel) zoomLabel.textContent = `${state.zoom}%`;
    if (zoomRange && Number(zoomRange.value) !== Number(state.zoom)) zoomRange.value = state.zoom;
  }

  function computeCanvasSize() {
    const baseWidth = 420; // px base width for 100%
    const { width, height } = state.page || {};
    const ratio = width && height ? height / width : 1;
    const zoomFactor = (state.zoom || 100) / 100;
    const canvasWidth = baseWidth * zoomFactor;
    const canvasHeight = baseWidth * ratio * zoomFactor;
    return { width: canvasWidth, height: canvasHeight };
  }

  function syncPageInputs() {
    if (inpPageWidth) inpPageWidth.value = state.page.width ?? "";
    if (inpPageHeight) inpPageHeight.value = state.page.height ?? "";
    renderPageLabel();
    renderCanvas();
  }

  function updatePageSize(patch) {
    const width = patch.width != null ? Number(patch.width) : state.page.width;
    const height = patch.height != null ? Number(patch.height) : state.page.height;
    if (width > 0) state.page.width = width;
    if (height > 0) state.page.height = height;
    syncPageInputs();
  }

  function updateZoom(val) {
    const num = Number(val);
    if (!Number.isFinite(num)) return;
    state.zoom = Math.min(160, Math.max(60, num));
    syncZoomLabel();
    renderCanvas();
  }

  function updateSelectionMask() {
    if (!selectionMask) return;
    const { r, c } = selected;
    const { rows, cols, cells } = state.grid;
    if (r == null || c == null || !cells[r] || !cells[r][c]) {
      selectionMask.classList.add("hidden");
      if (colLabels) Array.from(colLabels.children).forEach((el) => el.classList.remove("bg-blue-50", "text-blue-500", "font-semibold"));
      if (rowLabels) Array.from(rowLabels.children).forEach((el) => el.classList.remove("bg-blue-50", "text-blue-500", "font-semibold"));
      return;
    }
    const cell = cells[r][c];
    const canvasRect = canvas.getBoundingClientRect();
    const colWidth = canvasRect.width / cols;
    const rowHeight = canvasRect.height / rows;
    const top = r * rowHeight;
    const left = c * colWidth;
    const height = rowHeight * (cell.row_span || 1);
    const width = colWidth * (cell.col_span || 1);
    selectionMask.style.top = `${top}px`;
    selectionMask.style.left = `${left}px`;
    selectionMask.style.width = `${width}px`;
    selectionMask.style.height = `${height}px`;
    selectionMask.classList.remove("hidden");
    if (colLabels) {
      Array.from(colLabels.children).forEach((el, idx) => {
        const inSpan = idx >= c && idx < c + (cell.col_span || 1);
        el.classList.toggle("bg-blue-50", inSpan);
        el.classList.toggle("text-blue-500", inSpan);
        el.classList.toggle("font-semibold", inSpan);
      });
    }
    if (rowLabels) {
      Array.from(rowLabels.children).forEach((el, idx) => {
        const inSpan = idx >= r && idx < r + (cell.row_span || 1);
        el.classList.toggle("bg-blue-50", inSpan);
        el.classList.toggle("text-blue-500", inSpan);
        el.classList.toggle("font-semibold", inSpan);
      });
    }
  }

  function syncInspector(r, c) {
    const cell = state.grid.cells?.[r]?.[c];
    if (!cell) {
      inspector.classList.add("hidden");
      inspectorEmpty.classList.remove("hidden");
      return;
    }
    inspectorEmpty.classList.add("hidden");
    inspector.classList.remove("hidden");
    inpType.value = cell.type || "empty";
    inpLabel.value = cell.label || "";
    inpField.value = cell.key || "";
    inpRowSpan.value = cell.row_span || 1;
    inpColSpan.value = cell.col_span || 1;
    if (inpAlign) inpAlign.value = (cell.align || "left").toLowerCase();
    if (inpFontSize) inpFontSize.value = cell.font_size && Number(cell.font_size) > 0 ? Number(cell.font_size) : "";
    if (inpBold) inpBold.checked = Boolean(cell.bold);
    inpField.disabled = inpType.value !== "field";
  }

  function clamp(val, min, max) {
    return Math.max(min, Math.min(max, val));
  }

  function updateSelectedCell(updater) {
    const { r, c } = selected;
    if (r == null || c == null) return;
    const g = state.grid;
    const cell = { ...g.cells[r][c] };
    Object.entries(updater || {}).forEach(([k, v]) => {
      if (v === undefined || v === null) return;
      if (typeof v === "number" && Number.isNaN(v)) return;
      cell[k] = v;
    });
    if (!cell.align) cell.align = "left";
    cell.row_span = clamp(cell.row_span || 1, 1, g.rows - r);
    cell.col_span = clamp(cell.col_span || 1, 1, g.cols - c);
    g.cells[r][c] = cell;
    reapplyMergeMask();
    renderCanvas();
    syncInspector(r, c);
  }

  function updateTabs() {
    const tabs = [
      { el: tabLabel, key: "label" },
      { el: tabAcceptanceCapitalization, key: "acceptance-capitalization" },
      { el: tabOutbound, key: "outbound" },
      { el: tabAssetChange, key: 'asset-change' },
    ];
    tabs.forEach(({ el, key }) => {
      if (!el) return;
      const active = state.active === key;
      el.classList.toggle("active", active);
    });
  }

  async function loadTemplate() {
    setStatus("info", "正在加载模板...");
    try {
      const urlMap = {
        label: "/admin/api/print-label-template",
        'acceptance-capitalization': "/admin/api/print-acceptance-capitalization-template",
        outbound: "/admin/api/print-asset-outbound-template",
        'asset-change': "/admin/api/print-asset-change-template",
      };
      const url = urlMap[state.active] || urlMap.label;
      const { data } = await fetchJSON(url);
      if (!data || data.code !== 0) throw new Error((data && data.message) || "加载失败");
      const tpl = data.data.template || data.template || data.data || {};
      const opts = data.data.options || data.options || [];
      state.options = opts;
      state.grid = ensureGrid(tpl.grid);
      state.border = (tpl.border || "all").toLowerCase();
      if (tpl.page) {
        state.page = {
          width: Number(tpl.page.width) || state.page.width,
          height: Number(tpl.page.height) || state.page.height,
        };
      }
      if (inpBorder) inpBorder.value = state.border;
      reapplyMergeMask();
      renderFieldList();
      renderCanvas();
      setSelection(0, 0);
      syncPageInputs();
      setStatus("", "");
    } catch (err) {
      setStatus("error", err.message || "加载失败");
    }
  }

  async function saveTemplate() {
    setStatus("", "");
    const payload = {
      grid: state.grid,
      page: state.page,
      border: state.border,
    };
    saveBtn.disabled = true;
    try {
      const urlMap = {
        label: "/admin/api/print-label-template",
        'acceptance-capitalization': "/admin/api/print-acceptance-capitalization-template",
        outbound: "/admin/api/print-asset-outbound-template",
        'asset-change': "/admin/api/print-asset-change-template",
      };
      const url = urlMap[state.active] || urlMap.label;
      const { data } = await fetchJSON(url, {
        method: "PUT",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || "保存失败");
      setStatus("success", data.message || "保存成功");
    } catch (err) {
      setStatus("error", err.message || "保存失败");
    } finally {
      saveBtn.disabled = false;
    }
  }

  async function restoreDefaultTemplate() {
    // Only allow restore for acceptance-capitalization template
    if (state.active !== 'acceptance-capitalization') {
      setStatus("error", "Only acceptance capitalization template can be restored to default");
      return;
    }

    if (!confirm("Are you sure you want to restore the default acceptance capitalization template? This will overwrite all current customizations.")) {
      return;
    }

    setStatus("info", "Restoring default template...");
    restoreBtn.disabled = true;

    try {
      const url = "/admin/api/print-acceptance-capitalization-template/restore";
      const { data } = await fetchJSON(url, {
        method: 'POST',
      });

      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || 'Failed to restore default template');
      }

      // Reload the template after successful restore
      await loadTemplate();
      setStatus("success", "Default template restored successfully");
    } catch (err) {
      console.error("Restore default template error:", err);
      setStatus("error", err.message || "Failed to restore default template");
    } finally {
      restoreBtn.disabled = false;
    }
  }

  function setSelection(r, c) {
    selected = { r, c };
    renderCanvas();
    syncInspector(r, c);
  }

  typeBtns.forEach((btn) => {
    btn.addEventListener("click", () => {
      const type = btn.dataset.addRow;
      if (selected.r == null || selected.c == null) {
        setStatus("info", "请先选择要编辑的单元格");
        return;
      }
      const base = { type, row_span: 1, col_span: 1 };
      if (type === "text") base.label = "自定义文本";
      if (type === "field") base.key = state.options[0]?.key || "asset_no";
      if (type === "qr") base.label = "二维码";
      updateSelectedCell(base);
    });
  });

  gridBtns.forEach((btn) => {
    btn.addEventListener("click", () => {
      const action = btn.dataset.gridAction;
      const g = state.grid;
      if (action === "add-row") {
        g.rows += 1;
        g.cells.push(Array.from({ length: g.cols }).map(() => emptyCell()));
      } else if (action === "add-col") {
        g.cols += 1;
        g.cells.forEach((row) => row.push(emptyCell()));
      } else if (action === "del-row") {
        if (g.rows > 1) {
          const { r } = selected;
          g.cells.splice(r, 1);
          g.rows -= 1;
          selected.r = Math.max(0, Math.min(selected.r, g.rows - 1));
        }
      } else if (action === "del-col") {
        if (g.cols > 1) {
          const { c } = selected;
          g.cells.forEach((row) => row.splice(c, 1));
          g.cols -= 1;
          selected.c = Math.max(0, Math.min(selected.c, g.cols - 1));
        }
      }
      reapplyMergeMask();
      renderCanvas();
      syncInspector(selected.r, selected.c);
    });
  });

  mergeBtns.forEach((btn) => {
    btn.addEventListener("click", () => {
      const action = btn.dataset.mergeAction;
      const { r, c } = selected;
      if (r == null || c == null) {
        setStatus("info", "请先选择单元格");
        return;
      }
      const cell = state.grid.cells[r][c];
      if (action === "row+") {
        updateSelectedCell({ row_span: (cell.row_span || 1) + 1 });
      } else if (action === "col+") {
        updateSelectedCell({ col_span: (cell.col_span || 1) + 1 });
      } else if (action === "reset") {
        updateSelectedCell({ row_span: 1, col_span: 1 });
      }
    });
  });

  [inpType, inpLabel, inpField, inpRowSpan, inpColSpan, inpAlign, inpFontSize, inpBold].forEach((input) => {
    if (!input) return;
    input.addEventListener("input", () => {
      const patch = {};
      if (input === inpType) patch.type = inpType.value;
      else if (input === inpLabel) patch.label = inpLabel.value;
      else if (input === inpField) patch.key = inpField.value;
      else if (input === inpRowSpan) patch.row_span = Number(inpRowSpan.value);
      else if (input === inpColSpan) patch.col_span = Number(inpColSpan.value);
      else if (input === inpAlign) patch.align = inpAlign.value;
      else if (input === inpFontSize) {
        const raw = Number(inpFontSize.value);
        patch.font_size = Number.isFinite(raw) && raw > 0 ? Math.min(24, Math.max(5, raw)) : 0;
      } else if (input === inpBold) patch.bold = Boolean(inpBold.checked);
      updateSelectedCell(patch);
    });
  });

  if (deleteBtn) {
    deleteBtn.addEventListener("click", () => {
      if (selected.r == null || selected.c == null) return;
      state.grid.cells[selected.r][selected.c] = { ...emptyCell() };
      reapplyMergeMask();
      renderCanvas();
      syncInspector(selected.r, selected.c);
    });
  }
  if (inpBorder) {
    inpBorder.addEventListener("change", () => {
      const val = inpBorder.value || "all";
      state.border = val.toLowerCase();
      renderCanvas();
    });
    inpBorder.value = state.border;
  }
  if (zoomRange) {
    zoomRange.addEventListener("input", () => updateZoom(zoomRange.value));
    syncZoomLabel();
  }
  if (saveBtn) saveBtn.addEventListener("click", saveTemplate);
  if (reloadBtn) reloadBtn.addEventListener("click", loadTemplate);
  if (restoreBtn) restoreBtn.addEventListener("click", restoreDefaultTemplate);
  if (assetChangeSave) assetChangeSave.addEventListener('click', saveTemplate);
  if (assetChangeReload) assetChangeReload.addEventListener('click', loadTemplate);
  const tabBindings = [
    { el: tabLabel, key: "label" },
    { el: tabAcceptanceCapitalization, key: "acceptance-capitalization" },
    { el: tabOutbound, key: "outbound" },
    { el: tabAssetChange, key: 'asset-change' },
  ];
  tabBindings.forEach(({ el, key }) => {
    if (!el) return;
    el.addEventListener("click", () => {
      state.active = key;
      updateTabs();
      loadTemplate();
    });
  });

  updateTabs();
  loadTemplate();
}
