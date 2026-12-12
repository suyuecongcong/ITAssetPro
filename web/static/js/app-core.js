// CSRF 保护：全局拦截 fetch，自动为 POST/PUT/DELETE 请求添加 CSRF token
(function() {
  const originalFetch = window.fetch;
  window.fetch = function(url, options = {}) {
    if (options.method && options.method.toUpperCase() !== "GET" && options.method.toUpperCase() !== "HEAD") {
      options.headers = options.headers || {};
      if (!options.headers["X-CSRF-Token"]) {
        const csrfToken = getCookie("csrf_token");
        if (csrfToken) {
          options.headers["X-CSRF-Token"] = csrfToken;
        }
      }
    }
    return originalFetch.call(this, url, options);
  };

  function getCookie(name) {
    const match = document.cookie.match(new RegExp("(^| )" + name + "=([^;]+)"));
    return match ? match[2] : "";
  }
  // 暴露 getCookie 供其他函数使用
  window._getCookie = getCookie;
})();

// MobileMenu — 移动端导航菜单


  // 移动端导航菜单功能
const MobileMenu = (() => {
  const init = () => {
    const menuBtn = document.getElementById('mobileMenuBtn');
    const menu = document.getElementById('mobileMenu');
    
    if (!menuBtn || !menu) return;
    
    menuBtn.addEventListener('click', () => {
      menu.classList.toggle('hidden');
    });
    
    // 点击菜单外部关闭菜单
    document.addEventListener('click', (e) => {
      if (!menuBtn.contains(e.target) && !menu.contains(e.target)) {
        menu.classList.add('hidden');
      }
    });
  };
  
  return { init };
})();


// qs 全局兜底


// 全局兜底：若宿主未注入工具函数，提供基础实现，避免页面初始化报错
if (typeof window.qs === "undefined") {
  window.qs = function (selector, scope = document) {
    return (scope || document).querySelector(selector);
  };
}


// ModalFactory — 统一弹窗封装


const ModalFactory = (() => {
  let container = null;
  const ensure = () => {
    if (container) return container;
    container = document.getElementById("appModalContainer");
    if (!container) {
      console.warn("ModalFactory: #appModalContainer not found in DOM");
      return null;
    }

    return container;
  };

  const show = ({ title, subtitle = "", body, actions = [] }) => {
    const wrap = ensure();
    if (!wrap) return;
    const titleEl = wrap.querySelector("#appModalTitle");
    const subEl = wrap.querySelector("#appModalSubtitle");
    const bodyEl = wrap.querySelector("#appModalBody");
    const actEl = wrap.querySelector("#appModalActions");
    if (titleEl) titleEl.textContent = title || "";
    if (subEl) {
      subEl.textContent = subtitle || "";
      subEl.classList.toggle("hidden", !subtitle);
    }

    if (bodyEl) {
      bodyEl.innerHTML = "";
      if (typeof body === "string") {
        const p = document.createElement("p");
        p.className = "text-sm text-gray-700 whitespace-pre-wrap";
        p.textContent = body;
        bodyEl.appendChild(p);
      } else if (body instanceof HTMLElement) {
        bodyEl.appendChild(body);
      }
    }
    if (actEl) {
      actEl.innerHTML = "";
      actions.forEach((action) => {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.textContent = action.label || "确定";
        btn.className = action.primary
          ? "btn btn-primary btn-sm"
          : action.danger
          ? "btn btn-outline btn-sm text-red-600 border-red-200 hover:bg-red-50"
          : "btn btn-secondary btn-sm";
        btn.addEventListener("click", action.onClick);
        actEl.appendChild(btn);
      });
    }
    wrap.classList.remove("hidden");
  };

  const hide = () => {
    if (container) container.classList.add("hidden");
  };

  const alert = (message, title = "提示") =>
    new Promise((resolve) => {
      show({
        title,
        body: message || "",
        actions: [
          {
            label: "知道了",
            primary: true,
            onClick: () => {
              hide();
              resolve();
            },
          },
        ],
      });
    });

  const confirm = (message, { title = "确认", confirmText = "确认", cancelText = "取消", danger = false } = {}) =>
    new Promise((resolve) => {
      show({
        title,
        body: message || "",
        actions: [
          {
            label: cancelText,
            onClick: () => {
              hide();
              resolve(false);
            },
          },
          {
            label: confirmText,
            primary: !danger,
            danger,
            onClick: () => {
              hide();
              resolve(true);
            },
          },
        ],
      });
    });

  const prompt = (message, { title = "输入", confirmText = "确定", cancelText = "取消", defaultValue = "" } = {}) =>
    new Promise((resolve) => {
      const input = document.createElement("input");
      input.type = "text";
      input.className = "form-input w-full";
      input.value = defaultValue || "";
      show({
        title,
        body: (() => {
          const wrap = document.createElement("div");
          const msg = document.createElement("p");
          msg.className = "text-sm text-gray-700 mb-3 whitespace-pre-wrap";
          msg.textContent = message || "";
          wrap.appendChild(msg);
          wrap.appendChild(input);
          return wrap;
        })(),
        actions: [
          {
            label: cancelText,
            onClick: () => {
              hide();
              resolve(null);
            },
          },
          {
            label: confirmText,
            primary: true,
            onClick: () => {
              hide();
              resolve(input.value);
            },
          },
        ],
      });
      setTimeout(() => input.focus(), 10);
    });

  return { alert, confirm, prompt, show, hide };
})();


// 挂载到 window


// 全局替换：提供 window.modalAlert/Confirm/Prompt 供后续使用
window.modalAlert = ModalFactory.alert;
window.modalConfirm = ModalFactory.confirm;
window.modalPrompt = ModalFactory.prompt;
window.ModalFactory = ModalFactory;


// 工作流表单构建工具


function hasMeaningfulValue(value) {
  if (value == null) return false;
  if (typeof value === "number") return true;
  return String(value).trim() !== "";
}

