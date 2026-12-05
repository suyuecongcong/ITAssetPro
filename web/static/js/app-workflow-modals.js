// 工作流归还/调拨弹窗


const returnModal = qs("#returnModal");
const returnModalTitle = qs("#returnModalTitle");
const returnModalSubtitle = qs("#returnModalSubtitle");
const returnModalAssetSummary = qs("#returnModalAssetSummary");
const returnModalRemarkInput = qs("#returnModalRemark");
const returnModalLocationSection = qs("#returnModalLocationSection");
const returnModalLocationInput = qs("#returnModalLocation");
const returnModalError = qs("#returnModalError");
const returnModalCloseBtn = qs("#returnModalClose");
const returnModalCancelBtn = qs("#returnModalCancel");
const returnModalSubmitBtn = qs("#returnModalSubmit");
const workflowReturnModal = qs("#workflowReturnModal");
const workflowReturnRemarkView = qs("#workflowReturnRemarkView");
const workflowReturnLocationInput = qs("#workflowReturnLocation");
const workflowReturnConditionSelect = qs("#workflowReturnCondition");
const workflowReturnCommentInput = qs("#workflowReturnComment");
const workflowReturnModalError = qs("#workflowReturnModalError");
const workflowReturnModalClose = qs("#workflowReturnModalClose");
const workflowReturnModalReject = qs("#workflowReturnModalReject");
const workflowReturnModalSubmit = qs("#workflowReturnModalSubmit");
const workflowTransferModal = qs("#workflowTransferModal");
const workflowTransferRemarkView = qs("#workflowTransferRemarkView");
const workflowTransferTargetUserView = qs("#workflowTransferTargetUserView");
const workflowTransferTargetDeptView = qs("#workflowTransferTargetDeptView");
const workflowTransferTargetLocationView = qs("#workflowTransferTargetLocationView");
const workflowTransferCommentInput = qs("#workflowTransferComment");
const workflowTransferModalError = qs("#workflowTransferModalError");
const workflowTransferModalClose = qs("#workflowTransferModalClose");
const workflowTransferModalReject = qs("#workflowTransferModalReject");
const workflowTransferModalSubmit = qs("#workflowTransferModalSubmit");
let currentWorkflowReturnId = "";
let currentWorkflowTransferId = "";

const returnModalState = {
  mode: "request",
  assetId: null,
  assetSummary: "-",
  onSuccess: null,
};

function showReturnModalError(message) {
  if (!returnModalError) return;
  if (!message) {
    returnModalError.classList.add("hidden");
    returnModalError.textContent = "";
    return;
  }
  returnModalError.classList.remove("hidden");
  returnModalError.textContent = message;
}

function openReturnModal({ mode = "request", asset = {}, onSuccess = null }) {
  if (!returnModal) return;
  returnModalState.mode = mode;
  returnModalState.assetId = asset._id || asset.id_str || asset.id || asset.asset_id || null;
  returnModalState.onSuccess = typeof onSuccess === "function" ? onSuccess : null;
  const summary = asset.asset_no ? `${asset.asset_no} · ${asset.name || "资产"}` : asset.name || "-";
  returnModalState.assetSummary = summary;
  if (returnModalAssetSummary) {
    returnModalAssetSummary.textContent = summary;
  }
  if (returnModalRemarkInput) {
    const defaultRemark = mode === "confirm" && asset.return_request_remark ? asset.return_request_remark : "";
    returnModalRemarkInput.value = defaultRemark;
  }
  if (returnModalLocationInput) {
    returnModalLocationInput.value = asset.location || "";
  }
  if (mode === "confirm") {
    if (returnModalTitle) returnModalTitle.textContent = "确认归还";
    if (returnModalSubtitle) returnModalSubtitle.textContent = "请确认实物已入库，并填写归库后的存放位置。";
    if (returnModalLocationSection) returnModalLocationSection.classList.remove("hidden");
  } else {
    if (returnModalTitle) returnModalTitle.textContent = "申请归还";
    if (returnModalSubtitle) returnModalSubtitle.textContent = "提交归还申请，由管理员审核。";
    if (returnModalLocationSection) returnModalLocationSection.classList.add("hidden");
  }
  showReturnModalError("");
  returnModal.classList.remove("hidden");
  returnModal.classList.add("flex");
  if (returnModalRemarkInput) {
    returnModalRemarkInput.focus();
  }
}

