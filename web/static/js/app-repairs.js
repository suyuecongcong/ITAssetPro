// 维修工单页


function initRepairsPage() {
  const roles = getCurrentRoles();
  const role = getCurrentRole();
  const isEmployee = roles.includes("employee") || role === "employee";
  const myRequestsTableBody = qs("#myRequestsTableBody");
  const myRequestTpl = qs("#myRequestRowTemplate");
  const repairTableBody = qs("#repairTableBody");
  const repairRowTpl = qs("#repairRowTemplate")?.innerHTML || "";
  const repairActionPendingTpl = qs("#tpl-repair-action-pending")?.innerHTML || "";
  const repairActionAcceptedTpl = qs("#tpl-repair-action-accepted")?.innerHTML || "";
  const createRepairBtn = qs("#create-repair-btn");
  const createUpgradeBtn = qs("#create-upgrade-btn");
  const createReturnBtn = qs("#create-return-btn");
  const createTransferBtn = qs("#create-transfer-btn");
  // 使用唯一变量名避免与报废模块内部变量冲突
  const createScrapBtnMain = qs("#create-scrap-btn");

  // 员工视图：申请功能已迁移到资产管理页面

  // 非员工视图：若没有维修列表，也可能在资产列表页有申请按钮，允许继续绑定按钮事件
  const hasRequestButtons =
    createRepairBtn || createUpgradeBtn || createReturnBtn || createTransferBtn || createScrapBtnMain;
  if (!isEmployee && !repairTableBody && !hasRequestButtons) return;

  const CATEGORY_NAME = { repair: "维修", upgrade: "扩容" };
  const CATEGORY_CLASS = { repair: "bg-blue-100 text-blue-800", upgrade: "bg-emerald-100 text-emerald-800" };

  // 创建申请弹窗元素
  const repairModal = qs("#repairModal");
  const repairModalTitle = qs("#repairModalTitle");
  const repairModalClose = qs("#repairModalClose");
  const repairModalCancel = qs("#repairModalCancel");
  const repairModalSubmit = qs("#repairModalSubmit");
  const repairAssetSelect = qs("#repairAssetSelect");
  const repairDescription = qs("#repairDescription");
  const repairModalError = qs("#repairModalError");
  const repairCategory = qs("#repairCategory");
  const repairDeptSelectWrap = qs("#repairDeptSelectWrap");
  const repairDeptSelect = qs("#repairDeptSelect");
  const returnDeptSelectWrap = qs("#returnDeptSelectWrap");
  const returnDeptSelect = qs("#returnDeptSelect");

  // 加载用户所属部门列表，多部门时显示选择器
  let userDepartments = [];
  async function loadUserDepartments() {
    try {
      const { data } = await fetchJSON("/api/user/departments");
      userDepartments = (data && data.data) || [];
    } catch { userDepartments = []; }
    if (userDepartments.length > 1) {
      const opts = userDepartments.map(d => `<option value="${d.id}">${d.name}</option>`).join("");
      if (repairDeptSelect) repairDeptSelect.innerHTML = opts;
      if (returnDeptSelect) returnDeptSelect.innerHTML = opts;
      if (repairDeptSelectWrap) repairDeptSelectWrap.classList.remove("hidden");
      if (returnDeptSelectWrap) returnDeptSelectWrap.classList.remove("hidden");
    }
  }
  loadUserDepartments();

  // 处理申请弹窗元素
  const handleModal = qs("#handleModal");
  const handleModalClose = qs("#handleModalClose");
  const handleModalCancel = qs("#handleModalCancel");
  const handleModalSubmit = qs("#handleModalSubmit");
  const handleResult = qs("#handleResult");
  const handleRepairId = qs("#handleRepairId");
  const handleModalError = qs("#handleModalError");
  const updateCPU = qs("#updateCPU");
  const updateMemory = qs("#updateMemory");
  const updateStorage = qs("#updateStorage");
  const updateGPU = qs("#updateGPU");
  const updateOther = qs("#updateOther");
  const returnCard = qs("#repairsReturnCard");
  const returnList = qs("#repairsReturnList");
  const returnEmpty = qs("#repairsReturnEmpty");
  const returnItemTpl = qs("#tpl-repairs-return-item")?.innerHTML || "";
  const scrapCard = qs("#repairsScrapCard");
  const scrapList = qs("#repairsScrapList");
  const scrapEmpty = qs("#repairsScrapEmpty");
  const scrapItemTpl = qs("#tpl-repairs-scrap-item")?.innerHTML || "";
  // 管理端需要在主表中展示“待处理归还”，只要不是普通员工就加载
  const shouldLoadReturns = role !== "employee";

  function showRepairModal(category) {
    if (!repairModal) return;
    if (repairCategory) repairCategory.value = category;
    if (repairModalTitle) repairModalTitle.textContent = category === "upgrade" ? "申请扩容" : "申请维修";
    if (repairModalSubmit) {
      repairModalSubmit.classList.add("btn");
      repairModalSubmit.classList.remove("btn-primary");
      repairModalSubmit.classList.remove("btn-success");
      if (category === "upgrade") {
        repairModalSubmit.classList.add("btn-success");
      } else {
        repairModalSubmit.classList.add("btn-primary");
      }
    }
    if (repairDescription) repairDescription.value = "";
    if (repairModalError) repairModalError.classList.add("hidden");
    repairModal.classList.remove("hidden");
    repairModal.classList.add("flex");
    loadMyAssets();
  }

  function closeRepairModal() {
    if (!repairModal) return;
    repairModal.classList.add("hidden");
    repairModal.classList.remove("flex");
  }

  function showHandleModal(repairId) {
    if (!handleModal) return;
    if (handleRepairId) handleRepairId.value = repairId;
    if (handleResult) handleResult.value = "";
    if (updateCPU) updateCPU.value = "";
    if (updateMemory) updateMemory.value = "";
    if (updateStorage) updateStorage.value = "";
    if (updateGPU) updateGPU.value = "";
    if (updateOther) updateOther.value = "";
    if (handleModalError) handleModalError.classList.add("hidden");
    handleModal.classList.remove("hidden");
    handleModal.classList.add("flex");
  }

  function closeHandleModal() {
    if (!handleModal) return;
    handleModal.classList.add("hidden");
    handleModal.classList.remove("flex");
  }

  async function loadMyAssets() {
    try {
      const { data } = await fetchJSON("/api/repairs/my-assets");
      const assets = (data && data.data) || data || [];
      if (repairAssetSelect) {
        if (!assets.length) {
          repairAssetSelect.innerHTML = '<option value="">暂无可申请的资产</option>';
        } else {
          repairAssetSelect.innerHTML = '<option value="">请选择资产</option>' +
            assets.map(a => `<option value="${escapeHTML(a.id_str || a.id)}">${escapeHTML(a.asset_no)} - ${escapeHTML(a.name)}</option>`).join("");
        }
      }
    } catch (e) {
      if (repairAssetSelect) repairAssetSelect.innerHTML = '<option value="">加载失败</option>';
    }
  }

  async function submitRepairRequest() {
    const assetId = repairAssetSelect ? repairAssetSelect.value : "";
    const description = repairDescription ? repairDescription.value.trim() : "";
    const category = repairCategory ? repairCategory.value : "repair";

    if (!assetId) {
      if (repairModalError) {
        repairModalError.textContent = "请选择资产";
        repairModalError.classList.remove("hidden");
      }
      return;
    }
    if (!description) {
      if (repairModalError) {
        repairModalError.textContent = "请填写问题描述";
        repairModalError.classList.remove("hidden");
      }
      return;
    }

    try {
      const { data } = await fetchJSON("/api/repairs", {
        method: "POST",
        body: JSON.stringify({
          asset_id: assetId,
          fault_description: description,
          request_category: category,
          department_id: (repairDeptSelect && repairDeptSelect.value) ? parseInt(repairDeptSelect.value) : undefined,
        }),
      });
      if (data && data.code === 0) {
        closeRepairModal();
        if (!isEmployee) {
          loadRepairs();
        }
        modalAlert(data.message || "申请已提交").catch(() => {});
      } else {
        if (repairModalError) {
          repairModalError.textContent = (data && data.message) || "提交失败";
          repairModalError.classList.remove("hidden");
        }
      }
    } catch (e) {
      if (repairModalError) {
        repairModalError.textContent = "请求失败";
        repairModalError.classList.remove("hidden");
      }
    }
  }

  async function submitHandleComplete() {
    const repairId = handleRepairId ? handleRepairId.value : "";
    if (!repairId) return;

    try {
      const { data } = await fetchJSON(`/api/repairs/${repairId}/handle`, {
        method: "POST",
        body: JSON.stringify({
          action: "complete",
          handle_result: handleResult ? handleResult.value.trim() : "",
          update_cpu: updateCPU ? updateCPU.value.trim() : "",
          update_memory: updateMemory ? updateMemory.value.trim() : "",
          update_storage: updateStorage ? updateStorage.value.trim() : "",
          update_gpu: updateGPU ? updateGPU.value.trim() : "",
          update_other: updateOther ? updateOther.value.trim() : "",
        }),
      });
      if (data && data.code === 0) {
        closeHandleModal();
        loadRepairs();
        modalAlert("处理完成，资产信息已更新").catch(() => {});
      } else {
        if (handleModalError) {
          handleModalError.textContent = (data && data.message) || "处理失败";
          handleModalError.classList.remove("hidden");
        }
      }
    } catch (e) {
      if (handleModalError) {
        handleModalError.textContent = "请求失败";
        handleModalError.classList.remove("hidden");
      }
    }
  }

  // 绑定事件
  if (createRepairBtn) createRepairBtn.addEventListener("click", () => showRepairModal("repair"));
  if (createUpgradeBtn) createUpgradeBtn.addEventListener("click", () => showRepairModal("upgrade"));
  if (repairModalClose) repairModalClose.addEventListener("click", closeRepairModal);
  if (repairModalCancel) repairModalCancel.addEventListener("click", closeRepairModal);
  if (repairModalSubmit) repairModalSubmit.addEventListener("click", submitRepairRequest);
  if (repairModal) repairModal.addEventListener("click", (e) => { if (e.target === repairModal) closeRepairModal(); });

  if (handleModalClose) handleModalClose.addEventListener("click", closeHandleModal);
  if (handleModalCancel) handleModalCancel.addEventListener("click", closeHandleModal);
  if (handleModalSubmit) handleModalSubmit.addEventListener("click", submitHandleComplete);
  if (handleModal) handleModal.addEventListener("click", (e) => { if (e.target === handleModal) closeHandleModal(); });

  // 归还申请弹窗
  const returnRequestModal = qs("#returnRequestModal");
  const returnRequestModalClose = qs("#returnRequestModalClose");
  const returnRequestModalCancel = qs("#returnRequestModalCancel");
  const returnRequestModalSubmit = qs("#returnRequestModalSubmit");
  const returnAssetSelect = qs("#returnAssetSelect");
  const returnAssetOptionTemplate = qs("#returnAssetOptionTemplate");
  const returnReason = qs("#returnReason");
  const returnRequestModalError = qs("#returnRequestModalError");

  // 转移申请弹窗
  const transferRequestModal = qs("#transferRequestModal");
  const transferRequestModalClose = qs("#transferRequestModalClose");
  const transferRequestModalCancel = qs("#transferRequestModalCancel");
  const transferRequestModalSubmit = qs("#transferRequestModalSubmit");
  const transferAssetSelect = qs("#transferAssetSelect");
  const transferUserSearchInput = qs("#transferUserSearchInput");
  const transferUserSelect = qs("#transferUserSelect");
  const transferDeptDisplay = qs("#transferDeptDisplay");
  const transferTargetDept = qs("#transferTargetDept");
  const transferTargetLocation = qs("#transferTargetLocationInput");
  const transferRemark = qs("#transferRemark");
  const transferRequestModalError = qs("#transferRequestModalError");
  const transferScopeHint = qs("#transferScopeHint");

  const transferState = {
    users: [],
    departments: [],
    locations: [],
    filteredUsers: [],
    userSearchKeyword: "",
    scope: "",
  };

  async function ensureTransferAssignableOptions() {
    const { data } = await fetchJSON("/api/assets/assignable/users");
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "加载用户列表失败");
    }
    const payload = data.data || {};
    transferState.users = Array.isArray(data?.users)
      ? data.users
      : Array.isArray(payload.users)
      ? payload.users
      : Array.isArray(payload)
      ? payload
      : [];
    transferState.scope = ((data && data.scope) || payload.scope || "").toString().toLowerCase();
    transferState.filteredUsers = transferState.users.slice();
    if (!transferState.departments.length) {
      const { data } = await fetchJSON("/api/assets/assignable/departments");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载部门列表失败");
      }
      transferState.departments = data.data || [];
    }
    if (!transferState.locations.length) {
      const { data } = await fetchJSON("/api/storage-locations");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载存放位置失败");
      }
      transferState.locations = (Array.isArray(data.data) ? data.data : [])
        .map((item) => String(item.name || item.Name || "").trim())
        .filter(Boolean);
    }
  }

  function renderTransferLocationOptions(currentValue = "") {
    if (!transferTargetLocation) return;
    const current = String(currentValue || "").trim();
    const options = ["<option value=''>请选择目标位置</option>"];
    const seen = new Set();
    transferState.locations.forEach((name) => {
      const value = String(name || "").trim();
      if (!value || seen.has(value)) return;
      seen.add(value);
      options.push(`<option value="${escapeHTML(value)}">${escapeHTML(value)}</option>`);
    });
    if (current && !seen.has(current)) {
      options.push(`<option value="${escapeHTML(current)}">${escapeHTML(current)}</option>`);
    }
    transferTargetLocation.innerHTML = options.join("");
    transferTargetLocation.value = current;
  }

  function applyTransferUserFilter(keyword = "") {
    const normalized = keyword.trim().toLowerCase();
    transferState.userSearchKeyword = normalized;
    if (!normalized) {
      transferState.filteredUsers = transferState.users.slice();
      return;
    }
    transferState.filteredUsers = transferState.users.filter((user) => {
      const name = (user.real_name || "").toLowerCase();
      const altName = (user.name || "").toLowerCase();
      const username = (user.username || "").toLowerCase();
      return name.includes(normalized) || altName.includes(normalized) || username.includes(normalized);
    });
  }

  function renderTransferUserOptions() {
    if (!transferUserSelect) return;
    const hasKeyword = Boolean(transferState.userSearchKeyword);
    const list = hasKeyword ? transferState.filteredUsers : transferState.users;
    if (!list || !list.length) {
      const emptyTpl = document.getElementById("tpl-transfer-user-empty")?.innerHTML;
      transferUserSelect.innerHTML = emptyTpl || `<option value="">${hasKeyword ? "未找到匹配的用户" : "暂无可选择的用户"}</option>`;
      return;
    }
    const placeholderTpl = document.getElementById("tpl-transfer-user-placeholder")?.innerHTML;
    const options = [placeholderTpl || "<option value=''>请选择</option>"];
    list.forEach((item) => {
      const name = item.real_name || item.username || `用户${item.id}`;
      const username = item.username || "";
      const dept = transferState.departments.find((d) => String(d.id) === String(item.department_id));
      const deptName = dept ? ` - ${dept.name}` : "";
      const label = username && username !== name ? `${name} (${username})${deptName}` : `${name}${deptName}`;
      options.push(`<option value="${item.id}">${escapeHTML(label)}</option>`);
    });
    transferUserSelect.innerHTML = options.join("");
  }

  function updateTransferDeptFromUser() {
    if (!transferUserSelect || !transferTargetDept) return;
    const userId = transferUserSelect.value;
    if (!userId) {
      transferTargetDept.value = "";
      if (transferDeptDisplay) transferDeptDisplay.textContent = "-";
      return;
    }
    const user = transferState.users.find((u) => String(u.id) === String(userId));
    if (user && user.department_id) {
      transferTargetDept.value = String(user.department_id);
      const dept = transferState.departments.find((d) => String(d.id) === String(user.department_id));
      if (transferDeptDisplay) transferDeptDisplay.textContent = (dept && dept.name) || "-";
    } else {
      transferTargetDept.value = "";
      if (transferDeptDisplay) transferDeptDisplay.textContent = "-";
    }
  }

  async function loadTransferAssignable() {
    try {
      await ensureTransferAssignableOptions();
      renderTransferUserOptions();
      renderTransferLocationOptions(transferTargetLocation ? transferTargetLocation.value : "");
      updateTransferDeptFromUser();
      if (transferScopeHint) {
        if (transferState.scope === "department") {
          transferScopeHint.textContent = "当前仅可选择本二级部门及其子部门成员";
          transferScopeHint.classList.remove("hidden");
        } else {
          transferScopeHint.classList.add("hidden");
          transferScopeHint.textContent = "";
        }
      }
    } catch (err) {
      if (transferRequestModalError) {
        transferRequestModalError.textContent = err.message || "加载可转移人员失败";
        transferRequestModalError.classList.remove("hidden");
      }
    }
  }

  async function loadTransferAssets() {
    try {
      const { data } = await fetchJSON("/api/repairs/my-assets");
      const assets = (data && data.data) || data || [];
      if (transferAssetSelect) {
        if (!assets.length) {
          const emptyTpl = document.getElementById("tpl-transfer-asset-empty")?.innerHTML;
          transferAssetSelect.innerHTML = emptyTpl || '<option value="">暂无可转移的资产</option>';
        } else {
          const placeholderTpl = document.getElementById("tpl-transfer-asset-placeholder")?.innerHTML;
          transferAssetSelect.innerHTML = (placeholderTpl || '<option value="">请选择资产</option>') +
            assets.map(a => `<option value="${escapeHTML(a.id_str || a.id)}" data-asset-no="${escapeHTML(a.asset_no)}" data-name="${escapeHTML(a.name)}">${escapeHTML(a.asset_no)} - ${escapeHTML(a.name)}</option>`).join("");
        }
      }
    } catch (e) {
      if (transferAssetSelect) {
        const errorTpl = document.getElementById("tpl-transfer-asset-error")?.innerHTML;
        transferAssetSelect.innerHTML = errorTpl || '<option value="">加载失败</option>';
      }
    }
  }

  function showTransferModal() {
    if (!transferRequestModal) return;
    transferState.userSearchKeyword = "";
    transferState.filteredUsers = transferState.users.slice();
    if (transferUserSearchInput) transferUserSearchInput.value = "";
    if (transferUserSelect) transferUserSelect.value = "";
    if (transferDeptDisplay) transferDeptDisplay.textContent = "-";
    if (transferTargetDept) transferTargetDept.value = "";
    if (transferTargetLocation) transferTargetLocation.value = "";
    if (transferRemark) transferRemark.value = "";
    if (transferRequestModalError) transferRequestModalError.classList.add("hidden");
    transferRequestModal.classList.remove("hidden");
    transferRequestModal.classList.add("flex");
    loadTransferAssets();
    loadTransferAssignable();
  }

  function closeTransferModal() {
    if (!transferRequestModal) return;
    transferRequestModal.classList.add("hidden");
    transferRequestModal.classList.remove("flex");
  }

  async function submitTransferRequest() {
    const assetId = transferAssetSelect ? transferAssetSelect.value : "";
    const targetUser = transferUserSelect ? transferUserSelect.value.trim() : "";
    const targetDept = transferTargetDept ? transferTargetDept.value.trim() : "";
    const targetLocation = transferTargetLocation ? transferTargetLocation.value.trim() : "";
    const remark = transferRemark ? transferRemark.value.trim() : "";

    if (!assetId) {
      if (transferRequestModalError) {
        transferRequestModalError.textContent = "请选择资产";
        transferRequestModalError.classList.remove("hidden");
      }
      return;
    }
    if (!targetUser) {
      if (transferRequestModalError) {
        transferRequestModalError.textContent = "请选择目标责任人";
        transferRequestModalError.classList.remove("hidden");
      }
      return;
    }

    try {
      const payload = {
        target_user_id: targetUser,
        target_department_id: targetDept || undefined,
        target_location: targetLocation,
        remark,
      };
      const { data } = await fetchJSON(`/api/assets/${assetId}/transfer`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      modalAlert("转移申请已提交，等待目标责任人确认").catch(() => {});
      closeTransferModal();
    } catch (e) {
      if (transferRequestModalError) {
        transferRequestModalError.textContent = e.message || "提交失败";
        transferRequestModalError.classList.remove("hidden");
      }
    }
  }

  function showReturnModal() {
    if (!returnRequestModal) return;
    if (returnReason) returnReason.value = "";
    if (returnRequestModalError) returnRequestModalError.classList.add("hidden");
    returnRequestModal.classList.remove("hidden");
    returnRequestModal.classList.add("flex");
    loadMyAssetsForReturn();
  }

  function closeReturnModal() {
    if (!returnRequestModal) return;
    returnRequestModal.classList.add("hidden");
    returnRequestModal.classList.remove("flex");
  }

  function buildReturnOption({ value, text, attrs = {} }) {
    const base = (returnAssetOptionTemplate && returnAssetOptionTemplate.content && returnAssetOptionTemplate.content.firstElementChild)
      ? returnAssetOptionTemplate.content.firstElementChild.cloneNode(true)
      : document.createElement("option");
    base.value = value;
    base.textContent = text;
    Object.entries(attrs).forEach(([key, val]) => {
      if (val !== undefined && val !== null) base.setAttribute(key, val);
    });
    return base;
  }

  function renderReturnAssetOptions(assets) {
    if (!returnAssetSelect) return;
    returnAssetSelect.innerHTML = "";

    if (!assets.length) {
      returnAssetSelect.appendChild(buildReturnOption({ value: "", text: "暂无可归还的资产" }));
      return;
    }

    returnAssetSelect.appendChild(buildReturnOption({ value: "", text: "请选择资产" }));
    assets.forEach((a) => {
      returnAssetSelect.appendChild(buildReturnOption({
        value: a.id_str || a.id,
        text: `${a.asset_no} - ${a.name}`,
        attrs: {
          "data-asset-no": a.asset_no || "",
          "data-name": a.name || "",
          "data-location": a.location || "",
        },
      }));
    });
  }

  async function loadMyAssetsForReturn() {
    try {
      const { data } = await fetchJSON("/api/repairs/my-assets?status=in_use");
      const assets = (data && data.data) || data || [];
      renderReturnAssetOptions(assets);
    } catch (e) {
      if (returnAssetSelect) {
        returnAssetSelect.innerHTML = "";
        returnAssetSelect.appendChild(buildReturnOption({ value: "", text: "加载失败" }));
      }
    }
  }

  async function submitReturnRequest() {
    const assetId = returnAssetSelect ? returnAssetSelect.value : "";
    const reason = returnReason ? returnReason.value.trim() : "";

    if (!assetId) {
      if (returnRequestModalError) {
        returnRequestModalError.textContent = "请选择资产";
        returnRequestModalError.classList.remove("hidden");
      }
      return;
    }

    try {
      const { data } = await fetchJSON(`/api/assets/${assetId}/request-return`, {
        method: "POST",
        body: JSON.stringify({
          remark: reason,
          department_id: (returnDeptSelect && returnDeptSelect.value) ? parseInt(returnDeptSelect.value) : undefined,
        }),
      });
      if (data && data.code === 0) {
        closeReturnModal();
        modalAlert("归还申请已提交").catch(() => {});
      } else {
        if (returnRequestModalError) {
          returnRequestModalError.textContent = (data && data.message) || "提交失败";
          returnRequestModalError.classList.remove("hidden");
        }
      }
    } catch (e) {
      if (returnRequestModalError) {
        returnRequestModalError.textContent = "请求失败";
        returnRequestModalError.classList.remove("hidden");
      }
    }
  }

  if (createTransferBtn) createTransferBtn.addEventListener("click", showTransferModal);
  if (transferRequestModalClose) transferRequestModalClose.addEventListener("click", closeTransferModal);
  if (transferRequestModalCancel) transferRequestModalCancel.addEventListener("click", closeTransferModal);
  if (transferRequestModalSubmit) transferRequestModalSubmit.addEventListener("click", submitTransferRequest);
  if (transferUserSearchInput) {
    transferUserSearchInput.addEventListener("input", (e) => {
      const keyword = e && e.target ? e.target.value : "";
      const previousUserId = transferUserSelect ? transferUserSelect.value : "";
      applyTransferUserFilter(keyword);
      renderTransferUserOptions();
      if (transferUserSelect) {
        if (previousUserId && transferState.filteredUsers.some((u) => String(u.id) === String(previousUserId))) {
          transferUserSelect.value = previousUserId;
        }
        updateTransferDeptFromUser();
      }
    });
  }
  if (transferUserSelect) transferUserSelect.addEventListener("change", updateTransferDeptFromUser);
  if (transferRequestModal) transferRequestModal.addEventListener("click", (e) => { if (e.target === transferRequestModal) closeTransferModal(); });

  if (createReturnBtn) createReturnBtn.addEventListener("click", showReturnModal);
  if (returnRequestModalClose) returnRequestModalClose.addEventListener("click", closeReturnModal);
  if (returnRequestModalCancel) returnRequestModalCancel.addEventListener("click", closeReturnModal);
  if (returnRequestModalSubmit) returnRequestModalSubmit.addEventListener("click", submitReturnRequest);
  if (returnRequestModal) returnRequestModal.addEventListener("click", (e) => { if (e.target === returnRequestModal) closeReturnModal(); });

  // 报废申请弹窗
  const scrapRequestModal = qs("#scrapRequestModal");
  const scrapRequestModalClose = qs("#scrapRequestModalClose");
  const scrapRequestModalCancel = qs("#scrapRequestModalCancel");
  const scrapRequestModalSubmit = qs("#scrapRequestModalSubmit");
  const scrapAssetSelect = qs("#scrapAssetSelect");
  const scrapReason = qs("#scrapReason");
  const scrapDisposalType = qs("#scrapDisposalType");
  const scrapRequestModalError = qs("#scrapRequestModalError");

  function showScrapModal() {
    if (!scrapRequestModal) return;
    if (scrapReason) scrapReason.value = "";
    if (scrapDisposalType) scrapDisposalType.value = "";
    if (scrapRequestModalError) scrapRequestModalError.classList.add("hidden");
    scrapRequestModal.classList.remove("hidden");
    scrapRequestModal.classList.add("flex");
    loadMyAssetsForScrap();
  }

  function closeScrapModal() {
    if (!scrapRequestModal) return;
    scrapRequestModal.classList.add("hidden");
    scrapRequestModal.classList.remove("flex");
  }

  async function loadMyAssetsForScrap() {
    try {
      const { data } = await fetchJSON("/api/repairs/my-assets");
      const assets = (data && data.data) || data || [];
      // 过滤掉已报废的资产
      const filtered = assets.filter(a => a.status !== "scrapped");
      if (scrapAssetSelect) {
        if (!filtered.length) {
          scrapAssetSelect.innerHTML = '<option value="">暂无可报废的资产</option>';
        } else {
          scrapAssetSelect.innerHTML = '<option value="">请选择资产</option>' +
            filtered.map(a => `<option value="${escapeHTML(a.asset_no)}">${escapeHTML(a.asset_no)} - ${escapeHTML(a.name)}</option>`).join("");
        }
      }
    } catch (e) {
      if (scrapAssetSelect) scrapAssetSelect.innerHTML = '<option value="">加载失败</option>';
    }
  }

  async function submitScrapRequest() {
    const assetNo = scrapAssetSelect ? scrapAssetSelect.value : "";
    const reason = scrapReason ? scrapReason.value.trim() : "";
    const disposalType = scrapDisposalType ? scrapDisposalType.value.trim() : "";

    if (!assetNo) {
      if (scrapRequestModalError) {
        scrapRequestModalError.textContent = "请选择资产";
        scrapRequestModalError.classList.remove("hidden");
      }
      return;
    }
    if (!reason) {
      if (scrapRequestModalError) {
        scrapRequestModalError.textContent = "请填写处置原因";
        scrapRequestModalError.classList.remove("hidden");
      }
      return;
    }

    try {
      const { data } = await fetchJSON(`/api/assets/${encodeURIComponent(assetNo)}/scrap`, {
        method: "POST",
        body: JSON.stringify({ scrap_reason: reason, disposal_type: disposalType }),
      });
      if (data && data.code === 0) {
        closeScrapModal();
        modalAlert("处置申请已提交，等待审批").catch(() => {});
      } else {
        if (scrapRequestModalError) {
          scrapRequestModalError.textContent = (data && data.message) || "提交失败";
          scrapRequestModalError.classList.remove("hidden");
        }
      }
    } catch (e) {
      if (scrapRequestModalError) {
        scrapRequestModalError.textContent = "请求失败";
        scrapRequestModalError.classList.remove("hidden");
      }
    }
  }

  if (createScrapBtnMain) createScrapBtnMain.addEventListener("click", showScrapModal);
  if (scrapRequestModalClose) scrapRequestModalClose.addEventListener("click", closeScrapModal);
  if (scrapRequestModalCancel) scrapRequestModalCancel.addEventListener("click", closeScrapModal);
  if (scrapRequestModalSubmit) scrapRequestModalSubmit.addEventListener("click", submitScrapRequest);
  if (scrapRequestModal) scrapRequestModal.addEventListener("click", (e) => { if (e.target === scrapRequestModal) closeScrapModal(); });

  async function loadRepairs() {
    const [{ data: repairResp }, returnResp] = await Promise.all([
      fetchJSON("/api/repairs"),
      shouldLoadReturns ? fetchJSON("/api/assets/pending-returns?page=1&page_size=200") : Promise.resolve({ data: { data: [] } }),
    ]);
    const repairs = (repairResp && repairResp.data) || [];
    const pendingReturns = (returnResp && returnResp.data && returnResp.data.data) || [];

    const rows = [];

    repairs.forEach((item) => {
      const repairId = item.id_str || item.id;
      rows.push(
        renderTemplate(repairRowTpl, {
          id: escapeHTML(repairId),
          assetNo: escapeHTML((item.asset && item.asset.asset_no) || "-"),
          assetName: escapeHTML((item.asset && item.asset.name) || "-"),
          categoryClass: escapeHTML(CATEGORY_CLASS[item.request_category] || CATEGORY_CLASS.repair),
          categoryName: escapeHTML(CATEGORY_NAME[item.request_category] || "维修"),
          faultDescription: escapeHTML(item.fault_description || "-"),
          applicant: escapeHTML((item.applicant && item.applicant.real_name) || "-"),
          statusClass: escapeHTML(REPAIR_STATUS_CLASS[item.status] || "bg-gray-100 text-gray-800"),
          statusName: escapeHTML(REPAIR_STATUS_NAME[item.status] || item.status),
          latest: renderRepairLatest(item),
          handler: escapeHTML((item.handler && item.handler.real_name) || "-"),
          actions: renderRepairActions(item),
        })
      );
    });

    pendingReturns.forEach((asset) => {
      const requester =
        (asset.return_requested_by && (asset.return_requested_by.real_name || asset.return_requested_by.username)) ||
        "-";
      const requestedAt = asset.return_requested_at ? formatDate(asset.return_requested_at) : "-";
      const assetId = asset.id_str || asset.id;
      rows.push(
        renderTemplate(qs("#pendingReturnRowTemplate")?.innerHTML || "", {
          id: escapeHTML(assetId),
          assetNo: escapeHTML(asset.asset_no || "-"),
          assetName: escapeHTML(asset.name || "资产"),
          remark: escapeHTML(asset.return_request_remark || "-"),
          requester: escapeHTML(requester),
          requestedAt: escapeHTML(requestedAt),
          assetLink: `/assets/${encodeURIComponent(asset.asset_no || asset.id || "")}`,
        })
      );
    });

    tableBody.innerHTML = rows.join("");

    qsa("button[data-action]", tableBody).forEach((btn) => {
      btn.addEventListener("click", async () => {
        const action = btn.dataset.action;
        const id = btn.dataset.id;
        if (action === "detail") {
          return showRepairDetail(id);
        }
        if (action === "complete") {
          showHandleModal(id);
          return;
        }
        if (action === "confirm-return") {
          await handleReturnConfirm(id);
          loadRepairs();
          return;
        }
        await fetchJSON(`/api/repairs/${id}/handle`, {
          method: "POST",
          body: JSON.stringify({ action }),
        });
        loadRepairs();
      });
    });
  }

  async function handleReturnConfirm(assetId) {
    if (!assetId) return;
    const ok = await modalConfirm("确认该资产已归还？", { danger: false, confirmText: "确认" });
    if (!ok) return;
    try {
      const res = await fetchJSON(`/api/assets/${assetId}/return`, {
        method: "POST",
        body: JSON.stringify({ action: "confirm" }),
      });
      const data = res && res.data ? res.data : res;
      if (data && data.code !== 0) {
        modalAlert((data && data.message) || "确认归还失败").catch(() => {});
      }
    } catch (e) {
      modalAlert("确认归还失败").catch(() => {});
    }
  }

  function renderRepairActions(item) {
    const canHandle = role === "it_engineer" || role === "asset_admin" || role === "admin";
    if (!canHandle) return "-";
    const repairId = item.id_str || item.id;
    if (item.status === "pending") {
      return `
        <div class="flex gap-2">
          <button data-action="accept" data-id="${repairId}" class="text-green-600 hover:text-green-800">接受</button>
          <button data-action="reject" data-id="${repairId}" class="text-red-600 hover:text-red-800">拒绝</button>
        </div>
      `;
    }
    if (item.status === "accepted") {
      const label = item.request_category === "upgrade" ? "完成扩容" : "完成维修";
      return `<button data-action="complete" data-id="${repairId}" class="text-blue-600 hover:text-blue-800">${label}</button>`;
    }
    return "-";
  }

  async function loadPendingReturns() {
    if (!returnCard || !returnList || !returnEmpty) return;
    try {
      const { data } = await fetchJSON("/api/assets/pending-returns?page=1&page_size=100");
      const assets = (data && data.data) || [];
      if (!assets.length) {
        returnCard.classList.add("hidden");
        returnEmpty.classList.remove("hidden");
        returnList.innerHTML = "";
        return;
      }
      returnCard.classList.remove("hidden");
      returnEmpty.classList.add("hidden");
      returnList.innerHTML = assets
        .map((asset) => {
          const requester = (asset.return_requested_by && (asset.return_requested_by.real_name || asset.return_requested_by.username)) || "-";
          const requestedAt = asset.return_requested_at ? formatDate(asset.return_requested_at) : "-";
          return renderTemplate(returnItemTpl, {
            assetNo: escapeHTML(asset.asset_no || "-"),
            assetName: escapeHTML(asset.name || "资产"),
            requester: escapeHTML(requester),
            requestedAt: escapeHTML(requestedAt),
            remark: escapeHTML(asset.return_request_remark || "-"),
            assetLink: `/assets/${encodeURIComponent(asset.asset_no || asset.id || "")}`,
          });
        })
        .join("");
    } catch (e) {
      returnCard.classList.add("hidden");
      returnEmpty.classList.remove("hidden");
      returnList.innerHTML = "";
    }
  }

  async function loadPendingScrap() {
    if (!scrapCard || !scrapList || !scrapEmpty) return;
    try {
      const { data } = await fetchJSON("/api/workflow/pending?status=pending&page=1&page_size=50");
      const workflows = (data && data.data) || [];
      const scrapFlows = workflows.filter((wf) => wf.business_type === "scrap");
      if (!scrapFlows.length) {
        scrapCard.classList.add("hidden");
        scrapEmpty.classList.remove("hidden");
        scrapList.innerHTML = "";
        return;
      }
      scrapCard.classList.remove("hidden");
      scrapEmpty.classList.add("hidden");
      scrapList.innerHTML = scrapFlows
        .map((wf) => {
          const initiator = (wf.initiator && (wf.initiator.real_name || wf.initiator.username)) || "-";
          const stepName = wf.step_name || "处理中";
          return renderTemplate(scrapItemTpl, {
            businessName: escapeHTML(getBusinessName("scrap")),
            id: escapeHTML(wf.id || "-"),
            stepName: escapeHTML(stepName),
            initiator: escapeHTML(initiator),
            link: `/workflow/${encodeURIComponent(wf.id || "")}/scrap`,
          });
        })
        .join("");
    } catch (e) {
      scrapCard.classList.add("hidden");
      scrapEmpty.classList.remove("hidden");
      scrapList.innerHTML = "";
    }
  }

  async function loadMyReturnAndScrapWorkflows() {
    if (!returnCard || !scrapCard) return;
    try {
      const { data } = await fetchJSON("/api/workflow/pending?status=pending&page=1&page_size=50");
      const workflows = (data && data.data) || [];
      const returnFlows = workflows.filter((wf) => wf.business_type === "return");
      const scrapFlows = workflows.filter((wf) => wf.business_type === "scrap");

      // 归还
      if (!returnFlows.length) {
        returnCard.classList.add("hidden");
        returnEmpty && returnEmpty.classList.remove("hidden");
        returnList && (returnList.innerHTML = "");
      } else if (returnList && returnEmpty && returnCard) {
        returnCard.classList.remove("hidden");
        returnEmpty.classList.add("hidden");
        returnList.innerHTML = returnFlows
          .map((wf) => {
            const initiator = (wf.initiator && (wf.initiator.real_name || wf.initiator.username)) || "-";
            const stepName = wf.step_name || "处理中";
            return renderTemplate(returnItemTpl, {
              assetNo: escapeHTML(getBusinessName("return")),
              assetName: `#${escapeHTML(wf.id || "-" )}`,
              requester: escapeHTML(initiator),
              requestedAt: escapeHTML(stepName),
              remark: "",
              assetLink: `/workflow/${encodeURIComponent(wf.id || "")}/return`,
            });
          })
          .join("");
      }

      // 报废
      if (!scrapFlows.length) {
        scrapCard.classList.add("hidden");
        scrapEmpty && scrapEmpty.classList.remove("hidden");
        scrapList && (scrapList.innerHTML = "");
      } else if (scrapList && scrapEmpty && scrapCard) {
        scrapCard.classList.remove("hidden");
        scrapEmpty.classList.add("hidden");
        scrapList.innerHTML = scrapFlows
          .map((wf) => {
            const initiator = (wf.initiator && (wf.initiator.real_name || wf.initiator.username)) || "-";
            const stepName = wf.step_name || "处理中";
            return renderTemplate(scrapItemTpl, {
              businessName: escapeHTML(getBusinessName("scrap")),
              id: escapeHTML(wf.id || "-"),
              stepName: escapeHTML(stepName),
              initiator: escapeHTML(initiator),
              link: `/workflow/${encodeURIComponent(wf.id || "")}/scrap`,
            });
          })
          .join("");
      }
    } catch (e) {
      // 如果失败，隐藏卡片以免空白
      if (returnCard) returnCard.classList.add("hidden");
      if (scrapCard) scrapCard.classList.add("hidden");
    }
  }

  // 维修详情弹窗
  const repairDetailModal = qs("#repairDetailModal");
  const repairDetailContent = qs("#repairDetailContent");
  const repairDetailTitle = qs("#repairDetailTitle");
  const repairDetailClose = qs("#repairDetailClose");
  const repairDetailCloseBtn = qs("#repairDetailCloseBtn");

  function renderRepairLatest(item) {
    if (!item) return "-";
    const handler = (item.handler && (item.handler.real_name || item.handler.username)) || "-";
    const time = item.handled_at ? formatDate(item.handled_at) : "";
    const rejectReason = item.reject_reason ? `原因：${escapeHTML(item.reject_reason)}` : "";
    const result = item.handle_result ? `备注：${escapeHTML(item.handle_result)}` : "";
    if (item.status === "rejected") {
      return `${handler} · 已拒绝${time ? " · " + escapeHTML(time) : ""}${rejectReason ? " · " + rejectReason : ""}${result ? " · " + result : ""}`;
    }
    if (item.status === "completed") {
      return `${handler} · 已完成${time ? " · " + escapeHTML(time) : ""}${result ? " · " + result : ""}`;
    }
    if (item.status === "accepted") {
      return `${handler} · 处理中${time ? " · " + escapeHTML(time) : ""}`;
    }
    return "-";
  }

  async function showRepairDetail(repairId) {
    if (!repairDetailModal || !repairDetailContent) return;
    repairDetailModal.classList.remove("hidden");
    repairDetailModal.classList.add("flex");
    repairDetailContent.innerHTML = '<div class="text-center text-gray-400 py-6">加载中...</div>';
    try {
      const { data } = await fetchJSON(`/api/repairs/${repairId}`);
      const repair = data && data.data ? data.data : data;
      if (repairDetailTitle) {
        const cat = repair.request_category === "upgrade" ? "扩容" : "维修";
        repairDetailTitle.textContent = `${cat}申请 #${repair.id_str || repair.id || repairId}`;
      }
      const applicant = (repair.applicant && (repair.applicant.real_name || repair.applicant.username)) || "-";
      const handler = (repair.handler && (repair.handler.real_name || repair.handler.username)) || "-";
      const status = REPAIR_STATUS_NAME[repair.status] || repair.status;
      const statusClass = REPAIR_STATUS_CLASS[repair.status] || "bg-gray-100 text-gray-800";
      const assetNo = (repair.asset && repair.asset.asset_no) || "-";
      const assetName = (repair.asset && repair.asset.name) || "-";
      const handledAt = repair.handled_at ? formatDate(repair.handled_at) : "";
      const rejectReason = repair.reject_reason ? `拒绝原因：${escapeHTML(repair.reject_reason)}` : "";
      const result = repair.handle_result ? `备注：${escapeHTML(repair.handle_result)}` : "";

      const tpl = qs("#repairDetailTemplate");
      if (!tpl || !("content" in tpl)) {
        repairDetailContent.innerHTML = '<div class="text-center text-red-500 py-6">模板缺失，请联系管理员</div>';
        return;
      }

      const node = tpl.content.cloneNode(true);
      const setText = (sel, val) => {
        const el = node.querySelector(sel);
        if (el) el.textContent = val;
      };
      const statusEl = node.querySelector('[data-field="status"]');
      if (statusEl) statusEl.className = `px-2 py-1 text-xs rounded-full ${statusClass}`;
      setText('[data-field="status"]', status);
      setText('[data-field="applicant"]', applicant);
      setText('[data-field="handler"]', handler);
      setText('[data-field="asset"]', `${assetNo} · ${assetName}`);
      setText('[data-field="desc"]', repair.fault_description || "-");
      const handledWrap = node.querySelector('[data-field="handled-wrap"]');
      if (handledWrap) {
        if (handledAt) {
          handledWrap.classList.remove("hidden");
          setText('[data-field="handledAt"]', handledAt);
        } else {
          handledWrap.classList.add("hidden");
        }
      }
      const rejectWrap = node.querySelector('[data-field="reject-wrap"]');
      if (rejectWrap) {
        if (rejectReason) {
          rejectWrap.classList.remove("hidden");
          rejectWrap.textContent = rejectReason;
        } else {
          rejectWrap.classList.add("hidden");
        }
      }
      const resultWrap = node.querySelector('[data-field="result-wrap"]');
      if (resultWrap) {
        if (result) {
          resultWrap.classList.remove("hidden");
          resultWrap.textContent = result;
        } else {
          resultWrap.classList.add("hidden");
        }
      }
      repairDetailContent.innerHTML = "";
      repairDetailContent.appendChild(node);
    } catch (e) {
      repairDetailContent.innerHTML = '<div class="text-center text-red-500 py-6">加载失败</div>';
    }
  }

  function closeRepairDetail() {
    if (!repairDetailModal) return;
    repairDetailModal.classList.add("hidden");
    repairDetailModal.classList.remove("flex");
  }

  if (repairDetailClose) repairDetailClose.addEventListener("click", closeRepairDetail);
  if (repairDetailCloseBtn) repairDetailCloseBtn.addEventListener("click", closeRepairDetail);
  if (repairDetailModal) repairDetailModal.addEventListener("click", (e) => { if (e.target === repairDetailModal) closeRepairDetail(); });

  // 根据角色加载不同内容
  if (isEmployee) {
    // 员工视图已在上面处理
  } else {
    loadRepairs();
    loadPendingReturns();
    loadPendingScrap();
  }
}