function buildWorkflowKVSection(title, rows = []) {
  const normalized = rows.filter((row) => row && hasMeaningfulValue(row.value));
  if (!normalized.length) return "";
  const body = normalized
    .map(
      (row) =>
        `<div class="grid grid-cols-[110px_1fr] gap-2 text-sm"><span class="text-gray-500">${escapeHTML(
          String(row.label || "-")
        )}：</span><span class="text-gray-800 break-words">${escapeHTML(String(row.value))}</span></div>`
    )
    .join("");
  return `<section class="rounded-xl border border-gray-100 bg-white p-3"><h5 class="text-sm font-semibold text-gray-800 mb-2">${escapeHTML(
    title
  )}</h5><div class="space-y-1">${body}</div></section>`;
}

function buildWorkflowTableSection(title, columns = [], rows = []) {
  if (!Array.isArray(rows) || !rows.length) return "";
  const headerHtml = columns
    .map((col) => `<th class="px-3 py-2 text-left text-xs text-gray-500">${escapeHTML(String(col || ""))}</th>`)
    .join("");
  const bodyHtml = rows
    .map((row) => {
      const cells = Array.isArray(row) ? row : [];
      const tds = cells
        .map((cell) => `<td class="px-3 py-2 text-sm text-gray-700 align-top">${escapeHTML(String(cell ?? "-"))}</td>`)
        .join("");
      return `<tr class="border-t border-gray-100">${tds}</tr>`;
    })
    .join("");
  return `<section class="rounded-xl border border-gray-100 bg-white p-3"><h5 class="text-sm font-semibold text-gray-800 mb-2">${escapeHTML(
    title
  )}</h5><div class="overflow-x-auto"><table class="min-w-full"> <thead><tr class="bg-gray-50">${headerHtml}</tr></thead><tbody>${bodyHtml}</tbody></table></div></section>`;
}

function buildWorkflowFormSections(workflow = {}) {
  const businessType = ((workflow && (workflow.business_type || workflow.businessType)) || "").toString().trim().toLowerCase();
  const normalizeFormData = (value) => {
    if (value && typeof value === "object" && !Array.isArray(value)) return value;
    if (typeof value === "string") {
      try {
        const parsed = JSON.parse(value);
        if (parsed && typeof parsed === "object" && !Array.isArray(parsed)) {
          return parsed;
        }
      } catch (e) {
        console.warn("invalid workflow form_data json", e, value);
      }
    }
    return {};
  };
  const formData = normalizeFormData((workflow && (workflow.form_data || workflow.formData)) || {});
  const sections = [];
  const pickValue = (...keys) => {
    for (const key of keys) {
      if (!key) continue;
      if (Object.prototype.hasOwnProperty.call(formData, key)) {
        return formData[key];
      }
    }
    return undefined;
  };
  const toObjectList = (value) => (Array.isArray(value) ? value.filter((item) => item && typeof item === "object") : []);
  const stringifyValue = (value) => {
    if (value == null) return "";
    if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") {
      return String(value);
    }
    try {
      return JSON.stringify(value);
    } catch (e) {
      return String(value);
    }
  };
  const getWorkflowCategoryName = (value) => {
    if (!value) return "-";
    if (typeof getCategoryName === "function") {
      try {
        return getCategoryName(value) || value;
      } catch (e) {
        // fall through to local mapping
      }
    }
    const fallbackMap = {
      SVR: "服务器(机架式)",
      SVT: "服务器(塔式)",
      PC: "台式机",
      NB: "笔记本",
      WST: "工作站",
      MON: "显示器",
      GPU: "GPU",
      MHD: "移动硬盘",
      STO: "存储设备",
      SW: "交换机",
      RT: "路由器",
      FW: "防火墙",
      AC: "AC (控制器)",
      AP: "AP (接入点)",
      PTR: "打印机",
      PRJ: "投影仪",

      // 历史值兼容
      laptop: "笔记本",
      desktop: "台式机",
      display: "显示器",
      printer: "打印机",
      server: "服务器(机架式)",
      network: "交换机",
      accessory: "配件",
      other: "工作站",
    };

    return fallbackMap[value] || value;
  };

  if (businessType === "repair") {
    const categoryRaw = (pickValue("request_category", "requestCategory") || "").toString().trim().toLowerCase();
    const categoryName = categoryRaw === "upgrade" ? "扩容" : "维修";
    return (
      buildWorkflowKVSection("维修申请信息", [
        { label: "申请类型", value: categoryName },
        { label: "资产编号", value: pickValue("asset_no", "assetNo") },
        { label: "资产名称", value: pickValue("asset_name", "assetName") },
        { label: "申请部门ID", value: pickValue("department_id", "departmentId") },
        { label: "故障/需求描述", value: pickValue("fault_description", "faultDescription") },
        { label: "维修单ID", value: pickValue("repair_id", "repairId") },
      ]) || ""
    );
  }

  sections.push(
    buildWorkflowKVSection("采购信息", [
      { label: "合同名称", value: formData.contract_name },
      { label: "合同编号", value: pickValue("contract_no", "contractNo") },
    ])
  );

  sections.push(
    buildWorkflowKVSection("供应商信息", [
      { label: "供应商", value: pickValue("supplier") },
      { label: "供应商地址", value: pickValue("supplier_address", "supplierAddress") },
      { label: "联系人", value: pickValue("supplier_contact", "supplierContact") },
      { label: "联系电话", value: pickValue("supplier_phone", "supplierPhone") },
    ])
  );

  sections.push(
    buildWorkflowKVSection("验收内容", [
      { label: "外观检查", value: formData.check_appearance },
      { label: "附件和文档检查", value: formData.check_attachment },
      { label: "型号和配置检查", value: formData.check_config },
      { label: "安全性检查", value: formData.check_safety },
      { label: "售后维护", value: formData.check_aftersale },
      { label: "功能测试", value: formData.check_function },
      { label: "性能测试", value: formData.check_performance },
      { label: "兼容性测试", value: formData.check_compatibility },
      { label: "其他检查", value: formData.check_other },
    ])
  );

  const purchaseAssets = toObjectList(pickValue("asset_list", "assetList", "assets"));
  if (purchaseAssets.length) {
    sections.push(
      buildWorkflowTableSection(
        "采购资产清单",
        ["类别", "名称", "数量", "单价", "采购申请单号", "保修年限", "采购地点", "备注"],
        purchaseAssets.map((item) => [
          getWorkflowCategoryName(item.category || ""),
          item.name || "-",
          Number(item.quantity) || 0,
          Number(item.price || 0).toFixed(2),
          item.purchase_request_no || "-",
          Number(item.warranty_years) > 0 ? `${Number(item.warranty_years)}年` : "-",
          item.location || "-",
          item.remark || "-",
        ])
      )
    );
  }

  const receiveDetails = toObjectList(pickValue("asset_receive_details", "assetReceiveDetails", "receive_details", "receiveDetails"));
  if (receiveDetails.length) {
    sections.push(
      buildWorkflowTableSection(
        "资产接收明细（编号/SN）",
        ["序号", "资产名称", "类别", "资产编号", "品牌", "型号", "SN", "备注"],
        receiveDetails.map((item, idx) => [
          item.order || idx + 1,
          item.name || "-",
          getWorkflowCategoryName(item.category || ""),
          item.asset_no || "-",
          item.brand || "-",
          item.model || "-",
          item.sn || "-",
          item.comment || item.receive_comment || "-",
        ])
      )
    );
  }

  const itDetails = receiveDetails
    ? receiveDetails.filter((item) =>
        [item.cpu, item.memory, item.storage, item.gpu, item.it_comment].some((v) => hasMeaningfulValue(v))
      )
    : [];
  if (itDetails.length) {
    sections.push(
      buildWorkflowTableSection(
        "IT分配明细（配置）",
        ["序号", "资产名称", "资产编号", "CPU", "内存", "硬盘", "显卡", "IT备注"],
        itDetails.map((item, idx) => [
          item.order || idx + 1,
          item.name || "-",
          item.asset_no || "-",
          item.cpu || "-",
          item.memory || "-",
          item.storage || "-",
          item.gpu || "-",
          item.it_comment || "-",
        ])
      )
    );
  }

  const reimbursementAmount = pickValue("reimbursement_amount", "reimbursementAmount");
  sections.push(
    buildWorkflowKVSection("采购报销单信息", [
      { label: "报销单号", value: pickValue("reimbursement_no", "reimbursementNo") },
      {
        label: "报销金额",
        value: hasMeaningfulValue(reimbursementAmount) ? Number(reimbursementAmount).toFixed(2) : "",
      },
      { label: "报销日期", value: pickValue("reimbursement_date", "reimbursementDate") },
      { label: "发票号", value: pickValue("reimbursement_invoice_no", "reimbursementInvoiceNo") },
      { label: "附件说明", value: pickValue("reimbursement_attachment", "reimbursementAttachment") },
    ])
  );

  const financeDetails = toObjectList(pickValue("finance_card_details", "financeCardDetails"));
  if (financeDetails.length) {
    sections.push(
      buildWorkflowTableSection(
        "财务建卡信息",
        ["序号", "资产名称", "财务资产编号", "原值", "折旧年限", "发票号", "备注"],
        financeDetails.map((item, idx) => [
          item.order || idx + 1,
          item.name || "-",
          item.finance_asset_no || "-",
          hasMeaningfulValue(item.original_value) ? Number(item.original_value).toFixed(2) : "-",
          hasMeaningfulValue(item.depreciation_years) ? `${item.depreciation_years}年` : "-",
          item.invoice_no || "-",
          item.comment || "-",
        ])
      )
    );
  }

  sections.push(
    buildWorkflowKVSection("处理备注", [
      { label: "接收备注", value: pickValue("receive_comment", "receiveComment") },
      { label: "IT处理备注", value: pickValue("verify_comment", "verifyComment") },
      { label: "采购报销备注", value: pickValue("reimbursement_comment", "reimbursementComment") },
      { label: "财务备注", value: pickValue("finance_comment", "financeComment") },
    ])
  );

  const rendered = sections.filter(Boolean).join("");
  if (rendered) {
    return rendered;
  }

  if (businessType !== "purchase_entry") {
    return "";
  }

  const rawRows = Object.entries(formData)
    .filter(([, value]) => hasMeaningfulValue(value))
    .map(([key, value]) => ({ label: key, value: stringifyValue(value) }));
  if (!rawRows.length) {
    return "";
  }
  return buildWorkflowKVSection("流程原始表单数据", rawRows);
}


