// 管理后台仪表盘


function initAdminDashboard() {
  const dashboard = qs("#adminDashboard");
  if (!dashboard) return;
  if (getCurrentRole() !== "admin") return;

  // 企业微信同步面板元素
  const wecomPanel = qs("#wecomSyncPanel");
  const wecomDeptSelect = qs("#wecomDepartmentSelect");
  const wecomIncludeChildren = qs("#wecomIncludeChildren");
  const wecomFetchBtn = qs("#wecomFetchMembers");
  const wecomReloadBtn = qs("#wecomReloadDepartments");
  const wecomStatusBox = qs("#wecomSyncStatus");
  const wecomTableBody = qs("#wecomMemberTableBody");
  const wecomMemberRowTemplate = qs("#wecomMemberRowTemplate");
  const wecomMemberEmptyTemplate = qs("#wecomMemberEmptyTemplate");
  const wecomDeptCount = qs("#wecomDeptCount");
  const wecomMemberCount = qs("#wecomMemberCount");
  const wecomLastSyncAt = qs("#wecomLastSyncAt");
  // 自动同步元素
  const wecomAutoEnabled = qs("#wecomAutoEnabled");
  const wecomAutoSave = qs("#wecomAutoSave");
  const wecomAutoTrigger = qs("#wecomAutoTrigger");
  const wecomAutoMode = qs("#wecomAutoMode");
  const wecomAutoInterval = qs("#wecomAutoInterval");
  const wecomAutoDailyTime = qs("#wecomAutoDailyTime");
  const wecomAutoIntervalWrap = qs("#wecomAutoIntervalWrap");
  const wecomAutoDailyWrap = qs("#wecomAutoDailyWrap");
  const wecomAutoDeptSelect = qs("#wecomAutoDepartmentSelect");
  const wecomAutoIncludeChildren = qs("#wecomAutoIncludeChildren");
  const wecomAutoDefaultRole = qs("#wecomAutoDefaultRole");
  const wecomAutoDefaultStatus = qs("#wecomAutoDefaultStatus");
  const wecomAutoLastRun = qs("#wecomAutoLastRun");
  const wecomAutoNextRun = qs("#wecomAutoNextRun");
  const wecomAutoLastResult = qs("#wecomAutoLastResult");
  const wecomAutoStatus = qs("#wecomAutoStatus");
  const wecomAutoLogBody = qs("#wecomAutoLogBody");
  const wecomAutoLogRowTemplate = qs("#wecomAutoLogRowTemplate");
  const wecomAutoLogEmptyTemplate = qs("#wecomAutoLogEmptyTemplate");
  const wecomAutoLogPagination = qs("#wecomAutoLogPagination");
  const wecomAutoLogTotal = qs("#wecomAutoLogTotal");
  const wecomAutoLogPage = qs("#wecomAutoLogPage");
  const wecomAutoLogTotalPages = qs("#wecomAutoLogTotalPages");
  const wecomAutoLogPageSizeSelect = qs("#wecomAutoLogPageSize");
  const wecomAutoLogPrev = qs("#wecomAutoLogPrev");
  const wecomAutoLogNext = qs("#wecomAutoLogNext");
  const wecomAutoLogGoto = qs("#wecomAutoLogGoto");
  const wecomAutoLogGotoBtn = qs("#wecomAutoLogGotoBtn");

  const wecomState = {
    departments: [],
    departmentsTree: [],
    members: [],
    loadingDepartments: false,
    loadingMembers: false,
    lastDepartmentID: null,
    expandedDeptIds: {}, // { [id]: boolean }
    autoSettings: null,
    autoLogs: [],
    autoLogPage: 1,
    autoLogPageSize: 10,
    autoLogTotal: 0,
    autoLogTotalPages: 1,
  };

  function getDeptId(dept) {
    if (!dept || typeof dept !== "object") return 0;
    const raw =
      dept.id ??
      dept.department_id ??
      dept.departmentid ??
      dept.dept_id ??
      dept.deptid ??
      dept.ID ??
      dept.DepartmentID ??
      dept.DepartmentId;
    const id = Number(raw);
    return Number.isFinite(id) ? id : 0;
  }

  function getDeptName(dept) {
    if (!dept || typeof dept !== "object") return "";
    return (
      dept.name ??
      dept.department_name ??
      dept.departmentName ??
      dept.dept_name ??
      dept.deptName ??
      ""
    );
  }

  function showWeComStatus(type, message) {
    if (!wecomStatusBox) return;
    if (!message) {
      wecomStatusBox.classList.add("hidden");
      wecomStatusBox.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    wecomStatusBox.className = `mb-4 px-4 py-3 rounded-xl text-sm ${styles[type] || styles.info}`;
    wecomStatusBox.textContent = message;
    wecomStatusBox.classList.remove("hidden");
  }

  function renderWeComDepartments() {
    if (!wecomDeptSelect) return;
    if (!wecomState.departments.length) {
      wecomDeptSelect.innerHTML = '<option value="">暂无部门数据</option>';
      if (wecomDeptCount) wecomDeptCount.textContent = "0";
      // tree view removed
      return;
    }
    const options = wecomState.departments
      .map((dept) => {
        const id = getDeptId(dept);
        const name = getDeptName(dept) || `部门ID ${id ?? ""}`;
        if (!id) return "";
        return `<option value="${id}">${escapeHTML(name)} (ID: ${id})</option>`;
      })
      .filter(Boolean)
      .join("");
    wecomDeptSelect.innerHTML = `<option value="">请选择部门</option>${options}`;
    if (wecomState.lastDepartmentID) {
      wecomDeptSelect.value = String(wecomState.lastDepartmentID);
    }
    if (wecomDeptCount) wecomDeptCount.textContent = String(wecomState.departments.length || 0);
    renderWeComDeptTree();
  }

  function renderWeComDeptTree() {
    return;
  }

  function renderWeComAutoDepartments() {
    if (!wecomAutoDeptSelect) return;
    if (!wecomState.departments.length) {
      // 若主下拉已有选项，复用
      if (wecomDeptSelect && wecomDeptSelect.options.length > 1) {
        wecomAutoDeptSelect.innerHTML = wecomDeptSelect.innerHTML;
      } else {
        wecomAutoDeptSelect.innerHTML = '<option value="">暂无部门数据</option>';
      }
      return;
    }
    const options = wecomState.departments
      .map((dept) => {
        const id = getDeptId(dept);
        const name = getDeptName(dept) || `部门ID ${id ?? ""}`;
        if (!id) return "";
        return `<option value="${id}">${escapeHTML(name)} (ID: ${id})</option>`;
      })
      .filter(Boolean)
      .join("");
    wecomAutoDeptSelect.innerHTML = `<option value="">请选择部门</option>${options}`;
    if (wecomState.autoSettings && wecomState.autoSettings.department_id) {
      wecomAutoDeptSelect.value = String(wecomState.autoSettings.department_id);
    }
  }

  function renderWeComMembers() {
    if (!wecomTableBody) return;
    const rowTemplate = wecomMemberRowTemplate?.content?.firstElementChild;
    const fallbackTemplate = document.getElementById("wecomMemberRowFallbackTemplate")?.content?.firstElementChild;
    const emptyTemplate = wecomMemberEmptyTemplate?.content;

    if (!wecomState.members.length) {
      if (wecomMemberCount) wecomMemberCount.textContent = "0";
      wecomTableBody.innerHTML = "";
      if (emptyTemplate) {
        wecomTableBody.appendChild(emptyTemplate.cloneNode(true));
      } else {
        wecomTableBody.innerHTML = '<tr><td colspan="4" class="px-4 py-6 text-center text-gray-400 text-sm">未查询到企业微信成员</td></tr>';
      }
      return;
    }

    if (wecomMemberCount) wecomMemberCount.textContent = String(wecomState.members.length || 0);

    const renderRow = (templateEl, member) => {
      const row = templateEl.cloneNode(true);
      const departmentNames = (member.department || [])
        .map((id) => {
          const dept = wecomState.departments.find((item) => Number(getDeptId(item)) === Number(id));
          return dept ? getDeptName(dept) || `部门ID ${id}` : `部门ID ${id}`;
        })
        .join("、") || "-";
      const deptCount = (member.department && member.department.length) || 0;

      const setFieldText = (field, value) => {
        const el = row.querySelector(`[data-field="${field}"]`);
        if (el) el.textContent = value;
      };

      setFieldText("userid", member.userid || "-");
      setFieldText("name", member.name || "-");
      setFieldText("departments", departmentNames);
      setFieldText("deptCount", String(deptCount));

      wecomTableBody.appendChild(row);
    };

    const templateToUse = rowTemplate || fallbackTemplate;
    if (!templateToUse) {
      wecomTableBody.innerHTML = "";
      return;
    }

    wecomTableBody.innerHTML = "";
    wecomState.members.forEach((member) => renderRow(templateToUse, member));
  }

  async function loadWeComDepartments(force = false) {
    if (!wecomPanel || wecomState.loadingDepartments) return;
    if (wecomState.departments.length && !force) {
      renderWeComDepartments();
      renderWeComAutoDepartments();
      return;
    }
    try {
      wecomState.loadingDepartments = true;
      if (wecomDeptSelect) {
        wecomDeptSelect.innerHTML = '<option value="">加载中...</option>';
      }
      showWeComStatus("info", "正在加载企业微信部门...");
      const response = await fetchJSON("/api/wecom/departments");
      if (!response.data || response.data.code !== 0) {
        throw new Error((response.data && response.data.message) || "加载企业微信部门失败");
      }
      const payload = response.data.data || {};
      // 兼容不同字段名
      wecomState.departments =
        payload.departments ||
        payload.data ||
        payload.department ||
        [];
      wecomState.departmentsTree = payload.departments_tree || payload.tree || [];
      wecomState.expandedDeptIds = {}; // 重置展开状态，默认收起
      renderWeComDepartments();
      showWeComStatus("success", `已加载 ${wecomState.departments.length} 个部门`);
      renderWeComAutoDepartments();
    } catch (err) {
      wecomState.departments = [];
      renderWeComDepartments();
      renderWeComAutoDepartments();
      showWeComStatus("error", err.message || "企业微信部门加载失败，请确认已配置企业微信凭证");
    } finally {
      wecomState.loadingDepartments = false;
    }
  }

  // 自动同步：模式显示
  function updateAutoModeVisibility() {
    if (!wecomAutoMode) return;
    const mode = wecomAutoMode.value;
    if (mode === "daily") {
      wecomAutoDailyWrap?.classList.remove("hidden");
      wecomAutoIntervalWrap?.classList.add("hidden");
    } else {
      wecomAutoDailyWrap?.classList.add("hidden");
      wecomAutoIntervalWrap?.classList.remove("hidden");
    }
  }

  function fillAutoSettings(settings = {}) {
    wecomState.autoSettings = settings;
    if (wecomAutoEnabled) wecomAutoEnabled.checked = !!settings.enabled;
    if (wecomAutoMode) wecomAutoMode.value = settings.mode || "interval";
    if (wecomAutoInterval) wecomAutoInterval.value = settings.interval_minutes || 60;
    if (wecomAutoDailyTime) wecomAutoDailyTime.value = settings.daily_time || "02:00";
    if (wecomAutoDeptSelect && settings.department_id) wecomAutoDeptSelect.value = String(settings.department_id);
    if (wecomAutoIncludeChildren) wecomAutoIncludeChildren.checked = !!settings.include_children;
    if (wecomAutoDefaultRole) wecomAutoDefaultRole.value = settings.default_role || "";
    if (wecomAutoDefaultStatus) wecomAutoDefaultStatus.value = settings.default_status || "";
    if (wecomAutoLastRun) wecomAutoLastRun.textContent = settings.last_run_at ? new Date(settings.last_run_at).toLocaleString("zh-CN") : "-";
    if (wecomAutoNextRun) wecomAutoNextRun.textContent = settings.next_run_at ? new Date(settings.next_run_at).toLocaleString("zh-CN") : "-";
    if (wecomAutoLastResult) wecomAutoLastResult.textContent = settings.last_result || "-";
    updateAutoModeVisibility();
    renderWeComAutoDepartments();
  }

  function renderAutoLogs({ logs = [], total = 0, page = 1, pageSize = 10 } = {}) {
    wecomState.autoLogs = logs || [];
    wecomState.autoLogTotal = total || 0;
    wecomState.autoLogPage = page || 1;
    wecomState.autoLogPageSize = pageSize || 10;
    const totalPages = Math.max(1, Math.ceil(wecomState.autoLogTotal / wecomState.autoLogPageSize));
    wecomState.autoLogTotalPages = totalPages;

    if (!wecomAutoLogBody) return;
    wecomAutoLogBody.innerHTML = "";

    const rowTemplate = wecomAutoLogRowTemplate?.content?.firstElementChild || null;
    const emptyTemplate = wecomAutoLogEmptyTemplate?.content || null;

    if (!wecomState.autoLogs.length) {
      if (emptyTemplate) {
        wecomAutoLogBody.appendChild(emptyTemplate.cloneNode(true));
      } else {
        wecomAutoLogBody.innerHTML = '<tr><td colspan="6" class="px-3 py-4 text-center text-gray-400">暂无日志</td></tr>';
      }
    } else if (rowTemplate) {
      wecomState.autoLogs.forEach((log) => {
        const row = rowTemplate.cloneNode(true);
        const started = log.started_at ? new Date(log.started_at).toLocaleString("zh-CN") : "-";
        const statusColor = log.status === "success" ? "text-green-600" : log.status === "failed" ? "text-red-600" : "text-gray-700";
        const summary = escapeHTML(log.summary || "-");
        const dept = log.department_id ? `部门 ${log.department_id}` : "-";

        const setFieldText = (field, value) => {
          const el = row.querySelector(`[data-field="${field}"]`);
          if (el) el.textContent = value;
          return el;
        };

        setFieldText("started", started);
        setFieldText("mode", log.mode || "-");
        setFieldText("department", dept);
        const statusEl = setFieldText("status", log.status || "-");
        if (statusEl) {
          statusEl.classList.remove("text-green-600", "text-red-600", "text-gray-700");
          statusEl.classList.add(statusColor);
        }
        setFieldText("summary", summary);
        setFieldText("counts", `${log.synced || 0} / ${log.updated || 0} / ${log.restored || 0} / ${log.skipped || 0}`);

        wecomAutoLogBody.appendChild(row);
      });
    } else {
      wecomAutoLogBody.innerHTML = wecomState.autoLogs
        .map((log) => {
          const started = log.started_at ? new Date(log.started_at).toLocaleString("zh-CN") : "-";
          const statusColor = log.status === "success" ? "text-green-600" : log.status === "failed" ? "text-red-600" : "text-gray-700";
          const summary = escapeHTML(log.summary || "-");
          const dept = log.department_id ? `部门 ${log.department_id}` : "-";
          return `<tr>
            <td class="px-3 py-2 whitespace-nowrap">${started}</td>
            <td class="px-3 py-2">${log.mode || "-"}</td>
            <td class="px-3 py-2">${dept}</td>
            <td class="px-3 py-2 ${statusColor}">${log.status || "-"}</td>
            <td class="px-3 py-2">${summary}</td>
            <td class="px-3 py-2 text-right">${log.synced || 0} / ${log.updated || 0} / ${log.restored || 0} / ${log.skipped || 0}</td>
          </tr>`;
        })
        .join("");
    }

    if (wecomAutoLogPagination) {
      wecomAutoLogPagination.style.display = total > 0 ? "flex" : "none";
    }
    if (wecomAutoLogPageSizeSelect && String(wecomAutoLogPageSizeSelect.value) !== String(wecomState.autoLogPageSize)) {
      wecomAutoLogPageSizeSelect.value = String(wecomState.autoLogPageSize);
    }
    if (wecomAutoLogTotal) wecomAutoLogTotal.textContent = String(total || 0);
    if (wecomAutoLogPage) wecomAutoLogPage.textContent = String(page || 1);
    if (wecomAutoLogTotalPages) wecomAutoLogTotalPages.textContent = String(totalPages || 1);
    if (wecomAutoLogPrev) wecomAutoLogPrev.disabled = page <= 1;
    if (wecomAutoLogNext) wecomAutoLogNext.disabled = page >= totalPages;
  }

  async function loadAutoSettings() {
    if (!wecomPanel) return;
    try {
      const res = await fetchJSON("/admin/api/wecom-sync/settings");
      if (!res.data || res.data.code !== 0) {
        throw new Error((res.data && res.data.message) || "加载自动同步设置失败");
      }
      const settings = res.data.data || {};
      fillAutoSettings(settings);
    } catch (err) {
      showWeComStatus("error", err.message || "加载自动同步设置失败");
    }
  }

  async function saveAutoSettings() {
    if (!wecomPanel) return;
    const deptID = wecomAutoDeptSelect && wecomAutoDeptSelect.value ? Number(wecomAutoDeptSelect.value) : 0;
    const payload = {
      enabled: !!(wecomAutoEnabled && wecomAutoEnabled.checked),
      mode: wecomAutoMode ? wecomAutoMode.value : "interval",
      interval_minutes: wecomAutoInterval && wecomAutoInterval.value ? Number(wecomAutoInterval.value) : 60,
      daily_time: wecomAutoDailyTime && wecomAutoDailyTime.value ? wecomAutoDailyTime.value : "02:00",
      department_id: deptID,
      include_children: !!(wecomAutoIncludeChildren && wecomAutoIncludeChildren.checked),
      default_role: wecomAutoDefaultRole ? wecomAutoDefaultRole.value : "",
      default_status: wecomAutoDefaultStatus ? wecomAutoDefaultStatus.value : "",
    };
    try {
      if (wecomAutoSave) wecomAutoSave.disabled = true;
      showWeComStatus("info", "正在保存自动同步设置...");
      const res = await fetchJSON("/admin/api/wecom-sync/settings", {
        method: "PUT",
        body: JSON.stringify(payload),
      });
      if (!res.data || res.data.code !== 0) {
        throw new Error((res.data && res.data.message) || "保存失败");
      }
      showWeComStatus("success", "设置已保存");
      if (wecomAutoStatus) wecomAutoStatus.textContent = "设置已保存";
      fillAutoSettings(res.data.data || payload);
    } catch (err) {
      showWeComStatus("error", err.message || "保存失败");
      if (wecomAutoStatus) wecomAutoStatus.textContent = err.message || "保存失败";
    } finally {
      if (wecomAutoSave) wecomAutoSave.disabled = false;
    }
  }

  // 事件绑定：自动同步
  if (wecomAutoMode) {
    wecomAutoMode.addEventListener("change", updateAutoModeVisibility);
  }
  if (wecomAutoSave) {
    wecomAutoSave.addEventListener("click", () => {
      saveAutoSettings();
    });
  }

  // 企业微信同步面板
  if (wecomPanel) {
    // 事件：获取成员并同步
    const loadAutoLogs = async (page = wecomState.autoLogPage || 1) => {
      if (!wecomPanel) return;
      const pageSize = wecomState.autoLogPageSize || 10;
      try {
        const res = await fetchJSON(`/admin/api/wecom-sync/logs?page=${page}&page_size=${pageSize}`);
        if (!res.data || res.data.code !== 0) {
          throw new Error((res.data && res.data.message) || "加载日志失败");
        }
        const payload = res.data || {};
        const pageData = payload.data;
        // SuccessPage 默认 data 为数组，兼容对象 {items/data/logs}
        const logs = Array.isArray(pageData)
          ? pageData
          : Array.isArray(pageData?.items)
          ? pageData.items
          : Array.isArray(pageData?.data)
          ? pageData.data
          : Array.isArray(pageData?.logs)
          ? pageData.logs
          : [];
        const total = payload.total ?? pageData?.total ?? logs.length ?? 0;
        const currentPage = payload.page ?? pageData?.page ?? page;
        const currentPageSize = payload.page_size ?? pageData?.page_size ?? pageSize;
        renderAutoLogs({
          logs,
          total,
          page: currentPage,
          pageSize: currentPageSize,
        });
      } catch (err) {
        showWeComStatus("error", err.message || "加载日志失败");
      }
    };

    const loadWeComMembers = async (deptId, includeChildren = false) => {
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
    };

    const fetchWeComMembers = async () => {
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
        const summary = `同步完成：新增 ${result.synced || 0}，更新 ${result.updated || 0}，恢复 ${result.restored || 0}，跳过 ${result.skipped || 0}`;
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
    };

    const triggerAutoSync = async () => {
      if (!wecomPanel) return;
      try {
        if (wecomAutoTrigger) wecomAutoTrigger.disabled = true;
        showWeComStatus("info", "正在执行自动同步...");
        const res = await fetchJSON("/admin/api/wecom-sync/trigger", { method: "POST" });
        if (!res.data || res.data.code !== 0) {
          throw new Error((res.data && res.data.message) || "执行失败");
        }
        showWeComStatus("success", "已触发同步");
        await loadAutoLogs();
        await loadAutoSettings();
      } catch (err) {
        showWeComStatus("error", err.message || "执行失败");
      } finally {
        if (wecomAutoTrigger) wecomAutoTrigger.disabled = false;
      }
    };

    if (wecomFetchBtn) {
      wecomFetchBtn.addEventListener("click", () => {
        fetchWeComMembers();
      });
    }
    if (wecomReloadBtn) {
      wecomReloadBtn.addEventListener("click", () => {
        loadWeComDepartments(true);
      });
    }
    // 自动同步事件
    if (wecomAutoMode) {
      wecomAutoMode.addEventListener("change", updateAutoModeVisibility);
    }
    if (wecomAutoSave) {
      wecomAutoSave.addEventListener("click", () => {
        saveAutoSettings();
      });
    }
    if (wecomAutoTrigger) {
      wecomAutoTrigger.addEventListener("click", () => {
        triggerAutoSync();
      });
    }

    loadWeComDepartments();
    loadAutoSettings();
    loadAutoLogs();

    if (wecomAutoLogPrev) {
      wecomAutoLogPrev.addEventListener("click", () => {
        const target = Math.max(1, wecomState.autoLogPage - 1);
        loadAutoLogs(target);
      });
    }
    if (wecomAutoLogNext) {
      wecomAutoLogNext.addEventListener("click", () => {
        const target = Math.min(wecomState.autoLogTotalPages, wecomState.autoLogPage + 1);
        loadAutoLogs(target);
      });
    }
    if (wecomAutoLogPageSizeSelect) {
      wecomAutoLogPageSizeSelect.addEventListener("change", () => {
        const nextSize = Number(wecomAutoLogPageSizeSelect.value) || 10;
        wecomState.autoLogPageSize = nextSize;
        loadAutoLogs(1);
      });
    }
    if (wecomAutoLogGotoBtn && wecomAutoLogGoto) {
      wecomAutoLogGotoBtn.addEventListener("click", () => {
        const value = Number(wecomAutoLogGoto.value);
        if (!Number.isInteger(value) || value < 1) return;
        const target = Math.min(Math.max(value, 1), wecomState.autoLogTotalPages || 1);
        loadAutoLogs(target);
      });
    }
  }
}


// 用户仪表盘


function initDashboardPage() {
  const trendCard = qs("#financeTrendCard");
  const deptCard = qs("#departmentCostCard");
  const recordsCard = qs("#assetChangeRecordsCard");
  if (!trendCard && !deptCard && !recordsCard) return;

  // ====== 原有财务趋势图 ======
  if (trendCard) {
    const statusEl = qs("#financeTrendStatus");
    const chartEl = qs("#financeTrendChart");
    const legendEl = qs("#financeTrendLegend");
    const axisEl = qs("#financeTrendAxis");
    const subtitleEl = qs("#financeTrendSubtitle");
    const fixedRangeBtn = qs("#financeTrendFixed");
    const rangeStart = qs("#financeTrendStart");
    const rangeEnd = qs("#financeTrendEnd");
    const rangeApply = qs("#financeTrendApply");

  const formatTrendDateInput = (date) => {
    if (!date) return "";
    const y = date.getFullYear();
    const m = String(date.getMonth() + 1).padStart(2, "0");
    const d = String(date.getDate()).padStart(2, "0");
    return `${y}-${m}-${d}`;
  };

  const resolveDefaultRange = () => {
    const today = new Date();
    const start = new Date(today);
    start.setFullYear(start.getFullYear() - 1);
    return {
      type: "fixed",
      months: 12,
      start: formatTrendDateInput(start),
      end: formatTrendDateInput(today),
    };
  };

  let currentRange = resolveDefaultRange();

  function setStatus(text, type = "info") {
    if (!statusEl) return;
    const color = type === "error" ? "text-red-500" : "text-gray-500";
    statusEl.className = `text-sm ${color} mb-2`;
    statusEl.textContent = text || "";
  }

  function renderLegend() {
    if (!legendEl) return;
    const tpl = document.getElementById("tpl-finance-legend-item")?.innerHTML;
    if (!tpl) return;

    const items = [
      { color: "#2563eb", label: "资产总值" },
      { color: "#f97316", label: "累计折旧" },
      { color: "#10b981", label: "剩余价值" },
    ];

    legendEl.innerHTML = items
      .map((item) =>
        renderTemplate(tpl, {
          color: item.color,
          label: item.label,
        }) || "",
      )
      .join("");

    legendEl.querySelectorAll('.legend-dot[data-color]').forEach((el) => {
      const color = el.getAttribute('data-color');
      if (color) el.style.background = color;
    });
  }

  function renderAxis(months) {
    if (!axisEl) return;
    if (!months || !months.length) {
      axisEl.innerHTML = "";
      return;
    }
    axisEl.style.gridTemplateColumns = `repeat(${months.length}, minmax(0, 1fr))`;
    const labels = months.map((m) => {
      const parts = m.split("-");
      if (parts.length === 2) {
        const y = parts[0].slice(-2);
        const mm = parts[1];
        return `${y}/${mm}`;
      }
      return m;
    });
    axisEl.innerHTML = "";
    const frag = document.createDocumentFragment();
    labels.forEach((label) => {
      const span = document.createElement("span");
      span.className = "text-center truncate";
      span.textContent = label;
      frag.appendChild(span);
    });
    axisEl.appendChild(frag);
  }

  const tooltipTpl = document.getElementById("tpl-finance-tooltip")?.innerHTML || "";
  const tooltipItemTpl = document.getElementById("tpl-finance-tooltip-item")?.innerHTML || "";
  const chartTpl = document.getElementById("tpl-finance-chart");

  // 兼容：历史上存在的附加面板加载逻辑已移除，保留空实现防止引用错误
  function loadExtraPanels() {}

  function renderChart(points) {
    if (!chartEl) return;
    if (!points || !points.length) {
      chartEl.textContent = "暂无数据";
      chartEl.classList.add("flex", "items-center", "justify-center", "text-gray-400");
      return;
    }
    chartEl.classList.remove("flex", "items-center", "justify-center");
    chartEl.classList.add("finance-trend-container");
    chartEl.style.position = "relative";

    const width = chartEl.clientWidth || chartEl.offsetWidth || 720;
    const height = chartEl.clientHeight || chartEl.offsetHeight || 280;
    const padding = { top: 16, right: 24, bottom: 28, left: 48 };
    const plotW = Math.max(1, width - padding.left - padding.right);
    const plotH = Math.max(1, height - padding.top - padding.bottom);

    const months = points.map((p) => p.month);
    renderAxis(months);

    const values = [];
    points.forEach((p) => {
      values.push(Number(p.total_value || p.totalValue || 0));
      values.push(Number(p.depreciation || 0));
      values.push(Number(p.remaining_value || p.remainingValue || 0));
    });
    const maxVal = Math.max(...values, 0);
    const yMax = maxVal > 0 ? maxVal * 1.1 : 1;

    const xStep = plotW / Math.max(points.length - 1, 1);
    const yScale = (v) => padding.top + plotH - (v / yMax) * plotH;
    const xScale = (idx) => padding.left + xStep * idx;

    const svgNS = "http://www.w3.org/2000/svg";
    const buildPolyline = (getter, color) => {
      const pts = points
        .map((p, idx) => `${xScale(idx)},${yScale(Number(getter(p)))}`)
        .join(" ");
      const polyline = document.createElementNS(svgNS, "polyline");
      polyline.setAttribute("fill", "none");
      polyline.setAttribute("stroke", color);
      polyline.setAttribute("stroke-width", "2.5");
      polyline.setAttribute("points", pts);
      return polyline;
    };

    const buildDots = (getter, color) =>
      points.map((p, idx) => {
        const circle = document.createElementNS(svgNS, "circle");
        circle.setAttribute("cx", xScale(idx));
        circle.setAttribute("cy", yScale(Number(getter(p))));
        circle.setAttribute("r", "3.5");
        circle.setAttribute("fill", color);
        circle.setAttribute("stroke", "#fff");
        circle.setAttribute("stroke-width", "1.5");
        circle.style.cursor = "pointer";
        circle.style.transition = "all 0.2s ease";
        
        // Add click interaction with visual feedback
        circle.addEventListener("click", (e) => {
          e.stopPropagation();
          
          // Remove previous selection
          svgEl.querySelectorAll("circle[data-selected]").forEach(c => {
            c.removeAttribute("data-selected");
            c.setAttribute("r", "3.5");
            c.style.filter = "";
          });
          
          // Add selection to clicked dot
          circle.setAttribute("data-selected", "true");
          circle.setAttribute("r", "6");
          circle.style.filter = "drop-shadow(0 0 8px " + color + ")";
          
          // Show detailed tooltip
          showHover(idx);
          
          // Add pulse animation
          circle.style.animation = "pulse 0.6s ease-in-out";
          setTimeout(() => {
            circle.style.animation = "";
          }, 600);
        });
        
        // Add hover enhancement
        circle.addEventListener("mouseenter", () => {
          if (!circle.hasAttribute("data-selected")) {
            circle.setAttribute("r", "5");
            circle.style.filter = "brightness(1.2)";
          }
        });
        
        circle.addEventListener("mouseleave", () => {
          if (!circle.hasAttribute("data-selected")) {
            circle.setAttribute("r", "3.5");
            circle.style.filter = "";
          }
        });
        
        return circle;
      });

    const chartFragment = document.createDocumentFragment();
    if (chartTpl && chartTpl.content) {
      chartFragment.appendChild(chartTpl.content.cloneNode(true));
    }
    chartEl.innerHTML = "";
    chartEl.appendChild(chartFragment);

    const svgWrap = chartEl.querySelector(".finance-trend-svg-wrap") || chartEl;
    const svgEl = document.createElementNS(svgNS, "svg");
    svgEl.setAttribute("width", width);
    svgEl.setAttribute("height", height);
    svgEl.setAttribute("viewBox", `0 0 ${width} ${height}`);
    svgEl.setAttribute("role", "img");
    svgEl.setAttribute("aria-label", "资产价值曲线");

    const rect = document.createElementNS(svgNS, "rect");
    rect.setAttribute("x", padding.left);
    rect.setAttribute("y", padding.top);
    rect.setAttribute("width", plotW);
    rect.setAttribute("height", plotH);
    rect.setAttribute("fill", "white");
    rect.setAttribute("stroke", "#e5e7eb");
    rect.setAttribute("rx", "8");
    svgEl.appendChild(rect);

    const yTicks = 4;
    const tickStep = yMax / yTicks;
    for (let i = 0; i <= yTicks; i++) {
      const val = tickStep * i;
      const y = padding.top + plotH - (val / yMax) * plotH;
      const g = document.createElementNS(svgNS, "g");
      const line = document.createElementNS(svgNS, "line");
      line.setAttribute("x1", padding.left);
      line.setAttribute("x2", padding.left + plotW);
      line.setAttribute("y1", y);
      line.setAttribute("y2", y);
      line.setAttribute("stroke", "#e5e7eb");
      line.setAttribute("stroke-dasharray", "4 4");
      const text = document.createElementNS(svgNS, "text");
      text.setAttribute("x", padding.left - 6);
      text.setAttribute("y", y + 4);
      text.setAttribute("font-size", "11");
      text.setAttribute("fill", "#6b7280");
      text.setAttribute("text-anchor", "end");
      text.textContent = val.toFixed(0);
      g.appendChild(line);
      g.appendChild(text);
      svgEl.appendChild(g);
    }

    svgEl.appendChild(buildPolyline((p) => p.depreciation ?? 0, "#f97316"));
    svgEl.appendChild(buildPolyline((p) => p.remaining_value ?? p.remainingValue ?? 0, "#10b981"));
    svgEl.appendChild(buildPolyline((p) => p.total_value ?? p.totalValue ?? 0, "#2563eb"));
    buildDots((p) => p.depreciation ?? 0, "#f97316").forEach((dot) => svgEl.appendChild(dot));
    buildDots((p) => p.remaining_value ?? p.remainingValue ?? 0, "#10b981").forEach((dot) => svgEl.appendChild(dot));
    buildDots((p) => p.total_value ?? p.totalValue ?? 0, "#2563eb").forEach((dot) => svgEl.appendChild(dot));
    svgWrap.appendChild(svgEl);

    const tooltip = chartEl.querySelector(".finance-trend-tooltip");
    const hoverLine = chartEl.querySelector(".finance-trend-hover-line");
    if (tooltip) {
      tooltip.style.position = "absolute";
      tooltip.style.zIndex = "10";
    }
    if (hoverLine) {
      hoverLine.style.position = "absolute";
      hoverLine.style.zIndex = "5";
    }
    const series = [
      { label: "资产总值", color: "#2563eb", getter: (p) => p.total_value ?? p.totalValue ?? 0 },
      { label: "累计折旧", color: "#f97316", getter: (p) => p.depreciation ?? 0 },
      { label: "剩余价值", color: "#10b981", getter: (p) => p.remaining_value ?? p.remainingValue ?? 0 },
    ];

    const clamp = (val, min, max) => Math.max(min, Math.min(max, val));
    const formatVal = (v) => Number(v || 0).toLocaleString("zh-CN", { maximumFractionDigits: 0 });

    function showHover(idx) {
      if (!tooltip || !hoverLine) return;
      const point = points[idx];
      if (!point) return;

      const x = xScale(idx);
      const tooltipHidden = tooltip.classList.contains("hidden");

      hoverLine.classList.remove("hidden");
      hoverLine.style.left = `${x}px`;
      hoverLine.style.top = `${padding.top}px`;
      hoverLine.style.height = `${plotH}px`;

      const itemsHtml = series
        .map((s) =>
          renderTemplate(tooltipItemTpl, {
            color: s.color,
            label: escapeHTML(s.label || ""),
            value: formatVal(s.getter(point)),
          }) || "",
        )
        .join("");

      if (tooltipTpl) {
        tooltip.innerHTML = renderTemplate(tooltipTpl, {
          month: escapeHTML(point.month || ""),
          items: itemsHtml,
        });
      }

      tooltip.querySelectorAll('.dot[data-color]').forEach((el) => {
        const color = el.getAttribute('data-color');
        if (color) el.style.background = color;
      });
      if (tooltipHidden) {
        tooltip.classList.remove("hidden");
      }
      tooltip.style.visibility = "hidden";
      const tooltipRect = tooltip.getBoundingClientRect();
      const tooltipWidth = tooltipRect.width || 220;
      const tooltipHeight = tooltipRect.height || 120;
      const prefLeft = x + 12;
      const maxLeft = width - tooltipWidth - 8;
      const left = clamp(prefLeft, padding.left + 4, maxLeft);
      const prefTop = padding.top + 12;
      const top = clamp(prefTop, padding.top + 4, height - tooltipHeight - 4);
      tooltip.style.left = `${left}px`;
      tooltip.style.top = `${top}px`;
      tooltip.style.visibility = "visible";
      tooltip.classList.remove("hidden");
    }

    function hideHover() {
      tooltip && tooltip.classList.add("hidden");
      hoverLine && hoverLine.classList.add("hidden");
    }

    chartEl.onmousemove = (evt) => {
      const rect = chartEl.getBoundingClientRect();
      const relativeX = evt.clientX - rect.left - padding.left;
      const idx = clamp(Math.round(relativeX / xStep), 0, points.length - 1);
      showHover(idx);
    };
    chartEl.onmouseleave = hideHover;
  }

  function formatDisplayDate(val) {
    if (!val) return "";
    if (val.includes("-")) {
      const [y, m, d] = val.split("-");
      if (y && m && d) return `${y}/${m}/${d}`;
    }
    return val;
  }

  function setRangeActive(range) {
    if (fixedRangeBtn) {
      const active = range.type === "fixed";
      fixedRangeBtn.classList.toggle("font-medium", active);
      fixedRangeBtn.classList.toggle("bg-white", active);
      fixedRangeBtn.classList.toggle("shadow-sm", active);
    }
    const effectiveRange = range.type === "fixed" ? resolveDefaultRange() : range;
    if (rangeStart && effectiveRange.start) {
      rangeStart.value = effectiveRange.start;
    }
    if (rangeEnd && effectiveRange.end) {
      rangeEnd.value = effectiveRange.end;
    }
    if (subtitleEl) {
      const startLabel = formatDisplayDate(effectiveRange.start);
      const endLabel = formatDisplayDate(effectiveRange.end);
      const startText = startLabel ? `开始 ${startLabel}` : "";
      const endText = endLabel ? `结束 ${endLabel}` : "";
      subtitleEl.textContent = `财务 · ${[startText, endText].filter(Boolean).join(" ")}`.trim();
    }
  }

  async function loadTrend(range = currentRange) {
    currentRange = range.type === "fixed" ? resolveDefaultRange() : range;
    setStatus("正在加载资产价值曲线...");
    chartEl && (chartEl.textContent = "正在加载...");
    renderLegend();
    setRangeActive(range);
    try {
      const params = new URLSearchParams();
      if (currentRange.type === "custom") {
        if (currentRange.start) params.set("start", currentRange.start);
        if (currentRange.end) params.set("end", currentRange.end);
      } else {
        params.set("start", currentRange.start);
        params.set("end", currentRange.end);
      }
      const query = params.toString();
      const { data } = await fetchJSON(`/api/dashboard/finance-trend${query ? `?${query}` : ""}`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载失败");
      }
      const points = data.data || data || [];
      setStatus("");
      renderChart(points);
    } catch (err) {
      setStatus(err.message || "加载失败", "error");
      if (chartEl) {
        chartEl.textContent = "加载失败";
        chartEl.classList.add("flex", "items-center", "justify-center", "text-red-400");
      }
    }
  }

    loadTrend(currentRange);
    loadExtraPanels();

  // 绑定区间切换
    if (fixedRangeBtn) {
      fixedRangeBtn.addEventListener("click", () => {
        loadTrend({ type: "fixed", months: 12, start: "", end: "" });
      });
    }
    if (rangeApply) {
      rangeApply.addEventListener("click", () => {
        const startVal = rangeStart ? rangeStart.value : "";
        const endVal = rangeEnd ? rangeEnd.value : "";
        loadTrend({ type: "custom", start: startVal, end: endVal });
      });
    }
  }

  // ====== 部门费用统计 ======
  const deptStart = qs("#departmentCostStart");
  const deptEnd = qs("#departmentCostEnd");
  const deptApply = qs("#departmentCostApply");
  const deptExport = qs("#departmentCostExport");
  const deptStatus = qs("#departmentCostStatus");
  const deptTotalAssets = qs("#departmentCostTotalAssets");
  const deptTotalCost = qs("#departmentCostTotalCost");
  const deptTotalDep = qs("#departmentCostTotalDep");
  const deptTotalRemain = qs("#departmentCostTotalRemain");
  const deptTable = qs("#departmentCostTable");
  const deptRowTpl = qs("#tpl-dept-cost-row")?.innerHTML || "";
  const deptEmptyTpl = qs("#tpl-dept-cost-empty")?.innerHTML || "";

  const formatCurrency = (value) =>
    Number(value || 0).toLocaleString("zh-CN", { minimumFractionDigits: 0, maximumFractionDigits: 0 });

  const formatDateInput = (date) => {
    if (!date) return "";
    const y = date.getFullYear();
    const m = String(date.getMonth() + 1).padStart(2, "0");
    const d = String(date.getDate()).padStart(2, "0");
    return `${y}-${m}-${d}`;
  };

  const setDeptStatus = (text, type = "info") => {
    if (!deptStatus) return;
    const color = type === "error" ? "text-red-500" : "text-gray-500";
    deptStatus.className = `text-sm ${color} mb-3`;
    deptStatus.textContent = text || "";
  };

  const renderDeptTable = (items) => {
    if (!deptTable) return;
    if (!items || !items.length) {
      deptTable.innerHTML = deptEmptyTpl || "";
      return;
    }
    if (!deptRowTpl) {
      deptTable.innerHTML = "";
      return;
    }
    deptTable.innerHTML = items
      .map((item) =>
        renderTemplate(deptRowTpl, {
          department: escapeHTML(item.department_name || "-"),
          count: Number(item.asset_count || 0),
          cost: formatCurrency(item.total_cost),
          depreciation: formatCurrency(item.depreciation),
          remaining: formatCurrency(item.remaining_value),
        }),
      )
      .join("");
  };

  const renderDeptSummary = (summary) => {
    if (deptTotalAssets) deptTotalAssets.textContent = formatCurrency(summary.total_assets || 0);
    if (deptTotalCost) deptTotalCost.textContent = formatCurrency(summary.total_cost || 0);
    if (deptTotalDep) deptTotalDep.textContent = formatCurrency(summary.total_depreciation || 0);
    if (deptTotalRemain) deptTotalRemain.textContent = formatCurrency(summary.total_remaining || 0);
  };

  async function loadDepartmentCosts() {
    if (!deptCard) return;
    const start = deptStart ? deptStart.value : "";
    const end = deptEnd ? deptEnd.value : "";
    setDeptStatus("正在计算部门费用...");
    renderDeptTable([]);
    try {
      const params = new URLSearchParams();
      if (start) params.set("start", start);
      if (end) params.set("end", end);
      const query = params.toString();
      const { data } = await fetchJSON(`/api/dashboard/department-costs${query ? `?${query}` : ""}`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载失败");
      }
      const summary = data.data || {};
      setDeptStatus("");
      if (deptStart && summary.start_date) {
        deptStart.value = summary.start_date;
      }
      if (deptEnd && summary.end_date) {
        deptEnd.value = summary.end_date;
      }
      renderDeptSummary(summary);
      renderDeptTable(summary.items || []);
    } catch (err) {
      setDeptStatus(err.message || "加载失败", "error");
      renderDeptTable([]);
    }
  }

  if (deptCard) {
    loadDepartmentCosts();
    if (deptApply) {
      deptApply.addEventListener("click", () => loadDepartmentCosts());
    }
    if (deptExport) {
      deptExport.addEventListener("click", () => {
        const params = new URLSearchParams();
        if (deptStart && deptStart.value) params.set("start", deptStart.value);
        if (deptEnd && deptEnd.value) params.set("end", deptEnd.value);
        const query = params.toString();
        const url = `/api/dashboard/department-costs/export${query ? `?${query}` : ""}`;
        window.location.href = url;
      });
    }
  }

  // ====== 资产变更记录表 ======
  const recordRangeStart = qs("#recordRangeStart");
  const recordRangeEnd = qs("#recordRangeEnd");
  const recordRangeApply = qs("#recordRangeApply");
  const recordsStatus = qs("#assetChangeRecordsStatus");
  const recordEmptyTpl = qs("#tpl-dashboard-record-empty")?.innerHTML || "";
  const allRecordRowTpl = qs("#tpl-all-record-row")?.innerHTML || "";
  const inoutRowTpl = qs("#tpl-inout-row")?.innerHTML || "";
  const receiveReturnRowTpl = qs("#tpl-receive-return-row")?.innerHTML || "";
  const scrapRowTpl = qs("#tpl-scrap-row")?.innerHTML || "";
  const maintenanceRowTpl = qs("#tpl-maintenance-row")?.innerHTML || "";

  const makeEmptyRow = (colspan) => {
    if (recordEmptyTpl) {
      return recordEmptyTpl.replace(/colspan="\d+"/i, `colspan="${colspan}"`);
    }
    return `<tr><td colspan="${colspan}" class="py-6 text-center text-sm text-gray-400">暂无数据</td></tr>`;
  };

  const setRecordsStatus = (text, type = "info") => {
    if (!recordsStatus) return;
    const color = type === "error" ? "text-red-500" : "text-gray-500";
    recordsStatus.className = `text-sm ${color} mb-4`;
    recordsStatus.textContent = text || "";
  };

  const setSummary = (el, total, limit, startDate, endDate, errText = "") => {
    if (!el) return;
    if (errText) {
      el.className = "text-xs text-red-500 mb-2";
      el.textContent = errText;
      return;
    }
    el.className = "text-xs text-gray-500 mb-2";
    const limitText = limit > 0 && total > limit ? `（当前展示前${limit}条）` : "";
    el.textContent = `时间范围：${startDate || "-"} ~ ${endDate || "-"}，共 ${Number(total || 0)} 条${limitText}`;
  };

  const renderRecordRows = (bodyEl, tpl, items, colCount, mapper) => {
    if (!bodyEl) return;
    if (!items || !items.length || !tpl) {
      bodyEl.innerHTML = makeEmptyRow(colCount);
      return;
    }
    bodyEl.innerHTML = items
      .map((item) => renderTemplate(tpl, mapper(item)) || "")
      .join("");
  };

  function renderRecordTablePage(cfg) {
    if (!cfg || !cfg.body) return;
    const items = cfg._allItems || [];
    const total = cfg._total || 0;
    const page = cfg.currentPage || 1;
    const pageSize = cfg.pageSize || 10;
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    const start = (page - 1) * pageSize;
    const displayItems = items.slice(start, start + pageSize);
    const startDate = cfg._startDate || "";
    const endDate = cfg._endDate || "";

    if (cfg.summary) {
      cfg.summary.className = "text-xs text-gray-500 mb-2";
      const pageText = total > pageSize ? ` · 第 ${page}/${totalPages} 页` : "";
      cfg.summary.textContent = `时间范围：${startDate || "-"} ~ ${endDate || "-"}，共 ${total} 条${pageText}`;
    }
    renderRecordRows(cfg.body, cfg.tpl, displayItems, cfg.colCount, cfg.mapper);
    renderRecordPagination(cfg, total);
  }

  function renderRecordPagination(cfg, total) {
    const tableWrap = cfg.body ? cfg.body.closest(".overflow-x-auto") : null;
    if (!tableWrap) return;

    let pagDiv = tableWrap.nextElementSibling;
    if (!pagDiv || !pagDiv.classList.contains("record-pagination")) {
      pagDiv = document.createElement("div");
      pagDiv.className = "record-pagination";
      tableWrap.parentNode.insertBefore(pagDiv, tableWrap.nextSibling);
    }

    const pageSize = cfg.pageSize || 10;
    const totalPages = Math.max(1, Math.ceil(total / pageSize));
    const page = cfg.currentPage || 1;

    if (total <= pageSize) {
      pagDiv.innerHTML = "";
      return;
    }

    pagDiv.innerHTML = `
      <div class="flex items-center justify-between mt-2 pt-2 border-t border-gray-100 text-xs text-gray-500">
        <span>共 ${total} 条，每页 ${pageSize} 条，第 ${page}/${totalPages} 页</span>
        <div class="flex items-center gap-1">
          <button class="px-2 py-1 rounded border border-gray-200 bg-white hover:bg-gray-50 disabled:opacity-40 disabled:cursor-not-allowed text-xs" data-page-action="prev" ${page <= 1 ? "disabled" : ""}>上一页</button>
          <button class="px-2 py-1 rounded border border-gray-200 bg-white hover:bg-gray-50 disabled:opacity-40 disabled:cursor-not-allowed text-xs" data-page-action="next" ${page >= totalPages ? "disabled" : ""}>下一页</button>
        </div>
      </div>
    `;

    pagDiv.querySelectorAll("[data-page-action]").forEach((btn) => {
      btn.addEventListener("click", () => {
        const action = btn.dataset.pageAction;
        if (action === "prev" && cfg.currentPage > 1) {
          cfg.currentPage--;
        } else if (action === "next" && cfg.currentPage < totalPages) {
          cfg.currentPage++;
        }
        renderRecordTablePage(cfg);
      });
    });
  }

  const RECORD_TYPE = {
    all: "all",
    inout: "inout",
    receiveReturn: "receive_return",
    scrap: "scrap",
    maintenance: "maintenance",
  };

  const hasRecordType = (item, recordType) => {
    if (!item || !recordType) return false;
    const types = Array.isArray(item.record_types) ? item.record_types : [];
    return types.some((t) => String(t || "").trim() === recordType);
  };

  const recordTables = [
    {
      typeKey: RECORD_TYPE.all,
      body: qs("#allRecordsTableBody"),
      summary: qs("#allRecordsTableSummary"),
      exportBtn: qs("#allRecordsExportBtn"),
      tpl: allRecordRowTpl,
      colCount: 11,
      pageSize: 10,
      mapper: (item) => ({
        occurredAt: escapeHTML(item.occurred_at || "-"),
        recordTypeText: escapeHTML(item.record_type_text || "-"),
        sourceTable: escapeHTML(item.source_table || "-"),
        sourceId: escapeHTML(item.source_id == null ? "-" : String(item.source_id)),
        assetNo: escapeHTML(item.asset_no || "-"),
        assetName: escapeHTML(item.asset_name || "-"),
        department: escapeHTML(item.department || "-"),
        responsible: escapeHTML(item.responsible || "-"),
        operator: escapeHTML(item.operator || "-"),
        action: escapeHTML(item.action || "-"),
        description: escapeHTML(item.description || "-"),
      }),
    },
    {
      typeKey: RECORD_TYPE.inout,
      body: qs("#inoutTableBody"),
      summary: qs("#inoutTableSummary"),
      exportBtn: qs("#inoutExportBtn"),
      tpl: inoutRowTpl,
      colCount: 9,
      pageSize: 10,
      mapper: (item) => ({
        createdAt: escapeHTML(item.occurred_at || "-"),
        direction: escapeHTML(item.direction || "-"),
        source: escapeHTML(item.source || "-"),
        assetNo: escapeHTML(item.asset_no || "-"),
        assetName: escapeHTML(item.asset_name || "-"),
        department: escapeHTML(item.department || "-"),
        responsible: escapeHTML(item.responsible || "-"),
        operator: escapeHTML(item.operator || "-"),
        description: escapeHTML(item.description || "-"),
      }),
    },
    {
      typeKey: RECORD_TYPE.receiveReturn,
      body: qs("#receiveReturnTableBody"),
      summary: qs("#receiveReturnTableSummary"),
      exportBtn: qs("#receiveReturnExportBtn"),
      tpl: receiveReturnRowTpl,
      colCount: 8,
      pageSize: 10,
      mapper: (item) => ({
        createdAt: escapeHTML(item.occurred_at || "-"),
        flowType: escapeHTML(item.flow_type || "-"),
        assetNo: escapeHTML(item.asset_no || "-"),
        assetName: escapeHTML(item.asset_name || "-"),
        fromUser: escapeHTML(item.from_user || "-"),
        toUser: escapeHTML(item.to_user || "-"),
        operator: escapeHTML(item.operator || "-"),
        description: escapeHTML(item.description || "-"),
      }),
    },
    {
      typeKey: RECORD_TYPE.scrap,
      body: qs("#scrapTableBody"),
      summary: qs("#scrapTableSummary"),
      exportBtn: qs("#scrapExportBtn"),
      tpl: scrapRowTpl,
      colCount: 9,
      pageSize: 10,
      mapper: (item) => ({
        createdAt: escapeHTML(item.occurred_at || "-"),
        assetNo: escapeHTML(item.asset_no || "-"),
        assetName: escapeHTML(item.asset_name || "-"),
        assetStatus: escapeHTML(item.asset_status || "-"),
        department: escapeHTML(item.department || "-"),
        responsible: escapeHTML(item.responsible || "-"),
        operator: escapeHTML(item.operator || "-"),
        reason: escapeHTML(item.reason || "-"),
        remark: escapeHTML(item.remark || "-"),
      }),
    },
    {
      typeKey: RECORD_TYPE.maintenance,
      body: qs("#maintenanceTableBody"),
      summary: qs("#maintenanceTableSummary"),
      exportBtn: qs("#maintenanceExportBtn"),
      tpl: maintenanceRowTpl,
      colCount: 10,
      pageSize: 10,
      mapper: (item) => ({
        createdAt: escapeHTML(item.occurred_at || "-"),
        handledAt: escapeHTML(item.handled_at || "-"),
        assetNo: escapeHTML(item.asset_no || "-"),
        assetName: escapeHTML(item.asset_name || "-"),
        applicant: escapeHTML(item.applicant || "-"),
        handler: escapeHTML(item.handler || "-"),
        requestCategory: escapeHTML(item.request_category || "-"),
        status: escapeHTML(item.status || "-"),
        faultDesc: escapeHTML(item.fault_description || "-"),
        result: escapeHTML(item.result || "-"),
      }),
    },
  ];

  const buildRecordQuery = (extra = {}) => {
    const params = new URLSearchParams();
    if (recordRangeStart && recordRangeStart.value) params.set("start", recordRangeStart.value);
    if (recordRangeEnd && recordRangeEnd.value) params.set("end", recordRangeEnd.value);
    Object.entries(extra).forEach(([k, v]) => {
      if (v !== undefined && v !== null && String(v) !== "") {
        params.set(k, String(v));
      }
    });
    return params.toString();
  };

  async function loadAllRecordTables() {
    if (!recordsCard) return;
    setRecordsStatus("正在加载资产变更记录...");
    try {
      const query = buildRecordQuery({ limit: 0 });
      const { data } = await fetchJSON(`/api/dashboard/records/all${query ? `?${query}` : ""}`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载失败");
      }
      const payload = data.data || {};
      const allItems = Array.isArray(payload.items) ? payload.items : [];
      const typeTotals = (payload.type_totals && typeof payload.type_totals === "object") ? payload.type_totals : {};

      recordTables.forEach((cfg) => {
        if (!cfg || !cfg.body) return;
        const scopedItems = cfg.typeKey === RECORD_TYPE.all
          ? allItems
          : allItems.filter((item) => hasRecordType(item, cfg.typeKey));
        cfg._allItems = scopedItems;
        cfg._total = Number(typeTotals[cfg.typeKey] != null ? typeTotals[cfg.typeKey] : scopedItems.length);
        cfg._startDate = payload.start_date;
        cfg._endDate = payload.end_date;
        cfg.currentPage = 1;
        renderRecordTablePage(cfg);
      });

      setRecordsStatus("");
    } catch (err) {
      setRecordsStatus(err.message || "加载失败", "error");
      recordTables.forEach((cfg) => {
        if (!cfg || !cfg.body) return;
        cfg._allItems = [];
        cfg._total = 0;
        cfg.currentPage = 1;
        setSummary(cfg.summary, 0, 0, "", "", err.message || "加载失败");
        cfg.body.innerHTML = makeEmptyRow(cfg.colCount);
        const tableWrap = cfg.body.closest(".overflow-x-auto");
        if (tableWrap) {
          const pagDiv = tableWrap.nextElementSibling;
          if (pagDiv && pagDiv.classList.contains("record-pagination")) pagDiv.innerHTML = "";
        }
      });
    }
  }

  if (recordsCard) {
    const today = new Date();
    const start = new Date(today);
    start.setDate(start.getDate() - 30);
    if (recordRangeStart && !recordRangeStart.value) {
      recordRangeStart.value = formatDateInput(start);
    }
    if (recordRangeEnd && !recordRangeEnd.value) {
      recordRangeEnd.value = formatDateInput(today);
    }

    loadAllRecordTables();

    if (recordRangeApply) {
      recordRangeApply.addEventListener("click", () => loadAllRecordTables());
    }

    recordTables.forEach((cfg) => {
      if (!cfg.exportBtn) return;
      cfg.exportBtn.addEventListener("click", () => {
        const extra = {};
        if (cfg.typeKey && cfg.typeKey !== RECORD_TYPE.all) {
          extra.record_type = cfg.typeKey;
        }
        const query = buildRecordQuery(extra);
        window.location.href = `/api/dashboard/records/all/export${query ? `?${query}` : ""}`;
      });
    });

    // 按月导出领用 / 归还记录（供财务对账）
    const rrExportMonth = qs("#rrExportMonth");
    const rrExportReceiveBtn = qs("#rrExportReceiveBtn");
    const rrExportReturnBtn = qs("#rrExportReturnBtn");
    if (rrExportMonth && !rrExportMonth.value) {
      const now = new Date();
      rrExportMonth.value = `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, "0")}`;
    }
    const bindMonthlyExport = (btn, type) => {
      if (!btn) return;
      btn.addEventListener("click", () => {
        const month = rrExportMonth && rrExportMonth.value ? rrExportMonth.value.trim() : "";
        if (!/^\d{4}-\d{2}$/.test(month)) {
          modalAlert("请先选择要导出的月份");
          return;
        }
        window.location.href = `/api/dashboard/records/receive-return/export?month=${encodeURIComponent(month)}&type=${encodeURIComponent(type)}`;
      });
    };
    bindMonthlyExport(rrExportReceiveBtn, "receive");
    bindMonthlyExport(rrExportReturnBtn, "return");
  }

  // ====== 供应商信息板块 ======
  const supplierList = qs("#supplierList");
  const supplierEmpty = qs("#supplierEmpty");
  const supplierSearch = qs("#supplierSearch");
  const supplierItemTemplate = qs("#supplierItemTemplate");
  const supplierRole = (document.body.dataset.role || "").trim();
  const isAdmin = supplierRole === "admin";

  function renderSupplierList(items) {
    if (!supplierList || !supplierEmpty) return;
    if (!items || !items.length) {
      supplierList.innerHTML = "";
      supplierEmpty.classList.remove("hidden");
      return;
    }
    supplierEmpty.classList.add("hidden");
    supplierList.innerHTML = "";

    const frag = document.createDocumentFragment();
    items.forEach((s) => {
      if (supplierItemTemplate && supplierItemTemplate.content) {
        const node = supplierItemTemplate.content.firstElementChild.cloneNode(true);
        node.dataset.supplierId = s.id;
        const nameEl = node.querySelector(".js-supplier-name");
        const addressEl = node.querySelector(".js-supplier-address");
        const contactEl = node.querySelector(".js-supplier-contact");
        const delBtn = node.querySelector(".js-supplier-delete");

        if (nameEl) nameEl.textContent = s.name || "";
        if (addressEl) addressEl.textContent = s.address || "";
        if (contactEl) contactEl.textContent = `${s.contact || ""} ${s.phone || ""}`.trim();

        if (delBtn) {
          if (isAdmin) {
            delBtn.dataset.delSupplier = s.id;
            delBtn.classList.remove("hidden");
          } else {
            delBtn.classList.add("hidden");
          }
        }

        frag.appendChild(node);
      } else {
        const row = document.createElement("div");
        row.className = "py-3 flex items-center justify-between gap-3";
        row.dataset.supplierId = s.id;

        const info = document.createElement("div");
        info.className = "min-w-0";

        const nameEl = document.createElement("p");
        nameEl.className = "font-medium text-gray-900 truncate";
        nameEl.textContent = s.name || "";

        const addressEl = document.createElement("p");
        addressEl.className = "text-xs text-gray-500 truncate";
        addressEl.textContent = s.address || "";

        const contactEl = document.createElement("p");
        contactEl.className = "text-xs text-gray-500 truncate";
        contactEl.textContent = `${s.contact || ""} ${s.phone || ""}`.trim();

        info.appendChild(nameEl);
        info.appendChild(addressEl);
        info.appendChild(contactEl);
        row.appendChild(info);

        if (isAdmin) {
          const delBtn = document.createElement("button");
          delBtn.className = "text-red-600 text-xs hover:underline";
          delBtn.dataset.delSupplier = s.id;
          delBtn.textContent = "删除";
          row.appendChild(delBtn);
        }

        frag.appendChild(row);
      }
    });

    supplierList.appendChild(frag);

    if (isAdmin) {
      supplierList.querySelectorAll("[data-del-supplier]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const id = btn.dataset.delSupplier;
          if (!id) return;
          const ok = await modalConfirm("确定删除该供应商？", { danger: true, confirmText: "删除" });
          if (!ok) return;
          btn.disabled = true;
          try {
            const { data } = await fetchJSON(`/api/suppliers/${id}`, { method: "DELETE" });
            if (data && data.code === 0) {
              loadSuppliers();
            }
          } catch (err) {
            // ignore
          } finally {
            btn.disabled = false;
          }
        });
      });
    }
  }

  async function loadSuppliers(keyword = "") {
    if (!supplierList) return;
    try {
      const query = keyword ? `?keyword=${encodeURIComponent(keyword)}` : "";
      const { data } = await fetchJSON(`/api/suppliers${query}`);
      if (!data || data.code !== 0) throw new Error();
      const list = data.data || [];
      renderSupplierList(list);
    } catch (err) {
      renderSupplierList([]);
    }
  }

  if (supplierList) {
    loadSuppliers();
    if (supplierSearch) {
      supplierSearch.addEventListener(
        "input",
        debounce((e) => {
          loadSuppliers(e.target.value || "");
        }, 300)
      );
    }
  }
}