function closeReturnModal() {
  if (!returnModal) return;
  returnModal.classList.add("hidden");
  returnModal.classList.remove("flex");
  returnModalState.mode = "request";
  returnModalState.assetId = null;
  returnModalState.assetSummary = "-";
  returnModalState.onSuccess = null;
  if (returnModalRemarkInput) returnModalRemarkInput.value = "";
  if (returnModalLocationInput) returnModalLocationInput.value = "";
  showReturnModalError("");
}

async function submitReturnModal() {
  if (!returnModalState.assetId) {
    showReturnModalError("未找到资产信息");
    return;
  }
  const remark = returnModalRemarkInput ? returnModalRemarkInput.value.trim() : "";
  if (returnModalState.mode === "confirm") {
    const location = returnModalLocationInput ? returnModalLocationInput.value.trim() : "";
    if (!location) {
      showReturnModalError("请填写归库后的存放位置");
      return;
    }
    showReturnModalError("");
    const ok = await confirmReturn(returnModalState.assetId, location, remark);
    if (ok) {
      closeReturnModal();
      if (returnModalState.onSuccess) {
        returnModalState.onSuccess();
      }
    }
    return;
  }
  // request mode
  showReturnModalError("");
  const ok = await requestReturn(returnModalState.assetId, remark);
  if (ok) {
    closeReturnModal();
    if (returnModalState.onSuccess) {
      returnModalState.onSuccess();
    }
  }
}

if (returnModalSubmitBtn) {
  returnModalSubmitBtn.addEventListener("click", submitReturnModal);
}
if (returnModalCloseBtn) {
  returnModalCloseBtn.addEventListener("click", closeReturnModal);
}
if (returnModalCancelBtn) {
  returnModalCancelBtn.addEventListener("click", closeReturnModal);
}
if (returnModal) {
  returnModal.addEventListener("click", (event) => {
    if (event.target === returnModal) {
      closeReturnModal();
    }
  });
}

// 工作流归还处理弹窗
function resetWorkflowReturnModal() {
  currentWorkflowReturnId = "";
  if (workflowReturnRemarkView) workflowReturnRemarkView.textContent = "-";
  if (workflowReturnLocationInput) workflowReturnLocationInput.value = "";
  if (workflowReturnConditionSelect) workflowReturnConditionSelect.value = "good";
  if (workflowReturnCommentInput) workflowReturnCommentInput.value = "";
  if (workflowReturnModalError) {
    workflowReturnModalError.textContent = "";
    workflowReturnModalError.classList.add("hidden");
  }
}

function showWorkflowReturnError(message) {
  if (!workflowReturnModalError) return;
  workflowReturnModalError.textContent = message || "";
  workflowReturnModalError.classList.toggle("hidden", !message);
}

async function openWorkflowReturnModal(workflowId) {
  if (!workflowReturnModal || !workflowId) return;
  resetWorkflowReturnModal();
  currentWorkflowReturnId = workflowId;
  workflowReturnModal.dataset.workflowId = workflowId;
  workflowReturnModal.classList.remove("hidden");
  workflowReturnModal.classList.add("flex");
  try {
    const formData = await fetchWorkflowFormData(workflowId);
    const boundComponentIDs = formData && formData.bound_component_allocation_ids;
    if (Array.isArray(boundComponentIDs) && boundComponentIDs.length > 0) {
      closeWorkflowReturnModal();
      window.location.href = `/workflow/${encodeURIComponent(workflowId)}/return`;
      return;
    }
    const remark = (formData && formData.remark) || "";
    if (workflowReturnRemarkView) {
      workflowReturnRemarkView.textContent = remark ? String(remark) : "-";
    }
  } catch (err) {
    showWorkflowReturnError(err.message || "加载归还信息失败");
  }
}