// initNavbar — 导航栏初始化


function initNavbar() {
  // 导航高亮功能
  function highlightNavigation() {
    const body = document.body;
    const currentPage = body.dataset.page || body.getAttribute('data-page');
    
    if (!currentPage) return;
    
    // 清除所有导航链接的高亮
    const navLinks = document.querySelectorAll('.nav-link');
    navLinks.forEach(link => {
      link.classList.remove('bg-blue-100', 'text-blue-700', 'font-semibold');
      link.classList.add('text-gray-700');
    });
    
    // 根据页面标识高亮对应的导航链接
    let targetNav = '';
    switch (currentPage) {
      case 'dashboard':
        targetNav = 'dashboard';
        break;
      case 'assets-list':
      case 'asset-detail':
        targetNav = 'assets';
        break;
      case 'general-assets':
        targetNav = 'general-assets';
        break;
      case 'workflow':
      case 'workflow-pending':
      case 'workflow-repair':
      case 'workflow-scrap':
      case 'workflow-transfer':
      case 'workflow-return':
      case 'workflow-upgrade':
      case 'workflow-warranty-expiring':
      case 'workflow-purchase':
      case 'workflow-it-assign':
      case 'workflow-purchase-reimbursement':
      case 'workflow-finance':
      case 'workflow-asset-receive-confirm':
      case 'workflow-receive':
      case 'workflow-general-apply':
      case 'workflow-general-return':
        targetNav = 'workflow';
        break;
      case 'print':
        targetNav = 'print';
        break;
      case 'admin':
      case 'admin-dashboard':
      case 'admin-users':
      case 'admin-categories':
      case 'admin-roles':
      case 'admin-inventory':
      case 'admin-permissions':
      case 'admin-notifications':
      case 'admin-knowledge-base':
      case 'admin-message-queue':
      case 'admin-wecom-sync':
      case 'admin-workflow-settings':
      case 'admin-logs':
      case 'admin-database':
      case 'admin-print-settings':
        targetNav = 'admin';
        break;
    }
    
    if (targetNav) {
      const activeLinks = document.querySelectorAll(`[data-nav="${targetNav}"]`);
      activeLinks.forEach(link => {
        link.classList.remove('text-gray-700');
        link.classList.add('bg-blue-100', 'text-blue-700', 'font-semibold');
      });
    }
  }
  
  // 初始化导航高亮
  highlightNavigation();
  
  const changePasswordBtn = document.getElementById("changePasswordBtn");
  const changePasswordModal = document.getElementById("changePasswordModal");
  const changePasswordForm = document.getElementById("changePasswordForm");
  const changePasswordModalClose = document.getElementById("changePasswordModalClose");
  const changePasswordCancel = document.getElementById("changePasswordCancel");
  const changePasswordError = document.getElementById("changePasswordError");
  const changePasswordSuccess = document.getElementById("changePasswordSuccess");
  const currentPasswordInput = document.getElementById("currentPassword");
  const newPasswordInput = document.getElementById("newPassword");
  const confirmPasswordInput = document.getElementById("confirmPassword");

  // 打开修改密码弹窗
  if (changePasswordBtn && changePasswordModal) {
    changePasswordBtn.addEventListener("click", () => {
      changePasswordModal.style.display = "flex";
      changePasswordModal.classList.remove("hidden");
      if (currentPasswordInput) currentPasswordInput.focus();
    });
  }

  // 关闭修改密码弹窗
  function closeChangePasswordModal() {
    if (!changePasswordModal) return;
    changePasswordModal.style.display = "none";
    changePasswordModal.classList.add("hidden");
    if (changePasswordForm) changePasswordForm.reset();
    if (changePasswordError) {
      changePasswordError.classList.add("hidden");
      changePasswordError.textContent = "";
    }
    if (changePasswordSuccess) {
      changePasswordSuccess.classList.add("hidden");
      changePasswordSuccess.textContent = "";
    }
  }

  if (changePasswordModalClose) {
    changePasswordModalClose.addEventListener("click", closeChangePasswordModal);
  }
  if (changePasswordCancel) {
    changePasswordCancel.addEventListener("click", closeChangePasswordModal);
  }
  if (changePasswordModal) {
    changePasswordModal.addEventListener("click", (e) => {
      if (e.target === changePasswordModal) {
        closeChangePasswordModal();
      }
    });
  }

  // 提交修改密码
  if (changePasswordForm) {
    changePasswordForm.addEventListener("submit", async (e) => {
      e.preventDefault();
      if (changePasswordError) {
        changePasswordError.classList.add("hidden");
        changePasswordError.textContent = "";
      }
      if (changePasswordSuccess) {
        changePasswordSuccess.classList.add("hidden");
        changePasswordSuccess.textContent = "";
      }

      const currentPassword = currentPasswordInput ? currentPasswordInput.value : "";
      const newPassword = newPasswordInput ? newPasswordInput.value : "";
      const confirmPassword = confirmPasswordInput ? confirmPasswordInput.value : "";

      if (!currentPassword) {
        changePasswordError.textContent = "请输入当前密码";
        changePasswordError.classList.remove("hidden");
        return;
      }
      if (!newPassword) {
        changePasswordError.textContent = "请输入新密码";
        changePasswordError.classList.remove("hidden");
        return;
      }
      if (newPassword.length < 6) {
        changePasswordError.textContent = "新密码长度至少6位";
        changePasswordError.classList.remove("hidden");
        return;
      }
      if (newPassword !== confirmPassword) {
        changePasswordError.textContent = "两次输入的新密码不一致";
        changePasswordError.classList.remove("hidden");
        return;
      }

      const submitBtn = document.getElementById("changePasswordSubmit");
      if (submitBtn) {
        submitBtn.disabled = true;
        submitBtn.textContent = "提交中...";
      }

      try {
        const response = await fetch("/api/me/change-password", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            current_password: currentPassword,
            new_password: newPassword,
          }),
        });
        const data = await response.json();
        if (data && data.code === 0) {
          if (changePasswordSuccess) {
            changePasswordSuccess.textContent = "密码修改成功";
            changePasswordSuccess.classList.remove("hidden");
          }
          setTimeout(() => {
            closeChangePasswordModal();
          }, 1500);
        } else {
          if (changePasswordError) {
            changePasswordError.textContent = (data && data.message) || "修改密码失败";
            changePasswordError.classList.remove("hidden");
          }
        }
      } catch (err) {
        if (changePasswordError) {
          changePasswordError.textContent = "网络错误，请重试";
          changePasswordError.classList.remove("hidden");
        }
      } finally {
        if (submitBtn) {
          submitBtn.disabled = false;
          submitBtn.textContent = "确认修改";
        }
      }
    });
  }
}


