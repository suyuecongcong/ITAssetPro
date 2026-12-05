// 无形资产管理页

function initIntangibleAssetsPage() {
  "use strict";

  const categoryLabels = {
    software_license: "软件授权",
    patent: "专利",
    trademark: "商标",
    domain: "域名",
    copyright: "版权",
    account: "账号资产",
    membership: "会员资产",
  };

  const statusLabels = {
    idle: "闲置",
    in_use: "在用",
    expired: "已过期",
    disposed: "已注销",
  };

  const statusClassMap = {
    idle: "bg-gray-100 text-gray-800",
    in_use: "bg-green-100 text-green-800",
    expired: "bg-red-100 text-red-800",
    disposed: "bg-yellow-100 text-yellow-800",
  };

  let currentPage = 1;
  let totalPages = 1;
  let totalRecords = 0;
  const pageSize = 20;
  let filters = {
    keyword: "",
    category: "",
    status: "",
  };

  // DOM refs
  const container = document.getElementById("intangibleAssetsPage");
  if (!container) return;
  const bodyData = document.body.dataset || {};
  const currentUserId = String(bodyData.userId || "");
  const roles = String(bodyData.roles || bodyData.role || "").split(",").map(function (role) { return role.trim(); });
  const canManage = roles.indexOf("admin") >= 0 || roles.indexOf("asset_admin") >= 0;

  const tableBody = document.getElementById("intangibleAssetTableBody");
  const rowTemplate = document.getElementById("intangibleAssetRowTemplate");
  const filterKeyword = document.getElementById("filterKeyword");
  const filterCategory = document.getElementById("filterCategory");
  const filterStatus = document.getElementById("filterStatus");
  const prevBtn = document.getElementById("prevPage");
  const nextBtn = document.getElementById("nextPage");
  const gotoPageInput = document.getElementById("gotoPageInput");
  const gotoPageBtn = document.getElementById("gotoPageBtn");
  const totalRecordsSpan = document.getElementById("totalRecords");
  const totalPagesSpan = document.getElementById("totalPages");
  const totalPagesDisplay = document.getElementById("totalPagesDisplay");
  const currentPageSpan = document.getElementById("currentPage");
  const createBtn = document.getElementById("btnCreateIntangibleAsset");

  // Modal refs
  const modal = document.getElementById("intangibleAssetModal");
  const modalTitle = document.getElementById("modalTitle");
  const modalClose = document.getElementById("modalClose");
  const modalCancel = document.getElementById("modalCancel");
  const modalSubmit = document.getElementById("modalSubmit");
  const modalError = document.getElementById("modalError");
  const editAssetIdInput = document.getElementById("editAssetId");

  const lifecycleModal = document.getElementById("intangibleLifecycleModal");
  const lifecycleTitle = document.getElementById("intangibleLifecycleTitle");
  const lifecycleSubtitle = document.getElementById("intangibleLifecycleSubtitle");
  const lifecycleClose = document.getElementById("intangibleLifecycleClose");
  const lifecycleCancel = document.getElementById("intangibleLifecycleCancel");
  const lifecycleSubmit = document.getElementById("intangibleLifecycleSubmit");
  const lifecycleError = document.getElementById("intangibleLifecycleError");
  const targetTypeWrap = document.getElementById("intangibleTargetTypeWrap");
  const targetType = document.getElementById("intangibleTargetType");
  const targetUserWrap = document.getElementById("intangibleTargetUserWrap");
  const targetUserSearch = document.getElementById("intangibleTargetUserSearch");
  const targetUser = document.getElementById("intangibleTargetUser");
  const targetDepartmentWrap = document.getElementById("intangibleTargetDepartmentWrap");
  const targetDepartment = document.getElementById("intangibleTargetDepartment");
  const targetLocationWrap = document.getElementById("intangibleTargetLocationWrap");
  const targetLocation = document.getElementById("intangibleTargetLocation");
  const allocationWrap = document.getElementById("intangibleAllocationWrap");
  const allocationSelect = document.getElementById("intangibleAllocation");
  const lifecycleQuantityLabel = document.getElementById("intangibleLifecycleQuantityLabel");
  const lifecycleQuantity = document.getElementById("intangibleLifecycleQuantity");
  const lifecycleQuantityHint = document.getElementById("intangibleLifecycleQuantityHint");
  const lifecycleRemarkLabel = document.getElementById("intangibleLifecycleRemarkLabel");
  const lifecycleRemark = document.getElementById("intangibleLifecycleRemark");
  let lifecycleAction = "";
  let lifecycleAsset = null;

  // Expiring banner refs
  const expiringBanner = document.getElementById("expiringSoonBanner");
  const expiringSoonCount = document.getElementById("expiringSoonCount");
  const expiringSoonList = document.getElementById("expiringSoonList");
  const expiringBannerClose = document.getElementById("expiringBannerClose");

  // ---- Utility ----

  function escapeHTML(value) {
    if (value == null) return "";
    return String(value)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#39;");
  }

  function formatDate(value) {
    if (!value) return "-";
    var d = value instanceof Date ? value : new Date(value);
    if (isNaN(d.getTime())) return "-";
    var y = d.getFullYear();
    var m = String(d.getMonth() + 1).padStart(2, "0");
    var day = String(d.getDate()).padStart(2, "0");
    return y + "-" + m + "-" + day;
  }

  function getCategoryLabel(key) {
    return categoryLabels[key] || key || "-";
  }

  function getStatusLabel(key) {
    return statusLabels[key] || key || "-";
  }

  function getStatusClass(key) {
    return statusClassMap[key] || "bg-gray-100 text-gray-800";
  }

  function showModalError(message) {
    if (!modalError) return;
    if (!message) {
      modalError.textContent = "";
      modalError.classList.add("hidden");
      return;
    }
    modalError.textContent = message;
    modalError.classList.remove("hidden");
  }

  function toggleModal(show) {
    if (!modal) return;
    if (show) {
      modal.classList.remove("hidden");
      modal.classList.add("flex");
    } else {
      modal.classList.add("hidden");
      modal.classList.remove("flex");
      editAssetIdInput.value = "";
      clearForm();
      showModalError("");
    }
  }

  function clearForm() {
    var ids = [
      "formAssetNo", "formCategory", "formName", "formVersion",
      "formDescription", "formLicenseKey", "formRegistrationNo",
      "formRegistrar", "formRegisteredDate", "formExpiryDate",
      "formLicensedQuantity", "formScope", "formPurchaseDate",
      "formPurchasePrice", "formSupplierId", "formRemark",
      "formAccountUsername", "formAccountPassword", "formAccountBalance",
      "formBoundPhone", "formBoundEmail", "formMembershipUsername",
      "formMembershipPassword", "formMembershipLevel", "formMembershipStartDate",
      "formRemainingCredits",
    ];
    ids.forEach(function (id) {
      var el = document.getElementById(id);
      if (!el) return;
      if (el.tagName === "SELECT") {
        el.selectedIndex = 0;
      } else {
        el.value = "";
      }
    });
  }

  function updateIntangibleCategoryFields(category) {
    var formFields = document.getElementById("intangibleFormFields");
    if (!formFields) return;
    formFields.querySelectorAll("[data-show-for]").forEach(function (el) {
      var allowed = el.getAttribute("data-show-for").split(",");
      if (category && allowed.indexOf(category) !== -1) {
        el.classList.remove("hidden");
      } else {
        el.classList.add("hidden");
        var input = el.querySelector("input, select, textarea");
        if (input) input.value = "";
      }
    });
  }

  // ---- Data loading ----

  function loadIntangibleAssets() {
    var params = new URLSearchParams({
      page: currentPage,
      page_size: pageSize,
      keyword: filters.keyword,
      category: filters.category,
      status: filters.status,
    });

    fetch("/api/intangible-assets?" + params)
      .then(function (r) { return r.json(); })
      .then(function (resp) {
        var data = resp.data || resp;
        var items = data.data || data.items || [];
        totalRecords = typeof data.total === "number" ? data.total : items.length;
        if (typeof data.page === "number") currentPage = data.page;
        totalPages = Math.ceil(totalRecords / pageSize) || 1;
        renderTable(items);
        updatePagination();
      })
      .catch(function (err) {
        console.error("Failed to load intangible assets:", err);
        renderTable([]);
        updatePagination();
      });
  }

  function loadExpiringSoon() {
    fetch("/api/intangible-assets/expiring?days=90")
      .then(function (r) { return r.json(); })
      .then(function (resp) {
        var data = resp.data || resp;
        var items = Array.isArray(data) ? data : (data.data || data.items || []);
        renderExpiringBanner(items);
      })
      .catch(function () {
        // Silently ignore
      });
  }

  // ---- Rendering ----

  function renderTable(items) {
    if (!tableBody || !rowTemplate || !rowTemplate.content) return;
    var frag = document.createDocumentFragment();

    items.forEach(function (item) {
      var id = item.id_str || String(item.id || "");
      var clone = rowTemplate.content.firstElementChild.cloneNode(true);
      clone.dataset.assetId = id;
      clone.dataset.assetLabel = item.asset_no || id;

      var setText = function (selector, value) {
        var el = clone.querySelector(selector);
        if (el) el.textContent = value;
      };

      setText('[data-field="asset_no"]', item.asset_no || "-");
      setText('[data-field="name"]', item.name || "-");
      setText('[data-field="category"]', getCategoryLabel(item.category));
      setText('[data-field="version"]', item.version || "-");

      // Mask license key for security
      var lk = item.license_key || "-";
      if (lk.length > 8) {
        lk = lk.substring(0, 4) + "****" + lk.substring(lk.length - 4);
      }
      setText('[data-field="license_key"]', lk);

      setText('[data-field="registration_no"]', item.registration_no || "-");
      setText('[data-field="expiry_date"]', formatDate(item.expiry_date));
      setText('[data-field="quantity"]', String(item.assigned_quantity || 0) + " / " + String(item.licensed_quantity || 0));

      // Status badge
      var statusEl = clone.querySelector('[data-field="status"]');
      if (statusEl) {
        var cls = getStatusClass(item.status);
        var label = getStatusLabel(item.status);
        statusEl.innerHTML = '<span class="px-2 py-1 text-xs rounded-full ' + cls + '">' + escapeHTML(label) + "</span>";
      }

      var responsible = item.assignment_summary || "-";
      setText('[data-field="responsible"]', responsible);

      // Bind action buttons
      var editBtn = clone.querySelector('[data-action="edit"]');
      var assignBtn = clone.querySelector('[data-action="assign"]');
      var returnBtn = clone.querySelector('[data-action="return"]');
      var scrapBtn = clone.querySelector('[data-action="scrap"]');
      if (editBtn) {
		editBtn.classList.toggle("hidden", !canManage);
        editBtn.addEventListener("click", function () {
          showEditModal(id, item);
        });
      }
      if (assignBtn) {
		assignBtn.classList.toggle("hidden", !canManage || Number(item.available_quantity || 0) <= 0 || item.status === "disposed" || item.status === "expired");
        assignBtn.addEventListener("click", function () {
          openIntangibleLifecycle("assign", item);
        });
      }
      if (returnBtn) {
		returnBtn.classList.toggle("hidden", Number(item.assigned_quantity || 0) <= 0);
        returnBtn.addEventListener("click", function () {
          openIntangibleLifecycle("return", item);
        });
      }
      if (scrapBtn) {
		scrapBtn.classList.toggle("hidden", !canManage || Number(item.available_quantity || 0) <= 0 || item.status === "disposed");
        scrapBtn.addEventListener("click", function () {
          openIntangibleLifecycle("scrap", item);
        });
      }

      frag.appendChild(clone);
    });

    tableBody.innerHTML = "";
    tableBody.appendChild(frag);
  }

  function renderExpiringBanner(items) {
    if (!expiringBanner) return;
    if (!items || !items.length) {
      expiringBanner.classList.add("hidden");
      return;
    }
    expiringBanner.classList.remove("hidden");
    if (expiringSoonCount) expiringSoonCount.textContent = items.length;
    if (expiringSoonList) {
      expiringSoonList.innerHTML = items
        .slice(0, 5)
        .map(function (item) {
          var name = escapeHTML(item.name || "未命名");
          var date = formatDate(item.expiry_date);
          var cat = getCategoryLabel(item.category);
          return '<div class="text-xs text-amber-700 flex items-center gap-2">' +
            '<span class="font-medium">' + name + "</span>" +
            '<span class="text-amber-500">(' + escapeHTML(cat) + ")</span>" +
            '<span>到期：' + date + "</span>" +
            "</div>";
        })
        .join("");
      if (items.length > 5) {
        expiringSoonList.innerHTML += '<div class="text-xs text-amber-600 mt-1">还有 ' + (items.length - 5) + " 项...</div>";
      }
    }
  }

  function updatePagination() {
    if (totalRecordsSpan) totalRecordsSpan.textContent = totalRecords;
    if (totalPagesSpan) totalPagesSpan.textContent = totalPages;
    if (totalPagesDisplay) totalPagesDisplay.textContent = totalPages;
    if (currentPageSpan) currentPageSpan.textContent = currentPage;
    if (prevBtn) prevBtn.disabled = currentPage <= 1;
    if (nextBtn) nextBtn.disabled = currentPage >= totalPages;
  }

  // ---- Modal: Create / Edit ----

  function showCreateModal() {
    editAssetIdInput.value = "";
    clearForm();
    updateIntangibleCategoryFields("");
    if (modalTitle) modalTitle.textContent = "新增无形资产";
    if (modalSubmit) modalSubmit.textContent = "保存";
    var licensedQuantity = document.getElementById("formLicensedQuantity");
    if (licensedQuantity) licensedQuantity.disabled = false;
    showModalError("");
    toggleModal(true);
  }

  function showEditModal(id, item) {
    if (!id) return;
    // If item data is incomplete, fetch from API
    fetch("/api/intangible-assets/" + id)
      .then(function (r) { return r.json(); })
      .then(function (resp) {
        var data = resp.data || resp;
        var asset = data.data || data;
        populateForm(asset);
        editAssetIdInput.value = id;
        if (modalTitle) modalTitle.textContent = "编辑无形资产";
        if (modalSubmit) modalSubmit.textContent = "保存修改";
        var licensedQuantity = document.getElementById("formLicensedQuantity");
        if (licensedQuantity) licensedQuantity.disabled = true;
        showModalError("");
        toggleModal(true);
      })
      .catch(function (err) {
        if (typeof window.modalAlert === "function") {
          window.modalAlert("加载资产详情失败：" + (err.message || "未知错误")).catch(function () {});
        }
      });
  }

  function populateForm(item) {
    var fieldMap = {
      formAssetNo: "asset_no",
      formName: "name",
      formVersion: "version",
      formDescription: "description",
      formLicenseKey: "license_key",
      formRegistrationNo: "registration_no",
      formRegistrar: "registrar",
      formRegisteredDate: "registered_date",
      formExpiryDate: "expiry_date",
      formLicensedQuantity: "licensed_quantity",
      formScope: "scope",
      formPurchaseDate: "purchase_date",
      formPurchasePrice: "purchase_price",
      formSupplierId: "supplier_id",
      formRemark: "remark",
    };

    Object.keys(fieldMap).forEach(function (formId) {
      var el = document.getElementById(formId);
      if (!el) return;
      var val = item[fieldMap[formId]];
      el.value = val != null ? String(val) : "";
    });

    // Select fields
    if (document.getElementById("formCategory")) {
      document.getElementById("formCategory").value = item.category || "";
    }

    // Category-specific fields
    if (item.category === "account") {
      var el = document.getElementById("formAccountUsername");
      if (el) el.value = item.account_username || "";
      el = document.getElementById("formAccountBalance");
      if (el) el.value = item.account_balance || "";
      el = document.getElementById("formBoundPhone");
      if (el) el.value = item.bound_phone || "";
      el = document.getElementById("formBoundEmail");
      if (el) el.value = item.bound_email || "";
      // Don't fill password - it's masked
    } else if (item.category === "membership") {
      var el = document.getElementById("formMembershipUsername");
      if (el) el.value = item.account_username || "";
      el = document.getElementById("formMembershipLevel");
      if (el) el.value = item.membership_level || "";
      el = document.getElementById("formMembershipStartDate");
      if (el && item.membership_start_date) el.value = item.membership_start_date.substring(0, 10);
      el = document.getElementById("formRemainingCredits");
      if (el) el.value = item.remaining_credits || "";
    }
    updateIntangibleCategoryFields(item.category);
  }

  function buildPayload() {
    var payload = {};
    var fields = {
      asset_no: "formAssetNo",
      category: "formCategory",
      name: "formName",
      version: "formVersion",
      description: "formDescription",
      license_key: "formLicenseKey",
      registration_no: "formRegistrationNo",
      registrar: "formRegistrar",
      registered_date: "formRegisteredDate",
      expiry_date: "formExpiryDate",
      scope: "formScope",
      purchase_date: "formPurchaseDate",
      supplier_id: "formSupplierId",
      remark: "formRemark",
    };

    Object.keys(fields).forEach(function (key) {
      var el = document.getElementById(fields[key]);
      if (!el) return;
      var val = (el.value || "").trim();
      if (val) payload[key] = val;
    });

    // Numeric fields
    var licensedQtyEl = document.getElementById("formLicensedQuantity");
    if (licensedQtyEl && licensedQtyEl.value.trim()) {
      var qty = Number(licensedQtyEl.value);
      if (!isFinite(qty) || qty < 0) throw new Error("授权数量必须是非负数字");
      payload.licensed_quantity = Math.floor(qty);
    }

    var priceEl = document.getElementById("formPurchasePrice");
    if (priceEl && priceEl.value.trim()) {
      var price = Number(priceEl.value);
      if (!isFinite(price) || price < 0) throw new Error("采购价格必须是非负数字");
      payload.purchase_price = price;
    }

    if (!payload.name) throw new Error("名称不能为空");
    if (!payload.category) throw new Error("请选择类别");

    // Category-specific fields
    if (payload.category === "account") {
      var usernameEl = document.getElementById("formAccountUsername");
      if (usernameEl && usernameEl.value.trim()) payload.account_username = usernameEl.value.trim();
      var passwordEl = document.getElementById("formAccountPassword");
      if (passwordEl && passwordEl.value.trim()) payload.account_password = passwordEl.value.trim();
      var balanceEl = document.getElementById("formAccountBalance");
      if (balanceEl && balanceEl.value.trim()) {
        var bal = parseFloat(balanceEl.value);
        if (isNaN(bal) || bal < 0) throw new Error("余额必须是非负数字");
        payload.account_balance = bal;
      }
      var phoneEl = document.getElementById("formBoundPhone");
      if (phoneEl && phoneEl.value.trim()) payload.bound_phone = phoneEl.value.trim();
      var emailEl = document.getElementById("formBoundEmail");
      if (emailEl && emailEl.value.trim()) payload.bound_email = emailEl.value.trim();
    } else if (payload.category === "membership") {
      var mUsernameEl = document.getElementById("formMembershipUsername");
      if (mUsernameEl && mUsernameEl.value.trim()) payload.account_username = mUsernameEl.value.trim();
      var mPasswordEl = document.getElementById("formMembershipPassword");
      if (mPasswordEl && mPasswordEl.value.trim()) payload.account_password = mPasswordEl.value.trim();
      var levelEl = document.getElementById("formMembershipLevel");
      if (levelEl && levelEl.value.trim()) payload.membership_level = levelEl.value.trim();
      var startDateEl = document.getElementById("formMembershipStartDate");
      if (startDateEl && startDateEl.value) payload.membership_start_date = startDateEl.value;
      var creditsEl = document.getElementById("formRemainingCredits");
      if (creditsEl && creditsEl.value.trim()) {
        var credits = parseInt(creditsEl.value, 10);
        if (isNaN(credits) || credits < 0) throw new Error("剩余次数必须是非负整数");
        payload.remaining_credits = credits;
      }
    }

    return payload;
  }

  function saveIntangibleAsset() {
    var payload;
    try {
      payload = buildPayload();
    } catch (err) {
      showModalError(err.message || "参数校验失败");
      return;
    }

    var editId = editAssetIdInput.value.trim();
    var isEdit = Boolean(editId);
    var url = isEdit ? "/api/intangible-assets/" + editId : "/api/intangible-assets/inbound-workflow";
    var method = isEdit ? "PUT" : "POST";

    if (modalSubmit) {
      modalSubmit.disabled = true;
      modalSubmit.textContent = "保存中...";
    }
    showModalError("");

    fetch(url, {
      method: method,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload),
    })
      .then(function (r) { return r.json(); })
      .then(function (resp) {
        var data = resp.data || resp;
        if (data.code !== undefined && data.code !== 0) {
          throw new Error(data.message || "保存失败");
        }
        if (resp.code !== undefined && resp.code !== 0) {
          throw new Error(resp.message || "保存失败");
        }
        toggleModal(false);
        if (typeof window.modalAlert === "function") {
          window.modalAlert(isEdit ? "资产已更新" : "入库流程已提交").catch(function () {});
        }
        if (!isEdit) {
          window.location.href = "/workflow/pending";
          return;
        }
        loadIntangibleAssets();
        loadExpiringSoon();
      })
      .catch(function (err) {
        showModalError(err.message || "保存失败");
      })
      .finally(function () {
        if (modalSubmit) {
          modalSubmit.disabled = false;
          modalSubmit.textContent = isEdit ? "保存修改" : "保存";
        }
      });
  }

  function postLifecycleWorkflow(url, payload, successMessage) {
    fetch(url, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(payload || {}),
    })
      .then(function (r) { return r.json(); })
      .then(function (resp) {
        var data = resp.data || resp;
        if (data.code !== undefined && data.code !== 0) throw new Error(data.message || "提交失败");
        if (resp.code !== undefined && resp.code !== 0) throw new Error(resp.message || "提交失败");
        if (typeof window.modalAlert === "function") {
          window.modalAlert(successMessage).catch(function () {});
        }
        window.location.href = "/workflow/pending";
      })
      .catch(function (err) {
        if (typeof window.modalAlert === "function") {
          window.modalAlert(err.message || "提交失败").catch(function () {});
        }
      });
  }

  function responseRows(payload) {
    var value = payload && payload.data !== undefined ? payload.data : payload;
    if (value && value.data !== undefined) value = value.data;
    return Array.isArray(value) ? value : [];
  }

  function fillTargetSelect(select, rows, placeholder, nameGetter) {
    select.innerHTML = '<option value="">' + placeholder + '</option>';
    rows.forEach(function (row) {
      var id = row.id_str || row.id || row.ID || row.name || row.value || "";
      if (!id) return;
      var option = document.createElement("option");
      option.value = String(id);
      option.textContent = nameGetter(row);
      select.appendChild(option);
    });
  }

  function loadAssignableUsers(keyword) {
    var params = new URLSearchParams({ page: "1", page_size: "50", status: "active" });
    if (keyword) params.set("keyword", keyword);
    return fetch("/api/assets/assignable/users?" + params).then(function (response) { return response.json(); }).then(function (payload) {
      fillTargetSelect(targetUser, responseRows(payload), "请选择人员", function (row) {
        return (row.real_name || row.name || row.username || "未命名") + (row.department_name ? " · " + row.department_name : "");
      });
    });
  }

  function loadAssignableDepartmentsAndLocations() {
    return Promise.all([
      fetch("/api/assets/assignable/departments").then(function (response) { return response.json(); }),
      fetch("/api/storage-locations").then(function (response) { return response.json(); }),
    ]).then(function (payloads) {
      fillTargetSelect(targetDepartment, responseRows(payloads[0]), "请选择部门", function (row) { return row.name || row.department_name || "未命名部门"; });
      fillTargetSelect(targetLocation, responseRows(payloads[1]), "请选择存放位置", function (row) { return row.full_name || row.path || row.name || row.value || "未命名位置"; });
    });
  }

  function syncTargetFields() {
    var kind = targetType.value;
    targetUserWrap.classList.toggle("hidden", lifecycleAction !== "assign" || kind !== "user");
    targetDepartmentWrap.classList.toggle("hidden", lifecycleAction !== "assign" || kind !== "department");
    targetLocationWrap.classList.toggle("hidden", lifecycleAction !== "assign" || kind !== "storage_location");
  }

  function closeIntangibleLifecycle() {
    lifecycleModal.classList.add("hidden");
    lifecycleModal.classList.remove("flex");
    lifecycleAction = "";
    lifecycleAsset = null;
  }

  function showLifecycleError(message) {
    lifecycleError.textContent = message || "提交失败";
    lifecycleError.classList.remove("hidden");
  }

  function openIntangibleLifecycle(action, asset) {
    lifecycleAction = action;
    lifecycleAsset = asset;
    lifecycleError.classList.add("hidden");
    lifecycleRemark.value = "";
    lifecycleQuantity.value = "1";
    targetTypeWrap.classList.toggle("hidden", action !== "assign");
    allocationWrap.classList.toggle("hidden", action !== "return");
    if (action === "assign") {
      lifecycleTitle.textContent = "无形资产授权";
      lifecycleSubtitle.textContent = "必须明确授权到人员、部门或存放位置";
      lifecycleQuantityLabel.textContent = "授权数量 *";
      lifecycleRemarkLabel.textContent = "授权说明";
      lifecycleQuantity.max = String(asset.available_quantity || 0);
      lifecycleQuantityHint.textContent = "当前可授权 " + String(asset.available_quantity || 0);
      targetType.value = "user";
      syncTargetFields();
      Promise.all([loadAssignableUsers(""), loadAssignableDepartmentsAndLocations()]).catch(function (error) { showLifecycleError(error.message); });
    } else if (action === "return") {
      lifecycleTitle.textContent = "无形资产回收";
      lifecycleSubtitle.textContent = "请选择要回收的具体授权去向";
      lifecycleQuantityLabel.textContent = "回收数量 *";
      lifecycleRemarkLabel.textContent = "回收说明";
      targetUserWrap.classList.add("hidden");
      targetDepartmentWrap.classList.add("hidden");
      targetLocationWrap.classList.add("hidden");
      fetch("/api/intangible-assets/" + encodeURIComponent(asset.id_str || asset.id) + "/allocations").then(function (response) { return response.json(); }).then(function (payload) {
        var rows = responseRows(payload).filter(function (row) {
          return canManage || String(row.target_user_id || "") === currentUserId;
        });
        allocationSelect.innerHTML = '<option value="">请选择授权去向</option>';
        rows.forEach(function (row) {
          var option = document.createElement("option");
          option.value = String(row.item_id || row.ItemID || "");
          option.dataset.remaining = String(row.remaining_quantity || row.RemainingQuantity || 0);
          option.textContent = (row.target_name || "未知去向") + " · 剩余 " + option.dataset.remaining;
          allocationSelect.appendChild(option);
        });
        if (!rows.length) showLifecycleError("当前账号没有可回收的授权");
      }).catch(function (error) { showLifecycleError(error.message); });
    } else {
      lifecycleTitle.textContent = "无形资产注销";
      lifecycleSubtitle.textContent = "只能注销尚未分配的授权数量";
      lifecycleQuantityLabel.textContent = "注销数量 *";
      lifecycleRemarkLabel.textContent = "注销原因 *";
      lifecycleQuantity.max = String(asset.available_quantity || 0);
      lifecycleQuantityHint.textContent = "当前未占用、可注销 " + String(asset.available_quantity || 0);
      targetUserWrap.classList.add("hidden");
      targetDepartmentWrap.classList.add("hidden");
      targetLocationWrap.classList.add("hidden");
    }
    lifecycleModal.classList.remove("hidden");
    lifecycleModal.classList.add("flex");
  }

  function submitIntangibleLifecycle() {
    if (!lifecycleAsset || !lifecycleAction) return;
    var quantity = parseInt(lifecycleQuantity.value, 10);
    if (!quantity || quantity <= 0) {
      showLifecycleError("请输入有效数量");
      return;
    }
    var assetId = lifecycleAsset.id_str || lifecycleAsset.id;
    var payload = { remark: lifecycleRemark.value.trim() };
    var url = "";
    var successMessage = "流程已提交";
    if (lifecycleAction === "assign") {
      payload.assigned_quantity = quantity;
      if (targetType.value === "user") payload.target_user_id = targetUser.value;
      if (targetType.value === "department") payload.target_department_id = targetDepartment.value;
      if (targetType.value === "storage_location") payload.target_storage_location = targetLocation.value;
      if (!payload.target_user_id && !payload.target_department_id && !payload.target_storage_location) {
        showLifecycleError("请选择授权去向");
        return;
      }
      url = "/api/intangible-assets/" + encodeURIComponent(assetId) + "/assign-workflow";
      successMessage = "授权流程已提交";
    } else if (lifecycleAction === "return") {
      if (!allocationSelect.value) {
        showLifecycleError("请选择具体授权去向");
        return;
      }
      payload.allocation_item_id = allocationSelect.value;
      payload.returned_quantity = quantity;
      url = "/api/intangible-assets/" + encodeURIComponent(assetId) + "/return-workflow";
      successMessage = "回收流程已提交";
    } else {
      if (!payload.remark) {
        showLifecycleError("请填写注销原因");
        return;
      }
      payload.scrap_quantity = quantity;
      payload.reason = payload.remark;
      url = "/api/intangible-assets/" + encodeURIComponent(assetId) + "/scrap-workflow";
      successMessage = "注销流程已提交";
    }
    lifecycleSubmit.disabled = true;
    fetch(url, { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(payload) })
      .then(function (response) { return response.json(); })
      .then(function (response) {
        if (response.code !== 0) throw new Error(response.message || "提交失败");
        closeIntangibleLifecycle();
        if (typeof window.modalAlert === "function") window.modalAlert(successMessage).catch(function () {});
        window.location.href = "/workflow/pending";
      })
      .catch(function (error) { showLifecycleError(error.message); })
      .finally(function () { lifecycleSubmit.disabled = false; });
  }

  // ---- Delete ----

  function deleteIntangibleAsset(id, label) {
    if (!id) return;
    var confirmMsg = "确定删除无形资产 " + (label || id) + " 吗？此操作不可恢复。";
    if (typeof window.modalConfirm === "function") {
      window
        .modalConfirm(confirmMsg, { danger: true, confirmText: "删除" })
        .then(function (ok) {
          if (!ok) return;
          performDelete(id, label);
        })
        .catch(function () {});
    } else {
      if (confirm(confirmMsg)) {
        performDelete(id, label);
      }
    }
  }

  function performDelete(id, label) {
    fetch("/api/intangible-assets/" + id, { method: "DELETE" })
      .then(function (r) { return r.json(); })
      .then(function (resp) {
        var data = resp.data || resp;
        if (data.code !== undefined && data.code !== 0) {
          throw new Error(data.message || "删除失败");
        }
        if (resp.code !== undefined && resp.code !== 0) {
          throw new Error(resp.message || "删除失败");
        }
        if (typeof window.modalAlert === "function") {
          window.modalAlert("删除成功").catch(function () {});
        }
        loadIntangibleAssets();
        loadExpiringSoon();
      })
      .catch(function (err) {
        if (typeof window.modalAlert === "function") {
          window.modalAlert(err.message || "删除失败").catch(function () {});
        }
      });
  }

  // ---- Event binding ----

  // Filters
  var debounceTimer;
  if (filterKeyword) {
    filterKeyword.addEventListener("input", function (e) {
      clearTimeout(debounceTimer);
      debounceTimer = setTimeout(function () {
        filters.keyword = e.target.value.trim();
        currentPage = 1;
        loadIntangibleAssets();
      }, 300);
    });
  }
  if (filterCategory) {
    filterCategory.addEventListener("change", function (e) {
      filters.category = e.target.value;
      currentPage = 1;
      loadIntangibleAssets();
    });
  }
  if (filterStatus) {
    filterStatus.addEventListener("change", function (e) {
      filters.status = e.target.value;
      currentPage = 1;
      loadIntangibleAssets();
    });
  }

  // Pagination
  if (prevBtn) {
    prevBtn.addEventListener("click", function () {
      if (currentPage > 1) {
        currentPage--;
        loadIntangibleAssets();
      }
    });
  }
  if (nextBtn) {
    nextBtn.addEventListener("click", function () {
      if (currentPage < totalPages) {
        currentPage++;
        loadIntangibleAssets();
      }
    });
  }
  if (gotoPageBtn) {
    gotoPageBtn.addEventListener("click", function () {
      var val = parseInt(gotoPageInput.value, 10);
      if (isNaN(val) || val < 1) {
        gotoPageInput.classList.add("border-red-400");
        return;
      }
      gotoPageInput.classList.remove("border-red-400");
      currentPage = Math.min(val, totalPages);
      loadIntangibleAssets();
    });
  }
  if (gotoPageInput) {
    gotoPageInput.addEventListener("keydown", function (e) {
      if (e.key === "Enter") {
        e.preventDefault();
        if (gotoPageBtn) gotoPageBtn.click();
      }
    });
  }

  // Create button
  if (createBtn) {
	createBtn.classList.toggle("hidden", !canManage);
    createBtn.addEventListener("click", function () {
      showCreateModal();
    });
  }

  // Category change: toggle category-specific fields
  var formCategoryInput = document.getElementById("formCategory");
  if (formCategoryInput) {
    formCategoryInput.addEventListener("change", function () {
      updateIntangibleCategoryFields(this.value);
    });
  }

  // Modal buttons
  if (modalClose) {
    modalClose.addEventListener("click", function () {
      toggleModal(false);
    });
  }
  if (modalCancel) {
    modalCancel.addEventListener("click", function () {
      toggleModal(false);
    });
  }
  if (modal) {
    modal.addEventListener("click", function (e) {
      if (e.target === modal) toggleModal(false);
    });
  }
  if (modalSubmit) {
    modalSubmit.addEventListener("click", function () {
      saveIntangibleAsset();
    });
  }

  if (targetType) targetType.addEventListener("change", syncTargetFields);
  var targetSearchTimer;
  if (targetUserSearch) targetUserSearch.addEventListener("input", function () {
    clearTimeout(targetSearchTimer);
    targetSearchTimer = setTimeout(function () { loadAssignableUsers(targetUserSearch.value.trim()).catch(function (error) { showLifecycleError(error.message); }); }, 250);
  });
  if (allocationSelect) allocationSelect.addEventListener("change", function () {
    var option = allocationSelect.options[allocationSelect.selectedIndex];
    var remaining = option ? parseInt(option.dataset.remaining || "0", 10) : 0;
    lifecycleQuantity.max = String(remaining || 1);
    lifecycleQuantity.value = remaining > 0 ? "1" : "";
    lifecycleQuantityHint.textContent = remaining > 0 ? "该去向剩余可回收 " + remaining : "";
  });
  if (lifecycleClose) lifecycleClose.addEventListener("click", closeIntangibleLifecycle);
  if (lifecycleCancel) lifecycleCancel.addEventListener("click", closeIntangibleLifecycle);
  if (lifecycleSubmit) lifecycleSubmit.addEventListener("click", submitIntangibleLifecycle);
  if (lifecycleModal) lifecycleModal.addEventListener("click", function (event) { if (event.target === lifecycleModal) closeIntangibleLifecycle(); });

  // Expiring banner close
  if (expiringBannerClose) {
    expiringBannerClose.addEventListener("click", function () {
      if (expiringBanner) expiringBanner.classList.add("hidden");
    });
  }

  // ---- Init ----
  loadIntangibleAssets();
  loadExpiringSoon();
}
