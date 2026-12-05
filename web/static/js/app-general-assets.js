// 通用资产台账页


function initGeneralAssetsPage() {
  const container = qs("#generalAssetsPage");
  if (!container) return;
  const bodyDataset = document.body.dataset || {};
  const canManage = String(bodyDataset.canManage || "").toLowerCase() === "true";
  const currentUserID = String(bodyDataset.userId || "");
  const keywordInput = qs("#generalFilterKeyword");
  const categoryInput = qs("#generalFilterCategory");
  const enabledSelect = qs("#generalFilterEnabled");
  const resetBtn = qs("#generalFilterReset");
  const tableBody = qs("#generalItemsTable");
  const totalEl = qs("#generalItemsTotal");
  const pageEl = qs("#generalPage");
  const totalPagesEl = qs("#generalTotalPages");
  const totalPagesDisplayEl = qs("#generalTotalPagesDisplay");
  const pageSizeSelect = qs("#generalPageSizeSelect");
  const gotoPageInput = qs("#generalGotoPageInput");
  const gotoPageBtn = qs("#generalGotoPageBtn");
  const selectAllCheckbox = qs("#generalSelectAll");
  const prevBtn = qs("#generalPrevPage");
  const nextBtn = qs("#generalNextPage");
  const exportBtn = qs("#generalExportBtn");
  const createApplyBtn = qs("#create-apply-btn");
  const createReturnBtn = qs("#create-return-btn");
  const generalAssignBtn = qs("#generalAssignBtn");
  const addItemBtn = qs("#generalAddItemBtn");
  const selectedCountEl = qs("#generalSelectedCount");

  const orderTypeSelect = qs("#generalOrderType");
  const orderStatusSelect = qs("#generalOrderStatus");
  const ordersTable = qs("#generalOrdersTable");
  const ordersTotalEl = qs("#generalOrdersTotal");
  const ordersPageEl = qs("#generalOrdersPage");
  const ordersTotalPagesEl = qs("#generalOrdersTotalPages");
  const ordersGotoPageInput = qs("#generalOrdersGotoPageInput");
  const ordersGotoPageBtn = qs("#generalOrdersGotoPageBtn");
  const ordersPrevBtn = qs("#generalOrdersPrev");
  const ordersNextBtn = qs("#generalOrdersNext");
  const ordersSearchToggle = qs("#generalOrdersSearchToggle");
  const ordersSearchPanel = qs("#generalOrdersSearchPanel");
  const ordersDeptInput = qs("#generalOrderDept");
  const ordersUserInput = qs("#generalOrderUser");
  const ordersItemInput = qs("#generalOrderItem");
  const ordersStartInput = qs("#generalOrderStart");
  const ordersEndInput = qs("#generalOrderEnd");
  const ordersSearchBtn = qs("#generalOrderSearchBtn");
  const ordersSearchReset = qs("#generalOrderSearchReset");

  const generalAssignModal = qs("#generalAssignModal");
  const generalAssignModalTitle = qs("#generalAssignModalTitle");
  const generalAssignModalClose = qs("#generalAssignModalClose");
  const generalAssignModalCancel = qs("#generalAssignModalCancel");
  const generalAssignModalSubmit = qs("#generalAssignModalSubmit");
  const generalAssignUserSearch = qs("#generalAssignUserSearch");
  const generalAssignUserSelect = qs("#generalAssignUserSelect");
  const generalAssignTargetTypeGroup = qs("#generalAssignTargetTypeGroup");
  const generalAssignTargetType = qs("#generalAssignTargetType");
  const generalAssignUserGroup = qs("#generalAssignUserGroup");
  const generalAssignDepartmentGroup = qs("#generalAssignDepartmentGroup");
  const generalAssignDepartmentSelect = qs("#generalAssignDepartmentSelect");
  const generalAssignLocationGroup = qs("#generalAssignLocationGroup");
  const generalAssignLocationSelect = qs("#generalAssignLocationSelect");
  const generalAssignITGroup = qs("#generalAssignITGroup");
  const generalAssignITSearch = qs("#generalAssignITSearch");
  const generalAssignITSelect = qs("#generalAssignITSelect");
  const generalAssignInventoryRows = qs("#generalAssignInventoryRows");
  const generalAssignRemark = qs("#generalAssignRemark");
  const generalAssignModalError = qs("#generalAssignModalError");

  const generalReturnModal = qs("#generalReturnModal");
  const generalReturnModalClose = qs("#generalReturnModalClose");
  const generalReturnModalCancel = qs("#generalReturnModalCancel");
  const generalReturnModalSubmit = qs("#generalReturnModalSubmit");
  const generalReturnAllocationRows = qs("#generalReturnAllocationRows");
  const generalReturnRemark = qs("#generalReturnRemark");
  const generalReturnModalError = qs("#generalReturnModalError");

  const itemModal = qs("#generalItemModal");
  const itemModalTitle = qs("#generalItemModalTitle");
  const itemModalClose = qs("#generalItemModalClose");
  const itemModalCancel = qs("#generalItemModalCancel");
  const itemModalSave = qs("#generalItemModalSave");
  const itemModalError = qs("#generalItemModalError");
  const itemCategoryInput = qs("#generalItemCategory");
  const itemNameInput = qs("#generalItemName");
  const itemBrandInput = qs("#generalItemBrand");
  const itemModelInput = qs("#generalItemModel");
  const itemUnitInput = qs("#generalItemUnit");
  const itemEnabledInput = qs("#generalItemEnabled");
  const itemDescInput = qs("#generalItemDescription");
  const itemAttributesContainer = qs("#generalItemAttributes");

  const repairModal = qs("#repairModal");
  const repairModalClose = qs("#repairModalClose");
  const repairModalCancel = qs("#repairModalCancel");
  const repairModalSubmit = qs("#repairModalSubmit");
  const repairModalError = qs("#repairModalError");
  const repairItemNameEl = qs("#repairItemName");
  const repairFaultDescInput = qs("#repairFaultDesc");
  const repairRemarkInput = qs("#repairRemark");

  const scrapModal = qs("#scrapModal");
  const scrapModalClose = qs("#scrapModalClose");
  const scrapModalCancel = qs("#scrapModalCancel");
  const scrapModalSubmit = qs("#scrapModalSubmit");
  const scrapModalError = qs("#scrapModalError");
  const scrapItemNameEl = qs("#scrapItemName");
  const scrapReasonInput = qs("#scrapReason");
  const scrapQuantityInput = qs("#scrapQuantity");
  const scrapUnitChoices = qs("#scrapUnitChoices");

  const state = {
    page: 1,
    pageSize: 50,
    total: 0,
    items: [],
    holdings: {},
    selected: new Map(),
    editingId: null,
    repairItemId: null,
    repairItemName: '',
    scrapItemId: null,
    scrapItemName: '',
    ordersPage: 1,
    ordersPageSize: 10,
    ordersTotal: 0,
    assignUsers: [],
    assignDepartments: [],
    assignLocations: [],
    assignITAssets: [],
    categoryProfiles: new Map(),
    outboundMode: "manage",
    returnAllocations: new Map(),
  };

  function formatDate(value) {
    if (!value) return "-";
    try {
      return new Intl.DateTimeFormat("zh-CN", {
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
      }).format(new Date(value));
    } catch (e) {
      return value;
    }
  }

  function updateSelectedCount() {
    if (selectedCountEl) selectedCountEl.textContent = String(state.selected.size);
  }


  function showAssignError(message) {
    if (!generalAssignModalError) return;
    if (!message) {
      generalAssignModalError.textContent = "";
      generalAssignModalError.classList.add("hidden");
      return;
    }
    generalAssignModalError.textContent = message;
    generalAssignModalError.classList.remove("hidden");
  }

  function toggleAssignModal(show) {
    if (!generalAssignModal) return;
    if (show) {
      generalAssignModal.classList.remove("hidden");
      generalAssignModal.classList.add("flex");
    } else {
      generalAssignModal.classList.add("hidden");
      generalAssignModal.classList.remove("flex");
      if (generalAssignUserSearch) generalAssignUserSearch.value = "";
      if (generalAssignUserSelect) generalAssignUserSelect.value = "";
      if (generalAssignRemark) generalAssignRemark.value = "";
      showAssignError("");
    }
  }

  function renderAssignUsers(users) {
    if (!generalAssignUserSelect) return;
    const options = ["<option value=''>请选择</option>"];
    (users || []).forEach((user) => {
      const name = user.real_name || user.username || `用户${user.id}`;
      const dept = user.department_name || "";
      const label = dept ? `${name} (${dept})` : name;
      options.push(`<option value="${escapeHTML(user.id)}">${escapeHTML(label)}</option>`);
    });
    generalAssignUserSelect.innerHTML = options.join("");
  }

  function filterAssignUsers(keyword) {
    const normalized = (keyword || "").trim().toLowerCase();
    if (!normalized) {
      renderAssignUsers(state.assignUsers);
      return;
    }
    const filtered = state.assignUsers.filter((user) => {
      const name = (user.real_name || "").toLowerCase();
      const username = (user.username || "").toLowerCase();
      const altName = (user.name || "").toLowerCase();
      return name.includes(normalized) || username.includes(normalized) || altName.includes(normalized);
    });
    renderAssignUsers(filtered);
  }

  async function ensureAssignUsers() {
    if (state.assignUsers.length) {
      renderAssignUsers(state.assignUsers);
      return;
    }
    const { data } = await fetchJSON("/api/assets/assignable/users");
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "加载用户列表失败");
    }
    const users = Array.isArray(data?.users)
      ? data.users
      : Array.isArray(data?.data?.users)
      ? data.data.users
      : Array.isArray(data?.data)
      ? data.data
      : [];
    state.assignUsers = users;
    renderAssignUsers(users);
  }

  async function ensureCategoryProfiles() {
    if (state.categoryProfiles.size) return;
    const { data } = await fetchJSON("/api/general-assets/categories");
    if (!data || data.code !== 0) throw new Error((data && data.message) || "加载资产分类失败");
    (Array.isArray(data.data) ? data.data : []).forEach((profile) => state.categoryProfiles.set(profile.value, profile));
    if (categoryInput) {
      const selected = categoryInput.value;
      categoryInput.innerHTML = ["<option value=''>全部分类</option>", ...Array.from(state.categoryProfiles.values()).map((profile) => `<option value="${escapeHTML(profile.value)}">${escapeHTML(profile.label)}</option>`)].join("");
      categoryInput.value = selected;
    }
  }

  function selectedItems() {
    return Array.from(state.selected.entries()).map(([itemId, quantity]) => ({
      item: state.items.find((candidate) => String(candidate.id || candidate.ID) === String(itemId)),
      itemId: String(itemId),
      quantity,
    }));
  }

  async function renderOutboundInventoryRows() {
    if (!generalAssignInventoryRows) return;
    await ensureCategoryProfiles();
    const rows = await Promise.all(selectedItems().map(async ({ item, itemId, quantity }) => {
      const profile = state.categoryProfiles.get(item ? item.category : "") || {};
      if (profile.tracking_mode !== "serial") {
        return `<div class="rounded border border-gray-100 p-2" data-outbound-item="${escapeHTML(itemId)}" data-tracking="bulk">
          <div class="font-medium">${escapeHTML(item ? item.name : itemId)} × ${quantity}</div>
          <div class="text-xs text-gray-500">批量管理：审批完成后按可用批次先进先出出库</div>
        </div>`;
      }
      const { data } = await fetchJSON(`/api/general-assets/${encodeURIComponent(itemId)}/units`);
      if (!data || data.code !== 0) throw new Error((data && data.message) || `加载${item ? item.name : "资产"}序列号失败`);
      const units = (Array.isArray(data.data) ? data.data : []).filter((unit) => unit.status === "in_stock");
      const choices = units.map((unit) => `<label class="flex items-center gap-2 text-xs">
        <input type="checkbox" data-unit-id="${escapeHTML(unit.id)}" />
        <span>${escapeHTML(unit.serial_number || unit.unit_no || unit.id)}${unit.storage_location ? ` · ${escapeHTML(unit.storage_location)}` : ""}</span>
      </label>`).join("");
      return `<div class="rounded border border-gray-100 p-2" data-outbound-item="${escapeHTML(itemId)}" data-tracking="serial" data-quantity="${quantity}">
        <div class="font-medium">${escapeHTML(item ? item.name : itemId)} × ${quantity}</div>
        <div class="mt-2 grid grid-cols-1 sm:grid-cols-2 gap-1">${choices || '<span class="text-red-500">暂无可用序列号</span>'}</div>
      </div>`;
    }));
    generalAssignInventoryRows.innerHTML = rows.join("");
  }

  async function loadTargetOptions() {
    await ensureAssignUsers();
    if (!state.assignDepartments.length) {
      const { data } = await fetchJSON("/api/assets/assignable/departments");
      if (!data || data.code !== 0) throw new Error((data && data.message) || "加载部门失败");
      state.assignDepartments = Array.isArray(data.data) ? data.data : [];
      if (generalAssignDepartmentSelect) generalAssignDepartmentSelect.innerHTML = ["<option value=''>请选择</option>", ...state.assignDepartments.map((department) => `<option value="${escapeHTML(department.id)}">${escapeHTML(department.name)}</option>`)].join("");
    }
    if (!state.assignLocations.length) {
      const { data } = await fetchJSON("/api/storage-locations");
      if (!data || data.code !== 0) throw new Error((data && data.message) || "加载存放位置失败");
      state.assignLocations = Array.isArray(data.data) ? data.data : [];
      if (generalAssignLocationSelect) generalAssignLocationSelect.innerHTML = ["<option value=''>请选择</option>", ...state.assignLocations.map((location) => `<option value="${escapeHTML(location.name)}">${escapeHTML(location.name)}</option>`)].join("");
    }
  }

  async function searchAssignableITAssets(keyword = "") {
    if (!generalAssignITSelect) return;
    const params = new URLSearchParams({ page: "1", page_size: "200" });
    if (keyword.trim()) params.set("keyword", keyword.trim());
    const { data } = await fetchJSON(`/api/assets?${params.toString()}`);
    if (!data || data.code !== 0) throw new Error((data && data.message) || "加载IT设备失败");
    state.assignITAssets = Array.isArray(data.data) ? data.data : [];
    generalAssignITSelect.innerHTML = ["<option value=''>请选择</option>", ...state.assignITAssets.map((asset) => {
      const id = asset.id_str || asset.id;
      const label = [asset.asset_no, asset.name, asset.sn].filter(Boolean).join(" · ");
      return `<option value="${escapeHTML(id)}">${escapeHTML(label || id)}</option>`;
    })].join("");
  }

  function updateTargetFields() {
    const targetType = generalAssignTargetType ? generalAssignTargetType.value : "user";
    [[generalAssignUserGroup, "user"], [generalAssignDepartmentGroup, "department"], [generalAssignLocationGroup, "storage_location"], [generalAssignITGroup, "it_asset"]].forEach(([element, type]) => {
      if (element) element.classList.toggle("hidden", targetType !== type);
    });
  }

  function applySelectedTargetRules() {
    if (!generalAssignTargetType) return;
    const profiles = selectedItems().map(({ item }) => state.categoryProfiles.get(item ? item.category : "")).filter(Boolean);
    for (const option of generalAssignTargetType.options) {
      option.disabled = profiles.some((profile) => Array.isArray(profile.issue_target_types) && !profile.issue_target_types.includes(option.value));
    }
    if (generalAssignTargetType.selectedOptions[0] && generalAssignTargetType.selectedOptions[0].disabled) {
      const allowed = Array.from(generalAssignTargetType.options).find((option) => !option.disabled);
      if (allowed) generalAssignTargetType.value = allowed.value;
    }
  }

  async function openAssignModal(mode = "manage") {
    if (!state.selected.size) {
      modalAlert("请先选择物料并填写数量").catch(() => {});
      return;
    }
    state.outboundMode = mode;
    try {
      await ensureCategoryProfiles();
      if (mode === "self") {
        if (!currentUserID) throw new Error("无法识别当前用户");
        if (generalAssignModalTitle) generalAssignModalTitle.textContent = "通用资产领用申请";
        if (generalAssignTargetType) generalAssignTargetType.value = "user";
        if (generalAssignTargetTypeGroup) generalAssignTargetTypeGroup.classList.add("hidden");
        if (generalAssignUserSearch) generalAssignUserSearch.classList.add("hidden");
        if (generalAssignUserSelect) generalAssignUserSelect.innerHTML = `<option value="${escapeHTML(currentUserID)}">本人</option>`;
      } else {
        if (!canManage) return;
        if (generalAssignModalTitle) generalAssignModalTitle.textContent = "通用资产出库";
        if (generalAssignTargetTypeGroup) generalAssignTargetTypeGroup.classList.remove("hidden");
        if (generalAssignUserSearch) generalAssignUserSearch.classList.remove("hidden");
        await loadTargetOptions();
      }
      applySelectedTargetRules();
      updateTargetFields();
      await renderOutboundInventoryRows();
    } catch (err) {
      modalAlert(err.message || "加载出库数据失败").catch(() => {});
      return;
    }
    toggleAssignModal(true);
  }

  async function submitAssignOrder() {
    if (!state.selected.size) {
      showAssignError("请先选择物料并填写数量");
      return;
    }
    const targetType = generalAssignTargetType ? generalAssignTargetType.value : "user";
    const targetValues = {
      user: generalAssignUserSelect ? generalAssignUserSelect.value : "",
      department: generalAssignDepartmentSelect ? generalAssignDepartmentSelect.value : "",
      storage_location: generalAssignLocationSelect ? generalAssignLocationSelect.value : "",
      it_asset: generalAssignITSelect ? generalAssignITSelect.value : "",
    };
    if (!targetValues[targetType]) return showAssignError("请选择有效的出库去向");
    let items;
    try {
      items = selectedItems().map(({ itemId, quantity }) => {
        const row = generalAssignInventoryRows ? generalAssignInventoryRows.querySelector(`[data-outbound-item="${CSS.escape(itemId)}"]`) : null;
        const unitIDs = row && row.dataset.tracking === "serial" ? Array.from(row.querySelectorAll("[data-unit-id]:checked")).map((input) => input.dataset.unitId) : [];
        if (row && row.dataset.tracking === "serial" && unitIDs.length !== quantity) throw new Error(`${row.querySelector(".font-medium").textContent}：请选择 ${quantity} 个序列号`);
        return { item_id: itemId, quantity, unit_ids: unitIDs };
      });
    } catch (err) {
      showAssignError(err.message || "请选择序列号");
      return;
    }
    const remark = generalAssignRemark ? generalAssignRemark.value.trim() : "";
    showAssignError("");
    if (generalAssignModalSubmit) generalAssignModalSubmit.disabled = true;
    try {
      const payload = { target_type: targetType, remark, items };
      if (targetType === "user") payload.target_user_id = targetValues.user;
      if (targetType === "department") payload.target_department_id = targetValues.department;
      if (targetType === "storage_location") payload.target_storage_location = targetValues.storage_location;
      if (targetType === "it_asset") payload.target_it_asset_id = targetValues.it_asset;
      const { data } = await fetchJSON("/api/general-assets/outbound-workflows", {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || "提交失败");
      await modalAlert("出库流程已提交，可在流程待办中查看");
      state.selected.clear();
      updateSelectedCount();
      toggleAssignModal(false);
      window.location.href = "/workflow/pending";
    } catch (err) {
      showAssignError(err.message || "提交失败");
    } finally {
      if (generalAssignModalSubmit) generalAssignModalSubmit.disabled = false;
    }
  }

  function showReturnError(message) {
    if (!generalReturnModalError) return;
    generalReturnModalError.textContent = message || "";
    generalReturnModalError.classList.toggle("hidden", !message);
  }

  function toggleReturnModal(show) {
    if (!generalReturnModal) return;
    generalReturnModal.classList.toggle("hidden", !show);
    generalReturnModal.classList.toggle("flex", show);
    if (!show) {
      if (generalReturnRemark) generalReturnRemark.value = "";
      if (generalReturnAllocationRows) generalReturnAllocationRows.innerHTML = "";
      state.returnAllocations.clear();
      showReturnError("");
    }
  }

  function allocationTargetLabel(allocation) {
    if (allocation.target_type === "user") return `人员 #${allocation.target_user_id || "-"}`;
    if (allocation.target_type === "department") return `部门 #${allocation.target_department_id || "-"}`;
    if (allocation.target_type === "storage_location") return allocation.target_storage_location || "存放位置";
    if (allocation.target_type === "it_asset") return `IT设备 #${allocation.target_it_asset_id || "-"}`;
    return allocation.target_type || "未知去向";
  }

  async function openReturnModal() {
    if (!state.selected.size) {
      modalAlert("请先选择要退回的物料并填写数量").catch(() => {});
      return;
    }
    try {
      const rows = await Promise.all(selectedItems().map(async ({ item, itemId, quantity }) => {
        const { data } = await fetchJSON(`/api/general-assets/${encodeURIComponent(itemId)}/allocations`);
        if (!data || data.code !== 0) throw new Error((data && data.message) || `加载${item ? item.name : "资产"}分配记录失败`);
        const allocations = (Array.isArray(data.data) ? data.data : []).filter((allocation) => {
          const remaining = Number(allocation.quantity || 0) - Number(allocation.returned_quantity || 0);
          return allocation.status === "active" && remaining > 0;
        });
        state.returnAllocations.set(itemId, allocations);
        const options = allocations.map((allocation) => {
          const remaining = Number(allocation.quantity || 0) - Number(allocation.returned_quantity || 0);
          const serial = allocation.unit && (allocation.unit.serial_number || allocation.unit.unit_no);
          const label = [allocationTargetLabel(allocation), serial ? `序列号 ${serial}` : "", `可退 ${remaining}`].filter(Boolean).join(" · ");
          return `<option value="${escapeHTML(allocation.id)}" data-remaining="${remaining}">${escapeHTML(label)}</option>`;
        }).join("");
        return `<div class="rounded-lg border border-gray-200 p-3" data-return-item="${escapeHTML(itemId)}">
          <div class="font-medium text-gray-900">${escapeHTML(item ? item.name : itemId)}</div>
          <select class="form-select mt-2" data-return-allocation>${options || "<option value=''>没有可退的分配记录</option>"}</select>
          <label class="form-label mt-2">退回数量</label>
          <input class="form-input" type="number" min="1" value="${quantity}" data-return-quantity />
        </div>`;
      }));
      if (generalReturnAllocationRows) generalReturnAllocationRows.innerHTML = rows.join("");
      toggleReturnModal(true);
    } catch (err) {
      modalAlert(err.message || "加载退回明细失败").catch(() => {});
    }
  }

  async function submitReturnWorkflow() {
    const rows = generalReturnAllocationRows ? Array.from(generalReturnAllocationRows.querySelectorAll("[data-return-item]")) : [];
    const items = [];
    for (const row of rows) {
      const select = row.querySelector("[data-return-allocation]");
      const input = row.querySelector("[data-return-quantity]");
      const allocationID = select ? select.value : "";
      const quantity = input ? Number(input.value) : 0;
      const remaining = select && select.selectedOptions[0] ? Number(select.selectedOptions[0].dataset.remaining || 0) : 0;
      if (!allocationID || quantity <= 0 || quantity > remaining) {
        showReturnError("请选择具体分配记录，并填写不超过可退数量的退回数量");
        return;
      }
      items.push({ allocation_id: allocationID, quantity });
    }
    if (!items.length) return showReturnError("没有可提交的退回明细");
    showReturnError("");
    if (generalReturnModalSubmit) generalReturnModalSubmit.disabled = true;
    try {
      const { data } = await fetchJSON("/api/general-assets/return-workflows", {
        method: "POST",
        body: JSON.stringify({ items, remark: generalReturnRemark ? generalReturnRemark.value.trim() : "" }),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || "提交失败");
      await modalAlert("退回申请已提交，必须由IT验收并分流");
      state.selected.clear();
      updateSelectedCount();
      toggleReturnModal(false);
      window.location.href = "/workflow/pending";
    } catch (err) {
      showReturnError(err.message || "提交失败");
    } finally {
      if (generalReturnModalSubmit) generalReturnModalSubmit.disabled = false;
    }
  }

  function syncSelection(itemId, qty, checked) {
    if (checked && qty > 0) {
      state.selected.set(String(itemId), qty);
    } else {
      state.selected.delete(String(itemId));
    }
    updateSelectedCount();
  }

  function resetItemModal() {
    if (itemModalError) itemModalError.textContent = "";
    if (itemCategoryInput) itemCategoryInput.value = "";
    if (itemNameInput) itemNameInput.value = "";
    if (itemBrandInput) itemBrandInput.value = "";
    if (itemModelInput) itemModelInput.value = "";
    if (itemUnitInput) itemUnitInput.value = "";
    if (itemDescInput) itemDescInput.value = "";
    if (itemEnabledInput) itemEnabledInput.checked = true;
    state.editingId = null;
  }

  function renderItemAttributeFields(values = {}) {
    if (!itemAttributesContainer) return;
    const profile = state.categoryProfiles.get(itemCategoryInput ? itemCategoryInput.value : "");
    const fields = profile && Array.isArray(profile.field_schema) ? profile.field_schema.filter((field) => !field.scope || field.scope === "item") : [];
    itemAttributesContainer.innerHTML = fields.map((field) => {
      const value = values[field.key];
      const required = field.required ? "required" : "";
      const label = `${escapeHTML(field.label || field.key)}${field.unit ? ` (${escapeHTML(field.unit)})` : ""}${field.required ? " *" : ""}`;
      let control;
      if (field.type === "select") {
        control = `<select class="form-select" data-attribute-key="${escapeHTML(field.key)}" data-attribute-type="select" ${required}><option value="">请选择</option>${(field.options || []).map((option) => `<option value="${escapeHTML(option)}" ${String(value ?? "") === String(option) ? "selected" : ""}>${escapeHTML(option)}</option>`).join("")}</select>`;
      } else if (field.type === "boolean") {
        control = `<label class="inline-flex items-center gap-2"><input type="checkbox" data-attribute-key="${escapeHTML(field.key)}" data-attribute-type="boolean" ${value === true ? "checked" : ""} /><span class="text-sm">是</span></label>`;
      } else {
        const inputType = field.type === "number" ? "number" : field.type === "date" ? "date" : "text";
        const min = field.min !== undefined ? `min="${escapeHTML(field.min)}"` : "";
        const max = field.max !== undefined ? `max="${escapeHTML(field.max)}"` : "";
        control = `<input class="form-input" type="${inputType}" data-attribute-key="${escapeHTML(field.key)}" data-attribute-type="${escapeHTML(field.type || "text")}" value="${escapeHTML(value ?? "")}" ${min} ${max} ${required} />`;
      }
      return `<div><label class="form-label">${label}</label>${control}</div>`;
    }).join("") || '<p class="text-sm text-gray-400">该分类没有额外字段</p>';
  }

  function collectItemAttributes() {
    const attributes = {};
    if (!itemAttributesContainer) return attributes;
    for (const input of itemAttributesContainer.querySelectorAll("[data-attribute-key]")) {
      const key = input.dataset.attributeKey;
      const type = input.dataset.attributeType;
      const raw = type === "boolean" ? input.checked : input.value;
      if (input.required && (raw === "" || raw === null)) throw new Error(`请填写${input.closest("div").querySelector("label").textContent.replace(" *", "")}`);
      if (type === "boolean") attributes[key] = Boolean(raw);
      else if (type === "number" && raw !== "") attributes[key] = Number(raw);
      else if (raw !== "") attributes[key] = raw;
    }
    return attributes;
  }

  async function openItemModal(item = null) {
    if (!itemModal) return;
    try {
      await ensureCategoryProfiles();
    } catch (err) {
      modalAlert(err.message || "加载分类失败").catch(() => {});
      return;
    }
    resetItemModal();
    if (itemCategoryInput) {
      itemCategoryInput.innerHTML = ["<option value=''>请选择分类</option>", ...Array.from(state.categoryProfiles.values()).map((profile) => `<option value="${escapeHTML(profile.value)}">${escapeHTML(profile.label)}</option>`)].join("");
    }
    if (item) {
      state.editingId = item.id || item.ID || null;
      if (itemModalTitle) itemModalTitle.textContent = "编辑物料";
      if (itemCategoryInput) itemCategoryInput.value = item.category || "";
      if (itemNameInput) itemNameInput.value = item.name || "";
      if (itemBrandInput) itemBrandInput.value = item.brand || "";
      if (itemModelInput) itemModelInput.value = item.model || "";
      if (itemUnitInput) itemUnitInput.value = item.unit || "";
      if (itemDescInput) itemDescInput.value = item.description || "";
      if (itemEnabledInput) itemEnabledInput.checked = item.enabled !== false;
      renderItemAttributeFields(item.attributes || {});
    } else if (itemModalTitle) {
      itemModalTitle.textContent = "新增物料";
      renderItemAttributeFields({});
    }
    itemModal.classList.remove("hidden");
    itemModal.classList.add("flex");
  }

  function closeItemModal() {
    if (!itemModal) return;
    itemModal.classList.add("hidden");
    itemModal.classList.remove("flex");
    resetItemModal();
  }

  async function loadHoldings() {
    try {
      const { data } = await fetchJSON("/api/general-holdings/me");
      if (!data || data.code !== 0) throw new Error();
      const list = data.data || [];
      state.holdings = list.reduce((acc, item) => {
        const id = String(item.item_id || item.itemId || item.id || "");
        if (id) acc[id] = Number(item.quantity) || 0;
        return acc;
      }, {});
    } catch (e) {
      state.holdings = {};
    }
  }

  async function loadItems(page = state.page) {
    state.page = page;
    if (!tableBody) return;
    const params = new URLSearchParams();
    params.set("page", String(state.page));
    params.set("page_size", String(state.pageSize));
    const keyword = keywordInput ? keywordInput.value.trim() : "";
    const category = categoryInput ? categoryInput.value.trim() : "";
    const enabled = enabledSelect ? enabledSelect.value : "";
    if (keyword) params.set("keyword", keyword);
    if (category) params.set("category", category);
    if (enabled) params.set("enabled", enabled);
    try {
      const { data } = await fetchJSON(`/api/general-items?${params.toString()}`);
      if (!data || data.code !== 0) throw new Error((data && data.message) || "加载失败");
      const payload = data;
      const items = payload.data || payload.items || [];
      state.items = items;
      state.total = payload.total || items.length || 0;
      const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
      if (totalEl) totalEl.textContent = String(state.total);
      if (pageEl) pageEl.textContent = String(state.page);
      if (totalPagesEl) totalPagesEl.textContent = String(totalPages);
      if (totalPagesDisplayEl) totalPagesDisplayEl.textContent = String(totalPages);
      if (prevBtn) prevBtn.disabled = state.page <= 1;
      if (nextBtn) nextBtn.disabled = state.page >= totalPages;

      if (!items.length) {
        tableBody.innerHTML = '<tr><td colspan="9" class="px-4 py-6 text-center text-sm text-gray-400">暂无物料</td></tr>';
        return;
      }
      tableBody.innerHTML = items
        .map((item) => {
          const itemId = item.id || item.ID;
          const holdingQty = state.holdings[String(itemId)] || 0;
          const stockQty = Number(item.stock_quantity || item.StockQuantity || 0);
          const safetyStock = Number(item.safety_stock || item.SafetyStock || 0);
          const selectedQty = state.selected.get(String(itemId)) || 0;
          const brandModel = [item.brand, item.model].filter(Boolean).join(" / ") || "-";
          const categoryProfile = state.categoryProfiles.get(item.category || "");
          const stockHtml = safetyStock > 0 && stockQty <= safetyStock
            ? `${stockQty} <span class="ml-2 inline-flex items-center rounded-full bg-amber-100 px-2 py-0.5 text-xs text-amber-700">低库存</span>`
            : `${stockQty}`;
          const actionBtn = canManage
            ? `<button data-edit-item="${escapeHTML(itemId)}" class="text-blue-600 text-xs hover:underline">编辑</button>
               <button data-repair-item="${escapeHTML(itemId)}" class="text-amber-600 text-xs hover:underline">报修</button>
               <button data-scrap-item="${escapeHTML(itemId)}" class="text-red-600 text-xs hover:underline">报废</button>`
            : `<button data-repair-item="${escapeHTML(itemId)}" class="text-amber-600 text-xs hover:underline">报修</button>
               <button data-scrap-item="${escapeHTML(itemId)}" class="text-red-600 text-xs hover:underline">报废</button>`;
          return `
            <tr data-item-id="${escapeHTML(itemId)}">
              <td class="px-3 py-2">
                <input type="checkbox" class="h-4 w-4" data-select-item="${escapeHTML(itemId)}" ${selectedQty > 0 ? "checked" : ""} />
              </td>
              <td class="px-3 py-2">
                <div class="font-medium text-gray-900">${escapeHTML(item.name || "-")}</div>
                <div class="text-xs text-gray-400">${escapeHTML(item.description || "-")}</div>
              </td>
              <td class="px-3 py-2">${escapeHTML(categoryProfile ? categoryProfile.label : (item.category || "-"))}</td>
              <td class="px-3 py-2">${escapeHTML(brandModel)}</td>
              <td class="px-3 py-2">${stockHtml}</td>
              <td class="px-3 py-2">${holdingQty}</td>
              <td class="px-3 py-2">${escapeHTML(item.unit || "-")}</td>
              <td class="px-3 py-2">
                <input type="number" min="0" class="w-20 px-2 py-1 border border-gray-200 rounded" data-qty-input="${escapeHTML(itemId)}" value="${selectedQty}" />
              </td>
              <td class="px-3 py-2">
                <div class="flex items-center gap-2">${actionBtn}</div>
              </td>
            </tr>
          `;
        })
        .join("");

      tableBody.querySelectorAll("[data-qty-input]").forEach((input) => {
        input.addEventListener("input", () => {
          const itemId = input.dataset.qtyInput || "";
          const checkbox = tableBody.querySelector(`[data-select-item="${itemId}"]`);
          let qty = parseInt(input.value, 10);
          if (Number.isNaN(qty) || qty < 0) qty = 0;
          if (checkbox && checkbox.checked) {
            syncSelection(itemId, qty, qty > 0);
            if (qty === 0) checkbox.checked = false;
          }
        });
      });

      tableBody.querySelectorAll("[data-select-item]").forEach((checkbox) => {
        checkbox.addEventListener("change", () => {
          const itemId = checkbox.dataset.selectItem || "";
          const input = tableBody.querySelector(`[data-qty-input="${itemId}"]`);
          let qty = input ? parseInt(input.value, 10) : 0;
          if (Number.isNaN(qty) || qty < 0) qty = 0;
          if (checkbox.checked && qty === 0 && input) {
            qty = 1;
            input.value = "1";
          }
          syncSelection(itemId, qty, checkbox.checked && qty > 0);
          if (!checkbox.checked && input) {
            input.value = "0";
          }
          // Update select all checkbox state
          if (selectAllCheckbox) {
            const allCheckboxes = tableBody.querySelectorAll("[data-select-item]");
            const checkedCheckboxes = tableBody.querySelectorAll("[data-select-item]:checked");
            selectAllCheckbox.checked = allCheckboxes.length > 0 && allCheckboxes.length === checkedCheckboxes.length;
          }
        });
      });

      tableBody.querySelectorAll("[data-edit-item]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const itemId = btn.dataset.editItem;
          const item = state.items.find((it) => String(it.id || it.ID) === String(itemId));
          if (item) openItemModal(item);
        });
      });

      tableBody.querySelectorAll("[data-repair-item]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const itemId = btn.dataset.repairItem;
          const item = state.items.find((it) => String(it.id || it.ID) === String(itemId));
          openRepairModal(itemId, item ? (item.name || "") : "");
        });
      });

      tableBody.querySelectorAll("[data-scrap-item]").forEach((btn) => {
        btn.addEventListener("click", () => {
          const itemId = btn.dataset.scrapItem;
          const item = state.items.find((it) => String(it.id || it.ID) === String(itemId));
          openScrapModal(itemId, item ? (item.name || "") : "");
        });
      });
    } catch (err) {
      tableBody.innerHTML = '<tr><td colspan="9" class="px-4 py-6 text-center text-sm text-red-400">加载失败</td></tr>';
    }
  }

  async function loadOrders(page = state.ordersPage) {
    state.ordersPage = page;
    if (!ordersTable) return;
    const params = new URLSearchParams();
    params.set("page", String(state.ordersPage));
    params.set("page_size", String(state.ordersPageSize));
    if (orderTypeSelect && orderTypeSelect.value) params.set("order_type", orderTypeSelect.value);
    if (orderStatusSelect && orderStatusSelect.value) params.set("status", orderStatusSelect.value);
    const deptKeyword = ordersDeptInput ? ordersDeptInput.value.trim() : "";
    const userKeyword = ordersUserInput ? ordersUserInput.value.trim() : "";
    const itemKeyword = ordersItemInput ? ordersItemInput.value.trim() : "";
    const startDate = ordersStartInput ? ordersStartInput.value.trim() : "";
    const endDate = ordersEndInput ? ordersEndInput.value.trim() : "";
    if (deptKeyword) params.set("department", deptKeyword);
    if (userKeyword) params.set("user", userKeyword);
    if (itemKeyword) params.set("item", itemKeyword);
    if (startDate) params.set("start_date", startDate);
    if (endDate) params.set("end_date", endDate);
    try {
      const { data } = await fetchJSON(`/api/general-orders?${params.toString()}`);
      if (!data || data.code !== 0) throw new Error();
      const payload = data;
      const items = payload.data || payload.items || [];
      state.ordersTotal = payload.total || items.length || 0;
      const totalPages = Math.max(1, Math.ceil(state.ordersTotal / state.ordersPageSize));
      if (ordersTotalEl) ordersTotalEl.textContent = String(state.ordersTotal);
      if (ordersPageEl) ordersPageEl.textContent = String(state.ordersPage);
      if (ordersTotalPagesEl) ordersTotalPagesEl.textContent = String(totalPages);
      if (ordersPrevBtn) ordersPrevBtn.disabled = state.ordersPage <= 1;
      if (ordersNextBtn) ordersNextBtn.disabled = state.ordersPage >= totalPages;
      if (!items.length) {
        ordersTable.innerHTML = '<tr><td colspan="8" class="px-4 py-6 text-center text-sm text-gray-400">暂无申请单</td></tr>';
        return;
      }
      const statusMap = { pending: "处理中", completed: "已完成", rejected: "已拒绝" };
      const typeMap = { apply: "领用", assign: "分配", return: "退回" };
      ordersTable.innerHTML = items
        .map((order) => {
          const applicant = order.applicant ? (order.applicant.real_name || order.applicant.username) : "-";
          const deptName = order.applicant && order.applicant.department
            ? order.applicant.department.name
            : "-";
          const itemDetails = Array.isArray(order.items)
            ? order.items
                .map((entry) => {
                  const itemName = entry.item ? entry.item.name : "";
                  const quantity = Number(entry.quantity || 0);
                  if (!itemName) return null;
                  return `${itemName} × ${quantity}`;
                })
                .filter(Boolean)
                .join("，")
            : "";
          const workflowId = order.workflow_id || "";
          const workflowTypeMap = {
            apply: "general-apply",
            assign: "general-assign",
            return: "general-return",
          };
          const workflowType = workflowTypeMap[order.order_type];
          const workflowUrl = workflowId && workflowType ? `/workflow/${workflowId}/${workflowType}` : "";
          const workflowLabel = workflowId || order.order_no || "-";
          const workflowCell = workflowUrl
            ? `<a href="${escapeHTML(workflowUrl)}" class="text-blue-600 hover:underline">${escapeHTML(workflowLabel)}</a>`
            : escapeHTML(workflowLabel);
          return `
            <tr>
              <td class="px-3 py-2 font-medium text-gray-900">${workflowCell}</td>
              <td class="px-3 py-2">${escapeHTML(typeMap[order.order_type] || order.order_type || "-")}</td>
              <td class="px-3 py-2">${escapeHTML(statusMap[order.status] || order.status || "-")}</td>
              <td class="px-3 py-2">${escapeHTML(applicant || "-")}</td>
              <td class="px-3 py-2">${escapeHTML(deptName || "-")}</td>
              <td class="px-3 py-2">${escapeHTML(itemDetails || "-")}</td>
              <td class="px-3 py-2">${escapeHTML(order.remark || "-")}</td>
              <td class="px-3 py-2">${escapeHTML(formatDate(order.created_at))}</td>
            </tr>
          `;
        })
        .join("");
    } catch (err) {
      ordersTable.innerHTML = '<tr><td colspan="8" class="px-4 py-6 text-center text-sm text-red-400">加载失败</td></tr>';
    }
  }

  async function saveItem() {
    if (!itemCategoryInput || !itemNameInput) return;
    let attributes;
    try {
      attributes = collectItemAttributes();
    } catch (err) {
      if (itemModalError) itemModalError.textContent = err.message;
      return;
    }
    const payload = {
      category: itemCategoryInput.value.trim(),
      name: itemNameInput.value.trim(),
      brand: itemBrandInput ? itemBrandInput.value.trim() : "",
      model: itemModelInput ? itemModelInput.value.trim() : "",
      unit: itemUnitInput ? itemUnitInput.value.trim() : "",
      description: itemDescInput ? itemDescInput.value.trim() : "",
      enabled: itemEnabledInput ? itemEnabledInput.checked : true,
      attributes,
    };
    if (!payload.category || !payload.name) {
      if (itemModalError) itemModalError.textContent = "分类和名称不能为空";
      return;
    }
    if (itemModalError) itemModalError.textContent = "";
    try {
      const url = state.editingId ? `/api/general-items/${state.editingId}` : "/api/general-items";
      const method = state.editingId ? "PUT" : "POST";
      const { data } = await fetchJSON(url, {
        method,
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || "保存失败");
      closeItemModal();
      await loadItems(1);
    } catch (err) {
      if (itemModalError) itemModalError.textContent = err.message || "保存失败";
    }
  }

  // ===== 维修/报废功能 =====
  function openRepairModal(itemId, itemName) {
    state.repairItemId = itemId;
    state.repairItemName = itemName || '';
    if (repairItemNameEl) repairItemNameEl.textContent = state.repairItemName;
    if (repairFaultDescInput) repairFaultDescInput.value = '';
    if (repairRemarkInput) repairRemarkInput.value = '';
    if (repairModalError) { repairModalError.textContent = ''; repairModalError.classList.add("hidden"); }
    if (repairModal) { repairModal.classList.remove("hidden"); repairModal.classList.add("flex"); }
  }

  function closeRepairModal() {
    if (repairModal) { repairModal.classList.add("hidden"); repairModal.classList.remove("flex"); }
    state.repairItemId = null;
    state.repairItemName = '';
  }

  async function submitRepair() {
    if (!state.repairItemId) return;
    const faultDesc = repairFaultDescInput ? repairFaultDescInput.value.trim() : '';
    if (!faultDesc) {
      if (repairModalError) { repairModalError.textContent = '请填写故障描述'; repairModalError.classList.remove("hidden"); }
      return;
    }
    if (repairModalError) { repairModalError.textContent = ''; repairModalError.classList.add("hidden"); }
    if (repairModalSubmit) repairModalSubmit.disabled = true;
    try {
      const { data } = await fetchJSON("/api/general-repairs", {
        method: "POST",
        body: JSON.stringify({
          item_id: state.repairItemId,
          fault_description: faultDesc,
          remark: repairRemarkInput ? repairRemarkInput.value.trim() : '',
        }),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || '提交失败');
      closeRepairModal();
      await loadItems(state.page);
    } catch (err) {
      if (repairModalError) { repairModalError.textContent = err.message || '提交失败'; repairModalError.classList.remove("hidden"); }
    } finally {
      if (repairModalSubmit) repairModalSubmit.disabled = false;
    }
  }

  async function openScrapModal(itemId, itemName) {
    state.scrapItemId = itemId;
    state.scrapItemName = itemName || '';
    if (scrapItemNameEl) scrapItemNameEl.textContent = state.scrapItemName;
    if (scrapReasonInput) scrapReasonInput.value = '';
    if (scrapQuantityInput) scrapQuantityInput.value = '1';
    if (scrapUnitChoices) { scrapUnitChoices.innerHTML = ''; scrapUnitChoices.classList.add('hidden'); }
    if (scrapModalError) { scrapModalError.textContent = ''; scrapModalError.classList.add("hidden"); }
    try {
      await ensureCategoryProfiles();
      const item = state.items.find((candidate) => String(candidate.id || candidate.ID) === String(itemId));
      const profile = state.categoryProfiles.get(item ? item.category : "") || {};
      if (profile.tracking_mode === "serial" && scrapUnitChoices) {
        const { data } = await fetchJSON(`/api/general-assets/${encodeURIComponent(itemId)}/units`);
        if (!data || data.code !== 0) throw new Error((data && data.message) || "加载序列号失败");
        const units = (Array.isArray(data.data) ? data.data : []).filter((unit) => unit.status === "in_stock");
        scrapUnitChoices.innerHTML = `<div class="font-medium text-sm">选择要报废的序列号</div>${units.map((unit) => `<label class="flex items-center gap-2 text-sm"><input type="checkbox" data-scrap-unit-id="${escapeHTML(unit.id)}" /><span>${escapeHTML(unit.serial_number || unit.unit_no || unit.id)}</span></label>`).join("") || '<span class="text-sm text-red-500">暂无库存中的序列号</span>'}`;
        scrapUnitChoices.classList.remove('hidden');
      }
    } catch (err) {
      if (scrapModalError) { scrapModalError.textContent = err.message || "加载资产明细失败"; scrapModalError.classList.remove("hidden"); }
    }
    if (scrapModal) { scrapModal.classList.remove("hidden"); scrapModal.classList.add("flex"); }
  }

  function closeScrapModal() {
    if (scrapModal) { scrapModal.classList.add("hidden"); scrapModal.classList.remove("flex"); }
    state.scrapItemId = null;
    state.scrapItemName = '';
  }

  async function submitScrap() {
    if (!state.scrapItemId) return;
    const quantity = scrapQuantityInput ? Number(scrapQuantityInput.value) : 0;
    const unitIDs = scrapUnitChoices ? Array.from(scrapUnitChoices.querySelectorAll("[data-scrap-unit-id]:checked")).map((input) => input.dataset.scrapUnitId) : [];
    if (!Number.isInteger(quantity) || quantity <= 0) {
      if (scrapModalError) { scrapModalError.textContent = '请填写有效报废数量'; scrapModalError.classList.remove("hidden"); }
      return;
    }
    if (scrapUnitChoices && !scrapUnitChoices.classList.contains("hidden") && unitIDs.length !== quantity) {
      if (scrapModalError) { scrapModalError.textContent = `请选择 ${quantity} 个序列号`; scrapModalError.classList.remove("hidden"); }
      return;
    }
    if (scrapModalError) { scrapModalError.textContent = ''; scrapModalError.classList.add("hidden"); }
    if (scrapModalSubmit) scrapModalSubmit.disabled = true;
    try {
      const { data } = await fetchJSON("/api/general-items/scrap-workflow", {
        method: "POST",
        body: JSON.stringify({
          item_id: state.scrapItemId,
          quantity,
          unit_ids: unitIDs,
          reason: scrapReasonInput ? scrapReasonInput.value.trim() : '',
        }),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || '报废失败');
      closeScrapModal();
      await modalAlert("报废流程已提交").catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      if (scrapModalError) { scrapModalError.textContent = err.message || '报废失败'; scrapModalError.classList.remove("hidden"); }
    } finally {
      if (scrapModalSubmit) scrapModalSubmit.disabled = false;
    }
  }

  if (addItemBtn) {
    if (canManage) {
      addItemBtn.classList.remove("hidden");
      addItemBtn.addEventListener("click", () => openItemModal());
    } else {
      addItemBtn.classList.add("hidden");
    }
  }
  if (generalAssignBtn) {
    if (canManage) {
      generalAssignBtn.classList.remove("hidden");
      generalAssignBtn.addEventListener("click", () => openAssignModal("manage"));
    } else {
      generalAssignBtn.classList.add("hidden");
    }
  }
  if (ordersSearchToggle && ordersSearchPanel) {
    ordersSearchToggle.addEventListener("click", () => {
      ordersSearchPanel.classList.toggle("hidden");
    });
  }
  ordersSearchBtn && ordersSearchBtn.addEventListener("click", () => loadOrders(1));
  if (ordersSearchReset) {
    ordersSearchReset.addEventListener("click", () => {
      if (ordersDeptInput) ordersDeptInput.value = "";
      if (ordersUserInput) ordersUserInput.value = "";
      if (ordersItemInput) ordersItemInput.value = "";
      if (ordersStartInput) ordersStartInput.value = "";
      if (ordersEndInput) ordersEndInput.value = "";
      loadOrders(1);
    });
  }
  generalAssignModalClose && generalAssignModalClose.addEventListener("click", () => toggleAssignModal(false));
  generalAssignModalCancel && generalAssignModalCancel.addEventListener("click", () => toggleAssignModal(false));
  generalAssignModalSubmit && generalAssignModalSubmit.addEventListener("click", submitAssignOrder);
  generalAssignTargetType && generalAssignTargetType.addEventListener("change", async () => {
    updateTargetFields();
    if (generalAssignTargetType.value === "it_asset" && !state.assignITAssets.length) {
      try { await searchAssignableITAssets(""); } catch (err) { showAssignError(err.message || "加载IT设备失败"); }
    }
  });
  generalAssignITSearch && generalAssignITSearch.addEventListener("input", debounce(async (event) => {
    try { await searchAssignableITAssets(event.target.value || ""); } catch (err) { showAssignError(err.message || "搜索IT设备失败"); }
  }, 300));
  generalAssignUserSearch && generalAssignUserSearch.addEventListener("input", (e) => {
    filterAssignUsers(e.target.value || "");
  });
  if (itemModalClose) itemModalClose.addEventListener("click", closeItemModal);
  if (itemModalCancel) itemModalCancel.addEventListener("click", closeItemModal);
  if (itemModalSave) itemModalSave.addEventListener("click", saveItem);
  if (itemModal) itemModal.addEventListener("click", (e) => { if (e.target === itemModal) closeItemModal(); });
  itemCategoryInput && itemCategoryInput.addEventListener("change", () => renderItemAttributeFields({}));

  generalReturnModalClose && generalReturnModalClose.addEventListener("click", () => toggleReturnModal(false));
  generalReturnModalCancel && generalReturnModalCancel.addEventListener("click", () => toggleReturnModal(false));
  generalReturnModalSubmit && generalReturnModalSubmit.addEventListener("click", submitReturnWorkflow);
  generalReturnModal && generalReturnModal.addEventListener("click", (event) => { if (event.target === generalReturnModal) toggleReturnModal(false); });

  if (repairModalClose) repairModalClose.addEventListener("click", closeRepairModal);
  if (repairModalCancel) repairModalCancel.addEventListener("click", closeRepairModal);
  if (repairModalSubmit) repairModalSubmit.addEventListener("click", submitRepair);
  if (repairModal) repairModal.addEventListener("click", (e) => { if (e.target === repairModal) closeRepairModal(); });

  if (scrapModalClose) scrapModalClose.addEventListener("click", closeScrapModal);
  if (scrapModalCancel) scrapModalCancel.addEventListener("click", closeScrapModal);
  if (scrapModalSubmit) scrapModalSubmit.addEventListener("click", submitScrap);
  if (scrapModal) scrapModal.addEventListener("click", (e) => { if (e.target === scrapModal) closeScrapModal(); });

  keywordInput && keywordInput.addEventListener("input", debounce(() => loadItems(1), 300));
  categoryInput && categoryInput.addEventListener("change", () => loadItems(1));
  enabledSelect && enabledSelect.addEventListener("change", () => loadItems(1));
  resetBtn && resetBtn.addEventListener("click", () => {
    if (keywordInput) keywordInput.value = "";
    if (categoryInput) categoryInput.value = "";
    if (enabledSelect) enabledSelect.value = "";
    loadItems(1);
  });
  prevBtn && prevBtn.addEventListener("click", () => { if (state.page > 1) loadItems(state.page - 1); });
  nextBtn && nextBtn.addEventListener("click", () => {
    const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
    if (state.page < totalPages) loadItems(state.page + 1);
  });
  pageSizeSelect && pageSizeSelect.addEventListener("change", () => {
    state.pageSize = parseInt(pageSizeSelect.value, 10) || 50;
    loadItems(1);
  });
  gotoPageBtn && gotoPageBtn.addEventListener("click", () => {
    const page = parseInt(gotoPageInput.value, 10);
    if (page && page > 0) {
      const totalPages = Math.max(1, Math.ceil(state.total / state.pageSize));
      if (page <= totalPages) {
        loadItems(page);
      }
    }
  });
  gotoPageInput && gotoPageInput.addEventListener("keypress", (e) => {
    if (e.key === "Enter") {
      gotoPageBtn && gotoPageBtn.click();
    }
  });
  // Select all functionality
  selectAllCheckbox && selectAllCheckbox.addEventListener("change", () => {
    const isChecked = selectAllCheckbox.checked;
    tableBody.querySelectorAll("[data-select-item]").forEach((checkbox) => {
      const itemId = checkbox.dataset.selectItem || "";
      const input = tableBody.querySelector(`[data-qty-input="${itemId}"]`);
      checkbox.checked = isChecked;
      if (isChecked && input) {
        let qty = parseInt(input.value, 10) || 0;
        if (qty <= 0) {
          qty = 1;
          input.value = "1";
        }
        syncSelection(itemId, qty, true);
      } else {
        syncSelection(itemId, 0, false);
        if (input) input.value = "0";
      }
    });
  });
  exportBtn && exportBtn.addEventListener("click", () => {
    // Export functionality - similar to asset management export
    const params = new URLSearchParams();
    const keyword = keywordInput ? keywordInput.value.trim() : "";
    const category = categoryInput ? categoryInput.value.trim() : "";
    const enabled = enabledSelect ? enabledSelect.value : "";
    if (keyword) params.set("keyword", keyword);
    if (category) params.set("category", category);
    if (enabled) params.set("enabled", enabled);
    window.open(`/api/general-items/export?${params.toString()}`, '_blank');
  });
  createApplyBtn && createApplyBtn.addEventListener("click", () => openAssignModal("self"));
  createReturnBtn && createReturnBtn.addEventListener("click", openReturnModal);

  orderTypeSelect && orderTypeSelect.addEventListener("change", () => loadOrders(1));
  orderStatusSelect && orderStatusSelect.addEventListener("change", () => loadOrders(1));
  ordersPrevBtn && ordersPrevBtn.addEventListener("click", () => { if (state.ordersPage > 1) loadOrders(state.ordersPage - 1); });
  ordersNextBtn && ordersNextBtn.addEventListener("click", () => {
    const totalPages = Math.max(1, Math.ceil(state.ordersTotal / state.ordersPageSize));
    if (state.ordersPage < totalPages) loadOrders(state.ordersPage + 1);
  });
  ordersGotoPageBtn && ordersGotoPageBtn.addEventListener("click", () => {
    const page = parseInt(ordersGotoPageInput.value, 10);
    if (page && page > 0) {
      const totalPages = Math.max(1, Math.ceil(state.ordersTotal / state.ordersPageSize));
      if (page <= totalPages) {
        loadOrders(page);
      }
    }
  });
  ordersGotoPageInput && ordersGotoPageInput.addEventListener("keypress", (e) => {
    if (e.key === "Enter") {
      ordersGotoPageBtn && ordersGotoPageBtn.click();
    }
  });

  updateSelectedCount();
  Promise.all([loadHoldings(), ensureCategoryProfiles().catch(() => {})]).then(() => loadItems(1));
  loadOrders(1);
}