// 常量定义


const STATUS_NAME = {
  idle: "闲置",
  pending_accept: "待接受",
  pending_return: "待归还确认",
  in_use: "在用",
  maintenance: "维修中",
  in_transit: "寄回中",
  scrapped: "已报废",
  disposed: "已处置",
};

const STATUS_CLASS = {
  idle: "bg-gray-100 text-gray-800",
  pending_accept: "bg-amber-100 text-amber-800",
  pending_return: "bg-amber-100 text-amber-800",
  in_use: "bg-green-100 text-green-800",
  maintenance: "bg-yellow-100 text-yellow-800",
  in_transit: "bg-blue-100 text-blue-800",
  scrapped: "bg-red-100 text-red-800",
  disposed: "bg-gray-200 text-gray-600",
};

const ASSET_IMPORT_HEADERS = [
  "资产编号",
  "型号",
  "类别",
  "序列号",
  "品牌",
  "状态",
  "资产归属",
  "责任人",
  "领用部门",
  "存放位置",
  "CPU",
  "内存",
  "存储",
  "显卡",
  "合同编号",
  "供应商",
  "保修年限",
  "保修到期",
  "采购申请单",
  "财务资产编号",
  "原值",
  "净值",
  "发票号",
];

const REPAIR_STATUS_NAME = {
  pending: "待处理",
  accepted: "处理中",
  rejected: "已拒绝",
  completed: "已完成",
};

const REPAIR_STATUS_CLASS = {
  pending: "bg-yellow-100 text-yellow-800",
  accepted: "bg-blue-100 text-blue-800",
  rejected: "bg-red-100 text-red-800",
  completed: "bg-green-100 text-green-800",
};

