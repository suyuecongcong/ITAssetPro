// 工作流待办列表


function initWorkflowPendingPage() {
  const tableBody = qs("#workflowTableBody");
  const pendingAcceptCard = qs("#pendingAcceptCard");
  const pendingAcceptList = qs("#pendingAcceptList");
  const pendingAcceptEmpty = qs("#pendingAcceptEmpty");
  const pendingAcceptConfirm = qs("#pendingAcceptConfirm");
  const pendingAcceptReject = qs("#pendingAcceptReject");
  const adminPendingAcceptCard = qs("#adminPendingAcceptCard");
  const adminPendingAcceptList = qs("#adminPendingAcceptList");
  const adminPendingAcceptEmpty = qs("#adminPendingAcceptEmpty");
  const adminPendingRepairCard = qs("#adminPendingRepairCard");
  const adminPendingRepairList = qs("#adminPendingRepairList");
  const adminPendingRepairEmpty = qs("#adminPendingRepairEmpty");
  const inventoryTaskModal = qs("#inventoryTaskModal");
  const inventoryModalAsset = qs("#inventoryModalAsset");
  const inventoryModalPlan = qs("#inventoryModalPlan");
  const inventoryModalDue = qs("#inventoryModalDue");
  const inventoryModalLocation = qs("#inventoryModalLocation");
  const inventoryModalLastRecord = qs("#inventoryModalLastRecord");
  const inventoryResultSelect = qs("#inventoryResultSelect");
  const inventoryMessageGroup = qs("#inventoryMessageGroup");
  const inventoryMessageInput = qs("#inventoryMessageInput");
  const inventoryRemarkInput = qs("#inventoryRemarkInput");
  const inventoryModalQRVideo = qs("#inventoryModalQRVideo");
  const inventoryModalQRStatus = qs("#inventoryModalQRStatus");
  const inventoryModalScanBtn = qs("#inventoryModalScanBtn");
  const inventoryModalError = qs("#inventoryModalError");
  const inventoryModalSuccess = qs("#inventoryModalSuccess");
  const inventoryModalClose = qs("#inventoryModalClose");
  const inventoryModalCancel = qs("#inventoryModalCancel");
  const inventoryModalSubmit = qs("#inventoryModalSubmit");
  const inventoryModalMarkMissing = qs("#inventoryModalMarkMissing");
  const inventoryPhotoLabelCameraInput = qs("#inventoryPhotoLabelCameraInput");
  const inventoryPhotoSerialCameraInput = qs("#inventoryPhotoSerialCameraInput");
  const inventoryPhotoOverviewCameraInput = qs("#inventoryPhotoOverviewCameraInput");
  const inventoryPhotoLabelAlbumInput = qs("#inventoryPhotoLabelAlbumInput");
  const inventoryPhotoSerialAlbumInput = qs("#inventoryPhotoSerialAlbumInput");
  const inventoryPhotoOverviewAlbumInput = qs("#inventoryPhotoOverviewAlbumInput");
  const inventoryPhotoLabelChooseBtn = qs('[data-inventory-photo-source="label"]');
  const inventoryPhotoSerialChooseBtn = qs('[data-inventory-photo-source="serial"]');
  const inventoryPhotoOverviewChooseBtn = qs('[data-inventory-photo-source="overview"]');
  const inventoryPhotoSourceModal = qs("#inventoryPhotoSourceModal");
  const inventoryPhotoSourceClose = qs("#inventoryPhotoSourceClose");
  const inventoryPhotoSourceCancelBtn = qs("#inventoryPhotoSourceCancelBtn");
  const inventoryPhotoSourceCameraBtn = qs("#inventoryPhotoSourceCameraBtn");
  const inventoryPhotoSourceAlbumBtn = qs("#inventoryPhotoSourceAlbumBtn");
  const inventoryPhotoLabelPreview = qs("#inventoryPhotoLabelPreview");
  const inventoryPhotoSerialPreview = qs("#inventoryPhotoSerialPreview");
  const inventoryPhotoOverviewPreview = qs("#inventoryPhotoOverviewPreview");
  const inventoryPhotoLabelStatus = qs("#inventoryPhotoLabelStatus");
  const inventoryPhotoSerialStatus = qs("#inventoryPhotoSerialStatus");
  const inventoryPhotoOverviewStatus = qs("#inventoryPhotoOverviewStatus");
  const currentRole = getCurrentRole();
  const currentRoles = getCurrentRoles();
  const currentUserId = getCurrentUserId();
  const roleSet = new Set([currentRole, ...currentRoles]);
  const isEmployee = roleSet.has("employee");
  const isAdmin = roleSet.has("admin");
  const isAssetAdmin = roleSet.has("asset_admin");
  const isITEngineer = roleSet.has("it_engineer");
  const canHandleRepairs = isAdmin || isAssetAdmin || isITEngineer;
  const canInventory = isEmployee || isAssetAdmin || isITEngineer || isAdmin;
  const pendingSelection = new Set();
  const INVENTORY_SCAN_TTL = 5 * 60 * 1000; // 5 minutes
  const INVENTORY_PHOTO_MAX_SIZE = 10 * 1024 * 1024;

  const inventoryState = {
    detailCache: {},
    currentTaskId: null,
    currentMode: "handle",
    lastScanTaskId: null,
    lastScanAsset: null,
    lastScanTimestamp: null,
    scanVerifiedTaskId: null,
    photos: {
      label: null,
      serial: null,
      overview: null,
    },
    photoURLs: {
      label: null,
      serial: null,
      overview: null,
    },
    currentPhotoSlot: null,
  };

  function resetInventoryScanState() {
    inventoryState.lastScanTaskId = null;
    inventoryState.lastScanAsset = null;
    inventoryState.lastScanTimestamp = null;
    inventoryState.scanVerifiedTaskId = null;
  }

  function revokeInventoryPhotoURL(slot) {
    if (!slot) return;
    const url = inventoryState.photoURLs && inventoryState.photoURLs[slot];
    if (url) {
      URL.revokeObjectURL(url);
      inventoryState.photoURLs[slot] = null;
    }
  }

  function revokeAllInventoryPhotoURLs() {
    ["label", "serial", "overview"].forEach(revokeInventoryPhotoURL);
  }

  function clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, resetInput = true) {
    if (!slot) return;
    inventoryState.photos[slot] = null;
    revokeInventoryPhotoURL(slot);
    if (resetInput && inputEl) {
      inputEl.value = "";
    }
    if (previewEl) {
      previewEl.src = "";
      previewEl.classList.add("hidden");
    }
    if (statusEl) {
      statusEl.textContent = "未拍摄";
      statusEl.className = "text-xs text-gray-500";
    }
  }

  function resetInventoryPhotoState() {
    clearInventoryPhotoSlot(
      "label",
      inventoryPhotoLabelCameraInput,
      inventoryPhotoLabelPreview,
      inventoryPhotoLabelStatus,
    );
    clearInventoryPhotoSlot(
      "serial",
      inventoryPhotoSerialCameraInput,
      inventoryPhotoSerialPreview,
      inventoryPhotoSerialStatus,
    );
    clearInventoryPhotoSlot(
      "overview",
      inventoryPhotoOverviewCameraInput,
      inventoryPhotoOverviewPreview,
      inventoryPhotoOverviewStatus,
    );
    // 同步清空 AlbumInput.value，避免相同文件二次选择不触发 change
    if (inventoryPhotoLabelAlbumInput) inventoryPhotoLabelAlbumInput.value = "";
    if (inventoryPhotoSerialAlbumInput) inventoryPhotoSerialAlbumInput.value = "";
    if (inventoryPhotoOverviewAlbumInput) inventoryPhotoOverviewAlbumInput.value = "";
  }

  async function handleInventoryPhotoFile(slot, inputEl, previewEl, statusEl) {
    if (!slot || !inputEl) return;
    const selectedFile = inputEl.files && inputEl.files[0] ? inputEl.files[0] : null;
    if (!selectedFile) {
      clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, false);
      return;
    }
    if (!selectedFile.type || !selectedFile.type.startsWith("image/")) {
      clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, true);
      showInventoryError("仅支持上传图片文件");
      return;
    }
    if (selectedFile.size > INVENTORY_PHOTO_MAX_SIZE) {
      clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, true);
      showInventoryError("单张照片不能超过10MB");
      return;
    }
    try {
      revokeInventoryPhotoURL(slot);
      inventoryState.photos[slot] = selectedFile;
      const objectURL = URL.createObjectURL(selectedFile);
      inventoryState.photoURLs[slot] = objectURL;
      if (previewEl) {
        previewEl.src = objectURL;
        previewEl.classList.remove("hidden");
      }
      if (statusEl) {
        statusEl.textContent = `已拍摄：${selectedFile.name || "图片"}`;
        statusEl.className = "text-xs text-emerald-600";
      }
    } catch (err) {
      clearInventoryPhotoSlot(slot, inputEl, previewEl, statusEl, true);
      showInventoryError((err && err.message) || "读取照片失败");
    }
  }

  function bindInventoryPhotoInput(slot, inputEl, previewEl, statusEl) {
    if (!inputEl) return;
    inputEl.addEventListener("change", () => {
      handleInventoryPhotoFile(slot, inputEl, previewEl, statusEl);
    });
  }

  function openInventoryPhotoSourceModal(slot) {
    if (!inventoryPhotoSourceModal) return;
    if (!["label", "serial", "overview"].includes(slot)) return;
    inventoryState.currentPhotoSlot = slot;
    inventoryPhotoSourceModal.classList.remove("hidden");
    inventoryPhotoSourceModal.classList.add("flex");
  }

  function closeInventoryPhotoSourceModal() {
    if (!inventoryPhotoSourceModal) return;
    inventoryPhotoSourceModal.classList.add("hidden");
    inventoryPhotoSourceModal.classList.remove("flex");
    inventoryState.currentPhotoSlot = null;
  }

  function triggerInventoryPhotoInput(slot, kind) {
    const cameraInputs = {
      label: inventoryPhotoLabelCameraInput,
      serial: inventoryPhotoSerialCameraInput,
      overview: inventoryPhotoOverviewCameraInput,
    };
    const albumInputs = {
      label: inventoryPhotoLabelAlbumInput,
      serial: inventoryPhotoSerialAlbumInput,
      overview: inventoryPhotoOverviewAlbumInput,
    };
    const target = kind === "album" ? albumInputs[slot] : cameraInputs[slot];
    if (target) target.click();
  }

  function ensureInventoryPhotosReady() {
    const photos = inventoryState.photos || {};
    if (photos.label && photos.serial && photos.overview) {
      return true;
    }
    showInventoryError("请先完成3张照片拍摄（资产标签、设备序列号、设备总体）");
    return false;
  }

  function showInventoryError(message) {
    if (inventoryModalError) {
      inventoryModalError.textContent = message;
      inventoryModalError.classList.remove("hidden");
    } else {
      modalAlert(message || "");
    }
  }

  function ensureScanVerification() {
    if (!inventoryState.currentTaskId) {
      showInventoryError("当前没有可提交的盘点任务");
      return false;
    }
    if (inventoryState.scanVerifiedTaskId !== inventoryState.currentTaskId) {
      showInventoryError("请先扫描资产二维码，系统会自动填充信息后再提交结果");
      if (inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = "请先完成扫码验证";
        inventoryModalQRStatus.classList.remove("hidden");
      }
      return false;
    }
    if (
      inventoryState.lastScanTimestamp &&
      Date.now() - inventoryState.lastScanTimestamp > INVENTORY_SCAN_TTL
    ) {
      showInventoryError("本次扫码已过期，请重新扫描资产后再提交");
      resetInventoryScanState();
      if (inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = "扫码已过期，请重新扫描";
        inventoryModalQRStatus.classList.remove("hidden");
      }
      return false;
    }
    return true;
  }

  let wecomConfigPromise = null;
  let wecomSDKLoader = null;

  function loadExternalScript(src) {
    return new Promise((resolve, reject) => {
      if (!src) {
        reject(new Error("script src missing"));
        return;
      }
      if (document.querySelector(`script[data-dynamic-script="${src}"],script[src="${src}"]`)) {
        resolve(true);
        return;
      }
      const script = document.createElement("script");
      script.src = src;
      script.async = true;
      script.dataset.dynamicScript = src;
      script.onload = () => resolve(true);
      script.onerror = (err) => reject(err || new Error(`load script failed: ${src}`));
      document.head.appendChild(script);
    });
  }

  async function ensureWeComSDKLoaded() {
    if (window.wx && typeof window.wx.config === "function") return true;
    if (wecomSDKLoader) return wecomSDKLoader;
    const sources = [
      "https://wwcdn.weixin.qq.com/node/wwopen/js/jsapi/jwxwork-1.0.0.js",
      "https://res.wx.qq.com/open/js/jweixin-1.6.0.js",
      "/static/js/vendor/jweixin-1.6.0.js",
    ];
    wecomSDKLoader = (async () => {
      for (const src of sources) {
        try {
          await loadExternalScript(src);
          if (window.wx && typeof window.wx.config === "function") {
            return true;
          }
        } catch (err) {
          console.warn("[inventory] failed to load WeCom SDK", src, err);
        }
      }
      return false;
    })();
    const ok = await wecomSDKLoader;
    if (!ok) {
      wecomSDKLoader = null;
    }
    return ok;
  }

  async function initWeComConfigIfNeeded() {
    if (wecomConfigPromise) return wecomConfigPromise;
    wecomConfigPromise = (async () => {
      const sdkReady = await ensureWeComSDKLoaded();
      if (!sdkReady || !window.wx) {
        throw new Error("当前页面未注入企业微信 JS-SDK");
      }
      const url = window.location.href.split("#")[0];
      const response = await fetchJSON(`/api/wecom/jsconfig?url=${encodeURIComponent(url)}`);
      const payload = response && response.data ? response.data : null;
      const errorMessage = payload && typeof payload.error === "string" ? payload.error : null;
      const codeMessage = payload && typeof payload.message === "string" ? payload.message : null;
      const detailMessage = payload && typeof payload.detail === "string" ? payload.detail : null;
      if (errorMessage || codeMessage) {
        const detail = detailMessage ? `：${detailMessage}` : "";
        throw new Error((errorMessage || codeMessage) + detail);
      }
      const cfg = (payload && payload.data) || payload || (response && response.data) || response;
      if (!cfg || !cfg.appId || !cfg.signature) {
        throw new Error("获取企业微信签名失败");
      }
      wx.config({
        beta: true,
        debug: false,
        appId: cfg.appId,
        timestamp: cfg.timestamp,
        nonceStr: cfg.nonceStr,
        signature: cfg.signature,
        jsApiList: ["scanQRCode"],
      });
      await new Promise((resolve, reject) => {
        wx.ready(resolve);
        wx.error((err) => {
          const msg = err?.errMsg || "wx.config 验签失败";
          if (inventoryModalQRStatus) {
            inventoryModalQRStatus.textContent = msg;
            inventoryModalQRStatus.classList.remove("hidden");
          }
          modalAlert(msg || "");
          reject(new Error(msg));
        });
      });
      return true;
    })().catch((err) => {
      wecomConfigPromise = null;
      if (inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = err.message || "企业微信签名失败";
        inventoryModalQRStatus.classList.remove("hidden");
      }
      throw err;
    });
    return wecomConfigPromise;
  }

  function isOverdueDate(dueDate) {
    if (!dueDate) return false;
    const parsed = new Date(dueDate);
    if (Number.isNaN(parsed.getTime())) return false;
    // 统一以截止日当日 23:59:59 为界，避免不同端时区解析差异
    const endOfDay = new Date(parsed.getFullYear(), parsed.getMonth(), parsed.getDate(), 23, 59, 59, 999);
    return endOfDay.getTime() < Date.now();
  }

  function setInventoryResult(value) {
    if (!inventoryResultSelect) return;
    inventoryResultSelect.value = value;
    if (inventoryMessageGroup && inventoryMessageInput) {
      const needsMessage = value !== "matched";
      inventoryMessageGroup.classList.toggle("hidden", !needsMessage);
      if (!needsMessage) {
        inventoryMessageInput.value = "";
      }
    }
  }

  function setInventoryModalMode(mode) {
    const isReadOnly = mode === "preview";
    if (inventoryResultSelect) inventoryResultSelect.disabled = isReadOnly;
    if (inventoryMessageInput) inventoryMessageInput.disabled = isReadOnly;
    if (inventoryRemarkInput) inventoryRemarkInput.disabled = isReadOnly;
    if (inventoryPhotoLabelCameraInput) inventoryPhotoLabelCameraInput.disabled = isReadOnly;
    if (inventoryPhotoSerialCameraInput) inventoryPhotoSerialCameraInput.disabled = isReadOnly;
    if (inventoryPhotoOverviewCameraInput) inventoryPhotoOverviewCameraInput.disabled = isReadOnly;
    if (inventoryPhotoLabelAlbumInput) inventoryPhotoLabelAlbumInput.disabled = isReadOnly;
    if (inventoryPhotoSerialAlbumInput) inventoryPhotoSerialAlbumInput.disabled = isReadOnly;
    if (inventoryPhotoOverviewAlbumInput) inventoryPhotoOverviewAlbumInput.disabled = isReadOnly;
    if (inventoryPhotoLabelChooseBtn) inventoryPhotoLabelChooseBtn.disabled = isReadOnly;
    if (inventoryPhotoSerialChooseBtn) inventoryPhotoSerialChooseBtn.disabled = isReadOnly;
    if (inventoryPhotoOverviewChooseBtn) inventoryPhotoOverviewChooseBtn.disabled = isReadOnly;
    if (inventoryModalSubmit) {
      inventoryModalSubmit.classList.toggle("hidden", isReadOnly);
    }
    if (inventoryModalMarkMissing) {
      inventoryModalMarkMissing.classList.toggle("hidden", isReadOnly);
    }
  }

  async function fetchInventoryTaskDetail(taskId) {
    if (inventoryState.detailCache[taskId]) {
      return inventoryState.detailCache[taskId];
    }
    const { data } = await fetchJSON(`/api/inventory/tasks/${taskId}`);
    const detail = (data && data.data) || data;
    inventoryState.detailCache[taskId] = detail;
    return detail;
  }

  async function renderInventoryModalContent(taskId, { fallbackTask = null, asset = null } = {}) {
    if (!inventoryTaskModal || !taskId) return;
    try {
      const detail = await fetchInventoryTaskDetail(taskId);
      const meta = detail?.task || fallbackTask || {};
      const assetInfo = asset || detail?.asset || meta || {};
      const assetName = assetInfo.name || assetInfo.asset_name || meta.asset_name || "-";
      const assetNo = assetInfo.asset_no || meta.asset_no || "-";
      if (inventoryModalAsset) {
        inventoryModalAsset.textContent = `${assetName} · ${assetNo}`;
      }
      if (inventoryModalPlan) {
        const planDesc =
          (detail && detail.plan_description && `（${detail.plan_description}）`) || "";
        const planName = meta.plan_name || meta.plan || "-";
        inventoryModalPlan.textContent = `计划：${planName}${planDesc}`;
      }
      if (inventoryModalDue) {
        const due = meta.due_date || detail?.plan_due_date || detail?.due_date;
        inventoryModalDue.textContent = due ? `截止日期：${formatDate(due)}` : "截止日期：-";
      }
      if (inventoryModalLocation) {
        const locationText =
          assetInfo.location ||
          detail?.location ||
          meta.asset_location ||
          meta.location ||
          "";
        inventoryModalLocation.textContent = locationText ? `位置：${locationText}` : "位置：-";
      }
      if (inventoryModalLastRecord) {
        const record = detail?.last_record;
        if (record) {
          const resultText =
            { matched: "正常", missing: "缺失", mismatch: "信息不符" }[record.result] ||
            record.result ||
            "-";
          inventoryModalLastRecord.innerHTML = `上次盘点：${escapeHTML(
            resultText,
          )} · ${escapeHTML(formatDate(record.created_at))}<br>说明：${escapeHTML(
            record.message || "-",
          )}`;
          inventoryModalLastRecord.classList.remove("hidden");
        } else {
          inventoryModalLastRecord.classList.add("hidden");
          inventoryModalLastRecord.textContent = "";
        }
      }
    } catch (err) {
      console.error("renderInventoryModalContent failed", err);
      showInventoryError(err.message || "加载任务详情失败");
    }
  }

  async function openInventoryModal(task, mode = "handle") {
    if (!inventoryTaskModal || !task) return;
    if (!canInventory) {
      modalAlert("无盘点权限");
      return;
    }
    const fallbackTask = typeof task === "object" ? task : null;
    const taskId = typeof task === "object" ? task.id : Number(task);
    if (!taskId) return;
    inventoryState.currentTaskId = taskId;
    inventoryState.currentMode = mode;
    setInventoryModalMode(mode);
    resetInventoryScanState();
    inventoryTaskModal.classList.remove("hidden");
    inventoryTaskModal.classList.add("flex");

    const resetMessageVisibility = (shouldShow) => {
      if (!inventoryMessageGroup || !inventoryMessageInput) return;
      inventoryMessageGroup.classList.toggle("hidden", !shouldShow);
      if (!shouldShow) {
        inventoryMessageInput.value = "";
      }
    };

    if (inventoryModalAsset) inventoryModalAsset.textContent = "加载中...";
    if (inventoryModalPlan) inventoryModalPlan.textContent = "";
    if (inventoryModalDue) inventoryModalDue.textContent = "";
    if (inventoryModalLocation) inventoryModalLocation.textContent = "";
    if (inventoryModalLastRecord) {
      inventoryModalLastRecord.classList.add("hidden");
      inventoryModalLastRecord.textContent = "";
    }
    if (inventoryResultSelect && mode !== "preview") {
      setInventoryResult("matched");
    }
    resetMessageVisibility(false);
    if (inventoryRemarkInput) inventoryRemarkInput.value = "";
    if (inventoryModalError) {
      inventoryModalError.classList.add("hidden");
      inventoryModalError.textContent = "";
    }
    if (inventoryModalSuccess) {
      inventoryModalSuccess.classList.add("hidden");
      inventoryModalSuccess.textContent = "";
    }
    if (inventoryModalQRStatus) {
      inventoryModalQRStatus.classList.add("hidden");
      inventoryModalQRStatus.textContent = "";
    }
    resetInventoryPhotoState();

    await renderInventoryModalContent(taskId, { fallbackTask });
  }

  function closeInventoryModal() {
    if (!inventoryTaskModal) return;
    inventoryTaskModal.classList.add("hidden");
    inventoryTaskModal.classList.remove("flex");
    stopInventoryScan();
    resetInventoryScanState();
    resetInventoryPhotoState();
    inventoryState.currentTaskId = null;
    inventoryState.currentMode = "handle";
  }

  async function submitInventoryTask(options = {}) {
    if (!inventoryState.currentTaskId) return;
    if (!ensureScanVerification()) return;
    if (!ensureInventoryPhotosReady()) return;
    if (!inventoryResultSelect) return;
    const overrideResult = options.result || null;
    if (overrideResult) {
      inventoryResultSelect.value = overrideResult;
    }
    const result = inventoryResultSelect.value;
    const message = inventoryMessageInput ? inventoryMessageInput.value.trim() : "";
    const remark = inventoryRemarkInput ? inventoryRemarkInput.value.trim() : "";
    if (result !== "matched" && !message) {
      showInventoryError("请填写异常说明");
      return;
    }
    try {
      const submitBtn = options.triggerBtn || inventoryModalSubmit;
      submitBtn && submitBtn.setAttribute("disabled", "disabled");
      const payload = new FormData();
      payload.append("result", result);
      payload.append("message", message);
      payload.append("remark", remark);
      if (inventoryState.photos.label) {
        payload.append("photo_label", inventoryState.photos.label);
      }
      if (inventoryState.photos.serial) {
        payload.append("photo_serial", inventoryState.photos.serial);
      }
      if (inventoryState.photos.overview) {
        payload.append("photo_overview", inventoryState.photos.overview);
      }
      const { data } = await fetchJSON(`/api/inventory/tasks/${inventoryState.currentTaskId}/complete`, {
        method: "POST",
        body: payload,
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      revokeAllInventoryPhotoURLs();
      resetInventoryScanState();
      if (inventoryModalSuccess) {
        inventoryModalSuccess.textContent = "提交成功";
        inventoryModalSuccess.classList.remove("hidden");
      }
      delete inventoryState.detailCache[inventoryState.currentTaskId];
      await loadWorkflows(workflowPage);
      setTimeout(() => {
        closeInventoryModal();
      }, 600);
    } catch (err) {
      console.error("submitInventoryTask failed", err);
      showInventoryError(err.message || "提交失败，请稍后重试");
    } finally {
      const submitBtn = options.triggerBtn || inventoryModalSubmit;
      submitBtn && submitBtn.removeAttribute("disabled");
    }
  }

  async function showInventoryQR(taskId) {
    const container = qs(`#inventoryQr-${taskId}`);
    if (!container) return;
    try {
      container.classList.remove("hidden");
      const img = container.querySelector("img");
      if (img && !img.src) {
        const { data } = await fetchJSON(`/api/inventory/tasks/${taskId}/qrcode`);
        const payload = (data && data.data) || data || {};
        if (!payload.base64) {
          throw new Error("二维码生成失败");
        }
        img.src = payload.base64.startsWith("data:") ? payload.base64 : `data:image/png;base64,${payload.base64}`;
      }
    } catch (err) {
      console.error("load inventory qr failed", err);
      container.classList.add("hidden");
      modalAlert(err.message || "获取二维码失败").catch(() => {});
    }
  }

  let inventoryScanStream = null;
  let inventoryScanFrameReq = null;
  let inventoryScanCanvas = null;
  let inventoryScanCtx = null;
  let jsQRLoader = null;

  function hasWeComScanner() {
    const hasWx =
      window.wx &&
      (typeof window.wx.scanQRCode === "function" ||
        typeof window.wx.invoke === "function" ||
        typeof window.wx.miniProgram === "object");
    const hasWw = window.ww && typeof window.ww.scanQRCode === "function";
    const ua = navigator.userAgent || "";
    const isWeComUA = /wxwork/i.test(ua) || /wework/i.test(ua);
    const isWorkWeChatDOM = Boolean(document.querySelector("meta[name='wwpid']"));
    return Boolean(hasWx || hasWw || isWeComUA || isWorkWeChatDOM);
  }

  function invokeWeComScan(options) {
    if (!options) return false;
    const normalizedNeedResult = options.needResult ? 1 : 0;
    const normalizedScanType = Array.isArray(options.scanType) && options.scanType.length ? options.scanType : ["qrCode"];
    const baseOptions = {
      ...options,
      needResult: normalizedNeedResult,
      scanType: normalizedScanType,
    };
    const wxScan = window.wx && typeof window.wx.scanQRCode === "function" ? window.wx.scanQRCode.bind(window.wx) : null;
    const wwScan = window.ww && typeof window.ww.scanQRCode === "function" ? window.ww.scanQRCode.bind(window.ww) : null;
    if (wxScan || wwScan) {
      (wxScan || wwScan)(baseOptions);
      return true;
    }
    if (window.wx && typeof window.wx.invoke === "function") {
      const { success, fail, cancel, ...rest } = baseOptions;
      window.wx.invoke(
        "scanQRCode",
        {
          needResult: normalizedNeedResult,
          scanType: normalizedScanType,
          ...rest,
        },
        (res) => {
          const errMsg = res?.err_msg || res?.errMsg || "";
          if (!errMsg || errMsg.indexOf("ok") !== -1) {
            success &&
              success({
                ...res,
                resultStr: res?.resultStr || res?.result || res?.result_str,
              });
            return;
          }
          if (errMsg.indexOf("cancel") !== -1) {
            cancel && cancel(res);
            return;
          }
          fail && fail(res);
        },
      );
      return true;
    }
    return false;
  }

  function ensureJsQRLoaded() {
    if (window.jsQR) return Promise.resolve(true);
    if (jsQRLoader) return jsQRLoader;
    jsQRLoader = new Promise((resolve, reject) => {
      const script = document.createElement("script");
      script.src = "https://unpkg.com/jsqr@1.4.0/dist/jsQR.js";
      script.async = true;
      script.onload = () => {
        return window.jsQR ? resolve(true) : reject(new Error("jsQR 加载失败"));
      };
      script.onerror = (err) => {
        console.error("[inventory] jsQR load error", err);
        reject(new Error("jsQR 加载失败"));
      };
      document.head.appendChild(script);
    });
    return jsQRLoader;
  }

  function extractAssetIdentifierFromCode(code) {
    if (!code) return null;
    const trimmed = String(code).trim();
    if (!trimmed) return null;
    try {
      const url = new URL(trimmed, window.location.origin);
      if (url.pathname && url.pathname.startsWith("/assets/")) {
        const parts = url.pathname.replace("/assets/", "").split("/");
        return decodeURIComponent(parts[0]);
      }
      if (url.searchParams.has("asset_no")) {
        return url.searchParams.get("asset_no");
      }
    } catch {
      // not a valid URL, continue
    }
    return trimmed;
  }

  async function handleAssetScanThroughAPI(identifier) {
    if (!identifier) {
      throw new Error("无法识别资产编号");
    }
    const { data } = await fetchJSON(
      `/api/inventory/check-by-asset?identifier=${encodeURIComponent(identifier)}`,
    );
    const payload = (data && (data.data || data)) || {};
    const asset = payload.asset || {};
    if (!asset || !asset.asset_no) {
      throw new Error("未获取到资产信息");
    }
    if (!payload.owned) {
      const owner =
        asset.responsible_user_name ||
        asset.responsible_user_id ||
        "该资产责任人";
      throw new Error(`该资产由 ${owner} 负责，无法代为盘点`);
    }
    const task = payload.task;
    if (!task || !task.id) {
      throw new Error("未找到与该资产匹配的盘点任务");
    }
    return { task, asset, raw: payload };
  }

  async function startInventoryScan(taskId) {
    if (!taskId) return;
    if (!hasWeComScanner()) {
      const msg = "仅支持在企业微信内扫码，请在企业微信客户端打开本页面";
      if (inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = msg;
        inventoryModalQRStatus.classList.remove("hidden");
      }
      modalAlert(msg);
      return;
    }
    if (inventoryModalQRStatus) {
      inventoryModalQRStatus.textContent = "正在调起企业微信扫一扫，请允许权限...";
      inventoryModalQRStatus.classList.remove("hidden");
    }
    try {
      const configured = await initWeComConfigIfNeeded();
      if (!configured && !(window.wx && (typeof window.wx.scanQRCode === "function" || typeof window.wx.invoke === "function"))) {
        const msg = "当前页面未注入企业微信 JS-SDK，无法调用扫一扫";
        if (inventoryModalQRStatus) {
          inventoryModalQRStatus.textContent = msg;
        }
        modalAlert(msg);
        return;
      }
      const invoked = invokeWeComScan({
        needResult: true,
        scanType: ["qrCode"],
        success: async (res) => {
          let code = res?.resultStr;
          if (!code && res?.result) {
            code = res.result;
          }
          if (inventoryModalQRStatus) {
            inventoryModalQRStatus.textContent = "二维码识别成功，正在校验...";
            inventoryModalQRStatus.classList.remove("hidden");
          }
          await handleInventoryScanResult(taskId, code);
        },
        fail: (err) => {
          console.error("[inventory] WeCom scan fail", err);
          const msg = err?.errMsg || "企业微信扫码失败";
          if (inventoryModalQRStatus) {
            inventoryModalQRStatus.textContent = msg;
            inventoryModalQRStatus.classList.remove("hidden");
          } else {
            modalAlert(msg || "");
          }
        },
        cancel: () => {
          console.warn("[inventory] WeCom scan cancelled by user");
          if (inventoryModalQRStatus) {
            inventoryModalQRStatus.textContent = "已取消企业微信扫码";
            inventoryModalQRStatus.classList.remove("hidden");
          }
        },
      });
      if (!invoked && inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = "企业微信客户端版本过低，无法调起扫一扫";
      }
    } catch (err) {
      console.error("startInventoryScan failed", err);
      const msg = err.message || "扫码调用失败，请稍后重试";
      if (inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = msg;
        inventoryModalQRStatus.classList.remove("hidden");
      }
      modalAlert(msg);
    }
  }

  function stopInventoryScan() {
    if (inventoryScanFrameReq) {
      cancelAnimationFrame(inventoryScanFrameReq);
      inventoryScanFrameReq = null;
    }
    if (inventoryScanStream) {
      inventoryScanStream.getTracks().forEach((t) => t.stop());
      inventoryScanStream = null;
    }
    if (inventoryModalQRVideo) {
      inventoryModalQRVideo.srcObject = null;
      inventoryModalQRVideo.classList.add("hidden");
    }
  }

  async function handleInventoryScanResult(taskId, code) {
    stopInventoryScan();
    try {
      if (!code) throw new Error("未识别到二维码内容");
      let resolvedTaskId = taskId ? Number(taskId) : null;
      let assetInfo = null;
      let fallbackTask = null;

      const assetIdentifier = extractAssetIdentifierFromCode(code);
      if (assetIdentifier) {
        const result = await handleAssetScanThroughAPI(assetIdentifier);
        fallbackTask = result.task;
        assetInfo = result.asset;
        resolvedTaskId = result.task?.id || resolvedTaskId;
      } else {
        try {
          const url = new URL(code, window.location.origin);
          const scannedTaskId = url.searchParams.get("task_id") || url.searchParams.get("id");
          if (scannedTaskId) {
            resolvedTaskId = Number(scannedTaskId);
          }
        } catch {
          // ignore if not URL
        }
      }

      if (!resolvedTaskId) {
        throw new Error("无法识别盘点任务，请确认二维码内容");
      }

      if (
        inventoryState.currentTaskId &&
        String(resolvedTaskId) !== String(inventoryState.currentTaskId)
      ) {
        throw new Error("扫码任务与当前处理的任务不一致，请检查是否扫描正确资产");
      }

      delete inventoryState.detailCache[resolvedTaskId];
      await renderInventoryModalContent(resolvedTaskId, {
        fallbackTask: fallbackTask || getInventoryTaskById(resolvedTaskId),
        asset: assetInfo,
      });

      inventoryState.lastScanTaskId = resolvedTaskId;
      inventoryState.lastScanAsset = assetInfo || null;
      inventoryState.lastScanTimestamp = Date.now();
      inventoryState.scanVerifiedTaskId = resolvedTaskId;

      setInventoryResult("matched");
      if (inventoryModalSuccess) {
        inventoryModalSuccess.textContent = "扫码成功，请核对信息并提交盘点结果";
        inventoryModalSuccess.classList.remove("hidden");
      }
      if (inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = "已识别资产，可继续调整结果并提交";
        inventoryModalQRStatus.classList.remove("hidden");
      }
    } catch (err) {
      console.error("handleInventoryScanResult failed", err);
      resetInventoryScanState();
      if (inventoryModalQRStatus) {
        inventoryModalQRStatus.textContent = err.message || "扫码失败，请重试";
        inventoryModalQRStatus.classList.remove("hidden");
      } else {
        modalAlert(err.message || "扫码失败");
      }
    }
  }

  if (inventoryTaskModal) {
    inventoryTaskModal.addEventListener("click", (event) => {
      if (event.target === inventoryTaskModal) {
        closeInventoryModal();
      }
    });
  }
  if (inventoryModalClose) inventoryModalClose.addEventListener("click", closeInventoryModal);
  if (inventoryModalCancel) inventoryModalCancel.addEventListener("click", closeInventoryModal);
  if (inventoryModalScanBtn) {
    inventoryModalScanBtn.addEventListener("click", (event) => {
      event.preventDefault();
      startInventoryScan(inventoryState.currentTaskId);
    });
  }
  if (inventoryModalMarkMissing) {
    inventoryModalMarkMissing.addEventListener("click", (event) => {
      event.preventDefault();
      setInventoryResult("missing");
      submitInventoryTask({ result: "missing", triggerBtn: inventoryModalMarkMissing });
    });
  }
  if (inventoryModalSubmit) {
    inventoryModalSubmit.addEventListener("click", (event) => {
      event.preventDefault();
      submitInventoryTask({ triggerBtn: inventoryModalSubmit });
    });
  }
  bindInventoryPhotoInput(
    "label",
    inventoryPhotoLabelCameraInput,
    inventoryPhotoLabelPreview,
    inventoryPhotoLabelStatus,
  );
  bindInventoryPhotoInput(
    "label",
    inventoryPhotoLabelAlbumInput,
    inventoryPhotoLabelPreview,
    inventoryPhotoLabelStatus,
  );
  bindInventoryPhotoInput(
    "serial",
    inventoryPhotoSerialCameraInput,
    inventoryPhotoSerialPreview,
    inventoryPhotoSerialStatus,
  );
  bindInventoryPhotoInput(
    "serial",
    inventoryPhotoSerialAlbumInput,
    inventoryPhotoSerialPreview,
    inventoryPhotoSerialStatus,
  );
  bindInventoryPhotoInput(
    "overview",
    inventoryPhotoOverviewCameraInput,
    inventoryPhotoOverviewPreview,
    inventoryPhotoOverviewStatus,
  );
  bindInventoryPhotoInput(
    "overview",
    inventoryPhotoOverviewAlbumInput,
    inventoryPhotoOverviewPreview,
    inventoryPhotoOverviewStatus,
  );
  if (inventoryPhotoLabelChooseBtn) inventoryPhotoLabelChooseBtn.addEventListener("click", () => openInventoryPhotoSourceModal("label"));
  if (inventoryPhotoSerialChooseBtn) inventoryPhotoSerialChooseBtn.addEventListener("click", () => openInventoryPhotoSourceModal("serial"));
  if (inventoryPhotoOverviewChooseBtn) inventoryPhotoOverviewChooseBtn.addEventListener("click", () => openInventoryPhotoSourceModal("overview"));
  if (inventoryPhotoSourceCameraBtn) inventoryPhotoSourceCameraBtn.addEventListener("click", () => {
    const slot = inventoryState.currentPhotoSlot;
    closeInventoryPhotoSourceModal();
    triggerInventoryPhotoInput(slot, "camera");
  });
  if (inventoryPhotoSourceAlbumBtn) inventoryPhotoSourceAlbumBtn.addEventListener("click", () => {
    const slot = inventoryState.currentPhotoSlot;
    closeInventoryPhotoSourceModal();
    triggerInventoryPhotoInput(slot, "album");
  });
  if (inventoryPhotoSourceClose) inventoryPhotoSourceClose.addEventListener("click", closeInventoryPhotoSourceModal);
  if (inventoryPhotoSourceCancelBtn) inventoryPhotoSourceCancelBtn.addEventListener("click", closeInventoryPhotoSourceModal);
  if (inventoryPhotoSourceModal) {
    inventoryPhotoSourceModal.addEventListener("click", (event) => {
      if (event.target === inventoryPhotoSourceModal) closeInventoryPhotoSourceModal();
    });
  }
  if (inventoryResultSelect) {
    inventoryResultSelect.addEventListener("change", () => {
      setInventoryResult(inventoryResultSelect.value);
    });
  }

  // 标签切换
  const tabPending = qs("#tabPending");
  const tabProcessed = qs("#tabProcessed");
  const tabCompleted = qs("#tabCompleted");
  const pendingCountEl = qs("#pendingCount");
  const processedCountEl = qs("#processedCount");
  const completedCountEl = qs("#completedCount");
  const tabEmployeeProcessed = qs("#tabEmployeeProcessed");
  const tabEmployeeCompleted = qs("#tabEmployeeCompleted");
  const stepHeader = qs("#stepHeader");
  const timeHeader = qs("#timeHeader");
  const workflowTotalEl = qs("#workflowTotal");
  const workflowPageSizeSelect = qs("#workflowPageSize");
  const workflowTotalPagesEl = qs("#workflowTotalPages");
  const workflowPrevPageBtn = qs("#workflowPrevPage");
  const workflowNextPageBtn = qs("#workflowNextPage");
  const workflowCurrentPageEl = qs("#workflowCurrentPage");
  const workflowTotalPagesDisplayEl = qs("#workflowTotalPagesDisplay");
  const workflowGotoPageInput = qs("#workflowGotoPage");
  const workflowGotoBtn = qs("#workflowGotoBtn");
  const workflowSearchInput = qs("#workflowSearchInput");
  const workflowSearchBtn = qs("#workflowSearchBtn");
  const workflowSearchClearBtn = qs("#workflowSearchClearBtn");

  const workflowTemplates = {
    pendingRow: document.getElementById("tpl-workflow-row-pending")?.innerHTML || "",
    processedRow: document.getElementById("tpl-workflow-row-processed")?.innerHTML || "",
    completedRow: document.getElementById("tpl-workflow-row-completed")?.innerHTML || "",
    pendingEmpty: document.getElementById("tpl-workflow-empty-pending")?.innerHTML || "",
    processedEmpty: document.getElementById("tpl-workflow-empty-processed")?.innerHTML || "",
    stepsEmpty: document.getElementById("tpl-workflow-steps-empty")?.innerHTML || "",
    stepItem: document.getElementById("tpl-workflow-step-item")?.innerHTML || "",
    detail: document.getElementById("tpl-workflow-detail")?.innerHTML || "",
    assetInfo: document.getElementById("tpl-workflow-asset-info")?.innerHTML || "",
    lastInfo: document.getElementById("tpl-workflow-last-info")?.innerHTML || "",
    actionInventory: document.getElementById("tpl-workflow-action-inventory")?.innerHTML || "",
    actionRepair: document.getElementById("tpl-workflow-action-repair")?.innerHTML || "",
    actionReturn: document.getElementById("tpl-workflow-action-return")?.innerHTML || "",
    actionTransfer: document.getElementById("tpl-workflow-action-transfer")?.innerHTML || "",
    actionDefault: document.getElementById("tpl-workflow-action-default")?.innerHTML || "",
    actionWithdraw: document.getElementById("tpl-workflow-action-withdraw")?.innerHTML || "",
  };

  const workflowPageTemplates = {
    employeeFlowRow: document.getElementById("tpl-employee-flow-row")?.innerHTML || "",
    adminPendingAccept: document.getElementById("tpl-admin-pending-accept-item")?.innerHTML || "",
    adminPendingRepair: document.getElementById("tpl-admin-pending-repair-item")?.innerHTML || "",
    employeeWorkflowRow: document.getElementById("tpl-employee-workflow-row")?.innerHTML || "",
    employeeWorkflowStep: document.getElementById("tpl-employee-workflow-step")?.innerHTML || "",
    employeeWorkflowDetail: document.getElementById("tpl-employee-workflow-detail")?.innerHTML || "",
    employeeTableHead: document.getElementById("tpl-employee-table-head")?.innerHTML || "",
    pendingAcceptItem: document.getElementById("tpl-pending-accept-item")?.innerHTML || "",
  };

  const workflowUrlParams = new URLSearchParams(window.location.search || "");
  const initialWorkflowTab = String(
    workflowUrlParams.get("status") || workflowUrlParams.get("tab") || "",
  )
    .trim()
    .toLowerCase();
  const initialInventoryTaskRaw = String(workflowUrlParams.get("inventory_task_id") || "").trim();
  const parsedInitialInventoryTaskID = parseInt(initialInventoryTaskRaw, 10);
  const initialInventoryTaskID = Number.isNaN(parsedInitialInventoryTaskID)
    ? 0
    : parsedInitialInventoryTaskID;
  const openInventoryParam = String(workflowUrlParams.get("open_inventory") || "")
    .trim()
    .toLowerCase();
  const shouldAutoOpenInventory =
    initialInventoryTaskID > 0 || ["1", "true", "yes", "y"].includes(openInventoryParam);
  let currentTab = ["pending", "processed", "completed"].includes(initialWorkflowTab)
    ? initialWorkflowTab
    : "pending";
  if (initialWorkflowTab === "inventory" || shouldAutoOpenInventory) {
    currentTab = "pending";
  }
  let workflowPage = 1;
  let workflowPageSize = workflowPageSizeSelect ? parseInt(workflowPageSizeSelect.value, 10) || 20 : 20;
  let workflowTotal = 0;
  const initialWorkflowKeyword = String(workflowUrlParams.get("keyword") || "").trim();
  let workflowKeyword = initialWorkflowKeyword || (workflowSearchInput ? String(workflowSearchInput.value || "").trim() : "");
  if (workflowSearchInput && workflowKeyword) {
    workflowSearchInput.value = workflowKeyword;
  }
  let pendingAutoOpenInventoryTaskID = shouldAutoOpenInventory ? initialInventoryTaskID : 0;
  let pendingAutoOpenInventoryRequested = shouldAutoOpenInventory;

  let employeeTab = "processed";

  // 详情弹窗
  const detailModal = qs("#workflowDetailModal");
  const detailModalClose = qs("#detailModalClose");
  const detailModalCloseBtn = qs("#detailModalCloseBtn");
  const detailModalContent = qs("#detailModalContent");
  const detailModalTitle = qs("#detailModalTitle");
  // 工作流维修弹窗
  const workflowRepairModal = qs("#workflowRepairModal");
  const workflowRepairModalClose = qs("#workflowRepairModalClose");
  const workflowRepairModalCancel = qs("#workflowRepairModalCancel");
  const workflowRepairModalSubmit = qs("#workflowRepairModalSubmit");
  const workflowRepairFaultDesc = qs("#workflowRepairFaultDesc");
  const workflowRepairResult = qs("#workflowRepairResult");
  const workflowRepairCPU = qs("#workflowRepairCPU");
  const workflowRepairMemory = qs("#workflowRepairMemory");
  const workflowRepairStorage = qs("#workflowRepairStorage");
  const workflowRepairGPU = qs("#workflowRepairGPU");
  const workflowRepairOther = qs("#workflowRepairOther");
  const workflowRepairCurrentCPU = qs("#workflowRepairCurrentCPU");
  const workflowRepairCurrentMemory = qs("#workflowRepairCurrentMemory");
  const workflowRepairCurrentStorage = qs("#workflowRepairCurrentStorage");
  const workflowRepairCurrentGPU = qs("#workflowRepairCurrentGPU");
  const workflowRepairCurrentOther = qs("#workflowRepairCurrentOther");
  const workflowRepairModalError = qs("#workflowRepairModalError");
  const workflowRepairCategoryTag = qs("#workflowRepairCategoryTag");
  const workflowDelegateModal = qs("#workflowDelegateModal");
  const workflowDelegateModalClose = qs("#workflowDelegateModalClose");
  const workflowDelegateModalCancel = qs("#workflowDelegateModalCancel");
  const workflowDelegateModalSubmit = qs("#workflowDelegateModalSubmit");
  const workflowDelegateUserSelect = qs("#workflowDelegateUserSelect");
  const workflowDelegateComment = qs("#workflowDelegateComment");
  const workflowDelegateModalError = qs("#workflowDelegateModalError");
  let currentDelegateWorkflowId = "";

  // 员工页面：加载待接受资产 + 我的流程(进行中/已完成)
  if (isEmployee && pendingAcceptCard) {
    loadPendingAccept();
    bindEmployeeTabs();
    loadEmployeeWorkflows(employeeTab);
    // 继续向下执行，保证“待处理/已处理/已完成”标签在移动端也可正常切换
  }

  if (canHandleRepairs) {
    // 全系统待确认领用 / 待处理维修将并入待办表格展示
  }

  if (!tableBody) return;

  function getHandleUrl(item) {
    if (item && item.handle_url) {
      return item.handle_url;
    }
    // 报废流程
    if (item.business_type === "scrap") {
      return `/workflow/${item.id}/scrap`;
    }
    // 维修/扩容流程
    if (item.business_type === "repair") {
      return `/workflow/${item.id}/repair`;
    }
    // 归还流程
    if (item.business_type === "return") {
      return `/workflow/${item.id}/return`;
    }
    if (item.business_type === "transfer") {
      return `/workflow/${item.id}/transfer`;
    }
    // 资产领用（员工确认领用）
    if (item.business_type === "asset_receive") {
      return `/workflow/${item.id}/asset-receive`;
    }
    if (item.business_type === "general_apply") {
      return `/workflow/${item.id}/general-apply`;
    }
    if (item.business_type === "general_return") {
      return `/workflow/${item.id}/general-return`;
    }
    if (item.business_type === "general_assign") {
      return `/workflow/${item.id}/general-assign`;
    }
    if (item.business_type === "warranty_expiring") {
      return `/workflow/${item.id}/warranty-expiring`;
    }
    // 采购入库流程按步骤跳转
    const handler = STEP_HANDLE_URL[item.current_step];
    if (handler) {
      return handler(item.id);
    }
    return `/workflow/${item.id}`;
  }

  function getInventoryTaskIDFromWorkflow(item) {
    if (!item || item.business_type !== "inventory") return 0;
    const directTaskID = parseInt(item.business_id, 10);
    if (!Number.isNaN(directTaskID) && directTaskID > 0) {
      return directTaskID;
    }
    const formData = item.form_data || {};
    const fallbackTaskID = parseInt(formData.task_id, 10);
    if (!Number.isNaN(fallbackTaskID) && fallbackTaskID > 0) {
      return fallbackTaskID;
    }
    return 0;
  }

  function tryAutoOpenInventoryTask(workflows) {
    if (
      !pendingAutoOpenInventoryRequested ||
      currentTab !== "pending" ||
      !canInventory ||
      !inventoryTaskModal
    ) {
      return;
    }
    const workflowList = Array.isArray(workflows) ? workflows : [];
    let targetTaskID = pendingAutoOpenInventoryTaskID;
    if (!(targetTaskID > 0)) {
      const firstInventory = workflowList.find((item) => item && item.business_type === "inventory");
      targetTaskID = getInventoryTaskIDFromWorkflow(firstInventory);
    }
    if (!(targetTaskID > 0)) {
      return;
    }
    pendingAutoOpenInventoryRequested = false;
    pendingAutoOpenInventoryTaskID = 0;
    openInventoryModal(targetTaskID, "handle");
  }

  function getBusinessName(type) {
    const map = {
      purchase_entry: "采购入库",
      asset_receive: "资产领用",
      new_purchase: "新购申请",
      repair: "维修申请",
      return: "资产归还",
      transfer: "资产转移",
      general_apply: "通用资产领用",
      general_return: "通用资产退回",
      general_assign: "通用资产分配",
      scrap: "报废流程",
      warranty_expiring: "质保到期",
    };
    return map[type] || type;
  }

  function buildGeneralOrderInfo(formData = {}) {
    const orderNo = formData.order_no || formData.orderNo || "";
    const summary = formData.items_summary || formData.itemsSummary || "";
    const infoParts = [orderNo, summary].filter(Boolean);
    return {
      assetInfo: infoParts.length
        ? renderTemplate(workflowTemplates.assetInfo, {
            text: escapeHTML(infoParts.join(" · ")),
          })
        : "",
      descText: summary || "-",
    };
  }

  function getStepName(step) {
    const map = { 1: "采购申请", 2: "资产接收", 3: "IT分配", 4: "采购报销单", 5: "财务建卡" };
    return map[step] || `步骤${step}`;
  }

  function closeWorkflowDelegateModal() {
    if (!workflowDelegateModal) return;
    workflowDelegateModal.classList.add("hidden");
    workflowDelegateModal.classList.remove("flex");
    currentDelegateWorkflowId = "";
    if (workflowDelegateUserSelect) {
      workflowDelegateUserSelect.innerHTML = '<option value="">请选择转办目标</option>';
      workflowDelegateUserSelect.value = "";
    }
    if (workflowDelegateComment) {
      workflowDelegateComment.value = "";
    }
    if (workflowDelegateModalError) {
      workflowDelegateModalError.textContent = "";
      workflowDelegateModalError.classList.add("hidden");
    }
  }

  async function openWorkflowDelegateModal(workflowId) {
    if (!workflowDelegateModal || !workflowDelegateUserSelect) return;
    currentDelegateWorkflowId = String(workflowId || "").trim();
    if (!currentDelegateWorkflowId) return;
    if (workflowDelegateModalError) {
      workflowDelegateModalError.textContent = "";
      workflowDelegateModalError.classList.add("hidden");
    }
    workflowDelegateUserSelect.innerHTML = '<option value="">加载中...</option>';
    workflowDelegateModal.classList.remove("hidden");
    workflowDelegateModal.classList.add("flex");
    try {
      const { data } = await fetchJSON(`/api/workflow/${encodeURIComponent(currentDelegateWorkflowId)}/delegate-candidates`);
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载转办候选人失败");
      }
      const payload = data.data || {};
      const users = Array.isArray(payload.users) ? payload.users : [];
      workflowDelegateUserSelect.innerHTML = '<option value="">请选择转办目标</option>';
      users.forEach((user) => {
        const rawId =
          user &&
          (user.id_str || user.user_id_str || user.id || user.user_id || "");
        const id = String(rawId || "").trim();
        if (!id) return;
        const name = user.real_name || user.username || `用户${id}`;
        const option = document.createElement("option");
        option.value = id;
        option.textContent = `${name} (${user.username || id})`;
        workflowDelegateUserSelect.appendChild(option);
      });
      if (!users.length && workflowDelegateModalError) {
        workflowDelegateModalError.textContent = "当前步骤暂无可转办人员";
        workflowDelegateModalError.classList.remove("hidden");
      }
    } catch (err) {
      if (workflowDelegateModalError) {
        workflowDelegateModalError.textContent = err.message || "加载转办候选人失败";
        workflowDelegateModalError.classList.remove("hidden");
      }
      workflowDelegateUserSelect.innerHTML = '<option value="">请选择转办目标</option>';
    }
  }

  async function submitWorkflowDelegateModal() {
    if (!currentDelegateWorkflowId || !workflowDelegateUserSelect) return;
    const toUserID = String(workflowDelegateUserSelect.value || "").trim();
    if (!toUserID) {
      if (workflowDelegateModalError) {
        workflowDelegateModalError.textContent = "请选择转办目标";
        workflowDelegateModalError.classList.remove("hidden");
      }
      return;
    }
    const payload = {
      to_user_id: toUserID,
      comment: workflowDelegateComment ? String(workflowDelegateComment.value || "").trim() : "",
    };
    if (workflowDelegateModalSubmit) workflowDelegateModalSubmit.disabled = true;
    try {
      const { data } = await fetchJSON(`/api/workflow/${encodeURIComponent(currentDelegateWorkflowId)}/delegate`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "转办失败");
      }
      modalAlert("转办成功").catch(() => {});
      closeWorkflowDelegateModal();
      await loadWorkflows(workflowPage);
    } catch (err) {
      if (workflowDelegateModalError) {
        workflowDelegateModalError.textContent = err.message || "转办失败";
        workflowDelegateModalError.classList.remove("hidden");
      }
    } finally {
      if (workflowDelegateModalSubmit) workflowDelegateModalSubmit.disabled = false;
    }
  }

  function getStatusName(status) {
    const map = { pending: "处理中", completed: "已完成", rejected: "已拒绝" };
    return map[status] || status;
  }

  function getStatusClass(status) {
    const map = { 
      pending: "bg-yellow-100 text-yellow-800", 
      completed: "bg-green-100 text-green-800", 
      rejected: "bg-red-100 text-red-800" 
    };
    return map[status] || "bg-gray-100 text-gray-800";
  }

  function formatDate(value) {
    if (!value) return "-";
    try {
      return new Intl.DateTimeFormat("zh-CN", {
        year: "numeric",
        month: "2-digit",
        day: "2-digit",
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
      }).format(new Date(value));
    } catch (e) {
      return value;
    }
  }

  function updateBadgeStyle(el, isActive) {
    if (!el) return;
    el.classList.toggle("bg-white/20", isActive);
    el.classList.toggle("text-white", isActive);
    el.classList.toggle("bg-gray-200", !isActive);
    el.classList.toggle("text-gray-700", !isActive);
  }

  function updateTabStyles() {
    if (tabPending) {
      tabPending.className = currentTab === "pending" 
        ? "px-4 py-2 text-sm font-medium rounded-lg bg-blue-600 text-white"
        : "px-4 py-2 text-sm font-medium rounded-lg bg-gray-100 text-gray-600 hover:bg-gray-200";
    }
    if (tabProcessed) {
      tabProcessed.className = currentTab === "processed"
        ? "px-4 py-2 text-sm font-medium rounded-lg bg-blue-600 text-white"
        : "px-4 py-2 text-sm font-medium rounded-lg bg-gray-100 text-gray-600 hover:bg-gray-200";
    }
    if (tabCompleted) {
      tabCompleted.className = currentTab === "completed"
        ? "px-4 py-2 text-sm font-medium rounded-lg bg-blue-600 text-white"
        : "px-4 py-2 text-sm font-medium rounded-lg bg-gray-100 text-gray-600 hover:bg-gray-200";
    }
    updateBadgeStyle(pendingCountEl, currentTab === "pending");
    updateBadgeStyle(processedCountEl, currentTab === "processed");
    updateBadgeStyle(completedCountEl, currentTab === "completed");
    if (stepHeader) stepHeader.textContent = currentTab === "pending" ? "当前步骤" : "状态";
    if (timeHeader) timeHeader.textContent = currentTab === "pending" ? "发起时间" : "更新时间";
  }

  function updateWorkflowPaginationUI() {
    const totalPages = Math.max(1, Math.ceil(workflowTotal / workflowPageSize));
    if (workflowTotalEl) workflowTotalEl.textContent = workflowTotal;
    if (workflowTotalPagesEl) workflowTotalPagesEl.textContent = totalPages;
    if (workflowTotalPagesDisplayEl) workflowTotalPagesDisplayEl.textContent = totalPages;
    if (workflowCurrentPageEl) workflowCurrentPageEl.textContent = workflowPage;
    if (workflowPrevPageBtn) workflowPrevPageBtn.disabled = workflowPage <= 1;
    if (workflowNextPageBtn) workflowNextPageBtn.disabled = workflowPage >= totalPages;
  }

  function getWorkflowKeyword() {
    return String(workflowKeyword || "").trim();
  }

  function buildWorkflowPendingURL(status, page, pageSize) {
    const params = new URLSearchParams({
      status: String(status || "pending"),
      page: String(page || 1),
      page_size: String(pageSize || 20),
    });
    const keyword = getWorkflowKeyword();
    if (keyword) {
      params.set("keyword", keyword);
    }
    return `/api/workflow/pending?${params.toString()}`;
  }

  async function loadPendingStats() {
    if (!pendingCountEl && !processedCountEl && !completedCountEl) return;
    try {
      const { data } = await fetchJSON("/api/workflow/pending-stats");
      if (data && data.code != null && data.code !== 0) {
        throw new Error(data.message || "加载待办统计失败");
      }
      const stats = (data && data.data) || data || {};
      if (pendingCountEl) pendingCountEl.textContent = Number(stats.pending) || 0;
      if (processedCountEl) processedCountEl.textContent = Number(stats.processed) || 0;
      if (completedCountEl) completedCountEl.textContent = Number(stats.completed) || 0;
    } catch (err) {
      console.warn("load pending stats failed", err);
    }
  }

  async function withdrawWorkflow(workflowId, withdrawMode = "") {
    if (!workflowId) return;
    const mode = String(withdrawMode || "").toLowerCase();
    const isRollback = mode === "rollback";
    const confirmMessage = isRollback
      ? "确认撤回本次处理？撤回后流程会回到待处理，可继续处理。"
      : "确认撤回该流程？撤回后流程将结束，需重新发起。";
    const ok = await modalConfirm(confirmMessage, {
      danger: !isRollback,
      confirmText: "撤回",
    });
    if (!ok) return;
    const { data } = await fetchJSON(`/api/workflow/${workflowId}/withdraw`, {
      method: "POST",
      body: JSON.stringify({ comment: "" }),
    });
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "撤回失败");
    }
    modalAlert(isRollback ? "流程已撤回到待处理，可继续处理" : "流程已撤回，需重新发起").catch(() => {});
    currentTab = isRollback ? "pending" : "completed";
    workflowPage = 1;
    updateTabStyles();
    await loadWorkflows(workflowPage);
  }

  async function loadWorkflows(page = workflowPage) {
    workflowPage = page;
    const totalPages = Math.max(1, Math.ceil(workflowTotal / workflowPageSize));
    if (page < 1) workflowPage = 1;
    if (page > totalPages) workflowPage = totalPages;

    await loadPendingStats();

    // 已完成tab：同时加载工作流和资产流转记录
    if (currentTab === "completed") {
      await loadCompletedWithAssetFlows(workflowPage);
      return;
    }
    
    const workflowRes = await fetchJSON(buildWorkflowPendingURL(currentTab, workflowPage, workflowPageSize));
    const data = workflowRes.data || workflowRes;
    const workflows = (data && data.data) || [];
    workflowTotal = (data && data.total) || 0;
    updateWorkflowPaginationUI();
    
    if (currentTab === "pending") {
      const workflowRows = workflows
        .map((item) => {
          const initiator = (item.initiator && item.initiator.real_name) || "-";
          let businessName = item.business_name || getBusinessName(item.business_type);
          if (item.business_type === "repair") {
            const cat = (item.form_data && item.form_data.request_category) || item.request_category || "";
            businessName = cat === "upgrade" ? "资产扩容" : "资产维修";
          }
          const stepName = item.step_name || getStepName(item.current_step);
          const nextHandler = item.next_handler || "-";
          const flowNo = item.id || "-";
          const formData = item.form_data || {};
          const remark = formData.description || formData.remark || formData.fault_description || "";
          let assetInfo = "";
          let descText = remark || "-";
          if (item.business_type === "general_apply" || item.business_type === "general_return") {
            const generalInfo = buildGeneralOrderInfo(formData);
            assetInfo = generalInfo.assetInfo;
            descText = generalInfo.descText || descText;
          } else {
            const assetNo = formData.asset_no || formData.assetNo || "";
            const assetName = formData.asset_name || formData.assetName || "";
            const assetInfoParts = [assetNo, assetName].filter(Boolean);
            if (remark) assetInfoParts.push(remark);
            assetInfo = assetInfoParts.length
              ? renderTemplate(workflowTemplates.assetInfo, {
                  text: escapeHTML(assetInfoParts.join(" · ")),
                })
              : "";
          }
          const steps = Array.isArray(item.steps) ? item.steps : [];
          const lastStep = steps.length ? steps[steps.length - 1] : null;
          const actionNameMap = { approve: "通过", reject: "拒绝", submit: "提交", withdraw: "撤回", delegate: "转办" };
          const lastAction = lastStep && lastStep.action ? (actionNameMap[lastStep.action] || lastStep.action) : "-";
          const lastHandler = lastStep && lastStep.handler ? (lastStep.handler.real_name || lastStep.handler.username || "-") : "-";
          const lastTime = lastStep && lastStep.handled_at ? formatDate(lastStep.handled_at) : "-";
          const lastInfo = lastStep
            ? renderTemplate(workflowTemplates.lastInfo, {
                action: escapeHTML(lastAction),
                handler: escapeHTML(lastHandler),
                time: escapeHTML(lastTime),
              })
            : "-";
          const isInventory = item.business_type === "inventory";
          let actionBtn;
          if (isInventory) {
            const taskID = item.business_id || "";
            actionBtn = renderTemplate(workflowTemplates.actionInventory, {
              taskId: escapeHTML(taskID),
            });
          } else {
            actionBtn = renderTemplate(workflowTemplates.actionDefault, {
              href: escapeHTML(getHandleUrl(item)),
            });
          }
          if (item.can_delegate === true) {
            actionBtn += ` <button data-open-workflow-delegate="${escapeHTML(item.id)}" class="px-3 py-1 border border-emerald-200 text-emerald-700 rounded hover:bg-emerald-50">转办</button>`;
          }
          return renderTemplate(workflowTemplates.pendingRow, {
            flowNo: escapeHTML(flowNo),
            assetInfo,
            businessName: escapeHTML(businessName),
            descText: escapeHTML(descText),
            stepName: escapeHTML(stepName),
            nextHandler: escapeHTML(nextHandler),
            initiator: escapeHTML(initiator),
            createdAt: escapeHTML(formatDate(item.created_at)),
            lastInfo,
            actionBtn,
          });
        })
        .join("");

      if (!workflowRows) {
        tableBody.innerHTML = renderTemplate(workflowTemplates.pendingEmpty);
      } else {
        tableBody.innerHTML = workflowRows;
      }
      
      // 绑定盘点任务按钮
      tableBody.querySelectorAll("[data-open-inventory-task]").forEach(btn => {
        btn.addEventListener("click", () => {
          const taskID = btn.dataset.openInventoryTask;
          if (taskID && inventoryTaskModal) {
            openInventoryModal(parseInt(taskID, 10), "handle");
          }
        });
      });
      tryAutoOpenInventoryTask(workflows);
    } else {
      tableBody.innerHTML = workflows
        .map((item) => {
          const initiator = (item.initiator && item.initiator.real_name) || "-";
          const businessName = item.business_name || getBusinessName(item.business_type);
          const flowNo = item.id || "-";
          const formData = item.form_data || {};
          const remark = formData.items_summary || formData.itemsSummary || formData.remark || formData.fault_description || "";
          const nextHandler = item.next_handler || "-";
          const actionNameMap = { approve: "通过", reject: "拒绝", submit: "提交", withdraw: "撤回", delegate: "转办" };
          const steps = Array.isArray(item.steps) ? item.steps : [];
          const lastStep = steps.length ? steps[steps.length - 1] : null;
          const lastAction = actionNameMap[item.last_action] || item.last_action || (lastStep && (actionNameMap[lastStep.action] || lastStep.action)) || "-";
          const lastHandler = item.last_handler || (lastStep && lastStep.handler && (lastStep.handler.real_name || lastStep.handler.username)) || "-";
          const lastTime = item.last_handled_at
            ? formatDate(item.last_handled_at)
            : lastStep && lastStep.handled_at
            ? formatDate(lastStep.handled_at)
            : (item.updated_at && formatDate(item.updated_at)) || "-";
          const fallbackComment = item.last_comment || (lastStep && lastStep.comment) || "";
          const lastComment = fallbackComment ? ` · 备注：${escapeHTML(fallbackComment)}` : "";
          const lastInfo = lastStep
            ? renderTemplate(workflowTemplates.lastInfo, {
                action: escapeHTML(lastAction),
                handler: escapeHTML(lastHandler),
                time: `${escapeHTML(lastTime)}${lastComment}`,
              })
            : "-";
          const canWithdraw = item.can_withdraw === true;
          const withdrawMode = typeof item.withdraw_mode === "string" ? item.withdraw_mode : "";
          const withdrawBtn = canWithdraw
            ? renderTemplate(workflowTemplates.actionWithdraw, {
                workflowId: escapeHTML(item.id),
                withdrawMode: escapeHTML(withdrawMode),
              })
            : "";
          return renderTemplate(workflowTemplates.processedRow, {
            flowNo: escapeHTML(flowNo),
            businessName: escapeHTML(businessName),
            remark: escapeHTML(remark || "-"),
            statusClass: getStatusClass(item.status),
            statusName: escapeHTML(getStatusName(item.status)),
            nextHandler: escapeHTML(nextHandler),
            initiator: escapeHTML(initiator),
            updatedAt: escapeHTML(formatDate(item.updated_at)),
            lastInfo,
            id: item.id,
            withdrawBtn,
          });
        })
        .join("") || renderTemplate(workflowTemplates.processedEmpty);

      // 绑定查看详情按钮
      tableBody.querySelectorAll("[data-view-detail]").forEach(btn => {
        btn.addEventListener("click", () => showWorkflowDetail(btn.dataset.viewDetail));
      });
      tableBody.querySelectorAll("[data-withdraw-workflow]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          if (btn.disabled) return;
          btn.disabled = true;
          try {
            await withdrawWorkflow(btn.dataset.withdrawWorkflow, btn.dataset.withdrawMode || "");
          } catch (err) {
            console.error("withdraw workflow failed", err);
            modalAlert(err.message || "撤回失败，请稍后重试").catch(() => {});
          } finally {
            btn.disabled = false;
          }
        });
      });
    }
  }

  // 加载已完成tab：工作流 + 资产流转记录
  async function loadCompletedWithAssetFlows(page = workflowPage) {
    workflowPage = page;
    const { data: workflowData } = await fetchJSON(buildWorkflowPendingURL("completed", workflowPage, workflowPageSize));
    const workflows = (workflowData && workflowData.data) || [];
    workflowTotal = (workflowData && workflowData.total) || 0;
    updateWorkflowPaginationUI();
    
    if (!workflows.length) {
      tableBody.innerHTML = renderTemplate(workflowTemplates.pendingEmpty);
      return;
    }
    
    tableBody.innerHTML = workflows
      .map((item) => {
        const initiator = (item.initiator && item.initiator.real_name) || "-";
        const flowNo = item.id || "-";
        const formData = item.form_data || {};
        const remark = formData.description || formData.remark || formData.fault_description || "";
        let assetInfo = "";
        if (item.business_type === "general_apply" || item.business_type === "general_return") {
          assetInfo = buildGeneralOrderInfo(formData).assetInfo;
        } else {
          const assetNo = formData.asset_no || formData.assetNo || "";
          const assetName = formData.asset_name || formData.assetName || "";
          const assetInfoParts = [assetNo, assetName].filter(Boolean);
          if (remark) {
            assetInfoParts.push(remark);
          }
          assetInfo = assetInfoParts.length
            ? renderTemplate(workflowTemplates.assetInfo, {
                text: escapeHTML(assetInfoParts.join(" · ")),
              })
            : "";
        }
        const steps = Array.isArray(item.steps) ? item.steps : [];
        const lastStep = steps.length ? steps[steps.length - 1] : null;
        const actionNameMap = { approve: "通过", reject: "拒绝", submit: "提交", withdraw: "撤回", delegate: "转办" };
        const lastAction = lastStep && lastStep.action ? (actionNameMap[lastStep.action] || lastStep.action) : "-";
        const lastHandler = lastStep && lastStep.handler ? (lastStep.handler.real_name || lastStep.handler.username || "-") : "-";
        const lastTime = lastStep && lastStep.handled_at ? formatDate(lastStep.handled_at) : "-";
        const lastInfo = lastStep
          ? renderTemplate(workflowTemplates.lastInfo, {
              action: escapeHTML(lastAction),
              handler: escapeHTML(lastHandler),
              time: escapeHTML(lastTime),
            })
          : "-";
        return renderTemplate(workflowTemplates.completedRow, {
          flowNo: escapeHTML(flowNo),
          assetInfo,
          businessName: escapeHTML(getBusinessName(item.business_type)),
          remark: escapeHTML(remark || "-"),
          statusClass: getStatusClass(item.status),
          statusName: escapeHTML(getStatusName(item.status)),
          initiator: escapeHTML(initiator),
          updatedAt: escapeHTML(formatDate(item.updated_at)),
          lastInfo,
          id: item.id,
        });
      })
      .join("");
    
    tableBody.querySelectorAll("[data-view-detail]").forEach((btn) => {
      btn.addEventListener("click", () => showWorkflowDetail(btn.dataset.viewDetail));
    });
  }

  async function showWorkflowDetail(workflowId) {
    if (!detailModal || !detailModalContent) return;
    detailModal.classList.remove("hidden");
    detailModal.classList.add("flex");
    const tplLoading = document.getElementById("tpl-workflow-detail-loading")?.innerHTML;
    detailModalContent.innerHTML = tplLoading || '<div class="text-center text-gray-400 py-8">加载中...</div>';
    
    try {
      const { ok, data } = await fetchJSON(`/api/workflow/${workflowId}/detail`);
      if (!ok || !data || data.code !== 0) {
        throw new Error((data && data.message) || "加载流程详情失败");
      }
      const result = data && data.data && typeof data.data === "object" ? data.data : {};
      const workflow = result.workflow && typeof result.workflow === "object" ? result.workflow : {};
      const steps = Array.isArray(result.steps) ? result.steps.filter((step) => step && typeof step === "object") : [];
      
      const flowNo = workflow.id || workflowId;
      if (detailModalTitle) {
        detailModalTitle.textContent = `流程 #${flowNo} - ${getBusinessName(workflow.business_type)}`;
      }
      
      const stepsHtml = steps.length
        ? steps
            .map((step) => {
              const actionClassMap = {
                approve: "bg-green-100 text-green-700",
                reject: "bg-red-100 text-red-700",
                withdraw: "bg-amber-100 text-amber-700",
              };
              const actionClass = actionClassMap[step.action] || "bg-gray-100 text-gray-500";
              return renderTemplate(workflowTemplates.stepItem, {
                stepNo: escapeHTML(step.step_no),
                stepName: escapeHTML(step.step_name || `步骤${step.step_no}`),
                actionClass: step.action ? actionClass : "bg-gray-100 text-gray-500",
                actionName: step.action_name ? escapeHTML(step.action_name) : "",
                roleName: escapeHTML(step.role_name || getRoleLabel(step.role) || "-"),
                handler: escapeHTML(step.handler_name || "-"),
                handledAt: step.handled_at ? escapeHTML(formatDate(step.handled_at)) : "",
                comment: step.comment ? escapeHTML(step.comment) : "",
              });
            })
            .join("")
        : renderTemplate(workflowTemplates.stepsEmpty);

      const nextStepName = result.next_step_name || "";
      const nextHandler = result.next_handler_name || "";
      let formSectionsHtml = "";
      try {
        formSectionsHtml = buildWorkflowFormSections(workflow);
      } catch (renderErr) {
        console.error("buildWorkflowFormSections failed", renderErr, workflow);
      }
      if (!String(formSectionsHtml || "").trim()) {
        formSectionsHtml = '<div class="rounded-lg border border-dashed border-gray-200 bg-gray-50 px-3 py-2 text-xs text-gray-500">暂无流程表单信息</div>';
      }
      const batchWorkflows = Array.isArray(result.batch_workflows) ? result.batch_workflows : [];
      let batchWorkflowsHtml = "";
      if (batchWorkflows.length > 0) {
        const rows = batchWorkflows.map((item) => {
          const bwStatus = (item.status === "approved" || item.status === "completed") ? "completed" : item.status;
          const bwStatusClass = getStatusClass(item.status);
          const bwStatusName = getStatusName(item.status);
          const bwStepName = item.current_step ? getStepName(item.current_step) : "-";
          const bwBusinessName = getBusinessName(item.business_type);
          const bwInitiator = (item.initiator && item.initiator.real_name) || "-";
          return '<tr class="hover:bg-gray-50">' +
            '<td class="px-3 py-2 text-sm"><a href="/workflow/' + escapeHTML(item.id) + '/detail" class="text-blue-600 hover:underline">' + escapeHTML(item.id) + '</a></td>' +
            '<td class="px-3 py-2 text-sm text-gray-700">' + escapeHTML(bwBusinessName) + '</td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(bwStepName) + '</td>' +
            '<td class="px-3 py-2"><span class="px-2 py-0.5 text-xs rounded-full ' + bwStatusClass + '">' + escapeHTML(bwStatusName) + '</span></td>' +
            '<td class="px-3 py-2 text-sm text-gray-500">' + escapeHTML(bwInitiator) + '</td>' +
            '</tr>';
        }).join("");
        batchWorkflowsHtml = '<div class="overflow-x-auto rounded-lg border border-gray-200"><table class="w-full text-left">' +
          '<thead class="bg-gray-50 text-xs text-gray-500"><tr>' +
          '<th class="px-3 py-2 font-medium">流程编号</th>' +
          '<th class="px-3 py-2 font-medium">业务类型</th>' +
          '<th class="px-3 py-2 font-medium">当前步骤</th>' +
          '<th class="px-3 py-2 font-medium">状态</th>' +
          '<th class="px-3 py-2 font-medium">发起人</th>' +
          '</tr></thead><tbody>' + rows + '</tbody></table></div>';
      }
      detailModalContent.innerHTML = renderTemplate(workflowTemplates.detail, {
        statusClass: getStatusClass(workflow.status),
        statusName: escapeHTML(getStatusName(workflow.status)),
        initiator: escapeHTML((workflow.initiator && workflow.initiator.real_name) || "-"),
        createdAt: escapeHTML(formatDate(workflow.created_at)),
        updatedAt: escapeHTML(formatDate(workflow.updated_at)),
        nextStepName: escapeHTML(nextStepName),
        nextHandler: escapeHTML(nextHandler),
        formSectionsHtml,
        stepsHtml,
        stepsCount: steps.length,
        batchWorkflowsHtml,
      }) || (document.getElementById("tpl-workflow-detail-error")?.innerHTML || '<div class="text-center text-red-500 py-8">加载失败</div>');
    } catch (e) {
      console.error("showWorkflowDetail failed", e, { workflowId });
      const tplError = document.getElementById("tpl-workflow-detail-error")?.innerHTML;
      detailModalContent.innerHTML = tplError || '<div class="text-center text-red-500 py-8">加载失败</div>';
    }
  }

  function closeDetailModal() {
    if (!detailModal) return;
    detailModal.classList.add("hidden");
    detailModal.classList.remove("flex");
  }

  // 工作流维修弹窗
  let currentWorkflowRepairId = "";
  let currentWorkflowRepairSpecBaseline = {
    cpu: "",
    memory: "",
    storage: "",
    gpu: "",
    other: "",
  };
  function addModalSpecRow(container, placeholder = "") {
    if (!container) return;
    container.insertAdjacentHTML(
      "beforeend",
      `<div class="flex items-center gap-2" data-spec-row="true">
        <input type="text" class="flex-1 form-input" data-spec-input placeholder="${escapeHTML(placeholder)}" />
        <button type="button" class="px-2 py-1 text-gray-500 hover:text-red-600" data-spec-remove="1">✕</button>
      </div>`
    );
    updateModalSpecRemoveState(container);
  }

  function updateModalSpecRemoveState(container) {
    if (!container) return;
    const rows = container.querySelectorAll("[data-spec-row]");
    rows.forEach((row) => {
      const btn = row.querySelector("[data-spec-remove]");
      if (btn) btn.disabled = rows.length <= 1;
    });
  }

  function bindWorkflowRepairSpecDelegation() {
    if (!workflowRepairModal || workflowRepairModal.dataset.specDelegation === "1") return;
    workflowRepairModal.dataset.specDelegation = "1";
    workflowRepairModal.addEventListener("click", (event) => {
      const addBtn = event.target.closest("[data-spec-add]");
      if (addBtn) {
        event.preventDefault();
        const field = addBtn.dataset.specAdd;
        const container = workflowRepairModal.querySelector(`[data-spec-list="${field}"]`);
        const placeholder = SPEC_PLACEHOLDERS[field] || "";
        addModalSpecRow(container, placeholder);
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
          if (input) input.value = "";
          return;
        }
        removeBtn.closest("[data-spec-row]")?.remove();
        updateModalSpecRemoveState(container);
      }
    });
  }

  function collectModalSpecValues(field) {
    const container = workflowRepairModal.querySelector(`[data-spec-list="${field}"]`);
    if (!container) return { values: [], valid: true };
    const optional = container.dataset.specOptional === "1";
    const inputs = container.querySelectorAll("input[data-spec-input]");
    const values = [];
    let valid = true;
    inputs.forEach((input) => {
      const value = (input.value || "").trim();
      if (!value && !optional) {
        valid = false;
        input.classList.add("border-red-400", "ring-1", "ring-red-200");
      } else {
        input.classList.remove("border-red-400", "ring-1", "ring-red-200");
      }
      if (value) values.push(value);
    });
    if (!values.length && !optional) valid = false;
    return { values, valid };
  }

  function splitSpecValues(raw) {
    if (Array.isArray(raw)) {
      return raw.map((item) => String(item || "").trim()).filter(Boolean);
    }
    const text = String(raw || "").trim();
    if (!text) return [];
    if (text.includes("+")) {
      return text.split("+").map((item) => item.trim()).filter(Boolean);
    }
    return [text];
  }

  function normalizeSpecValue(raw) {
    return splitSpecValues(raw).join("+");
  }

  function setCurrentSpecText(el, value) {
    if (!el) return;
    const text = String(value || "").trim();
    el.textContent = text || "-";
  }

  function setModalSpecFieldRows(field, rawValue) {
    const container = workflowRepairModal.querySelector(`[data-spec-list="${field}"]`);
    if (!container) return;
    const values = splitSpecValues(rawValue);
    container.innerHTML = "";
    const rows = values.length ? values : [""];
    rows.forEach((value) => {
      addModalSpecRow(container, SPEC_PLACEHOLDERS[field] || "");
      const row = container.querySelector("[data-spec-row]:last-child");
      const input = row && row.querySelector("input[data-spec-input]");
      if (input) input.value = value;
    });
    updateModalSpecRemoveState(container);
  }

  async function openWorkflowRepairModal(workflowId) {
    if (!workflowId || !workflowRepairModal) return;
    currentWorkflowRepairId = workflowId;
    if (workflowRepairResult) workflowRepairResult.value = "";
    if (workflowRepairCPU) workflowRepairCPU.value = "";
    // 清空并保留一行内存/存储
    ["memory", "storage"].forEach((field) => {
      const container = workflowRepairModal.querySelector(`[data-spec-list="${field}"]`);
      if (container) {
        container.innerHTML = "";
        addModalSpecRow(container, SPEC_PLACEHOLDERS[field] || "");
      }
    });
    if (workflowRepairGPU) workflowRepairGPU.value = "";
    if (workflowRepairOther) workflowRepairOther.value = "";
    currentWorkflowRepairSpecBaseline = {
      cpu: "",
      memory: "",
      storage: "",
      gpu: "",
      other: "",
    };
    setCurrentSpecText(workflowRepairCurrentCPU, "");
    setCurrentSpecText(workflowRepairCurrentMemory, "");
    setCurrentSpecText(workflowRepairCurrentStorage, "");
    setCurrentSpecText(workflowRepairCurrentGPU, "");
    setCurrentSpecText(workflowRepairCurrentOther, "");
    if (workflowRepairModalError) {
      workflowRepairModalError.textContent = "";
      workflowRepairModalError.classList.add("hidden");
    }

    try {
      const { data: workflowResp } = await fetchJSON(`/api/workflow/${encodeURIComponent(String(workflowId))}`);
      const workflowData = workflowResp && workflowResp.code === 0 ? workflowResp.data : null;
      if (!workflowData || typeof workflowData !== "object") {
        throw new Error((workflowResp && workflowResp.message) || "加载流程数据失败");
      }
      const formData = (workflowData && workflowData.form_data && typeof workflowData.form_data === "object")
        ? workflowData.form_data
        : {};
      const desc = (formData && formData.fault_description) || "-";
      const category = (formData && formData.request_category) || "repair";
      if (workflowRepairFaultDesc) workflowRepairFaultDesc.textContent = String(desc || "-");
      if (workflowRepairCategoryTag) {
        workflowRepairCategoryTag.textContent = category === "upgrade" ? "扩容" : "维修";
        workflowRepairCategoryTag.className =
          category === "upgrade"
            ? "px-2 py-1 text-xs rounded-full bg-emerald-100 text-emerald-700"
            : "px-2 py-1 text-xs rounded-full bg-blue-100 text-blue-700";
      }

      const normalizeIdentifier = (value) => {
        if (value == null) return "";
        if (typeof value === "number") {
          if (!Number.isFinite(value) || !Number.isSafeInteger(value)) return "";
          return String(value);
        }
        return String(value).trim();
      };
      const workflowIdText = String(workflowId || "").trim();
      const workflowDataIDText = normalizeIdentifier(workflowData.id || workflowData.ID);
      const isWorkflowIdentifier = (value) => {
        const text = String(value || "").trim();
        if (!text) return false;
        return text === workflowIdText || (workflowDataIDText && text === workflowDataIDText);
      };
      const candidateAssetNo = normalizeIdentifier(formData.asset_no || formData.assetNo);
      const candidateBusinessID = normalizeIdentifier(workflowData.business_id || workflowData.businessId);
      const candidateAssetID = normalizeIdentifier(formData.asset_id || formData.assetId);

      const tryIdentifiers = [];
      if (candidateAssetNo && !isWorkflowIdentifier(candidateAssetNo)) {
        tryIdentifiers.push(candidateAssetNo);
      }
      if (candidateBusinessID && !isWorkflowIdentifier(candidateBusinessID)) {
        tryIdentifiers.push(candidateBusinessID);
      } else if (candidateAssetID && !isWorkflowIdentifier(candidateAssetID)) {
        // 仅在 business_id 缺失时才回退到 form_data.asset_id，避免错误ID导致404噪声
        tryIdentifiers.push(candidateAssetID);
      }

      let asset = null;
      const seenIdentifiers = new Set();
      for (const identifier of tryIdentifiers) {
        const key = String(identifier || "").trim();
        if (!key || seenIdentifiers.has(key)) continue;
        seenIdentifiers.add(key);
        const { ok, data: assetResp } = await fetchJSON(`/api/assets/${encodeURIComponent(key)}`);
        if (!ok || !assetResp || assetResp.code !== 0 || !assetResp.data) {
          continue;
        }
        asset = assetResp.data;
        break;
      }

      if (asset) {
        const specs = (asset && asset.specifications && typeof asset.specifications === "object")
          ? asset.specifications
          : {};

        const currentCPU = (asset && asset.cpu) || specs.cpu || "";
        const currentMemory = (asset && asset.memory) || specs.memory || "";
        const currentStorage = (asset && asset.storage) || specs.storage || "";
        const currentGPU = (asset && asset.gpu) || specs.gpu || "";
        const currentOther = (asset && asset.other) || specs.other || "";

        currentWorkflowRepairSpecBaseline = {
          cpu: String(currentCPU || "").trim(),
          memory: normalizeSpecValue(currentMemory),
          storage: normalizeSpecValue(currentStorage),
          gpu: String(currentGPU || "").trim(),
          other: String(currentOther || "").trim(),
        };

        setCurrentSpecText(workflowRepairCurrentCPU, currentCPU);
        setCurrentSpecText(workflowRepairCurrentMemory, currentMemory);
        setCurrentSpecText(workflowRepairCurrentStorage, currentStorage);
        setCurrentSpecText(workflowRepairCurrentGPU, currentGPU);
        setCurrentSpecText(workflowRepairCurrentOther, currentOther);

        if (workflowRepairCPU) workflowRepairCPU.value = currentCPU;
        if (workflowRepairGPU) workflowRepairGPU.value = currentGPU;
        if (workflowRepairOther) workflowRepairOther.value = currentOther;
        setModalSpecFieldRows("memory", currentMemory);
        setModalSpecFieldRows("storage", currentStorage);
      } else {
        throw new Error("资产不存在");
      }
    } catch (e) {
      console.error("load workflow repair form failed", e);
      if (workflowRepairModalError) {
        workflowRepairModalError.textContent = "加载失败，请稍后重试";
        workflowRepairModalError.classList.remove("hidden");
      }
    }

    workflowRepairModal.classList.remove("hidden");
    workflowRepairModal.classList.add("flex");
  }

  function closeWorkflowRepairModal() {
    if (!workflowRepairModal) return;
    workflowRepairModal.classList.add("hidden");
    workflowRepairModal.classList.remove("flex");
    currentWorkflowRepairId = "";
  }

  async function submitWorkflowRepairModal() {
    if (!currentWorkflowRepairId) return;
    if (workflowRepairModalError) {
      workflowRepairModalError.textContent = "";
      workflowRepairModalError.classList.add("hidden");
    }
    const handleResult = workflowRepairResult ? workflowRepairResult.value.trim() : "";
    const payload = {
      action: "approve",
      comment: handleResult,
      form_data: {
        handle_result: handleResult,
      },
    };

    const nextCPU = workflowRepairCPU ? workflowRepairCPU.value.trim() : "";
    const nextGPU = workflowRepairGPU ? workflowRepairGPU.value.trim() : "";
    const nextOther = workflowRepairOther ? workflowRepairOther.value.trim() : "";

    // 多条内存/存储
    const memoryValues = collectModalSpecValues("memory");
    const storageValues = collectModalSpecValues("storage");
    const memoryList = memoryValues ? memoryValues.values : [];
    const storageList = storageValues ? storageValues.values : [];
    const memoryStr = memoryList.length
      ? memoryList.join("+")
      : workflowRepairMemory
      ? workflowRepairMemory.value.trim()
      : "";
    const storageStr = storageList.length
      ? storageList.join("+")
      : workflowRepairStorage
      ? workflowRepairStorage.value.trim()
      : "";

    if (nextCPU !== (currentWorkflowRepairSpecBaseline.cpu || "")) {
      payload.form_data.update_cpu = nextCPU;
    }
    if (nextGPU !== (currentWorkflowRepairSpecBaseline.gpu || "")) {
      payload.form_data.update_gpu = nextGPU;
    }
    if (nextOther !== (currentWorkflowRepairSpecBaseline.other || "")) {
      payload.form_data.update_other = nextOther;
    }

    const normalizedMemory = normalizeSpecValue(memoryStr);
    const normalizedStorage = normalizeSpecValue(storageStr);
    if (normalizedMemory !== (currentWorkflowRepairSpecBaseline.memory || "")) {
      payload.form_data.update_memory = normalizedMemory;
      if (memoryList && memoryList.length) payload.form_data.update_memory_list = memoryList;
    }
    if (normalizedStorage !== (currentWorkflowRepairSpecBaseline.storage || "")) {
      payload.form_data.update_storage = normalizedStorage;
      if (storageList && storageList.length) payload.form_data.update_storage_list = storageList;
    }
    if (workflowRepairModalSubmit) workflowRepairModalSubmit.disabled = true;
    try {
      const { data } = await fetchJSON(`/api/workflow/${currentWorkflowRepairId}/handle`, {
        method: "POST",
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "提交失败");
      }
      // 不阻塞关闭，避免弹窗遮挡导致一直显示处理中
      modalAlert("维修处理完成！").catch(() => {});
      closeWorkflowRepairModal();
      loadWorkflows(workflowPage);
    } catch (err) {
      console.error("submit workflow repair failed", err);
      if (workflowRepairModalError) {
        workflowRepairModalError.textContent = err.message || "提交失败";
        workflowRepairModalError.classList.remove("hidden");
      }
    } finally {
      if (workflowRepairModalSubmit) workflowRepairModalSubmit.disabled = false;
    }
  }

  // 绑定维修弹窗交互
  if (workflowRepairModalClose) workflowRepairModalClose.addEventListener("click", closeWorkflowRepairModal);
  if (workflowRepairModalCancel) workflowRepairModalCancel.addEventListener("click", closeWorkflowRepairModal);
  if (workflowRepairModal) {
    workflowRepairModal.addEventListener("click", (e) => {
      if (e.target === workflowRepairModal) closeWorkflowRepairModal();
    });
  }
  bindWorkflowRepairSpecDelegation();
  if (workflowRepairModalSubmit) workflowRepairModalSubmit.addEventListener("click", (e) => {
    e.preventDefault();
    submitWorkflowRepairModal();
  });

  // 绑定标签切换
  if (tabPending) {
    tabPending.addEventListener("click", () => {
      currentTab = "pending";
      workflowPage = 1;
      updateTabStyles();
      loadWorkflows(workflowPage);
    });
  }
  if (tabProcessed) {
    tabProcessed.addEventListener("click", () => {
      currentTab = "processed";
      workflowPage = 1;
      updateTabStyles();
      loadWorkflows(workflowPage);
    });
  }
  if (tabCompleted) {
    tabCompleted.addEventListener("click", () => {
      currentTab = "completed";
      workflowPage = 1;
      updateTabStyles();
      loadWorkflows(workflowPage);
    });
  }
  // 工作流表格：在待办页内弹窗处理维修/扩容
  if (tableBody) {
    tableBody.addEventListener("click", (e) => {
      const repairBtn = e.target.closest("[data-open-workflow-repair]");
      if (repairBtn) {
        const workflowId = repairBtn.getAttribute("data-open-workflow-repair");
        if (workflowId) openWorkflowRepairModal(workflowId);
      }
      const returnBtn = e.target.closest("[data-open-workflow-return]");
      if (returnBtn) {
        const workflowId = returnBtn.getAttribute("data-open-workflow-return");
        if (workflowId) openWorkflowReturnModal(workflowId);
      }
      const transferBtn = e.target.closest("[data-open-workflow-transfer]");
      if (transferBtn) {
        const workflowId = transferBtn.getAttribute("data-open-workflow-transfer");
        if (workflowId) openWorkflowTransferModal(workflowId);
      }
      const delegateBtn = e.target.closest("[data-open-workflow-delegate]");
      if (delegateBtn) {
        const workflowId = delegateBtn.getAttribute("data-open-workflow-delegate");
        if (workflowId) openWorkflowDelegateModal(workflowId);
      }
    });
  }

  if (workflowDelegateModalClose) workflowDelegateModalClose.addEventListener("click", closeWorkflowDelegateModal);
  if (workflowDelegateModalCancel) workflowDelegateModalCancel.addEventListener("click", closeWorkflowDelegateModal);
  if (workflowDelegateModal) {
    workflowDelegateModal.addEventListener("click", (e) => {
      if (e.target === workflowDelegateModal) closeWorkflowDelegateModal();
    });
  }
  if (workflowDelegateModalSubmit) {
    workflowDelegateModalSubmit.addEventListener("click", (e) => {
      e.preventDefault();
      submitWorkflowDelegateModal();
    });
  }

  // 工作流表格事件委托：处理维修/扩容快速受理
  if (tableBody) {
    tableBody.addEventListener("click", async (e) => {
      const actionBtn = e.target.closest("[data-repair-action]");
      if (!actionBtn) return;
      const repairId = actionBtn.getAttribute("data-repair-id");
      const action = actionBtn.getAttribute("data-repair-action");
      if (!repairId || !action) return;
      actionBtn.disabled = true;
      try {
        await fetchJSON(`/api/repairs/${encodeURIComponent(repairId)}/handle`, {
          method: "POST",
          body: JSON.stringify({ action }),
        });
        await loadWorkflows(workflowPage);
        modalAlert("已受理").catch(() => {});
      } catch (err) {
        console.error("handle repair failed", err);
        modalAlert("处理失败，请稍后重试").catch(() => {});
      } finally {
        actionBtn.disabled = false;
      }
    });
  }

  // 分页交互
  if (workflowPageSizeSelect) {
    workflowPageSizeSelect.addEventListener("change", () => {
      const nextSize = parseInt(workflowPageSizeSelect.value, 10);
      if (!Number.isNaN(nextSize) && nextSize > 0) {
        workflowPageSize = nextSize;
        workflowPage = 1;
        loadWorkflows(workflowPage);
      }
    });
  }
  if (workflowPrevPageBtn) {
    workflowPrevPageBtn.addEventListener("click", () => {
      if (workflowPage > 1) loadWorkflows(workflowPage - 1);
    });
  }
  if (workflowNextPageBtn) {
    workflowNextPageBtn.addEventListener("click", () => {
      const totalPages = Math.max(1, Math.ceil(workflowTotal / workflowPageSize));
      if (workflowPage < totalPages) loadWorkflows(workflowPage + 1);
    });
  }
  if (workflowGotoBtn && workflowGotoPageInput) {
    workflowGotoBtn.addEventListener("click", () => {
      const target = parseInt(workflowGotoPageInput.value, 10);
      if (!Number.isNaN(target) && target > 0) {
        loadWorkflows(target);
      }
    });
    workflowGotoPageInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        const target = parseInt(workflowGotoPageInput.value, 10);
        if (!Number.isNaN(target) && target > 0) {
          loadWorkflows(target);
        }
      }
    });
  }

  function applyWorkflowSearch() {
    if (workflowSearchInput) {
      workflowKeyword = String(workflowSearchInput.value || "").trim();
    }
    workflowPage = 1;
    loadWorkflows(workflowPage);
  }

  if (workflowSearchBtn) {
    workflowSearchBtn.addEventListener("click", (e) => {
      e.preventDefault();
      applyWorkflowSearch();
    });
  }
  if (workflowSearchInput) {
    workflowSearchInput.addEventListener("keydown", (e) => {
      if (e.key === "Enter") {
        e.preventDefault();
        applyWorkflowSearch();
      }
    });
  }
  if (workflowSearchClearBtn) {
    workflowSearchClearBtn.addEventListener("click", (e) => {
      e.preventDefault();
      if (workflowSearchInput) {
        workflowSearchInput.value = "";
      }
      workflowKeyword = "";
      workflowPage = 1;
      loadWorkflows(workflowPage);
    });
  }

  // 绑定详情弹窗关闭
  if (detailModalClose) detailModalClose.addEventListener("click", closeDetailModal);
  if (detailModalCloseBtn) detailModalCloseBtn.addEventListener("click", closeDetailModal);
  if (detailModal) detailModal.addEventListener("click", (e) => { if (e.target === detailModal) closeDetailModal(); });

  // 员工页签绑定（在员工分支 return 之前会调用）
  function bindEmployeeTabs() {
    if (tabEmployeeProcessed) {
      tabEmployeeProcessed.addEventListener("click", () => {
        employeeTab = "processed";
        updateEmployeeTabStyles();
        loadEmployeeWorkflows(employeeTab);
      });
    }
    if (tabEmployeeCompleted) {
      tabEmployeeCompleted.addEventListener("click", () => {
        employeeTab = "completed";
        updateEmployeeTabStyles();
        loadEmployeeWorkflows(employeeTab); // 员工已完成tab改为显示我发起的已完成流程
      });
    }
    updateEmployeeTabStyles();
  }

  // 加载员工的资产流转历史（已完成的分配和归还）
  async function loadEmployeeAssetFlows() {
    const employeeTableBody = qs("#employeeWorkflowTableBody");
    if (!employeeTableBody) return;
    
    try {
      const { data } = await fetchJSON("/api/workflow/my-asset-flows?status=completed");
      const flows = (data && data.data) || [];
      if (!flows.length) {
        employeeTableBody.innerHTML = '<tr><td colspan="6" class="px-6 py-8 text-center text-gray-500">暂无已完成的资产分配或归还记录</td></tr>';
        return;
      }
      const flowTypeClass = {
        allocate: "bg-green-100 text-green-800",
        accept: "bg-green-100 text-green-800",
        return: "bg-blue-100 text-blue-800",
        return_confirm: "bg-blue-100 text-blue-800",
      };
      employeeTableBody.innerHTML = flows
        .map((item) => renderTemplate(workflowPageTemplates.employeeFlowRow, {
          assetNo: escapeHTML(item.asset_no || "-"),
          assetName: escapeHTML(item.asset_name || "-"),
          statusClass: flowTypeClass[item.flow_type] || "bg-gray-100 text-gray-800",
          typeName: escapeHTML(item.type_name || item.flow_type),
          reason: escapeHTML(item.reason || "-"),
          createdAt: escapeHTML(item.created_at || "-"),
          assetLink: `/assets/${encodeURIComponent(item.asset_no || "")}`,
        }))
        .join("");
    } catch (err) {
      console.error("loadEmployeeAssetFlows failed", err);
      employeeTableBody.innerHTML = '<tr><td colspan="6" class="px-6 py-8 text-center text-gray-500">加载失败</td></tr>';
    }
  }

  function updateEmployeeTabStyles() {
    if (tabEmployeeProcessed) {
      tabEmployeeProcessed.className = employeeTab === "processed"
        ? "px-4 py-2 text-sm font-medium rounded-lg bg-blue-600 text-white"
        : "px-4 py-2 text-sm font-medium rounded-lg bg-gray-100 text-gray-600 hover:bg-gray-200";
    }
    if (tabEmployeeCompleted) {
      tabEmployeeCompleted.className = employeeTab === "completed"
        ? "px-4 py-2 text-sm font-medium rounded-lg bg-blue-600 text-white"
        : "px-4 py-2 text-sm font-medium rounded-lg bg-gray-100 text-gray-600 hover:bg-gray-200";
    }
    // 固定表头为流程视图
    const employeeTableHead = qs("#employeeTableHead");
    if (employeeTableHead && workflowPageTemplates.employeeTableHead) {
      employeeTableHead.innerHTML = workflowPageTemplates.employeeTableHead;
    }
  }

  // 非员工：初始化默认tab样式
  updateTabStyles();

  loadWorkflows();

  async function loadAdminPendingAcceptData() {
    try {
      const { data } = await fetchJSON("/api/assets?status=pending_accept&page=1&page_size=50");
      const assets = (data && data.data) || [];
      return assets;
    } catch (err) {
      console.error("loadAdminPendingAccept failed", err);
      return [];
    }
  }

  async function loadAdminPendingAccept() {
    if (!adminPendingAcceptCard || !adminPendingAcceptList || !adminPendingAcceptEmpty) return;
    try {
      const assets = await loadAdminPendingAcceptData();
      const total = assets.length;

      if (assets && assets.length) {
        adminPendingAcceptCard.classList.remove("hidden");
        adminPendingAcceptEmpty.classList.add("hidden");
        adminPendingAcceptList.innerHTML = assets
          .map((asset) => {
            const user = (asset.pending_user && (asset.pending_user.real_name || asset.pending_user.username)) || "-";
            const deptInfo = getAssetDepartmentInfo(asset);
            const dept = deptInfo.departmentDisplay || "-";
            const location = asset.pending_location || asset.location || "-";
            return renderTemplate(workflowPageTemplates.adminPendingAccept, {
              assetNo: escapeHTML(asset.asset_no || "-"),
              assetName: escapeHTML(asset.name || "资产"),
              user: escapeHTML(user),
              dept: escapeHTML(dept),
              location: escapeHTML(location),
              link: `/assets/${encodeURIComponent(asset.asset_no || asset.id || "")}`,
            });
          })
          .join("");

        if (total > assets.length) {
          adminPendingAcceptList.insertAdjacentHTML(
            "beforeend",
            `<li class="py-3 text-xs text-gray-400">仅展示前${assets.length}条（共${total}条）</li>`
          );
        }
        return;
      }

      adminPendingAcceptCard.classList.remove("hidden");
      adminPendingAcceptList.innerHTML = "";
      adminPendingAcceptEmpty.classList.remove("hidden");
    } catch (err) {
      console.error("loadAdminPendingAccept failed", err);
      adminPendingAcceptCard.classList.remove("hidden");
      adminPendingAcceptList.innerHTML = "";
      adminPendingAcceptEmpty.classList.remove("hidden");
    }
  }

  async function loadAdminPendingRepairsData() {
    try {
      const { data } = await fetchJSON("/api/repairs?status=pending&page=1&page_size=50");
      const repairs = (data && data.data) || [];
      return repairs;
    } catch (err) {
      console.error("loadAdminPendingRepairs failed", err);
      return [];
    }
  }

  async function loadAdminPendingRepairs() {
    if (!adminPendingRepairCard || !adminPendingRepairList || !adminPendingRepairEmpty) return;
    try {
      const repairs = await loadAdminPendingRepairsData();
      const total = repairs.length;

      adminPendingRepairCard.classList.remove("hidden");
      if (!repairs.length) {
        adminPendingRepairList.innerHTML = "";
        adminPendingRepairEmpty.classList.remove("hidden");
        return;
      }
      adminPendingRepairList.innerHTML = repairs
        .map((item) => renderTemplate(workflowPageTemplates.adminPendingRepair, {
          assetNo: escapeHTML((item.asset && item.asset.asset_no) || "-"),
          assetName: escapeHTML((item.asset && item.asset.name) || "资产"),
          user: escapeHTML(
            (item.asset && item.asset.responsible_user && (item.asset.responsible_user.real_name || item.asset.responsible_user.username)) ||
              (item.asset && item.asset.pending_user && (item.asset.pending_user.real_name || item.asset.pending_user.username)) ||
              "-"
          ),
          category: escapeHTML(item.request_category === "upgrade" ? "扩容" : "维修"),
          link: `/assets/${encodeURIComponent(item.asset_no || item.asset?.asset_no || item.asset?.id || "")}`,
        }))
        .join("");

      if (total > repairs.length) {
        adminPendingRepairList.insertAdjacentHTML(
          "beforeend",
          `<li class="py-3 text-xs text-gray-400">仅展示前${repairs.length}条（共${total}条）</li>`
        );
      }
    } catch (err) {
      console.error("loadAdminPendingRepairs failed", err);
      adminPendingRepairCard.classList.remove("hidden");
      adminPendingRepairList.innerHTML = "";
      adminPendingRepairEmpty.classList.remove("hidden");
    }
  }

  if (adminPendingRepairList) {
    adminPendingRepairList.addEventListener("click", async (e) => {
      const actionBtn = e.target.closest("[data-repair-action]");
      if (!actionBtn) return;
      const repairId = actionBtn.getAttribute("data-repair-id");
      const action = actionBtn.getAttribute("data-repair-action");
      if (!repairId || !action) return;
      actionBtn.disabled = true;
      try {
        await fetchJSON(`/api/repairs/${encodeURIComponent(repairId)}/handle`, {
          method: "POST",
          body: JSON.stringify({ action }),
        });
        await loadAdminPendingRepairs();
        modalAlert("已受理").catch(() => {});
      } catch (err) {
        console.error("handle repair failed", err);
        modalAlert("处理失败，请稍后重试").catch(() => {});
      } finally {
        actionBtn.disabled = false;
      }
    });
  }

  // 员工待接受资产加载函数
  async function loadPendingAccept() {
    if (!pendingAcceptList || !pendingAcceptEmpty) return;
    try {
      const { data } = await fetchJSON("/api/assets/pending-accept");
      const assets = (data && data.data) || [];
      renderPendingAccept(assets);
    } catch (err) {
      console.error("loadPendingAccept failed", err);
      renderPendingAccept([]);
    }
  }

  // 员工流程加载函数（我发起的流程：进行中/已完成）
  async function loadEmployeeWorkflows(status) {
    const employeeTableBody = qs("#employeeWorkflowTableBody");
    if (!employeeTableBody) return;
    
    function fmtDate(value) {
      if (!value) return "-";
      try {
        return new Intl.DateTimeFormat("zh-CN", {
          year: "numeric", month: "2-digit", day: "2-digit",
          hour: "2-digit", minute: "2-digit", second: "2-digit",
        }).format(new Date(value));
      } catch (e) { return value; }
    }
    
    try {
      const queryStatus = status === "completed" ? "completed" : "processed";
      const { data } = await fetchJSON(`/api/workflow/pending?status=${encodeURIComponent(queryStatus)}&page=1&page_size=100`);
      const workflows = (data && data.data) || [];
      if (!workflows.length) {
        employeeTableBody.innerHTML = '<tr><td colspan="6" class="px-6 py-8 text-center text-gray-500">暂无数据</td></tr>';
        return;
      }
      employeeTableBody.innerHTML = workflows
        .map((item) => {
          const initiator = (item.initiator && item.initiator.real_name) || "-";
          const statusName = { pending: "处理中", completed: "已完成", rejected: "已拒绝" }[item.status] || item.status;
          const statusClass = { pending: "bg-yellow-100 text-yellow-800", completed: "bg-green-100 text-green-800", rejected: "bg-red-100 text-red-800" }[item.status] || "bg-gray-100 text-gray-800";
          const businessName =
            item.business_name ||
            { purchase_entry: "采购入库", asset_receive: "资产领用", repair: "维修申请", return: "资产归还", scrap: "报废流程", warranty_expiring: "质保到期" }[
              item.business_type
            ] ||
            item.business_type;
          const flowNo = item.id || item.id_str || "-";
          return renderTemplate(workflowPageTemplates.employeeWorkflowRow, {
            flowNo: escapeHTML(flowNo),
            businessName: escapeHTML(businessName),
            statusClass,
            statusName: escapeHTML(statusName),
            initiator: escapeHTML(initiator),
            updatedAt: escapeHTML(fmtDate(item.updated_at)),
            id: item.id,
          });
        })
        .join("");

      // 绑定查看详情按钮 - 打开详情弹窗
      employeeTableBody.querySelectorAll("[data-employee-view-detail]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const workflowId = btn.dataset.employeeViewDetail;
          if (!detailModal || !detailModalContent) return;
          detailModal.classList.remove("hidden");
          detailModal.classList.add("flex");
          detailModalContent.innerHTML = '<div class="text-center text-gray-400 py-8">加载中...</div>';
          try {
            const { ok, data } = await fetchJSON(`/api/workflow/${workflowId}/detail`);
            if (!ok || !data || data.code !== 0) {
              throw new Error((data && data.message) || "加载流程详情失败");
            }
            const result = data && data.data && typeof data.data === "object" ? data.data : {};
            const workflow = result.workflow && typeof result.workflow === "object" ? result.workflow : {};
            const steps = Array.isArray(result.steps) ? result.steps.filter((step) => step && typeof step === "object") : [];
            const flowNo = workflow.id || workflowId;
            if (detailModalTitle) {
              const bName =
                { purchase_entry: "采购入库", asset_receive: "资产领用", repair: "维修申请", return: "资产归还", scrap: "报废流程", warranty_expiring: "质保到期" }[
                  workflow.business_type
                ] || workflow.business_type;
              detailModalTitle.textContent = `流程 #${flowNo} - ${bName}`;
            }
            const sName = { pending: "处理中", completed: "已完成", rejected: "已拒绝" }[workflow.status] || workflow.status;
            const sClass = { pending: "bg-yellow-100 text-yellow-800", completed: "bg-green-100 text-green-800", rejected: "bg-red-100 text-red-800" }[workflow.status] || "bg-gray-100 text-gray-800";
            const stepsHtml = steps.length
              ? steps
                  .map((step) => {
                    const actionClass = step.action === "approve" ? "bg-green-100 text-green-700" : step.action ? "bg-red-100 text-red-700" : "bg-gray-100 text-gray-500";
                    return renderTemplate(workflowPageTemplates.employeeWorkflowStep, {
                      stepNo: escapeHTML(step.step_no),
                      stepName: escapeHTML(step.step_name || `步骤${step.step_no}`),
                      actionClass,
                      actionName: step.action_name ? escapeHTML(step.action_name) : "",
                      handler: escapeHTML(step.handler_name || "-"),
                      handledAt: step.handled_at ? escapeHTML(fmtDate(step.handled_at)) : "",
                      comment: step.comment ? escapeHTML(step.comment) : "",
                    });
                  })
                  .join("")
              : '<div class="text-center text-gray-400 py-4">暂无处理记录</div>';
            const nextStepName = result.next_step_name || "";
            const nextHandler = result.next_handler_name || "";
            let formSectionsHtml = "";
            try {
              formSectionsHtml = buildWorkflowFormSections(workflow);
            } catch (renderErr) {
              console.error("buildWorkflowFormSections failed", renderErr, workflow);
            }
            if (!String(formSectionsHtml || "").trim()) {
              formSectionsHtml = '<div class="rounded-lg border border-dashed border-gray-200 bg-gray-50 px-3 py-2 text-xs text-gray-500">暂无流程表单信息</div>';
            }
            detailModalContent.innerHTML = renderTemplate(workflowPageTemplates.employeeWorkflowDetail, {
              statusClass: sClass,
              statusName: escapeHTML(sName),
              initiator: escapeHTML((workflow.initiator && workflow.initiator.real_name) || "-"),
              createdAt: escapeHTML(fmtDate(workflow.created_at)),
              updatedAt: escapeHTML(fmtDate(workflow.updated_at)),
              nextStepName: escapeHTML(nextStepName),
              nextHandler: escapeHTML(nextHandler),
              formSectionsHtml,
              stepsHtml,
            });
          } catch (e) {
            console.error("employee view workflow detail failed", e, { workflowId });
            detailModalContent.innerHTML = '<div class="text-center text-red-500 py-8">加载失败</div>';
          }
        });
      });

      // 绑定弹窗关闭
      if (detailModalClose) detailModalClose.addEventListener("click", () => { detailModal.classList.add("hidden"); detailModal.classList.remove("flex"); });
      if (detailModalCloseBtn) detailModalCloseBtn.addEventListener("click", () => { detailModal.classList.add("hidden"); detailModal.classList.remove("flex"); });
      if (detailModal) detailModal.addEventListener("click", (e) => { if (e.target === detailModal) { detailModal.classList.add("hidden"); detailModal.classList.remove("flex"); } });
    } catch (err) {
      console.error("loadEmployeeWorkflows failed", err);
      employeeTableBody.innerHTML = '<tr><td colspan="6" class="px-6 py-8 text-center text-gray-500">加载失败</td></tr>';
    }
  }

  function renderPendingAccept(list = []) {
    if (!pendingAcceptList || !pendingAcceptEmpty) return;
    pendingSelection.clear();
    if (!list.length) {
      pendingAcceptList.innerHTML = "";
      pendingAcceptEmpty.classList.remove("hidden");
      return;
    }
    pendingAcceptEmpty.classList.add("hidden");
    pendingAcceptList.innerHTML = list
      .map((asset) => {
        const assetId = asset.id_str || asset.id;
        const batchId = asset.batch_event_id || "";
        const deptInfo = getAssetDepartmentInfo(asset);
        const userName = (asset.pending_user && (asset.pending_user.real_name || asset.pending_user.username)) || "-";
        const location = asset.pending_location || asset.location || "-";
        const ownership = getOwnershipName(asset.ownership);
        const categoryName = getCategoryName(asset.category);
        const assetLink = `/assets/${encodeURIComponent(asset.asset_no || assetId)}`;
        return renderTemplate(workflowPageTemplates.pendingAcceptItem, {
          assetId: escapeHTML(assetId),
          batchId: escapeHTML(batchId),
          assetNo: escapeHTML(asset.asset_no || "-"),
          categoryName: escapeHTML(categoryName),
          assetName: escapeHTML(asset.name || "资产"),
          deptInfo: escapeHTML(deptInfo),
          location: escapeHTML(location),
          userName: escapeHTML(userName),
          ownership: escapeHTML(ownership),
          assetLink: escapeHTML(assetLink),
        });
      })
      .join("");

    // 绑定接受按钮事件
    pendingAcceptList.querySelectorAll("[data-accept-asset]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const assetId = btn.dataset.acceptAsset;
        if (!assetId) return;

        btn.disabled = true;
        btn.textContent = "处理中...";
        const ok = await acceptAsset(assetId);
        if (ok) {
          loadPendingAccept();
        } else {
          btn.disabled = false;
          btn.textContent = "接受资产";
        }
      });
    });

    // 绑定复选框
    pendingAcceptList.querySelectorAll(".pending-accept-check").forEach((cb) => {
      cb.addEventListener("change", () => {
        const assetId = cb.dataset.assetId;
        const batchId = cb.dataset.batchId || "";
        if (!assetId) return;
        if (cb.checked) {
          pendingSelection.add(`${assetId}||${batchId}`);
        } else {
          pendingSelection.delete(`${assetId}||${batchId}`);
        }
      });
    });
  }

  async function handleBatchAccept(action) {
    const items = Array.from(pendingSelection);
    if (!items.length) {
      modalAlert("请先勾选资产").catch(() => {});
      return;
    }
    // 按 batch_event_id 分组；无 batch_id 的用单资产处理
    const batchGroups = new Map();
    const singles = [];
    items.forEach((key) => {
      const [assetId, batchId] = key.split("||");
      if (batchId) {
        if (!batchGroups.has(batchId)) batchGroups.set(batchId, []);
        batchGroups.get(batchId).push(assetId);
      } else {
        singles.push(assetId);
      }
    });

    const failed = [];
    const succeeded = [];

    // 先处理批量事件
    for (const [batchId, ids] of batchGroups.entries()) {
      try {
        const res = await fetchJSON(`/asset-receive/batch/${encodeURIComponent(batchId)}/${action === "confirm" ? "confirm" : "cancel"}`, {
          method: "POST",
          body: JSON.stringify({ asset_ids: ids.map((id) => String(id)) }),
        });
        const payload = res && res.data ? res.data : {};
        if (payload.success_ids && payload.success_ids.length) {
          succeeded.push(...payload.success_ids.map((id) => String(id)));
        }
        if (payload.failed && payload.failed.length) {
          payload.failed.forEach((f) => failed.push({ asset_id: f.asset_id, reason: f.reason || "处理失败" }));
        }
      } catch (err) {
        ids.forEach((id) => failed.push({ asset_id: id, reason: err.message || "请求失败" }));
      }
    }

    // 再处理无批次的单资产
    for (const assetId of singles) {
      if (action === "confirm") {
        const ok = await acceptAsset(assetId);
        if (ok) {
          succeeded.push(assetId);
        } else {
          failed.push({ asset_id: assetId, reason: "确认失败" });
        }
      } else {
        failed.push({ asset_id: assetId, reason: "无批量事件ID，暂不支持批量拒绝" });
      }
    }

    const successCount = succeeded.length;
    const failCount = failed.length;
    if (failCount === 0) {
      modalAlert(`${action === "confirm" ? "确认" : "拒绝"}成功 ${successCount} 件`).catch(() => {});
    } else {
      const reasonText = failed
        .map((f) => `资产 ${f.asset_id}：${f.reason}`)
        .slice(0, 10)
        .join("\n");
      modalAlert(`${action === "confirm" ? "确认" : "拒绝"}成功 ${successCount} 件，失败 ${failCount} 件：\n${reasonText}`).catch(() => {});
    }
    loadPendingAccept();
  }

  if (pendingAcceptConfirm) {
    pendingAcceptConfirm.addEventListener("click", () => handleBatchAccept("confirm"));
  }
  if (pendingAcceptReject) {
    pendingAcceptReject.addEventListener("click", () => handleBatchAccept("cancel"));
  }
}
