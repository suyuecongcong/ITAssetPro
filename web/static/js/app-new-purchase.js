(function () {
  const get = (id) => document.getElementById(id);
  const button = get("create-new-purchase-btn");
  if (!button) return;
  const modal = get("newPurchaseModal");
  const error = get("newPurchaseError");
  const submit = get("newPurchaseSubmit");
  const files = get("newPurchaseFiles");
  const templateUpload = get("newPurchaseTemplateUpload");
  const canManage = getCurrentRoles().some(role => role === "admin" || role === "it_engineer");
  get("newPurchaseTemplateManager").classList.toggle("hidden", !canManage);
  let pendingAttachments = [];

  function showError(message) {
    error.textContent = message || "请求失败";
    error.classList.remove("hidden");
  }
  function close() { modal.classList.add("hidden"); modal.classList.remove("flex"); }
  async function request(url, options) {
    const { data } = await fetchJSON(url, options);
    if (!data || data.code !== 0) throw new Error((data && data.message) || "请求失败");
    return data.data;
  }
  async function loadTemplates() {
    const templates = await request("/api/new-purchases/templates");
    get("newPurchaseTemplates").innerHTML = templates.length ? templates.map(file =>
      `<li><a class="text-blue-600 underline" href="/api/new-purchases/attachments/${encodeURIComponent(file.id)}">${escapeHTML(file.name)}</a></li>`
    ).join("") : '<li class="text-gray-500">暂无附件模板，请联系管理员或 IT 工程师上传。</li>';
  }
  async function upload(file, kind) {
    if (!file || file.size <= 0 || file.size > 10 * 1024 * 1024) throw new Error("每个附件须为非空文件，且不能超过10MB");
    const body = new FormData();
    body.append("file", file);
    body.append("kind", kind);
    return request("/api/new-purchases/attachments", { method: "POST", body });
  }
  button.addEventListener("click", async () => {
    error.classList.add("hidden");
    modal.classList.remove("hidden"); modal.classList.add("flex");
    try {
      await loadTemplates();
      const response = await fetchJSON("/api/user/departments");
      if (!response.ok || !Array.isArray(response.data && response.data.data)) throw new Error("读取处理部门失败");
      const departments = response.data.data;
      const select = get("newPurchaseDepartment");
      select.innerHTML = departments.map(d => `<option value="${escapeHTML(String(d.id))}">${escapeHTML(d.name)}</option>`).join("");
      get("newPurchaseDepartmentWrap").classList.toggle("hidden", departments.length <= 1);
    } catch (err) { showError(err.message); }
  });
  get("newPurchaseClose").addEventListener("click", close);
  get("newPurchaseCancel").addEventListener("click", close);
  modal.addEventListener("click", event => { if (event.target === modal) close(); });
  files.addEventListener("change", () => { pendingAttachments = []; });
  templateUpload.addEventListener("click", async () => {
    templateUpload.disabled = true;
    error.classList.add("hidden");
    try {
      await upload(get("newPurchaseTemplateFile").files[0], "template");
      get("newPurchaseTemplateFile").value = "";
      await loadTemplates();
    } catch (err) { showError(err.message); }
    finally { templateUpload.disabled = false; }
  });
  submit.addEventListener("click", async () => {
    if (submit.disabled) return;
    error.classList.add("hidden");
    const description = get("newPurchaseDescription").value.trim();
    const selected = Array.from(files.files);
    if (!description) { showError("请填写新购需求"); return; }
    if (!selected.length || selected.length > 5) { showError("请上传1至5个申请附件"); return; }
    if (selected.some(file => file.size <= 0 || file.size > 10 * 1024 * 1024)) { showError("每个附件须为非空文件，且不能超过10MB"); return; }
    submit.disabled = true;
    files.disabled = true;
    try {
      for (let index = pendingAttachments.length; index < selected.length; index++) {
        const attachment = await upload(selected[index], "application");
        pendingAttachments.push(attachment.id);
      }
      await request("/api/new-purchases", {
        method: "POST",
        body: JSON.stringify({ description, department_id: get("newPurchaseDepartment").value || undefined, attachment_ids: pendingAttachments }),
      });
      window.location.href = "/workflow/pending";
    } catch (err) { showError(err.message); }
    finally { submit.disabled = false; files.disabled = false; }
  });
})();