function closeWorkflowReturnModal() {
  if (!workflowReturnModal) return;
  workflowReturnModal.classList.add("hidden");
  workflowReturnModal.classList.remove("flex");
  resetWorkflowReturnModal();
}

async function submitWorkflowReturn(action) {
  console.debug("submitWorkflowReturn called", { action, currentWorkflowReturnId, datasetId: workflowReturnModal && workflowReturnModal.dataset.workflowId });
  if (!currentWorkflowReturnId) {
    const backupId = workflowReturnModal && workflowReturnModal.dataset.workflowId;
    if (backupId) {
      currentWorkflowReturnId = backupId;
    } else {
      showWorkflowReturnError("未获取到流程ID， 请刷新后重试");
      return;
    }
  }
  showWorkflowReturnError("");
  const location = workflowReturnLocationInput ? workflowReturnLocationInput.value.trim() : "";
  const condition = workflowReturnConditionSelect ? workflowReturnConditionSelect.value : "good";
  const comment = workflowReturnCommentInput ? workflowReturnCommentInput.value.trim() : "";
  if (action === "approve" && !location) {
    showWorkflowReturnError("请填写归库位置");
    return;
  }
  const payload = {
    action,
    comment,
    form_data: {
      return_location: location,
      return_condition: condition,
    },
  };
  try {
    workflowReturnModalSubmit && (workflowReturnModalSubmit.disabled = true);
    workflowReturnModalReject && (workflowReturnModalReject.disabled = true);
    const { data } = await fetchJSON(`/api/workflow/${currentWorkflowReturnId}/handle`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "提交失败");
    }
    // 成功后直接刷新待办页，确保列表同步
    modalAlert(action === "approve" ? "归还确认完成" : "已拒绝归还申请").catch(() => {});
    closeWorkflowReturnModal();
    window.location.href = "/workflow/pending";
  } catch (err) {
    showWorkflowReturnError(err.message || "提交失败");
  } finally {
    workflowReturnModalSubmit && (workflowReturnModalSubmit.disabled = false);
    workflowReturnModalReject && (workflowReturnModalReject.disabled = false);
  }
}

function resetWorkflowTransferModal() {
  currentWorkflowTransferId = "";
  if (workflowTransferRemarkView) workflowTransferRemarkView.textContent = "-";
  if (workflowTransferTargetUserView) workflowTransferTargetUserView.textContent = "-";
  if (workflowTransferTargetDeptView) workflowTransferTargetDeptView.textContent = "-";
  if (workflowTransferTargetLocationView) workflowTransferTargetLocationView.textContent = "-";
  if (workflowTransferCommentInput) workflowTransferCommentInput.value = "";
  if (workflowTransferModalError) {
    workflowTransferModalError.textContent = "";
    workflowTransferModalError.classList.add("hidden");
  }
}

function showWorkflowTransferError(message) {
  if (!workflowTransferModalError) return;
  workflowTransferModalError.textContent = message || "";
  workflowTransferModalError.classList.toggle("hidden", !message);
}

async function openWorkflowTransferModal(workflowId) {
  if (!workflowTransferModal || !workflowId) return;
  resetWorkflowTransferModal();
  currentWorkflowTransferId = workflowId;
  workflowTransferModal.dataset.workflowId = workflowId;
  workflowTransferModal.classList.remove("hidden");
  workflowTransferModal.classList.add("flex");
  try {
    const formData = await fetchWorkflowFormData(workflowId);
    const remark = (formData && formData.remark) || "";
    const targetUserID =
      (formData && (formData.target_user_name || formData.target_user_display || formData.target_user_id || formData.to_user_id)) || "";
    const targetDeptID =
      (formData && (formData.target_department_name || formData.target_department_id || formData.to_department_id)) || "";
    const targetLocation = (formData && formData.target_location) || "";
    if (workflowTransferRemarkView) workflowTransferRemarkView.textContent = remark ? String(remark) : "-";
    if (workflowTransferTargetUserView) workflowTransferTargetUserView.textContent = targetUserID ? String(targetUserID) : "-";
    if (workflowTransferTargetDeptView) workflowTransferTargetDeptView.textContent = targetDeptID ? String(targetDeptID) : "-";
    if (workflowTransferTargetLocationView) workflowTransferTargetLocationView.textContent = targetLocation ? String(targetLocation) : "-";
  } catch (err) {
    showWorkflowTransferError(err.message || "加载转移信息失败");
  }
}

