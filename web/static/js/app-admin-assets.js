// 行政资产管理页

function initAdminAssetsPage() {
  const container = qs("#adminAssetsPage");
  if (!container) return;
  const bodyDataset = document.body.dataset || {};
  const canManage = String(bodyDataset.canManage || "").toLowerCase() === "true";

  // --- Tab elements ---
  const tabFixed = qs("#tabFixed");
  const tabConsumable = qs("#tabConsumable");
  const fixedSection = qs("#fixedSection");
  const consumableSection = qs("#consumableSection");

  // --- Fixed asset elements ---
  const fixedKeywordInput = qs("#fixedFilterKeyword");
  const fixedCategorySelect = qs("#fixedFilterCategory");
  const fixedStatusSelect = qs("#fixedFilterStatus");
  const fixedLevelSelect = qs("#fixedFilterLevel");
  const fixedResetBtn = qs("#fixedFilterReset");
  const fixedTableBody = qs("#fixedTableBody");
  const fixedTotalEl = qs("#fixedTotal");
  const fixedPageEl = qs("#fixedPage");
  const fixedTotalPagesEl = qs("#fixedTotalPages");
  const fixedTotalPagesDisplayEl = qs("#fixedTotalPagesDisplay");
  const fixedPrevBtn = qs("#fixedPrevPage");
  const fixedNextBtn = qs("#fixedNextPage");
  const fixedGotoPageInput = qs("#fixedGotoPageInput");
  const fixedGotoPageBtn = qs("#fixedGotoPageBtn");
  const fixedCreateBtn = qs("#adminAssetCreateBtn");

  // --- Consumable elements ---
  const consumableKeywordInput = qs("#consumableFilterKeyword");
  const consumableCategorySelect = qs("#consumableFilterCategory");
  const consumableResetBtn = qs("#consumableFilterReset");
  const consumableTableBody = qs("#consumableTableBody");
  const consumableTotalEl = qs("#consumableTotal");
  const consumablePageEl = qs("#consumablePage");
  const consumableTotalPagesEl = qs("#consumableTotalPages");
  const consumableTotalPagesDisplayEl = qs("#consumableTotalPagesDisplay");
  const consumablePrevBtn = qs("#consumablePrevPage");
  const consumableNextBtn = qs("#consumableNextPage");
  const consumableGotoPageInput = qs("#consumableGotoPageInput");
  const consumableGotoPageBtn = qs("#consumableGotoPageBtn");
  const consumableCreateBtn = qs("#consumableCreateBtn");

  // --- Fixed asset modal elements ---
  const fixedModal = qs("#fixedAssetModal");
  const fixedModalTitle = qs("#fixedAssetModalTitle");
  const fixedModalClose = qs("#fixedAssetModalClose");
  const fixedModalCancel = qs("#fixedAssetModalCancel");
  const fixedModalSave = qs("#fixedAssetModalSave");
  const fixedModalError = qs("#fixedAssetModalError");
  const fixedAssetNoInput = qs("#fixedAssetNo");
  const fixedCategoryInput = qs("#fixedCategory");
  const fixedNameInput = qs("#fixedName");
  const fixedBrandInput = qs("#fixedBrand");
  const fixedModelInput = qs("#fixedModel");
  const fixedColorInput = qs("#fixedColor");
  const fixedSizeInput = qs("#fixedSize");
  const fixedPurchaseDateInput = qs("#fixedPurchaseDate");
  const fixedPurchasePriceInput = qs("#fixedPurchasePrice");
  const fixedStatusInput = qs("#fixedStatus");
  const fixedLocationInput = qs("#fixedLocation");
  const fixedRemarkInput = qs("#fixedRemark");

  // --- Consumable modal elements ---
  const consumableModal = qs("#consumableModal");
  const consumableModalTitle = qs("#consumableModalTitle");
  const consumableModalClose = qs("#consumableModalClose");
  const consumableModalCancel = qs("#consumableModalCancel");
  const consumableModalSave = qs("#consumableModalSave");
  const consumableModalError = qs("#consumableModalError");
  const consumableCategoryInput = qs("#consumableCategory");
  const consumableNameInput = qs("#consumableName");
  const consumableBrandInput = qs("#consumableBrand");
  const consumableModelInput = qs("#consumableModel");
  const consumableUnitInput = qs("#consumableUnit");
  const consumableDescInput = qs("#consumableDescription");
  const consumableReturnableInput = qs("#consumableReturnable");
  const consumableRepairableInput = qs("#consumableRepairable");

  const lifecycleActionModal = qs("#adminLifecycleActionModal");
  const lifecycleActionTitle = qs("#adminLifecycleActionTitle");
  const lifecycleActionSubtitle = qs("#adminLifecycleActionSubtitle");
  const lifecycleActionClose = qs("#adminLifecycleActionClose");
  const lifecycleActionCancel = qs("#adminLifecycleActionCancel");
  const lifecycleActionSubmit = qs("#adminLifecycleActionSubmit");
  const lifecycleActionError = qs("#adminLifecycleActionError");
  const actionUserWrap = qs("#adminActionUserWrap");
  const actionUserSearch = qs("#adminActionUserSearch");
  const actionUserSelect = qs("#adminActionUser");
  const actionQuantityWrap = qs("#adminActionQuantityWrap");
  const actionQuantity = qs("#adminActionQuantity");
  const actionUnitPriceWrap = qs("#adminActionUnitPriceWrap");
  const actionUnitPrice = qs("#adminActionUnitPrice");
  const actionDispositionWrap = qs("#adminActionDispositionWrap");
  const actionDisposition = qs("#adminActionDisposition");
  const actionRemarkLabel = qs("#adminActionRemarkLabel");
  const actionRemark = qs("#adminActionRemark");

  // --- Stock adjust modal elements ---
  const stockModal = qs("#stockAdjustModal");
  const stockModalClose = qs("#stockAdjustModalClose");
  const stockModalCancel = qs("#stockAdjustModalCancel");
  const stockModalSave = qs("#stockAdjustModalSave");
  const stockModalError = qs("#stockAdjustModalError");
  const stockDeltaInput = qs("#stockAdjustDelta");
  const stockRemarkInput = qs("#stockAdjustRemark");

  // --- State ---
  let currentTab = "fixed";
  const state = {
    fixedPage: 1,
    fixedPageSize: 20,
    fixedTotal: 0,
    fixedItems: [],
    fixedEditingId: null,
    fixedDraftId: null,
    consumablePage: 1,
    consumablePageSize: 20,
    consumableTotal: 0,
    consumableItems: [],
    consumableEditingId: null,
    stockItemId: null,
    fixedCheckoutId: null,
    consumableCheckoutId: null,
    lifecycleAction: null,
    lifecycleItemId: null,
  };

  const statusMap = {
    idle: "闲置",
    in_use: "在用",
    maintenance: "维修中",
    missing: "缺失",
    scrapped: "已报废",
    disposed: "已处置",
  };

  const statusClassMap = {
    idle: "bg-gray-100 text-gray-700",
    in_use: "bg-green-100 text-green-700",
    maintenance: "bg-amber-100 text-amber-700",
    missing: "bg-orange-100 text-orange-700",
    scrapped: "bg-red-100 text-red-700",
    disposed: "bg-purple-100 text-purple-700",
  };

  const categoryLabelMap = {
    furniture: "办公家具",
    office_equipment: "办公设备",
    appliance: "家电",
    vehicle: "车辆",
    transport: "交通工具",
    decoration: "装饰/绿化",
  };

  // --- Category-specific field switching via data-show-for ---
  function updateAdminCategoryFields(category) {
    var formFields = document.getElementById("fixedFormFields");
    if (!formFields) return;
    formFields.querySelectorAll("[data-show-for]").forEach(function (el) {
      var allowed = el.getAttribute("data-show-for").split(",");
      if (category && allowed.indexOf(category) !== -1) {
        el.classList.remove("hidden");
      } else {
        el.classList.add("hidden");
        // Clear hidden field values
        var input = el.querySelector("input, select, textarea");
        if (input) input.value = "";
      }
    });
  }

  // --- Tab switching ---
  function switchTab(tab) {
    currentTab = tab;
    if (tab === "fixed") {
      if (tabFixed) {
        tabFixed.classList.add("bg-white", "text-gray-900", "shadow-sm");
        tabFixed.classList.remove("text-gray-500");
      }
      if (tabConsumable) {
        tabConsumable.classList.remove("bg-white", "text-gray-900", "shadow-sm");
        tabConsumable.classList.add("text-gray-500");
      }
      if (fixedSection) fixedSection.classList.remove("hidden");
      if (consumableSection) consumableSection.classList.add("hidden");
      if (fixedCreateBtn) fixedCreateBtn.classList.remove("hidden");
    } else {
      if (tabConsumable) {
        tabConsumable.classList.add("bg-white", "text-gray-900", "shadow-sm");
        tabConsumable.classList.remove("text-gray-500");
      }
      if (tabFixed) {
        tabFixed.classList.remove("bg-white", "text-gray-900", "shadow-sm");
        tabFixed.classList.add("text-gray-500");
      }
      if (fixedSection) fixedSection.classList.add("hidden");
      if (consumableSection) consumableSection.classList.remove("hidden");
      if (fixedCreateBtn) fixedCreateBtn.classList.add("hidden");
      loadConsumables(1);
    }
  }

  // Expose to global for onclick
  window.switchAdminAssetTab = switchTab;

  // ===================== Fixed Assets =====================

  function loadAdminFixedAssets(page) {
    state.fixedPage = page || state.fixedPage;
    if (!fixedTableBody) return;
    const params = new URLSearchParams();
    params.set("page", String(state.fixedPage));
    params.set("page_size", String(state.fixedPageSize));
    const keyword = fixedKeywordInput ? fixedKeywordInput.value.trim() : "";
    const category = fixedCategorySelect ? fixedCategorySelect.value : "";
    const status = fixedStatusSelect ? fixedStatusSelect.value : "";
    const level = fixedLevelSelect ? fixedLevelSelect.value : "";
    if (keyword) params.set("keyword", keyword);
    if (category) params.set("category", category);
    if (status) params.set("status", status);
    if (level) params.set("asset_level", level);

    fetch("/api/admin-assets?" + params.toString())
      .then(function (r) { return r.json(); })
      .then(function (data) {
        if (!data || data.code !== 0) throw new Error((data && data.message) || "加载失败");
        const items = data.data || [];
        state.fixedItems = items;
        state.fixedTotal = data.total || items.length || 0;
        const totalPages = Math.max(1, Math.ceil(state.fixedTotal / state.fixedPageSize));
        if (fixedTotalEl) fixedTotalEl.textContent = String(state.fixedTotal);
        if (fixedPageEl) fixedPageEl.textContent = String(state.fixedPage);
        if (fixedTotalPagesEl) fixedTotalPagesEl.textContent = String(totalPages);
        if (fixedTotalPagesDisplayEl) fixedTotalPagesDisplayEl.textContent = String(totalPages);
        if (fixedPrevBtn) fixedPrevBtn.disabled = state.fixedPage <= 1;
        if (fixedNextBtn) fixedNextBtn.disabled = state.fixedPage >= totalPages;

        if (!items.length) {
          fixedTableBody.innerHTML = '<tr><td colspan="9" class="px-4 py-6 text-center text-sm text-gray-400">暂无数据</td></tr>';
          return;
        }

        fixedTableBody.innerHTML = items.map(function (item) {
          var itemId = item.id || item.ID;
          var statusLabel = statusMap[item.status] || item.status || "-";
          var statusClass = statusClassMap[item.status] || "bg-gray-100 text-gray-700";
          return '<tr data-fixed-id="' + escapeHTML(itemId) + '">' +
            '<td class="px-3 py-2 text-sm font-medium text-gray-900">' + escapeHTML(item.asset_no || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-900">' + escapeHTML(item.name || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(categoryLabelMap[item.category] || item.category || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.brand || "-") + '</td>' +
            '<td class="px-3 py-2"><span class="px-2 py-1 text-xs rounded-full ' + statusClass + '">' + escapeHTML(statusLabel) + '</span></td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.asset_level === "fixed" ? "固定资产" : item.asset_level === "low_value" ? "低值资产" : "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.location || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.responsible_user_name || "-") + '</td>' +
            '<td class="px-3 py-2"><div class="flex items-center gap-2">' +
              (canManage ? '<button data-edit-fixed="' + escapeHTML(itemId) + '" class="text-blue-600 text-xs hover:underline">编辑</button>' : '') +
              (canManage && item.status === 'idle' ? '<button data-checkout-fixed="' + escapeHTML(itemId) + '" class="text-emerald-600 text-xs hover:underline">领用</button>' : '') +
              (item.status === 'in_use' ? '<button data-return-fixed="' + escapeHTML(itemId) + '" class="text-amber-600 text-xs hover:underline">退回</button>' : '') +
              (canManage && ['idle', 'maintenance', 'missing'].indexOf(item.status) >= 0 ? '<button data-scrap-fixed="' + escapeHTML(itemId) + '" class="text-red-600 text-xs hover:underline">报废</button>' : '') +
            '</div></td>' +
          '</tr>';
        }).join("");

        // Bind edit buttons
        fixedTableBody.querySelectorAll("[data-edit-fixed]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            var id = btn.dataset.editFixed;
            var item = state.fixedItems.find(function (it) { return String(it.id || it.ID) === String(id); });
            if (item) openFixedModal(item);
          });
        });

        // Bind checkout buttons
        fixedTableBody.querySelectorAll("[data-checkout-fixed]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            openFixedCheckoutModal(btn.dataset.checkoutFixed);
          });
        });

        // Bind return buttons
        fixedTableBody.querySelectorAll("[data-return-fixed]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            returnFixedAsset(btn.dataset.returnFixed);
          });
        });
        fixedTableBody.querySelectorAll("[data-scrap-fixed]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            openLifecycleAction("fixed-scrap", btn.dataset.scrapFixed);
          });
        });
      })
      .catch(function (err) {
        fixedTableBody.innerHTML = '<tr><td colspan="9" class="px-4 py-6 text-center text-sm text-red-400">加载失败</td></tr>';
      });
  }

  function resetFixedModal() {
    if (fixedModalError) fixedModalError.textContent = "";
    if (fixedAssetNoInput) fixedAssetNoInput.value = "";
    if (fixedCategoryInput) fixedCategoryInput.value = "";
    if (fixedNameInput) fixedNameInput.value = "";
    if (fixedBrandInput) fixedBrandInput.value = "";
    if (fixedModelInput) fixedModelInput.value = "";
    if (fixedColorInput) fixedColorInput.value = "";
    if (fixedSizeInput) fixedSizeInput.value = "";
    if (fixedPurchaseDateInput) fixedPurchaseDateInput.value = "";
    if (fixedPurchasePriceInput) fixedPurchasePriceInput.value = "";
    if (fixedStatusInput) fixedStatusInput.value = "idle";
    if (fixedLocationInput) fixedLocationInput.value = "";
    if (fixedRemarkInput) fixedRemarkInput.value = "";
    updateAdminCategoryFields("");
    state.fixedEditingId = null;
    state.fixedDraftId = null;
  }

  function openFixedModal(item) {
    if (!fixedModal) return;
    resetFixedModal();
    var draftBtn = qs("#fixedAssetModalDraft");
    if (draftBtn) draftBtn.classList.toggle("hidden", !!item);
    if (item) {
      state.fixedEditingId = item.id || item.ID || null;
      if (fixedModalTitle) fixedModalTitle.textContent = "编辑行政固定资产";
      if (fixedAssetNoInput) fixedAssetNoInput.value = item.asset_no || "";
      if (fixedCategoryInput) fixedCategoryInput.value = item.category || "";
      if (fixedNameInput) fixedNameInput.value = item.name || "";
      if (fixedBrandInput) fixedBrandInput.value = item.brand || "";
      if (fixedModelInput) fixedModelInput.value = item.model || "";
      if (fixedColorInput) fixedColorInput.value = item.color || "";
      if (fixedSizeInput) fixedSizeInput.value = item.size || "";
      if (fixedPurchaseDateInput && item.purchase_date) {
        var d = new Date(item.purchase_date);
        fixedPurchaseDateInput.value = d.toISOString().split("T")[0];
      }
      if (fixedPurchasePriceInput) fixedPurchasePriceInput.value = item.purchase_price || "";
      if (fixedStatusInput) fixedStatusInput.value = item.status || "idle";
      if (fixedLocationInput) fixedLocationInput.value = item.location || "";
      if (fixedRemarkInput) fixedRemarkInput.value = item.remark || "";

      // Populate category-specific fields
      var cat = item.category || "";
      updateAdminCategoryFields(cat);
      if (cat === "furniture" || cat === "decoration") {
        var matEl = document.getElementById("fixedMaterial");
        if (matEl) matEl.value = item.material || "";
        var locEl = document.getElementById("fixedLocationDetail");
        if (locEl) locEl.value = item.location_detail || "";
      } else if (cat === "office_equipment" || cat === "transport") {
        var snEl = document.getElementById("fixedSN");
        if (snEl) snEl.value = item.sn || "";
        var warEl = document.getElementById("fixedWarrantyEndDate");
        if (warEl && item.warranty_end_date) {
          var wd = new Date(item.warranty_end_date);
          warEl.value = wd.toISOString().split("T")[0];
        }
      } else if (cat === "appliance") {
        var prEl = document.getElementById("fixedPowerRating");
        if (prEl) prEl.value = item.power_rating || "";
        var warAppEl = document.getElementById("fixedWarrantyEndDateApp");
        if (warAppEl && item.warranty_end_date) {
          var wad = new Date(item.warranty_end_date);
          warAppEl.value = wad.toISOString().split("T")[0];
        }
      } else if (cat === "vehicle") {
        var pnEl = document.getElementById("fixedPlateNumber");
        if (pnEl) pnEl.value = item.plate_number || "";
        var enEl = document.getElementById("fixedEngineNo");
        if (enEl) enEl.value = item.engine_no || "";
        var insEl = document.getElementById("fixedInsuranceDate");
        if (insEl && item.insurance_date) {
          var id2 = new Date(item.insurance_date);
          insEl.value = id2.toISOString().split("T")[0];
        }
      }
    } else {
      if (fixedModalTitle) fixedModalTitle.textContent = "新增行政固定资产";
      maybeRestoreFixedDraft();
    }
    fixedModal.classList.remove("hidden");
    fixedModal.classList.add("flex");
  }

  function closeFixedModal() {
    if (!fixedModal) return;
    fixedModal.classList.add("hidden");
    fixedModal.classList.remove("flex");
    resetFixedModal();
  }

  function collectFixedPayload() {
    if (!fixedCategoryInput || !fixedNameInput) return null;
    var payload = {
      asset_no: fixedAssetNoInput ? fixedAssetNoInput.value.trim() : "",
      category: fixedCategoryInput.value.trim(),
      name: fixedNameInput.value.trim(),
      brand: fixedBrandInput ? fixedBrandInput.value.trim() : "",
      model: fixedModelInput ? fixedModelInput.value.trim() : "",
      color: fixedColorInput ? fixedColorInput.value.trim() : "",
      size: fixedSizeInput ? fixedSizeInput.value.trim() : "",
      purchase_date: fixedPurchaseDateInput ? fixedPurchaseDateInput.value.trim() : "",
      purchase_price: fixedPurchasePriceInput ? parseFloat(fixedPurchasePriceInput.value) || 0 : 0,
      status: fixedStatusInput ? fixedStatusInput.value : "idle",
      location: fixedLocationInput ? fixedLocationInput.value.trim() : "",
      remark: fixedRemarkInput ? fixedRemarkInput.value.trim() : "",
      material: "",
      location_detail: "",
      sn: "",
      warranty_end_date: "",
      plate_number: "",
      engine_no: "",
      insurance_date: "",
      power_rating: "",
    };

    // Category-specific fields
    var cat = fixedCategoryInput.value.trim();
    if (cat === "furniture" || cat === "decoration") {
      var matEl = document.getElementById("fixedMaterial");
      if (matEl) payload.material = matEl.value.trim();
      var locEl = document.getElementById("fixedLocationDetail");
      if (locEl) payload.location_detail = locEl.value.trim();
    } else if (cat === "office_equipment" || cat === "transport") {
      var snEl = document.getElementById("fixedSN");
      if (snEl) payload.sn = snEl.value.trim();
      var warEl = document.getElementById("fixedWarrantyEndDate");
      if (warEl) payload.warranty_end_date = warEl.value;
    } else if (cat === "appliance") {
      var prEl = document.getElementById("fixedPowerRating");
      if (prEl) payload.power_rating = prEl.value.trim();
      var warAppEl = document.getElementById("fixedWarrantyEndDateApp");
      if (warAppEl) payload.warranty_end_date = warAppEl.value;
    } else if (cat === "vehicle") {
      var pnEl = document.getElementById("fixedPlateNumber");
      if (pnEl) payload.plate_number = pnEl.value.trim();
      var enEl = document.getElementById("fixedEngineNo");
      if (enEl) payload.engine_no = enEl.value.trim();
      var insEl = document.getElementById("fixedInsuranceDate");
      if (insEl) payload.insurance_date = insEl.value;
    }

    return payload;
  }

  // 将草稿内容回填到弹窗表单
  function fillFixedModalFromPayload(payload) {
    if (!payload) return;
    var setVal = function (id, value) {
      var el = document.getElementById(id);
      if (el) el.value = value || "";
    };
    setVal("fixedAssetNo", payload.asset_no);
    setVal("fixedCategory", payload.category);
    setVal("fixedName", payload.name);
    setVal("fixedBrand", payload.brand);
    setVal("fixedModel", payload.model);
    setVal("fixedColor", payload.color);
    setVal("fixedSize", payload.size);
    setVal("fixedPurchaseDate", payload.purchase_date);
    setVal("fixedPurchasePrice", payload.purchase_price || "");
    setVal("fixedLocation", payload.location);
    setVal("fixedRemark", payload.remark);
    updateAdminCategoryFields(payload.category || "");
    setVal("fixedMaterial", payload.material);
    setVal("fixedLocationDetail", payload.location_detail);
    setVal("fixedSN", payload.sn);
    setVal("fixedWarrantyEndDate", payload.warranty_end_date);
    setVal("fixedWarrantyEndDateApp", payload.warranty_end_date);
    setVal("fixedPowerRating", payload.power_rating);
    setVal("fixedPlateNumber", payload.plate_number);
    setVal("fixedEngineNo", payload.engine_no);
    setVal("fixedInsuranceDate", payload.insurance_date);
  }

  // 打开新增弹窗时检测暂存草稿，提示继续编辑
  function maybeRestoreFixedDraft() {
    if (state.fixedEditingId) return;
    fetchJSON("/api/workflow/drafts?business_type=admin_inbound")
      .then(function (res) {
        var data = res.data;
        var drafts = data && data.code === 0 && Array.isArray(data.data) ? data.data : [];
        if (!drafts.length) return;
        var latest = drafts[0];
        var when = (latest.updated_at || "").replace("T", " ").slice(0, 16);
        modalConfirm("检测到暂存的入库草稿「" + (latest.title || "未命名") + "」（" + when + "），是否继续编辑？")
          .then(function (ok) {
            if (!ok) return;
            var payload = null;
            try { payload = JSON.parse(latest.payload || "{}"); } catch (e) { payload = null; }
            if (!payload) return;
            state.fixedDraftId = latest.id;
            fillFixedModalFromPayload(payload);
          });
      })
      .catch(function () {});
  }

  // 暂存当前填写进度
  function saveFixedDraft() {
    var payload = collectFixedPayload();
    if (!payload) return;
    var draftBtn = qs("#fixedAssetModalDraft");
    if (draftBtn) draftBtn.disabled = true;
    var body = { business_type: "admin_inbound", title: payload.name || "", payload: payload };
    var isUpdate = !!state.fixedDraftId;
    var url = isUpdate ? "/api/workflow/drafts/" + state.fixedDraftId : "/api/workflow/drafts";
    fetchJSON(url, { method: isUpdate ? "PUT" : "POST", body: JSON.stringify(body) })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "暂存失败");
        if (!isUpdate && data.data && data.data.id) state.fixedDraftId = data.data.id;
        modalAlert("草稿已暂存，可在下次打开时继续填写").catch(function () {});
        closeFixedModal();
      })
      .catch(function (err) {
        if (fixedModalError) fixedModalError.textContent = err.message || "暂存失败";
      })
      .finally(function () {
        if (draftBtn) draftBtn.disabled = false;
      });
  }

  function saveFixedAsset() {
    var payload = collectFixedPayload();
    if (!payload) return;

    if (!payload.category || !payload.name) {
      if (fixedModalError) fixedModalError.textContent = "类别和名称不能为空";
      return;
    }
    if (!state.fixedEditingId && payload.purchase_price < 1000) {
      if (fixedModalError) fixedModalError.textContent = "行政资产入库单价不得低于 1000 元，低值耗材请走行政耗材入库";
      return;
    }
    if (fixedModalError) fixedModalError.textContent = "";

    var url = state.fixedEditingId ? "/api/admin-assets/" + state.fixedEditingId : "/api/admin-assets/inbound-workflow";
    var method = state.fixedEditingId ? "PUT" : "POST";

    fetchJSON(url, { method: method, body: JSON.stringify(payload) })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "保存失败");
        // 提交成功后清理对应草稿
        if (state.fixedDraftId) {
          fetchJSON("/api/workflow/drafts/" + state.fixedDraftId, { method: "DELETE" }).catch(function () {});
          state.fixedDraftId = null;
        }
        closeFixedModal();
        if (state.fixedEditingId) {
          loadAdminFixedAssets(state.fixedPage);
        } else {
          var price = Number(payload.purchase_price) || 0;
          var tip = price >= 4000
            ? "入库流程已提交，该资产为固定资产（单价≥4000元），审批后将流转财务建卡"
            : "入库流程已提交，该资产为低值资产（1000元≤单价<4000元），无需流转财务";
          modalAlert(tip).catch(function () {});
          window.location.href = "/workflow/pending";
        }
      })
      .catch(function (err) {
        if (fixedModalError) fixedModalError.textContent = err.message || "保存失败";
      });
  }

  function deleteFixedAsset(id) {
    if (!id) return;
    modalConfirm("确定要删除该行政固定资产吗？删除后不可恢复。")
      .then(function () {
        return fetchJSON("/api/admin-assets/" + id, { method: "DELETE" });
      })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "删除失败");
        loadAdminFixedAssets(state.fixedPage);
      })
      .catch(function (err) {
        if (err && err.message) {
          modalAlert(err.message).catch(function () {});
        }
      });
  }

  // ===================== Consumables =====================

  function loadConsumables(page) {
    state.consumablePage = page || state.consumablePage;
    if (!consumableTableBody) return;
    var params = new URLSearchParams();
    params.set("page", String(state.consumablePage));
    params.set("page_size", String(state.consumablePageSize));
    var keyword = consumableKeywordInput ? consumableKeywordInput.value.trim() : "";
    var category = consumableCategorySelect ? consumableCategorySelect.value : "";
    if (keyword) params.set("keyword", keyword);
    if (category) params.set("category", category);

    fetch("/api/admin-consumables?" + params.toString())
      .then(function (r) { return r.json(); })
      .then(function (data) {
        if (!data || data.code !== 0) throw new Error((data && data.message) || "加载失败");
        var items = data.data || [];
        state.consumableItems = items;
        state.consumableTotal = data.total || items.length || 0;
        var totalPages = Math.max(1, Math.ceil(state.consumableTotal / state.consumablePageSize));
        if (consumableTotalEl) consumableTotalEl.textContent = String(state.consumableTotal);
        if (consumablePageEl) consumablePageEl.textContent = String(state.consumablePage);
        if (consumableTotalPagesEl) consumableTotalPagesEl.textContent = String(totalPages);
        if (consumableTotalPagesDisplayEl) consumableTotalPagesDisplayEl.textContent = String(totalPages);
        if (consumablePrevBtn) consumablePrevBtn.disabled = state.consumablePage <= 1;
        if (consumableNextBtn) consumableNextBtn.disabled = state.consumablePage >= totalPages;

        if (!items.length) {
          consumableTableBody.innerHTML = '<tr><td colspan="8" class="px-4 py-6 text-center text-sm text-gray-400">暂无数据</td></tr>';
          return;
        }

        consumableTableBody.innerHTML = items.map(function (item) {
          var itemId = item.id || item.ID;
          var stockQty = Number(item.stock_quantity || 0);
          var safetyStock = Number(item.safety_stock || 0);
          var stockHtml = safetyStock > 0 && stockQty <= safetyStock
            ? stockQty + ' <span class="ml-2 inline-flex items-center rounded-full bg-amber-100 px-2 py-0.5 text-xs text-amber-700">低库存</span>'
            : String(stockQty);
          return '<tr data-consumable-id="' + escapeHTML(itemId) + '">' +
            '<td class="px-3 py-2 text-sm font-medium text-gray-900">' + escapeHTML(item.name || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.category || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.brand || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.model || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(item.unit || "-") + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-900">' + stockHtml + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + safetyStock + '</td>' +
            '<td class="px-3 py-2"><div class="flex items-center gap-2">' +
              (canManage ? '<button data-edit-consumable="' + escapeHTML(itemId) + '" class="text-blue-600 text-xs hover:underline">编辑</button>' +
              '<button data-inbound-consumable="' + escapeHTML(itemId) + '" class="text-emerald-600 text-xs hover:underline">采购入库</button>' +
              '<button data-stock-consumable="' + escapeHTML(itemId) + '" class="text-gray-600 text-xs hover:underline">盘点调整</button>' +
              '<button data-checkout-consumable="' + escapeHTML(itemId) + '" class="text-indigo-600 text-xs hover:underline">领用</button>' +
              (stockQty > 0 ? '<button data-scrap-consumable="' + escapeHTML(itemId) + '" class="text-red-600 text-xs hover:underline">报废</button>' : '') : '') +
              (item.returnable ? '<button data-return-consumable="' + escapeHTML(itemId) + '" class="text-amber-600 text-xs hover:underline">退回</button>' : (!canManage ? '-' : '')) +
            '</div></td>' +
          '</tr>';
        }).join("");

        // Bind edit buttons
        consumableTableBody.querySelectorAll("[data-edit-consumable]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            var id = btn.dataset.editConsumable;
            var item = state.consumableItems.find(function (it) { return String(it.id || it.ID) === String(id); });
            if (item) openConsumableModal(item);
          });
        });

        // Bind stock adjust buttons
        consumableTableBody.querySelectorAll("[data-stock-consumable]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            openStockAdjustModal(btn.dataset.stockConsumable);
          });
        });

        // Bind consumable checkout buttons
        consumableTableBody.querySelectorAll("[data-checkout-consumable]").forEach(function (btn) {
          btn.addEventListener("click", function () {
            openConsumableCheckoutModal(btn.dataset.checkoutConsumable);
          });
        });
        consumableTableBody.querySelectorAll("[data-inbound-consumable]").forEach(function (btn) {
          btn.addEventListener("click", function () { openLifecycleAction("consumable-inbound", btn.dataset.inboundConsumable); });
        });
        consumableTableBody.querySelectorAll("[data-return-consumable]").forEach(function (btn) {
          btn.addEventListener("click", function () { openLifecycleAction("consumable-return", btn.dataset.returnConsumable); });
        });
        consumableTableBody.querySelectorAll("[data-scrap-consumable]").forEach(function (btn) {
          btn.addEventListener("click", function () { openLifecycleAction("consumable-scrap", btn.dataset.scrapConsumable); });
        });
      })
      .catch(function (err) {
        consumableTableBody.innerHTML = '<tr><td colspan="8" class="px-4 py-6 text-center text-sm text-red-400">加载失败</td></tr>';
      });
  }

  function resetConsumableModal() {
    if (consumableModalError) consumableModalError.textContent = "";
    if (consumableCategoryInput) consumableCategoryInput.value = "";
    if (consumableNameInput) consumableNameInput.value = "";
    if (consumableBrandInput) consumableBrandInput.value = "";
    if (consumableModelInput) consumableModelInput.value = "";
    if (consumableUnitInput) consumableUnitInput.value = "";
    if (consumableDescInput) consumableDescInput.value = "";
    if (consumableReturnableInput) consumableReturnableInput.checked = false;
    if (consumableRepairableInput) consumableRepairableInput.checked = false;
    state.consumableEditingId = null;
  }

  function openConsumableModal(item) {
    if (!consumableModal) return;
    resetConsumableModal();
    if (item) {
      state.consumableEditingId = item.id || item.ID || null;
      if (consumableModalTitle) consumableModalTitle.textContent = "编辑行政耗材";
      if (consumableCategoryInput) consumableCategoryInput.value = item.category || "";
      if (consumableNameInput) consumableNameInput.value = item.name || "";
      if (consumableBrandInput) consumableBrandInput.value = item.brand || "";
      if (consumableModelInput) consumableModelInput.value = item.model || "";
      if (consumableUnitInput) consumableUnitInput.value = item.unit || "";
      if (consumableDescInput) consumableDescInput.value = item.description || "";
      if (consumableReturnableInput) consumableReturnableInput.checked = !!item.returnable;
      if (consumableRepairableInput) consumableRepairableInput.checked = !!item.repairable;
    } else {
      if (consumableModalTitle) consumableModalTitle.textContent = "新增行政耗材";
    }
    consumableModal.classList.remove("hidden");
    consumableModal.classList.add("flex");
  }

  function closeConsumableModal() {
    if (!consumableModal) return;
    consumableModal.classList.add("hidden");
    consumableModal.classList.remove("flex");
    resetConsumableModal();
  }

  function saveConsumable() {
    if (!consumableCategoryInput || !consumableNameInput) return;
    var payload = {
      category: consumableCategoryInput.value.trim(),
      name: consumableNameInput.value.trim(),
      brand: consumableBrandInput ? consumableBrandInput.value.trim() : "",
      model: consumableModelInput ? consumableModelInput.value.trim() : "",
      unit: consumableUnitInput ? consumableUnitInput.value.trim() : "",
      description: consumableDescInput ? consumableDescInput.value.trim() : "",
      returnable: consumableReturnableInput ? consumableReturnableInput.checked : false,
      repairable: consumableRepairableInput ? consumableRepairableInput.checked : false,
    };
    if (!payload.category || !payload.name) {
      if (consumableModalError) consumableModalError.textContent = "类别和名称不能为空";
      return;
    }
    if (consumableModalError) consumableModalError.textContent = "";

    var url = state.consumableEditingId ? "/api/admin-consumables/" + state.consumableEditingId : "/api/admin-consumables";
    var method = state.consumableEditingId ? "PUT" : "POST";

    fetchJSON(url, { method: method, body: JSON.stringify(payload) })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "保存失败");
        closeConsumableModal();
        loadConsumables(state.consumableEditingId ? state.consumablePage : 1);
      })
      .catch(function (err) {
        if (consumableModalError) consumableModalError.textContent = err.message || "保存失败";
      });
  }

  // ===================== Stock Adjust =====================

  function openStockAdjustModal(itemId) {
    if (!stockModal) return;
    state.stockItemId = itemId;
    if (stockDeltaInput) stockDeltaInput.value = "";
    if (stockRemarkInput) stockRemarkInput.value = "";
    if (stockModalError) stockModalError.textContent = "";
    stockModal.classList.remove("hidden");
    stockModal.classList.add("flex");
  }

  function closeStockAdjustModal() {
    if (!stockModal) return;
    stockModal.classList.add("hidden");
    stockModal.classList.remove("flex");
    state.stockItemId = null;
  }

  function submitStockAdjust() {
    if (!state.stockItemId || !stockDeltaInput) return;
    var delta = parseInt(stockDeltaInput.value, 10);
    if (Number.isNaN(delta) || delta === 0) {
      if (stockModalError) stockModalError.textContent = "请输入有效的调整数量";
      return;
    }
    if (!stockRemarkInput || !stockRemarkInput.value.trim()) {
      if (stockModalError) stockModalError.textContent = "请填写库存调整原因";
      return;
    }
    if (stockModalError) stockModalError.textContent = "";

    fetchJSON("/api/admin-consumables/stock-adjust", {
      method: "POST",
      body: JSON.stringify({
        item_id: state.stockItemId,
        delta: delta,
        remark: stockRemarkInput ? stockRemarkInput.value.trim() : "",
      }),
    })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "调整失败");
        closeStockAdjustModal();
        loadConsumables(state.consumablePage);
      })
      .catch(function (err) {
        if (stockModalError) stockModalError.textContent = err.message || "调整失败";
      });
  }

  // ===================== Event Bindings =====================

  // Fixed asset modal
  if (fixedModalClose) fixedModalClose.addEventListener("click", closeFixedModal);
  if (fixedModalCancel) fixedModalCancel.addEventListener("click", closeFixedModal);
  if (fixedModalSave) fixedModalSave.addEventListener("click", saveFixedAsset);
  var fixedModalDraft = qs("#fixedAssetModalDraft");
  if (fixedModalDraft) fixedModalDraft.addEventListener("click", saveFixedDraft);
  if (fixedModal) fixedModal.addEventListener("click", function (e) { if (e.target === fixedModal) closeFixedModal(); });
  if (fixedCreateBtn && canManage) fixedCreateBtn.addEventListener("click", function () { openFixedModal(); });
  if (fixedCategoryInput) fixedCategoryInput.addEventListener("change", function () {
    updateAdminCategoryFields(this.value);
  });

  // Fixed asset filters
  if (fixedKeywordInput) fixedKeywordInput.addEventListener("input", debounce(function () { loadAdminFixedAssets(1); }, 300));
  if (fixedCategorySelect) fixedCategorySelect.addEventListener("change", function () { loadAdminFixedAssets(1); });
  if (fixedStatusSelect) fixedStatusSelect.addEventListener("change", function () { loadAdminFixedAssets(1); });
  if (fixedLevelSelect) fixedLevelSelect.addEventListener("change", function () { loadAdminFixedAssets(1); });
  if (fixedResetBtn) fixedResetBtn.addEventListener("click", function () {
    if (fixedKeywordInput) fixedKeywordInput.value = "";
    if (fixedCategorySelect) fixedCategorySelect.value = "";
    if (fixedStatusSelect) fixedStatusSelect.value = "";
    if (fixedLevelSelect) fixedLevelSelect.value = "";
    loadAdminFixedAssets(1);
  });

  // Fixed asset pagination
  if (fixedPrevBtn) fixedPrevBtn.addEventListener("click", function () { if (state.fixedPage > 1) loadAdminFixedAssets(state.fixedPage - 1); });
  if (fixedNextBtn) fixedNextBtn.addEventListener("click", function () {
    var totalPages = Math.max(1, Math.ceil(state.fixedTotal / state.fixedPageSize));
    if (state.fixedPage < totalPages) loadAdminFixedAssets(state.fixedPage + 1);
  });
  if (fixedGotoPageBtn) fixedGotoPageBtn.addEventListener("click", function () {
    var page = parseInt(fixedGotoPageInput.value, 10);
    if (page && page > 0) {
      var totalPages = Math.max(1, Math.ceil(state.fixedTotal / state.fixedPageSize));
      if (page <= totalPages) loadAdminFixedAssets(page);
    }
  });
  if (fixedGotoPageInput) fixedGotoPageInput.addEventListener("keypress", function (e) {
    if (e.key === "Enter") fixedGotoPageBtn && fixedGotoPageBtn.click();
  });

  // Consumable modal
  if (consumableModalClose) consumableModalClose.addEventListener("click", closeConsumableModal);
  if (consumableModalCancel) consumableModalCancel.addEventListener("click", closeConsumableModal);
  if (consumableModalSave) consumableModalSave.addEventListener("click", saveConsumable);
  if (consumableModal) consumableModal.addEventListener("click", function (e) { if (e.target === consumableModal) closeConsumableModal(); });
  if (consumableCreateBtn && canManage) consumableCreateBtn.addEventListener("click", function () { openConsumableModal(); });

  // Consumable filters
  if (consumableKeywordInput) consumableKeywordInput.addEventListener("input", debounce(function () { loadConsumables(1); }, 300));
  if (consumableCategorySelect) consumableCategorySelect.addEventListener("change", function () { loadConsumables(1); });
  if (consumableResetBtn) consumableResetBtn.addEventListener("click", function () {
    if (consumableKeywordInput) consumableKeywordInput.value = "";
    if (consumableCategorySelect) consumableCategorySelect.value = "";
    loadConsumables(1);
  });

  // Consumable pagination
  if (consumablePrevBtn) consumablePrevBtn.addEventListener("click", function () { if (state.consumablePage > 1) loadConsumables(state.consumablePage - 1); });
  if (consumableNextBtn) consumableNextBtn.addEventListener("click", function () {
    var totalPages = Math.max(1, Math.ceil(state.consumableTotal / state.consumablePageSize));
    if (state.consumablePage < totalPages) loadConsumables(state.consumablePage + 1);
  });
  if (consumableGotoPageBtn) consumableGotoPageBtn.addEventListener("click", function () {
    var page = parseInt(consumableGotoPageInput.value, 10);
    if (page && page > 0) {
      var totalPages = Math.max(1, Math.ceil(state.consumableTotal / state.consumablePageSize));
      if (page <= totalPages) loadConsumables(page);
    }
  });
  if (consumableGotoPageInput) consumableGotoPageInput.addEventListener("keypress", function (e) {
    if (e.key === "Enter") consumableGotoPageBtn && consumableGotoPageBtn.click();
  });

  // Stock adjust modal
  if (stockModalClose) stockModalClose.addEventListener("click", closeStockAdjustModal);
  if (stockModalCancel) stockModalCancel.addEventListener("click", closeStockAdjustModal);
  if (stockModalSave) stockModalSave.addEventListener("click", submitStockAdjust);
  if (stockModal) stockModal.addEventListener("click", function (e) { if (e.target === stockModal) closeStockAdjustModal(); });

  // ===================== Fixed Asset Checkout/Return =====================

  var fixedCheckoutModal = qs("#fixedCheckoutModal");
  var fixedCheckoutModalClose = qs("#fixedCheckoutModalClose");
  var fixedCheckoutModalCancel = qs("#fixedCheckoutModalCancel");
  var fixedCheckoutModalSubmit = qs("#fixedCheckoutModalSubmit");
  var fixedCheckoutModalError = qs("#fixedCheckoutModalError");
  var fixedCheckoutUserSearch = qs("#fixedCheckoutUserSearch");
  var fixedCheckoutUserSelect = qs("#fixedCheckoutUserSelect");
  var fixedCheckoutRemark = qs("#fixedCheckoutRemark");

  // Consumable checkout modal refs
  var consumableCheckoutModal = qs("#consumableCheckoutModal");
  var consumableCheckoutModalClose = qs("#consumableCheckoutModalClose");
  var consumableCheckoutModalCancel = qs("#consumableCheckoutModalCancel");
  var consumableCheckoutModalSubmit = qs("#consumableCheckoutModalSubmit");
  var consumableCheckoutModalError = qs("#consumableCheckoutModalError");
  var consumableCheckoutUserSearch = qs("#consumableCheckoutUserSearch");
  var consumableCheckoutUserSelect = qs("#consumableCheckoutUserSelect");
  var consumableCheckoutQty = qs("#consumableCheckoutQty");
  var consumableCheckoutRemark = qs("#consumableCheckoutRemark");

  function searchUsers(keyword, callback) {
    var params = new URLSearchParams();
    params.set("page", "1");
    params.set("page_size", "20");
    params.set("status", "active");
    if (keyword) params.set("keyword", keyword);
    fetch("/api/assets/assignable/users?" + params.toString())
      .then(function (r) { return r.json(); })
      .then(function (data) {
        var items = [];
        if (data && data.code === 0 && Array.isArray(data.data)) {
          items = data.data;
        } else if (data && Array.isArray(data.data)) {
          items = data.data;
        }
        callback(items);
      })
      .catch(function () { callback([]); });
  }

  function populateUserSelect(selectEl, users) {
    if (!selectEl) return;
    selectEl.innerHTML = '<option value="">请选择领用人</option>';
    users.forEach(function (u) {
      var uid = u.id || u.ID || "";
      var name = u.real_name || u.name || "";
      var opt = document.createElement("option");
      opt.value = String(uid);
      opt.textContent = name + " (" + uid + ")";
      selectEl.appendChild(opt);
    });
  }

  function closeLifecycleAction() {
    if (lifecycleActionModal) {
      lifecycleActionModal.classList.add("hidden");
      lifecycleActionModal.classList.remove("flex");
    }
    state.lifecycleAction = null;
    state.lifecycleItemId = null;
  }

  function openLifecycleAction(action, itemId) {
    if (!lifecycleActionModal) return;
    state.lifecycleAction = action;
    state.lifecycleItemId = itemId;
    var settings = {
      "fixed-scrap": { title: "固定资产报废", subtitle: "提交后进入报废审批流程", remark: "报废原因 *" },
      "consumable-inbound": { title: "耗材采购入库", subtitle: "验收通过后才增加库存", remark: "采购备注" },
      "consumable-return": { title: "耗材退回", subtitle: "提交后由资产管理员验收分流", remark: "退回说明" },
      "consumable-scrap": { title: "库存耗材报废", subtitle: "审批通过后扣减库存", remark: "报废原因 *" },
    }[action];
    if (!settings) return;
    lifecycleActionTitle.textContent = settings.title;
    lifecycleActionSubtitle.textContent = settings.subtitle;
    actionRemarkLabel.textContent = settings.remark;
    actionRemark.value = "";
    actionQuantity.value = "1";
    actionUnitPrice.value = "0";
    actionDisposition.value = "restock";
    actionUserSearch.value = "";
    actionUserSelect.innerHTML = '<option value="">请选择退回人</option>';
    lifecycleActionError.classList.add("hidden");
    actionQuantityWrap.classList.toggle("hidden", action === "fixed-scrap");
    actionUnitPriceWrap.classList.toggle("hidden", action !== "consumable-inbound");
    actionUserWrap.classList.toggle("hidden", action !== "consumable-return" || !canManage);
    actionDispositionWrap.classList.toggle("hidden", action !== "consumable-return");
    if (action === "consumable-return") {
      var item = state.consumableItems.find(function (candidate) { return String(candidate.id || candidate.ID) === String(itemId); });
      var repairOption = actionDisposition.querySelector('option[value="repair"]');
      if (repairOption) repairOption.disabled = !(item && item.repairable);
      if (canManage) searchUsers("", function (users) { populateUserSelect(actionUserSelect, users); });
    }
    lifecycleActionModal.classList.remove("hidden");
    lifecycleActionModal.classList.add("flex");
  }

  function submitLifecycleAction() {
    var action = state.lifecycleAction;
    var itemId = state.lifecycleItemId;
    if (!action || !itemId) return;
    var quantity = parseInt(actionQuantity.value, 10);
    var remark = actionRemark.value.trim();
    var url = "";
    var payload = {};
    if (action !== "fixed-scrap" && (!quantity || quantity <= 0)) {
      lifecycleActionError.textContent = "请输入有效数量";
      lifecycleActionError.classList.remove("hidden");
      return;
    }
    if ((action === "fixed-scrap" || action === "consumable-scrap") && !remark) {
      lifecycleActionError.textContent = "请填写报废原因";
      lifecycleActionError.classList.remove("hidden");
      return;
    }
    if (action === "fixed-scrap") {
      url = "/api/admin-assets/" + encodeURIComponent(itemId) + "/scrap-workflow";
      payload = { reason: remark };
    } else if (action === "consumable-inbound") {
      url = "/api/admin-consumables/" + encodeURIComponent(itemId) + "/inbound-workflow";
      payload = { quantity: quantity, unit_price: parseFloat(actionUnitPrice.value) || 0, remark: remark };
    } else if (action === "consumable-return") {
      if (canManage && !actionUserSelect.value) {
        lifecycleActionError.textContent = "请选择退回人";
        lifecycleActionError.classList.remove("hidden");
        return;
      }
      url = "/api/admin-consumables/" + encodeURIComponent(itemId) + "/return-workflow";
      payload = { quantity: quantity, disposition: actionDisposition.value, remark: remark };
      if (canManage) payload.user_id = parseInt(actionUserSelect.value, 10);
    } else if (action === "consumable-scrap") {
      url = "/api/admin-consumables/scrap-workflow";
      payload = { item_id: parseInt(itemId, 10), quantity: quantity, reason: remark };
    }
    lifecycleActionSubmit.disabled = true;
    fetchJSON(url, { method: "POST", body: JSON.stringify(payload) })
      .then(function (response) {
        var data = response.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "提交失败");
        closeLifecycleAction();
        modalAlert("流程已提交").catch(function () {});
        window.location.href = "/workflow/pending";
      })
      .catch(function (error) {
        lifecycleActionError.textContent = error.message || "提交失败";
        lifecycleActionError.classList.remove("hidden");
      })
      .finally(function () { lifecycleActionSubmit.disabled = false; });
  }

  // --- Fixed checkout ---
  function openFixedCheckoutModal(id) {
    state.fixedCheckoutId = id;
    if (fixedCheckoutUserSearch) fixedCheckoutUserSearch.value = "";
    if (fixedCheckoutRemark) fixedCheckoutRemark.value = "";
    if (fixedCheckoutModalError) fixedCheckoutModalError.textContent = "";
    if (fixedCheckoutUserSelect) fixedCheckoutUserSelect.innerHTML = '<option value="">请选择领用人</option>';
    // Load initial user list
    searchUsers("", function (users) { populateUserSelect(fixedCheckoutUserSelect, users); });
    if (fixedCheckoutModal) {
      fixedCheckoutModal.classList.remove("hidden");
      fixedCheckoutModal.classList.add("flex");
    }
  }

  function closeFixedCheckoutModal() {
    if (fixedCheckoutModal) {
      fixedCheckoutModal.classList.add("hidden");
      fixedCheckoutModal.classList.remove("flex");
    }
    state.fixedCheckoutId = null;
  }

  function submitFixedCheckout() {
    if (!state.fixedCheckoutId) return;
    var userId = fixedCheckoutUserSelect ? fixedCheckoutUserSelect.value : "";
    if (!userId) {
      if (fixedCheckoutModalError) fixedCheckoutModalError.textContent = "请选择领用人";
      return;
    }
    if (fixedCheckoutModalError) fixedCheckoutModalError.textContent = "";

    fetchJSON("/api/admin-assets/" + state.fixedCheckoutId + "/checkout-workflow", {
      method: "POST",
      body: JSON.stringify({
        user_id: parseInt(userId, 10),
        remark: fixedCheckoutRemark ? fixedCheckoutRemark.value.trim() : "",
      }),
    })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "领用失败");
        closeFixedCheckoutModal();
        modalAlert("下发流程已提交").catch(function () {});
        window.location.href = "/workflow/pending";
      })
      .catch(function (err) {
        if (fixedCheckoutModalError) fixedCheckoutModalError.textContent = err.message || "领用失败";
      });
  }

  function returnFixedAsset(id) {
    if (!id) return;
    modalConfirm("确定要退回该行政固定资产吗？")
      .then(function () {
        return fetchJSON("/api/admin-assets/" + id + "/return-workflow", {
          method: "POST",
          body: JSON.stringify({ remark: "退回" }),
        });
      })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "退回失败");
        modalAlert("归还流程已提交").catch(function () {});
        window.location.href = "/workflow/pending";
      })
      .catch(function (err) {
        if (err && err.message) {
          modalAlert(err.message).catch(function () {});
        }
      });
  }

  // --- Consumable checkout ---
  function openConsumableCheckoutModal(id) {
    state.consumableCheckoutId = id;
    if (consumableCheckoutUserSearch) consumableCheckoutUserSearch.value = "";
    if (consumableCheckoutQty) consumableCheckoutQty.value = "1";
    if (consumableCheckoutRemark) consumableCheckoutRemark.value = "";
    if (consumableCheckoutModalError) consumableCheckoutModalError.textContent = "";
    if (consumableCheckoutUserSelect) consumableCheckoutUserSelect.innerHTML = '<option value="">请选择领用人</option>';
    searchUsers("", function (users) { populateUserSelect(consumableCheckoutUserSelect, users); });
    if (consumableCheckoutModal) {
      consumableCheckoutModal.classList.remove("hidden");
      consumableCheckoutModal.classList.add("flex");
    }
  }

  function closeConsumableCheckoutModal() {
    if (consumableCheckoutModal) {
      consumableCheckoutModal.classList.add("hidden");
      consumableCheckoutModal.classList.remove("flex");
    }
    state.consumableCheckoutId = null;
  }

  function submitConsumableCheckout() {
    if (!state.consumableCheckoutId) return;
    var userId = consumableCheckoutUserSelect ? consumableCheckoutUserSelect.value : "";
    if (!userId) {
      if (consumableCheckoutModalError) consumableCheckoutModalError.textContent = "请选择领用人";
      return;
    }
    var qty = consumableCheckoutQty ? parseInt(consumableCheckoutQty.value, 10) : 0;
    if (!qty || qty <= 0) {
      if (consumableCheckoutModalError) consumableCheckoutModalError.textContent = "请输入有效的领用数量";
      return;
    }
    if (consumableCheckoutModalError) consumableCheckoutModalError.textContent = "";

    fetchJSON("/api/admin-consumables/checkout-workflow", {
      method: "POST",
      body: JSON.stringify({
        user_id: parseInt(userId, 10),
        item_id: parseInt(state.consumableCheckoutId, 10),
        quantity: qty,
        remark: consumableCheckoutRemark ? consumableCheckoutRemark.value.trim() : "",
      }),
    })
      .then(function (res) {
        var data = res.data;
        if (!data || data.code !== 0) throw new Error((data && data.message) || "领用失败");
        closeConsumableCheckoutModal();
        modalAlert("领用流程已提交").catch(function () {});
        window.location.href = "/workflow/pending";
      })
      .catch(function (err) {
        if (consumableCheckoutModalError) consumableCheckoutModalError.textContent = err.message || "领用失败";
      });
  }

  // --- Checkout/return modal event bindings ---
  if (fixedCheckoutModalClose) fixedCheckoutModalClose.addEventListener("click", closeFixedCheckoutModal);
  if (fixedCheckoutModalCancel) fixedCheckoutModalCancel.addEventListener("click", closeFixedCheckoutModal);
  if (fixedCheckoutModalSubmit) fixedCheckoutModalSubmit.addEventListener("click", submitFixedCheckout);
  if (fixedCheckoutModal) fixedCheckoutModal.addEventListener("click", function (e) { if (e.target === fixedCheckoutModal) closeFixedCheckoutModal(); });
  if (fixedCheckoutUserSearch) fixedCheckoutUserSearch.addEventListener("input", debounce(function () {
    searchUsers(fixedCheckoutUserSearch.value.trim(), function (users) { populateUserSelect(fixedCheckoutUserSelect, users); });
  }, 300));

  if (consumableCheckoutModalClose) consumableCheckoutModalClose.addEventListener("click", closeConsumableCheckoutModal);
  if (consumableCheckoutModalCancel) consumableCheckoutModalCancel.addEventListener("click", closeConsumableCheckoutModal);
  if (consumableCheckoutModalSubmit) consumableCheckoutModalSubmit.addEventListener("click", submitConsumableCheckout);
  if (consumableCheckoutModal) consumableCheckoutModal.addEventListener("click", function (e) { if (e.target === consumableCheckoutModal) closeConsumableCheckoutModal(); });
  if (consumableCheckoutUserSearch) consumableCheckoutUserSearch.addEventListener("input", debounce(function () {
    searchUsers(consumableCheckoutUserSearch.value.trim(), function (users) { populateUserSelect(consumableCheckoutUserSelect, users); });
  }, 300));

  if (lifecycleActionClose) lifecycleActionClose.addEventListener("click", closeLifecycleAction);
  if (lifecycleActionCancel) lifecycleActionCancel.addEventListener("click", closeLifecycleAction);
  if (lifecycleActionSubmit) lifecycleActionSubmit.addEventListener("click", submitLifecycleAction);
  if (lifecycleActionModal) lifecycleActionModal.addEventListener("click", function (event) { if (event.target === lifecycleActionModal) closeLifecycleAction(); });
  if (actionUserSearch) actionUserSearch.addEventListener("input", debounce(function () {
    searchUsers(actionUserSearch.value.trim(), function (users) { populateUserSelect(actionUserSelect, users); });
  }, 300));

  // ===================== Init =====================
  loadAdminFixedAssets(1);
}
