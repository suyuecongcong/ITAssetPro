// 质保到期页


function initWorkflowWarrantyExpiringPage() {
  const form = qs("#warrantyWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const submitBtn = qs("#warrantySubmit");
  const rejectBtn = qs("#warrantyReject");
  const errorBox = qs("#warrantyError");
  const commentInput = qs("#warrantyComment");
  const endDateView = qs("#warrantyEndDate");
  const remainingView = qs("#warrantyRemaining");

  function showError(message) {
    if (!errorBox) return;
    if (!message) {
      errorBox.textContent = "";
      errorBox.classList.add("hidden");
      return;
    }
    errorBox.textContent = message;
    errorBox.classList.remove("hidden");
  }

  async function loadFormData() {
    if (!workflowId) return;
    const formData = await fetchWorkflowFormData(workflowId);
    if (endDateView) endDateView.textContent = String(formData.warranty_end_date || "-");
    const remain = formData.remaining_days;
    if (remainingView) remainingView.textContent = Number.isFinite(Number(remain)) ? `${remain} 天` : "-";
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    submitBtn && (submitBtn.disabled = true);
    rejectBtn && (rejectBtn.disabled = true);
    try {
      const payload = {
        action,
        comment: commentInput ? commentInput.value.trim() : "",
        form_data: {},
      };
      const { data } = await fetchJSON(`/api/workflow/${workflowId}/handle`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      submitBtn && (submitBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定要拒绝吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }

  loadFormData();
}


// 调拨页


function initWorkflowTransferPage() {
  const form = qs("#transferWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const submitBtn = qs("#transferSubmit");
  const rejectBtn = qs("#transferReject");
  const errorBox = qs("#transferError");
  const remarkView = qs("#transferRemarkView");
  const targetUserDisplay = qs("#transferTargetUserDisplay");
  const targetDeptDisplay = qs("#transferTargetDeptDisplay");
  const targetLocationDisplay = qs("#transferTargetLocationDisplay");

  function showError(message) {
    if (!errorBox) return;
    if (!message) {
      errorBox.textContent = "";
      errorBox.classList.add("hidden");
      return;
    }
    errorBox.textContent = message;
    errorBox.classList.remove("hidden");
  }

  async function loadFormData() {
    const formData = await fetchWorkflowFormData(workflowId);
    const remark = (formData && formData.remark) || "-";
    if (remarkView) remarkView.textContent = String(remark || "-");
    if (targetUserDisplay) {
      const targetUserName = formData && (formData.target_user_name || formData.target_user_real_name || formData.target_username);
      if (targetUserName) targetUserDisplay.textContent = String(targetUserName);
    }
    if (targetDeptDisplay) {
      const targetDeptName = formData && (formData.target_department_name || formData.target_department);
      if (targetDeptName) targetDeptDisplay.textContent = String(targetDeptName);
    }
    if (targetLocationDisplay) {
      const targetLocation = (formData && formData.target_location) || targetLocationDisplay.textContent || "-";
      targetLocationDisplay.textContent = String(targetLocation || "-");
    }
  }

  function buildPayload(action) {
    return {
      action,
      form_data: {},
    };
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    submitBtn && (submitBtn.disabled = true);
    rejectBtn && (rejectBtn.disabled = true);
    try {
      const payload = buildPayload(action);
      const { data } = await fetchJSON(`/api/workflow/${workflowId}/handle`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      modalAlert(action === "approve" ? "处理完成" : "已拒绝该转移").catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      submitBtn && (submitBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定要拒绝此转移吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }

  loadFormData().catch((err) => {
    showError(err.message || "加载转移信息失败");
  });
}


// 报废页 (第二定义，覆盖 4830 的死代码)


function initWorkflowScrapPage() {
  const form = qs("#scrapWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const submitBtn = qs("#scrapSubmit");
  const rejectBtn = qs("#scrapReject");
  const errorBox = qs("#scrapError");
  const commentInput = qs("#scrapComment");
  const scrapReasonView = qs("#scrapReasonView");
  const itSection = qs("#itScrapSection");
  const assetAdminSection = qs("#assetAdminScrapSection");
  const financeSection = qs("#financeScrapSection");

  const itValue = qs("#scrapItValue");
  const assetAdminCheck = qs("#scrapAssetAdminCheck");
  const originalValue = qs("#scrapOriginalValue");
  const scrapMode = qs("#scrapMode");
  const scrapVendor = qs("#scrapVendor");
  const scrapOrderNo = qs("#scrapOrderNo");

  function showError(message) {
    if (!errorBox) return;
    if (!message) {
      errorBox.textContent = "";
      errorBox.classList.add("hidden");
      return;
    }
    errorBox.textContent = message;
    errorBox.classList.remove("hidden");
  }

  async function loadFormDataAndShowSections() {
    const formData = await fetchWorkflowFormData(workflowId);
    const reason = (formData && formData.scrap_reason) || "-";
    if (scrapReasonView) scrapReasonView.textContent = String(reason || "-");

    const role = getCurrentRole();
    toggle(itSection, role === "it_engineer");
    toggle(assetAdminSection, role === "asset_admin");
    toggle(financeSection, role === "finance");
  }

  function buildPayload(action) {
    const role = getCurrentRole();
    const payload = {
      action,
      comment: commentInput ? commentInput.value.trim() : "",
      form_data: {},
    };

    if (role === "it_engineer") {
      const v = itValue ? itValue.value.trim() : "";
      if (v) payload.form_data.it_value = v;
    }
    if (role === "asset_admin") {
      const v = assetAdminCheck ? assetAdminCheck.value.trim() : "";
      if (v) payload.form_data.asset_admin_check = v;
    }
    if (role === "finance") {
      const ov = originalValue ? originalValue.value.trim() : "";
      if (ov !== "") {
        const num = Number(ov);
        if (!Number.isFinite(num) || num < 0) {
          throw new Error("资产原值必须是非负数字");
        }
        payload.form_data.original_value_confirmed = num;
      }
      const m = scrapMode ? scrapMode.value.trim() : "";
      const vendor = scrapVendor ? scrapVendor.value.trim() : "";
      const orderNo = scrapOrderNo ? scrapOrderNo.value.trim() : "";
      if (m) payload.form_data.scrap_mode = m;
      if (vendor) payload.form_data.scrap_vendor = vendor;
      if (orderNo) payload.form_data.scrap_order_no = orderNo;
    }
    return payload;
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    submitBtn && (submitBtn.disabled = true);
    rejectBtn && (rejectBtn.disabled = true);
    try {
      const payload = buildPayload(action);
      const { data } = await fetchJSON(`/api/workflow/${workflowId}/handle`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      submitBtn && (submitBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => submit("reject"));
  }

  loadFormDataAndShowSections();
}


// 维修页 (第二定义，覆盖 4945 的死代码)


function initWorkflowRepairPage() {
  const form = qs("#repairWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const requestCategory = form.dataset.requestCategory || "repair";
  const submitBtn = qs("#repairSubmit");
  const rejectBtn = qs("#repairReject");
  const errorBox = qs("#repairError");
  const faultDescView = qs("#faultDescriptionView");
  const handleResult = qs("#repairHandleResult");
  const updateCPU = qs("#updateCPU");
  const updateMemory = qs("#updateMemory");
  const updateStorage = qs("#updateStorage");
  const updateGPU = qs("#updateGPU");
  const updateOther = qs("#updateOther");

  function showError(message) {
    if (!errorBox) return;
    if (!message) {
      errorBox.textContent = "";
      errorBox.classList.add("hidden");
      return;
    }
    errorBox.textContent = message;
    errorBox.classList.remove("hidden");
  }

  async function loadFormData() {
    const formData = await fetchWorkflowFormData(workflowId);
    const desc = (formData && formData.fault_description) || "-";
    if (faultDescView) faultDescView.textContent = String(desc || "-");
  }

  function buildPayload(action) {
    const payload = {
      action,
      comment: handleResult ? handleResult.value.trim() : "",
      form_data: {
        handle_result: handleResult ? handleResult.value.trim() : "",
      },
    };

    const cpu = updateCPU ? updateCPU.value.trim() : "";
    const memory = updateMemory ? updateMemory.value.trim() : "";
    const storage = updateStorage ? updateStorage.value.trim() : "";
    const gpu = updateGPU ? updateGPU.value.trim() : "";
    const other = updateOther ? updateOther.value.trim() : "";

    if (cpu) payload.form_data.update_cpu = cpu;
    if (memory) payload.form_data.update_memory = memory;
    if (storage) payload.form_data.update_storage = storage;
    if (gpu) payload.form_data.update_gpu = gpu;
    if (other) payload.form_data.update_other = other;

    return payload;
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    submitBtn && (submitBtn.disabled = true);
    rejectBtn && (rejectBtn.disabled = true);
    try {
      const payload = buildPayload(action);
      const { data } = await fetchJSON(`/api/workflow/${workflowId}/handle`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      const label = requestCategory === "upgrade" ? "扩容" : "维修";
      // 不阻塞跳转
      modalAlert(`${label}处理完成！`).catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      submitBtn && (submitBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定要拒绝此申请吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }

  loadFormData();
}


// 归还页 (第二定义，覆盖 6273 的死代码)


function initWorkflowReturnPage() {
  const form = qs("#returnWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const submitBtn = qs("#returnSubmit");
  const rejectBtn = qs("#returnReject");
  const errorBox = qs("#returnError");
  const remarkView = qs("#returnRemarkView");
  const locationInput = qs("#returnLocation");
  const conditionSelect = qs("#returnCondition");
  const commentInput = qs("#returnComment");
  const componentRows = Array.from(document.querySelectorAll(".component-inspection-row"));
  let storageLocations = [];

  function showError(message) {
    if (!errorBox) return;
    if (!message) {
      errorBox.textContent = "";
      errorBox.classList.add("hidden");
      return;
    }
    errorBox.textContent = message;
    errorBox.classList.remove("hidden");
  }

  async function loadFormData() {
    const [formData, locationResponse] = await Promise.all([
      fetchWorkflowFormData(workflowId),
      fetchJSON("/api/storage-locations"),
    ]);
    const remark = (formData && formData.remark) || "-";
    if (remarkView) remarkView.textContent = String(remark || "-");
    const locationData = locationResponse && locationResponse.data;
    storageLocations = Array.isArray(locationData && locationData.data)
      ? locationData.data.map((item) => String(item.name || item.Name || "").trim()).filter(Boolean)
      : [];
    renderLocationOptions(locationInput);
    componentRows.forEach((row) => renderLocationOptions(row.querySelector(".component-location")));
  }

  function renderLocationOptions(select) {
    if (!select) return;
    const options = ['<option value="">请选择归库位置</option>'];
    const seen = new Set();
    storageLocations.forEach((name) => {
      if (!name || seen.has(name)) return;
      seen.add(name);
      options.push(`<option value="${escapeHTML(name)}">${escapeHTML(name)}</option>`);
    });
    select.innerHTML = options.join("");
  }

  componentRows.forEach((row) => {
    const disposition = row.querySelector(".component-disposition");
    const locationWrap = row.querySelector(".component-location-wrap");
    const location = row.querySelector(".component-location");
    disposition && disposition.addEventListener("change", () => {
      const needsLocation = disposition.value === "restock";
      locationWrap && locationWrap.classList.toggle("hidden", !needsLocation);
      if (location) {
        location.required = needsLocation;
        if (!needsLocation) location.value = "";
      }
    });
  });

  function buildPayload(action) {
    const location = locationInput ? locationInput.value.trim() : "";
    if (action === "approve" && !location) {
      throw new Error("请选择归库位置");
    }
    const componentInspections = action === "approve"
      ? componentRows.map((row) => {
          const disposition = row.querySelector(".component-disposition")?.value || "";
          const componentLocation = row.querySelector(".component-location")?.value || "";
          if (!disposition) throw new Error("请为每个绑定组件选择验收去向");
          if (disposition === "restock" && !componentLocation) throw new Error("重新入库的组件必须选择归库位置");
          return {
            allocation_id: row.dataset.allocationId || "",
            quantity: Number(row.dataset.quantity) || 1,
            disposition,
            target_storage_location: componentLocation,
            condition_report: row.querySelector(".component-condition")?.value.trim() || "",
          };
        })
      : [];
    const payload = {
      action,
      comment: commentInput ? commentInput.value.trim() : "",
      form_data: {
        return_location: location,
        return_condition: conditionSelect ? conditionSelect.value : "good",
        component_inspections: componentInspections,
      },
    };
    return payload;
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    submitBtn && (submitBtn.disabled = true);
    rejectBtn && (rejectBtn.disabled = true);
    try {
      const payload = buildPayload(action);
      const { data } = await fetchJSON(`/api/workflow/${workflowId}/handle`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      // 不阻塞跳转
      modalAlert("归还确认完成！").catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      submitBtn && (submitBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定要拒绝此归还申请吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }

  loadFormData();
}
