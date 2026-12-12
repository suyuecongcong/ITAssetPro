// loadAssetDetailRecordsFromMaster


async function loadAssetDetailRecordsFromMaster(assetNo) {
  const flowList = qs("#assetDetailFlowList");
  const repairList = qs("#assetDetailRepairList");
  const flowTpl = qs("#tpl-asset-detail-flow-record")?.innerHTML || "";
  const repairTpl = qs("#tpl-asset-detail-repair-record")?.innerHTML || "";
  if (!assetNo || !flowList || !repairList || !flowTpl || !repairTpl) {
    return;
  }

  const hasType = (item, type) => {
    const types = Array.isArray(item && item.record_types) ? item.record_types : [];
    return types.some((t) => String(t || "").trim() === type);
  };

  try {
    const params = new URLSearchParams();
    params.set("asset_no", String(assetNo));
    params.set("limit", "0");
    params.set("start", "2000-01-01");
    const today = new Date();
    const endText = `${today.getFullYear()}-${String(today.getMonth() + 1).padStart(2, "0")}-${String(today.getDate()).padStart(2, "0")}`;
    params.set("end", endText);
    const { data } = await fetchJSON(`/api/dashboard/records/all?${params.toString()}`);
    if (!data || data.code !== 0) {
      return;
    }
    const payload = data.data || {};
    const items = Array.isArray(payload.items) ? payload.items : [];
    const flowItems = items.filter((item) => !hasType(item, "maintenance"));
    const repairItems = items.filter((item) => hasType(item, "maintenance"));

    // 流转记录使用服务端渲染的完整数据（包含所有类型），不覆盖
    // 仅更新维修/扩容记录

    repairList.innerHTML = repairItems.length
      ? repairItems
          .map((item) =>
            renderTemplate(repairTpl, {
              requestCategory: escapeHTML(item.request_category || "维修"),
              status: escapeHTML(item.status || "-"),
              applicant: escapeHTML(item.applicant || "-"),
              occurredAt: escapeHTML(item.occurred_at || "-"),
              faultDescription: escapeHTML(item.fault_description || "-"),
              handler: escapeHTML(item.handler || "-"),
              handledAt: escapeHTML(item.handled_at || "-"),
              result: escapeHTML(item.result || "-"),
            })
          )
          .join("")
      : '<p class="text-gray-500 text-sm">暂无维修/扩容记录</p>';
  } catch (_) {
    // ignore and keep server-rendered fallback
  }
}


// 资产批量领用页初始化


