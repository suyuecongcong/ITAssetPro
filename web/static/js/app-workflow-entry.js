// 采购入库页


function initPurchaseEntryPage() {
  const form = qs("#purchaseForm");
  if (!form) return;
  const addBtn = qs("#addAssetBtn");
  const downloadTemplateBtn = qs("#downloadPurchaseTemplateBtn");
  const importExcelBtn = qs("#importPurchaseExcelBtn");
  const excelInput = qs("#purchaseExcelInput");
  const importInfo = qs("#purchaseImportInfo");
  const importPreview = qs("#purchaseImportPreview");
  const importPreviewBody = qs("#purchaseImportPreviewBody");
  const listContainer = qs("#assetListContainer");
  const errorBox = qs("#purchaseError");
  const successBox = qs("#purchaseSuccess");
  const supplierDatalist = qs("#supplierOptions");
  const supplierInput = form.supplier;
  const categoriesDataset = parseJSONDataset(form.dataset.categories, []);
  const departmentsDataset = parseJSONDataset(form.dataset.departments, []);
  const storageLocationsDataset = parseJSONDataset(form.dataset.storageLocations, []);
  const categoryOptions = categoriesDataset.length
    ? categoriesDataset
    : Object.entries(CATEGORY_NAME).map(([value, label]) => ({ value, label }));

  const departments = Array.isArray(departmentsDataset) ? departmentsDataset : [];
  const deptMap = new Map();
  departments.forEach((dept) => {
    if (!dept || dept.id == null) return;
    deptMap.set(String(dept.id), dept);
  });
  const getDepartmentPathName = (dept) => {
    if (!dept) return "";
    const visited = new Set();
    const names = [];
    let current = dept;
    while (current && current.id != null && !visited.has(String(current.id))) {
      visited.add(String(current.id));
      const name = String(current.name || "").trim();
      if (name) names.unshift(name);
      const parentID = current.parent_id == null ? "" : String(current.parent_id);
      if (!parentID) break;
      current = deptMap.get(parentID);
    }
    return names.join("/") || String(dept.name || "").trim();
  };
  const departmentLabelByID = new Map();
  const departmentOptionsHTML = departments
    .filter((dept) => dept && dept.id != null)
    .sort((a, b) => Number(a.id || 0) - Number(b.id || 0))
    .map((dept) => {
      const idText = String(dept.id);
      const label = getDepartmentPathName(dept);
      departmentLabelByID.set(idText, label);
      return `<option value="${escapeHTML(idText)}">${escapeHTML(label)}</option>`;
    })
    .join("");
  const getDepartmentDisplay = (departmentID, fallback = "") => {
    const key = String(Number(departmentID) || 0);
    if (departmentLabelByID.has(key)) return departmentLabelByID.get(key) || "";
    return String(fallback || "").trim();
  };
  const storageLocations = Array.isArray(storageLocationsDataset) ? storageLocationsDataset : [];
  const locationOptionsHTML = storageLocations
    .map((location) => String(location && location.name ? location.name : "").trim())
    .filter((name, index, list) => name && list.indexOf(name) === index)
    .sort((a, b) => a.localeCompare(b, "zh-Hans-CN"))
    .map((name) => `<option value="${escapeHTML(name)}">${escapeHTML(name)}</option>`)
    .join("");

  const getDefaultCategory = () => (categoryOptions[0] ? categoryOptions[0].value : "NB");
  const createAsset = () => ({
    department_id: 0,
    location: "",
    category: getDefaultCategory(),
    name: "",
    quantity: 1,
    price: 0,
    purchase_request_no: "",
    warranty_years: 1,
    asset_type: "fixed",
    brand: "",
    model: "",
    remark: "",
  });
  let assetList = [createAsset()];
  const importHeaders = ["类别", "名称", "数量", "单价", "采购申请单号", "保修年限", "部门", "采购地点", "资产类型", "品牌", "型号", "备注"];

  function setImportInfo(message = "", isError = false) {
    if (!importInfo) return;
    if (!message) {
      importInfo.classList.add("hidden");
      importInfo.textContent = "";
      importInfo.className = "hidden mb-3 p-2 rounded bg-purple-50 text-purple-700 text-sm";
      return;
    }
    importInfo.textContent = message;
    importInfo.className = `mb-3 p-2 rounded text-sm ${
      isError ? "bg-red-50 text-red-700" : "bg-purple-50 text-purple-700"
    }`;
  }

  function renderImportPreview(list) {
    if (!importPreview || !importPreviewBody) return;
    if (!Array.isArray(list) || !list.length) {
      importPreview.classList.add("hidden");
      importPreviewBody.innerHTML = "";
      return;
    }
    importPreviewBody.innerHTML = list
      .map(
        (item) => `
          <tr>
            <td class="px-3 py-2">${escapeHTML(getCategoryName(item.category))}</td>
            <td class="px-3 py-2">${escapeHTML(item.name || "")}</td>
            <td class="px-3 py-2 text-right">${escapeHTML(String(Number(item.quantity) || 0))}</td>
            <td class="px-3 py-2 text-right">${escapeHTML(String(Number(item.price || 0).toFixed(2)))}</td>
            <td class="px-3 py-2">${escapeHTML(item.purchase_request_no || "-")}</td>
            <td class="px-3 py-2 text-right">${escapeHTML(`${Number(item.warranty_years) || 0}`)}</td>
            <td class="px-3 py-2">${escapeHTML(getDepartmentDisplay(item.department_id, item.department_name) || "-")}</td>
            <td class="px-3 py-2">${escapeHTML(item.location || "-")}</td>
            <td class="px-3 py-2">${escapeHTML(item.asset_type === "general" ? "通用资产" : "固定资产")}</td>
            <td class="px-3 py-2">${escapeHTML(item.brand || "")}</td>
            <td class="px-3 py-2">${escapeHTML(item.model || "")}</td>
            <td class="px-3 py-2">${escapeHTML(item.remark || "")}</td>
          </tr>
        `
      )
      .join("");
    importPreview.classList.remove("hidden");
  }

  async function downloadPurchaseTemplate() {
    try {
      const res = await fetch("/api/workflow/purchase-entry/template", { credentials: "include" });
      if (!res.ok) throw new Error("模板下载失败");
      const blob = await res.blob();
      const url = URL.createObjectURL(blob);
      downloadFile(url, "采购入库导入模板.xlsx");
    } catch (err) {
      setImportInfo(err.message || "模板下载失败", true);
    }
  }

  async function importPurchaseExcel(file) {
    if (!file) return;
    if (!/\.xlsx$/i.test(file.name || "")) {
      setImportInfo("仅支持 .xlsx 文件", true);
      return;
    }
    try {
      setImportInfo("正在解析Excel，请稍候...");
      if (window.AssetXLSX && typeof window.AssetXLSX.validateHeaders === "function") {
        await window.AssetXLSX.validateHeaders(file, importHeaders);
      }

      const formData = new FormData();
      formData.append("file", file);
      const res = await fetch("/api/workflow/purchase-entry/import-preview", {
        method: "POST",
        body: formData,
        credentials: "include",
      });
      const resp = await res.json().catch(() => ({}));
      if (!resp || resp.code !== 0) {
        throw new Error((resp && resp.message) || "导入失败");
      }

      const imported = (resp.data && Array.isArray(resp.data.asset_list) ? resp.data.asset_list : [])
        .map((item) => ({
          department_id: Number(item.department_id) || 0,
          department_name: item.department_name || "",
          location: String(item.location || "").trim(),
          category: item.category || getDefaultCategory(),
          name: item.name || "",
          quantity: Number(item.quantity) || 1,
          price: Number(item.price) || 0,
          purchase_request_no: String(item.purchase_request_no || "").trim(),
          warranty_years: Number(item.warranty_years) || 1,
          asset_type: item.asset_type || "fixed",
          brand: item.brand || "",
          model: item.model || "",
          remark: item.remark || "",
        }))
        .filter((item) => item.department_id > 0 && item.location && item.name && item.quantity > 0 && item.warranty_years > 0);

      if (!imported.length) {
        throw new Error("Excel中没有可导入的有效数据");
      }
      assetList = imported;
      renderAssetList();
      renderImportPreview(imported);
      setImportInfo(`导入成功，共 ${imported.length} 行，已回填到资产清单。`);
    } catch (err) {
      setImportInfo(err.message || "导入失败", true);
    }
  }

  function renderAssetList() {
    if (!listContainer) return;
    const tpl = qs('#purchaseAssetTemplate');
    if (!tpl || !tpl.content) return;

    const frag = document.createDocumentFragment();
    assetList.forEach((asset, index) => {
      const clone = tpl.content.firstElementChild.cloneNode(true);
      clone.dataset.index = String(index);

      const categorySelect = clone.querySelector('[data-field="category"]');
      const departmentSelect = clone.querySelector('[data-field="department_id"]');
      const locationSelect = clone.querySelector('[data-field="location"]');
      if (departmentSelect) {
        const selectedDeptID = String(Number(asset.department_id) || 0);
        departmentSelect.innerHTML = `<option value="">请选择部门</option>${departmentOptionsHTML}`;
        departmentSelect.value = selectedDeptID && selectedDeptID !== "0" ? selectedDeptID : "";
      }
      if (locationSelect) {
        const selectedLocation = String(asset.location || "").trim();
        locationSelect.innerHTML = `<option value="">请选择采购地点</option>${locationOptionsHTML}`;
        locationSelect.value = selectedLocation;
      }
      if (categorySelect) {
        categorySelect.innerHTML = categoryOptions
          .map(
            (opt) => `<option value="${opt.value}" ${asset.category === opt.value ? "selected" : ""}>${escapeHTML(
              opt.label || getCategoryName(opt.value)
            )}</option>`
          )
          .join('');
      }

      const setValue = (selector, value) => {
        const el = clone.querySelector(selector);
        if (el) el.value = value;
      };

      setValue('[data-field="name"]', asset.name || '');
      setValue('[data-field="quantity"]', asset.quantity || 1);
      setValue('[data-field="price"]', asset.price || 0);
      setValue('[data-field="purchase_request_no"]', asset.purchase_request_no || '');
      setValue('[data-field="warranty_years"]', Number(asset.warranty_years) || 1);
      setValue('[data-field="asset_type"]', asset.asset_type || 'fixed');
      setValue('[data-field="brand"]', asset.brand || '');
      setValue('[data-field="model"]', asset.model || '');
      setValue('[data-field="remark"]', asset.remark || '');

      const removeBtn = clone.querySelector('.remove-asset');
      if (removeBtn) removeBtn.disabled = assetList.length === 1;

      frag.appendChild(clone);
    });

    listContainer.innerHTML = '';
    listContainer.appendChild(frag);

    qsa('[data-field]', listContainer).forEach((element) => {
      element.addEventListener('input', () => handleAssetChange(element));
      element.addEventListener('change', () => handleAssetChange(element));
    });

    qsa('.remove-asset', listContainer).forEach((btn) => {
      btn.addEventListener('click', () => {
        const index = Number(btn.closest('[data-index]').dataset.index);
        if (assetList.length > 1) {
          assetList.splice(index, 1);
          renderAssetList();
        }
      });
    });
  }

  function handleAssetChange(element) {
    const wrapper = element.closest("[data-index]");
    if (!wrapper) return;
    const index = Number(wrapper.dataset.index);
    const field = element.dataset.field;
    const value = field === "quantity" || field === "price" || field === "warranty_years" ? Number(element.value) : element.value;
    assetList[index][field] = value;
  }

  function buildPurchaseCheckModalBody(checkRows) {
    const container = document.createElement("div");
    container.className = "space-y-3 max-h-[60vh] overflow-y-auto";
    const title = document.createElement("p");
    title.className = "text-sm text-gray-600";
    title.textContent = "请确认每行资产的待处理人（资产管理员 / IT工程师 / 财务）：";
    container.appendChild(title);

    (Array.isArray(checkRows) ? checkRows : []).forEach((row) => {
      const card = document.createElement("div");
      card.className = "rounded-lg border border-gray-200 bg-gray-50 p-3";
      const rowTitle = document.createElement("div");
      rowTitle.className = "text-sm font-medium text-gray-800 mb-2";
      const rowNo = Number(row && row.row_no) || 0;
      const assetName = String((row && row.asset_name) || "").trim() || "-";
      const deptName = String((row && row.department_name) || "").trim() || "-";
      const locationName = String((row && row.location) || "").trim() || "-";
      rowTitle.textContent = `第${rowNo}行 · ${assetName} · 采购部门：${deptName} · 采购地点：${locationName}`;
      card.appendChild(rowTitle);

      const roleList = document.createElement("div");
      roleList.className = "space-y-1";
      const roles = Array.isArray(row && row.roles) ? row.roles : [];
      roles.forEach((roleItem) => {
        const roleName = String((roleItem && roleItem.role_name) || "").trim() || "角色";
        const resolvedDept = String((roleItem && roleItem.resolved_department_name) || "").trim();
        const resolvedLocation = String((roleItem && roleItem.resolved_location_name) || "").trim();
        const users = Array.isArray(roleItem && roleItem.users)
          ? roleItem.users
              .map((user) => String((user && user.name) || "").trim())
              .filter((name) => name)
          : [];

        const line = document.createElement("div");
        line.className = "text-xs text-gray-700";
        const scopeTip = resolvedLocation && resolvedLocation !== locationName
          ? `（上级地点：${resolvedLocation}）`
          : resolvedDept && resolvedDept !== deptName
          ? `（上级部门：${resolvedDept}）`
          : "";
        line.textContent = `${roleName}${scopeTip}：${users.length ? users.join(" / ") : "-"}`;
        roleList.appendChild(line);
      });
      card.appendChild(roleList);
      container.appendChild(card);
    });

    return container;
  }

  async function previewPurchaseAssignees(payload) {
    const { data } = await fetchJSON("/api/workflow/purchase-entry", {
      method: "POST",
      body: JSON.stringify({ ...payload, dry_run: true }),
    });
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "提交前检查失败");
    }
    const body = data.data && typeof data.data === "object" ? data.data : data;
    return Array.isArray(body.check_rows) ? body.check_rows : [];
  }

  if (addBtn) {
    addBtn.addEventListener("click", () => {
      assetList.push(createAsset());
      renderAssetList();
    });
  }

  if (downloadTemplateBtn) {
    downloadTemplateBtn.addEventListener("click", () => {
      downloadPurchaseTemplate();
    });
  }

  if (importExcelBtn && excelInput) {
    importExcelBtn.addEventListener("click", () => {
      excelInput.value = "";
      excelInput.click();
    });
    excelInput.addEventListener("change", async (e) => {
      const file = e.target && e.target.files ? e.target.files[0] : null;
      await importPurchaseExcel(file);
    });
  }

  async function loadSuppliers(keyword = "") {
    try {
      const query = keyword ? `?keyword=${encodeURIComponent(keyword)}` : "";
      const { data: resp } = await fetchJSON(`/api/suppliers${query}`);
      if (!resp || resp.code !== 0) return;

      const extractList = (payload) => {
        if (!payload) return [];
        if (Array.isArray(payload)) return payload;
        if (payload && Array.isArray(payload.items)) return payload.items;
        return [];
      };

      const list = extractList(resp.data) || extractList(resp);
      if (!Array.isArray(list) || list.length === 0) return;
      if (supplierDatalist) {
        supplierDatalist.innerHTML = list
          .map((item) => `<option value="${escapeHTML(item.name || "")}" data-address="${escapeHTML(item.address || "")}" data-contact="${escapeHTML(item.contact || "")}" data-phone="${escapeHTML(item.phone || "")}"></option>`)
          .join("");
      }
    } catch (err) {
      // 忽略补全错误
    }
  }

  if (supplierInput && supplierDatalist) {
    loadSuppliers();
    supplierInput.addEventListener(
      "input",
      debounce((e) => {
        const kw = e.target.value || "";
        loadSuppliers(kw.trim());
        const match = Array.from(supplierDatalist.options).find((opt) => opt.value === kw.trim());
        if (match) {
          if (form.supplier_address) form.supplier_address.value = match.dataset.address || "";
          if (form.supplier_contact) form.supplier_contact.value = match.dataset.contact || "";
          if (form.supplier_phone) form.supplier_phone.value = match.dataset.phone || "";
        }
      }, 250)
    );
  }

  function buildPurchasePayload() {
    return {
      contract_name: form.contract_name.value.trim(),
      contract_no: form.contract_no.value.trim(),
      supplier: form.supplier.value.trim(),
      supplier_address: form.supplier_address.value.trim(),
      supplier_contact: form.supplier_contact.value.trim(),
      supplier_phone: form.supplier_phone.value.trim(),
      check_appearance: form.check_appearance.value,
      check_attachment: form.check_attachment.value,
      check_config: form.check_config.value,
      check_safety: form.check_safety.value,
      check_aftersale: form.check_aftersale.value,
      check_function: form.check_function.value,
      check_performance: form.check_performance.value,
      check_compatibility: form.check_compatibility.value,
      check_other: form.check_other.value,
      asset_list: assetList.map((item) => ({
        department_id: Number(item.department_id) || 0,
        location: String(item.location || "").trim(),
        category: item.category,
        name: item.name,
        quantity: Number(item.quantity) || 1,
        price: Number(item.price) || 0,
        purchase_request_no: String(item.purchase_request_no || "").trim(),
        warranty_years: Number(item.warranty_years) || 0,
        is_fixed_asset: (item.asset_type || 'fixed') !== 'general',
        brand: item.brand || "",
        model: item.model || "",
        remark: item.remark || "",
      })),
    };
  }

  // ---- 撤回后重新编辑模式：回填原单数据，提交走 HandleStep 继续原流程 ----
  let editWorkflow = null;
  const editDataEl = qs("#purchaseEditData");
  if (editDataEl && editDataEl.textContent) {
    try { editWorkflow = JSON.parse(editDataEl.textContent); } catch (e) { editWorkflow = null; }
  }
  if (editWorkflow && editWorkflow.form_data) {
    const fd = editWorkflow.form_data;
    ["contract_name", "contract_no", "supplier", "supplier_address", "supplier_contact", "supplier_phone",
      "check_appearance", "check_attachment", "check_config", "check_safety", "check_aftersale",
      "check_function", "check_performance", "check_compatibility", "check_other"].forEach((key) => {
      if (form[key] && fd[key] != null) form[key].value = fd[key];
    });
    if (Array.isArray(fd.asset_list) && fd.asset_list.length) {
      assetList = fd.asset_list.map((item) => ({
        department_id: Number(item.department_id) || 0,
        location: String(item.location || "").trim(),
        category: item.category || getDefaultCategory(),
        name: item.name || "",
        quantity: Number(item.quantity) || 1,
        price: Number(item.price) || 0,
        purchase_request_no: String(item.purchase_request_no || "").trim(),
        warranty_years: Number(item.warranty_years) || 1,
        asset_type: item.is_fixed_asset === false ? "general" : "fixed",
        brand: item.brand || "",
        model: item.model || "",
        remark: item.remark || "",
      }));
    }
    const submitBtnEl = qs("#purchaseSubmit");
    if (submitBtnEl) submitBtnEl.textContent = "重新提交";
  }

  // ---- 草稿暂存/恢复 ----
  let loadedDraftId = 0;
  const draftBanner = qs("#purchaseDraftBanner");
  const draftBannerText = qs("#purchaseDraftBannerText");

  function restorePurchaseDraft(draft) {
    let payload = null;
    try { payload = JSON.parse(draft.payload || "{}"); } catch (e) { payload = null; }
    if (!payload) return;
    loadedDraftId = Number(draft.id) || 0;
    ["contract_name", "contract_no", "supplier", "supplier_address", "supplier_contact", "supplier_phone",
      "check_appearance", "check_attachment", "check_config", "check_safety", "check_aftersale",
      "check_function", "check_performance", "check_compatibility", "check_other"].forEach((key) => {
      if (form[key] && payload[key] != null) form[key].value = payload[key];
    });
    if (Array.isArray(payload.asset_list) && payload.asset_list.length) {
      assetList = payload.asset_list.map((item) => ({
        department_id: Number(item.department_id) || 0,
        location: String(item.location || "").trim(),
        category: item.category || getDefaultCategory(),
        name: item.name || "",
        quantity: Number(item.quantity) || 1,
        price: Number(item.price) || 0,
        purchase_request_no: String(item.purchase_request_no || "").trim(),
        warranty_years: Number(item.warranty_years) || 1,
        asset_type: item.is_fixed_asset === false ? "general" : "fixed",
        brand: item.brand || "",
        model: item.model || "",
        remark: item.remark || "",
      }));
      renderAssetList();
    }
    if (draftBanner) draftBanner.classList.add("hidden");
  }

  async function checkPurchaseDraft() {
    try {
      const { data } = await fetchJSON("/api/workflow/drafts?business_type=purchase_entry");
      const drafts = data && data.code === 0 && Array.isArray(data.data) ? data.data : [];
      if (!drafts.length || !draftBanner) return;
      const latest = drafts[0];
      const when = String(latest.updated_at || "").replace("T", " ").slice(0, 16);
      if (draftBannerText) {
        draftBannerText.textContent = `检测到暂存的草稿「${latest.title || "未命名"}」（${when}），共 ${drafts.length} 份`;
      }
      draftBanner.classList.remove("hidden");
      const restoreBtn = qs("#purchaseDraftRestore");
      const dismissBtn = qs("#purchaseDraftDismiss");
      if (restoreBtn) restoreBtn.addEventListener("click", () => restorePurchaseDraft(latest));
      if (dismissBtn) dismissBtn.addEventListener("click", () => draftBanner.classList.add("hidden"));
    } catch (_) {}
  }

  async function savePurchaseDraft() {
    const draftBtn = qs("#purchaseDraftSave");
    if (draftBtn) draftBtn.disabled = true;
    try {
      const payload = buildPurchasePayload();
      const isUpdate = loadedDraftId > 0;
      const url = isUpdate ? `/api/workflow/drafts/${loadedDraftId}` : "/api/workflow/drafts";
      const { data } = await fetchJSON(url, {
        method: isUpdate ? "PUT" : "POST",
        body: JSON.stringify({ business_type: "purchase_entry", payload }),
      });
      if (!data || data.code !== 0) throw new Error((data && data.message) || "暂存失败");
      if (!isUpdate && data.data && data.data.id) loadedDraftId = Number(data.data.id) || 0;
      if (successBox) {
        successBox.textContent = "草稿已暂存，下次打开本页可继续填写";
        toggle(successBox, true);
      }
    } catch (err) {
      if (errorBox) {
        errorBox.textContent = (err && err.message) || "暂存失败";
        toggle(errorBox, true);
      }
    } finally {
      if (draftBtn) draftBtn.disabled = false;
    }
  }

  const draftSaveBtn = qs("#purchaseDraftSave");
  if (editWorkflow) {
    // 撤回编辑模式下不显示草稿入口，避免与重新提交混淆
    if (draftSaveBtn) draftSaveBtn.classList.add("hidden");
  } else {
    if (draftSaveBtn) draftSaveBtn.addEventListener("click", savePurchaseDraft);
    checkPurchaseDraft();
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    toggle(errorBox, false);
    toggle(successBox, false);
    const submitBtn = qs("#purchaseSubmit");
    if (submitBtn) submitBtn.disabled = true;

    const payload = buildPurchasePayload();

    const invalidIndex = payload.asset_list.findIndex((item) => !item.department_id);
    if (invalidIndex >= 0) {
      errorBox.textContent = `资产清单第${invalidIndex + 1}行需要选择部门`;
      toggle(errorBox, true);
      if (submitBtn) submitBtn.disabled = false;
      return;
    }
    const invalidLocationIndex = payload.asset_list.findIndex((item) => !item.location);
    if (invalidLocationIndex >= 0) {
      errorBox.textContent = `资产清单第${invalidLocationIndex + 1}行需要选择采购地点`;
      toggle(errorBox, true);
      if (submitBtn) submitBtn.disabled = false;
      return;
    }
    const invalidWarrantyIndex = payload.asset_list.findIndex((item) => item.warranty_years <= 0);
    if (invalidWarrantyIndex >= 0) {
      errorBox.textContent = `资产清单第${invalidWarrantyIndex + 1}行请填写有效保修年限`;
      toggle(errorBox, true);
      if (submitBtn) submitBtn.disabled = false;
      return;
    }
    const invalidPriceIndex = payload.asset_list.findIndex((item) => item.is_fixed_asset && item.price < 1000);
    if (invalidPriceIndex >= 0) {
      errorBox.textContent = `资产清单第${invalidPriceIndex + 1}行单价低于 1000 元，请选择通用资产或调整单价`;
      toggle(errorBox, true);
      if (submitBtn) submitBtn.disabled = false;
      return;
    }

    try {
      const checkRows = await previewPurchaseAssignees(payload);
      const ok = await modalConfirm(buildPurchaseCheckModalBody(checkRows), {
        title: "提交前检查",
        confirmText: "确认提交",
        cancelText: "返回修改",
      });
      if (!ok) {
        if (submitBtn) submitBtn.disabled = false;
        return;
      }
    } catch (err) {
      errorBox.textContent = (err && err.message) || "提交前检查失败";
      toggle(errorBox, true);
      if (submitBtn) submitBtn.disabled = false;
      return;
    }

    try {
      let data;
      if (editWorkflow && editWorkflow.id) {
        // 撤回后重新提交：继续原流程（第1步批准并合并修改后的表单数据）
        const res = await fetchJSON(`/api/workflow/${encodeURIComponent(editWorkflow.id)}/handle`, {
          method: "POST",
          body: JSON.stringify({ action: "approve", comment: "撤回后修改重新提交", form_data: payload }),
        });
        data = res.data;
      } else {
        const res = await fetchJSON("/api/workflow/purchase-entry", {
          method: "POST",
          body: JSON.stringify(payload),
        });
        data = res.data;
      }
      if (data && data.code === 0) {
        if (loadedDraftId > 0) {
          fetchJSON(`/api/workflow/drafts/${loadedDraftId}`, { method: "DELETE" }).catch(() => {});
          loadedDraftId = 0;
        }
        successBox.textContent = editWorkflow ? "已重新提交，等待资产管理员处理" : "采购入库申请已提交，等待资产管理员处理";
        toggle(successBox, true);
        setTimeout(() => {
          window.location.href = "/workflow/pending";
        }, 1500);
      } else {
        errorBox.textContent = (data && data.message) || "提交失败";
        toggle(errorBox, true);
      }
    } catch (err) {
      errorBox.textContent = "提交失败，请稍后再试";
      toggle(errorBox, true);
    } finally {
      if (submitBtn) submitBtn.disabled = false;
    }
  });

  renderAssetList();
}


