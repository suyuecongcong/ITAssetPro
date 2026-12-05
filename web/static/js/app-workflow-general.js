// 通用资产申请


function initWorkflowGeneralApplyPage() {
  const form = qs("#generalApplyWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const approveBtn = qs("#generalApplyApprove");
  const rejectBtn = qs("#generalApplyReject");
  const commentInput = qs("#generalApplyComment");
  const errorBox = qs("#generalApplyError");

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

  function buildItems() {
    const rows = qsa("[data-general-item-row]", form);
    return rows
      .map((row) => {
        const itemId = row.dataset.itemId || "";
        const max = Number(row.dataset.maxQty || 0) || 0;
        const input = row.querySelector("[data-approved-qty]");
        let qty = input ? parseInt(input.value, 10) : 0;
        if (Number.isNaN(qty) || qty < 0) qty = 0;
        if (max > 0 && qty > max) qty = max;
        if (input) input.value = String(qty);
        return { item_id: itemId, approved_quantity: qty };
      })
      .filter((item) => item.item_id);
  }

  function buildPayload(action) {
    return {
      action,
      comment: commentInput ? commentInput.value.trim() : "",
      form_data: {
        approved_items: buildItems(),
      },
    };
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    approveBtn && (approveBtn.disabled = true);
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
      modalAlert(action === "approve" ? "通用资产领用审批已完成" : "已拒绝该申请").catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      approveBtn && (approveBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定拒绝此通用资产领用申请吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }
}


// 通用资产退回


function initWorkflowGeneralReturnPage() {
  const form = qs("#generalReturnWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const approveBtn = qs("#generalReturnApprove");
  const rejectBtn = qs("#generalReturnReject");
  const commentInput = qs("#generalReturnComment");
  const errorBox = qs("#generalReturnError");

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

  function buildItems() {
    const rows = qsa("[data-general-item-row]", form);
    return rows
      .map((row) => {
        const itemId = row.dataset.itemId || "";
        const max = Number(row.dataset.maxQty || 0) || 0;
        const input = row.querySelector("[data-approved-qty]");
        let qty = input ? parseInt(input.value, 10) : 0;
        if (Number.isNaN(qty) || qty < 0) qty = 0;
        if (max > 0 && qty > max) qty = max;
        if (input) input.value = String(qty);
        return { item_id: itemId, approved_quantity: qty };
      })
      .filter((item) => item.item_id);
  }

  function buildPayload(action) {
    return {
      action,
      comment: commentInput ? commentInput.value.trim() : "",
      form_data: {
        approved_items: buildItems(),
      },
    };
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    approveBtn && (approveBtn.disabled = true);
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
      modalAlert(action === "approve" ? "通用资产退回审批已完成" : "已拒绝该申请").catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      approveBtn && (approveBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定拒绝此通用资产退回申请吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }
}


// 通用资产分配


function initWorkflowGeneralAssignPage() {
  const form = qs("#generalAssignWorkflowForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const approveBtn = qs("#generalAssignApprove");
  const rejectBtn = qs("#generalAssignReject");
  const commentInput = qs("#generalAssignComment");
  const errorBox = qs("#generalAssignError");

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

  function buildItems() {
    const rows = qsa("[data-general-item-row]", form);
    return rows
      .map((row) => {
        const itemId = row.dataset.itemId || "";
        const max = Number(row.dataset.maxQty || 0) || 0;
        const input = row.querySelector("[data-approved-qty]");
        let qty = input ? parseInt(input.value, 10) : 0;
        if (Number.isNaN(qty) || qty < 0) qty = 0;
        if (max > 0 && qty > max) qty = max;
        if (input) input.value = String(qty);
        return { item_id: itemId, approved_quantity: qty };
      })
      .filter((item) => item.item_id);
  }

  function buildPayload(action) {
    return {
      action,
      comment: commentInput ? commentInput.value.trim() : "",
      form_data: {
        approved_items: buildItems(),
      },
    };
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    approveBtn && (approveBtn.disabled = true);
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
      modalAlert(action === "approve" ? "通用资产审批已完成" : "已拒绝该申请").catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      approveBtn && (approveBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定拒绝此通用资产申请吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }
}


// 通用资产分配确认


function initWorkflowGeneralAssignConfirmPage() {
  const form = qs("#generalAssignConfirmForm");
  if (!form) return;
  const workflowId = form.dataset.workflowId;
  const approveBtn = qs("#generalAssignConfirmApprove");
  const rejectBtn = qs("#generalAssignConfirmReject");
  const commentInput = qs("#generalAssignConfirmComment");
  const errorBox = qs("#generalAssignConfirmError");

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

  function buildPayload(action) {
    return {
      action,
      comment: commentInput ? commentInput.value.trim() : "",
      form_data: {},
    };
  }

  async function submit(action) {
    if (!workflowId) return;
    showError("");
    approveBtn && (approveBtn.disabled = true);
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
      modalAlert(action === "approve" ? "通用资产领取已确认" : "已拒绝领取").catch(() => {});
      window.location.href = "/workflow/pending";
    } catch (err) {
      showError(err.message || "提交失败");
    } finally {
      approveBtn && (approveBtn.disabled = false);
      rejectBtn && (rejectBtn.disabled = false);
    }
  }

  form.addEventListener("submit", async (e) => {
    e.preventDefault();
    await submit("approve");
  });
  if (rejectBtn) {
    rejectBtn.addEventListener("click", async () => {
      const ok = await modalConfirm("确定拒绝领取通用资产吗？", { danger: true, confirmText: "拒绝" });
      if (!ok) return;
      await submit("reject");
    });
  }
}
