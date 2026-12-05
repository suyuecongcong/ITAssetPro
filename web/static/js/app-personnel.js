// 用户管理页


function initUsersPage() {
  const tableBody = qs("#userTableBody");
  const userRowTemplate = qs("#userRowTemplate");
  const userEmptyTemplate = qs("#userEmptyTemplate");
  if (!tableBody) return;

  const statusBox = qs("#userStatusBox");
  const pageInfo = qs("#userPageInfo");
  const keywordInput = qs("#userKeywordInput");
  const userSearchBtn = qs("#userSearchBtn");
  const userClearSearchBtn = qs("#userClearSearchBtn");
  const pageSizeSelect = qs("#userPageSize");
  const prevPageBtn = qs("#userPrevPageBtn");
  const nextPageBtn = qs("#userNextPageBtn");
  const addUserBtn = qs("#addUserBtn");
  const reloadUsersBtn = qs("#reloadUsersBtn");
  const userModal = qs("#userModal");
  const resetModal = qs("#resetPasswordModal");
  const userForm = qs("#userForm");
  const userFormError = qs("#userFormError");
  const userModalTitle = qs("#userModalTitle");
  const usernameInput = qs("#userUsername");
  const passwordGroup = qs("#userPasswordGroup");
  const passwordInput = qs("#userPassword");
  const realNameInput = qs("#userRealName");
  const emailInput = qs("#userEmail");
  const phoneInput = qs("#userPhone");
  const roleSelect = qs("#userRole");
  const deptSelect = qs("#userDepartment");
  const statusGroup = qs("#userStatusGroup");
  const statusSelect = qs("#userStatus");
  const userSaveBtn = qs("#userSaveBtn");
  const resetForm = qs("#resetPasswordForm");
  const resetPasswordInput = qs("#resetPasswordInput");
  const resetPasswordError = qs("#resetPasswordError");

  const state = {
    users: [],
    departments: [],
    editingUserId: null,
    resettingUserId: null,
    keyword: "",
    page: 1,
    pageSize: 100,
    total: 0,
  };

  const getUserIdValue = (user) => {
    if (!user) return "";
    return user.id_str || user.id;
  };

  function showStatus(type, message) {
    if (!statusBox) return;
    if (!message) {
      statusBox.classList.add("hidden");
      statusBox.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    statusBox.className = `mb-4 px-4 py-3 rounded-xl text-sm ${styles[type] || styles.info}`;
    statusBox.textContent = message;
    statusBox.classList.remove("hidden");
  }

  function showWecomTreeStatus(type, message) {
    if (!wecomDeptTreeStatus) return;
    if (!message) {
      wecomDeptTreeStatus.classList.add("hidden");
      wecomDeptTreeStatus.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    wecomDeptTreeStatus.className = `mb-2 text-xs px-3 py-2 rounded-lg ${styles[type] || styles.info}`;
    wecomDeptTreeStatus.textContent = message;
    wecomDeptTreeStatus.classList.remove("hidden");
  }

  function renderWecomDeptTree() {
    if (!wecomDeptTreeEl) return;

    const tplRoot = document.getElementById("tpl-wecom-dept-root")?.innerHTML || "";
    const tplChildren = document.getElementById("tpl-wecom-dept-children")?.innerHTML || "";
    const tplNode = document.getElementById("tpl-wecom-dept-node")?.innerHTML || "";
    const tplEmpty = document.getElementById("tpl-wecom-dept-empty")?.innerHTML || "";
    const tplTag = document.getElementById("tpl-wecom-dept-tag")?.innerHTML || "";
    const tplCaret = document.getElementById("tpl-wecom-dept-caret")?.innerHTML || "";
    const tplCaretLeaf = document.getElementById("tpl-wecom-dept-caret-leaf")?.innerHTML || "";

    const tree = state.wecomDepartmentsTree || [];
    if (!tree.length) {
      wecomDeptTreeEl.innerHTML = tplEmpty || "";
      if (wecomDeptTreeCount) wecomDeptTreeCount.textContent = "";
      return;
    }

    const getTag = (level) => {
      const meta =
        level === 0
          ? { tagClass: "ml-2 text-xs px-2 py-0.5 rounded-full bg-slate-100 text-slate-700", tagText: "一级" }
          : level === 1
          ? { tagClass: "ml-2 text-xs px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-700", tagText: "二级" }
          : { tagClass: "ml-2 text-xs px-2 py-0.5 rounded-full bg-blue-100 text-blue-700", tagText: "子级" };
      return tplTag ? renderTemplate(tplTag, meta) : "";
    };

    const renderNode = (node, level = 0) => {
      const label = escapeHTML(node.name || `部门 ${node.id}`);
      const children = Array.isArray(node.children) ? node.children : [];
      const expanded = !!state.wecomExpandedIds[node.id];
      const hasChildren = children.length > 0;

      const caret = hasChildren
        ? renderTemplate(tplCaret, { id: escapeHTML(node.id), rotate: expanded ? "rotate-90" : "" })
        : tplCaretLeaf;

      const childHtml = hasChildren && expanded
        ? renderTemplate(tplChildren, {
            children: children.map((child) => renderNode(child, level + 1)).join(""),
          })
        : "";

      return renderTemplate(tplNode, {
        caret,
        label,
        tag: getTag(level),
        id: escapeHTML(node.id),
        indent: String(level * 8),
        childList: childHtml,
      });
    };

    wecomDeptTreeEl.innerHTML = renderTemplate(tplRoot, {
      children: tree.map((n) => renderNode(n, 0)).join(""),
    });

    if (wecomDeptTreeCount) wecomDeptTreeCount.textContent = `共 ${state.wecomDepartments.length} 个部门`;
    wecomDeptTreeEl.querySelectorAll(".wecom-tree-toggle").forEach((btn) => {
      btn.addEventListener("click", () => {
        const id = btn.dataset.toggleId;
        if (!id) return;
        state.wecomExpandedIds[id] = !state.wecomExpandedIds[id];
        renderWecomDeptTree();
      });
    });
  }

  async function loadWecomDeptTree(force = false) {
    if (!wecomDeptTreeEl) return;
    try {
      showWecomTreeStatus("info", "正在加载企业微信部门树...");
      if (!force && state.wecomDepartmentsTree.length) {
        renderWecomDeptTree();
        showWecomTreeStatus("success", "已加载企业微信部门树");
        return;
      }
      const response = await fetchJSON("/api/wecom/departments");
      if (!response.data || response.data.code !== 0) {
        throw new Error((response.data && response.data.message) || "加载企业微信部门失败");
      }
      const payload = response.data.data || {};
      state.wecomDepartments = payload.departments || payload.data || payload.department || [];
      state.wecomDepartmentsTree = payload.departments_tree || payload.tree || [];
      state.wecomExpandedIds = {}; // 默认收起
      renderWecomDeptTree();
      showWecomTreeStatus("success", `已加载 ${state.wecomDepartments.length} 个部门`);
    } catch (err) {
      state.wecomDepartments = [];
      state.wecomDepartmentsTree = [];
      renderWecomDeptTree();
      showWecomTreeStatus("error", err.message || "企业微信部门加载失败");
    }
  }

  function updatePageInfo() {
    if (!pageInfo) return;
    const total = Number(state.total) || 0;
    const page = Number(state.page) || 1;
    const pageSize = Number(state.pageSize) || 20;
    const totalPages = Math.max(1, Math.ceil(total / pageSize) || 1);
    pageInfo.textContent = `共 ${total} 条 · ${totalPages} 页 · 当前第 ${page} 页`;

    if (prevPageBtn) {
      prevPageBtn.disabled = page <= 1;
      prevPageBtn.classList[page <= 1 ? "add" : "remove"]("opacity-50");
      prevPageBtn.classList[page <= 1 ? "add" : "remove"]("cursor-not-allowed");
    }
    if (nextPageBtn) {
      nextPageBtn.disabled = page >= totalPages;
      nextPageBtn.classList[page >= totalPages ? "add" : "remove"]("opacity-50");
      nextPageBtn.classList[page >= totalPages ? "add" : "remove"]("cursor-not-allowed");
    }
  }

  function setModalVisible(modal, visible) {
    if (!modal) return;
    modal.classList[visible ? "remove" : "add"]("hidden");
    modal.classList[visible ? "add" : "remove"]("flex");
  }

  function closeUserModal() {
    setModalVisible(userModal, false);
    state.editingUserId = null;
    if (userFormError) {
      userFormError.classList.add("hidden");
      userFormError.textContent = "";
    }
  }

  function closeResetModal() {
    setModalVisible(resetModal, false);
    state.resettingUserId = null;
    if (resetPasswordError) {
      resetPasswordError.classList.add("hidden");
      resetPasswordError.textContent = "";
    }
    if (resetPasswordInput) {
      resetPasswordInput.value = "";
    }
  }

  qsa("[data-close-user-modal]").forEach((btn) => btn.addEventListener("click", closeUserModal));
  qsa("[data-close-reset-modal]").forEach((btn) => btn.addEventListener("click", closeResetModal));

  if (userModal) {
    userModal.addEventListener("click", (evt) => {
      if (evt.target === userModal) {
        closeUserModal();
      }
    });
  }
  if (resetModal) {
    resetModal.addEventListener("click", (evt) => {
      if (evt.target === resetModal) {
        closeResetModal();
      }
    });
  }

  function populateDepartmentOptions() {
    if (!deptSelect) return;
    const options = ["<option value=\"\">未分配</option>"];
    const list = Array.isArray(state.departments) ? state.departments : [];
    list.forEach((dept) => {
      options.push(`<option value="${dept.id}">${escapeHTML(dept.name || dept.code || `部门${dept.id}`)}</option>`);
    });
    deptSelect.innerHTML = options.join("");
  }

  async function loadDepartments() {
    try {
      const { data } = await fetchJSON("/api/departments");
      if (!data) {
        throw new Error("未获取到部门信息");
      }
      const payload = Array.isArray(data.data) ? data.data : Array.isArray(data) ? data : [];
      state.departments = payload;
      populateDepartmentOptions();
    } catch (err) {
      showStatus("error", err.message || "加载部门信息失败");
    }
  }

  function renderUsers() {
    if (!tableBody) return;
    const tpl = qs("#userRowTemplate");
    if (!state.users.length) {
      tableBody.innerHTML = '<tr><td colspan="7" class="px-6 py-8 text-center text-gray-500">暂无用户数据</td></tr>';
      return;
    }
    if (!tpl || !tpl.content) return;

    const frag = document.createDocumentFragment();
    state.users.forEach((user) => {
      const clone = tpl.content.firstElementChild.cloneNode(true);
      const deptName = getUserDepartmentName(user) || "-";
      const email = user.email || "-";
      const phone = user.phone || "-";
      const wxAccount = user.wx_userid || user.wx_user_id || "-";
      const statusTag = user.status === "active" ? "bg-green-100 text-green-800" : "bg-red-100 text-red-800";
      const statusLabel = user.status === "active" ? "正常" : "禁用";
      const userId = user.id_str || user.id;

      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) el.textContent = text;
      };
      setText(".js-user-username", user.username || "");
      setText(".js-user-realname", user.real_name || "-");
      setText(".js-user-wx", wxAccount || "-");
      setText(".js-user-email", email);
      setText(".js-user-phone", phone);

      const roleEl = clone.querySelector(".js-user-role");
      if (roleEl) roleEl.textContent = getRoleLabel(user.role);

      const statusEl = clone.querySelector(".js-user-status");
      if (statusEl) {
        statusEl.textContent = statusLabel;
        statusEl.className = `js-user-status px-2 py-1 text-xs rounded-full ${statusTag}`;
      }

      const editBtn = clone.querySelector(".js-user-edit");
      const resetBtn = clone.querySelector(".js-user-reset");
      const delBtn = clone.querySelector(".js-user-delete");
      [editBtn, resetBtn, delBtn].forEach((btn) => {
        if (btn) btn.dataset.userId = userId;
      });

      frag.appendChild(clone);
    });
    tableBody.innerHTML = "";
    tableBody.appendChild(frag);
  }

  function findUserById(id) {
    if (!id) return null;
    return state.users.find((user) => String(user.id) === String(id) || String(user.id_str) === String(id));
  }

  function setFormError(message) {
    if (!userFormError) return;
    if (!message) {
      userFormError.classList.add("hidden");
      userFormError.textContent = "";
      return;
    }
    userFormError.textContent = message;
    userFormError.classList.remove("hidden");
  }

  function openCreateModal() {
    state.editingUserId = null;
    if (userModalTitle) {
      userModalTitle.textContent = "新增用户";
    }
    if (usernameInput) {
      usernameInput.value = "";
      usernameInput.disabled = false;
    }
    if (passwordInput) {
      passwordInput.value = "";
    }
    if (realNameInput) realNameInput.value = "";
    if (emailInput) emailInput.value = "";
    if (phoneInput) phoneInput.value = "";
    if (roleSelect) roleSelect.value = "employee";
    if (deptSelect) deptSelect.value = "";
    if (statusSelect) statusSelect.value = "active";
    if (passwordGroup) passwordGroup.classList.remove("hidden");
    if (statusGroup) statusGroup.classList.add("hidden");
    setFormError("");
    setModalVisible(userModal, true);
  }

  function openEditModal(user) {
    if (!user) return;
    state.editingUserId = getUserIdValue(user);
    if (userModalTitle) {
      userModalTitle.textContent = `编辑用户 - ${user.real_name || user.username}`;
    }
    if (usernameInput) {
      usernameInput.value = user.username || "";
      usernameInput.disabled = true;
    }
    if (passwordInput) passwordInput.value = "";
    if (realNameInput) realNameInput.value = user.real_name || "";
    if (emailInput) emailInput.value = user.email || "";
    if (phoneInput) phoneInput.value = user.phone || "";
    if (roleSelect) roleSelect.value = user.role || "employee";
    if (deptSelect) {
      const deptId = (user.department && user.department.id) || user.department_id || "";
      deptSelect.value = deptId ? String(deptId) : "";
    }
    if (statusSelect) statusSelect.value = user.status || "active";
    if (passwordGroup) passwordGroup.classList.add("hidden");
    if (statusGroup) statusGroup.classList.remove("hidden");
    setFormError("");
    setModalVisible(userModal, true);
  }

  function openResetModal(user) {
    if (!user) return;
    state.resettingUserId = getUserIdValue(user);
    if (resetPasswordInput) resetPasswordInput.value = "";
    if (resetPasswordError) {
      resetPasswordError.classList.add("hidden");
      resetPasswordError.textContent = "";
    }
    setModalVisible(resetModal, true);
  }

  async function loadUsers() {
    if (tableBody) {
      tableBody.innerHTML = '<tr><td colspan="7" class="px-6 py-6 text-center text-gray-400">正在加载...</td></tr>';
    }
    try {
      let url = `/api/users?page=${encodeURIComponent(state.page)}&page_size=${encodeURIComponent(state.pageSize)}`;
      if (state.keyword) {
        url += `&keyword=${encodeURIComponent(state.keyword)}`;
      }
      const { data } = await fetchJSON(url);
      if (!data) {
        throw new Error("加载用户列表失败");
      }
      state.users = data.data || [];
      state.total = Number(data.total) || 0;
      state.page = Number(data.page) || state.page;
      state.pageSize = Number(data.page_size) || state.pageSize;
      if (pageSizeSelect) {
        pageSizeSelect.value = String(state.pageSize);
      }
      renderUsers();
      updatePageInfo();
      showStatus("success", `已加载 ${state.users.length} 个用户`);
    } catch (err) {
      renderUsers();
      updatePageInfo();
      showStatus("error", err.message || "加载用户列表失败");
    }
  }

  const runKeywordSearch = () => {
    state.keyword = keywordInput ? keywordInput.value.trim() : "";
    state.page = 1;
    showStatus("info", "正在搜索...");
    loadUsers();
  };

  const clearKeywordSearch = () => {
    if (keywordInput) keywordInput.value = "";
    state.keyword = "";
    state.page = 1;
    showStatus("info", "正在刷新列表...");
    loadUsers();
  };

  function buildUserPayload() {
    const payload = {
      real_name: realNameInput ? realNameInput.value.trim() : "",
      email: emailInput ? emailInput.value.trim() : "",
      phone: phoneInput ? phoneInput.value.trim() : "",
      role: roleSelect ? roleSelect.value : "employee",
    };
    const deptValue = deptSelect ? deptSelect.value : "";
    if (deptValue) {
      payload.department_id = Number(deptValue);
    }
    return payload;
  }

  async function handleUserFormSubmit(event) {
    event.preventDefault();
    if (!userSaveBtn) return;
    const isEdit = !!state.editingUserId;
    const username = usernameInput ? usernameInput.value.trim() : "";
    const password = passwordInput ? passwordInput.value : "";
    const payload = buildUserPayload();

    if (!isEdit) {
      if (!username) {
        setFormError("请输入用户名");
        return;
      }
      if (!password) {
        setFormError("请输入初始密码");
        return;
      }
      payload.username = username;
      payload.password = password;
    } else {
      if (statusSelect) {
        payload.status = statusSelect.value || "active";
      }
    }

    setFormError("");
    userSaveBtn.disabled = true;
    const originalText = userSaveBtn.textContent;
    userSaveBtn.textContent = "保存中...";

    try {
      let response;
      if (isEdit) {
        response = await fetchJSON(`/api/users/${state.editingUserId}`, {
          method: "PUT",
          body: JSON.stringify(payload),
        });
      } else {
        response = await fetchJSON("/api/users", {
          method: "POST",
          body: JSON.stringify(payload),
        });
      }

      const respData = response.data;
      if (!respData || respData.code !== 0) {
        throw new Error((respData && respData.message) || "保存失败");
      }

      showStatus("success", respData.message || (isEdit ? "用户更新成功" : "用户创建成功"));
      closeUserModal();
      loadUsers();
    } catch (err) {
      setFormError(err.message || "保存失败");
    } finally {
      userSaveBtn.disabled = false;
      userSaveBtn.textContent = originalText;
    }
  }

  async function handleDeleteUser(user) {
    if (!user) return;
    const ok = await modalConfirm(`确定要删除用户 ${user.real_name || user.username} 吗？`, { danger: true, confirmText: "删除" });
    if (!ok) return;
    try {
      const response = await fetchJSON(`/api/users/${getUserIdValue(user)}`, { method: "DELETE" });
      const respData = response.data;
      if (!respData || respData.code !== 0) {
        throw new Error((respData && respData.message) || "删除失败");
      }
      showStatus("success", respData.message || "用户删除成功");
      loadUsers();
    } catch (err) {
      showStatus("error", err.message || "删除失败");
    }
  }

  async function handleResetPasswordSubmit(event) {
    event.preventDefault();
    if (!state.resettingUserId) {
      return;
    }
    const password = resetPasswordInput ? resetPasswordInput.value : "";
    if (!password) {
      if (resetPasswordError) {
        resetPasswordError.textContent = "请输入新密码";
        resetPasswordError.classList.remove("hidden");
      }
      return;
    }
    if (resetPasswordError) {
      resetPasswordError.classList.add("hidden");
      resetPasswordError.textContent = "";
    }
    try {
      const response = await fetchJSON(`/api/users/${state.resettingUserId}/reset-password`, {
        method: "POST",
        body: JSON.stringify({ password }),
      });
      const respData = response.data;
      if (!respData || respData.code !== 0) {
        throw new Error((respData && respData.message) || "重置密码失败");
      }
      showStatus("success", respData.message || "密码重置成功");
      closeResetModal();
    } catch (err) {
      if (resetPasswordError) {
        resetPasswordError.textContent = err.message || "重置失败";
        resetPasswordError.classList.remove("hidden");
      }
    }
  }

  tableBody.addEventListener("click", (event) => {
    const button = event.target.closest("[data-action]");
    if (!button) return;
    const action = button.dataset.action;
    const userId = button.dataset.userId;
    const user = findUserById(userId);

    if (action === "edit-user") {
      if (!state.departments.length) {
        loadDepartments().finally(() => openEditModal(user));
      } else {
        openEditModal(user);
      }
      return;
    }
    if (action === "reset-password") {
      openResetModal(user);
      return;
    }
    if (action === "delete-user") {
      handleDeleteUser(user);
    }
  });

  if (addUserBtn) {
    addUserBtn.addEventListener("click", () => {
      if (!state.departments.length) {
        loadDepartments().finally(() => openCreateModal());
      } else {
        openCreateModal();
      }
    });
  }

  if (reloadUsersBtn) {
    reloadUsersBtn.addEventListener("click", () => {
      showStatus("info", "正在刷新列表...");
      state.page = 1;
      loadUsers();
    });
  }

  if (userSearchBtn) {
    userSearchBtn.addEventListener("click", runKeywordSearch);
  }

  if (userClearSearchBtn) {
    userClearSearchBtn.addEventListener("click", clearKeywordSearch);
  }

  if (keywordInput) {
    keywordInput.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        runKeywordSearch();
      }
    });
  }

  if (pageSizeSelect) {
    const initPageSize = Number(pageSizeSelect.value);
    if (Number.isFinite(initPageSize) && initPageSize > 0) {
      state.pageSize = initPageSize;
    }
    const onPageSizeChanged = () => {
      const value = Number(pageSizeSelect.value);
      state.pageSize = Number.isFinite(value) && value > 0 ? value : 100;
      state.page = 1;
      showStatus("info", "正在刷新列表...");
      loadUsers();
    };
    pageSizeSelect.addEventListener("change", onPageSizeChanged);
    pageSizeSelect.addEventListener("input", onPageSizeChanged);
  }

  if (prevPageBtn) {
    prevPageBtn.addEventListener("click", () => {
      if (state.page > 1) {
        state.page -= 1;
        loadUsers();
      }
    });
  }

  if (nextPageBtn) {
    nextPageBtn.addEventListener("click", () => {
      const totalPages = Math.max(1, Math.ceil((Number(state.total) || 0) / (Number(state.pageSize) || 20)) || 1);
      if (state.page < totalPages) {
        state.page += 1;
        loadUsers();
      }
    });
  }

  if (userForm) {
    userForm.addEventListener("submit", handleUserFormSubmit);
  }

  if (resetForm) {
    resetForm.addEventListener("submit", handleResetPasswordSubmit);
  }

  loadDepartments();
  updatePageInfo();
  loadUsers();
}