// 工作流表单初始化


// 入库第2步接收成功后弹窗：提示已接收资产数，提供「打印标签」与「返回待办」。
// ids 为 []string（后端透传，已避免 Snowflake ID 精度丢失）。
function showAssetReceiveSuccessModal(ids) {
  const url = `/print?tab=label&ids=${encodeURIComponent(ids.join(","))}`;
  const MF = window.ModalFactory;
  if (!MF || typeof MF.show !== "function") {
    // 极端兜底：ModalFactory 不可用时提示并直接跳打印页
    if (typeof window.modalAlert === "function") {
      window.modalAlert("弹窗组件加载失败，将直接跳转打印页");
      setTimeout(() => {
        window.location.href = url;
      }, 800);
    } else {
      window.location.href = url;
    }
    return;
  }
  MF.show({
    title: "资产接收成功",
    body: `已接收 ${ids.length} 个资产，是否立即打印资产标签？`,
    actions: [
      {
        label: "返回待办",
        onClick: () => {
          MF.hide();
          window.location.href = "/workflow/pending";
        },
      },
      {
        label: "打印标签",
        primary: true,
        onClick: () => {
          window.location.href = url;
        },
      },
    ],
  });
}


function initWorkflowForm(formId, options = {}) {
  const form = qs(formId);
  if (!form) return;
  const errorBox = qs(options.errorSelector);
  const successBox = qs(options.successSelector);
  const workflowId = form.dataset.workflowId;
  const submitBtn = qs(options.submitSelector);

  async function submitForm(payload, redirect = true, successMessage) {
    toggle(errorBox, false);
    if (successBox) toggle(successBox, false);
    if (submitBtn) submitBtn.disabled = true;
    try {
      const { data } = await fetchJSON(`/api/workflow/${workflowId}/handle`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (data && data.code === 0) {
        if (typeof options.onSuccess === "function") {
          const handled = options.onSuccess(data);
          if (handled === false) return; // 调用方自行处理后续（如弹窗），跳过默认跳转
        }
        if (successBox && successMessage) {
          successBox.textContent = successMessage;
          toggle(successBox, true);
        }
        if (redirect) {
          setTimeout(() => {
            window.location.href = "/workflow/pending";
          }, 1000);
        }
      } else {
        if (errorBox) {
          errorBox.textContent = (data && data.message) || "提交失败";
          toggle(errorBox, true);
        }
      }
    } catch (err) {
      if (errorBox) {
        errorBox.textContent = "提交失败，请稍后再试";
        toggle(errorBox, true);
      }
    } finally {
      if (submitBtn) submitBtn.disabled = false;
    }
  }

  return submitForm;
}


// 资产领用页


function initAssetReceivePage() {
  const form = qs("#receiveForm");
  if (!form) return;
  const submitForm = initWorkflowForm("#receiveForm", {
    errorSelector: "#receiveError",
    submitSelector: "#receiveSubmit",
    onSuccess: (data) => {
      const ids = (data && data.data && data.data.created_asset_ids) || [];
      if (Array.isArray(ids) && ids.length > 0) {
        showAssetReceiveSuccessModal(ids);
        return false; // 阻止默认跳待办，由弹窗按钮决定去向
      }
      // 未创建资产：维持原有提示 + 跳待办（不返回 false）
    },
  });
  const listContainer = qs("#receiveAssetList");
  const summaryBody = qs("#receiveAssetSummaryBody");
  const commentInput = qs("#receiveComment");
  const errorBox = qs("#receiveError");
  const submitBtn = qs("#receiveSubmit");
  const rejectBtn = qs("#receiveReject");
  const workflowId = form.dataset.workflowId;
  const defaultRegions = [
    { name: "总部", code_prefix: "0512" },
    { name: "武汉", code_prefix: "0027" },
    { name: "北京", code_prefix: "0010" },
    { name: "成都", code_prefix: "0028" },
    { name: "西安", code_prefix: "0029" },
    { name: "深圳", code_prefix: "0755" },
    { name: "上海", code_prefix: "0021" },
    { name: "沈阳", code_prefix: "0024" },
  ];
  const currentRole = getCurrentRole();
  const roleSet = new Set([currentRole, ...getCurrentRoles()]);
  const isEmployee = roleSet.has("employee");
  const isEmployeeOnly = isEmployee && roleSet.size === 1;
  const modelDatalist = qs("#assetModelOptions");
  let regions = [];
  let categoryOptions = [];
  const localSequenceByPrefix = {};
  let assetEntries = [];
  const modelSuggestionBrandMap = new Map();

  function normalizeRegion(item) {
    if (!item) return null;
    if (typeof item === "string") {
      const name = item.trim();
      if (!name) return null;
      return { name, code_prefix: "0000" };
    }
    if (typeof item === "object") {
      const name = String(item.name || item.Name || "").trim();
      const codePrefix = String(item.code_prefix || item.CodePrefix || "").trim().toUpperCase();
      if (!name || !codePrefix) return null;
      return { name, code_prefix: codePrefix };
    }
    return null;
  }

  function resolveRegionPrefix(regionName) {
    const normalizedName = String(regionName || "").trim();
    const matched = regions.find((item) => String(item.name || "").trim() === normalizedName);
    return matched ? matched.code_prefix : "0000";
  }

  async function loadRegions() {
    try {
      const { data } = await fetchJSON("/api/regions");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载区域失败");
      }
      const payload = Array.isArray(data.data) ? data.data : Array.isArray(data) ? data : [];
      regions = payload.map((item) => normalizeRegion(item)).filter((item) => item);
    } catch (_) {
      regions = [...defaultRegions];
    }
    if (!regions.length) {
      regions = [...defaultRegions];
    }
  }

  async function loadCategoryOptions() {
    const extractCategoryList = (payload) => {
      if (!payload) return [];
      if (Array.isArray(payload)) return payload;
      if (Array.isArray(payload.data)) return payload.data;
      if (payload.data && Array.isArray(payload.data.data)) return payload.data.data;
      return [];
    };

    const parseCategoryResponse = (respData) => {
      const list = extractCategoryList(respData);
      if (list.length) return list;
      if (!respData || typeof respData !== "object") return [];
      const nested = respData.data;
      if (!nested || typeof nested !== "object") return [];
      return extractCategoryList(nested);
    };

    try {
      let respData = null;
      try {
        const res = await fetchJSON("/api/categories");
        respData = res ? res.data : null;
      } catch (_) {
        const res = await fetchJSON("/admin/api/categories");
        respData = res ? res.data : null;
      }

      const payload = parseCategoryResponse(respData);
      if (!payload.length) {
        throw new Error(
          (respData && respData.message) ||
            (respData && respData.data && respData.data.message) ||
            "加载资产类别失败"
        );
      }

      categoryOptions = payload
        .map((item) => ({
          value: String(item.value || "").trim(),
          label: String(item.label || item.value || "").trim(),
        }))
        .filter((item) => item.value);
    } catch (_) {
      categoryOptions = Object.entries(CATEGORY_NAME).map(([value, label]) => ({ value, label }));
    }
    if (!categoryOptions.length) {
      categoryOptions = [{ value: "PC", label: "台式机" }];
    }
  }

  function buildRegionOptions(selected) {
    const selectedValue = String(selected || "").trim();
    return regions
      .map((region) => {
        const value = String(region.name || "").trim();
        if (!value) return "";
        const selectedAttr = selectedValue && value === selectedValue ? "selected" : "";
        return `<option value="${escapeHTML(value)}" ${selectedAttr}>${escapeHTML(value)}</option>`;
      })
      .join("");
  }

  function buildCategoryOptions(selected) {
    const selectedValue = String(selected || "").trim();
    return categoryOptions
      .map((category) => {
        const value = String(category.value || "").trim();
        if (!value) return "";
        const selectedAttr = selectedValue && value === selectedValue ? "selected" : "";
        return `<option value="${escapeHTML(value)}" ${selectedAttr}>${escapeHTML(
          category.label || getCategoryName(value)
        )}</option>`;
      })
      .join("");
  }

  function parseAssetNoSeq(assetNo = "", expectedPrefix = "") {
    const normalized = String(assetNo || "").trim();
    if (!normalized) return 0;
    if (expectedPrefix && !normalized.startsWith(expectedPrefix)) return 0;
    if (normalized.length < 4) return 0;
    const tail = normalized.slice(-4);
    if (!/^\d{4}$/.test(tail)) return 0;
    return Number(tail);
  }

  function collectUsedAssetNoSeqs(prefix, excludeCard = null) {
    const usedSeqs = new Set();
    const cards = qsa('[data-asset-index]', listContainer);
    cards.forEach((card) => {
      if (excludeCard && card === excludeCard) return;
      const input = card.querySelector('input[name="asset_no"]');
      const seq = parseAssetNoSeq(input ? input.value : "", prefix);
      if (seq > 0) {
        usedSeqs.add(seq);
      }
    });
    return usedSeqs;
  }

  function findNextAvailableSeq(startSeq, usedSeqs) {
    let seq = Math.max(1, Number(startSeq) || 1);
    while (usedSeqs.has(seq)) {
      seq += 1;
    }
    return seq;
  }

  function buildAssetNoPrefix(regionName, category) {
    const region = String(regionName || "").trim();
    const categoryCode = getCategoryCode(category);
    if (!region || !categoryCode) return "";
    const year = new Date().getFullYear();
    const encodedYear = year + 2008;
    return `TY-${categoryCode}-${encodedYear}${resolveRegionPrefix(region)}`;
  }

  function isAutoPatternAssetNoForCard(card, assetNo) {
    if (!card) return false;
    const normalizedAssetNo = String(assetNo || "").trim().toUpperCase();
    if (!normalizedAssetNo) return false;
    const locationSelect = card.querySelector('select[name="location"]');
    const categorySelect = card.querySelector('select[name="category"]');
    if (!locationSelect || !categorySelect) return false;
    const prefix = buildAssetNoPrefix(locationSelect.value, categorySelect.value).toUpperCase();
    if (!prefix || !normalizedAssetNo.startsWith(prefix)) return false;
    const tail = normalizedAssetNo.slice(prefix.length);
    return /^\d{4}$/.test(tail);
  }

  async function suggestAssetNo(regionName, category, excludeCard = null) {
    const region = String(regionName || "").trim();
    const prefix = buildAssetNoPrefix(region, category);
    const categoryCode = getCategoryCode(category);
    if (!region || !categoryCode || !prefix) return "";
    let suggestedSeq = 0;

    try {
      const suggestionParams = new URLSearchParams();
      suggestionParams.set("region", region);
      suggestionParams.set("category", categoryCode);
      if (workflowId) {
        suggestionParams.set("workflow_id", workflowId);
      }
      const { data } = await fetchJSON(
        `/api/assets/code-suggestion?${suggestionParams.toString()}`
      );
      const payload = (data && data.data) || {};
      const assetNo = String(payload.asset_no || "").trim();
      if (data && data.code === 0 && assetNo) {
        suggestedSeq = parseAssetNoSeq(assetNo, prefix);
      }
    } catch (_) {}

    const usedSeqs = collectUsedAssetNoSeqs(prefix, excludeCard);
    let baseSeq = suggestedSeq;
    if (baseSeq <= 0) {
      let maxSeq = 0;
      usedSeqs.forEach((seq) => {
        maxSeq = Math.max(maxSeq, seq);
      });
      baseSeq = maxSeq + 1;
    }

    baseSeq = Math.max(baseSeq, localSequenceByPrefix[prefix] || 1);
    const nextSeq = findNextAvailableSeq(baseSeq, usedSeqs);
    localSequenceByPrefix[prefix] = Math.max(localSequenceByPrefix[prefix] || 1, nextSeq + 1);
    return `${prefix}${String(nextSeq).padStart(4, "0")}`;
  }

  async function syncCardAssetNo(card, force = false) {
    if (!card) return;
    const locationSelect = card.querySelector('select[name="location"]');
    const categorySelect = card.querySelector('select[name="category"]');
    const assetNoInput = card.querySelector('input[name="asset_no"]');
    if (!locationSelect || !categorySelect || !assetNoInput) return;
    const isManual = assetNoInput.dataset.manual === "1";
    if (!force && isManual) return;

    const region = locationSelect.value.trim();
    const category = categorySelect.value.trim();
    if (!region || !category) return;
    const suggested = await suggestAssetNo(region, category, card);
    if (!suggested) return;
    assetNoInput.value = suggested;
    assetNoInput.dataset.manual = "0";
  }

  async function syncCardAssetNosOnInit() {
    if (isEmployeeOnly) return;
    const cards = qsa("[data-asset-index]", listContainer);
    for (const card of cards) {
      const input = card.querySelector('input[name="asset_no"]');
      if (!input) continue;
      const currentValue = input.value.trim();
      const shouldAutoSync = !currentValue || isAutoPatternAssetNoForCard(card, currentValue);
      if (!shouldAutoSync) {
        input.dataset.manual = "1";
        continue;
      }
      input.dataset.manual = "0";
      await syncCardAssetNo(card, true);
    }
  }

  function parseModelSuggestionList(payload) {
    if (!payload) return [];
    if (Array.isArray(payload)) return payload;
    if (Array.isArray(payload.items)) return payload.items;
    if (payload.data && Array.isArray(payload.data.items)) return payload.data.items;
    return [];
  }

  function setModelSuggestionOptions(items) {
    if (!modelDatalist) return;
    const uniqueItems = [];
    const seen = new Set();
    modelSuggestionBrandMap.clear();

    (Array.isArray(items) ? items : []).forEach((item) => {
      const modelName = String(item && item.model ? item.model : "").trim();
      const brandName = String(item && item.brand ? item.brand : "").trim();
      if (!modelName) return;
      const key = modelName.toLowerCase();
      if (seen.has(key)) return;
      seen.add(key);
      uniqueItems.push({ model: modelName, brand: brandName });
      if (brandName) {
        modelSuggestionBrandMap.set(key, brandName);
      }
    });

    modelDatalist.innerHTML = uniqueItems
      .map(
        (item) =>
          `<option value="${escapeHTML(item.model)}" data-brand="${escapeHTML(item.brand || "")}"></option>`
      )
      .join("");
  }

  async function loadModelSuggestions(keyword = "") {
    if (!modelDatalist) return;
    const kw = String(keyword || "").trim();
    if (!kw) {
      setModelSuggestionOptions([]);
      return;
    }
    try {
      const query = `?keyword=${encodeURIComponent(kw)}&limit=20`;
      const { data } = await fetchJSON(`/api/assets/model-suggestions${query}`);
      if (!data || data.code !== 0) return;
      setModelSuggestionOptions(parseModelSuggestionList(data.data));
    } catch (_) {
    }
  }

  function tryFillBrandByModel(card, modelValue) {
    if (!card) return;
    const modelName = String(modelValue || "").trim();
    if (!modelName) return;
    const brandInput = card.querySelector('input[name="brand"]');
    if (!brandInput || brandInput.hasAttribute("readonly")) return;

    const directMatch = modelSuggestionBrandMap.get(modelName.toLowerCase()) || "";
    let matchedBrand = directMatch;
    if (!matchedBrand && modelDatalist) {
      const option = Array.from(modelDatalist.options || []).find(
        (opt) => String(opt.value || "").trim().toLowerCase() === modelName.toLowerCase()
      );
      matchedBrand = option ? String(option.dataset.brand || "").trim() : "";
    }
    if (matchedBrand) {
      brandInput.value = matchedBrand;
    }
  }

  function bindCardInteractions() {
    const cards = qsa("[data-asset-index]", listContainer);
    cards.forEach((card) => {
      const categorySelect = card.querySelector('select[name="category"]');
      const locationSelect = card.querySelector('select[name="location"]');
      const assetNoInput = card.querySelector('input[name="asset_no"]');
      const modelInput = card.querySelector('input[name="model"]');
      if (!categorySelect || !locationSelect || !assetNoInput) return;

      const initialAssetNo = assetNoInput.value.trim();
      assetNoInput.dataset.manual =
        initialAssetNo && !isAutoPatternAssetNoForCard(card, initialAssetNo) ? "1" : "0";
      assetNoInput.addEventListener("input", () => {
        assetNoInput.dataset.manual = assetNoInput.value.trim() ? "1" : "0";
      });

      categorySelect.addEventListener("change", async () => {
        card.dataset.assetCategory = categorySelect.value.trim();
        if (assetNoInput.dataset.manual !== "1") {
          await syncCardAssetNo(card, true);
        }
      });
      locationSelect.addEventListener("change", async () => {
        if (assetNoInput.dataset.manual !== "1") {
          await syncCardAssetNo(card, true);
        }
      });

      if (modelInput && !modelInput.hasAttribute("readonly")) {
        const handleModelInput = debounce(async () => {
          const kw = modelInput.value.trim();
          await loadModelSuggestions(kw);
          tryFillBrandByModel(card, kw);
        }, 250);
        modelInput.addEventListener("input", handleModelInput);
        modelInput.addEventListener("change", async () => {
          const kw = modelInput.value.trim();
          await loadModelSuggestions(kw);
          tryFillBrandByModel(card, kw);
        });
        modelInput.addEventListener("blur", () => {
          tryFillBrandByModel(card, modelInput.value.trim());
        });
      }
    });
  }

  async function loadAssets() {
    if (!workflowId) return;
    await loadRegions();
    await loadCategoryOptions();
    const formData = await fetchWorkflowFormData(workflowId);
    fillPurchaseSection(formData);
    let baseList = Array.isArray(formData.asset_list) ? formData.asset_list : [];
    const receiveDetails = Array.isArray(formData.asset_receive_details)
      ? formData.asset_receive_details
      : [];

    // 若采购资产清单为空，使用工作流 FormData 中的资产基础信息填充单条记录
    if (!baseList.length && (formData.asset_name || formData.asset_no || formData.asset_model || formData.asset_brand)) {
      baseList = [
        {
          name: formData.asset_name || "",
          category: formData.asset_category || "",
          quantity: 1,
          price: formData.asset_price || formData.purchase_price || "",
          brand: formData.asset_brand || "",
          model: formData.asset_model || "",
          sn: formData.asset_sn || "",
          location: formData.pending_location || formData.asset_location || "",
        },
      ];
    }

    renderPurchaseAssetSummary(summaryBody, baseList);

    assetEntries = [];
    let counter = 1;
    baseList.forEach((item) => {
      const quantity = Number(item.quantity) || 1;
      for (let i = 0; i < quantity; i++) {
        const detail = receiveDetails[counter - 1] || {};
        assetEntries.push({
          order: counter,
          name: item.name || `资产${counter}`,
          category: item.category || "",
          detail: {
            asset_no: detail.asset_no || item.asset_no || formData.asset_no || "",
            category: detail.category || item.category || "",
            brand: detail.brand || item.brand || formData.asset_brand || "",
            model: detail.model || item.model || formData.asset_model || "",
            sn: detail.sn || item.sn || formData.asset_sn || "",
            location: detail.location || item.location || formData.pending_location || formData.asset_location || "",
            comment: detail.comment || "",
          },
          location: item.location || formData.pending_location || formData.asset_location || "",
        });
        counter++;
      }
    });
    renderAssetCards();
  }

  function renderAssetCards() {
    if (!listContainer) return;
    if (!assetEntries.length) {
      listContainer.innerHTML =
        '<p class="text-sm text-gray-500">该流程未包含可接收的资产，请确认采购申请是否正确提交。</p>';
      return;
    }

    const tpl = document.getElementById("tpl-asset-receive-card")?.innerHTML || "";
    listContainer.innerHTML = assetEntries
      .map((asset, index) => {
        const detail = asset.detail || {};
        const selectedCategory = detail.category || asset.category || (categoryOptions[0] && categoryOptions[0].value) || "";
        const readOnly = isEmployeeOnly; // 仅员工角色只读
        return renderTemplate(tpl, {
          assetIndex: index,
          assetName: escapeHTML(asset.name || "-"),
          assetCategory: selectedCategory,
          assetOrder: escapeHTML(asset.order || index + 1),
          categoryName: escapeHTML(getCategoryName(selectedCategory || asset.category)),
          assetNo: escapeHTML(detail.asset_no || ""),
          brand: escapeHTML(detail.brand || ""),
          model: escapeHTML(detail.model || ""),
          sn: escapeHTML(detail.sn || ""),
          comment: escapeHTML(detail.comment || ""),
          regionOptions: buildRegionOptions(detail.location || asset.location || (regions[0] && regions[0].name) || ""),
          categoryOptions: buildCategoryOptions(selectedCategory),
          readonlyCls: readOnly ? "bg-gray-50 text-gray-500" : "",
          readonlyAttr: readOnly ? "readonly" : "",
          disabledAttr: readOnly ? "disabled" : "",
        });
      })
      .join("");
    bindCardInteractions();
    syncCardAssetNosOnInit();
  }

  // 员工（被分配人）只允许确认/拒绝，不可编辑字段
  if (isEmployeeOnly) {
    if (submitBtn) submitBtn.textContent = "确认接收";
  }

  function collectDetails() {
    if (!assetEntries.length) {
      toggle(errorBox, true);
      errorBox.textContent = "未找到需要接收的资产";
      return null;
    }

    const cards = qsa("[data-asset-index]", listContainer);
    const details = [];
    let valid = true;
    const assetNoCounter = {};
    const snCounter = {};

    cards.forEach((card) => {
      const getValue = (selector) => {
        const input = card.querySelector(selector);
        return input ? input.value.trim() : "";
      };

      const assetNo = getValue('input[name="asset_no"]');
      const brand = getValue('input[name="brand"]');
      const model = getValue('input[name="model"]');
      const sn = getValue('input[name="sn"]');
      const location = getValue('select[name="location"]');
      const category = getValue('select[name="category"]');
      const comment = getValue('textarea[name="comment"]');

      if (!location || !category || !assetNo || !brand || !model || !sn) {
        valid = false;
        card.classList.add("border-red-400");
      } else {
        card.classList.remove("border-red-400");
      }

      if (assetNo) {
        assetNoCounter[assetNo] = (assetNoCounter[assetNo] || 0) + 1;
      }
      if (sn) {
        snCounter[sn] = (snCounter[sn] || 0) + 1;
      }

      details.push({
        name: card.dataset.assetName || "",
        category,
        location,
        asset_no: assetNo,
        brand,
        model,
        sn,
        comment,
      });
    });

    if (!valid) {
      toggle(errorBox, true);
      errorBox.textContent = "请为每台资产填写区域、资产类别、资产编码、品牌、型号及序列号";
      return null;
    }

    const duplicateAssetNos = Object.keys(assetNoCounter).filter((key) => assetNoCounter[key] > 1);
    if (duplicateAssetNos.length) {
      cards.forEach((card) => {
        const input = card.querySelector('input[name="asset_no"]');
        const value = input ? input.value.trim() : "";
        if (duplicateAssetNos.includes(value)) {
          card.classList.add("border-red-400");
        }
      });
      toggle(errorBox, true);
      errorBox.textContent = `资产编码 ${duplicateAssetNos[0]} 重复，请确保唯一`;
      return null;
    }

    const duplicateSNs = Object.keys(snCounter).filter((key) => snCounter[key] > 1);
    if (duplicateSNs.length) {
      cards.forEach((card) => {
        const input = card.querySelector('input[name="sn"]');
        const value = input ? input.value.trim() : "";
        if (duplicateSNs.includes(value)) {
          card.classList.add("border-red-400");
        }
      });
      toggle(errorBox, true);
      errorBox.textContent = `序列号 ${duplicateSNs[0]} 重复，请确保唯一`;
      return null;
    }

    toggle(errorBox, false);
    return details;
  }

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const details = collectDetails();
    if (!details) return;
    const comment = commentInput ? commentInput.value.trim() : "";
    submitForm({
      action: "approve",
      comment,
      form_data: {
        asset_receive_details: details,
        pending_location: details[0] ? details[0].location : "",
        receive_comment: comment,
      },
    });
  });

  if (rejectBtn) {
    rejectBtn.addEventListener("click", (e) => {
      e.preventDefault();
      modalConfirm("确定要拒绝此申请吗？", { danger: true, confirmText: "拒绝" }).then((ok) => {
        if (!ok) return;
        submitForm({ action: "reject", comment: "资产管理员拒绝" });
      });
    });
  }

  loadAssets();
}