const CATEGORY_NAME = {
  SVR: "服务器(机架式)",
  SVT: "服务器(塔式)",
  PC: "台式机",
  NB: "笔记本",
  WST: "工作站",
  MON: "显示器",
  GPU: "GPU",
  MHD: "移动硬盘",
  STO: "存储设备",
  SW: "交换机",
  RT: "路由器",
  FW: "防火墙",
  AC: "AC (控制器)",
  AP: "AP (接入点)",
  PTR: "打印机",
  PRJ: "投影仪",

  // 历史值兼容
  laptop: "笔记本",
  desktop: "台式机",
  display: "显示器",
  printer: "打印机",
  projector: "投影仪",
  server: "服务器(机架式)",
  workstation: "工作站",
  industrial_pc: "工作站",
  network: "交换机",
  other: "工作站",
};

let ROLE_LABELS = {
  admin: "管理员",
  purchase: "采购",
  asset_admin: "资产管理员",
  it_engineer: "IT工程师",
  scoped_it_engineer: "二级部门IT工程师",
  finance: "财务",
  employee: "员工",
};

const ROLE_OPTIONS = [
  { value: "admin", label: "系统管理员" },
  { value: "purchase", label: "采购" },
  { value: "asset_admin", label: "资产管理员" },
  { value: "it_engineer", label: "IT工程师" },
  { value: "finance", label: "财务" },
  { value: "employee", label: "普通员工" },
];

const ASSIGN_ROLES = new Set(["admin", "asset_admin", "it_engineer"]);
const RETURN_APPROVE_ROLES = new Set(["admin", "asset_admin", "it_engineer"]);
const DATA_MANAGE_ROLES = new Set(["admin", "asset_admin", "it_engineer", "purchase", "finance"]);
const ASSET_EDIT_ROLES = new Set(["asset_admin", "it_engineer"]);
const NO_ASSIGN_ROLES = new Set(["purchase", "finance"]);
const NO_IMPORT_ROLES = new Set(["purchase", "finance"]);

const OWNERSHIP_NAME = {
  public: "公共资产",
  personal: "个人资产",
};

function getRoleLabel(role) {
  if (!role) return "-";
  return ROLE_LABELS[role] || role;
}

function getOwnershipName(ownership) {
  if (!ownership) return "公共资产";
  return OWNERSHIP_NAME[ownership] || "公共资产";
}

function refreshRoleLabelTexts() {
  if (typeof document === "undefined") return;
  const elements = document.querySelectorAll("[data-role-label], [data-role-labels]");
  elements.forEach((el) => {
    const role = el.dataset.roleLabel;
    const rolesList = el.dataset.roleLabels;
    if (rolesList) {
      const roleKeys = rolesList.split(",").map((r) => r.trim()).filter(Boolean);
      if (roleKeys.length) {
        const prefix = el.dataset.rolePrefix || "";
        const suffix = el.dataset.roleSuffix || "";
        el.textContent = `${prefix}${roleKeys.map(getRoleLabel).join("/")}${suffix}`;
        return;
      }
    }
    if (role) {
      el.textContent = getRoleLabel(role);
    }
  });
}

function refreshNavRoleBadges() {
  if (typeof document === "undefined") return;
  const badges = document.querySelectorAll(".nav-role-badge");
  badges.forEach((el) => {
    const role = el.dataset.roleName;
    el.textContent = getRoleLabel(role);
  });
  refreshRoleLabelTexts();
}

function applyRoleLabels(newLabels = {}) {
  if (!newLabels || typeof newLabels !== "object") return;
  ROLE_LABELS = { ...ROLE_LABELS, ...newLabels };
  ROLE_OPTIONS.forEach((opt) => {
    if (newLabels[opt.value]) {
      opt.label = newLabels[opt.value];
    }
  });
  const cfg = (typeof window !== "undefined" && window.roleConfig) ? window.roleConfig : undefined;
  if (cfg) {
    Object.keys(cfg).forEach((key) => {
      if (newLabels[key]) {
        cfg[key].label = newLabels[key];
      }
    });
  }
  refreshNavRoleBadges();
  refreshRoleLabelTexts();
}

async function loadRoleLabels() {
  // 未登录的公开页面（如批量领用）不需要拉取角色标签，避免 401 干扰
  const roleAttr = typeof document !== "undefined" && document.body ? document.body.dataset.role : "";
  if (!roleAttr) return;
  try {
    const res = await fetchJSON("/api/role-labels");
    if (res.data && res.data.code === 0) {
      const labels = res.data.data || res.data || {};
      applyRoleLabels(labels);
    }
  } catch (err) {
    // ignore silently
  }
}

function getCurrentRole() {
  if (typeof document === "undefined" || !document.body) {
    return "";
  }
  return document.body.dataset.role || "";
}

function getCurrentRoles() {
  if (typeof document === "undefined" || !document.body) {
    return [];
  }
  const raw = document.body.dataset.roles || "";
  return raw
    .split(",")
    .map((r) => r.trim())
    .filter(Boolean);
}

function getCurrentUserId() {
  if (typeof document === "undefined" || !document.body) {
    return 0;
  }
  const value = Number(document.body.dataset.userId);
  return Number.isFinite(value) ? value : 0;
}

const STEP_HANDLE_URL = {
  2: (id) => `/workflow/${id}/asset-receive`,
  3: (id) => `/workflow/${id}/it-assign`,
  4: (id) => `/workflow/${id}/purchase-reimbursement`,
  5: (id) => `/workflow/${id}/finance-card`,
};


// qs 查询选择器


function qs(selector, scope = document) {
  return scope.querySelector(selector);
}


// qsa 查询选择器 (all)


function qsa(selector, scope = document) {
  return Array.from(scope.querySelectorAll(selector));
}


// escapeHTML


