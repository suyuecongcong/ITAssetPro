// 资产列表页初始化


function initAssetsListPage() {
  const container = qs("#assetListPage");
  if (!container) return;

  // 复用维修/扩容/归还/处置/转移的交互逻辑（按钮与弹窗都在资产列表页中）
  // initRepairsPage 在员工视图下不会依赖维修列表，直接为按钮绑定事件
  initRepairsPage();

  const currentRole = getCurrentRole();
  const currentRoles = getCurrentRoles();
  const currentUserId = getCurrentUserId();
  const bodyDataset = document.body.dataset || {};
  const flagTrue = (v) => String(v || "").trim().toLowerCase() === "true";
  const canViewAssetAnomalies = flagTrue(bodyDataset.canViewAssetAnomalies);

  const isAssignRole = (() => {
    if (flagTrue(bodyDataset.canAssign)) return true;
    if (bodyDataset.canAssign) return false;
    return (
      (currentRoles && currentRoles.some((r) => ASSIGN_ROLES.has(r))) ||
      ASSIGN_ROLES.has(currentRole)
    );
  })();

  const canEditAsset = (() => {
    if (bodyDataset.canEditAsset != null && bodyDataset.canEditAsset !== "") {
      return flagTrue(bodyDataset.canEditAsset);
    }
    return currentRole === "admin";
  })();

  const canDeleteAsset = (() => {
    if (bodyDataset.canDeleteAsset != null && bodyDataset.canDeleteAsset !== "") {
      return flagTrue(bodyDataset.canDeleteAsset);
    }
    return currentRole === "admin";
  })();

  const canExportData = (() => {
    if (bodyDataset.canExport) return flagTrue(bodyDataset.canExport);
    return DATA_MANAGE_ROLES.has(currentRole) ||
      (currentRoles && currentRoles.some((r) => DATA_MANAGE_ROLES.has(r)));
  })();

  const canImportData = (() => {
    if (bodyDataset.canImport) return flagTrue(bodyDataset.canImport);
    return !NO_IMPORT_ROLES.has(currentRole);
  })();

  const printLabelsBtn = qs("#btnPrintLabels");
  const keywordInput = qs("#filterKeyword");
  const statusSelect = qs("#filterStatus");
  const categoryInput = qs("#filterCategory");
  const deptInput = qs("#filterResponsibleDepartment");
  const warrantySelect = qs("#filterWarranty");
  const filterResetBtn = qs("#filterReset");
  const anomalyOnlyToggle = qs("#filterAnomalyOnly");
  const columnFilterInputs = qsa("[data-asset-filter]", container);
  const tableBody = qs("#assetTableBody");
  const selectAllCheckbox = qs("#assetSelectAll");
  const selectedCountBadge = document.createElement("span");
  selectedCountBadge.className = "inline-flex items-center px-2 py-1 rounded-full text-xs bg-amber-100 text-amber-700";
  selectedCountBadge.textContent = "已选 0";
  if (printLabelsBtn) {
    printLabelsBtn.appendChild(selectedCountBadge);
  }
  let selectedIds = new Set();
  const totalSpan = qs("#assetTotal");
  const pageSpan = qs("#currentPage");
  const prevBtn = qs("#prevPage");
  const nextBtn = qs("#nextPage");
  const totalPagesSpan = qs("#totalPages");
  const totalPagesDisplay = qs("#totalPagesDisplay");
  const pageSizeSelect = qs("#pageSizeSelect");
  const gotoPageInput = qs("#gotoPageInput");
  const gotoPageBtn = qs("#gotoPageBtn");
  const exportTemplateBtn = qs("#btnExportTemplate");
  const exportDataBtn = qs("#btnExportData");
  const printPreviewModal = qs("#printPreviewModal");
  const printPreviewClose = qs("#printPreviewClose");
  const printPreviewCloseFooter = qs("#printPreviewCloseFooter");
  const printPreviewLoading = qs("#printPreviewLoading");
  const printPreviewError = qs("#printPreviewError");
  const printPreviewFrameWrap = qs("#printPreviewFrameWrap");
  const printPreviewFrame = qs("#printPreviewFrame");
  const printPreviewDownload = qs("#printPreviewDownload");
  const assetRowTemplate = qs("#assetRowTemplate");
  const assetContextMenu = qs("#assetContextMenu");
  const assetContextEdit = qs("#assetContextEdit");
  const assetContextDelete = qs("#assetContextDelete");

  const exportFieldsModal = qs("#exportFieldsModal");
  const exportFieldsModalCloseBtn = qs("#exportFieldsModalClose");
  const exportFieldsCancelBtn = qs("#exportFieldsCancel");
  const exportFieldsConfirmBtn = qs("#exportFieldsConfirm");
  const exportFieldsList = qs("#exportFieldsList");
  const exportFieldsModalError = qs("#exportFieldsModalError");
  const exportFieldsSelectAllBtn = qs("#exportFieldsSelectAll");
  const exportFieldsSelectNoneBtn = qs("#exportFieldsSelectNone");
  const exportFieldsResetDefaultBtn = qs("#exportFieldsResetDefault");
  const exportFieldRowTemplate = qs("#exportFieldRowTemplate");

  const EXPORT_FIELDS_DEFAULT = [
    { key: "asset_no", label: "资产编号" },
    { key: "model", label: "型号" },
    { key: "category", label: "类别" },
    { key: "sn", label: "序列号" },
    { key: "brand", label: "品牌" },
    { key: "status", label: "状态" },
    { key: "ownership", label: "资产归属" },
    { key: "responsible", label: "责任人" },
    { key: "department", label: "领用部门" },
    { key: "location", label: "存放位置" },
    { key: "cpu", label: "CPU" },
    { key: "memory", label: "内存" },
    { key: "storage", label: "存储" },
    { key: "gpu", label: "显卡" },
    { key: "contract_no", label: "合同编号" },
    { key: "supplier", label: "供应商" },
    { key: "warranty_years", label: "保修年限" },
    { key: "warranty_end", label: "保修到期" },
    { key: "purchase_request_no", label: "采购申请单" },
    { key: "finance_asset_no", label: "财务资产编号" },
    { key: "original_value", label: "原值" },
    { key: "net_value", label: "净值" },
    { key: "invoice_no", label: "发票号" },
  ];

  // 附加可选导出字段：默认不勾选（勾选后导出的文件不支持直接回导）
  const EXPORT_FIELDS_EXTRA = [
    { key: "asset_level", label: "资产等级" },
    { key: "purchase_price", label: "单价" },
  ];
  const EXPORT_FIELDS_ALL = [...EXPORT_FIELDS_DEFAULT, ...EXPORT_FIELDS_EXTRA];

  const exportFieldsState = {
    fields: [
      ...EXPORT_FIELDS_DEFAULT.map((f) => ({ ...f, selected: true })),
      ...EXPORT_FIELDS_EXTRA.map((f) => ({ ...f, selected: false })),
    ],
    draggingKey: null,
  };
  const importBtn = qs("#btnImport");
  const importFileInput = qs("#assetImportInput");
  const importPanel = qs("#importResultPanel");
  const importAlert = qs("#importAlert");
  const importSuccessSpan = qs("#importSuccessCount");
  const importFailSpan = qs("#importFailCount");
  const importErrorTableBody = qs("#importErrorTableBody");
  const downloadErrorsBtn = qs("#btnDownloadImportErrors");
  const importModal = qs("#importModal");
  const importModalSelectBtn = qs("#importModalSelect");
  const importModalCancelBtn = qs("#importModalCancel");
  const importModalCloseBtn = qs("#importModalClose");
  const importModalStatus = qs("#importModalStatus");
  const importModalConfirmBtn = qs("#importModalConfirm");
  const importModalResult = qs("#importModalResult");
  const importModalResultSuccess = qs("#importModalResultSuccess");
  const importModalResultFail = qs("#importModalResultFail");
  const importModalResultList = qs("#importModalResultList");
  const importModalDownloadBtn = qs("#importModalDownload");
  const importHeaderPreview = qs("#importHeaderPreview");
  const importHeaderCells = qs("#importHeaderCells");
  let importModalTimer;

  const assignModal = qs("#assignModal");
  const assignSelectedBtn = qs("#assignSelectedBtn");
  const assignModalCloseBtn = qs("#assignModalClose");
  const assignModalCancelBtn = qs("#assignModalCancel");
  const assignModalSubmitBtn = qs("#assignModalSubmit");
  const assignAssetSummary = qs("#assignAssetSummary");
  const assignUserSelect = qs("#assignUserSelect");
  const assignUserList = qs("#assignUserList");
  const assignUserSearchInput = qs("#assignUserSearch");
  const assignUserSearchBtn = qs("#assignUserSearchBtn");
  const assignDeptSelect = qs("#assignDeptSelect") || qs("#assignDeptSelectRepairs");
  const assignLocationInput = qs("#assignLocationInput") || qs("#assignLocationInputRepairs");
  const assignRemarkInput = qs("#assignRemarkInput") || qs("#assignRemarkInputRepairs");
  const assignModalError = qs("#assignModalError") || qs("#assignModalErrorRepairs");
  const assignOwnershipSelect = qs("#assignOwnershipSelect");

  // Templates
  const assignUserEmptyTemplate = qs("#tpl-assign-user-empty");
  const assignUserSimpleEmptyTemplate = qs("#tpl-assign-user-simple-empty");
  const assignUserSimpleItemTemplate = qs("#tpl-assign-user-simple-item");
  const assignUserMinimalItemTemplate = qs("#tpl-assign-user-minimal-item");
  const assignUserItemTemplate = qs("#tpl-assign-user-item");

  const pendingReturnSection = qs("#pendingReturnSection") || qs("#repairsReturnSection");
  const pendingReturnCard = qs("#pendingReturnCard") || qs("#repairsReturnCard");
  const pendingReturnList = qs("#pendingReturnList") || qs("#repairsReturnList");
  const pendingReturnEmpty = qs("#pendingReturnEmpty") || qs("#repairsReturnEmpty");
  const pendingReturnItemTemplate = qs("#pendingReturnItemTemplate");
  const returnModalSummary = qs("#returnModalAssetSummary");
  const shouldShowPendingReturn = Boolean(
    pendingReturnSection && RETURN_APPROVE_ROLES.has(currentRole)
  );

  const editAssetModal = qs("#editAssetModal");
  const editAssetModalCloseBtn = qs("#editAssetModalClose");
  const editAssetCancelBtn = qs("#editAssetCancel");
  const editAssetSubmitBtn = qs("#editAssetSubmit");
  const editAssetError = qs("#editAssetError");
  const editAssetSummary = qs("#editAssetSummary");

  const editAssetAssetNo = qs("#editAssetAssetNo");
  const editAssetCategory = qs("#editAssetCategory");
  const editAssetStatus = qs("#editAssetStatus");
  const editAssetModel = qs("#editAssetModel");
  const editAssetBrand = qs("#editAssetBrand");
  const editAssetSN = qs("#editAssetSN");
  const editAssetLocation = qs("#editAssetLocation");
  const editAssetOwnership = qs("#editAssetOwnership");
  const editAssetResponsibleUserInput = qs("#editAssetResponsibleUserInput");
  const editAssetResponsibleUserCandidates = qs("#editAssetResponsibleUserCandidates");
  const editAssetResponsibleUser = qs("#editAssetResponsibleUser");
  const editAssetResponsibleDepartment = qs("#editAssetResponsibleDepartment");

  const editAssetCPU = qs("#editAssetCPU");
  const editAssetMemory = qs("#editAssetMemory");
  const editAssetStorage = qs("#editAssetStorage");
  const editAssetGPU = qs("#editAssetGPU");

  const editAssetContractNo = qs("#editAssetContractNo");
  const editAssetSupplier = qs("#editAssetSupplier");
  const editAssetWarrantyYears = qs("#editAssetWarrantyYears");
  const editAssetWarrantyEndDate = qs("#editAssetWarrantyEndDate");
  const editAssetPurchaseRequestNo = qs("#editAssetPurchaseRequestNo");
  const editAssetFinanceAssetNo = qs("#editAssetFinanceAssetNo");
  const editAssetOriginalValue = qs("#editAssetOriginalValue");
  const editAssetNetValue = qs("#editAssetNetValue");
  const editAssetDepreciationYears = qs("#editAssetDepreciationYears");
  const editAssetInvoiceNo = qs("#editAssetInvoiceNo");
  const editAssetInboundDate = qs("#editAssetInboundDate");

  const editAssetState = {
    assetId: null,
    asset: null,
    loading: false,
    responsibleUserCandidates: [],
  };

  if (assignSelectedBtn) {
    assignSelectedBtn.classList.toggle("hidden", !isAssignRole);
  }
  if (exportTemplateBtn) {
    exportTemplateBtn.classList.toggle("hidden", !canExportData);
  }
  if (exportDataBtn) {
    exportDataBtn.classList.toggle("hidden", !canExportData);
  }
  if (importBtn) {
    importBtn.classList.toggle("hidden", !canImportData);
  }

  function showEditAssetError(message) {
    if (!editAssetError) return;
    if (!message) {
      editAssetError.textContent = "";
      editAssetError.classList.add("hidden");
      return;
    }
    editAssetError.textContent = message;
    editAssetError.classList.remove("hidden");
  }

  function toggleEditAssetModal(show) {
    if (!editAssetModal) return;
    if (show) {
      editAssetModal.classList.remove("hidden");
      editAssetModal.classList.add("flex");
    } else {
      editAssetModal.classList.add("hidden");
      editAssetModal.classList.remove("flex");
      editAssetState.assetId = null;
      editAssetState.asset = null;
      editAssetState.loading = false;
      showEditAssetError("");
    }
  }

  function showExportFieldsError(message) {
    if (!exportFieldsModalError) return;
    if (!message) {
      exportFieldsModalError.textContent = "";
      exportFieldsModalError.classList.add("hidden");
      return;
    }
    exportFieldsModalError.textContent = message;
    exportFieldsModalError.classList.remove("hidden");
  }

  function toggleExportFieldsModal(show) {
    if (!exportFieldsModal) return;
    if (show) {
      exportFieldsModal.classList.remove("hidden");
      exportFieldsModal.classList.add("flex");
    } else {
      exportFieldsModal.classList.add("hidden");
      exportFieldsModal.classList.remove("flex");
      exportFieldsState.draggingKey = null;
      showExportFieldsError("");
    }
  }

  function persistExportFieldsState() {
    try {
      const payload = {
        fields: exportFieldsState.fields.map((f) => ({
          key: f.key,
          selected: Boolean(f.selected),
        })),
      };
      window.localStorage.setItem("itassetpro.export_fields", JSON.stringify(payload));
    } catch (_) {
      // ignore
    }
  }

  function loadExportFieldsState() {
    try {
      const raw = window.localStorage.getItem("itassetpro.export_fields");
      if (!raw) return;
      const parsed = JSON.parse(raw);
      const saved = Array.isArray(parsed && parsed.fields) ? parsed.fields : [];
      if (!saved.length) return;
      const map = new Map(saved.map((f) => [String(f.key), Boolean(f.selected)]));
      const ordered = [];
      saved.forEach((f) => {
        const key = String(f.key);
        const def = EXPORT_FIELDS_ALL.find((d) => d.key === key);
        if (def) {
          ordered.push({ ...def, selected: map.get(key) });
        }
      });
      EXPORT_FIELDS_DEFAULT.forEach((def) => {
        if (!map.has(def.key)) {
          ordered.push({ ...def, selected: true });
        }
      });
      EXPORT_FIELDS_EXTRA.forEach((def) => {
        if (!map.has(def.key)) {
          ordered.push({ ...def, selected: false });
        }
      });
      exportFieldsState.fields = ordered;
    } catch (_) {
      // ignore
    }
  }

  function renderExportFieldsList() {
    if (!exportFieldsList || !exportFieldRowTemplate || !exportFieldRowTemplate.content) return;
    const frag = document.createDocumentFragment();
    exportFieldsState.fields.forEach((f, idx) => {
      const clone = exportFieldRowTemplate.content.firstElementChild.cloneNode(true);
      const row = clone.closest("[data-export-field-row]");
      if (row) {
        row.dataset.exportFieldRow = f.key;
        row.dataset.exportFieldIndex = idx;
      }
      const checkbox = clone.querySelector("[data-export-field-check]");
      if (checkbox) {
        checkbox.dataset.exportFieldCheck = f.key;
        checkbox.checked = Boolean(f.selected);
      }
      const labelEl = clone.querySelector('[data-field="label"]');
      if (labelEl) labelEl.textContent = f.label;
      frag.appendChild(clone);
    });
    exportFieldsList.innerHTML = "";
    exportFieldsList.appendChild(frag);
  }

  function reorderExportFields(dragKey, dropKey, insertAfter = false) {
    if (!dragKey || !dropKey || dragKey === dropKey) return;
    const list = exportFieldsState.fields.slice();
    const fromIdx = list.findIndex((f) => f.key === dragKey);
    const toIdxRaw = list.findIndex((f) => f.key === dropKey);
    if (fromIdx < 0 || toIdxRaw < 0) return;

    const [moved] = list.splice(fromIdx, 1);
    let toIdx = toIdxRaw;
    if (fromIdx < toIdx) {
      toIdx -= 1;
    }
    if (insertAfter) {
      toIdx += 1;
    }
    toIdx = Math.max(0, Math.min(toIdx, list.length));

    list.splice(toIdx, 0, moved);
    exportFieldsState.fields = list;
    persistExportFieldsState();
    renderExportFieldsList();
  }

  function getSelectedExportFieldKeys() {
    return exportFieldsState.fields.filter((f) => f.selected).map((f) => f.key);
  }

  function dateToInputValue(value) {
    if (!value) return "";
    const d = value instanceof Date ? value : new Date(value);
    if (Number.isNaN(d.getTime())) return "";
    return d.toISOString().slice(0, 10);
  }

  function resolveOptionId(item) {
    if (!item) return "";
    return String(item.id_str || item.user_id_str || item.dept_id_str || item.id || "").trim();
  }

  function getAssetResponsibleUserId(asset) {
    if (!asset) return "";
    const responsibleUser = asset.responsible_user || {};
    return String(
      asset.responsible_user_id_str ||
      responsibleUser.id_str ||
      asset.responsible_user_id ||
      responsibleUser.id ||
      "",
    ).trim();
  }

  function getAssignableUserDisplayText(item) {
    if (!item) return "";
    const name = item.real_name || item.name || item.username || `用户${resolveOptionId(item)}`;
    const username = item.username ? ` (@${item.username})` : "";
    return `${name}${username}`;
  }

  function findAssignableUserById(userId) {
    const target = String(userId || "").trim();
    if (!target || !Array.isArray(assignState.users)) return null;
    return assignState.users.find((user) => resolveOptionId(user) === target) || null;
  }

  function findAssignableUserByInput(value) {
    const target = String(value || "").trim().toLowerCase();
    if (!target) return null;
    if (!Array.isArray(editAssetState.responsibleUserCandidates)) return null;
    const exact = editAssetState.responsibleUserCandidates.find((item) => item.text.toLowerCase() === target);
    if (exact) {
      return findAssignableUserById(exact.id);
    }
    const usernameExact = editAssetState.responsibleUserCandidates.find((item) => item.username && item.username === target);
    if (usernameExact) {
      return findAssignableUserById(usernameExact.id);
    }
    const nameExact = editAssetState.responsibleUserCandidates.find((item) => item.realName && item.realName === target);
    if (nameExact) {
      return findAssignableUserById(nameExact.id);
    }
    return null;
  }

  function setEditAssetSelectOptions() {
    if (editAssetResponsibleUserCandidates) {
      editAssetState.responsibleUserCandidates = (assignState.users || [])
        .map((item) => {
          const id = resolveOptionId(item);
          const text = getAssignableUserDisplayText(item);
          return {
            id,
            text,
            username: String(item.username || "").trim().toLowerCase(),
            realName: String(item.real_name || item.name || "").trim().toLowerCase(),
          };
        })
        .filter((item) => Boolean(item.id) && Boolean(item.text));
      const options = editAssetState.responsibleUserCandidates
        .map((item) => `<option value="${escapeHTML(item.text)}"></option>`)
        .join("");
      editAssetResponsibleUserCandidates.innerHTML = options;
    }
    if (editAssetResponsibleDepartment) {
      renderAssignSelectOptions(
        editAssetResponsibleDepartment,
        assignState.departments,
        (item) => item.name || item.code || `部门${resolveOptionId(item)}`,
      );
    }
  }

  function setEditAssetForm(asset) {
    if (!asset) return;
    const assetIdStr = asset._id || asset.id_str || asset.id;
    if (editAssetSummary) {
      editAssetSummary.textContent = `${asset.asset_no || assetIdStr} · ${asset.name || "资产"}`;
    }
    if (editAssetAssetNo) editAssetAssetNo.value = asset.asset_no || "";
    if (editAssetCategory) editAssetCategory.value = asset.category || "";
    if (editAssetStatus) editAssetStatus.value = asset.status || "";
    if (editAssetModel) editAssetModel.value = asset.model || "";
    if (editAssetBrand) editAssetBrand.value = asset.brand || "";
    if (editAssetSN) editAssetSN.value = asset.sn || "";
    renderAssignLocationOptions(editAssetLocation, asset.location || "");
    if (editAssetOwnership) editAssetOwnership.value = asset.ownership || "public";
    if (editAssetResponsibleUser) {
      editAssetResponsibleUser.value = getAssetResponsibleUserId(asset);
    }
    if (editAssetResponsibleUserInput) {
      const responsibleUser = asset.responsible_user || {};
      const responsibleUserId = getAssetResponsibleUserId(asset);
      const matchedUser = findAssignableUserById(responsibleUserId);
      if (matchedUser) {
        editAssetResponsibleUserInput.value = getAssignableUserDisplayText(matchedUser);
      } else {
        editAssetResponsibleUserInput.value = responsibleUser.real_name || responsibleUser.name || responsibleUser.username || "";
      }
    }
    if (editAssetResponsibleDepartment) {
      const responsibleDepartment = asset.responsible_department || {};
      editAssetResponsibleDepartment.value = String(
        asset.responsible_department_id || responsibleDepartment.id_str || responsibleDepartment.id || "",
      ).trim();
    }

    const specs = asset.specifications || {};
    if (editAssetCPU) editAssetCPU.value = specs.cpu || "";
    if (editAssetMemory) editAssetMemory.value = specs.memory || "";
    if (editAssetStorage) editAssetStorage.value = specs.storage || "";
    if (editAssetGPU) editAssetGPU.value = specs.gpu || "";

    if (editAssetContractNo) editAssetContractNo.value = asset.contract_no || "";
    if (editAssetSupplier) editAssetSupplier.value = asset.supplier || "";
    if (editAssetWarrantyYears) {
      editAssetWarrantyYears.value = asset.warranty_years != null ? String(asset.warranty_years) : "";
    }
    if (editAssetWarrantyEndDate) {
      let end = asset.warranty_end_date;
      if (!end && asset.created_at && Number(asset.warranty_years) > 0) {
        const base = new Date(asset.created_at);
        if (!Number.isNaN(base.getTime())) {
          base.setFullYear(base.getFullYear() + Number(asset.warranty_years));
          end = base;
        }
      }
      editAssetWarrantyEndDate.value = dateToInputValue(end);
    }
    if (editAssetPurchaseRequestNo) editAssetPurchaseRequestNo.value = asset.purchase_request_no || "";
    if (editAssetFinanceAssetNo) editAssetFinanceAssetNo.value = asset.finance_asset_no || "";
    if (editAssetOriginalValue) {
      editAssetOriginalValue.value = asset.original_value != null ? String(asset.original_value) : "";
    }
    if (editAssetNetValue) {
      editAssetNetValue.value = asset.net_value != null ? String(asset.net_value) : "";
    }
    if (editAssetDepreciationYears) {
      editAssetDepreciationYears.value = asset.depreciation_years != null ? String(asset.depreciation_years) : "";
    }
    if (editAssetInvoiceNo) {
      editAssetInvoiceNo.value = asset.invoice_no || "";
    }
    if (editAssetInboundDate) {
      editAssetInboundDate.value = dateToInputValue(asset.inbound_date);
    }
  }

  async function openEditAssetModal(asset) {
    if (!canEditAsset) return;
    if (!asset) return;
    const assetIdStr = asset._id || asset.id_str || asset.id;
    if (!assetIdStr) return;
    try {
      await ensureAssignableOptions();
      setEditAssetSelectOptions();
    } catch (_) {
      // ignore option loading errors in edit modal
    }
    editAssetState.assetId = assetIdStr;
    editAssetState.asset = asset;
    setEditAssetForm(asset);
    showEditAssetError("");
    toggleEditAssetModal(true);
    if (editAssetModel) editAssetModel.focus();
  }

  function buildEditAssetPayload() {
    const payload = {};
    const assetNo = editAssetAssetNo ? editAssetAssetNo.value.trim() : "";
    const category = editAssetCategory ? editAssetCategory.value.trim() : "";
    const status = editAssetStatus ? editAssetStatus.value.trim() : "";
    const modelVal = editAssetModel ? editAssetModel.value.trim() : "";
    const brandVal = editAssetBrand ? editAssetBrand.value.trim() : "";
    const snVal = editAssetSN ? editAssetSN.value.trim() : "";
    const locationVal = editAssetLocation ? editAssetLocation.value.trim() : "";
    const ownershipVal = editAssetOwnership ? editAssetOwnership.value.trim() : "";
    const responsibleUserIdVal = editAssetResponsibleUser ? editAssetResponsibleUser.value.trim() : "";
    const responsibleDepartmentIdVal = editAssetResponsibleDepartment ? editAssetResponsibleDepartment.value.trim() : "";
    const responsibleUserInputVal = editAssetResponsibleUserInput ? editAssetResponsibleUserInput.value.trim() : "";
    const originalResponsibleUserIdVal = getAssetResponsibleUserId(editAssetState.asset);

    if (responsibleUserInputVal && !responsibleUserIdVal) {
      throw new Error("责任人请输入后从候选列表中选择");
    }

    if (assetNo) payload.asset_no = assetNo;
    if (category) payload.category = category;
    if (status) payload.status = status;
    if (modelVal) payload.model = modelVal;
    if (brandVal) payload.brand = brandVal;
    if (snVal) payload.sn = snVal;
    if (locationVal) payload.location = locationVal;
    if (ownershipVal) payload.ownership = ownershipVal;
    if (responsibleUserIdVal && responsibleUserIdVal !== originalResponsibleUserIdVal) {
      payload.responsible_user_id = responsibleUserIdVal;
    }
    if (responsibleDepartmentIdVal) payload.responsible_department_id = responsibleDepartmentIdVal;

    const contractNo = editAssetContractNo ? editAssetContractNo.value.trim() : "";
    const supplier = editAssetSupplier ? editAssetSupplier.value.trim() : "";
    const purchaseRequestNo = editAssetPurchaseRequestNo ? editAssetPurchaseRequestNo.value.trim() : "";
    const financeAssetNo = editAssetFinanceAssetNo ? editAssetFinanceAssetNo.value.trim() : "";
    if (contractNo) payload.contract_no = contractNo;
    if (supplier) payload.supplier = supplier;
    if (purchaseRequestNo) payload.purchase_request_no = purchaseRequestNo;
    if (financeAssetNo) payload.finance_asset_no = financeAssetNo;

    const warrantyYearsRaw = editAssetWarrantyYears ? editAssetWarrantyYears.value : "";
    if (warrantyYearsRaw !== "") {
      const years = Number(warrantyYearsRaw);
      if (!Number.isFinite(years) || years < 0) {
        throw new Error("保修年限必须是非负数字");
      }
      payload.warranty_years = Math.floor(years);
    }

    const warrantyEnd = editAssetWarrantyEndDate ? editAssetWarrantyEndDate.value.trim() : "";
    if (warrantyEnd) {
      payload.warranty_end_date = warrantyEnd;
    }

    const originalRaw = editAssetOriginalValue ? editAssetOriginalValue.value : "";
    if (originalRaw !== "") {
      const v = Number(originalRaw);
      if (!Number.isFinite(v) || v < 0) {
        throw new Error("原值必须是非负数字");
      }
      payload.original_value = v;
    }

    const netRaw = editAssetNetValue ? editAssetNetValue.value : "";
    if (netRaw !== "") {
      const v = Number(netRaw);
      if (!Number.isFinite(v) || v < 0) {
        throw new Error("净值必须是非负数字");
      }
      payload.net_value = v;
    }

    const depRaw = editAssetDepreciationYears ? editAssetDepreciationYears.value : "";
    if (depRaw !== "") {
      const v = Number(depRaw);
      if (!Number.isFinite(v) || v < 0) {
        throw new Error("折旧年限必须是非负数字");
      }
      payload.depreciation_years = Math.floor(v);
    }

    const invoiceNo = editAssetInvoiceNo ? editAssetInvoiceNo.value.trim() : "";
    if (invoiceNo) payload.invoice_no = invoiceNo;

    const inboundDate = editAssetInboundDate ? editAssetInboundDate.value.trim() : "";
    if (inboundDate) payload.inbound_date = inboundDate;

    const cpu = editAssetCPU ? editAssetCPU.value.trim() : "";
    const memory = editAssetMemory ? editAssetMemory.value.trim() : "";
    const storage = editAssetStorage ? editAssetStorage.value.trim() : "";
    const gpu = editAssetGPU ? editAssetGPU.value.trim() : "";

    const baseSpecs = (editAssetState.asset && editAssetState.asset.specifications) || {};
    const specs = {
      ...baseSpecs,
      cpu: cpu || baseSpecs.cpu || "",
      memory: memory || baseSpecs.memory || "",
      storage: storage || baseSpecs.storage || "",
      gpu: gpu || baseSpecs.gpu || "",
    };
    payload.specifications = specs;

    return payload;
  }

  async function submitEditAsset() {
    if (!canEditAsset) return;
    if (!editAssetState.assetId) {
      showEditAssetError("未找到资产信息");
      return;
    }
    let payload;
    try {
      payload = buildEditAssetPayload();
    } catch (err) {
      showEditAssetError(err.message || "参数校验失败");
      return;
    }
    editAssetSubmitBtn && (editAssetSubmitBtn.disabled = true);
    editAssetSubmitBtn && (editAssetSubmitBtn.textContent = "保存中...");
    showEditAssetError("");
    try {
      const { data } = await fetchJSON(`/api/assets/${editAssetState.assetId}`, {
        method: "PUT",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "保存失败");
      }
      modalAlert("资产已更新").catch(() => {});
      toggleEditAssetModal(false);
      loadAssets();
    } catch (err) {
      showEditAssetError(err.message || "保存失败");
    } finally {
      editAssetSubmitBtn && (editAssetSubmitBtn.disabled = false);
      editAssetSubmitBtn && (editAssetSubmitBtn.textContent = "保存修改");
    }
  }

  if (editAssetModalCloseBtn) {
    editAssetModalCloseBtn.addEventListener("click", () => toggleEditAssetModal(false));
  }
  if (editAssetCancelBtn) {
    editAssetCancelBtn.addEventListener("click", () => toggleEditAssetModal(false));
  }
  if (editAssetModal) {
    editAssetModal.addEventListener("click", (event) => {
      if (event.target === editAssetModal) {
        toggleEditAssetModal(false);
      }
    });
  }
  if (editAssetSubmitBtn) {
    editAssetSubmitBtn.addEventListener("click", submitEditAsset);
  }

  const assetCache = new Map();

  // 从 URL 预填筛选（支持 dashboard 点击跳转）
  const urlParams = new URLSearchParams(window.location.search || "");
  const ASSET_FIELD_FILTER_KEYS = [
    "asset_no",
    "model",
    "category_keyword",
    "sn",
    "brand",
    "responsible",
    "department",
    "location",
    "ownership",
    "cpu",
    "memory",
    "storage",
    "gpu",
    "contract_no",
    "supplier",
    "warranty_years",
    "warranty_end_date",
    "purchase_request_no",
    "finance_asset_no",
    "asset_level",
    "original_value",
    "net_value",
    "invoice_no",
    "inbound_date",
  ];
  const state = {
    page: Number(urlParams.get("page")) || 1,
    pageSize: Number(urlParams.get("page_size")) || 50,
    total: 0,
    keyword: urlParams.get("keyword") || "",
    status: urlParams.get("status") || "",
    category: urlParams.get("category") || "",
    responsibleDepartmentId: urlParams.get("responsible_department_id") || urlParams.get("department_id") || "",
    warranty: urlParams.get("warranty") || "",
    anomalyOnly: canViewAssetAnomalies && urlParams.get("anomaly_only") === "1",
    fieldFilters: ASSET_FIELD_FILTER_KEYS.reduce((acc, key) => {
      acc[key] = urlParams.get(key) || "";
      return acc;
    }, {}),
  };

  const assignState = {
    assetId: null,
    assetIds: [],
    assetList: [],
    loading: false,
    users: [],
    filteredUsers: [],
    userSearchKeyword: "",
    departments: [],
    locations: [],
  };

  const importState = {
    errors: [],
    file: null,
    changePreviews: [],
    receiveConfirmSending: false,
  };

  function ensureImportConflictPanel() {
    if (!importModal) return null;
    const panel = qs("#importConflictPanel", importModal);
    return panel || null;
  }

  function renderImportConflicts(changePreviews, result = {}) {
    const panel = ensureImportConflictPanel();
    if (!panel) return;
    const tbody = qs("#importConflictTableBody", panel);
    const selectAll = qs("#importConflictSelectAll", panel);
    const hint = qs("#importConflictHint", panel);
    const newOnlyButton = qs("#importConflictNewOnly", panel);
    const newCount = Number(result.new_count) || 0;
    const updatedCount = Number(result.updated_count) || 0;
    const unchangedCount = Number(result.unchanged_count) || 0;
    const failCount = Number(result.fail_count) || 0;

    importState.changePreviews = Array.isArray(changePreviews) ? changePreviews : [];
    const setCount = (selector, value) => {
      const element = qs(selector, panel);
      if (element) element.textContent = String(value);
    };
    setCount("#importPreviewNewCount", newCount);
    setCount("#importPreviewChangeCount", updatedCount);
    setCount("#importPreviewUnchangedCount", unchangedCount);
    setCount("#importPreviewFailCount", failCount);
    if (newOnlyButton) {
      newOnlyButton.classList.toggle("hidden", newCount <= 0);
    }

    if (!importState.changePreviews.length) {
      panel.classList.add("hidden");
      if (tbody) tbody.innerHTML = "";
      return;
    }
    panel.classList.remove("hidden");
    if (hint) hint.classList.add("hidden");
    if (selectAll) selectAll.checked = false;

    if (tbody) {
      const tpl = document.getElementById("tpl-import-conflict-row")?.innerHTML || "";
      tbody.innerHTML = importState.changePreviews
        .map((item) => {
          const row = Number(item.row) || 0;
          const fields = Array.isArray(item.fields) ? item.fields : [];
          const changes = fields
            .map((field) => {
              const before = String(field.before ?? "").trim() || "（空）";
              const after = String(field.after ?? "").trim() || "（空）";
              return `<div class="flex flex-wrap items-baseline gap-x-2 gap-y-0.5 break-words">`
                + `<span class="font-medium text-gray-800">${escapeHTML(field.label || field.field || "字段")}</span>`
                + `<span class="text-gray-500">${escapeHTML(before)}</span>`
                + `<span class="text-gray-400" aria-hidden="true">→</span>`
                + `<span class="font-medium text-amber-800">${escapeHTML(after)}</span>`
                + `</div>`;
            })
            .join("");
          return renderTemplate(tpl, {
            row,
            assetNo: escapeHTML(item.asset_no || "-"),
            assetName: escapeHTML(item.asset_name || "-"),
            changes: changes || '<div class="text-gray-400">无字段差异</div>',
          });
        })
        .join("");
    }
  }

  function collectImportReceiveConfirmCandidates(result) {
    const raw = (result && result.receive_confirm_candidates) || [];
    if (!Array.isArray(raw) || !raw.length) return [];
    const candidates = [];
    const seen = new Set();
    raw.forEach((item) => {
      if (!item || typeof item !== "object") return;
      const assetId = String(item.asset_id || item.assetId || "").trim();
      const targetUserId = String(item.target_user_id || item.targetUserId || "").trim();
      const departmentId = String(item.department_id || item.departmentId || "").trim();
      const location = String(item.location || "").trim();
      if (!assetId || !targetUserId || !location) return;
      if (seen.has(assetId)) return;
      seen.add(assetId);
      candidates.push({
        assetId,
        assetNo: String(item.asset_no || item.assetNo || "").trim(),
        assetName: String(item.asset_name || item.assetName || "").trim(),
        targetUserId,
        departmentId,
        location,
        changeTypeText: String(item.change_type_text || item.changeTypeText || "").trim(),
      });
    });
    return candidates;
  }

  function buildImportReceiveConfirmGroups(candidates) {
    const groups = new Map();
    (candidates || []).forEach((item) => {
      const key = `${item.targetUserId}|${item.departmentId}|${item.location}`;
      if (!groups.has(key)) {
        groups.set(key, {
          targetUserId: item.targetUserId,
          departmentId: item.departmentId,
          location: item.location,
          assetIds: [],
        });
      }
      groups.get(key).assetIds.push(item.assetId);
    });
    return Array.from(groups.values());
  }

  async function dispatchImportReceiveConfirm(candidates) {
    const groups = buildImportReceiveConfirmGroups(candidates);
    const summary = {
      totalAssets: (candidates && candidates.length) || 0,
      successAssets: 0,
      failedAssets: 0,
      errors: [],
    };
    for (const group of groups) {
      const basePayload = {
        user_id: group.targetUserId,
        location: group.location,
        remark: "资产导入后发起领用确认",
      };
      if (group.departmentId) {
        basePayload.department_id = group.departmentId;
      }
      try {
        let resp;
        if (group.assetIds.length > 1) {
          resp = await fetchJSON("/api/assets/allocate/batch", {
            method: "POST",
            body: JSON.stringify({
              ...basePayload,
              asset_ids: group.assetIds,
            }),
          });
        } else {
          const assetId = encodeURIComponent(group.assetIds[0]);
          resp = await fetchJSON(`/api/assets/${assetId}/allocate`, {
            method: "POST",
            body: JSON.stringify(basePayload),
          });
        }
        if (!resp.data || resp.data.code !== 0) {
          throw new Error((resp.data && resp.data.message) || "发起领用确认失败");
        }
        summary.successAssets += group.assetIds.length;
      } catch (err) {
        summary.failedAssets += group.assetIds.length;
        summary.errors.push({
          asset_ids: group.assetIds.slice(),
          message: err.message || "发起领用确认失败",
        });
      }
    }
    return summary;
  }

  async function promptImportReceiveConfirmIfNeeded(result) {
    const candidates = collectImportReceiveConfirmCandidates(result);
    if (!candidates.length) return null;
    const newCount = Number(result && result.new_count) || 0;
    const updatedCount = Number(result && result.updated_count) || 0;
    const userMessage = `本次导入成功数据中，检测到 ${candidates.length} 条可发起领用确认（新增 ${newCount}，变更 ${updatedCount}）。是否立即发送给使用人确认领用？`;
    let confirmed = false;
    try {
      confirmed = await window.modalConfirm(userMessage, {
        confirmText: "发送确认",
        cancelText: "暂不发送",
      });
    } catch (err) {
      confirmed = false;
    }
    if (!confirmed) {
      return { requested: false, totalAssets: candidates.length };
    }
    importState.receiveConfirmSending = true;
    setImportModalStatus("info", "正在发起领用确认待办，请稍候...");
    try {
      const dispatchSummary = await dispatchImportReceiveConfirm(candidates);
      return { requested: true, ...dispatchSummary };
    } finally {
      importState.receiveConfirmSending = false;
    }
  }

  function buildListParams(overrides = {}) {
    const params = new URLSearchParams({
      page: state.page,
      page_size: state.pageSize,
      keyword: state.keyword,
      status: state.status,
      category: state.category,
      responsible_department_id: state.responsibleDepartmentId,
      warranty: state.warranty,
      ...overrides,
    });
    Object.entries(state.fieldFilters || {}).forEach(([key, value]) => {
      const normalized = String(value || "").trim();
      if (normalized) params.set(key, normalized);
    });
    if (canViewAssetAnomalies && state.anomalyOnly) {
      params.set("anomaly_only", "1");
    }
    return params;
  }

  async function loadAssets() {
    const params = buildListParams();
    const { data } = await fetchJSON(`/api/assets?${params.toString()}`);
    const assets = (data && data.data) || [];
    state.total = data && typeof data.total === "number" ? data.total : 0;
    if (data && typeof data.page_size === "number") {
      state.pageSize = data.page_size;
    }
    if (data && typeof data.page === "number") {
      state.page = data.page;
    }
    assetCache.clear();
    assets.forEach((asset) => {
      // 优先使用id_str避免大整数精度丢失
      const assetId = asset.id_str || String(asset.id);
      if (asset && assetId) {
        asset._id = assetId; // 存储字符串ID
        assetCache.set(assetId, asset);
      }
    });
    renderTable(assets);
    if (shouldShowPendingReturn) {
      loadPendingReturnTasks();
    }
  }

  async function loadPendingReturnTasks() {
    if (!shouldShowPendingReturn) return;
    try {
      const params = new URLSearchParams({
        status: "pending_return",
        page: 1,
        page_size: 200,
      });
      const { data } = await fetchJSON(`/api/assets?${params.toString()}`);
      const pendingAssets = (data && data.data) || [];
      pendingAssets.forEach((asset) => {
        const assetId = asset.id_str || String(asset.id);
        if (asset && assetId) {
          asset._id = assetId;
          assetCache.set(assetId, asset);
        }
      });
      renderPendingReturnList(pendingAssets);
    } catch (err) {
      console.error("Failed to load pending return tasks", err);
      renderPendingReturnList([]);
    }
  }

  function renderPendingReturnList(assets = []) {
    if (!pendingReturnList || !pendingReturnItemTemplate || !pendingReturnItemTemplate.content) return;
    const pendingAssets = (assets || []).filter((asset) => asset && asset.status === "pending_return");
    if (!pendingAssets.length) {
      if (pendingReturnSection) pendingReturnSection.classList.add("hidden");
      if (pendingReturnEmpty) pendingReturnEmpty.classList.remove("hidden");
      pendingReturnList.innerHTML = "";
      return;
    }
    if (pendingReturnSection) pendingReturnSection.classList.remove("hidden");
    if (pendingReturnEmpty) pendingReturnEmpty.classList.add("hidden");

    const frag = document.createDocumentFragment();
    pendingAssets.forEach((asset) => {
      const requester = (asset.return_requested_by && asset.return_requested_by.real_name) ||
        (asset.return_requested_by && asset.return_requested_by.name) ||
        "-";
      const requestedAt = asset.return_requested_at ? formatDate(asset.return_requested_at) : "-";
      const assetIdStr = asset._id || asset.id_str || asset.id;
      const clone = pendingReturnItemTemplate.content.firstElementChild.cloneNode(true);
      const titleEl = clone.querySelector('[data-field="title"]');
      const metaEl = clone.querySelector('[data-field="meta"]');
      const remarkEl = clone.querySelector('[data-field="remark"]');
      const btn = clone.querySelector('[data-return-quick]');
      if (titleEl) titleEl.textContent = `${asset.asset_no || "-"} · ${asset.name || "资产"}`;
      if (metaEl) metaEl.textContent = `申请人：${requester} · 时间：${requestedAt}`;
      if (remarkEl) remarkEl.textContent = `备注：${asset.return_request_remark || "-"}`;
      if (btn) btn.dataset.returnQuick = assetIdStr;
      frag.appendChild(clone);
    });
    pendingReturnList.innerHTML = "";
    pendingReturnList.appendChild(frag);
  }

  function renderTable(assets) {
    if (!tableBody || !assetRowTemplate || !assetRowTemplate.content) return;
    const frag = document.createDocumentFragment();
    assets.forEach((asset) => {
      const assetIdStr = asset._id || asset.id_str || asset.id; // 使用字符串ID
      const statusClass = STATUS_CLASS[asset.status] || "bg-gray-100 text-gray-800";
      const statusName = STATUS_NAME[asset.status] || asset.status;
      const hasPendingUser = asset.pending_user && asset.pending_user.real_name;
      const responsible = hasPendingUser ? asset.pending_user.real_name : ((asset.responsible_user && asset.responsible_user.real_name) || "-");
      const { hasPendingDept, departmentDisplay: departmentPath } = getAssetDepartmentInfo(asset);
      const departmentParts = String(departmentPath || "-").split("/").map(part => part.trim()).filter(Boolean);
      const departmentDisplay = departmentParts.slice(-2).join(" / ");
      const departmentFullPath = departmentParts.join(" / ");
      const hasPendingLocation = asset.pending_location && asset.pending_location.trim();
      const location = hasPendingLocation ? asset.pending_location : (asset.location || "-");
      const responsibleUserId = asset.responsible_user_id || (asset.responsible_user && asset.responsible_user.id);
      const categoryName = asset.category_label || getCategoryName(asset.category);
      const detailTarget = encodeURIComponent(asset.asset_no || assetIdStr);
      let warrantyRaw = asset.warranty_end_date;
      if (!warrantyRaw && asset.created_at && Number(asset.warranty_years) > 0) {
        const baseDate = new Date(asset.created_at);
        if (!Number.isNaN(baseDate.getTime())) {
          baseDate.setFullYear(baseDate.getFullYear() + Number(asset.warranty_years));
          warrantyRaw = baseDate;
        }
      }
      const warrantyDisplay = formatDate(warrantyRaw);
      const ownership = getOwnershipName(asset.ownership);
      const anomalyLabels = Array.isArray(asset.anomaly_labels) ? asset.anomaly_labels.filter(Boolean) : [];
      const hasAnomaly = canViewAssetAnomalies && Boolean(asset.has_anomaly && anomalyLabels.length);
      const hasDepartedOwner = hasAnomaly && Array.isArray(asset.anomaly_flags) && asset.anomaly_flags.includes("responsible_user_departed");

      const checked = selectedIds.has(String(assetIdStr));
      const clone = assetRowTemplate.content.firstElementChild.cloneNode(true);
      const setText = (selector, value) => {
        const el = clone.querySelector(selector);
        if (el) el.textContent = value;
      };
      const setHTML = (selector, html) => {
        const el = clone.querySelector(selector);
        if (el) el.innerHTML = html;
      };
      clone.dataset.assetId = assetIdStr;
      clone.dataset.assetLabel = asset.asset_no || assetIdStr;
      if (hasAnomaly) {
        clone.classList.remove("hover:bg-gray-50");
        if (hasDepartedOwner) {
          clone.classList.add("bg-red-50", "hover:bg-red-100/70");
        } else {
          clone.classList.add("bg-amber-50", "hover:bg-amber-100/70");
        }
      }
      const checkbox = clone.querySelector(".asset-row-check");
      if (checkbox) {
        checkbox.dataset.assetId = assetIdStr;
        checkbox.checked = checked;
      }
      const statusEl = clone.querySelector('[data-field="status"]');
      if (statusEl) statusEl.innerHTML = `<span class="px-2 py-1 text-xs rounded-full ${statusClass}">${escapeHTML(statusName)}</span>`;
      const levelEl = clone.querySelector('[data-field="asset_level"]');
      if (levelEl) {
        const levelName = asset.asset_level === "fixed" ? "固定资产" : asset.asset_level === "low_value" ? "低值资产" : "-";
        levelEl.innerHTML = asset.asset_level
          ? `<span class="px-2 py-1 text-xs rounded-full ${asset.asset_level === "fixed" ? "bg-indigo-100 text-indigo-800" : "bg-gray-100 text-gray-600"}">${levelName}</span>`
          : '<span class="text-sm text-gray-400">-</span>';
      }
      if (canViewAssetAnomalies) {
        const anomalyHTML = hasAnomaly
          ? anomalyLabels.map((label, index) => {
            const warningClass = asset.anomaly_flags?.[index] === "responsible_user_departed" ? "bg-red-100 text-red-800" : "bg-amber-100 text-amber-800";
            return `<span class="inline-flex items-center px-2 py-1 rounded-full text-xs font-medium ${warningClass} mr-1 mb-1">${escapeHTML(label)}</span>`;
          }).join("")
          : '<span class="text-sm text-gray-400">-</span>';
        setHTML('[data-field="anomaly"]', anomalyHTML);
      }

      const assetNoEl = clone.querySelector('[data-field="asset_no"]');
      if (assetNoEl) {
        assetNoEl.textContent = asset.asset_no || "";
        assetNoEl.href = `/assets/${detailTarget}`;
      }
      setText('[data-field="model"]', asset.model || "-");
      setText('[data-field="category"]', categoryName);
      setText('[data-field="sn"]', asset.sn || "-");
      setText('[data-field="brand"]', asset.brand || "-");
      setText('[data-field="responsible"]', responsible);
      setText('[data-field="department"]', departmentDisplay);
      const departmentCell = clone.querySelector('[data-field="department"]');
      if (departmentCell) departmentCell.title = departmentFullPath;
      setText('[data-field="location"]', location);
      setText('[data-field="ownership"]', ownership);
      setText('[data-field="cpu"]', (asset.specifications && asset.specifications.cpu) || "-");
      setText('[data-field="memory"]', (asset.specifications && asset.specifications.memory) || "-");
      setText('[data-field="storage"]', (asset.specifications && asset.specifications.storage) || "-");
      setText('[data-field="gpu"]', (asset.specifications && asset.specifications.gpu) || "-");
      setText('[data-field="contract_no"]', asset.contract_no || "-");
      setText('[data-field="supplier"]', asset.supplier || "-");
      setText('[data-field="warranty_years"]', `${asset.warranty_years || 0} 年`);
      setText('[data-field="warranty_display"]', warrantyDisplay || "-");
      setText('[data-field="purchase_request_no"]', asset.purchase_request_no || "-");
      setText('[data-field="finance_asset_no"]', asset.finance_asset_no || "-");
      setText('[data-field="original_value"]', Number(asset.original_value || 0).toFixed(2));
      setText('[data-field="net_value"]', Number(asset.net_value || 0).toFixed(2));
      setText('[data-field="invoice_no"]', asset.invoice_no || "-");
      setText('[data-field="inbound_date"]', asset.inbound_date ? formatDate(asset.inbound_date) : "-");

      frag.appendChild(clone);
    });

    tableBody.innerHTML = "";
    tableBody.appendChild(frag);

    updateSelectionUI();
    bindAssetDeleteHandlers();

    if (totalSpan) totalSpan.textContent = state.total;
    if (pageSpan) pageSpan.textContent = state.page;

    const maxPage = Math.ceil(state.total / state.pageSize) || 1;
    if (totalPagesSpan) totalPagesSpan.textContent = maxPage;
    if (totalPagesDisplay) totalPagesDisplay.textContent = maxPage;
    if (pageSizeSelect && String(pageSizeSelect.value) !== String(state.pageSize)) {
      pageSizeSelect.value = String(state.pageSize);
    }
    if (prevBtn) prevBtn.disabled = state.page <= 1;
    if (nextBtn) nextBtn.disabled = state.page >= maxPage;
  }

  function updateSelectionUI() {
    if (!tableBody) return;
    const rowChecks = qsa(".asset-row-check", tableBody);
    const totalRows = rowChecks.length;
    let selected = 0;
    rowChecks.forEach((cb) => {
      if (cb.checked) selected += 1;
    });
    if (selectAllCheckbox) {
      selectAllCheckbox.checked = selected > 0 && selected === totalRows;
      selectAllCheckbox.indeterminate = selected > 0 && selected < totalRows;
    }
    selectedCountBadge.textContent = `已选 ${selected}`;
  }

  if (selectAllCheckbox && tableBody) {
    selectAllCheckbox.addEventListener("change", () => {
      const checked = selectAllCheckbox.checked;
      qsa(".asset-row-check", tableBody).forEach((cb) => {
        cb.checked = checked;
        const id = cb.dataset.assetId;
        if (!id) return;
        if (checked) {
          selectedIds.add(id);
        } else {
          selectedIds.delete(id);
        }
      });
      updateSelectionUI();
    });
  }

  if (tableBody) {
    tableBody.addEventListener("change", (event) => {
      const cb = event.target.closest(".asset-row-check");
      if (!cb) return;
      const id = cb.dataset.assetId;
      if (!id) return;
      if (cb.checked) {
        selectedIds.add(id);
      } else {
        selectedIds.delete(id);
      }
      updateSelectionUI();
    });
  }

  function buildPrintParams() {
    const params = buildListParams();
    if (selectedIds.size > 0) {
      params.delete("page");
      params.delete("page_size");
      params.set("ids", Array.from(selectedIds).join(","));
    }
    return params;
  }

  if (printLabelsBtn) {
    printLabelsBtn.addEventListener("click", async () => {
      if (!printPreviewModal) {
        const params = buildPrintParams();
        const url = `/api/assets/labels?${params.toString()}`;
        const opened = window.open(url, "_blank");
        if (!opened) window.location.href = url;
        return;
      }
      openPrintPreviewModal();
      await loadPrintPreview();
    });
  }

  function openPrintPreviewModal() {
    if (!printPreviewModal) return;
    resetPrintPreview(true);
    printPreviewModal.classList.remove("hidden");
    printPreviewModal.classList.add("flex");
  }

  function closePrintPreviewModal() {
    if (!printPreviewModal) return;
    resetPrintPreview(false);
    printPreviewModal.classList.add("hidden");
    printPreviewModal.classList.remove("flex");
  }

  function resetPrintPreview(showLoading) {
    if (printPreviewError) {
      printPreviewError.textContent = "";
      printPreviewError.classList.add("hidden");
    }
    if (printPreviewFrameWrap) {
      printPreviewFrameWrap.classList.add("hidden");
    }
    if (printPreviewDownload) {
      printPreviewDownload.classList.add("hidden");
      printPreviewDownload.removeAttribute("href");
    }
    if (printPreviewFrame) {
      printPreviewFrame.src = "about:blank";
    }
    if (printPreviewLoading) {
      printPreviewLoading.classList.toggle("hidden", !showLoading);
    }
  }

  async function loadPrintPreview() {
    const params = buildPrintParams();
    const url = `/api/assets/labels?${params.toString()}`;
    try {
      const res = await fetch(url, { method: "GET" });
      if (!res.ok) {
        throw new Error(`生成失败(${res.status})`);
      }
      const blob = await res.blob();
      const blobUrl = URL.createObjectURL(blob);
      if (printPreviewFrame) {
        printPreviewFrame.src = blobUrl;
      }
      if (printPreviewDownload) {
        printPreviewDownload.href = blobUrl;
        printPreviewDownload.classList.remove("hidden");
        printPreviewDownload.download = "资产标签.pdf";
      }
      if (printPreviewFrameWrap) {
        printPreviewFrameWrap.classList.remove("hidden");
      }
    } catch (err) {
      if (printPreviewError) {
        printPreviewError.textContent = err.message || "生成失败";
        printPreviewError.classList.remove("hidden");
      }
    } finally {
      if (printPreviewLoading) {
        printPreviewLoading.classList.add("hidden");
      }
    }
  }

  if (printPreviewClose) {
    printPreviewClose.addEventListener("click", closePrintPreviewModal);
  }
  if (printPreviewCloseFooter) {
    printPreviewCloseFooter.addEventListener("click", closePrintPreviewModal);
  }

  async function deleteAsset(assetId, assetLabel) {
    if (!assetId) return;
    const label = assetLabel || assetId;
    const ok = await modalConfirm(`确定删除资产 ${label} 吗？此操作不可恢复。`, { danger: true, confirmText: "删除" });
    if (!ok) return;
    try {
      const response = await fetchJSON(`/api/assets/${assetId}`, { method: "DELETE" });
      if (!response.data || response.data.code !== 0) {
        throw new Error((response.data && response.data.message) || "删除资产失败");
      }
      modalAlert("资产删除成功").catch(() => {});
      loadAssets();
    } catch (err) {
      modalAlert(err.message || "删除资产失败").catch(() => {});
    }
  }


  const hideAssetContextMenu = () => {
    if (!assetContextMenu) return;
    assetContextMenu.classList.add("hidden");
    assetContextMenu.style.left = "";
    assetContextMenu.style.top = "";
    assetContextMenu.dataset.assetId = "";
    assetContextMenu.dataset.assetLabel = "";
  };

  const openAssetContextMenu = (event, assetId, assetLabel) => {
    if (!assetContextMenu) return;
    event.preventDefault();
    assetContextMenu.dataset.assetId = assetId;
    assetContextMenu.dataset.assetLabel = assetLabel || assetId;
    assetContextMenu.classList.remove("hidden");
    const menuRect = assetContextMenu.getBoundingClientRect();
    const menuWidth = menuRect.width || 160;
    const menuHeight = menuRect.height || 40;
    const padding = 8;
    let left = event.clientX + padding;
    let top = event.clientY + padding;
    if (left + menuWidth > window.innerWidth) {
      left = Math.max(padding, window.innerWidth - menuWidth - padding);
    }
    if (top + menuHeight > window.innerHeight) {
      top = Math.max(padding, window.innerHeight - menuHeight - padding);
    }
    assetContextMenu.style.left = `${left}px`;
    assetContextMenu.style.top = `${top}px`;
  };

  if (assetContextEdit) {
    assetContextEdit.classList.toggle("hidden", !canEditAsset);
  }
  if (assetContextDelete) {
    assetContextDelete.classList.toggle("hidden", !canDeleteAsset);
  }

  if (tableBody && (canEditAsset || canDeleteAsset)) {
    tableBody.addEventListener("contextmenu", (event) => {
      const row = event.target.closest("tr[data-asset-id]");
      if (!row || !tableBody.contains(row)) return;
      const assetId = row.dataset.assetId;
      if (!assetId) return;
      openAssetContextMenu(event, assetId, row.dataset.assetLabel);
    });
  }

  if (assetContextDelete) {
    assetContextDelete.addEventListener("click", () => {
      const assetId = assetContextMenu?.dataset.assetId;
      if (!assetId) return;
      const label = assetContextMenu?.dataset.assetLabel;
      hideAssetContextMenu();
      deleteAsset(assetId, label);
    });
  }

  if (assetContextEdit) {
    assetContextEdit.addEventListener("click", () => {
      const assetId = assetContextMenu?.dataset.assetId;
      if (!assetId) return;
      hideAssetContextMenu();
      const asset = assetCache.get(String(assetId));
      if (asset) {
        openEditAssetModal(asset);
      }
    });
  }

  document.addEventListener("click", (event) => {
    if (!assetContextMenu || assetContextMenu.classList.contains("hidden")) return;
    if (event.target && assetContextMenu.contains(event.target)) return;
    hideAssetContextMenu();
  });

  document.addEventListener("scroll", hideAssetContextMenu, true);
  window.addEventListener("resize", hideAssetContextMenu);

  const updatePendingReturnList = renderPendingReturnList;

  if (pendingReturnList) {
    pendingReturnList.addEventListener("click", (event) => {
      const btn = event.target.closest("[data-return-quick]");
      if (!btn) return;
      const assetId = btn.dataset.returnQuick;
      const asset = assetCache.get(String(assetId));
      if (!asset) return;
      openReturnModal({ mode: "confirm", asset, onSuccess: () => loadAssets() });
    });
  }

  function bindAssetDeleteHandlers() {
    if (!canDeleteAsset || !tableBody) return;
    qsa("[data-asset-delete]", tableBody).forEach((btn) => {
      btn.addEventListener("click", () => {
        const assetId = btn.dataset.assetDelete;
        const label = btn.dataset.assetLabel;
        deleteAsset(assetId, label);
      });
    });
  }

  function jumpToPage(targetPage) {
    const maxPage = Math.ceil(state.total / state.pageSize) || 1;
    const page = Math.min(Math.max(targetPage, 1), maxPage);
    if (page === state.page) return;
    state.page = page;
    loadAssets();
  }

  const debounceSearch = debounce((value) => {
    state.keyword = value;
    state.page = 1;
    loadAssets();
  }, 300);
  function setAssetFieldFilter(key, value) {
    if (key === "status") {
      state.status = value;
    } else if (state.fieldFilters && Object.prototype.hasOwnProperty.call(state.fieldFilters, key)) {
      state.fieldFilters[key] = value;
    }
  }
  const scheduleColumnFilterLoad = debounce(() => {
    state.page = 1;
    loadAssets();
  }, 300);

  function syncAssetFilterControls(key, value) {
    columnFilterInputs.forEach((input) => {
      if (input.dataset.assetFilter === key && input.value !== value) {
        input.value = value;
      }
    });
    if (key === "status" && statusSelect && statusSelect.value !== value) {
      statusSelect.value = value;
    }
  }

  if (keywordInput) {
    keywordInput.value = state.keyword;
    keywordInput.addEventListener("input", (e) => {
      debounceSearch(e.target.value.trim());
    });
    keywordInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        debounceSearch(e.target.value.trim());
      }
    });
  }
  if (statusSelect) {
    statusSelect.value = state.status;
    statusSelect.addEventListener("change", (e) => {
      state.status = e.target.value;
      syncAssetFilterControls("status", state.status);
      state.page = 1;
      loadAssets();
    });
  }
  columnFilterInputs.forEach((input) => {
    const key = input.dataset.assetFilter;
    if (!key) return;
    const initialValue = key === "status" ? state.status : (state.fieldFilters && state.fieldFilters[key]) || "";
    input.value = initialValue;
    const eventName = input.tagName === "SELECT" || input.type === "date" ? "change" : "input";
    input.addEventListener(eventName, (e) => {
      const value = e.target.value.trim();
      if (key === "status") {
        state.status = value;
        if (statusSelect && statusSelect.value !== value) {
          statusSelect.value = value;
        }
        state.page = 1;
        loadAssets();
        return;
      }
      setAssetFieldFilter(key, value);
      scheduleColumnFilterLoad();
    });
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        const value = e.target.value.trim();
        setAssetFieldFilter(key, value);
        state.page = 1;
        loadAssets();
      }
    });
  });
  if (filterResetBtn) {
    filterResetBtn.addEventListener("click", () => {
      state.keyword = "";
      state.status = "";
      state.category = "";
      state.responsibleDepartmentId = "";
      state.warranty = "";
      state.anomalyOnly = false;
      Object.keys(state.fieldFilters || {}).forEach((key) => {
        state.fieldFilters[key] = "";
        syncAssetFilterControls(key, "");
      });
      if (keywordInput) keywordInput.value = "";
      if (anomalyOnlyToggle) anomalyOnlyToggle.checked = false;
      if (statusSelect) statusSelect.value = "";
      if (categoryInput) categoryInput.value = "";
      if (deptInput) deptInput.value = "";
      if (warrantySelect) warrantySelect.value = "";
      state.page = 1;
      loadAssets();
    });
  }
  if (categoryInput) {
    categoryInput.value = state.category;
    categoryInput.addEventListener("change", (e) => {
      state.category = e.target.value;
      state.page = 1;
      loadAssets();
    });
  }
  if (deptInput) {
    deptInput.value = state.responsibleDepartmentId;
    deptInput.addEventListener("change", (e) => {
      state.responsibleDepartmentId = e.target.value;
      state.page = 1;
      loadAssets();
    });
  }
  if (warrantySelect) {
    warrantySelect.value = state.warranty;
    warrantySelect.addEventListener("change", (e) => {
      state.warranty = e.target.value;
      state.page = 1;
      loadAssets();
    });
  }
  if (anomalyOnlyToggle) {
    anomalyOnlyToggle.checked = state.anomalyOnly;
    anomalyOnlyToggle.addEventListener("change", (e) => {
      state.anomalyOnly = Boolean(e.target.checked);
      state.page = 1;
      loadAssets();
    });
  }
  if (prevBtn) {
    prevBtn.addEventListener("click", () => {
      if (state.page > 1) {
        state.page -= 1;
        loadAssets();
      }
    });
  }
  if (nextBtn) {
    nextBtn.addEventListener("click", () => {
      const maxPage = Math.ceil(state.total / state.pageSize) || 1;
      if (state.page < maxPage) {
        state.page += 1;
        loadAssets();
      }
    });
  }

  if (pageSizeSelect) {
    pageSizeSelect.addEventListener("change", () => {
      const nextSize = Number(pageSizeSelect.value) || 20;
      state.pageSize = nextSize;
      state.page = 1;
      loadAssets();
    });
  }

  function handleGotoPage() {
    if (!gotoPageInput) return;
    const value = Number(gotoPageInput.value);
    if (!Number.isInteger(value) || value < 1) {
      gotoPageInput.classList.add("border-red-400");
      return;
    }
    gotoPageInput.classList.remove("border-red-400");
    jumpToPage(value);
  }

  if (gotoPageBtn) {
    gotoPageBtn.addEventListener("click", handleGotoPage);
  }
  if (gotoPageInput) {
    gotoPageInput.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        handleGotoPage();
      }
    });
  }

  loadAssets();

  // 表格上方与下方滑动条同步滚动
  (function setupTableScrollSync() {
    const topScroll = document.getElementById("tableScrollTop");
    const bottomScroll = document.getElementById("tableScrollBottom");
    if (!topScroll || !bottomScroll) return;

    // 动态设置上方滚动条的内容宽度与表格一致
    function updateTopScrollWidth() {
      const table = bottomScroll.querySelector("table");
      if (table) {
        const tableWidth = table.scrollWidth;
        const syncDiv = topScroll.querySelector("div");
        if (syncDiv) {
          syncDiv.style.minWidth = tableWidth + "px";
        }
      }
    }

    // 初始化宽度
    updateTopScrollWidth();

    // 表格渲染完成后再次更新宽度
    const observer = new MutationObserver(() => {
      updateTopScrollWidth();
    });
    observer.observe(bottomScroll, { childList: true, subtree: true });

    let syncing = false;
    function syncScroll(source, target) {
      if (syncing) return;
      syncing = true;
      target.scrollLeft = source.scrollLeft;
      requestAnimationFrame(() => {
        syncing = false;
      });
    }

    topScroll.addEventListener("scroll", () => syncScroll(topScroll, bottomScroll));
    bottomScroll.addEventListener("scroll", () => syncScroll(bottomScroll, topScroll));
  })();

  if (exportTemplateBtn) {
    exportTemplateBtn.addEventListener("click", async () => {
      if (!canExportData) {
        modalAlert("你没有导出权限").catch(() => {});
        return;
      }
      try {
        exportTemplateBtn.disabled = true;
        const url = "/api/assets/export/template";
        const opened = window.open(url, "_blank");
        if (!opened) {
          window.location.href = url;
        }
      } catch (err) {
        modalAlert(err.message || "导出失败").catch(() => {});
      } finally {
        exportTemplateBtn.disabled = false;
      }
    });
  }

  if (exportDataBtn) {
    exportDataBtn.addEventListener("click", () => {
      if (!canExportData) {
        modalAlert("你没有导出权限").catch(() => {});
        return;
      }
      loadExportFieldsState();
      renderExportFieldsList();
      toggleExportFieldsModal(true);
    });
  }

  if (exportFieldsModalCloseBtn) {
    exportFieldsModalCloseBtn.addEventListener("click", () => toggleExportFieldsModal(false));
  }
  if (exportFieldsCancelBtn) {
    exportFieldsCancelBtn.addEventListener("click", () => toggleExportFieldsModal(false));
  }
  if (exportFieldsSelectAllBtn) {
    exportFieldsSelectAllBtn.addEventListener("click", () => {
      exportFieldsState.fields = exportFieldsState.fields.map((f) => ({ ...f, selected: true }));
      persistExportFieldsState();
      renderExportFieldsList();
    });
  }
  if (exportFieldsSelectNoneBtn) {
    exportFieldsSelectNoneBtn.addEventListener("click", () => {
      exportFieldsState.fields = exportFieldsState.fields.map((f) => ({ ...f, selected: false }));
      persistExportFieldsState();
      renderExportFieldsList();
    });
  }
  if (exportFieldsResetDefaultBtn) {
    exportFieldsResetDefaultBtn.addEventListener("click", () => {
      exportFieldsState.fields = [
        ...EXPORT_FIELDS_DEFAULT.map((f) => ({ ...f, selected: true })),
        ...EXPORT_FIELDS_EXTRA.map((f) => ({ ...f, selected: false })),
      ];
      persistExportFieldsState();
      renderExportFieldsList();
    });
  }

  if (exportFieldsList) {
    exportFieldsList.addEventListener("change", (event) => {
      const input = event.target.closest("[data-export-field-check]");
      if (!input) return;
      const key = input.dataset.exportFieldCheck;
      const idx = exportFieldsState.fields.findIndex((f) => f.key === key);
      if (idx < 0) return;
      exportFieldsState.fields[idx].selected = Boolean(input.checked);
      persistExportFieldsState();
    });

    exportFieldsList.addEventListener("dragstart", (event) => {
      const row = event.target.closest("[data-export-field-row]");
      if (!row) return;
      const key = row.dataset.exportFieldRow;
      exportFieldsState.draggingKey = key;
      try {
        event.dataTransfer.effectAllowed = "move";
        event.dataTransfer.setData("text/plain", key);
      } catch (_) {
        // ignore
      }
    });

    exportFieldsList.addEventListener("dragover", (event) => {
      const row = event.target.closest("[data-export-field-row]");
      if (!row) return;
      event.preventDefault();
      try {
        event.dataTransfer.dropEffect = "move";
      } catch (_) {
        // ignore
      }
    });

    exportFieldsList.addEventListener("drop", (event) => {
      const row = event.target.closest("[data-export-field-row]");
      if (!row) return;
      event.preventDefault();
      const dropKey = row.dataset.exportFieldRow;

      const rect = row.getBoundingClientRect();
      const midY = rect.top + rect.height / 2;
      const insertAfter = event.clientY >= midY;

      let dragKey = exportFieldsState.draggingKey;
      if (!dragKey) {
        try {
          dragKey = event.dataTransfer.getData("text/plain");
        } catch (_) {
          // ignore
        }
      }
      reorderExportFields(dragKey, dropKey, insertAfter);
      exportFieldsState.draggingKey = null;
    });

    exportFieldsList.addEventListener("dragend", () => {
      exportFieldsState.draggingKey = null;
    });
  }

  if (exportFieldsConfirmBtn) {
    exportFieldsConfirmBtn.addEventListener("click", () => {
      const selectedKeys = getSelectedExportFieldKeys();
      if (!selectedKeys.length) {
        showExportFieldsError("请至少选择一个导出字段");
        return;
      }
      const params = buildListParams();
      params.set("fields", selectedKeys.join(","));
      toggleExportFieldsModal(false);
      window.location.href = `/api/assets/export?${params.toString()}`;
    });
  }

  async function ensureAssignableOptions(assetList) {
    if (!isAssignRole && !canEditAsset) return;
    const assetIDs = Array.isArray(assetList)
      ? assetList.map((asset) => String(asset.id_str || asset._id || asset.id || "").trim()).filter(Boolean)
      : [];
    const contextKey = assetIDs.join(",");
    if (assignState.optionsAssetKey !== contextKey) {
      assignState.users = [];
      assignState.filteredUsers = [];
      assignState.departments = [];
      assignState.optionsAssetKey = contextKey;
    }
    const contextQuery = contextKey ? `?asset_ids=${encodeURIComponent(contextKey)}` : "";
    if (!assignState.users.length) {
      const { data } = await fetchJSON(`/api/assets/assignable/users${contextQuery}`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载用户列表失败");
      }
      const list = Array.isArray(data?.users)
        ? data.users
        : Array.isArray(data?.data?.users)
        ? data.data.users
        : Array.isArray(data?.data)
        ? data.data
        : [];
      assignState.users = list;
      assignState.filteredUsers = list.slice();
    }
    if (!assignState.departments.length) {
      const { data } = await fetchJSON(`/api/assets/assignable/departments${contextQuery}`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载部门列表失败");
      }
      assignState.departments = Array.isArray(data?.departments)
        ? data.departments
        : Array.isArray(data?.data?.departments)
        ? data.data.departments
        : Array.isArray(data?.data)
        ? data.data
        : [];
    }
    if (!assignState.locations.length) {
      const { data } = await fetchJSON("/api/storage-locations");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载存放位置失败");
      }
      const list = Array.isArray(data?.data) ? data.data : [];
      assignState.locations = list
        .map((item) => String(item.name || item.Name || "").trim())
        .filter(Boolean);
    }
  }

  
  function renderAssignSelectOptions(select, list, formatter, showPlaceholder = true) {
    if (!select) return;
    const options = showPlaceholder ? ["<option value=''>请选择</option>"] : [];
    list.forEach((item) => {
      const optionId = resolveOptionId(item);
      if (!optionId) return;
      options.push(`<option value="${optionId}">${escapeHTML(formatter(item))}</option>`);
    });
    select.innerHTML = options.join("");
  }

  function renderAssignLocationOptions(select, currentValue = "") {
    if (!select) return;
    const normalizedCurrent = String(currentValue || "").trim();
    const options = ["<option value=''>请选择</option>"];
    const seen = new Set();
    assignState.locations.forEach((name) => {
      const value = String(name || "").trim();
      if (!value || seen.has(value)) return;
      seen.add(value);
      options.push(`<option value="${escapeHTML(value)}">${escapeHTML(value)}</option>`);
    });
    if (normalizedCurrent && !seen.has(normalizedCurrent)) {
      options.push(`<option value="${escapeHTML(normalizedCurrent)}">${escapeHTML(normalizedCurrent)}</option>`);
    }
    select.innerHTML = options.join("");
    select.value = normalizedCurrent;
  }

  function applyAssignUserFilter(keyword = "") {
    if (!assignState.users.length) {
      assignState.filteredUsers = [];
      assignState.userSearchKeyword = keyword.trim().toLowerCase();
      return;
    }
    const normalized = keyword.trim().toLowerCase();
    assignState.userSearchKeyword = normalized;
    if (!normalized) {
      assignState.filteredUsers = Array.isArray(assignState.users) ? assignState.users.slice() : [];
      return;
    }
    const matches = assignState.users.filter((user) => {
      const name = (user.real_name || "").toLowerCase();
      const altName = (user.name || "").toLowerCase();
      const username = (user.username || "").toLowerCase();
      return name.includes(normalized) || altName.includes(normalized) || username.includes(normalized);
    });
    assignState.filteredUsers = matches;
  }

  function renderAssignUserOptions() {
    if (!assignUserList) return;
    const hasKeyword = Boolean(assignState.userSearchKeyword);
    const list = hasKeyword ? assignState.filteredUsers : assignState.users;
    
    if (!list || !list.length) {
      const message = hasKeyword ? "未找到匹配的用户" : "请输入关键词搜索用户";
      const subMessage = hasKeyword ? "请尝试其他关键词" : "支持姓名、账号搜索";
      
      // Use template for empty state
      const template = assignUserEmptyTemplate || assignUserSimpleEmptyTemplate;
      if (template) {
        const templateContent = template.innerHTML
          .replace(/\[\[message\]\]/g, escapeHTML(message))
          .replace(/\[\[subMessage\]\]/g, escapeHTML(subMessage));
        assignUserList.innerHTML = templateContent;
      } else {
        // Ultimate fallback - just text
        assignUserList.textContent = message;
      }
      
      if (assignUserSelect) assignUserSelect.value = "";
      return;
    }
    
    // Render user list using template
    const avatarColors = [
      'bg-blue-500', 'bg-green-500', 'bg-yellow-500', 'bg-red-500', 
      'bg-purple-500', 'bg-pink-500', 'bg-indigo-500', 'bg-teal-500'
    ];
    
    const userItems = list.map((user, index) => {
      const name = user.real_name || user.username || `用户${user.id}`;
      const username = user.username || "";
      const dept = assignState.departments.find((d) => String(d.id) === String(user.department_id));
      const deptName = dept ? dept.name : "";
      const isSelected = assignUserSelect && assignUserSelect.value === String(user.id);
      
      // Generate avatar initials
      const initials = name.length >= 2 ? name.slice(-2) : name;
      const avatarColor = avatarColors[index % avatarColors.length];
      
      // Template variables
      const selectedClass = isSelected ? 'bg-blue-50' : '';
      const checkmark = isSelected ? '<svg class="ml-2 h-4 w-4 text-blue-500" fill="currentColor" viewBox="0 0 20 20"><path fill-rule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clip-rule="evenodd"></path></svg>' : '';
      const usernameDiv = username ? `<div class="text-xs text-gray-500">@${escapeHTML(username)}</div>` : '';
      const deptDiv = deptName ? `<div class="text-xs text-gray-400 flex items-center mt-1">
        <svg class="w-3 h-3 mr-1" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 21V5a2 2 0 00-2-2H7a2 2 0 00-2 2v16m14 0h2m-2 0h-5m-9 0H3m2 0h5M9 7h1m-1 4h1m4-4h1m-1 4h1m-5 10v-5a1 1 0 011-1h2a1 1 0 011 1v5m-4 0h4"></path>
        </svg>
        ${escapeHTML(deptName)}
      </div>` : '';
      const indicatorClass = isSelected ? 'border-blue-500 bg-blue-500' : 'border-gray-300 group-hover:border-blue-400';
      const indicatorSvg = isSelected ? '<svg class="w-full h-full text-white" fill="currentColor" viewBox="0 0 20 20"><path fill-rule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clip-rule="evenodd"></path></svg>' : '';
      
      // Use template for user item
      if (assignUserItemTemplate) {
        const fullSelectedClass = isSelected ? 'bg-gradient-to-r from-blue-100 to-indigo-100 border-l-4 border-l-blue-500' : '';
        return assignUserItemTemplate.innerHTML
          .replace(/\[\[selectedClass\]\]/g, fullSelectedClass)
          .replace(/\[\[userId\]\]/g, escapeHTML(user.id))
          .replace(/\[\[userName\]\]/g, escapeHTML(name))
          .replace(/\[\[username\]\]/g, escapeHTML(username))
          .replace(/\[\[deptId\]\]/g, escapeHTML(user.department_id || ''))
          .replace(/\[\[avatarColor\]\]/g, avatarColor)
          .replace(/\[\[initials\]\]/g, escapeHTML(initials))
          .replace(/\[\[checkmark\]\]/g, checkmark)
          .replace(/\[\[usernameDiv\]\]/g, usernameDiv)
          .replace(/\[\[deptDiv\]\]/g, deptDiv)
          .replace(/\[\[indicatorClass\]\]/g, indicatorClass)
          .replace(/\[\[indicatorSvg\]\]/g, indicatorSvg);
      } else if (assignUserSimpleItemTemplate) {
        const usernameText = username ? `(${escapeHTML(username)})` : '';
        const deptText = deptName ? `- ${escapeHTML(deptName)}` : '';
        return assignUserSimpleItemTemplate.innerHTML
          .replace(/\[\[selectedClass\]\]/g, selectedClass)
          .replace(/\[\[userId\]\]/g, escapeHTML(user.id))
          .replace(/\[\[userName\]\]/g, escapeHTML(name))
          .replace(/\[\[username\]\]/g, escapeHTML(username))
          .replace(/\[\[deptId\]\]/g, escapeHTML(user.department_id || ''))
          .replace(/\[\[usernameText\]\]/g, usernameText)
          .replace(/\[\[deptText\]\]/g, deptText);
      } else if (assignUserMinimalItemTemplate) {
        const text = `${name} ${username ? `(${username})` : ''} ${deptName ? `- ${deptName}` : ''}`;
        return assignUserMinimalItemTemplate.innerHTML
          .replace(/\[\[selectedClass\]\]/g, selectedClass)
          .replace(/\[\[userId\]\]/g, escapeHTML(user.id))
          .replace(/\[\[userName\]\]/g, escapeHTML(name))
          .replace(/\[\[username\]\]/g, escapeHTML(username))
          .replace(/\[\[deptId\]\]/g, escapeHTML(user.department_id || ''))
          .replace(/\[\[displayText\]\]/g, escapeHTML(text));
      } else {
        // Ultimate fallback - just text node
        return `<div class="user-item p-2 border-b cursor-pointer hover:bg-gray-50 ${selectedClass}" 
                     data-user-id="${escapeHTML(user.id)}" 
                     data-user-name="${escapeHTML(name)}"
                     data-username="${escapeHTML(username)}"
                     data-dept-id="${escapeHTML(user.department_id || '')}">${escapeHTML(name)}</div>`;
      }
    }).join('');
    
    assignUserList.innerHTML = userItems;
    
    // Add click event listeners to user items
    assignUserList.querySelectorAll('.user-item').forEach(item => {
      item.addEventListener('click', function() {
        selectUser(this);
      });
    });
  }
  
  function selectUser(userElement) {
    // Remove previous selection with smooth transition
    assignUserList.querySelectorAll('.user-item').forEach(item => {
      item.classList.remove('bg-gradient-to-r', 'from-blue-100', 'to-indigo-100', 'border-l-4', 'border-l-blue-500');
      item.classList.add('hover:bg-gradient-to-r', 'hover:from-blue-50', 'hover:to-indigo-50');
      
      // Update selection indicator
      const indicator = item.querySelector('.w-5.h-5.rounded-full');
      if (indicator) {
        indicator.classList.remove('border-blue-500', 'bg-blue-500');
        indicator.classList.add('border-gray-300');
        indicator.innerHTML = '';
      }
      
      // Remove checkmark from name
      const checkmark = item.querySelector('.ml-2.h-4.w-4.text-blue-500');
      if (checkmark) {
        checkmark.remove();
      }
    });
    
    // Add selection to clicked item with smooth transition
    userElement.classList.add('bg-gradient-to-r', 'from-blue-100', 'to-indigo-100', 'border-l-4', 'border-l-blue-500');
    userElement.classList.remove('hover:bg-gradient-to-r', 'hover:from-blue-50', 'hover:to-indigo-50');
    
    // Update selection indicator
    const indicator = userElement.querySelector('.w-5.h-5.rounded-full');
    if (indicator) {
      indicator.classList.remove('border-gray-300');
      indicator.classList.add('border-blue-500', 'bg-blue-500');
      indicator.innerHTML = '<svg class="w-full h-full text-white" fill="currentColor" viewBox="0 0 20 20"><path fill-rule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clip-rule="evenodd"></path></svg>';
    }
    
    // Add checkmark to name
    const nameDiv = userElement.querySelector('.font-medium.text-gray-900');
    if (nameDiv && !nameDiv.querySelector('.ml-2.h-4.w-4.text-blue-500')) {
      nameDiv.insertAdjacentHTML('beforeend', '<svg class="ml-2 h-4 w-4 text-blue-500" fill="currentColor" viewBox="0 0 20 20"><path fill-rule="evenodd" d="M16.707 5.293a1 1 0 010 1.414l-8 8a1 1 0 01-1.414 0l-4-4a1 1 0 011.414-1.414L8 12.586l7.293-7.293a1 1 0 011.414 0z" clip-rule="evenodd"></path></svg>');
    }
    
    // Update hidden input
    if (assignUserSelect) {
      assignUserSelect.value = userElement.dataset.userId;
    }
    
    // Update department
    const deptId = userElement.dataset.deptId;
    if (assignDeptSelect && deptId) {
      assignDeptSelect.value = deptId;
    }
  }

  function resolveSelectedAssignUser(userId) {
    if (!userId || !Array.isArray(assignState.users) || !assignState.users.length) {
      return null;
    }
    return findAssignableUserById(userId);
  }

  function showAssignError(message) {
    if (!assignModalError) return;
    if (!message) {
      assignModalError.textContent = "";
      assignModalError.classList.add("hidden");
      return;
    }
    assignModalError.textContent = message;
    assignModalError.classList.remove("hidden");
  }

  function toggleAssignModal(show) {
    if (!assignModal) return;
    if (show) {
      assignModal.classList.remove("hidden");
      assignModal.classList.add("flex");
    } else {
      assignModal.classList.add("hidden");
      assignModal.classList.remove("flex");
      assignState.assetId = null;
      assignState.assetIds = [];
      showAssignError("");
      assignState.userSearchKeyword = "";
      assignState.filteredUsers = assignState.users.slice();
      if (assignUserSearchInput) assignUserSearchInput.value = "";
    }
  }

  function setAssignDefaults(asset) {
    if (!asset) return;
    const responsible = asset.pending_user || asset.responsible_user || {};
    const dept = asset.pending_department || asset.responsible_department || {};
    const ownership = asset.ownership || "public";
    if (assignUserSelect) assignUserSelect.value = responsible.id_str || responsible.id || "";
    if (assignDeptSelect) assignDeptSelect.value = dept.id_str || dept.id || "";
    if (assignOwnershipSelect) assignOwnershipSelect.value = ownership;
    if (assignLocationInput) assignLocationInput.value = asset.pending_location || asset.location || "";
    if (assignRemarkInput) assignRemarkInput.value = "";
    
    // Update user list to show selected user if any
    if (responsible.id_str || responsible.id) {
      renderAssignUserOptions();
    }
  }

  async function openAssignModalWithAssets(assetList) {
    if (!isAssignRole || !assetList || !assetList.length) return;
    const returningAssets = assetList.filter((asset) => asset && asset.status === "pending_return");
    if (returningAssets.length > 0) {
      const labels = returningAssets.map((asset) => asset.asset_no || asset.name || "未编号资产");
      modalAlert(`以下资产正在回收流程中，请先处理回收流程后再分配：${labels.join("、")}`).catch(() => {});
      return;
    }
    try {
      await ensureAssignableOptions(assetList);
    } catch (err) {
      modalAlert(err.message || "加载分配数据失败").catch(() => {});
      return;
    }
    const keyword = assignUserSearchInput ? assignUserSearchInput.value : "";
    applyAssignUserFilter(keyword);
    renderAssignUserOptions();
    renderAssignSelectOptions(assignDeptSelect, assignState.departments, (item) => item.name || item.code || `部门${item.id}`);
    if (assignDeptSelect) {
      assignDeptSelect.disabled = true;
    }
    const primary = assetList[0];
    renderAssignLocationOptions(assignLocationInput, primary.pending_location || primary.location || "");
    const primaryId = String(primary.id_str || primary._id || primary.id || "");
    const idList = assetList
      .map((a) => String(a.id_str || a._id || a.id || "").trim())
      .filter(Boolean);
    assignState.assetIds = Array.from(new Set(idList));
    assignState.assetId = assignState.assetIds.length === 1 ? assignState.assetIds[0] : null;
    assignState.assetList = Array.isArray(assetList) ? assetList : [];
    if (assignAssetSummary) {
      if (assignState.assetIds.length > 1) {
        assignAssetSummary.textContent = `已选 ${assignState.assetIds.length} 件，首件：${primary.asset_no || primaryId} · ${primary.name || "资产"}`;
      } else {
        assignAssetSummary.textContent = `${primary.asset_no || primaryId} · ${primary.name || "资产"}`;
      }
    }
    setAssignDefaults(primary);
    showAssignError("");
    toggleAssignModal(true);
  }

  async function openAssignModal(asset) {
    if (!asset) return;
    openAssignModalWithAssets([asset]);
  }

  async function submitAssign() {
    const selectedAssetIds = assignState.assetIds && assignState.assetIds.length
      ? assignState.assetIds
      : assignState.assetId
      ? [assignState.assetId]
      : [];
    if (!selectedAssetIds.length) return;
    // 使用字符串避免大整数精度丢失
    const userId = assignUserSelect && assignUserSelect.value;
    const deptId = assignDeptSelect && assignDeptSelect.value;
    const location = assignLocationInput && assignLocationInput.value;
    const remark = assignRemarkInput && assignRemarkInput.value;
    if (!userId) {
      showAssignError("请选择领用人");
      return;
    }
    if (!deptId) {
      const selectedUser = resolveSelectedAssignUser(userId);
      const userDeptId = selectedUser && selectedUser.department_id ? String(selectedUser.department_id) : "";
      if (selectedUser && userDeptId) {
        showAssignError("无权限分配资产给其他部门，请选择本部门范围内用户");
      } else if (selectedUser) {
        showAssignError("该用户未分配部门，请先在用户管理中同步企业微信数据");
      } else {
        showAssignError("无权限分配资产给其他部门，请选择本部门范围内用户");
      }
      return;
    }
    if (!location) {
      showAssignError("请填写存放位置");
      return;
    }
    showAssignError("");
    // 分配前对「待领用 / 在用」资产二次确认；待归还资产在打开弹窗及后端接口处直接阻断。
    const NEED_CONFIRM = {
      pending_accept: "待领用（分配将取消原领用人）",
      in_use: "在用（分配将强制回收当前责任人）",
    };
    const groups = { pending_accept: [], in_use: [] };
    selectedAssetIds.forEach((id) => {
      const key = String(id);
      const asset = (assignState.assetList || []).find(
        (a) => String(a.id) === key || a.id_str === key || a._id === key
      ) || assetCache.get(key);
      if (asset && NEED_CONFIRM[asset.status]) {
        groups[asset.status].push(asset.asset_no || asset.name || `#${id}`);
      }
    });
    if (Object.values(groups).some((arr) => arr.length > 0)) {
      const parts = [];
      for (const [status, labels] of Object.entries(groups)) {
        if (labels.length > 0) {
          parts.push(`${NEED_CONFIRM[status]}：${labels.join("、")}`);
        }
      }
      const message = `检测到选中资产中有需要先处理的资产。${parts.join("。")}。确认继续分配吗？`;
      const ok = await modalConfirm(message, { title: "确认分配", confirmText: "继续分配", danger: true });
      if (!ok) return;
    }
    assignModalSubmitBtn && (assignModalSubmitBtn.disabled = true);
    assignModalSubmitBtn && (assignModalSubmitBtn.textContent = "提交中...");
    try {
      const payload = {
        user_id: userId,
        department_id: deptId,
        location: location,
        remark,
        ownership: assignOwnershipSelect ? assignOwnershipSelect.value : "public",
      };
      let response;
      if (selectedAssetIds.length === 1) {
        response = await fetchJSON(`/api/assets/${selectedAssetIds[0]}/allocate`, {
          method: "POST",
          body: JSON.stringify(payload),
        });
      } else {
        response = await fetchJSON(`/api/assets/allocate/batch`, {
          method: "POST",
          body: JSON.stringify({ ...payload, asset_ids: selectedAssetIds.map((id) => String(id)) }),
        });
      }
      if (!response.data || response.data.code !== 0) {
        throw new Error((response.data && response.data.message) || "分配失败");
      }
      // 不阻塞按钮恢复，避免弹窗被遮挡时一直显示“提交中”
      modalAlert("分配已提交，等待对方确认").catch(() => {});
      toggleAssignModal(false);
      loadAssets();
    } catch (err) {
      showAssignError(err.message || "分配失败");
    } finally {
      assignModalSubmitBtn && (assignModalSubmitBtn.disabled = false);
      assignModalSubmitBtn && (assignModalSubmitBtn.textContent = "确认分配");
    }
  }

  if (assignModalCloseBtn) {
    assignModalCloseBtn.addEventListener("click", () => toggleAssignModal(false));
  }
  if (assignModalCancelBtn) {
    assignModalCancelBtn.addEventListener("click", () => toggleAssignModal(false));
  }
  if (assignModal) {
    assignModal.addEventListener("click", (event) => {
      if (event.target === assignModal) {
        toggleAssignModal(false);
      }
    });
  }
  if (assignModalSubmitBtn) {
    assignModalSubmitBtn.addEventListener("click", submitAssign);
  }

  if (editAssetResponsibleUserInput) {
    editAssetResponsibleUserInput.addEventListener("input", () => {
      const selectedUser = findAssignableUserByInput(editAssetResponsibleUserInput.value);
      if (editAssetResponsibleUser) {
        editAssetResponsibleUser.value = selectedUser ? resolveOptionId(selectedUser) : "";
      }
      if (!selectedUser || !editAssetResponsibleDepartment) return;
      const departmentId = String(selectedUser.department_id_str || selectedUser.department_id || "").trim();
      if (departmentId) {
        editAssetResponsibleDepartment.value = departmentId;
      }
    });
    editAssetResponsibleUserInput.addEventListener("change", () => {
      const selectedUser = findAssignableUserByInput(editAssetResponsibleUserInput.value);
      if (editAssetResponsibleUser) {
        editAssetResponsibleUser.value = selectedUser ? resolveOptionId(selectedUser) : "";
      }
      if (!selectedUser || !editAssetResponsibleDepartment) return;
      const departmentId = String(selectedUser.department_id_str || selectedUser.department_id || "").trim();
      if (departmentId) {
        editAssetResponsibleDepartment.value = departmentId;
      }
    });
  }

  if (assignSelectedBtn) {
    assignSelectedBtn.addEventListener("click", async () => {
      if (!isAssignRole) {
        modalAlert("你没有分配权限").catch(() => {});
        return;
      }
      if (selectedIds.size === 0) {
        modalAlert("请先勾选资产").catch(() => {});
        return;
      }
      const assets = [];
      selectedIds.forEach((id) => {
        const asset = assetCache.get(String(id));
        if (asset) {
          assets.push(asset);
        } else {
          assets.push({ id, asset_no: id, name: "资产" });
        }
      });
      openAssignModalWithAssets(assets);
    });
  }

  function triggerAssignUserSearch(event) {
    if (event) {
      event.preventDefault();
    }
    const keyword = assignUserSearchInput ? assignUserSearchInput.value : "";
    applyAssignUserFilter(keyword);
    renderAssignUserOptions();
  }

  if (assignUserSearchBtn) {
    assignUserSearchBtn.addEventListener("click", triggerAssignUserSearch);
  }
  if (assignUserSearchInput) {
    assignUserSearchInput.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        triggerAssignUserSearch();
      }
    });
    const debouncedUserSearch = debounce(() => triggerAssignUserSearch(), 250);
    assignUserSearchInput.addEventListener("input", debouncedUserSearch);
  }
  
  function ensureImportPanelVisible(show = true) {
    if (!importPanel) return;
    toggle(importPanel, !show);
  }

  function focusImportPanel() {
    if (!importPanel || importPanel.classList.contains("hidden")) return;
    importPanel.scrollIntoView({ behavior: "smooth", block: "start" });
  }

  function setImportModalStatus(type = "", message = "") {
    if (!importModalStatus) return;
    if (!message) {
      importModalStatus.textContent = "";
      importModalStatus.className = "alert hidden";
      return;
    }
    const colorMap = {
      success: "alert alert-success",
      error: "alert alert-error",
      info: "alert",
    };
    const klass = colorMap[type] || colorMap.info;
    importModalStatus.className = `${klass}`;
    importModalStatus.textContent = message;
    importModalStatus.classList.remove("hidden");
  }

  function resetImportHeaderPreview() {
    if (!importHeaderPreview || !importHeaderCells) return;
    importHeaderCells.innerHTML = "";
    importHeaderPreview.classList.add("hidden");
  }

  function renderImportHeaderPreview(headers, mismatchIndexes = []) {
    if (!importHeaderPreview || !importHeaderCells) return;
    const mismatchSet = new Set(mismatchIndexes || []);
    const list = Array.isArray(headers) ? headers : [];
    importHeaderCells.innerHTML = list
      .map((text, idx) => {
        const isBad = mismatchSet.has(idx);
        const klass = isBad ? "bg-red-50 border-red-300 text-red-600" : "bg-gray-50 border-gray-200 text-gray-600";
        const label = text && String(text).trim() ? String(text).trim() : "(空)";
        return `<span class="px-2 py-1 rounded-lg border text-xs ${klass}">${escapeHTML(label)}</span>`;
      })
      .join("");
    importHeaderPreview.classList.remove("hidden");
  }

  function setImportModalConfirmVisible(show, label = "完成") {
    if (!importModalConfirmBtn) return;
    if (!show) {
      importModalConfirmBtn.classList.add("hidden");
      importModalConfirmBtn.disabled = true;
      return;
    }
    importModalConfirmBtn.textContent = label;
    importModalConfirmBtn.disabled = false;
    importModalConfirmBtn.classList.remove("hidden");
  }

  function openImportModal(initialMessage = "") {
    if (!importModal) return;
    clearTimeout(importModalTimer);
    importState.file = null;
    importState.errors = [];
    renderImportConflicts([]);
    importModal.classList.remove("hidden");
    importModal.classList.add("flex");
    if (initialMessage) {
      setImportModalStatus("info", initialMessage);
    } else {
      setImportModalStatus("", "");
    }
    resetImportHeaderPreview();
    setImportModalConfirmVisible(false);
    resetImportModalResult();
  }

  function closeImportModal() {
    if (!importModal) return;
    clearTimeout(importModalTimer);
    importState.file = null;
    importState.errors = [];
    renderImportConflicts([]);
    importModal.classList.add("hidden");
    importModal.classList.remove("flex");
    setImportModalStatus("", "");
    resetImportHeaderPreview();
    resetImportModalResult();
  }

  function resetImportModalResult() {
    if (!importModalResult) return;
    importModalResult.classList.add("hidden");
    if (importModalResultSuccess) importModalResultSuccess.textContent = "0";
    if (importModalResultFail) importModalResultFail.textContent = "0";
    if (importModalResultList) {
      importModalResultList.innerHTML = '<li class="text-gray-400">暂无结果</li>';
    }
  }

  function showImportMessage(type, message) {
    if (!importAlert) return;
    const baseClass = "px-4 py-2 rounded-lg text-sm";
    const colorClass =
      type === "error"
        ? "bg-red-50 text-red-700"
        : type === "success"
          ? "bg-emerald-50 text-emerald-700"
          : "bg-blue-50 text-blue-700";
    importAlert.className = `${baseClass} ${colorClass}`;
    importAlert.textContent = message;
    ensureImportPanelVisible(true);
  }

  const importHeaderKeyMap = {
    资产编号: "asset_no",
    型号: "model",
    类别: "category",
    序列号: "sn",
    品牌: "brand",
    状态: "status",
    资产归属: "ownership",
    责任人: "responsible",
    领用部门: "department",
    存放位置: "location",
    CPU: "cpu",
    内存: "memory",
    存储: "storage",
    显卡: "gpu",
    合同编号: "contract_no",
    供应商: "supplier",
    保修年限: "warranty_years",
    保修到期: "warranty_end",
    采购申请单: "purchase_request_no",
    财务资产编号: "finance_asset_no",
    原值: "original_value",
    净值: "net_value",
    发票号: "invoice_no",
  };
  const importHeaderLabelByKey = Object.entries(importHeaderKeyMap).reduce((acc, [label, key]) => {
    acc[key] = label;
    return acc;
  }, {});

  function normalizeImportRowData(raw, headers) {
    let rowData = raw || {};
    if (typeof rowData === "string") {
      try {
        rowData = JSON.parse(rowData) || {};
      } catch (parseErr) {
        rowData = {};
      }
    }
    if (Array.isArray(rowData)) {
      const mapped = {};
      headers.forEach((header, idx) => {
        mapped[header] = rowData[idx] ?? "";
      });
      return mapped;
    }
    const hasHeaderKey = headers.some((header) => Object.prototype.hasOwnProperty.call(rowData, header));
    if (!hasHeaderKey && Object.prototype.hasOwnProperty.call(rowData, "0")) {
      const mapped = {};
      headers.forEach((header, idx) => {
        mapped[header] = rowData[idx] ?? rowData[String(idx)] ?? "";
      });
      return mapped;
    }
    return rowData;
  }

  function getImportRowValue(rowData, header) {
    if (!rowData || typeof rowData !== "object") return "";
    if (Object.prototype.hasOwnProperty.call(rowData, header)) {
      return rowData[header];
    }
    const altKey = importHeaderKeyMap[header];
    if (altKey && Object.prototype.hasOwnProperty.call(rowData, altKey)) {
      return rowData[altKey];
    }
    return "";
  }

  function groupImportErrors(errors, headers) {
    const groups = new Map();
    (errors || []).forEach((err) => {
      const rowKey = String(err.row ?? "-");
      if (!groups.has(rowKey)) {
        groups.set(rowKey, {
          row: err.row ?? "-",
          rowData: normalizeImportRowData(err.row_data || err.rowData || {}, headers),
          fields: new Set(),
          messages: [],
        });
      }
      const group = groups.get(rowKey);
      const fieldLabel = String(err.field || "-").trim();
      if (fieldLabel) {
        fieldLabel
          .split(/[\/、,]/)
          .map((item) => item.trim())
          .filter(Boolean)
          .forEach((item) => group.fields.add(item));
      }
      const message = String(err.message || "-").trim();
      if (message) group.messages.push(message);
    });
    return Array.from(groups.values());
  }

  function renderImportErrors(errors) {
    if (!importErrorTableBody) return;
    const emptyTpl = document.getElementById("tpl-import-error-empty")?.innerHTML || "";
    const rowTpl = document.getElementById("tpl-import-error-row")?.innerHTML || "";
    const headers = Array.isArray(ASSET_IMPORT_HEADERS) ? ASSET_IMPORT_HEADERS : [];
    const colspan = headers.length + 3;

    if (!errors || !errors.length) {
      importErrorTableBody.innerHTML = renderTemplate(emptyTpl, { colspan });
      return;
    }

    if (!rowTpl) {
      importErrorTableBody.innerHTML = renderTemplate(emptyTpl, { colspan });
      return;
    }

    const groupedErrors = groupImportErrors(errors, headers);
    importErrorTableBody.innerHTML = groupedErrors
      .map((err) => {
        const highlightTargets = Array.from(err.fields || [])
          .map((item) => importHeaderLabelByKey[item] || item);
        const rowCells = headers
          .map((header) => {
            const value = getImportRowValue(err.rowData, header);
            const isErrorField = highlightTargets.includes(header);
            const cellClass = isErrorField ? "text-red-600 font-medium" : "text-gray-900";
            return `<td class="px-3 py-2 text-xs ${cellClass}">${escapeHTML(value || "-")}</td>`;
          })
          .join("");

        return renderTemplate(rowTpl, {
          row: escapeHTML(err.row ?? "-"),
          field: escapeHTML(Array.from(err.fields || []).join("、") || "-"),
          message: escapeHTML((err.messages || []).join("；") || "-"),
          rowCells,
        });
      })
      .join("");
  }

  function renderModalResultSummary({ success, fail }) {
    if (!importModalResult) return;
    if (!success && !fail && !importState.errors.length) {
      resetImportModalResult();
      return;
    }
    importModalResult.classList.remove("hidden");
    if (importModalResultSuccess) {
      importModalResultSuccess.textContent = success;
    }
    if (importModalResultFail) {
      importModalResultFail.textContent = fail;
    }
    if (!importModalResultList) return;
    if (fail && importState.errors.length) {
      const tpl = document.getElementById("tpl-import-error-item")?.innerHTML || "";
      importModalResultList.innerHTML = importState.errors
        .map((err) => {
          const row = err.row ? `第${err.row}行` : "未知行";
          const field = err.field || "字段";
          const message = err.message || "出现错误";
          return renderTemplate(tpl, {
            row: escapeHTML(row),
            field: escapeHTML(field),
            message: escapeHTML(message),
          });
        })
        .join("");
      return;
    }
    if (success) {
      importModalResultList.innerHTML = `<li class="text-sm text-emerald-600">已成功导入 ${success} 条记录。</li>`;
    } else {
      importModalResultList.innerHTML = '<li class="text-gray-400">暂无结果</li>';
    }
  }

  function updateImportResult(result) {
    const success = Number(result.success_count) || 0;
    const fail = Number(result.fail_count) || 0;
    const newCount = Number(result.new_count) || 0;
    const updatedCount = Number(result.updated_count) || 0;
    const unchangedCount = Number(result.unchanged_count) || 0;
    const skippedChangeCount = Number(result.skipped_change_count) || 0;
    importState.errors = Array.isArray(result.errors) ? result.errors : [];
    if (importSuccessSpan) importSuccessSpan.textContent = success;
    if (importFailSpan) importFailSpan.textContent = fail;
    renderImportErrors(importState.errors);
    ensureImportPanelVisible(fail > 0 || success > 0 || newCount > 0 || updatedCount > 0 || importState.errors.length > 0);
    const hasErrors = importState.errors.length > 0;
    if (downloadErrorsBtn) toggle(downloadErrorsBtn, hasErrors);
    if (importModalDownloadBtn) toggle(importModalDownloadBtn, hasErrors);

    if (result && result.need_confirm) {
      const previews = Array.isArray(result.change_previews) ? result.change_previews : [];
      renderImportConflicts(previews, result);
      setImportModalStatus(
        "info",
        `检测完成：新增 ${newCount} 条，变更 ${updatedCount} 条，无变化 ${unchangedCount} 条，错误 ${fail} 条。请确认需要导入的变更。`
      );
      setImportModalConfirmVisible(false);
      renderModalResultSummary({ success, fail });
      return;
    } else {
      renderImportConflicts([]);
    }
    const skippedText = skippedChangeCount ? `，跳过变更 ${skippedChangeCount} 条` : "";
    const summaryText = `新增 ${newCount} 条，变更 ${updatedCount} 条，无变化 ${unchangedCount} 条${skippedText}`;
    const message = fail
      ? `导入完成：${summaryText}，失败 ${fail} 条，请修正后重新上传。`
      : `导入完成：${summaryText}。`;
    const modalMessage = message;
    setImportModalStatus(fail ? "error" : "success", modalMessage);
    setImportModalConfirmVisible(true, fail ? "知道了" : "完成");
    showImportMessage(fail ? "error" : "success", message);
    focusImportPanel();
    renderModalResultSummary({ success, fail });
  }

  function downloadImportErrors() {
    if (!Array.isArray(importState.errors) || importState.errors.length === 0) {
      showImportMessage && showImportMessage("info", "暂无可下载的错误记录");
      return;
    }

    const detailHeaders = Array.isArray(ASSET_IMPORT_HEADERS) ? ASSET_IMPORT_HEADERS : [];
    const headers = [...detailHeaders, "行", "字段", "错误信息"];
    const groupedErrors = groupImportErrors(importState.errors, detailHeaders);
    const headerHtml = headers
      .map((header) => `<th style="border:1px solid #e5e7eb;padding:6px 8px;font-weight:600;">${escapeHTML(header)}</th>`)
      .join("");

    const rowsHtml = groupedErrors
      .map((err) => {
        const highlightTargets = new Set(
          Array.from(err.fields || []).map((item) => importHeaderLabelByKey[item] || item)
        );
        const detailValues = detailHeaders.map((header) => {
          const value = getImportRowValue(err.rowData, header) ?? "";
          const isErrorField = highlightTargets.has(header);
          const color = isErrorField ? "#dc2626" : "#111827";
          const weight = isErrorField ? "600" : "400";
          return `<td style="border:1px solid #e5e7eb;padding:6px 8px;color:${color};font-weight:${weight};">${escapeHTML(
            value || "-"
          )}</td>`;
        });
        const rowValue = err.row ?? "";
        const fieldValue = Array.from(err.fields || []).join("、") || "-";
        const messageValue = (err.messages || []).join("；") || "-";
        const errorCellStyle = "border:1px solid #e5e7eb;padding:6px 8px;color:#dc2626;font-weight:600;";
        return `<tr>${detailValues.join("")}`
          + `<td style="${errorCellStyle}">${escapeHTML(rowValue)}</td>`
          + `<td style="${errorCellStyle}">${escapeHTML(fieldValue)}</td>`
          + `<td style="${errorCellStyle}">${escapeHTML(messageValue)}</td>`
          + `</tr>`;
      })
      .join("");

    const html = `<!DOCTYPE html>
<html>
<head>
  <meta charset="utf-8" />
</head>
<body>
  <table style="border-collapse:collapse;">
    <thead><tr>${headerHtml}</tr></thead>
    <tbody>${rowsHtml}</tbody>
  </table>
</body>
</html>`;
    downloadBlob(
      new Blob([html], { type: "application/vnd.ms-excel;charset=utf-8;" }),
      `资产导入错误_${Date.now()}.xls`
    );
  }

  async function validateImportFile(file) {
    if (!window.AssetXLSX) {
      throw new Error("本地Excel解析器缺失，无法校验表头");
    }
    await window.AssetXLSX.validateHeaders(file, ASSET_IMPORT_HEADERS);
  }

  function applyImportHeaderErrors(details) {
    const mismatches = (details && details.mismatches) || [];
    const mismatchIndexes = mismatches.map((item) => Number(item.index) || 0);
    const actualHeaders = (details && details.actual) || [];
    renderImportHeaderPreview(actualHeaders, mismatchIndexes);
    importState.errors = mismatches.map((item) => {
      const index = Number(item.index) || 0;
      const colLabel = `第${index + 1}列`;
      const expected = item.expected || "";
      const actual = item.actual || "";
      return {
        row: "表头",
        field: colLabel,
        message: `期望“${expected}”，实际“${actual || "空"}”`,
        row_data: {
          期望: expected,
          实际: actual || "",
        },
      };
    });
    renderImportErrors(importState.errors);
    ensureImportPanelVisible(true);
    const hasErrors = importState.errors.length > 0;
    if (downloadErrorsBtn) toggle(downloadErrorsBtn, hasErrors);
    if (importModalDownloadBtn) toggle(importModalDownloadBtn, hasErrors);
    renderModalResultSummary({ success: 0, fail: importState.errors.length });
  }

  async function uploadImportFile(file) {
    const formData = new FormData();
    formData.append("file", file);
    formData.append("mode", "preview");
    const response = await fetch("/api/assets/import", {
      method: "POST",
      body: formData,
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok || payload.code !== 0) {
      const msg = (payload && payload.message) || "导入失败，请稍后重试";
      throw new Error(msg);
    }
    return (payload && payload.data) || {};
  }

  async function uploadImportFileWithConfirm(file, options) {
    const formData = new FormData();
    formData.append("file", file);
    formData.append("mode", "commit");
    formData.append("confirm", "1");
    if (options && options.replace_all) {
      formData.append("confirm_changes", "all");
    }
    const rows = (options && Array.isArray(options.replace_rows) && options.replace_rows) || [];
    // Keep large selections below Go's multipart field limit.
    if (rows.length) formData.append("change_rows", rows.join(","));
    const response = await fetch("/api/assets/import", {
      method: "POST",
      body: formData,
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok || payload.code !== 0) {
      const msg = (payload && payload.message) || "导入失败，请稍后重试";
      throw new Error(msg);
    }
    return (payload && payload.data) || {};
  }

  async function finalizeAssetImport(result) {
    setImportModalStatus("info", "导入已提交，正在刷新列表...");
    try {
      await loadAssets();
      const receiveConfirmSummary = await promptImportReceiveConfirmIfNeeded(result);
      const receiveFailed = receiveConfirmSummary && receiveConfirmSummary.requested && receiveConfirmSummary.failedAssets > 0;
      const receiveTip = receiveConfirmSummary && receiveConfirmSummary.requested
        ? (receiveFailed
          ? `；领用确认已发送 ${receiveConfirmSummary.successAssets} 条，失败 ${receiveConfirmSummary.failedAssets} 条`
          : `；领用确认已发送 ${receiveConfirmSummary.successAssets} 条`)
        : (receiveConfirmSummary && receiveConfirmSummary.requested === false
          ? "；已跳过发送领用确认"
          : "");
      const msg = result.fail_count
        ? `部分数据导入失败，请查看下方错误明细${receiveTip}。`
        : `导入完成${receiveTip}。`;
      setImportModalStatus((result.fail_count || receiveFailed) ? "error" : "success", msg);
      clearTimeout(importModalTimer);
      importModalTimer = setTimeout(() => {
        if (!result.fail_count && !receiveFailed) {
          closeImportModal();
        }
      }, 2200);
    } catch (refreshErr) {
      setImportModalStatus(
        "error",
        `导入成功，但刷新列表失败：${refreshErr.message || "请手动刷新。"}`
      );
    }
  }

  async function handleConfirmImportReplace(replaceAll, importNewOnly = false) {
    if (!importState.file) {
      setImportModalStatus("error", "请先选择导入文件");
      setImportModalConfirmVisible(true, "知道了");
      return;
    }
    const panel = ensureImportConflictPanel();
    const hint = panel ? qs("#importConflictHint", panel) : null;
    let replaceRows = [];
    if (!replaceAll && !importNewOnly && panel) {
      replaceRows = qsa("[data-import-conflict-row]:checked", panel)
        .map((el) => Number(el.dataset.importConflictRow) || 0)
        .filter((row) => row > 0);
      replaceRows = Array.from(new Set(replaceRows)).sort((a, b) => a - b);
      if (!replaceRows.length) {
        if (hint) {
          hint.textContent = "请至少选择一条需要导入的变更记录";
          hint.classList.remove("hidden");
        }
        return;
      }
    }
    if (hint) hint.classList.add("hidden");
    setImportModalStatus("info", importNewOnly ? "正在导入新增数据..." : "正在导入已确认的变更数据...");
    try {
      const result = await uploadImportFileWithConfirm(importState.file, {
        replace_all: Boolean(replaceAll),
        replace_rows: replaceRows,
      });
      updateImportResult(result);
      if (result && result.need_confirm) {
        return;
      }
      await finalizeAssetImport(result);
    } catch (err) {
      setImportModalStatus("error", err.message || "导入失败");
      setImportModalConfirmVisible(true, "知道了");
      showImportMessage("error", err.message || "导入失败");
      focusImportPanel();
    }
  }

  async function handleImportFileChange(event) {
    const file = event.target.files && event.target.files[0];
    event.target.value = "";
    if (!file) return;

    importState.file = file;
    ensureImportPanelVisible(true);
    setImportModalConfirmVisible(false);
    setImportModalStatus("info", "正在校验模板，请稍候...");
    showImportMessage("info", "正在校验并上传，请稍候...");
    try {
      await validateImportFile(file);
      setImportModalStatus("info", "校验通过，正在上传...");
    } catch (err) {
      if (err && err.code === "header_mismatch" && err.details) {
        applyImportHeaderErrors(err.details);
        setImportModalStatus("error", "表头格式不正确，请查看错误详情并下载修正模板");
        setImportModalConfirmVisible(true, "知道了");
        showImportMessage("error", "表头格式不正确，已列出错误明细，可下载错误列表");
        focusImportPanel();
        return;
      }
      setImportModalStatus("error", err.message || "文件格式校验失败");
      showImportMessage("error", err.message || "文件格式校验失败");
      return;
    }
    try {
      let result = await uploadImportFile(file);
      updateImportResult(result);

      if (result && result.need_confirm) {
        // Existing assets are never changed until the operator confirms rows here.
        return;
      }
      const newCount = Number(result && result.new_count) || 0;
      if (newCount <= 0) {
        const failCount = Number(result && result.fail_count) || 0;
        const unchangedCount = Number(result && result.unchanged_count) || 0;
        setImportModalStatus(
          failCount ? "error" : "info",
          failCount
            ? `检测完成：没有可导入数据，存在 ${failCount} 条错误。`
            : `检测完成：没有新增或变更数据，无变化 ${unchangedCount} 条。`
        );
        setImportModalConfirmVisible(true, "完成");
        focusImportPanel();
        return;
      }

      setImportModalStatus("info", `检测到 ${newCount} 条新增数据，正在导入...`);
      result = await uploadImportFileWithConfirm(file, { replace_rows: [] });
      updateImportResult(result);
      await finalizeAssetImport(result);
    } catch (err) {
      setImportModalStatus("error", err.message || "导入失败");
      setImportModalConfirmVisible(true, "知道了");
      showImportMessage("error", err.message || "导入失败");
      focusImportPanel();
    }
  }

  if (importBtn) {
    importBtn.addEventListener("click", () => {
      if (!canImportData) {
        modalAlert("你没有导入权限").catch(() => {});
        return;
      }
      openImportModal("请选择要导入的 Excel 文件");
      if (!window.AssetXLSX) {
        setImportModalStatus("error", "本地Excel解析器缺失，无法执行导入");
        return;
      }
      if (importFileInput) {
        importFileInput.click();
      }
    });
  }

  if (importModalSelectBtn && importFileInput) {
    importModalSelectBtn.addEventListener("click", () => {
      if (!window.AssetXLSX) {
        setImportModalStatus("error", "本地Excel解析器缺失，无法执行导入");
        return;
      }
      importFileInput.click();
    });
    importFileInput.addEventListener("change", handleImportFileChange);
  }

  if (importModalCancelBtn) {
    importModalCancelBtn.addEventListener("click", closeImportModal);
  }

  if (importModalCloseBtn) {
    importModalCloseBtn.addEventListener("click", closeImportModal);
  }

  if (importModalConfirmBtn) {
    importModalConfirmBtn.addEventListener("click", closeImportModal);
  }

  // 变更确认相关事件（动态面板）
  if (importModal) {
    importModal.addEventListener("click", (evt) => {
      const selectAll = evt.target && evt.target.id === "importConflictSelectAll";
      if (selectAll) {
        const panel = ensureImportConflictPanel();
        const checked = Boolean(evt.target.checked);
        qsa("[data-import-conflict-row]", panel).forEach((el) => (el.checked = checked));
        return;
      }
      if (evt.target && evt.target.id === "importConflictReplaceAll") {
        handleConfirmImportReplace(true);
        return;
      }
      if (evt.target && evt.target.id === "importConflictNewOnly") {
        handleConfirmImportReplace(false, true);
        return;
      }
      if (evt.target && evt.target.id === "importConflictConfirm") {
        handleConfirmImportReplace(false);
        return;
      }
    });
  }

  if (importModal) {
    importModal.addEventListener("click", (event) => {
      if (event.target === importModal) {
        closeImportModal();
      }
    });
  }

  const downloadButtons = [downloadErrorsBtn, importModalDownloadBtn].filter(Boolean);
  downloadButtons.forEach((btn) => btn.addEventListener("click", downloadImportErrors));
}