// IT 分配页


function initITAssignPage() {
  const form = qs("#assignForm");
  if (!form) return;
  const submitForm = initWorkflowForm("#assignForm", {
    errorSelector: "#assignError",
    submitSelector: "#assignSubmit",
  });
  const summaryBody = qs("#assignAssetSummaryBody");
  const cardsContainer = qs("#assignAssetCards");
  const rejectBtn = qs("#assignReject");
  const workflowId = form.dataset.workflowId;
  const errorBox = qs("#assignError");
  const commentInput = form.querySelector("textarea[name='comment']");
  let assetEntries = [];

  const repairSpecRowTemplate = document.getElementById("tpl-workflow-repair-spec-row")?.innerHTML || "";

  function getSpecListFromDetail(detail = {}, field) {
    if (!detail || typeof detail !== "object") return [];
    const listKey = `${field}_list`;
    const rawList = detail[listKey];
    if (Array.isArray(rawList)) {
      return rawList.map((item) => String(item || "").trim()).filter((item) => item);
    }
    const rawValue = detail[field];
    if (Array.isArray(rawValue)) {
      return rawValue.map((item) => String(item || "").trim()).filter((item) => item);
    }
    if (typeof rawValue === "string") {
      const value = rawValue.trim();
      if (!value) return [];
      if (value.includes("\n")) {
        return value
          .split(/\n+/)
          .map((item) => item.trim())
          .filter((item) => item);
      }
      if (value.includes("+")) {
        return value
          .split("+")
          .map((item) => item.trim())
          .filter((item) => item);
      }
      return [value];
    }
    return [];
  }

  function buildSpecRowHTML(value = "", placeholder = "") {
    if (!repairSpecRowTemplate) return "";
    return renderTemplate(repairSpecRowTemplate, {
      value: escapeHTML(value),
      placeholder: escapeHTML(placeholder),
    });
  }

  function renderSpecRowsHTML(values = [], placeholder = "") {
    if (!Array.isArray(values) || !values.length) {
      return buildSpecRowHTML("", placeholder);
    }
    return values.map((value) => buildSpecRowHTML(value, placeholder)).join("");
  }

  function updateSpecRowRemoveState(container) {
    if (!container) return;
    const rows = container.querySelectorAll("[data-spec-row]");
    rows.forEach((row) => {
      const removeBtn = row.querySelector("[data-spec-remove]");
      if (removeBtn) {
        removeBtn.disabled = rows.length <= 1;
      }
    });
  }

  function ensureSpecContainerMinimum(container, field) {
    if (!container) return;
    const placeholder = SPEC_PLACEHOLDERS[field] || "";
    if (!container.querySelector("[data-spec-row]")) {
      container.insertAdjacentHTML("beforeend", buildSpecRowHTML("", placeholder));
    }
    updateSpecRowRemoveState(container);
  }

  function findSpecContainer(startNode, field) {
    if (!startNode || !field) return null;
    const wrapper = startNode.closest(`[data-spec-field="${field}"]`);
    if (wrapper) {
      const container = wrapper.querySelector(`[data-spec-list="${field}"]`);
      if (container) return container;
    }
    return cardsContainer
      ? cardsContainer.querySelector(`[data-spec-list="${field}"]`)
      : null;
  }

  function bindSpecDelegation() {
    if (!cardsContainer || cardsContainer.dataset.specDelegation === "1") return;
    cardsContainer.dataset.specDelegation = "1";

    cardsContainer.addEventListener("click", (event) => {
      const addBtn = event.target.closest("[data-spec-add]");
      if (addBtn) {
        event.preventDefault();
        const field = addBtn.dataset.specAdd;
        const container = findSpecContainer(addBtn, field);
        if (!container) return;
        const placeholder = SPEC_PLACEHOLDERS[field] || "";
        container.insertAdjacentHTML("beforeend", buildSpecRowHTML("", placeholder));
        updateSpecRowRemoveState(container);
        return;
      }

      const removeBtn = event.target.closest("[data-spec-remove]");
      if (removeBtn) {
        event.preventDefault();
        const container = removeBtn.closest("[data-spec-list]");
        if (!container) return;
        const rows = container.querySelectorAll("[data-spec-row]");
        if (rows.length <= 1) {
          const input = rows[0] && rows[0].querySelector("input[data-spec-input]");
          if (input) {
            input.value = "";
            input.focus();
          }
          return;
        }
        removeBtn.closest("[data-spec-row]").remove();
        updateSpecRowRemoveState(container);
      }
    });

    cardsContainer.addEventListener("input", (event) => {
      const input = event.target.closest("input[data-spec-input]");
      if (input) {
        input.classList.remove("border-red-400", "ring-1", "ring-red-200");
      }
    });
  }

  function collectSpecFieldValues(card, field) {
    const container = card.querySelector(`[data-spec-list="${field}"]`);
    if (!container) {
      return { values: [], valid: false };
    }
    const optional = container.dataset.specOptional === "1";
    const inputs = container.querySelectorAll("input[data-spec-input]");
    const values = [];
    let valid = true;
    inputs.forEach((input) => {
      const value = (input.value || "").trim();
      if (!value) {
        if (!optional) {
          valid = false;
          input.classList.add("border-red-400", "ring-1", "ring-red-200");
        }
      } else {
        input.classList.remove("border-red-400", "ring-1", "ring-red-200");
        values.push(value);
      }
    });
    if (!values.length && !optional) {
      valid = false;
    }
    return { values, valid };
  }

  function formatSpecSummary(values = []) {
    if (!Array.isArray(values) || !values.length) {
      return "";
    }
    return values.join("+");
  }

  function renderSpecCards() {
    if (!cardsContainer) return;
    if (!assetEntries.length) {
      const emptyTpl = document.getElementById("tpl-workflow-assign-empty")?.innerHTML || "";
      cardsContainer.innerHTML = emptyTpl;
      return;
    }

    const cardTpl = document.getElementById("tpl-workflow-assign-card")?.innerHTML || "";

    cardsContainer.innerHTML = assetEntries
      .map((asset) => {
        const detail = asset.detail || {};
        return renderTemplate(cardTpl, {
          assignIndex: asset.index,
          order: escapeHTML(asset.order || ""),
          name: escapeHTML(asset.name || "-"),
          category: asset.category || "",
          categoryName: escapeHTML(getCategoryName(asset.category)),
          assetNo: escapeHTML(detail.asset_no || "-"),
          brand: escapeHTML(detail.brand || "-"),
          model: escapeHTML(detail.model || "-"),
          sn: escapeHTML(detail.sn || "-"),
          cpu: escapeHTML(detail.cpu || ""),
          memoryRows: renderSpecRowsHTML(getSpecListFromDetail(detail, "memory"), SPEC_PLACEHOLDERS.memory),
          storageRows: renderSpecRowsHTML(getSpecListFromDetail(detail, "storage"), SPEC_PLACEHOLDERS.storage),
          gpuRows: renderSpecRowsHTML(getSpecListFromDetail(detail, "gpu"), SPEC_PLACEHOLDERS.gpu),
          itComment: escapeHTML(detail.it_comment || ""),
        });
      })
      .join("");

    qsa("[data-spec-list]", cardsContainer).forEach((container) => {
      const field = container.dataset.specList;
      ensureSpecContainerMinimum(container, field);
    });
    bindSpecDelegation();
  }

  async function loadVerifyData() {
    if (!workflowId) return;
    const formData = await fetchWorkflowFormData(workflowId);
    fillPurchaseSection(formData);
    const baseList = Array.isArray(formData.asset_list) ? formData.asset_list : [];
    const receiveDetails = Array.isArray(formData.asset_receive_details)
      ? formData.asset_receive_details
      : [];
    renderReceiveResultCards(receiveResultCards, receiveDetails);
    assetEntries = expandAssetEntries(baseList, receiveDetails);
    renderPurchaseAssetSummary(summaryBody, baseList);
    renderSpecCards();
  }

  function collectSpecDetails() {
    if (!cardsContainer) return null;
    const cards = qsa("[data-assign-index]", cardsContainer);
    if (!cards.length) {
      if (errorBox) {
        errorBox.textContent = "未找到需要验收的资产";
        toggle(errorBox, true);
      }
      return null;
    }
    const details = [];
    let valid = true;
    cards.forEach((card) => {
      const getValue = (selector) => {
        const input = card.querySelector(selector);
        return input ? input.value.trim() : "";
      };
      const cpu = getValue('input[name="cpu"]');
      const memoryResult = collectSpecFieldValues(card, "memory");
      const storageResult = collectSpecFieldValues(card, "storage");
      const gpuResult = collectSpecFieldValues(card, "gpu");
      const note = getValue('textarea[name="comment"]');
      if (!cpu || !memoryResult.valid || !storageResult.valid || !gpuResult.valid) {
        valid = false;
        card.classList.add("border-red-400");
      } else {
        card.classList.remove("border-red-400");
      }
      const entryIndex = Number(card.dataset.assignIndex);
      const entry = assetEntries.find((item) => item.index === entryIndex) || {};
      const baseDetail = entry.detail ? { ...entry.detail } : {};
      details.push({
        ...baseDetail,
        order: Number(card.dataset.order) || baseDetail.order || 0,
        name: card.dataset.name || baseDetail.name || "",
        category: card.dataset.category || baseDetail.category || "",
        asset_no: card.dataset.assetNo || baseDetail.asset_no || "",
        brand: card.dataset.brand || baseDetail.brand || "",
        model: card.dataset.model || baseDetail.model || "",
        sn: card.dataset.sn || baseDetail.sn || "",
        cpu,
        memory: formatSpecSummary(memoryResult.values),
        memory_list: memoryResult.values,
        storage: formatSpecSummary(storageResult.values),
        storage_list: storageResult.values,
        gpu: formatSpecSummary(gpuResult.values),
        gpu_list: gpuResult.values,
        it_comment: note,
      });
    });
    if (!valid) {
      if (errorBox) {
        errorBox.textContent = "请为每台资产填写 CPU / 内存 / 存储 / 显卡 信息";
        toggle(errorBox, true);
      }
      return null;
    }
    if (errorBox) toggle(errorBox, false);
    return details;
  }

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const specDetails = collectSpecDetails();
    if (!specDetails) return;
    const comment = commentInput ? commentInput.value.trim() : "";
    const verifyDetails = specDetails.map((detail) => ({
      order: detail.order || 0,
      name: detail.name || "",
      category: detail.category || "",
      verified: true,
    }));
    submitForm({
      action: "approve",
      comment,
      form_data: {
        asset_receive_details: specDetails,
        it_verify_details: verifyDetails,
        verify_comment: comment,
      },
    });
  });

  if (rejectBtn) {
    rejectBtn.addEventListener("click", (e) => {
      e.preventDefault();
      modalConfirm("确定要拒绝入库吗？资产将不会入库。", { danger: true, confirmText: "拒绝" }).then((ok) => {
        if (!ok) return;
        submitForm({ action: "reject", comment: "IT工程师拒绝入库" });
      });
    });
  }

  loadVerifyData();
}