function escapeHTML(value) {
  if (value == null) return "";
  return String(value)
    .replace(/&/g, "&amp;")
    .replace(/</g, "&lt;")
    .replace(/>/g, "&gt;")
    .replace(/"/g, "&quot;")
    .replace(/'/g, "&#39;");
}

// 通用模板渲染：支持 [[key]] 替换及 [[#if key]]...[[/if]] 条件块


// renderTemplate


function renderTemplate(tpl, replacements = {}) {
  if (!tpl) return "";
  let html = tpl;
  html = html.replace(/\[\[#if (.+?)\]\]([\s\S]*?)\[\[\/if\]\]/g, (_, key, content) => {
    const val = replacements[key];
    return val ? content : "";
  });
  Object.entries(replacements).forEach(([key, value]) => {
    html = html.replace(new RegExp(`\\[\\[${key}\\]\\]`, "g"), value ?? "");
  });
  return html;
}

// 兜底：确保全局可用，避免特定页面未定义报错
window.renderTemplate = renderTemplate;


// 部门/用户工具函数


function getDepartmentDisplayName(dept) {
  if (!dept) return "";
  return dept.full_path || dept.fullPath || dept.name || dept.Name || dept.code || dept.Code || "";
}

function getUserDepartmentName(user) {
  if (!user) return "";
  const dept = user.department || user.Department || null;
  const primaryName = getDepartmentDisplayName(dept);
  if (primaryName) return primaryName;
  const depts = Array.isArray(user.departments) ? user.departments : [];
  const primaryId = user.department_id;
  const primary = depts.find(department => String(department.id_str || department.id) === String(primaryId));
  return getDepartmentDisplayName(primary) || depts.map(getDepartmentDisplayName).find(Boolean) || "";
}

function buildUserSearchText(user) {
  if (!user) return "";
  const username = (user.username || "").toLowerCase();
  const realName = (user.real_name || user.realName || "").toLowerCase();
  const depts = Array.isArray(user.departments) ? user.departments : [];
  const dept = [getUserDepartmentName(user), ...depts.map(getDepartmentDisplayName)].join(" ").toLowerCase();
  const email = (user.email || "").toLowerCase();
  const phone = (user.phone || user.mobile || "").toLowerCase();
  // Include pinyin-like search for Chinese names (simple approximation)
  const pinyinApprox = realName.replace(/[^\w\s]/g, '').replace(/\s+/g, '');
  return `${username} ${realName} ${dept} ${email} ${phone} ${pinyinApprox}`.trim();
}

function searchUsersWithScore(query, users, selectedIds = []) {
  if (!query || !users.length) return [];
  
  const keyword = query.toLowerCase().trim();
  const results = users
    .filter(user => !selectedIds.includes(getUserIdValue(user)))
    .map(user => {
      const searchText = buildUserSearchText(user);
      let score = 0;
      
      // Exact matches get highest score
      if (user.username && user.username.toLowerCase() === keyword) score += 100;
      if (user.real_name && user.real_name.toLowerCase() === keyword) score += 100;
      
      // Prefix matches get high score
      if (user.username && user.username.toLowerCase().startsWith(keyword)) score += 80;
      if (user.real_name && user.real_name.toLowerCase().startsWith(keyword)) score += 80;
      
      // Contains matches get medium score
      if (searchText.includes(keyword)) score += 50;
      
      // Department matches get lower score
      const dept = getUserDepartmentName(user).toLowerCase();
      if (dept.includes(keyword)) score += 30;
      
      // Email/phone matches get bonus
      if (user.email && user.email.toLowerCase().includes(keyword)) score += 20;
      if ((user.phone || user.mobile) && (user.phone || user.mobile).includes(keyword)) score += 20;
      
      return { user, score };
    })
    .filter(item => item.score > 0)
    .sort((a, b) => b.score - a.score)
    .slice(0, 10)
    .map(item => item.user);
  
  return results;
}

function getAssetPendingDepartment(asset) {
  if (!asset) return null;
  return asset.pending_department || asset.pendingDepartment || null;
}

function getAssetResponsibleDepartment(asset) {
  if (!asset) return null;
  return asset.responsible_department || asset.responsibleDepartment || null;
}

function getAssetDepartmentInfo(asset) {
  const pendingDeptName = getDepartmentDisplayName(getAssetPendingDepartment(asset));
  const responsibleDeptName = getDepartmentDisplayName(getAssetResponsibleDepartment(asset));
  const pendingUserDeptName = getUserDepartmentName(asset?.pending_user || asset?.pendingUser || null);
  const responsibleUserDeptName = getUserDepartmentName(asset?.responsible_user || asset?.responsibleUser || null);
  const departmentDisplay =
    pendingUserDeptName ||
    pendingDeptName ||
    responsibleUserDeptName ||
    responsibleDeptName ||
    "-";
  return {
    hasPendingDept: Boolean(pendingUserDeptName || pendingDeptName),
    departmentDisplay,
  };
}


// 通用工具函数


function toggle(element, show) {
  if (!element) return;
  element.classList[show ? "remove" : "add"]("hidden");
}

function debounce(fn, delay = 300) {
  let timer;
  return function (...args) {
    clearTimeout(timer);
    timer = setTimeout(() => fn.apply(this, args), delay);
  };
}

function getCategoryName(value) {
  if (!value) return "-";
  return CATEGORY_NAME[value] || value;
}

function getCategoryCode(value) {
  const normalized = String(value || "").trim();
  if (!normalized) return "OT";
  const upper = normalized.toUpperCase();
  const directMap = {
    台式机: "PC",
    笔记本: "NB",
    显示器: "MON",
    打印机: "PTR",
    投影仪: "PRJ",
    服务器: "SVR",
    "服务器(机架式)": "SVR",
    工作站: "WST",
    DESKTOP: "PC",
    LAPTOP: "NB",
    DISPLAY: "MON",
    MONITOR: "MON",
    PRINTER: "PTR",
    PROJECTOR: "PRJ",
    SERVER: "SVR",
    WORKSTATION: "WST",
    INDUSTRIAL_PC: "WST",
    NETWORK: "SW",
    OTHER: "WST",
  };
  if (directMap[normalized]) return directMap[normalized];
  if (directMap[upper]) return directMap[upper];
  if (/^[A-Z0-9_]+$/.test(upper)) return upper;
  return "OT";
}

function formatDate(value) {
  if (!value) return "-";
  const date = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(date.getTime())) {
    return String(value);
  }
  return date.toISOString().slice(0, 10);
}

function parseJSONDataset(value, fallback = []) {
  if (!value) return fallback;
  try {
    return JSON.parse(value);
  } catch (err) {
    return fallback;
  }
}

async function fetchWorkflowFormData(workflowId) {
  if (!workflowId) return {};
  try {
    const { data } = await fetchJSON(`/api/workflow/${workflowId}`);
    const workflowData = data && (data.data || data);
    return (workflowData && workflowData.form_data) || {};
  } catch (err) {
    return {};
  }
}


// 采购/领用渲染工具


function renderPurchaseAssetSummary(tbody, list) {
  if (!tbody) return;
  if (!Array.isArray(list) || !list.length) {
    tbody.innerHTML =
      '<tr><td colspan="6" class="px-4 py-3 text-center text-gray-500">该采购申请没有资产记录</td></tr>';
    return;
  }
  const tpl = document.getElementById("tpl-purchase-asset-row")?.innerHTML || "";
  tbody.innerHTML = list
    .map((item) => {
      const quantity = Number(item.quantity) || 1;
      const price = Number(item.price) || 0;
      const warrantyYears = Number(item.warranty_years) || 0;
      return renderTemplate(tpl, {
        name: escapeHTML(item.name || "-"),
        category: escapeHTML(getCategoryName(item.category)),
        quantity,
        price: price.toFixed(2),
        purchase_request_no: escapeHTML(item.purchase_request_no || "-"),
        warranty_years: warrantyYears > 0 ? `${warrantyYears}年` : "-",
      });
    })
    .join("");
}

function fillPurchaseSection(formData) {
  const setText = (id, value) => {
    const el = document.getElementById(id);
    if (el) el.textContent = String(value ?? "-");
  };
  const getPurchaseOrderDisplay = (data) => {
    if (!data || typeof data !== "object") return "-";
    const directOrderNo = String(data.purchase_order_no || "").trim();
    if (directOrderNo) return directOrderNo;

    const directRequestNo = String(data.purchase_request_no || "").trim();
    if (directRequestNo) return directRequestNo;

    const list = Array.isArray(data.asset_list) ? data.asset_list : [];
    const nos = Array.from(
      new Set(
        list
          .map((item) => String((item && item.purchase_request_no) || "").trim())
          .filter(Boolean)
      )
    );
    if (nos.length === 0) return "-";
    return nos.join("、");
  };
  if (!formData) return;
  setText("purchaseContractName", formData.contract_name || "-");
  setText("purchaseContractNo", formData.contract_no || "-");
  setText("purchaseOrderNo", getPurchaseOrderDisplay(formData));
  setText("purchaseSupplier", formData.supplier || "-");
  setText("purchaseSupplierAddress", formData.supplier_address || "-");
  setText("purchaseSupplierContact", formData.supplier_contact || "-");
  setText("purchaseSupplierPhone", formData.supplier_phone || "-");

  const checklist = document.getElementById("purchaseCheckList");
  if (checklist) {
    const map = {
      checkAppearance: formData.check_appearance,
      checkAttachment: formData.check_attachment,
      checkConfig: formData.check_config,
      checkSafety: formData.check_safety,
      checkAftersale: formData.check_aftersale,
      checkFunction: formData.check_function,
      checkPerformance: formData.check_performance,
      checkCompatibility: formData.check_compatibility,
      checkOther: formData.check_other,
    };
    Object.entries(map).forEach(([id, val]) => {
      const el = document.getElementById(id);
      if (el) el.textContent = String(val ?? "-");
    });
  }
}

function fillPurchaseReimbursementSection(formData) {
  const setText = (id, value) => {
    const el = document.getElementById(id);
    if (el) el.textContent = String(value ?? "-");
  };
  if (!formData) return;
  setText("reimbursementNoView", formData.reimbursement_no || "-");
  setText(
    "reimbursementAmountView",
    hasMeaningfulValue(formData.reimbursement_amount)
      ? Number(formData.reimbursement_amount).toFixed(2)
      : "-"
  );
  setText("reimbursementDateView", formData.reimbursement_date || "-");
  setText("reimbursementContractNoView", formData.contract_no || "-");
  setText("reimbursementAttachmentView", formData.reimbursement_attachment || "-");
  setText("reimbursementCommentView", formData.reimbursement_comment || "-");
}

function renderReceiveResultCards(container, details) {
  if (!container) return;
  if (!Array.isArray(details) || !details.length) {
    container.innerHTML = '<p class="text-gray-500">暂无上一步录入结果</p>';
    return;
  }
  const tpl = document.getElementById("tpl-receive-result-card")?.innerHTML;
  if (tpl) {
    container.innerHTML = details
      .map((item, idx) =>
        renderTemplate(tpl, {
          order: item.order || idx + 1,
          name: escapeHTML(item.name || "-"),
          category: escapeHTML(getCategoryName(item.category)),
          assetNo: escapeHTML(item.asset_no || "-"),
          brand: escapeHTML(item.brand || "-"),
          model: escapeHTML(item.model || "-"),
          sn: escapeHTML(item.sn || "-"),
          comment: escapeHTML(item.comment || ""),
        })
      )
      .join("");
    return;
  }
  const frag = document.createDocumentFragment();
  details.forEach((item, idx) => {
    const card = document.createElement("div");
    card.className = "border border-gray-200 rounded-lg p-3 text-sm";

    const row = document.createElement("div");
    row.className = "flex justify-between";
    const left = document.createElement("span");
    left.className = "text-gray-500";
    left.textContent = `资产${item.order || idx + 1}`;
    const right = document.createElement("span");
    right.textContent = getCategoryName(item.category);
    row.append(left, right);

    const name = document.createElement("div");
    name.className = "mt-1 text-gray-700";
    name.textContent = item.name || "-";

    const info = document.createElement("div");
    info.className = "mt-1 text-gray-500";
    info.textContent = `编码：${item.asset_no || "-"} / 品牌：${item.brand || "-"} / 型号：${item.model || "-"} / SN：${item.sn || "-"}`;

    card.append(row, name, info);
    if (item.comment) {
      const comment = document.createElement("div");
      comment.className = "mt-1 text-gray-500";
      comment.textContent = `备注：${item.comment}`;
      card.appendChild(comment);
    }

    frag.appendChild(card);
  });
  container.innerHTML = "";
  container.appendChild(frag);
}

function renderITAssignResultCards(container, details) {
  if (!container) return;
  if (!Array.isArray(details) || !details.length) {
    container.innerHTML = '<p class="text-gray-500">暂无 IT 分配记录</p>';
    return;
  }
  const tpl = document.getElementById("tpl-it-assign-result-card")?.innerHTML;
  if (tpl) {
    container.innerHTML = details
      .map((item, idx) =>
        renderTemplate(tpl, {
          order: item.order || idx + 1,
          name: escapeHTML(item.name || "-"),
          category: escapeHTML(getCategoryName(item.category)),
          assetNo: escapeHTML(item.asset_no || item.assetNo || "-"),
          cpu: escapeHTML(item.cpu || "-"),
          memory: escapeHTML(item.memory || "-"),
          storage: escapeHTML(item.storage || "-"),
          gpu: escapeHTML(item.gpu || "-"),
          itComment: escapeHTML(item.it_comment || item.comment || ""),
        })
      )
      .join("");
    return;
  }
  const frag = document.createDocumentFragment();
  details.forEach((item, idx) => {
    const card = document.createElement("div");
    card.className = "border border-gray-200 rounded-lg p-3 text-sm";

    const row = document.createElement("div");
    row.className = "flex justify-between";
    const left = document.createElement("span");
    left.className = "text-gray-500";
    left.textContent = `资产${item.order || idx + 1}`;
    const right = document.createElement("span");
    right.textContent = getCategoryName(item.category);
    row.append(left, right);

    const name = document.createElement("div");
    name.className = "mt-1 text-gray-700";
    name.textContent = item.name || "-";

    const info = document.createElement("div");
    info.className = "mt-1 text-gray-500";
    info.textContent = `编码：${item.asset_no || item.assetNo || "-"}`;

    const spec = document.createElement("div");
    spec.className = "mt-1 text-gray-500";
    spec.textContent = `CPU：${item.cpu || "-"}，内存：${item.memory || "-"}，存储：${item.storage || "-"}，显卡：${item.gpu || "-"}`;

    card.append(row, name, info, spec);
    if (item.it_comment || item.comment) {
      const comment = document.createElement("div");
      comment.className = "mt-1 text-gray-500";
      comment.textContent = `备注：${item.it_comment || item.comment || ""}`;
      card.appendChild(comment);
    }

    frag.appendChild(card);
  });
  container.innerHTML = "";
  container.appendChild(frag);
}

function expandAssetEntries(baseList, detailList = []) {
  const entries = [];
  if (!Array.isArray(baseList) || !baseList.length) {
    return entries;
  }
  let counter = 1;
  baseList.forEach((item) => {
    const quantity = Number(item.quantity) || 1;
    for (let i = 0; i < quantity; i++) {
      const detail = detailList[counter - 1] || {};
      const resolvedCategory = String(detail.category || item.category || "").trim();
      entries.push({
        index: counter - 1,
        order: counter,
        name: item.name || `资产${counter}`,
        category: resolvedCategory,
        base: item,
        detail,
      });
      counter++;
    }
  });
  return entries;
}

async function fetchJSON(url, options = {}) {
  const opts = { ...options };
  opts.headers = opts.headers || {};
  if (opts.body && !(opts.body instanceof FormData) && !opts.headers["Content-Type"]) {
    opts.headers["Content-Type"] = "application/json";
  }
  if (!opts.credentials) {
    opts.credentials = "include";
  }
  // CSRF 保护：POST/PUT/DELETE 请求自动携带 CSRF token
  if (opts.method && opts.method.toUpperCase() !== "GET" && opts.method.toUpperCase() !== "HEAD") {
    const csrfToken = getCookie("csrf_token") || document.querySelector('meta[name="csrf-token"]')?.content || "";
    if (csrfToken) {
      opts.headers["X-CSRF-Token"] = csrfToken;
    }
  }

  const res = await fetch(url, opts);
  const data = await res.json().catch(() => ({}));
  return { ok: res.ok, data };
}

function getCookie(name) {
  const match = document.cookie.match(new RegExp("(^| )" + name + "=([^;]+)"));
  return match ? match[2] : "";
}

function downloadFile(url, filename = 'download') {
  const a = document.createElement('a');
  a.href = url;
  a.download = filename;
  document.body.appendChild(a);
  a.click();
  document.body.removeChild(a);
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
// 兼容外部直接调用
if (typeof window !== 'undefined') {
  window.downloadFile = window.downloadFile || downloadFile;
}

async function acceptAsset(assetId) {
  if (!assetId) return false;
  try {
    const { data } = await fetchJSON(`/api/assets/${assetId}/accept`, { method: "POST" });
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "接受资产失败");
    }
    modalAlert("资产已接受").catch(() => {});
    return true;
  } catch (err) {
    modalAlert(err.message || "接受资产失败").catch(() => {});
    return false;
  }
}

async function requestReturn(assetId, remark = "") {
  if (!assetId) return false;
  try {
    const payload = { remark: remark != null ? remark.trim() : "" };
    const { data } = await fetchJSON(`/api/assets/${assetId}/request-return`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "提交归还申请失败");
    }
    modalAlert("归还申请已提交，等待管理员确认").catch(() => {});
    return true;
  } catch (err) {
    modalAlert(err.message || "提交归还申请失败").catch(() => {});
    return false;
  }
}

async function confirmReturn(assetId, location, remark = "") {
  if (!assetId) return false;
  const payload = {
    location: location ? location.trim() : "",
    remark: remark != null ? remark.trim() : "",
  };
  if (!payload.location) {
    modalAlert("请填写归库后的存放位置").catch(() => {});
    return false;
  }
  try {
    const { data } = await fetchJSON(`/api/assets/${assetId}/confirm-return`, {
      method: "POST",
      body: JSON.stringify(payload),
    });
    if (!data || data.code !== 0) {
      throw new Error((data && data.message) || "确认归还失败");
    }
    modalAlert("资产归还已确认").catch(() => {});
    return true;
  } catch (err) {
    modalAlert(err.message || "确认归还失败").catch(() => {});
    return false;
  }
}


// SPEC_PLACEHOLDERS — 规格字段占位提示
const SPEC_PLACEHOLDERS = {
  memory: "例如：8GB",
  storage: "例如：512GB SSD",
  gpu: "例如：RTX 4050",
};


// downloadBlob


function downloadBlob(blob, filename) {
  const url = URL.createObjectURL(blob);
  const link = document.createElement("a");
  link.href = url;
  link.download = filename;
  document.body.appendChild(link);
  link.click();
  document.body.removeChild(link);
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