// 部门管理页


function initDepartmentsPage() {
  const tableBody = qs("#departmentTableBody");
  if (!tableBody) return;

  const statusBox = qs("#departmentStatusBox");
  const totalCount = qs("#departmentTotalCount");
  const reloadBtn = qs("#reloadDepartmentsBtn");
  const deptRowTemplate = qs("#departmentRowTemplate");
  const wecomDeptTreeEl = qs("#wecomDeptTree");
  const wecomDeptTreeStatus = qs("#wecomDeptTreeStatus");
  const wecomDeptTreeCount = qs("#wecomDeptTreeCount");
  const refreshWecomDeptTreeBtn = qs("#refreshWecomDeptTree");
  const managerModal = qs("#managerModal");
  const managerForm = qs("#managerForm");
  const managerFormError = qs("#managerFormError");
  const managerModalDeptName = qs("#managerModalDeptName");
  const managerSelect = qs("#managerSelect");
  const managerSaveBtn = qs("#managerSaveBtn");
  const itModal = qs("#itEngineerModal");
  const itForm = qs("#itEngineerForm");
  const itFormError = qs("#itEngineerFormError");
  const itModalDeptName = qs("#itEngineerModalDeptName");
  const itSelect = qs("#itEngineerSelect");
  const itSaveBtn = qs("#itEngineerSaveBtn");

  const state = {
    departments: [],
    users: [],
    editingDeptId: null,
  };

  function showStatus(type, message) {
    if (!statusBox) return;
    if (!message) {
      statusBox.classList.add("hidden");
      statusBox.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    statusBox.className = `mb-4 px-4 py-3 rounded-xl text-sm ${styles[type] || styles.info}`;
    statusBox.textContent = message;
    statusBox.classList.remove("hidden");
  }

  function setModalVisible(modal, visible) {
    if (!modal) return;
    modal.classList[visible ? "remove" : "add"]("hidden");
    modal.classList[visible ? "add" : "remove"]("flex");
  }

  function closeManagerModal() {
    setModalVisible(managerModal, false);
    state.editingDeptId = null;
    if (managerFormError) {
      managerFormError.classList.add("hidden");
      managerFormError.textContent = "";
    }
  }

  qsa("[data-close-manager-modal]").forEach((btn) => btn.addEventListener("click", closeManagerModal));

  function closeITModal() {
    setModalVisible(itModal, false);
    state.editingDeptId = null;
    if (itFormError) {
      itFormError.classList.add("hidden");
      itFormError.textContent = "";
    }
  }

  qsa("[data-close-it-modal]").forEach((btn) => btn.addEventListener("click", closeITModal));

  if (managerModal) {
    managerModal.addEventListener("click", (evt) => {
      if (evt.target === managerModal) {
        closeManagerModal();
      }
    });
  }

  if (itModal) {
    itModal.addEventListener("click", (evt) => {
      if (evt.target === itModal) {
        closeITModal();
      }
    });
  }

  function populateUserOptions() {
    if (!managerSelect) return;
    const options = ["<option value=\"\">未指定</option>"];
    const list = Array.isArray(state.users) ? state.users : [];
    list.forEach((user) => {
      const label = user.real_name ? `${user.real_name} (${user.username})` : user.username;
      options.push(`<option value=\"${user.id}\">${escapeHTML(label)}</option>`);
    });
    managerSelect.innerHTML = options.join("");
  }

  function populateITOptions(selected = []) {
    if (!itSelect) return;
    const selectedSet = new Set((selected || []).map((id) => String(id)));
    const list = Array.isArray(state.users) ? state.users : [];
    itSelect.innerHTML = list
      .map((user) => {
        const label = user.real_name ? `${user.real_name} (${user.username})` : user.username;
        const selectedAttr = selectedSet.has(String(user.id)) ? " selected" : "";
        return `<option value=\"${user.id}\"${selectedAttr}>${escapeHTML(label)}</option>`;
      })
      .join("");
  }

  async function loadUsers() {
    try {
      const { data } = await fetchJSON("/api/users?page=1&page_size=1000");
      if (!data) {
        throw new Error("未获取到用户信息");
      }
      state.users = data.data || [];
      populateUserOptions();
    } catch (err) {
      showStatus("error", err.message || "加载用户信息失败");
    }
  }

  function renderDepartments() {
    if (!tableBody) return;
    if (!deptRowTemplate || !deptRowTemplate.content) {
      tableBody.innerHTML = "";
      return;
    }
    if (!state.departments.length) {
      tableBody.innerHTML = '<tr><td colspan="6" class="px-6 py-8 text-center text-gray-500">暂无部门数据</td></tr>';
      return;
    }

    const frag = document.createDocumentFragment();
    state.departments.forEach((dept) => {
      const clone = deptRowTemplate.content.firstElementChild.cloneNode(true);
      const code = dept.code || "-";
      const name = dept.name || "-";
      const userCount = dept.user_count || 0;
      const managerName = (dept.manager && dept.manager.real_name) || "-";
      const itNames = Array.isArray(dept.it_engineers)
        ? dept.it_engineers
            .map((u) => u.real_name || u.username)
            .filter(Boolean)
            .join("、")
        : "";
      const deptId = dept.id;

      const setText = (selector, text) => {
        const el = clone.querySelector(selector);
        if (el) el.textContent = text;
      };

      setText(".js-dept-code", code);
      setText(".js-dept-name", name);
      setText(".js-dept-users", `${userCount} 人`);
      setText(".js-dept-manager", managerName);
      setText(".js-dept-it", itNames || "-");

      const setManagerBtn = clone.querySelector(".js-dept-set-manager");
      if (setManagerBtn) {
        setManagerBtn.dataset.deptId = deptId;
      }
      const setITBtn = clone.querySelector(".js-dept-set-it");
      if (setITBtn) {
        setITBtn.dataset.deptId = deptId;
      }

      frag.appendChild(clone);
    });

    tableBody.innerHTML = "";
    tableBody.appendChild(frag);
  }

  function findDeptById(id) {
    if (!id) return null;
    return state.departments.find((dept) => String(dept.id) === String(id));
  }

  function openManagerModal(dept) {
    if (!dept) return;
    state.editingDeptId = dept.id;
    if (managerModalDeptName) {
      managerModalDeptName.textContent = dept.name || dept.code || `部门${dept.id}`;
    }
    if (managerSelect) {
      const managerId = (dept.manager && dept.manager.id) || dept.manager_id || "";
      managerSelect.value = managerId ? String(managerId) : "";
    }
    if (managerFormError) {
      managerFormError.classList.add("hidden");
      managerFormError.textContent = "";
    }
    setModalVisible(managerModal, true);
  }

  function openITModal(dept) {
    if (!dept) return;
    state.editingDeptId = dept.id;
    if (itModalDeptName) {
      itModalDeptName.textContent = dept.name || dept.code || `部门${dept.id}`;
    }
    if (itFormError) {
      itFormError.classList.add("hidden");
      itFormError.textContent = "";
    }
    const selected = Array.isArray(dept.it_engineers)
      ? dept.it_engineers.map((u) => u.id)
      : [];
    populateITOptions(selected);
    setModalVisible(itModal, true);
  }

  async function loadDepartments() {
    if (tableBody) {
      tableBody.innerHTML = '<tr><td colspan="6" class="px-6 py-6 text-center text-gray-400">正在加载...</td></tr>';
    }
    try {
      const { data } = await fetchJSON("/api/departments");
      if (!data) {
        throw new Error("加载部门列表失败");
      }
      state.departments = Array.isArray(data.data) ? data.data : Array.isArray(data) ? data : [];
      if (totalCount) {
        totalCount.textContent = state.departments.length;
      }
      renderDepartments();
      showStatus("success", `已加载 ${state.departments.length} 个部门`);
    } catch (err) {
      renderDepartments();
      showStatus("error", err.message || "加载部门列表失败");
    }
  }

  if (reloadBtn) {
    reloadBtn.addEventListener("click", () => {
      loadDepartments();
    });
  }

  if (tableBody) {
    tableBody.addEventListener("click", (evt) => {
      const target = evt.target;
      const action = target.dataset.action;
      const deptId = target.dataset.deptId;

      if (action === "set-manager" && deptId) {
        const dept = findDeptById(deptId);
        if (dept) {
          openManagerModal(dept);
        }
      }
      if (action === "set-it" && deptId) {
        const dept = findDeptById(deptId);
        if (dept) {
          openITModal(dept);
        }
      }
    });
  }

  if (managerForm) {
    managerForm.addEventListener("submit", async (evt) => {
      evt.preventDefault();
      if (!state.editingDeptId) return;

      if (managerFormError) {
        managerFormError.classList.add("hidden");
        managerFormError.textContent = "";
      }

      const managerId = managerSelect ? managerSelect.value : "";
      const payload = {
        manager_id: managerId ? parseInt(managerId, 10) : null,
      };

      if (managerSaveBtn) {
        managerSaveBtn.disabled = true;
        managerSaveBtn.textContent = "保存中...";
      }

      try {
        await fetchJSON(`/api/departments/${state.editingDeptId}/manager`, {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        showStatus("success", "部门负责人更新成功");
        closeManagerModal();
        await loadDepartments();
      } catch (err) {
        if (managerFormError) {
          managerFormError.textContent = err.message || "更新失败";
          managerFormError.classList.remove("hidden");
        }
      } finally {
        if (managerSaveBtn) {
          managerSaveBtn.disabled = false;
          managerSaveBtn.textContent = "保存";
        }
      }
    });
  }

  loadUsers();
  loadDepartments();
}


// 人员管理页


function initPersonnelManagementPage() {
  // Tab switching
  const tabWxUsers = qs("#tabWxUsers");
  const tabLocalUsers = qs("#tabLocalUsers");
  const tabDepartments = qs("#tabDepartments");
  const tabRegions = qs("#tabRegions");
  const tabStorageLocations = qs("#tabStorageLocations");
  const wxUsersContent = qs("#wxUsersContent");
  const localUsersContent = qs("#localUsersContent");
  const departmentsContent = qs("#departmentsContent");
  const regionsContent = qs("#regionsContent");
  const storageLocationsContent = qs("#storageLocationsContent");

  function switchTab(tab) {
    const tabs = [tabWxUsers, tabLocalUsers, tabDepartments, tabRegions, tabStorageLocations];
    const contents = [wxUsersContent, localUsersContent, departmentsContent, regionsContent, storageLocationsContent];

    tabs.forEach(t => {
      if (t) {
        t.classList.remove("active", "border-blue-600", "text-blue-600");
        t.classList.add("border-transparent", "text-gray-500");
      }
    });

    contents.forEach(c => {
      if (c) c.classList.add("hidden");
    });

    const activate = (tabBtn, contentEl) => {
      if (tabBtn) {
        tabBtn.classList.add("active", "border-blue-600", "text-blue-600");
        tabBtn.classList.remove("border-transparent", "text-gray-500");
      }
      if (contentEl) contentEl.classList.remove("hidden");
    };

    if (tab === "wx-users") activate(tabWxUsers, wxUsersContent);
    else if (tab === "local-users") activate(tabLocalUsers, localUsersContent);
    else if (tab === "departments") activate(tabDepartments, departmentsContent);
    else if (tab === "regions") activate(tabRegions, regionsContent);
    else if (tab === "storage-locations") activate(tabStorageLocations, storageLocationsContent);
  }

  if (tabWxUsers) tabWxUsers.addEventListener("click", () => switchTab("wx-users"));
  if (tabLocalUsers) tabLocalUsers.addEventListener("click", () => switchTab("local-users"));
  if (tabDepartments) tabDepartments.addEventListener("click", () => switchTab("departments"));
  if (tabRegions) tabRegions.addEventListener("click", () => switchTab("regions"));
  if (tabStorageLocations) tabStorageLocations.addEventListener("click", () => switchTab("storage-locations"));

  // Initialize tabs
  initWxUsersTabContent();
  initLocalUsersTabContent();
  initDepartmentsTabContent();
  initRegionsTabContent();
  initStorageLocationsTabContent();
  // 默认展示企业微信用户
  switchTab("wx-users");
}


// 用户标签页内容



// 企业微信用户标签页内容


function initWxUsersTabContent() {
  const tableBody = qs("#wxUserTableBody");
  if (!tableBody) return;

  const statusBox = qs("#wxUserStatusBox");
  const pageInfo = qs("#wxUserPageInfo");
  const keywordInput = qs("#wxUserKeywordInput");
  const searchBtn = qs("#wxUserSearchBtn");
  const clearSearchBtn = qs("#wxUserClearSearchBtn");
  const pageSizeSelect = qs("#wxUserPageSize");
  const prevPageBtn = qs("#wxUserPrevPageBtn");
  const nextPageBtn = qs("#wxUserNextPageBtn");
  const reloadBtn = qs("#wxReloadUsersBtn");
  const rowTemplate = qs("#wxUserRowTemplate");
  const emptyTemplate = qs("#wxUserEmptyTemplate");

  const state = { users: [], keyword: "", page: 1, pageSize: 100, total: 0 };

  function showStatus(type, message) {
    if (!statusBox) return;
    if (!message) { statusBox.classList.add("hidden"); statusBox.textContent = ""; return; }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    statusBox.className = "mb-4 px-4 py-3 rounded-xl text-sm " + (styles[type] || styles.info);
    statusBox.textContent = message;
    statusBox.classList.remove("hidden");
  }

  function updatePageInfo() {
    if (!pageInfo) return;
    const total = Number(state.total) || 0;
    const page = Number(state.page) || 1;
    const pageSize = Number(state.pageSize) || 20;
    const totalPages = Math.max(1, Math.ceil(total / pageSize) || 1);
    pageInfo.textContent = "\u5171 " + total + " \u6761 \u00b7 " + totalPages + " \u9875 \u00b7 \u5f53\u524d\u7b2c " + page + " \u9875";
    if (prevPageBtn) prevPageBtn.disabled = page <= 1;
    if (nextPageBtn) nextPageBtn.disabled = page >= totalPages;
  }

  function renderUsers() {
    if (!tableBody) return;
    if (!state.users.length) {
      if (emptyTemplate) { tableBody.innerHTML = ""; tableBody.appendChild(emptyTemplate.content.cloneNode(true)); }
      else { tableBody.innerHTML = '<tr><td colspan="7" class="px-6 py-8 text-center text-gray-500">\u6682\u65e0\u4f01\u4e1a\u5fae\u4fe1\u7528\u6237\u6570\u636e</td></tr>'; }
      return;
    }
    if (!rowTemplate) return;
    const frag = document.createDocumentFragment();
    state.users.forEach(user => {
      const row = rowTemplate.content.cloneNode(true);
      const setText = (sel, txt) => { const el = row.querySelector(sel); if (el) el.textContent = txt; };
      setText(".js-wx-username", user.username || "-");
      setText(".js-wx-realname", user.real_name || "-");
      setText(".js-wx-userid", user.wx_userid || user.wx_user_id || "-");
      const wxDept = user.wx_dept_name || (user.department && (user.department.full_path || user.department.name)) || "-";
      setText(".js-wx-dept", wxDept);
      setText(".js-wx-email", user.email || "-");
      setText(".js-wx-phone", user.phone || "-");
      const statusBadge = row.querySelector(".js-wx-status");
      if (statusBadge) {
        const isactive = user.status === "active";
        const departed = Boolean(user.wecom_departed_at);
        statusBadge.textContent = departed ? "已离职" : (isactive ? "\u6b63\u5e38" : "\u7981\u7528");
        statusBadge.className = "px-2 py-1 text-xs rounded-full js-wx-status " + (!departed && isactive ? "bg-green-100 text-green-800" : "bg-red-100 text-red-800");
      }
      frag.appendChild(row);
    });
    tableBody.innerHTML = "";
    tableBody.appendChild(frag);
  }

  async function loadUsers() {
    if (tableBody) tableBody.innerHTML = '<tr><td colspan="7" class="px-6 py-6 text-center text-gray-400">\u6b63\u5728\u52a0\u8f7d...</td></tr>';
    try {
      let url = "/api/users?page=" + encodeURIComponent(state.page) + "&page_size=" + encodeURIComponent(state.pageSize) + "&wx_only=1";
      if (state.keyword) url += "&keyword=" + encodeURIComponent(state.keyword);
      const { data } = await fetchJSON(url);
      if (!data) throw new Error("\u52a0\u8f7d\u5931\u8d25");
      state.users = data.data || [];
      state.total = Number(data.total) || 0;
      state.page = Number(data.page) || state.page;
      state.pageSize = Number(data.page_size) || state.pageSize;
      if (pageSizeSelect) pageSizeSelect.value = String(state.pageSize);
      renderUsers();
      updatePageInfo();
      showStatus("success", "\u5df2\u52a0\u8f7d " + state.users.length + " \u4e2a\u7528\u6237");
    } catch (err) {
      renderUsers(); updatePageInfo();
      showStatus("error", err.message || "\u52a0\u8f7d\u5931\u8d25");
    }
  }

  if (reloadBtn) reloadBtn.addEventListener("click", () => { state.page = 1; loadUsers(); });
  if (searchBtn) searchBtn.addEventListener("click", () => { state.keyword = keywordInput ? keywordInput.value.trim() : ""; state.page = 1; loadUsers(); });
  if (clearSearchBtn) clearSearchBtn.addEventListener("click", () => { if (keywordInput) keywordInput.value = ""; state.keyword = ""; state.page = 1; loadUsers(); });
  if (keywordInput) keywordInput.addEventListener("keydown", e => { if (e.key === "Enter") { e.preventDefault(); state.keyword = keywordInput.value.trim(); state.page = 1; loadUsers(); } });
  if (pageSizeSelect) pageSizeSelect.addEventListener("change", () => { state.pageSize = parseInt(pageSizeSelect.value, 10) || 100; state.page = 1; loadUsers(); });
  if (prevPageBtn) prevPageBtn.addEventListener("click", () => { if (state.page > 1) { state.page--; loadUsers(); } });
  if (nextPageBtn) nextPageBtn.addEventListener("click", () => { const tp = Math.ceil(state.total / state.pageSize) || 1; if (state.page < tp) { state.page++; loadUsers(); } });

  loadUsers();
}


// 本地用户标签页内容


function initLocalUsersTabContent() {
  const tableBody = qs("#localUserTableBody");
  if (!tableBody) return;

  const statusBox = qs("#localUserStatusBox");
  const pageInfo = qs("#localUserPageInfo");
  const keywordInput = qs("#localUserKeywordInput");
  const searchBtn = qs("#localUserSearchBtn");
  const clearSearchBtn = qs("#localUserClearSearchBtn");
  const pageSizeSelect = qs("#localUserPageSize");
  const prevPageBtn = qs("#localUserPrevPageBtn");
  const nextPageBtn = qs("#localUserNextPageBtn");
  const reloadBtn = qs("#localReloadUsersBtn");
  const rowTemplate = qs("#localUserRowTemplate");
  const emptyTemplate = qs("#localUserEmptyTemplate");
  const userModal = qs("#userModal");
  const userForm = qs("#userForm");
  const userFormError = qs("#userFormError");
  const userModalTitle = qs("#userModalTitle");
  const usernameInput = qs("#userUsername");
  const realNameInput = qs("#userRealName");
  const emailInput = qs("#userEmail");
  const phoneInput = qs("#userPhone");
  const roleSelect = qs("#userRole");
  const deptSelect = qs("#userDepartment");
  const statusSelect = qs("#userStatus");
  const userSaveBtn = qs("#userSaveBtn");
  const resetModal = qs("#resetPasswordModal");
  const resetForm = qs("#resetPasswordForm");
  const resetPasswordInput = qs("#resetPasswordInput");
  const resetPasswordError = qs("#resetPasswordError");

  const state = { users: [], departments: [], editingUserId: null, resettingUserId: null, keyword: "", page: 1, pageSize: 100, total: 0 };

  const getUserIdValue = (user) => user ? (user.id_str || user.id) : "";

  function showStatus(type, message) {
    if (!statusBox) return;
    if (!message) { statusBox.classList.add("hidden"); statusBox.textContent = ""; return; }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    statusBox.className = "mb-4 px-4 py-3 rounded-xl text-sm " + (styles[type] || styles.info);
    statusBox.textContent = message;
    statusBox.classList.remove("hidden");
  }

  function updatePageInfo() {
    if (!pageInfo) return;
    const total = Number(state.total) || 0;
    const page = Number(state.page) || 1;
    const pageSize = Number(state.pageSize) || 20;
    const totalPages = Math.max(1, Math.ceil(total / pageSize) || 1);
    pageInfo.textContent = "\u5171 " + total + " \u6761 \u00b7 " + totalPages + " \u9875 \u00b7 \u5f53\u524d\u7b2c " + page + " \u9875";
    if (prevPageBtn) prevPageBtn.disabled = page <= 1;
    if (nextPageBtn) nextPageBtn.disabled = page >= totalPages;
  }

  function setModalVisible(modal, visible) {
    if (!modal) return;
    modal.classList[visible ? "remove" : "add"]("hidden");
    modal.classList[visible ? "add" : "remove"]("flex");
  }

  function setFormError(message) {
    if (!userFormError) return;
    if (!message) { userFormError.classList.add("hidden"); userFormError.textContent = ""; return; }
    userFormError.textContent = message;
    userFormError.classList.remove("hidden");
  }

  function closeUserModal() {
    setModalVisible(userModal, false);
    state.editingUserId = null;
    if (userFormError) { userFormError.classList.add("hidden"); userFormError.textContent = ""; }
  }

  function closeResetModal() {
    setModalVisible(resetModal, false);
    state.resettingUserId = null;
    if (resetPasswordError) { resetPasswordError.classList.add("hidden"); resetPasswordError.textContent = ""; }
    if (resetPasswordInput) resetPasswordInput.value = "";
  }

  qsa("[data-close-user-modal]").forEach(btn => btn.addEventListener("click", closeUserModal));
  qsa("[data-close-reset-modal]").forEach(btn => btn.addEventListener("click", closeResetModal));
  if (userModal) userModal.addEventListener("click", evt => { if (evt.target === userModal) closeUserModal(); });
  if (resetModal) resetModal.addEventListener("click", evt => { if (evt.target === resetModal) closeResetModal(); });

  function populateDepartmentOptions() {
    if (!deptSelect) return;
    const options = ["<option value=\"\">\u672a\u5206\u914d</option>"];
    (state.departments || []).forEach(dept => {
      options.push("<option value=\"" + dept.id + "\">" + escapeHTML(dept.name || dept.code || "\u90e8\u95e8" + dept.id) + "</option>");
    });
    deptSelect.innerHTML = options.join("");
  }

  async function loadDepartments() {
    try {
      const { data } = await fetchJSON("/api/departments");
      if (!data) throw new Error("\u672a\u83b7\u53d6\u5230\u90e8\u95e8\u4fe1\u606f");
      state.departments = Array.isArray(data.data) ? data.data : Array.isArray(data) ? data : [];
      populateDepartmentOptions();
    } catch (err) { showStatus("error", err.message || "\u52a0\u8f7d\u90e8\u95e8\u4fe1\u606f\u5931\u8d25"); }
  }

  function renderUsers() {
    if (!tableBody) return;
    if (!state.users.length) {
      if (emptyTemplate) { tableBody.innerHTML = ""; tableBody.appendChild(emptyTemplate.content.cloneNode(true)); }
      else { tableBody.innerHTML = '<tr><td colspan="7" class="px-6 py-8 text-center text-gray-500">\u6682\u65e0\u672c\u5730\u7528\u6237\u6570\u636e</td></tr>'; }
      return;
    }
    if (!rowTemplate) return;
    const frag = document.createDocumentFragment();
    state.users.forEach(user => {
      const row = rowTemplate.content.cloneNode(true);
      const setText = (sel, txt) => { const el = row.querySelector(sel); if (el) el.textContent = txt; };
      const deptName = getUserDepartmentName(user) || "-";
      const userId = user.id_str || user.id;
      setText(".js-local-username", user.username || "-");
      setText(".js-local-realname", user.real_name || "-");
      setText(".js-local-dept", deptName);
      setText(".js-local-email", user.email || "-");
      setText(".js-local-phone", user.phone || "-");
      const statusBadge = row.querySelector(".js-local-status");
      if (statusBadge) {
        const isactive = user.status === "active";
        const departed = Boolean(user.wecom_departed_at);
        statusBadge.textContent = departed ? "已离职" : (isactive ? "\u6b63\u5e38" : "\u7981\u7528");
        statusBadge.className = "px-2 py-1 text-xs rounded-full js-local-status " + (!departed && isactive ? "bg-green-100 text-green-800" : "bg-red-100 text-red-800");
      }
      row.querySelectorAll("[data-action]").forEach(btn => { btn.dataset.userId = userId; });
      frag.appendChild(row);
    });
    tableBody.innerHTML = "";
    tableBody.appendChild(frag);
  }

  function findUserById(id) {
    if (!id) return null;
    return state.users.find(u => String(u.id) === String(id) || String(u.id_str) === String(id));
  }

  function openEditModal(user) {
    if (!user) return;
    state.editingUserId = getUserIdValue(user);
    if (userModalTitle) userModalTitle.textContent = "\u7f16\u8f91\u7528\u6237 - " + (user.real_name || user.username);
    if (usernameInput) { usernameInput.value = user.username || ""; usernameInput.disabled = true; }
    if (realNameInput) realNameInput.value = user.real_name || "";
    if (emailInput) emailInput.value = user.email || "";
    if (phoneInput) phoneInput.value = user.phone || "";
    if (roleSelect) roleSelect.value = user.role || "employee";
    if (deptSelect) {
      const deptId = (user.department && user.department.id) || user.department_id || "";
      deptSelect.value = deptId ? String(deptId) : "";
    }
    if (statusSelect) statusSelect.value = user.status || "active";
    setFormError("");
    setModalVisible(userModal, true);
  }

  function openResetModal(user) {
    if (!user) return;
    state.resettingUserId = getUserIdValue(user);
    if (resetPasswordInput) resetPasswordInput.value = "";
    if (resetPasswordError) { resetPasswordError.classList.add("hidden"); resetPasswordError.textContent = ""; }
    setModalVisible(resetModal, true);
  }

  async function loadUsers() {
    if (tableBody) tableBody.innerHTML = '<tr><td colspan="7" class="px-6 py-6 text-center text-gray-400">\u6b63\u5728\u52a0\u8f7d...</td></tr>';
    try {
      let url = "/api/users?page=" + encodeURIComponent(state.page) + "&page_size=" + encodeURIComponent(state.pageSize);
      if (state.keyword) url += "&keyword=" + encodeURIComponent(state.keyword);
      const { data } = await fetchJSON(url);
      if (!data) throw new Error("\u52a0\u8f7d\u5931\u8d25");
      state.users = data.data || [];
      state.total = Number(data.total) || 0;
      state.page = Number(data.page) || state.page;
      state.pageSize = Number(data.page_size) || state.pageSize;
      if (pageSizeSelect) pageSizeSelect.value = String(state.pageSize);
      renderUsers();
      updatePageInfo();
      showStatus("success", "\u5df2\u52a0\u8f7d " + state.users.length + " \u4e2a\u7528\u6237");
    } catch (err) {
      renderUsers(); updatePageInfo();
      showStatus("error", err.message || "\u52a0\u8f7d\u5931\u8d25");
    }
  }

  async function deleteUser(userId) {
    try {
      await fetchJSON("/api/users/" + userId, { method: "DELETE" });
      showStatus("success", "\u7528\u6237\u5220\u9664\u6210\u529f");
      await loadUsers();
    } catch (err) { showStatus("error", err.message || "\u5220\u9664\u5931\u8d25"); }
  }

  if (tableBody) {
    tableBody.addEventListener("click", evt => {
      const btn = evt.target.closest("[data-action]");
      if (!btn) return;
      const action = btn.dataset.action;
      const userId = btn.dataset.userId;
      const user = findUserById(userId);
      if (action === "edit-local-user" && user) {
        if (!state.departments.length) loadDepartments().finally(() => openEditModal(user));
        else openEditModal(user);
      } else if (action === "reset-local-password" && user) {
        openResetModal(user);
      } else if (action === "delete-local-user" && user) {
        modalConfirm("\u786e\u5b9a\u8981\u5220\u9664\u7528\u6237 \"" + (user.real_name || user.username) + "\" \u5417\uff1f", { danger: true, confirmText: "\u5220\u9664" }).then(ok => { if (ok) deleteUser(userId); });
      }
    });
  }

  if (userForm) {
    userForm.addEventListener("submit", async evt => {
      evt.preventDefault();
      if (!state.editingUserId) return;
      setFormError("");
      const payload = {
        real_name: realNameInput ? realNameInput.value.trim() : "",
        email: emailInput ? emailInput.value.trim() : "",
        phone: phoneInput ? phoneInput.value.trim() : "",
        role: roleSelect ? roleSelect.value : "employee",
        department_id: deptSelect && deptSelect.value ? parseInt(deptSelect.value, 10) : null,
        status: statusSelect ? statusSelect.value : "active",
      };
      if (userSaveBtn) { userSaveBtn.disabled = true; userSaveBtn.textContent = "\u4fdd\u5b58\u4e2d..."; }
      try {
        await fetchJSON("/api/users/" + state.editingUserId, {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        showStatus("success", "\u7528\u6237\u66f4\u65b0\u6210\u529f");
        closeUserModal();
        await loadUsers();
      } catch (err) { setFormError(err.message || "\u66f4\u65b0\u5931\u8d25"); }
      finally { if (userSaveBtn) { userSaveBtn.disabled = false; userSaveBtn.textContent = "\u4fdd\u5b58"; } }
    });
  }

  if (resetForm) {
    resetForm.addEventListener("submit", async evt => {
      evt.preventDefault();
      if (!state.resettingUserId) return;
      if (resetPasswordError) { resetPasswordError.classList.add("hidden"); resetPasswordError.textContent = ""; }
      const password = resetPasswordInput ? resetPasswordInput.value : "";
      if (!password) { if (resetPasswordError) { resetPasswordError.textContent = "\u8bf7\u8f93\u5165\u65b0\u5bc6\u7801"; resetPasswordError.classList.remove("hidden"); } return; }
      try {
        await fetchJSON("/api/users/" + state.resettingUserId + "/reset-password", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ password }),
        });
        showStatus("success", "\u5bc6\u7801\u91cd\u7f6e\u6210\u529f");
        closeResetModal();
      } catch (err) { if (resetPasswordError) { resetPasswordError.textContent = err.message || "\u91cd\u7f6e\u5931\u8d25"; resetPasswordError.classList.remove("hidden"); } }
    });
  }

  if (reloadBtn) reloadBtn.addEventListener("click", () => { state.page = 1; loadUsers(); });
  if (searchBtn) searchBtn.addEventListener("click", () => { state.keyword = keywordInput ? keywordInput.value.trim() : ""; state.page = 1; loadUsers(); });
  if (clearSearchBtn) clearSearchBtn.addEventListener("click", () => { if (keywordInput) keywordInput.value = ""; state.keyword = ""; state.page = 1; loadUsers(); });
  if (keywordInput) keywordInput.addEventListener("keydown", e => { if (e.key === "Enter") { e.preventDefault(); state.keyword = keywordInput.value.trim(); state.page = 1; loadUsers(); } });
  if (pageSizeSelect) pageSizeSelect.addEventListener("change", () => { state.pageSize = parseInt(pageSizeSelect.value, 10) || 100; state.page = 1; loadUsers(); });
  if (prevPageBtn) prevPageBtn.addEventListener("click", () => { if (state.page > 1) { state.page--; loadUsers(); } });
  if (nextPageBtn) nextPageBtn.addEventListener("click", () => { const tp = Math.ceil(state.total / state.pageSize) || 1; if (state.page < tp) { state.page++; loadUsers(); } });

  loadDepartments();
  loadUsers();
}

// 区域标签页内容


function initRegionsTabContent() {
  const statusBox = qs("#regionStatusBox");
  const regionList = qs("#regionList");
  const reloadBtn = qs("#reloadRegionsBtn");
  const regionForm = qs("#regionForm");
  const regionNameInput = qs("#regionNameInput");
  const regionCodePrefixInput = qs("#regionCodePrefixInput");
  const regionDepartmentSelect = qs("#regionDepartment");
  const regionSaveBtn = qs("#regionSaveBtn");
  if (!regionList) return;

  const state = {
    regions: [],
    departments: [],
  };

  function normalizeRegion(item) {
    if (!item) return null;
    if (typeof item === "string") {
      const name = item.trim();
      if (!name) return null;
      return { name, code_prefix: "TY", department_id: 0 };
    }
    if (typeof item === "object") {
      const name = String(item.name || item.Name || "").trim();
      const codePrefix = String(item.code_prefix || item.CodePrefix || "").trim().toUpperCase();
      const departmentId = Number(item.department_id || item.DepartmentID || 0);
      if (!name || !codePrefix) return null;
      return { name, code_prefix: codePrefix, department_id: departmentId > 0 ? departmentId : 0 };
    }
    return null;
  }

  function showStatus(type, message) {
    if (!statusBox) return;
    if (!message) {
      statusBox.classList.add("hidden");
      statusBox.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    statusBox.className = `mb-4 px-4 py-3 rounded-xl text-sm ${styles[type] || styles.info}`;
    statusBox.textContent = message;
    statusBox.classList.remove("hidden");
  }

  function renderRegions() {
    const regions = Array.isArray(state.regions) ? state.regions : [];
    if (!regions.length) {
      regionList.innerHTML = '<tr><td colspan="3" class="px-3 py-6 text-center text-sm text-gray-500">暂无区域数据</td></tr>';
      return;
    }
    regionList.innerHTML = regions
      .map((region) => {
        const name = String(region.name || "").trim();
        const codePrefix = String(region.code_prefix || "").trim().toUpperCase();
        const departmentName = escapeHTML(getDepartmentLabel(region.department_id));
        if (!name || !codePrefix) return "";
        return `<tr>
          <td class="px-3 py-3 text-sm text-gray-900">${escapeHTML(name)}</td>
          <td class="px-3 py-3 text-sm text-gray-700">${escapeHTML(codePrefix)}</td>
          <td class="px-3 py-3 text-sm text-gray-700">${departmentName}</td>
        </tr>`;
      })
      .join("");
  }

  function getDepartmentLabel(departmentId) {
    const id = Number(departmentId || 0);
    if (!id) return "-";
    const dept = (state.departments || []).find((item) => String(item.id) === String(id));
    if (!dept) return `部门 ${id}`;
    return dept.full_path || dept.name || dept.code || `部门 ${id}`;
  }

  function populateRegionDepartmentOptions() {
    if (!regionDepartmentSelect) return;
    const options = ['<option value="">请选择部门</option>'];
    (Array.isArray(state.departments) ? state.departments : []).forEach((dept) => {
      options.push(
        `<option value="${dept.id}">${escapeHTML(dept.full_path || dept.name || dept.code || `部门${dept.id}`)}</option>`
      );
    });
    regionDepartmentSelect.innerHTML = options.join("");
  }

  async function loadDepartments() {
    try {
      const { data } = await fetchJSON("/api/departments");
      if (!data) {
        throw new Error("未获取到部门信息");
      }
      state.departments = Array.isArray(data.data) ? data.data : Array.isArray(data) ? data : [];
      populateRegionDepartmentOptions();
      renderRegions();
    } catch (err) {
      state.departments = [];
      populateRegionDepartmentOptions();
      renderRegions();
      showStatus("error", err.message || "加载部门信息失败");
    }
  }

  async function loadRegions() {
    try {
      const { data } = await fetchJSON("/api/regions");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载区域失败");
      }
      const payload = Array.isArray(data.data) ? data.data : Array.isArray(data) ? data : [];
      state.regions = payload.map((item) => normalizeRegion(item)).filter((item) => item);
      renderRegions();
      showStatus("success", `已加载 ${state.regions.length} 个区域`);
    } catch (err) {
      state.regions = [];
      renderRegions();
      showStatus("error", err.message || "加载区域失败");
    }
  }

  if (reloadBtn) {
    reloadBtn.addEventListener("click", () => loadRegions());
  }

  if (regionForm) {
    regionForm.addEventListener("submit", async (evt) => {
      evt.preventDefault();
      const name = (regionNameInput && regionNameInput.value ? regionNameInput.value : "").trim();
      const codePrefix = (regionCodePrefixInput && regionCodePrefixInput.value ? regionCodePrefixInput.value : "")
        .trim()
        .toUpperCase();
      const departmentId = Number((regionDepartmentSelect && regionDepartmentSelect.value) || 0);
      if (!name) {
        showStatus("error", "请输入区域名称");
        return;
      }
      if (!codePrefix) {
        showStatus("error", "请输入编码抬头");
        return;
      }
      if (!departmentId) {
        showStatus("error", "请选择对应部门");
        return;
      }

      if (regionSaveBtn) {
        regionSaveBtn.disabled = true;
        regionSaveBtn.textContent = "保存中...";
      }
      try {
        const { data } = await fetchJSON("/api/regions", {
          method: "POST",
          body: JSON.stringify({ name, code_prefix: codePrefix, department_id: departmentId }),
        });
        if (!data || data.code !== 0) {
          throw new Error((data && data.message) || "添加区域失败");
        }
        if (regionNameInput) {
          regionNameInput.value = "";
        }
        if (regionCodePrefixInput) {
          regionCodePrefixInput.value = "";
        }
        if (regionDepartmentSelect) {
          regionDepartmentSelect.value = "";
        }
        showStatus("success", (data && data.message) || "区域添加成功");
        await loadRegions();
      } catch (err) {
        showStatus("error", err.message || "添加区域失败");
      } finally {
        if (regionSaveBtn) {
          regionSaveBtn.disabled = false;
          regionSaveBtn.textContent = "保存区域";
        }
      }
    });
  }

  window.reloadPersonnelRegions = loadRegions;
  loadDepartments();
  loadRegions();
}

function initStorageLocationsTabContent() {
  const statusBox = qs("#storageLocationStatusBox");
  const locationTree = qs("#storageLocationTree");
  const rootDropZone = qs("#storageLocationRootDropZone");
  const reloadBtn = qs("#reloadStorageLocationsBtn");
  const expandAllBtn = qs("#expandAllStorageLocationsBtn");
  const collapseAllBtn = qs("#collapseAllStorageLocationsBtn");
  const locationForm = qs("#storageLocationForm");
  const locationNameInput = qs("#storageLocationNameInput");
  const locationParentSelect = qs("#storageLocationParentSelect");
  const locationSaveBtn = qs("#storageLocationSaveBtn");
  if (!locationTree) return;

  const state = {
    locations: [],
    expanded: {},
    deleting: new Set(),
  };

  function normalizeLocation(item) {
    if (!item) return null;
    const name = String(item.name || item.Name || "").trim();
    if (!name) return null;
    const parentName = String(item.parent_name || item.ParentName || "").trim();
    const source = String(item.source || item.Source || "manual").trim() || "manual";
    const roleAssignments = item.role_assignments || item.RoleAssignments || {};
    return { name, parent_name: parentName, source, role_assignments: roleAssignments };
  }

  function showStatus(type, message) {
    if (!statusBox) return;
    if (!message) {
      statusBox.classList.add("hidden");
      statusBox.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    statusBox.className = `mb-4 px-4 py-3 rounded-xl text-sm ${styles[type] || styles.info}`;
    statusBox.textContent = message;
    statusBox.classList.remove("hidden");
  }

  function renderRoleSummary(assignments) {
    const labels = { purchase: "采购", asset_admin: "资产管理员", it_engineer: "IT工程师", finance: "财务" };
    return escapeHTML(Object.keys(labels).map((role) => {
      const ids = Array.isArray(assignments[role]) ? assignments[role] : [];
      return `${labels[role]} ${ids.length}`;
    }).join(" / "));
  }

  function populateParentOptions() {
    if (!locationParentSelect) return;
    const options = ['<option value="">一级地址</option>'];
    state.locations.forEach((location) => {
      const name = String(location.name || "").trim();
      if (!name) return;
      options.push(`<option value="${escapeHTML(name)}">${escapeHTML(name)}</option>`);
    });
    locationParentSelect.innerHTML = options.join("");
  }

  function buildLocationTree() {
    const byParent = new Map();
    const known = new Set(state.locations.map((item) => String(item.name || "").trim()).filter(Boolean));
    const parentByName = new Map();
    state.locations.forEach((location) => {
      parentByName.set(String(location.name || "").trim(), String(location.parent_name || "").trim());
    });
    const hasParentCycle = (name) => {
      const seen = new Set();
      let current = String(name || "").trim();
      while (current) {
        if (seen.has(current)) return true;
        seen.add(current);
        current = parentByName.get(current) || "";
      }
      return false;
    };
    state.locations.forEach((location) => {
      let parent = String(location.parent_name || "").trim();
      if (parent && (!known.has(parent) || hasParentCycle(location.name))) parent = "";
      if (!byParent.has(parent)) byParent.set(parent, []);
      byParent.get(parent).push(location);
    });
    byParent.forEach((items) => {
      items.sort((a, b) => String(a.name || "").localeCompare(String(b.name || ""), "zh-Hans-CN"));
    });
    const attach = (parent, visited = new Set()) => (byParent.get(parent) || []).map((item) => {
      const name = String(item.name || "").trim();
      if (visited.has(name)) return { ...item, children: [] };
      const nextVisited = new Set(visited);
      nextVisited.add(name);
      return { ...item, children: attach(name, nextVisited) };
    });
    return attach("");
  }

  function renderLocations() {
    populateParentOptions();
    const tree = buildLocationTree();
    if (!tree.length) {
      locationTree.innerHTML = '<div class="dept-tree-empty"><p class="dept-tree-empty__text">暂无存放位置数据</p></div>';
      return;
    }
    const renderNode = (location, level = 0) => {
        const name = String(location.name || "").trim();
        if (!name) return "";
        const sourceLabel = location.source === "builtin" ? "内置" : "手动";
        const sourceClass = location.source === "builtin" ? "bg-slate-100 text-slate-700" : "bg-emerald-50 text-emerald-700";
        const children = Array.isArray(location.children) ? location.children : [];
        const hasChildren = children.length > 0;
        const expanded = state.expanded[name] !== false;
        const indent = level * 20;
        return `
          <div class="dept-node dept-node--level-${Math.min(level, 3)}" data-storage-location="${escapeHTML(name)}">
            <div class="dept-node__row" style="margin-left:${indent}px" draggable="true" data-storage-drag-handle="${escapeHTML(name)}">
              ${hasChildren
                ? `<button class="dept-node__toggle ${expanded ? "dept-node__toggle--expanded" : ""}" data-action="storage-location-toggle" data-location="${escapeHTML(name)}">▶</button>`
                : '<span class="dept-node__leaf">●</span>'}
              <div class="dept-node__info">
                <div class="dept-node__name">${escapeHTML(name)}</div>
                <div class="dept-node__meta">
                  <span class="inline-flex px-2 py-0.5 rounded-full text-xs ${sourceClass}">${sourceLabel}</span>
                  <span class="ml-2">${renderRoleSummary(location.role_assignments || {})}</span>
                </div>
              </div>
              <div class="dept-node__actions">
                <button class="dept-node__btn dept-node__btn--edit" data-action="storage-location-role" data-location="${escapeHTML(name)}">角色</button>
                <button class="dept-node__btn dept-node__btn--add" data-action="storage-location-child" data-location="${escapeHTML(name)}">+子</button>
                <button type="button" class="dept-node__btn dept-node__btn--delete" data-action="storage-location-delete" data-location="${escapeHTML(name)}" ${state.deleting.has(name) ? "disabled" : ""}>删除</button>
              </div>
            </div>
            ${hasChildren && expanded ? children.map((child) => renderNode(child, level + 1)).join("") : ""}
          </div>`;
      };
    locationTree.innerHTML = tree.map((node) => renderNode(node)).join("");
    locationTree.querySelectorAll("[data-action='storage-location-toggle']").forEach((btn) => {
      btn.addEventListener("click", (evt) => {
        evt.stopPropagation();
        const name = btn.dataset.location || "";
        state.expanded[name] = state.expanded[name] === false;
        renderLocations();
      });
    });
    locationTree.querySelectorAll("[data-action='storage-location-role']").forEach((btn) => {
      btn.addEventListener("click", () => {
        const location = state.locations.find((item) => String(item.name || "") === btn.dataset.location);
        if (location && typeof window.openStorageLocationRoleModal === "function") {
          window.openStorageLocationRoleModal(location);
        }
      });
    });
    locationTree.querySelectorAll("[data-action='storage-location-child']").forEach((btn) => {
      btn.addEventListener("click", () => {
        if (locationParentSelect) locationParentSelect.value = btn.dataset.location || "";
        if (locationNameInput) {
          locationNameInput.focus();
          locationNameInput.select();
        }
      });
    });
    locationTree.querySelectorAll("[data-action='storage-location-delete']").forEach((btn) => {
      btn.addEventListener("click", () => deleteLocation(btn.dataset.location || "", btn));
    });
    locationTree.querySelectorAll("[data-storage-drag-handle]").forEach((row) => {
      row.addEventListener("dragstart", (evt) => {
        const node = row.closest("[data-storage-location]");
        if (!node) return;
        evt.dataTransfer.setData("text/plain", node.dataset.storageLocation || "");
        evt.dataTransfer.effectAllowed = "move";
        node.classList.add("dragging");
      });
      row.addEventListener("dragend", () => {
        document.querySelectorAll(".dragging").forEach((el) => el.classList.remove("dragging"));
        document.querySelectorAll(".dept-node--dragover").forEach((el) => el.classList.remove("dept-node--dragover"));
        rootDropZone?.classList.remove("drop-zone--active");
      });
    });
    locationTree.querySelectorAll("[data-storage-location]").forEach((node) => {
      node.addEventListener("dragover", (evt) => {
        evt.preventDefault();
        evt.stopPropagation();
        node.classList.add("dept-node--dragover");
      });
      node.addEventListener("dragleave", (evt) => {
        if (!node.contains(evt.relatedTarget)) {
          node.classList.remove("dept-node--dragover");
        }
      });
      node.addEventListener("drop", async (evt) => {
        evt.preventDefault();
        evt.stopPropagation();
        node.classList.remove("dept-node--dragover");
        const source = evt.dataTransfer.getData("text/plain");
        const target = node.dataset.storageLocation || "";
        if (!source || !target || source === target) return;
        if (isDescendantLocation(target, source)) {
          showStatus("error", "不能拖到自己的下级地址下面");
          return;
        }
        await moveLocation(source, target);
      });
    });
    bindRootDropZone();
  }

  function isDescendantLocation(candidateName, ancestorName) {
    const parentByName = new Map();
    state.locations.forEach((location) => {
      parentByName.set(String(location.name || "").trim(), String(location.parent_name || "").trim());
    });
    let current = String(candidateName || "").trim();
    const ancestor = String(ancestorName || "").trim();
    const seen = new Set();
    while (current) {
      if (current === ancestor) return true;
      if (seen.has(current)) return false;
      seen.add(current);
      current = parentByName.get(current) || "";
    }
    return false;
  }

  function bindRootDropZone() {
    if (!rootDropZone) return;
    if (rootDropZone.dataset.bound === "true") return;
    rootDropZone.dataset.bound = "true";
    rootDropZone.addEventListener("dragover", (evt) => {
      evt.preventDefault();
      rootDropZone.classList.add("drop-zone--active");
    });
    rootDropZone.addEventListener("dragleave", () => {
      rootDropZone.classList.remove("drop-zone--active");
    });
    rootDropZone.addEventListener("drop", async (evt) => {
      evt.preventDefault();
      rootDropZone.classList.remove("drop-zone--active");
      const source = evt.dataTransfer.getData("text/plain");
      if (!source) return;
      await moveLocation(source, "");
    });
  }

  async function deleteLocation(name, button) {
    if (!name || state.deleting.has(name)) return;
    state.deleting.add(name);
    button.disabled = true;
    try {
      const confirmed = await modalConfirm(`确定删除存放位置“${name}”及其角色配置吗？仍被使用或包含子位置时无法删除。`, { danger: true, confirmText: "删除" });
      if (!confirmed) return;
      const { data } = await fetchJSON(`/api/storage-locations/${encodeURIComponent(name)}`, { method: "DELETE" });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "删除存放位置失败");
      }
      state.locations = (Array.isArray(data.data) ? data.data : []).map(normalizeLocation).filter(Boolean);
      delete state.expanded[name];
      renderLocations();
      showStatus("success", data.message || "存放位置已删除");
    } catch (err) {
      showStatus("error", err.message || "删除存放位置失败");
    } finally {
      state.deleting.delete(name);
      button.disabled = false;
    }
  }

  async function moveLocation(name, parentName) {
    try {
      const { data } = await fetchJSON(`/api/storage-locations/${encodeURIComponent(name)}/parent`, {
        method: "PUT",
        body: JSON.stringify({ parent_name: parentName }),
      });
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "调整上级失败");
      }
      showStatus("success", "存放位置上级已更新");
      await loadLocations();
    } catch (err) {
      showStatus("error", err.message || "调整上级失败");
    }
  }

  async function loadLocations({ successMessage = "" } = {}) {
    if (successMessage) showStatus("success", successMessage);
    try {
      const { data } = await fetchJSON("/api/storage-locations");
      if (!data || data.code !== 0) {
        throw new Error((data && data.message) || "加载存放位置失败");
      }
      const payload = Array.isArray(data.data) ? data.data : Array.isArray(data) ? data : [];
      state.locations = payload.map((item) => normalizeLocation(item)).filter((item) => item);
      renderLocations();
      showStatus("success", successMessage || `已加载 ${state.locations.length} 个存放位置`);
    } catch (err) {
      state.locations = [];
      renderLocations();
      const message = err.message || "加载存放位置失败";
      showStatus("error", successMessage ? `${successMessage}，但刷新列表失败：${message}` : message);
    }
  }

  if (reloadBtn) {
    reloadBtn.addEventListener("click", () => loadLocations());
  }

  if (expandAllBtn) {
    expandAllBtn.addEventListener("click", () => {
      state.locations.forEach((location) => {
        const name = String(location.name || "").trim();
        if (name) state.expanded[name] = true;
      });
      renderLocations();
    });
  }

  if (collapseAllBtn) {
    collapseAllBtn.addEventListener("click", () => {
      state.locations.forEach((location) => {
        const name = String(location.name || "").trim();
        if (name) state.expanded[name] = false;
      });
      renderLocations();
    });
  }

  if (locationForm) {
    locationForm.addEventListener("submit", async (evt) => {
      evt.preventDefault();
      const name = (locationNameInput && locationNameInput.value ? locationNameInput.value : "").trim();
      const parentName = (locationParentSelect && locationParentSelect.value ? locationParentSelect.value : "").trim();
      if (!name) {
        showStatus("error", "请输入存放位置");
        return;
      }
      if (locationSaveBtn) {
        locationSaveBtn.disabled = true;
        locationSaveBtn.textContent = "保存中...";
      }
      try {
        const { data } = await fetchJSON("/api/storage-locations", {
          method: "POST",
          body: JSON.stringify({ name, parent_name: parentName }),
        });
        if (!data || data.code !== 0) {
          throw new Error((data && data.message) || "添加存放位置失败");
        }
        if (locationNameInput) locationNameInput.value = "";
        if (locationParentSelect) locationParentSelect.value = "";
        showStatus("success", (data && data.message) || "存放位置添加成功");
        await loadLocations();
      } catch (err) {
        showStatus("error", err.message || "添加存放位置失败");
      } finally {
        if (locationSaveBtn) {
          locationSaveBtn.disabled = false;
          locationSaveBtn.textContent = "保存位置";
        }
      }
    });
  }

  window.reloadPersonnelStorageLocations = loadLocations;
  loadLocations();
}