// 财务建卡页


function initFinanceCardPage() {
  const form = qs("#financeForm");
  if (!form) return;
  const submitForm = initWorkflowForm("#financeForm", {
    errorSelector: "#financeError",
    successSelector: "#financeSuccess",
    submitSelector: "#financeSubmit",
  });
  const summaryBody = qs("#financeAssetSummaryBody");
  const cardsContainer = qs("#financeAssetCards");
  const cardTemplate = qs("#financeCardTemplate");
  const commentInput = qs("#financeComment");
  const rejectBtn = qs("#financeReject");
  const workflowId = form.dataset.workflowId;
  let assetEntries = [];

  async function loadFinanceData() {
    if (!workflowId) return;
    const formData = await fetchWorkflowFormData(workflowId);
    fillPurchaseSection(formData);
    fillPurchaseReimbursementSection(formData);
    const baseList = Array.isArray(formData.asset_list) ? formData.asset_list : [];
    const financeDetails = Array.isArray(formData.finance_card_details)
      ? formData.finance_card_details
      : [];
    const receiveDetails = Array.isArray(formData.asset_receive_details)
      ? formData.asset_receive_details
      : [];
    const itDetails = Array.isArray(formData.it_assign_details)
      ? formData.it_assign_details
      : Array.isArray(formData.asset_receive_details)
      ? formData.asset_receive_details
      : [];
    renderReceiveResultCards(qs("#receiveResultCards"), receiveDetails);
    renderITAssignResultCards(qs("#itAssignResultCards"), itDetails);
    assetEntries = expandAssetEntries(baseList, financeDetails);
    assetEntries.forEach((asset) => {
      const receiveDetail = receiveDetails[asset.index] || {};
      asset.assetNo =
        receiveDetail.asset_no ||
        receiveDetail.assetNo ||
        asset.detail.asset_no ||
        asset.detail.assetNo ||
        "";
    });
    renderPurchaseAssetSummary(summaryBody, baseList);
    renderFinanceCards();
  }

  function renderFinanceCards() {
    if (!cardsContainer) return;
    if (!assetEntries.length) {
      cardsContainer.innerHTML =
        '<p class="text-sm text-gray-500">该流程未包含需要建卡的资产。</p>';
      return;
    }

    const tplContent = cardTemplate?.content?.firstElementChild;
    if (!tplContent) return;

    const frag = document.createDocumentFragment();
    assetEntries.forEach((asset) => {
      const detail = asset.detail || {};
      const depreciation = Number(detail.depreciation_years || 3);

      const card = tplContent.cloneNode(true);
      card.dataset.financeIndex = asset.index;
      card.dataset.order = asset.order;
      card.dataset.assetName = asset.name || "";
      card.dataset.assetCategory = asset.category || "";

      const setText = (selector, text) => {
        const el = card.querySelector(selector);
        if (el) el.textContent = text;
      };

      setText(".js-finance-order", asset.order || "-");
      setText(".js-finance-name", escapeHTML(asset.name || "-"));
      setText(".js-finance-asset-no", asset.assetNo || "-");
      setText(".js-finance-category", escapeHTML(getCategoryName(asset.category)));

      const setValue = (selector, value) => {
        const el = card.querySelector(selector);
        if (el) el.value = value;
      };

      setValue('input[name="finance_asset_no"]', detail.finance_asset_no || "");
      setValue('input[name="original_value"]', detail.original_value ?? "");
      setValue('input[name="invoice_no"]', detail.invoice_no || "");
      setValue('textarea[name="finance_comment"]', detail.comment || "");

      const select = card.querySelector('select[name="depreciation_years"]');
      if (select) {
        select.value = String(depreciation);
      }

      frag.appendChild(card);
    });

    cardsContainer.innerHTML = "";
    cardsContainer.appendChild(frag);
  }

  function collectFinanceDetails() {
    if (!cardsContainer) return null;
    const cards = qsa("[data-finance-index]", cardsContainer);
    if (!cards.length) {
      const errorBox = qs("#financeError");
      if (errorBox) {
        errorBox.textContent = "未找到需要建卡的资产";
        toggle(errorBox, true);
      }
      return null;
    }
    const details = [];
    let valid = true;
    cards.forEach((card) => {
      const getValue = (selector) => {
        const input = card.querySelector(selector);
        return input ? input.value.trim() : "";
      };
      const financeNo = getValue('input[name="finance_asset_no"]');
      const originalValue = parseFloat(getValue('input[name="original_value"]'));
      const depreciation = Number(getValue('select[name="depreciation_years"]')) || 3;
      const invoiceNo = getValue('input[name="invoice_no"]');
      const note = getValue('textarea[name="finance_comment"]');
      if (!financeNo || isNaN(originalValue) || originalValue <= 0 || !invoiceNo) {
        valid = false;
        card.classList.add("border-red-400");
      } else {
        card.classList.remove("border-red-400");
      }
      details.push({
        order: Number(card.dataset.order) || 0,
        name: card.dataset.assetName || "",
        category: card.dataset.assetCategory || "",
        finance_asset_no: financeNo,
        original_value: isNaN(originalValue) ? 0 : originalValue,
        depreciation_years: depreciation,
        invoice_no: invoiceNo,
        comment: note,
      });
    });
    const errorBox = qs("#financeError");
    if (!valid) {
      if (errorBox) {
        errorBox.textContent = "请为每台资产填写财务编号、原值与发票号";
        toggle(errorBox, true);
      }
      return null;
    }
    if (errorBox) toggle(errorBox, false);
    return details;
  }

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const details = collectFinanceDetails();
    if (!details) return;
    const comment = commentInput ? commentInput.value.trim() : "";
    const payload = {
      action: "approve",
      comment,
      form_data: {
        finance_card_details: details,
        finance_comment: comment,
      },
    };
    submitForm(payload, true, "财务建卡完成，资产入库流程已结束！");
  });

  if (rejectBtn) {
    rejectBtn.addEventListener("click", (e) => {
      e.preventDefault();
      modalConfirm("确定要拒绝此申请吗？", { danger: true, confirmText: "拒绝" }).then((ok) => {
        if (!ok) return;
        submitForm({ action: "reject", comment: "财务拒绝" });
      });
    });
  }

  loadFinanceData();
}