function initAssetReceiveBatchPage() {
  const container = document.body;
  if (!container || container.dataset.page !== "asset-receive-batch") return;
  const eventId = container.dataset.eventId || "";
  let data = window.__batchReceiveData || {};
  if (!data || !Object.keys(data).length) {
    const script = qs("#batchReceiveData");
    if (script && script.textContent) {
      try {
        data = JSON.parse(script.textContent);
      } catch (e) {
        console.warn("failed to parse batch receive data", e);
      }
    }
  }

  const assetList = Array.isArray(data.assets) ? data.assets : [];
  if (!assetList.length) {
    console.warn("batch receive: no assets in payload", data);
  }

  const listEl = qs("#batchAssetList");
  const emptyEl = qs("#batchEmpty");
  const selectAll = qs("#batchSelectAll");
  const selectedCount = qs("#batchSelectedCount");
  const confirmBtn = qs("#batchConfirmBtn");
  const rejectBtn = qs("#batchRejectBtn");
  const alertBox = qs("#batchReceiveAlert");
  const selection = new Set();

  function setAlert(type, message) {
    if (!alertBox) return;
    if (!message) {
      alertBox.classList.add("hidden");
      alertBox.textContent = "";
      return;
    }
    const map = { info: "alert-info", success: "alert-success", error: "alert-error" };
    alertBox.className = `alert ${map[type] || "alert-info"}`;
    alertBox.textContent = message;
    alertBox.classList.remove("hidden");
  }

  function updateSelectionUI() {
    const total = listEl ? qsa(".batch-row-check", listEl).length : 0;
    const sel = selection.size;
    if (selectedCount) selectedCount.textContent = `已选 ${sel}`;
    if (selectAll) {
      selectAll.checked = sel > 0 && sel === total;
      selectAll.indeterminate = sel > 0 && sel < total;
    }
  }

  // 兜底：代理监听，确保动态/SSR checkbox 变更都能更新选中数
  if (listEl) {
    listEl.addEventListener("change", (e) => {
      const target = e.target;
      if (!target || !target.classList || !target.classList.contains("batch-row-check")) return;
      const id = target.dataset.assetId;
      if (!id) return;
      if (target.checked) selection.add(id);
      else selection.delete(id);
      updateSelectionUI();
    });
  }

  function renderList() {
    if (!listEl) return;
    const tpl = qs('#batchAssetItemTemplate');
    if (!assetList.length) {
      listEl.innerHTML = "";
      if (emptyEl) emptyEl.classList.remove("hidden");
      setAlert("error", "暂无可确认的资产，可能链接已处理或已过期");
      return;
    }
    if (emptyEl) emptyEl.classList.add("hidden");
    if (!tpl || !tpl.content) return;

    const frag = document.createDocumentFragment();
    assetList.forEach((asset) => {
      const assetId = asset.id_str || asset.id || "";
      const category = getCategoryName(asset.category);
      const location = asset.pending_location || asset.location || "-";
      const clone = tpl.content.firstElementChild.cloneNode(true);

      const cb = clone.querySelector('.batch-row-check');
      if (cb) cb.dataset.assetId = assetId;
      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) el.textContent = text;
      };
      setText('.js-batch-asset-no', asset.asset_no || '-');
      setText('.js-batch-category', category || '-');
      setText('.js-batch-name', asset.name || '资产');
      setText('.js-batch-meta', `存放：${location} · 品牌型号：${(asset.brand || "")} ${(asset.model || "")}`.trim());
      setText('.js-batch-id', `ID：${assetId}`);

      frag.appendChild(clone);
    });

    listEl.innerHTML = '';
    listEl.appendChild(frag);

    selection.clear();
    updateSelectionUI();

    listEl.querySelectorAll(".batch-row-check").forEach((cb) => {
      cb.addEventListener("change", () => {
        const id = cb.dataset.assetId;
        if (!id) return;
        if (cb.checked) selection.add(id);
        else selection.delete(id);
        updateSelectionUI();
      });
    });
  }

  async function submitBatch(action) {
    if (!eventId) {
      setAlert("error", "链接无效");
      return;
    }
    // 仅处理已勾选的资产，防止未选时误处理全部
    const ids = Array.from(selection);
    if (!ids.length) {
      setAlert("error", "请先勾选需要处理的资产");
      return;
    }
    setAlert("", "");
    const btn = action === "confirm" ? confirmBtn : rejectBtn;
    if (btn) btn.disabled = true;
    try {
      const res = await fetchJSON(`/asset-receive/batch/${encodeURIComponent(eventId)}/${action}`, {
        method: "POST",
        body: JSON.stringify({ asset_ids: ids }),
      });
      if (!res || !res.data) {
        throw new Error("服务无响应");
      }
      if (res.data.code !== 0) {
        throw new Error(res.data.message || "提交失败");
      }
      const payload = res.data.data || {};
      const success = (payload.success_ids && payload.success_ids.length) || 0;
      const failed = payload.failed || [];
      if (!failed.length) {
        setAlert("success", `${action === "confirm" ? "确认" : "拒绝"}成功 ${success} 件`);
        setTimeout(() => window.close(), 1200);
      } else {
        const reasonText = failed
          .map((f) => `资产 ${f.asset_id}：${f.reason || "处理失败"}`)
          .slice(0, 10)
          .join("\n");
        setAlert("error", `${action === "confirm" ? "确认" : "拒绝"}成功 ${success} 件，失败 ${failed.length} 件：${reasonText}`);
      }
    } catch (err) {
      setAlert("error", err.message || "提交失败");
    } finally {
      if (btn) btn.disabled = false;
    }
  }

  if (selectAll && listEl) {
    selectAll.addEventListener("change", () => {
      const checked = selectAll.checked;
      listEl.querySelectorAll(".batch-row-check").forEach((cb) => {
        cb.checked = checked;
        const id = cb.dataset.assetId;
        if (!id) return;
        if (checked) selection.add(id);
        else selection.delete(id);
      });
      updateSelectionUI();
    });
  }
  if (confirmBtn) confirmBtn.addEventListener("click", () => submitBatch("confirm"));
  if (rejectBtn) rejectBtn.addEventListener("click", () => submitBatch("cancel"));

  renderList();
}


// 资产详情页初始化 (第二定义，覆盖 4747 的死代码)