// 部门标签页内容 - 三栏拖拽 UI


function initDepartmentsTabContent() {
  // DOM 元素引用
  const statusBox = qs("#departmentStatusBox");
  const reloadBtn = qs("#reloadDepartmentsBtn");

  // 内容元素
  const unassignedListEl = qs("#unassignedMembersList");
  const localDeptTreeEl = qs("#localDepartmentTree");

  // 搜索框
  const unassignedSearchInput = qs("#unassignedSearchInput");
  const localDeptSearchInput = qs("#localDeptSearchInput");

  // 刷新按钮
  const reloadUnassignedBtn = qs("#reloadUnassignedBtn");

  // 新建部门按钮
  const createDeptBtn = qs("#createDeptBtn");

  // 部门编辑弹窗
  const deptEditModal = qs("#departmentEditModal");
  const deptEditForm = qs("#departmentEditForm");
  const deptEditModalTitle = qs("#deptEditModalTitle");
  const deptEditName = qs("#deptEditName");
  const deptEditCode = qs("#deptEditCode");
  const deptEditParent = qs("#deptEditParent");
  const deptEditFormError = qs("#deptEditFormError");
  const deptEditSaveBtn = qs("#deptEditSaveBtn");

  // 分配成员弹窗（移动端）
  const assignUserModal = qs("#assignUserModal");
  const assignUserForm = qs("#assignUserForm");
  const assignUserInfo = qs("#assignUserInfo");
  const assignTargetDept = qs("#assignTargetDept");
  const assignFormError = qs("#assignFormError");
  const assignSaveBtn = qs("#assignSaveBtn");

  if (!localDeptTreeEl) return;

  // 状态管理
  const state = {
    unassignedUsers: [],      // 未分配成员列表
    localDepartments: [],     // 本地部门列表（树形）
    localExpandedIds: {},     // 展开的本地部门ID
    editingDeptId: null,     // 正在编辑的部门ID
    pendingAssignUser: null, // 待分配的用户
    selectedUserIds: new Set(), // 多选的用户ID集合
    isDragging: false,       // 拖拽进行中标记
  };

  // ==================== 工具函数 ====================

  function showStatus(type, message) {
    if (!statusBox) return;
    if (!message) {
      statusBox.classList.add("hidden");
      statusBox.textContent = "";
      return;
    }
    const styles = {
      success: "bg-emerald-50 text-emerald-700 border border-emerald-200",
      error: "bg-red-50 text-red-600 border border-red-200",
      info: "bg-blue-50 text-blue-600 border border-blue-200",
    };
    statusBox.className = `mb-4 px-4 py-3 rounded-xl text-sm ${styles[type] || styles.info}`;
    statusBox.textContent = message;
    statusBox.classList.remove("hidden");
  }

  function setModalVisible(modal, visible) {
    if (!modal) return;
    modal.classList[visible ? "remove" : "add"]("hidden");
    modal.classList[visible ? "add" : "remove"]("flex");
  }

  function escapeHTML(str) {
    if (!str) return "";
    return String(str).replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;")
      .replace(/'/g, "&#039;");
  }

  // 构建树形结构（从扁平数组）
  function buildTree(items, idKey = "id", parentIdKey = "parent_id") {
    const map = new Map();
    const roots = [];

    // 第一遍：创建所有节点
    items.forEach(item => {
      const id = item[idKey];
      map.set(id, { ...item, children: [] });
    });

    // 第二遍：建立父子关系
    map.forEach(node => {
      const parentId = node[parentIdKey];
      if (parentId && map.has(parentId)) {
        map.get(parentId).children.push(node);
      } else {
        roots.push(node);
      }
    });

    return roots;
  }

  // ==================== 未分配成员池 ====================

  async function loadAllUsersPaged(pageSize = 500) {
    let page = 1;
    const users = [];
    const dedup = new Set();

    while (page <= 2000) {
      const { data } = await fetchJSON("/api/users?page=" + encodeURIComponent(page) + "&page_size=" + encodeURIComponent(pageSize));
      if (!data || data.code !== 0) {
        throw new Error(data?.message || "加载成员列表失败");
      }

      const current = Array.isArray(data.data) ? data.data : (Array.isArray(data.data?.users) ? data.data.users : []);
      current.forEach((u) => {
        const uid = String(u?.id_str || u?.id || "");
        if (!uid || dedup.has(uid)) return;
        dedup.add(uid);
        users.push(u);
      });

      const total = Number(data.total) || users.length;
      const currentPageSize = Number(data.page_size) || pageSize;
      if (current.length === 0 || users.length >= total || current.length < currentPageSize) {
        break;
      }
      page += 1;
    }

    return users;
  }

  async function loadUnassignedUsers() {
    try {
      state.unassignedUsers = await loadAllUsersPaged(500);
      state.allUsers = [...state.unassignedUsers];
      renderUnassignedList();
    } catch (err) {
      showStatus("error", err.message || "加载成员列表失败");
    }
  }

  function renderUnassignedList() {
    const container = unassignedListEl;
    if (!container) return;

    const keyword = (unassignedSearchInput?.value) || "";
    let users = state.unassignedUsers;

    if (keyword) {
      const term = keyword.toLowerCase();
      users = users.filter(u => {
        const name = (u.real_name || u.username || "").toLowerCase();
        const dept = (u.wx_dept_name || "").toLowerCase();
        return name.includes(term) || dept.includes(term);
      });
    }

    if (users.length === 0) {
      container.innerHTML = '<div class="text-sm text-gray-400 p-4 text-center">暂无成员数据</div>';
      return;
    }

    container.innerHTML = users.map(user => {
      const realName = escapeHTML(user.real_name || "");
      const username = escapeHTML(user.username || "");
      const wxDept = escapeHTML(user.wx_dept_name || "");
      const userId = user.id_str || user.id;
      const displayName = realName || username;
      const subName = realName ? username : "";
      const isSelected = state.selectedUserIds.has(String(userId));
      const selectedClass = isSelected ? "member-card--selected" : "";

      const depts = Array.isArray(user.departments) ? user.departments : [];
      const primaryDept = user.department ? (user.department.full_path || user.department.name) : "";
      const deptHtml = depts.length > 0
        ? '<div style="display:flex;flex-wrap:wrap;gap:3px;margin-top:3px;">' +
          depts.map(d => '<span class="member-card__dept">' + escapeHTML(d.name || '') + '</span>').join('') +
          '</div>'
        : (primaryDept
          ? '<span class="member-card__dept" style="margin-top:3px;display:inline-block;">' + escapeHTML(primaryDept) + '</span>'
          : (wxDept ? '<span class="member-card__wx-dept" style="margin-top:1px;display:block;">' + wxDept + '</span>' : ''));

      return `
        <div class="member-card ${selectedClass}"
             draggable="true"
             data-drag-type="unassigned"
             data-user-id="${escapeHTML(String(userId))}"
             data-drag-data="${escapeHTML(JSON.stringify({ user_id: userId, name: displayName }))}"
             title="${displayName}${subName ? ' (' + subName + ')' : ''}${wxDept ? ' · ' + wxDept : ''}">
          <div class="member-card__check unassigned-check" data-user-id="${escapeHTML(String(userId))}">${isSelected ? '✓' : ''}</div>
          <div class="member-card__body">
            <div class="member-card__name">${displayName}</div>
            ${subName ? `<div class="member-card__sub">${subName}</div>` : ''}
            ${deptHtml}
          </div>
        </div>
      `;
    }).join("");

    // 绑定拖拽事件
    setupDragAndDrop(container);

    // 绑定选择事件
    container.querySelectorAll(".unassigned-check").forEach(check => {
      check.addEventListener("click", (e) => {
        e.stopPropagation();
        e.preventDefault();
        toggleUserSelection(check.dataset.userId);
      });
    });
    container.querySelectorAll(".member-card").forEach(card => {
      card.addEventListener("click", (e) => {
        if (state.isDragging) return;
        if (e.target.closest(".unassigned-check")) return;
        toggleUserSelection(card.dataset.userId);
      });
    });

    updateSelectedCountBadge();
  }

  // ==================== 多选功能 ====================

  function toggleUserSelection(userId) {
    const uid = String(userId);
    if (state.selectedUserIds.has(uid)) {
      state.selectedUserIds.delete(uid);
    } else {
      state.selectedUserIds.add(uid);
    }
    // 更新卡片视觉状态（避免全量重渲染）
    document.querySelectorAll('.member-card[data-user-id="' + uid + '"]').forEach(card => {
      const isSelected = state.selectedUserIds.has(uid);
      card.classList.toggle("member-card--selected", isSelected);
      const check = card.querySelector('.member-card__check');
      if (check) {
        check.textContent = isSelected ? '✓' : '';
      }
    });
    updateSelectedCountBadge();
  }

  function selectAllFiltered() {
    const keyword = (unassignedSearchInput?.value) || "";
    let users = state.unassignedUsers;
    if (keyword) {
      const term = keyword.toLowerCase();
      users = users.filter(u => {
        const name = (u.real_name || u.username || "").toLowerCase();
        const dept = (u.wx_dept_name || "").toLowerCase();
        return name.includes(term) || dept.includes(term);
      });
    }
    users.forEach(u => state.selectedUserIds.add(String(u.id_str || u.id)));
    renderUnassignedList();
  }

  function clearAllSelection() {
    state.selectedUserIds.clear();
    renderUnassignedList();
  }

  function updateSelectedCountBadge() {
    const count = state.selectedUserIds.size;
    const text = count > 0 ? '已选' + count + '人' : '';
    const badge = qs("#selectedCountBadge");
    if (badge) badge.textContent = text;
  }

  // ==================== 本地部门树（右栏） ====================

  async function loadLocalDepartments() {
    try {
      const { data } = await fetchJSON("/api/departments");
      if (!data || data.code !== 0) {
        throw new Error(data?.message || "加载本地部门失败");
      }
      state.localDepartments = data.data || data.departments || [];
      renderLocalDepartmentTree();
    } catch (err) {
      showStatus("error", err.message || "加载本地部门失败");
    }
  }

  function renderLocalDepartmentTree() {
    const container = localDeptTreeEl;
    if (!container) return;

    const tree = buildTree(state.localDepartments, "id", "parent_id");
    const keyword = (localDeptSearchInput?.value) || "";

    if (tree.length === 0) {
      container.innerHTML = `
        <div class="dept-tree-empty">
          <div class="dept-tree-empty__icon">&#127970;</div>
          <p class="dept-tree-empty__text">还没有本地部门</p>
          <button class="dept-tree-empty__btn create-dept-inline">+ 创建第一个部门</button>
          <p class="dept-tree-empty__hint">创建部门后可拖拽企微成员进行分配</p>
        </div>`;
      container.querySelector(".create-dept-inline")?.addEventListener("click", openCreateDeptModal);
      return;
    }

    function renderNode(node, level = 0) {
      const id = node.id;
      const name = escapeHTML(node.name || "");
      const code = escapeHTML(node.code || "");
      const userCount = node.user_count || 0;
      const expanded = !!state.localExpandedIds[id];
      const hasChildren = (node.children?.length || 0) > 0;

      // 搜索过滤
      if (keyword && !name.toLowerCase().includes(keyword.toLowerCase())) {
        const hasMatchingChild = node.children?.some(child =>
          child.name?.toLowerCase().includes(keyword.toLowerCase())
        );
        if (!hasMatchingChild) return "";
      }

      const indent = level * 20;
      const members = expanded ? (node.members || []) : [];
      const levelClass = "dept-node--level-" + Math.min(level, 3);
      const rootClass = level === 0 ? "dept-node--root" : "";

      let html = `
        <div class="dept-node ${rootClass} ${levelClass}" data-dept-id="${id}">
          <div class="dept-node__row" style="margin-left:${indent}px">
            ${hasChildren ? `
              <button class="dept-node__toggle ${expanded ? 'dept-node__toggle--expanded' : ''}" data-dept-id="${id}">
                ▶
              </button>
            ` : '<span class="dept-node__leaf">●</span>'}
            <div class="dept-node__info">
              <div class="dept-node__name">${name} <span class="dept-node__role-hint" title="双击设置角色">ⓘ</span></div>
              <div class="dept-node__meta">${code}${userCount > 0 ? ` · <span class="dept-node__badge">${userCount}</span>` : ''}</div>
            </div>
            <div class="dept-node__actions">
              <button class="dept-node__btn dept-node__btn--members" data-action="expand-local-members" data-dept-id="${id}">成员</button>
              <button class="dept-node__btn dept-node__btn--edit" data-action="set-dept-roles" data-dept-id="${id}">角色</button>
              <button class="dept-node__btn dept-node__btn--edit" data-action="edit-dept" data-dept-id="${id}">编辑</button>
              <button class="dept-node__btn dept-node__btn--add" data-action="add-child-dept" data-dept-id="${id}">+子</button>
              <button class="dept-node__btn dept-node__btn--delete" data-action="delete-dept" data-dept-id="${id}">删</button>
            </div>
          </div>
      `;

      // 展开后显示成员（带折叠动画）
      const expandedClass = expanded ? 'dept-expanded-content--visible' : '';
      if (expanded) {
        html += `<div class="dept-expanded-content dept-expanded-content--visible">`;
        html += `<div class="dept-members-area" style="margin-left:${indent + 20}px">`;
        if (members.length > 0) {
          html += `<div style="display:flex;flex-wrap:wrap;gap:6px;">`;
          members.forEach(member => {
            const memberName = escapeHTML(member.real_name || member.username || "");
            const memberDepts = Array.isArray(member.departments) ? member.departments : [];
            const otherDepts = memberDepts.filter(d => String(d.id) !== String(id));
            const extraHtml = otherDepts.length > 0
              ? `<span class="dept-member-tag__extra" title="${escapeHTML(otherDepts.map(d => d.name).join('、'))}">+${otherDepts.length}</span>`
              : '';
            html += `
              <span class="dept-member-tag">
                ${memberName}${extraHtml}
                <button class="dept-member-tag__remove" data-action="remove-member" data-dept-id="${id}" data-user-id="${member.id_str || member.id}">✕</button>
              </span>
            `;
          });
          html += `</div>`;
        } else {
          html += `<div class="dept-members-area__empty">暂无成员，拖拽左侧成员到部门行即可分配</div>`;
        }
        html += `</div>`;
        html += `</div>`; // close dept-expanded-content
      }

      // 渲染子节点（带折叠动画）
      if (hasChildren) {
        const childrenExpandedClass = expanded ? 'dept-children-wrapper--expanded' : '';
        html += `<div class="dept-children-wrapper ${childrenExpandedClass}" style="margin-left:8px;">`;
        node.children?.forEach(child => {
          html += renderNode(child, level + 1);
        });
        html += `</div>`;
      }

      html += `</div>`;
      return html;
    }

    container.innerHTML = tree.map(node => renderNode(node)).join('');

    // 绑定事件
    container.querySelectorAll(".dept-node__toggle").forEach(btn => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const deptId = parseInt(btn.dataset.deptId);
        state.localExpandedIds[deptId] = !state.localExpandedIds[deptId];
        if (state.localExpandedIds[deptId]) {
          loadDepartmentMembers(deptId).then(() => renderLocalDepartmentTree());
        } else {
          renderLocalDepartmentTree();
        }
      });
    });

    container.querySelectorAll("[data-action='expand-local-members']").forEach(btn => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const deptId = parseInt(btn.dataset.deptId);
        state.localExpandedIds[deptId] = true;
        loadDepartmentMembers(deptId).then(() => renderLocalDepartmentTree());
      });
    });

    container.querySelectorAll("[data-action='edit-dept']").forEach(btn => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const deptId = parseInt(btn.dataset.deptId);
        openEditDeptModal(deptId);
      });
    });

    container.querySelectorAll("[data-action='set-dept-roles']").forEach(btn => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const deptId = parseInt(btn.dataset.deptId);
        const dept = state.localDepartments.find(d => Number(d.id) === deptId);
        openDeptRoleModal(deptId, dept?.full_path || dept?.name || "");
      });
    });

    container.querySelectorAll("[data-action='delete-dept']").forEach(btn => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const deptId = parseInt(btn.dataset.deptId);
        confirmDeleteDept(deptId);
      });
    });

    container.querySelectorAll("[data-action='add-child-dept']").forEach(btn => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const deptId = parseInt(btn.dataset.deptId);
        openCreateChildDeptModal(deptId);
      });
    });

    container.querySelectorAll("[data-action='remove-member']").forEach(btn => {
      btn.addEventListener("click", (e) => {
        e.stopPropagation();
        const deptId = parseInt(btn.dataset.deptId);
        const userId = btn.dataset.userId;
        removeUserFromDept(deptId, userId);
      });
    });

    // 绑定拖放事件
    setupDropZones(container);
  }

  async function loadDepartmentMembers(deptId) {
    try {
      const { data } = await fetchJSON(`/api/departments/${deptId}/users`);
      if (!data || data.code !== 0) {
        return [];
      }
      const members = Array.isArray(data.data) ? data.data : (Array.isArray(data.data?.users) ? data.data.users : []);
      // 更新树中的成员
      function updateMembers(nodes) {
        for (const node of nodes) {
          if (node.id === deptId) {
            node.members = members;
            return true;
          }
          if (node.children?.length && updateMembers(node.children)) {
            return true;
          }
        }
        return false;
      }
      updateMembers(state.localDepartments);
    } catch (err) {
      console.error("加载部门成员失败:", err);
    }
  }

  // ==================== 拖拽功能 ====================

  function setupDragAndDrop(container) {
    container.querySelectorAll("[draggable='true']").forEach(el => {
      el.addEventListener("dragstart", (e) => {
        const dragType = el.dataset.dragType;
        const userId = el.dataset.userId;

        // 多选拖拽：如果拖拽的用户已被选中，则携带所有已选用户
        if (state.selectedUserIds.size > 0 && state.selectedUserIds.has(String(userId))) {
          const selectedUsers = [];
          state.selectedUserIds.forEach(uid => {
            const user = state.unassignedUsers.find(u => String(u.id_str || u.id) === uid);
            if (user) {
              selectedUsers.push({ user_id: uid, name: user.real_name || user.username });
            }
          });
          e.dataTransfer.setData("text/plain", JSON.stringify({
            type: "unassigned-batch",
            data: { users: selectedUsers }
          }));
        } else {
          const dragData = el.dataset.dragData;
          if (!dragData || !dragType) return;
          e.dataTransfer.setData("text/plain", JSON.stringify({
            type: dragType,
            data: JSON.parse(dragData)
          }));
        }
        e.dataTransfer.effectAllowed = "copy";
        el.classList.add("dragging");
        state.isDragging = true;
      });

      el.addEventListener("dragend", (e) => {
        el.classList.remove("dragging");
        // 清除所有 dragover 状态
        document.querySelectorAll(".dept-node--dragover").forEach(n => n.classList.remove("dept-node--dragover"));
        // 延迟重置拖拽标记，防止 click 事件误触发
        setTimeout(() => { state.isDragging = false; }, 100);
      });
    });
  }

  function setupDropZones(container) {
    async function handleDrop(deptId, dragDataStr, targetNode) {
      if (!dragDataStr) return;
      let parsed;
      try {
        parsed = JSON.parse(dragDataStr);
      } catch (err) {
        showStatus("error", "拖拽数据解析失败");
        return;
      }
      const { type, data } = parsed;
      try {
        if (type === "unassigned") {
          await assignUsersToDept(deptId, [data.user_id]);
        } else if (type === "unassigned-batch") {
          const userIds = (data.users || []).map(u => u.user_id);
          await assignUsersToDept(deptId, userIds);
        } else if (type === "assigned") {
          await assignUsersToDept(deptId, [data.user_id]);
        }
        // 放置成功动画
        if (targetNode) {
          targetNode.classList.add("dept-node--drop-success");
          setTimeout(() => targetNode.classList.remove("dept-node--drop-success"), 700);
        }
      } catch (err) {
        showStatus("error", "分配失败: " + err.message);
      }
    }

    // 部门节点行接受拖放
    container.querySelectorAll(".dept-node").forEach(node => {
      const row = node.querySelector(":scope > .dept-node__row");
      if (!row) return;
      const deptId = parseInt(node.dataset.deptId);

      row.addEventListener("dragover", (e) => {
        e.preventDefault();
        e.dataTransfer.dropEffect = "copy";
        node.classList.add("dept-node--dragover");
      });

      row.addEventListener("dragleave", (e) => {
        // 只在真正离开节点时移除
        if (!node.contains(e.relatedTarget)) {
          node.classList.remove("dept-node--dragover");
        }
      });

      row.addEventListener("drop", async (e) => {
        e.preventDefault();
        e.stopPropagation();
        node.classList.remove("dept-node--dragover");
        const dragData = e.dataTransfer.getData("text/plain");
        await handleDrop(deptId, dragData, node);
      });
    });

  }

  async function reloadExpandedMembers() {
    const expandedIds = Object.keys(state.localExpandedIds).filter(id => state.localExpandedIds[id]);
    if (expandedIds.length === 0) return;
    await Promise.all(expandedIds.map(id => loadDepartmentMembers(parseInt(id))));
    renderLocalDepartmentTree();
  }

  // ==================== 分配操作 ====================

  async function assignUsersToDept(deptId, userIds) {
    if (!userIds || userIds.length === 0) return;
    try {
      const { data } = await fetchJSON(`/api/departments/${deptId}/users`, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ user_ids: userIds })
      });
      if (!data || data.code !== 0) {
        throw new Error(data?.message || "分配失败");
      }
      const addedCount = parseInt(data.message?.match(/(\d+)/)?.[1]) || userIds.length;
      showStatus("success", "成功转岗 " + addedCount + " 个成员（已从原部门移除）");
      state.selectedUserIds.clear();
      updateSelectedCountBadge();
      state.localExpandedIds[deptId] = true;
      await loadLocalDepartments();
      await reloadExpandedMembers();
      await loadUnassignedUsers();
    } catch (err) {
      showStatus("error", err.message || "分配失败");
    }
  }

  async function removeUserFromDept(deptId, userId) {
    try {
      const { data } = await fetchJSON(`/api/departments/${deptId}/users/${userId}`, {
        method: "DELETE"
      });
      if (!data || data.code !== 0) {
        throw new Error(data?.message || "移除失败");
      }
      showStatus("success", "成员已移除");
      await loadLocalDepartments();
      await reloadExpandedMembers();
      await loadUnassignedUsers();
    } catch (err) {
      showStatus("error", err.message || "移除失败");
    }
  }

  // ==================== 部门 CRUD ====================

  function openCreateDeptModal() {
    state.editingDeptId = null;
    if (deptEditModalTitle) deptEditModalTitle.textContent = "新建部门";
    if (deptEditName) deptEditName.value = "";
    if (deptEditCode) deptEditCode.value = "";
    populateParentDeptSelect("");
    if (deptEditFormError) {
      deptEditFormError.classList.add("hidden");
      deptEditFormError.textContent = "";
    }
    setModalVisible(deptEditModal, true);
  }

  function openCreateChildDeptModal(parentId) {
    openCreateDeptModal();
    if (deptEditParent) deptEditParent.value = String(parentId);
  }

  function openEditDeptModal(deptId) {
    const dept = state.localDepartments.find(d => d.id === deptId);
    if (!dept) return;

    state.editingDeptId = deptId;
    if (deptEditModalTitle) deptEditModalTitle.textContent = "编辑部门";
    if (deptEditName) deptEditName.value = dept.name || "";
    if (deptEditCode) deptEditCode.value = dept.code || "";
    populateParentDeptSelect(dept.parent_id, deptId);
    if (deptEditFormError) {
      deptEditFormError.classList.add("hidden");
      deptEditFormError.textContent = "";
    }
    setModalVisible(deptEditModal, true);
  }

  function populateParentDeptSelect(selectedParentId, excludeId = null) {
    if (!deptEditParent) return;

    const options = ["<option value=\"\">无（根部门）</option>"];

    function addOptions(nodes, level = 0) {
      nodes.forEach(node => {
        if (excludeId && node.id === excludeId) return;
        const prefix = "　".repeat(level);
        const selected = node.id === selectedParentId ? " selected" : "";
        options.push(`<option value="${node.id}"${selected}>${prefix}${escapeHTML(node.name)}</option>`);
        if (node.children?.length) {
          addOptions(node.children, level + 1);
        }
      });
    }

    const tree = buildTree(state.localDepartments, "id", "parent_id");
    addOptions(tree);
    deptEditParent.innerHTML = options.join("");
  }

  async function saveDept() {
    if (!deptEditForm) return;

    const name = deptEditName?.value?.trim();
    const code = deptEditCode?.value?.trim();
    const parentId = deptEditParent?.value;

    if (!name || !code) {
      if (deptEditFormError) {
        deptEditFormError.textContent = "请填写部门名称和编码";
        deptEditFormError.classList.remove("hidden");
      }
      return;
    }

    if (deptEditSaveBtn) {
      deptEditSaveBtn.disabled = true;
      deptEditSaveBtn.textContent = "保存中...";
    }

    try {
      const payload = {
        name,
        code,
        parent_id: parentId ? parseInt(parentId) : null
      };

      let response;
      if (state.editingDeptId) {
        response = await fetchJSON(`/api/departments/${state.editingDeptId}`, {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
      } else {
        response = await fetchJSON("/api/departments", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload)
        });
      }

      if (!response.data || response.data.code !== 0) {
        throw new Error(response.data?.message || "保存失败");
      }

      showStatus("success", "部门保存成功");
      setModalVisible(deptEditModal, false);
      await loadLocalDepartments();
    } catch (err) {
      if (deptEditFormError) {
        deptEditFormError.textContent = err.message || "保存失败";
        deptEditFormError.classList.remove("hidden");
      }
    } finally {
      if (deptEditSaveBtn) {
        deptEditSaveBtn.disabled = false;
        deptEditSaveBtn.textContent = "保存";
      }
    }
  }

  async function confirmDeleteDept(deptId) {
    const dept = state.localDepartments.find(d => d.id === deptId);
    const deptName = dept?.name || `部门${deptId}`;

    if (!confirm(`确定要删除部门 "${deptName}" 吗？\n\n注意：删除后该部门的成员将变为未分配状态。`)) {
      return;
    }

    try {
      const { data } = await fetchJSON(`/api/departments/${deptId}`, {
        method: "DELETE"
      });
      if (!data || data.code !== 0) {
        throw new Error(data?.message || "删除失败");
      }
      showStatus("success", "部门删除成功");
      await Promise.all([loadLocalDepartments(), loadUnassignedUsers()]);
    } catch (err) {
      showStatus("error", err.message || "删除失败");
    }
  }

  // ==================== 移动端分配弹窗 ====================

  function openAssignUserModal(userId, userName) {
    state.pendingAssignUser = { id: userId, name: userName };

    if (assignUserInfo) {
      assignUserInfo.textContent = `将 "${userName}" 分配到：`;
    }

    // 填充部门下拉
    populateParentDeptSelect(null);
    if (assignTargetDept) {
      // 复用 populateParentDeptSelect 的逻辑，但需要修改
      const options = ["<option value=\"\">请选择部门</option>"];

      function addOptions(nodes, level = 0) {
        nodes.forEach(node => {
          const prefix = "　".repeat(level);
          options.push(`<option value="${node.id}">${prefix}${escapeHTML(node.name)}</option>`);
          if (node.children?.length) {
            addOptions(node.children, level + 1);
          }
        });
      }

      const tree = buildTree(state.localDepartments, "id", "parent_id");
      addOptions(tree);
      assignTargetDept.innerHTML = options.join("");
    }

    if (assignFormError) {
      assignFormError.classList.add("hidden");
      assignFormError.textContent = "";
    }

    setModalVisible(assignUserModal, true);
  }

  async function saveAssignUser() {
    if (!state.pendingAssignUser || !assignTargetDept) return;

    const targetDeptId = parseInt(assignTargetDept.value);
    if (!targetDeptId) {
      if (assignFormError) {
        assignFormError.textContent = "请选择目标部门";
        assignFormError.classList.remove("hidden");
      }
      return;
    }

    if (assignSaveBtn) {
      assignSaveBtn.disabled = true;
      assignSaveBtn.textContent = "分配中...";
    }

    try {
      await assignUsersToDept(targetDeptId, [state.pendingAssignUser.id]);
      setModalVisible(assignUserModal, false);
    } finally {
      if (assignSaveBtn) {
        assignSaveBtn.disabled = false;
        assignSaveBtn.textContent = "分配";
      }
    }
  }

  // ==================== 四角色分配弹窗 ====================

  const deptRoleModal = qs("#deptRoleModal");
  const deptRoleDeptName = qs("#deptRoleDeptName");
  const deptRoleCurrentRole = qs("#deptRoleCurrentRole");
  const deptRoleSelectedList = qs("#deptRoleSelectedList");
  const deptRoleSelectedEmpty = qs("#deptRoleSelectedEmpty");
  const deptRoleAvailableList = qs("#deptRoleAvailableList");
  const deptRoleAvailableEmpty = qs("#deptRoleAvailableEmpty");
  const deptRoleSearch = qs("#deptRoleSearch");
  const deptRoleSaveBtn = qs("#deptRoleSaveBtn");
  const deptRoleFormError = qs("#deptRoleFormError");
  const deptRoleLabelSection = qs("#deptRoleLabelSection");
  const deptRoleScopeHint = qs("#deptRoleScopeHint");
  const deptRoleFooterHint = qs("#deptRoleFooterHint");

  const roleState = {
    scopeType: "department",
    deptId: null,
    deptName: "",
    regionName: "",
    currentRole: "purchase",
    allUsers: [],
    filteredUsers: [],
    selectedUsersByRole: {},
    modifiedRoles: new Set(),
  };

  function currentSelectedIds() {
    if (!roleState.selectedUsersByRole[roleState.currentRole]) {
      roleState.selectedUsersByRole[roleState.currentRole] = [];
    }
    return roleState.selectedUsersByRole[roleState.currentRole];
  }

  const roleLabels = {
    purchase: "采购",
    asset_admin: "资产管理员",
    it_engineer: "IT工程师",
    finance: "财务",
    admin: "管理员",
  };

  async function openDeptRoleModal(deptId, deptName) {
    roleState.scopeType = "department";
    roleState.deptId = deptId;
    roleState.deptName = deptName;
    roleState.regionName = "";
    roleState.currentRole = "purchase";
    roleState.selectedUsersByRole = {};
    roleState.modifiedRoles = new Set();

    if (deptRoleDeptName) deptRoleDeptName.textContent = deptName;
    if (deptRoleFormError) { deptRoleFormError.classList.add("hidden"); deptRoleFormError.textContent = ""; }
    if (deptRoleScopeHint) {
      deptRoleScopeHint.textContent = "部门四角色用于清理历史配置；后续请在存放位置中维护四角色负责人。";
    }
    if (deptRoleFooterHint) {
      deptRoleFooterHint.textContent = "清空某个角色的已选用户并保存，即可移除该部门上的历史角色负责人。";
    }

    // 判断是否为根部门
    const dept = state.localDepartments.find(d => d.id === deptId);
    const isRoot = !dept || !dept.parent_id;
    if (deptRoleLabelSection) {
      if (isRoot) {
        deptRoleLabelSection.classList.remove("hidden");
        loadRoleLabels();
      } else {
        deptRoleLabelSection.classList.add("hidden");
      }
    }

    // 加载用户列表
    try {
      const { data } = await fetchJSON("/api/users?page=1&page_size=1000");
      roleState.allUsers = data?.data || [];
      roleState.filteredUsers = [...roleState.allUsers];
    } catch (err) {
      roleState.allUsers = [];
      roleState.filteredUsers = [];
    }

    renderRoleTabs();
    await loadRoleAssignments();
    renderAvailableUsers();
    setModalVisible(deptRoleModal, true);
  }

  async function loadRoleLabels() {
    try {
      const { data } = await fetchJSON("/api/admin/role-labels");
      if (data?.data) {
        const labels = data.data;
        const p = qs("#deptRoleLabelPurchase");
        const a = qs("#deptRoleLabelAssetAdmin");
        const it = qs("#deptRoleLabelIT");
        const f = qs("#deptRoleLabelFinance");
        if (p) p.value = labels.purchase || "";
        if (a) a.value = labels.asset_admin || "";
        if (it) it.value = labels.it_engineer || "";
        if (f) f.value = labels.finance || "";
      }
    } catch (err) {
      console.error("加载角色标签失败:", err);
    }
  }

  async function openStorageLocationRoleModal(location) {
    if (!location) return;
    roleState.scopeType = "storage_location";
    roleState.deptId = null;
    roleState.deptName = String(location.name || "");
    roleState.regionName = String(location.name || "");
    roleState.currentRole = "purchase";
    roleState.selectedUsersByRole = {};
    roleState.modifiedRoles = new Set();
    const assignments = location.role_assignments || {};
    Object.keys(assignments).forEach((role) => {
      roleState.selectedUsersByRole[role] = (Array.isArray(assignments[role]) ? assignments[role] : [])
        .map((uid) => String(uid));
    });

    if (deptRoleDeptName) deptRoleDeptName.textContent = roleState.regionName;
    if (deptRoleFormError) { deptRoleFormError.classList.add("hidden"); deptRoleFormError.textContent = ""; }
    if (deptRoleLabelSection) deptRoleLabelSection.classList.add("hidden");
    if (deptRoleScopeHint) {
      deptRoleScopeHint.textContent = "存放位置四角色仅可处理对应存放位置的流程和资产。";
    }
    if (deptRoleFooterHint) {
      deptRoleFooterHint.textContent = "存放位置角色仅可处理对应存放位置的流程和资产。";
    }

    try {
      const { data } = await fetchJSON("/api/users?page=1&page_size=1000");
      roleState.allUsers = data?.data || [];
      roleState.filteredUsers = [...roleState.allUsers];
    } catch (err) {
      roleState.allUsers = [];
      roleState.filteredUsers = [];
    }

    renderRoleTabs();
    renderSelectedUsers();
    renderAvailableUsers();
    setModalVisible(deptRoleModal, true);
  }
  window.openStorageLocationRoleModal = openStorageLocationRoleModal;

  function renderRoleTabs() {
    const tabs = document.querySelectorAll("#deptRoleSelector .role-tab");
    tabs.forEach(tab => {
      const role = tab.dataset.role;
      if (role === roleState.currentRole) {
        tab.style.background = "#4f46e5";
        tab.style.color = "#fff";
        tab.style.borderColor = "#4f46e5";
      } else {
        tab.style.background = "#fff";
        tab.style.color = "#374151";
        tab.style.borderColor = "#d1d5db";
      }
    });
    if (deptRoleCurrentRole) {
      deptRoleCurrentRole.textContent = roleLabels[roleState.currentRole] || roleState.currentRole;
    }
  }

  async function loadRoleAssignments() {
    roleState.selectedUsersByRole = {};
    if (roleState.scopeType === "storage_location") {
      renderSelectedUsers();
      return;
    }
    try {
      const { data } = await fetchJSON("/api/departments");
      if (data?.data) {
        const dept = Array.isArray(data.data) ? data.data.find(d => d.id === roleState.deptId) : null;
        if (dept?.role_assignments) {
          Object.keys(dept.role_assignments).forEach(role => {
            roleState.selectedUsersByRole[role] = dept.role_assignments[role].map(u => String(u.id_str || u.id || u.ID || u.Id));
          });
        }
      }
    } catch (err) {
      console.error("加载角色分配失败:", err);
    }
    renderSelectedUsers();
  }

  function renderSelectedUsers() {
    if (!deptRoleSelectedList) return;
    const ids = currentSelectedIds();
    if (ids.length === 0) {
      if (deptRoleSelectedEmpty) deptRoleSelectedEmpty.classList.remove("hidden");
      deptRoleSelectedList.classList.add("hidden");
      deptRoleSelectedList.innerHTML = "";
      return;
    }
    if (deptRoleSelectedEmpty) deptRoleSelectedEmpty.classList.add("hidden");
    deptRoleSelectedList.classList.remove("hidden");
    deptRoleSelectedList.innerHTML = ids.map(uid => {
      const user = roleState.allUsers.find(u => String(u.id_str || u.id) === uid);
      const name = user ? (user.real_name || user.username) : uid;
      return `<span style="display:inline-flex;align-items:center;gap:4px;padding:2px 8px;background:#eef2ff;color:#4338ca;border-radius:9999px;font-size:0.75rem;">${escapeHTML(name)}<button style="cursor:pointer;color:#ef4444;background:none;border:none;font-size:0.875rem;" data-role-action="remove" data-uid="${uid}">✕</button></span>`;
    }).join("");
  }

  function renderAvailableUsers() {
    if (!deptRoleAvailableList) return;
    const keyword = (deptRoleSearch?.value || "").toLowerCase();
    let users = [...roleState.allUsers];
    if (keyword) {
      users = users.filter(u =>
        (u.real_name || "").toLowerCase().includes(keyword) ||
        (u.username || "").toLowerCase().includes(keyword) ||
        (u.department?.name || "").toLowerCase().includes(keyword)
      );
    }
    // 排除已选的
    const selectedSet = new Set(currentSelectedIds());
    users = users.filter(u => !selectedSet.has(String(u.id_str || u.id)));

    if (users.length === 0) {
      if (deptRoleAvailableEmpty) { deptRoleAvailableEmpty.classList.remove("hidden"); deptRoleAvailableEmpty.textContent = "没有可选择的用户"; }
      deptRoleAvailableList.innerHTML = "";
      return;
    }
    if (deptRoleAvailableEmpty) deptRoleAvailableEmpty.classList.add("hidden");
    deptRoleAvailableList.innerHTML = users.map(u => {
      const uid = String(u.id_str || u.id);
      const name = escapeHTML(u.real_name || u.username);
      const dept = escapeHTML(u.department?.name || "");
      return `<div style="padding:4px 8px;border-radius:6px;cursor:pointer;font-size:0.875rem;display:flex;justify-content:space-between;" data-role-action="add" data-uid="${uid}"><span>${name}</span><span style="color:#9ca3af;font-size:0.75rem;">${dept}</span></div>`;
    }).join("");
  }

  // 角色Tab点击
  document.querySelectorAll("#deptRoleSelector .role-tab").forEach(tab => {
    tab.addEventListener("click", () => {
      roleState.currentRole = tab.dataset.role;
      renderRoleTabs();
      renderSelectedUsers();
      renderAvailableUsers();
    });
  });

  // 已选用户区点击（移除）
  if (deptRoleSelectedList) {
    deptRoleSelectedList.addEventListener("click", (e) => {
      const btn = e.target.closest("[data-role-action='remove']");
      if (!btn) return;
      const uid = btn.dataset.uid;
      const ids = currentSelectedIds();
      const idx = ids.indexOf(uid);
      if (idx !== -1) {
        ids.splice(idx, 1);
        roleState.modifiedRoles.add(roleState.currentRole);
      }
      renderSelectedUsers();
      renderAvailableUsers();
    });
  }

  // 可选用户区点击（添加）
  if (deptRoleAvailableList) {
    deptRoleAvailableList.addEventListener("click", (e) => {
      const row = e.target.closest("[data-role-action='add']");
      if (!row) return;
      const uid = row.dataset.uid;
      const ids = currentSelectedIds();
      if (!ids.includes(uid)) {
        ids.push(uid);
        roleState.modifiedRoles.add(roleState.currentRole);
      }
      renderSelectedUsers();
      renderAvailableUsers();
    });
  }

  // 搜索
  if (qs("#deptRoleSearchBtn")) {
    qs("#deptRoleSearchBtn").addEventListener("click", () => renderAvailableUsers());
  }
  if (qs("#deptRoleClearSearchBtn")) {
    qs("#deptRoleClearSearchBtn").addEventListener("click", () => {
      if (deptRoleSearch) deptRoleSearch.value = "";
      renderAvailableUsers();
    });
  }
  if (deptRoleSearch) {
    deptRoleSearch.addEventListener("input", () => renderAvailableUsers());
  }

  // 关闭弹窗
  qsa("[data-close-dept-role-modal]").forEach(btn => {
    btn.addEventListener("click", () => setModalVisible(deptRoleModal, false));
  });
  if (deptRoleModal) {
    deptRoleModal.addEventListener("click", (e) => {
      if (e.target === deptRoleModal) setModalVisible(deptRoleModal, false);
    });
  }

  // 保存角色分配
  if (deptRoleSaveBtn) {
    deptRoleSaveBtn.addEventListener("click", async () => {
      if (roleState.scopeType === "department" && !roleState.deptId) return;
      if (roleState.scopeType === "storage_location" && !roleState.regionName) return;
      if (deptRoleFormError) { deptRoleFormError.classList.add("hidden"); deptRoleFormError.textContent = ""; }
      deptRoleSaveBtn.disabled = true;
      deptRoleSaveBtn.textContent = "保存中...";
      try {
        const scopeType = roleState.scopeType;
        const scopeName = roleState.deptName;
        // 存放位置角色共用一份配置，必须逐个保存，避免并发覆盖其他角色。
        const assignments = Object.entries(roleState.selectedUsersByRole)
          .filter(([role]) => scopeType !== "storage_location" || roleState.modifiedRoles.has(role))
          .map(([role, userIds]) => [role, [...(userIds || [])]]);
        const url = roleState.scopeType === "storage_location"
          ? `/api/storage-locations/${encodeURIComponent(roleState.regionName)}/roles`
          : `/api/departments/${roleState.deptId}/roles`;
        for (const [role, userIds] of assignments) {
          const res = await fetchJSON(url, {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ role, user_ids: userIds }),
          });
          if (!res.data || res.data.code !== 0) {
            throw new Error(res.data?.message || `保存${roleLabels[role] || role}失败`);
          }
        }
        // 如果是根部门，同时保存角色标签
        if (deptRoleLabelSection && !deptRoleLabelSection.classList.contains("hidden")) {
          const p = qs("#deptRoleLabelPurchase")?.value?.trim();
          const a = qs("#deptRoleLabelAssetAdmin")?.value?.trim();
          const it = qs("#deptRoleLabelIT")?.value?.trim();
          const f = qs("#deptRoleLabelFinance")?.value?.trim();
          const labels = {};
          if (p) labels.purchase = p;
          if (a) labels.asset_admin = a;
          if (it) labels.it_engineer = it;
          if (f) labels.finance = f;
          if (Object.keys(labels).length > 0) {
            await fetchJSON("/api/admin/role-labels", {
              method: "PUT",
              headers: { "Content-Type": "application/json" },
              body: JSON.stringify({ labels }),
            });
          }
        }
        setModalVisible(deptRoleModal, false);
        if (scopeType === "storage_location") {
          if (typeof window.reloadPersonnelStorageLocations === "function") {
            await window.reloadPersonnelStorageLocations({ successMessage: `${scopeName} 的角色分配已保存` });
          }
        } else {
          showStatus("success", `${scopeName} 的所有角色已更新`);
          await loadLocalDepartments();
          await reloadExpandedMembers();
        }
      } catch (err) {
        if (deptRoleFormError) {
          deptRoleFormError.textContent = err.message || "保存失败";
          deptRoleFormError.classList.remove("hidden");
        }
      } finally {
        deptRoleSaveBtn.disabled = false;
        deptRoleSaveBtn.textContent = "保存";
      }
    });
  }

  // ==================== 事件绑定 ====================

  // All dept sections visible on one page - no sub-tab switching needed
  // Data is loaded by the top-level tab switch handler

  // 刷新按钮
  if (reloadBtn) reloadBtn.addEventListener("click", () => loadLocalDepartments());
  if (reloadUnassignedBtn) reloadUnassignedBtn.addEventListener("click", () => loadUnassignedUsers());

  // 新建部门按钮
  if (createDeptBtn) createDeptBtn.addEventListener("click", openCreateDeptModal);

  // 从企微导入部门
  const importWxDeptsBtn = qs("#importWxDeptsBtn");
  if (importWxDeptsBtn) importWxDeptsBtn.addEventListener("click", async () => {
    if (!confirm("确认将企微部门组织架构导入为本地部门？已有同名部门将被跳过，并自动分配成员。")) return;
    importWxDeptsBtn.disabled = true;
    importWxDeptsBtn.textContent = "导入中...";
    try {
      const { data } = await fetchJSON("/api/departments/import-from-wx", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ assign_members: true })
      });
      if (data && data.code === 0) {
        showStatus("success", data.message || "导入成功");
        await Promise.all([loadLocalDepartments(), loadUnassignedUsers()]);
      } else {
        showStatus("error", data?.message || "导入失败");
      }
    } catch (err) {
      showStatus("error", "导入失败: " + err.message);
    } finally {
      importWxDeptsBtn.disabled = false;
      importWxDeptsBtn.textContent = "从企微导入";
    }
  });
  // 全选 / 取消选择
  const selectAllBtn = qs("#selectAllUnassignedBtn");
  const clearSelBtn = qs("#clearSelectionBtn");
  if (selectAllBtn) selectAllBtn.addEventListener("click", selectAllFiltered);
  if (clearSelBtn) clearSelBtn.addEventListener("click", clearAllSelection);

  // 搜索框
  const searchInputs = [
    [unassignedSearchInput, renderUnassignedList],
    [localDeptSearchInput, renderLocalDepartmentTree],
  ];

  searchInputs.forEach(([input, renderer]) => {
    if (input) {
      input.addEventListener("input", () => renderer?.());
      input.addEventListener("keydown", (e) => {
        if (e.key === "Enter") renderer?.();
      });
    }
  });

  // 部门编辑弹窗
  if (deptEditForm) {
    deptEditForm.addEventListener("submit", (e) => {
      e.preventDefault();
      saveDept();
    });
  }

  qsa("[data-close-dept-edit-modal]").forEach(btn => {
    btn.addEventListener("click", () => setModalVisible(deptEditModal, false));
  });

  // 分配成员弹窗
  if (assignUserForm) {
    assignUserForm.addEventListener("submit", (e) => {
      e.preventDefault();
      saveAssignUser();
    });
  }

  qsa("[data-close-assign-modal]").forEach(btn => {
    btn.addEventListener("click", () => setModalVisible(assignUserModal, false));
  });

  // ==================== 初始化加载 ====================

  loadUnassignedUsers();
  loadLocalDepartments();

}