// 采购报销页


function initPurchaseReimbursementPage() {
  const form = qs("#reimbursementForm");
  if (!form) return;
  const submitForm = initWorkflowForm("#reimbursementForm", {
    errorSelector: "#reimbursementError",
    successSelector: "#reimbursementSuccess",
    submitSelector: "#reimbursementSubmit",
  });
  const workflowId = form.dataset.workflowId;
  const commentInput = qs("#reimbursementComment");
  const rejectBtn = qs("#reimbursementReject");

  async function loadData() {
    if (!workflowId) {
      console.error("initPurchaseReimbursementPage: workflowId is empty");
      return;
    }
    try {
      const formData = await fetchWorkflowFormData(workflowId);
      if (!formData) {
        console.error("Failed to load workflow form data");
        return;
      }
      try {
        fillPurchaseSection(formData);
      } catch (e) {
        console.error("Error filling purchase section:", e);
      }
      try {
        fillPurchaseReimbursementSection(formData);
      } catch (e) {
        console.error("Error filling purchase reimbursement section:", e);
      }
      try {
        renderReceiveResultCards(qs("#receiveResultCards"), Array.isArray(formData.asset_receive_details) ? formData.asset_receive_details : []);
      } catch (e) {
        console.error("Error rendering receive result cards:", e);
      }
      try {
        renderITAssignResultCards(
          qs("#itAssignResultCards"),
          Array.isArray(formData.it_assign_details)
            ? formData.it_assign_details
            : Array.isArray(formData.asset_receive_details)
            ? formData.asset_receive_details
            : []
        );
      } catch (e) {
        console.error("Error rendering IT assign result cards:", e);
      }
      try {
        const setInputValue = (selector, value) => {
          const el = qs(selector);
          if (el) el.value = value || "";
        };
        setInputValue('input[name="reimbursement_no"]', formData.reimbursement_no || "");
        setInputValue('input[name="reimbursement_amount"]', hasMeaningfulValue(formData.reimbursement_amount) ? formData.reimbursement_amount : "");
        setInputValue('input[name="reimbursement_date"]', formData.reimbursement_date || "");
        setInputValue('input[name="contract_no"]', formData.contract_no || "");
        setInputValue('input[name="reimbursement_attachment"]', formData.reimbursement_attachment || "");
        if (commentInput) {
          commentInput.value = formData.reimbursement_comment || "";
        }
      } catch (e) {
        console.error("Error setting form input values:", e);
      }
    } catch (e) {
      console.error("Error in loadData:", e);
    }
  }

  form.addEventListener("submit", (e) => {
    e.preventDefault();
    const reimbursementNo = String(form.reimbursement_no ? form.reimbursement_no.value : "").trim();
    const reimbursementAmount = Number(form.reimbursement_amount ? form.reimbursement_amount.value : 0);
    const reimbursementDate = String(form.reimbursement_date ? form.reimbursement_date.value : "").trim();
    const contractNo = String(form.contract_no ? form.contract_no.value : "").trim();
    const reimbursementAttachment = String(form.reimbursement_attachment ? form.reimbursement_attachment.value : "").trim();
    const comment = commentInput ? commentInput.value.trim() : "";

    if (!reimbursementNo) {
      const errorBox = qs("#reimbursementError");
      if (errorBox) {
        errorBox.textContent = "请填写报销单号";
        toggle(errorBox, true);
      }
      return;
    }
    if (!Number.isFinite(reimbursementAmount) || reimbursementAmount <= 0) {
      const errorBox = qs("#reimbursementError");
      if (errorBox) {
        errorBox.textContent = "请填写有效的报销金额";
        toggle(errorBox, true);
      }
      return;
    }
    if (!reimbursementDate) {
      const errorBox = qs("#reimbursementError");
      if (errorBox) {
        errorBox.textContent = "请填写报销日期";
        toggle(errorBox, true);
      }
      return;
    }
    if (!contractNo) {
      const errorBox = qs("#reimbursementError");
      if (errorBox) {
        errorBox.textContent = "请填写合同编号";
        toggle(errorBox, true);
      }
      return;
    }
    const payload = {
      action: "approve",
      comment,
      form_data: {
        reimbursement_no: reimbursementNo,
        reimbursement_amount: reimbursementAmount,
        reimbursement_date: reimbursementDate,
        contract_no: contractNo,
        reimbursement_attachment: reimbursementAttachment,
        reimbursement_comment: comment,
      },
    };
    submitForm(payload, true, "采购报销单已提交，等待财务建卡。");
  });

  if (rejectBtn) {
    rejectBtn.addEventListener("click", (e) => {
      e.preventDefault();
      modalConfirm("确定要拒绝此申请吗？", { danger: true, confirmText: "拒绝" }).then((ok) => {
        if (!ok) return;
        submitForm({ action: "reject", comment: "采购拒绝报销单" });
      });
    });
  }

  loadData();
}