function closeWorkflowTransferModal() {
  if (!workflowTransferModal) return;
  workflowTransferModal.classList.add("hidden");
  workflowTransferModal.classList.remove("flex");
  resetWorkflowTransferModal();
}

async function submitWorkflowTransfer(action) {
  if (!currentWorkflowTransferId) {
    const backupId = workflowTransferModal && workflowTransferModal.dataset.workflowId;
    if (backupId) {
      currentWorkflowTransferId = backupId;
    } else {
      showWorkflowTransferError("未获取到流程ID，请刷新后重试");
      return;
    }
  }
  showWorkflowTransferError("");
  const comment = workflowTransferCommentInput ? workflowTransferCommentInput.value.trim() : "";
  const payload = {
    action,
    comment,
  };
  try {
    workflowTransferModalSubmit && (workflowTransferModalSubmit.disabled = true);
    workflowTransferModalReject && (workflowTransferModalReject.disabled = true);
    const { data } = await fetchJSON(`/api/workflow/${currentWorkflowTransferId}/handle`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "提交失败");
    }
    modalAlert(action === "approve" ? "转移确认完成" : "已拒绝该转移").catch(() => {});
    closeWorkflowTransferModal();
    window.location.href = "/workflow/pending";
  } catch (err) {
    showWorkflowTransferError(err.message || "提交失败");
  } finally {
    workflowTransferModalSubmit && (workflowTransferModalSubmit.disabled = false);
    workflowTransferModalReject && (workflowTransferModalReject.disabled = false);
  }
}
// ... (rest of the code remains the same)
if (workflowReturnModalReject) {
  workflowReturnModalReject.addEventListener("click", async (e) => {
    e.preventDefault();
    console.debug("workflowReturnModalReject clicked", { workflowId: currentWorkflowReturnId });
    submitWorkflowReturn("reject");
  });
}
// 绑定归还弹窗关闭/提交，避免无法退出弹窗
if (workflowReturnModalSubmit) {
  workflowReturnModalSubmit.addEventListener("click", (e) => {
    e.preventDefault();
    console.debug("workflowReturnModalSubmit clicked", { workflowId: currentWorkflowReturnId });
    submitWorkflowReturn("approve");
  });
}
if (workflowReturnModalClose) {
  workflowReturnModalClose.addEventListener("click", (e) => {
    e.preventDefault();
    closeWorkflowReturnModal();
  });
}
if (workflowReturnModal) {
  workflowReturnModal.addEventListener("click", (e) => {
    if (e.target === workflowReturnModal) {
      closeWorkflowReturnModal();
    }
  });
}
if (workflowTransferModalReject) {
  workflowTransferModalReject.addEventListener("click", (e) => {
    e.preventDefault();
    submitWorkflowTransfer("reject");
  });
}
if (workflowTransferModalSubmit) {
  workflowTransferModalSubmit.addEventListener("click", (e) => {
    e.preventDefault();
    submitWorkflowTransfer("approve");
  });
}
if (workflowTransferModalClose) {
  workflowTransferModalClose.addEventListener("click", (e) => {
    e.preventDefault();
    closeWorkflowTransferModal();
  });
}
if (workflowTransferModal) {
  workflowTransferModal.addEventListener("click", (e) => {
    if (e.target === workflowTransferModal) {
      closeWorkflowTransferModal();
    }
  });
}
// ... (rest of the code remains the same)