function initAssetDetailPage() {
  const deleteBtn = qs("#deleteAssetBtn");
  const acceptBtn = qs("#acceptAssetBtn");
  const confirmReturnBtn = qs("#confirmReturnBtn");
// ... (rest of the code remains the same)
  const isScanMode = document.body.dataset.assetScanMode === "1";
  const assetNo = document.body.dataset.assetNo || "";
  const scanBanner = qs("#assetScanBanner");
  const scanBannerStatus = qs("#assetScanBannerStatus");

  if (isScanMode) {
    if (!assetNo) {
      if (scanBannerStatus) {
        scanBannerStatus.textContent = "二维码缺少资产编号，无法完成盘点";
        scanBannerStatus.classList.add("text-red-600");
      }
      setTimeout(() => {
        window.location.href = "/workflow/pending?tab=inventory";
      }, 1500);
      return;
    }

    let slowTimer = setTimeout(() => {
      if (scanBannerStatus) {
        scanBannerStatus.textContent =
          "正在等待企业微信返回结果，请确认已登录并重试...";
        scanBannerStatus.classList.remove("text-red-600");
      }
    }, 6000);

    handleAssetScanThroughAPI(assetNo)
      .then((result) => {
        clearTimeout(slowTimer);
        if (scanBannerStatus) {
          scanBannerStatus.textContent = "盘点完成，正在刷新任务列表...";
          scanBannerStatus.classList.remove("text-red-600");
        }
        setTimeout(() => {
          window.location.href = "/workflow/pending?tab=inventory";
        }, 800);
      })
      .catch((err) => {
        clearTimeout(slowTimer);
        if (scanBannerStatus) {
          scanBannerStatus.textContent =
            err.message || "无法完成盘点，请稍后再试";
          scanBannerStatus.classList.add("text-red-600");
        }
        setTimeout(() => {
          window.location.href = `/assets/${encodeURIComponent(assetNo)}?scan=1`;
        }, 2500);
      });
    return;
  }

  if (deleteBtn && getCurrentRole() === "admin") {
    deleteBtn.addEventListener("click", () => deleteAsset(deleteBtn.dataset.assetId));
  }

  if (acceptBtn) {
    acceptBtn.addEventListener("click", async () => {
      const ok = await acceptAsset(acceptBtn.dataset.assetId);
      if (ok) {
        window.location.reload();
      }
    });
  }
  if (confirmReturnBtn) {
    confirmReturnBtn.addEventListener("click", () => {
      const asset = {
        id: Number(confirmReturnBtn.dataset.assetId),
        asset_no: confirmReturnBtn.dataset.assetNo,
        name: confirmReturnBtn.dataset.assetName,
        location: confirmReturnBtn.dataset.assetLocation,
        return_request_remark: confirmReturnBtn.dataset.returnRemark,
      };
      openReturnModal({ mode: "confirm", asset, onSuccess: () => window.location.reload() });
    });
  }

  const departedOwnerReturnBtn = qs("#departedOwnerReturnBtn");
  if (departedOwnerReturnBtn) {
    departedOwnerReturnBtn.addEventListener("click", () => {
      openReturnModal({
        mode: "request",
        asset: {
          id_str: departedOwnerReturnBtn.dataset.assetId,
          asset_no: departedOwnerReturnBtn.dataset.assetNo,
          name: departedOwnerReturnBtn.dataset.assetName,
        },
        onSuccess: () => window.location.reload(),
      });
    });
  }

  // 区域资产状态变更（维修/报废寄回总部）
  const statusChangeBtn = qs("#statusChangeBtn");
  const statusChangeModal = qs("#statusChangeModal");
  if (statusChangeBtn && statusChangeModal) {
    const scType = qs("#statusChangeType");
    const scTrackingNo = qs("#statusChangeTrackingNo");
    const scCourier = qs("#statusChangeCourier");
    const scReason = qs("#statusChangeReason");
    const scRemark = qs("#statusChangeRemark");
    const scError = qs("#statusChangeError");
    const scSubmit = qs("#statusChangeModalSubmit");

    const scSetError = (msg) => {
      if (!scError) return;
      if (!msg) {
        scError.classList.add("hidden");
        scError.textContent = "";
        return;
      }
      scError.textContent = msg;
      scError.classList.remove("hidden");
    };
    const scOpen = () => {
      scSetError("");
      statusChangeModal.classList.remove("hidden");
      statusChangeModal.classList.add("flex");
    };
    const scClose = () => {
      statusChangeModal.classList.add("hidden");
      statusChangeModal.classList.remove("flex");
    };

    statusChangeBtn.addEventListener("click", scOpen);
    qs("#statusChangeModalClose")?.addEventListener("click", scClose);
    qs("#statusChangeModalCancel")?.addEventListener("click", scClose);

    if (scSubmit) {
      scSubmit.addEventListener("click", async () => {
        const assetId = statusChangeBtn.dataset.assetId;
        const payload = {
          change_type: scType ? scType.value : "",
          tracking_no: scTrackingNo ? scTrackingNo.value.trim() : "",
          courier: scCourier ? scCourier.value.trim() : "",
          reason: scReason ? scReason.value.trim() : "",
          remark: scRemark ? scRemark.value.trim() : "",
        };
        if (!payload.tracking_no) {
          scSetError("请填写邮寄单号");
          return;
        }
        if (!payload.reason) {
          scSetError("请填写变更原因");
          return;
        }
        scSetError("");
        scSubmit.disabled = true;
        try {
          const { data } = await fetchJSON(`/api/assets/${encodeURIComponent(assetId)}/status-change`, {
            method: "POST",
            body: JSON.stringify(payload),
          });
          if (!data || data.code !== 0) {
            throw new Error((data && data.message) || "提交失败");
          }
          await modalAlert(data.message || "状态变更已提交");
          window.location.reload();
        } catch (err) {
          scSetError(err.message || "提交失败");
        } finally {
          scSubmit.disabled = false;
        }
      });
    }
  }

  loadAssetDetailRecordsFromMaster(assetNo);
}
