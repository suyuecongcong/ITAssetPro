// 供应商管理页


function initSuppliersPage() {
  const list = qs("#supplierList");
  if (!list) return;
  const empty = qs("#supplierEmpty");
  const search = qs("#supplierSearch");
  const refreshBtn = qs("#supplierRefresh");
  const countEl = qs("#supplierCount");
  const statusEl = qs("#supplierStatus");
  const statusInline = qs("#supplierStatusInline");
  const modal = qs("#supplierModal");
  const openModalBtn = qs("#supplierOpenModal");
  const closeModalBtn = qs("#supplierModalClose");
  const cancelModalBtn = qs("#supplierModalCancel");
  const createBtn = qs("#supplierCreateBtn");
  const createStatus = qs("#supplierCreateStatus");
  const nameInput = qs("#supplierNameInput");
  const addressInput = qs("#supplierAddressInput");
  const contactInput = qs("#supplierContactInput");
  const phoneInput = qs("#supplierPhoneInput");
  const rowTemplate = qs("#supplierRowTemplate");
  const totalEl = qs("#supplierTotal");
  const pageEl = qs("#supplierPage");
  const totalPagesEl = qs("#supplierTotalPages");
  const prevBtn = qs("#supplierPrev");
  const nextBtn = qs("#supplierNext");
  const role = (document.body.dataset.role || "").trim();
  const isAdmin = role === "admin";
  let state = { page: 1, pageSize: 20, total: 0, keyword: "", editingId: null };

  function render(items, total) {
    const totalCount = Array.isArray(items) ? items.length : 0;

    if (!totalCount) {
      list.innerHTML = "";
      empty && empty.classList.remove("hidden");
      if (countEl) countEl.textContent = "0";
      totalEl && (totalEl.textContent = String(total || 0));
      return;
    }

    empty && empty.classList.add("hidden");
    if (countEl) countEl.textContent = String(total || totalCount);
    totalEl && (totalEl.textContent = String(total || totalCount));
    if (!rowTemplate) return;

    const frag = document.createDocumentFragment();

    items.forEach((s) => {
      const clone = rowTemplate.content.firstElementChild.cloneNode(true);
      clone.dataset.supplierId = s.id;
      const name = escapeHTML(s.name || "-");
      const address = escapeHTML(s.address || "-");
      const contact = escapeHTML(s.contact || "-");
      const phone = escapeHTML(s.phone || "-");

      const initialEl = clone.querySelector(".js-supplier-initial");
      const nameEl = clone.querySelector(".js-supplier-name");
      const addrEl = clone.querySelector(".js-supplier-address");
      const addrMobileEl = clone.querySelector(".js-supplier-address-mobile");
      const contactEl = clone.querySelector(".js-supplier-contact");
      const phoneEl = clone.querySelector(".js-supplier-phone");
      const delBtn = clone.querySelector(".js-supplier-delete");
      const editBtn = clone.querySelector(".js-supplier-edit");
      const adminNote = clone.querySelector(".js-supplier-admin-note");

      if (initialEl) initialEl.textContent = name.slice(0, 1) || "-";
      if (nameEl) nameEl.textContent = name;
      if (addrEl) addrEl.textContent = address;
      if (addrMobileEl) addrMobileEl.textContent = address;
      if (contactEl) contactEl.textContent = contact;
      if (phoneEl) phoneEl.textContent = phone;

      if (editBtn) {
        if (!isAdmin) {
          editBtn.classList.add("hidden");
        } else {
          editBtn.dataset.editSupplier = s.id;
          editBtn.addEventListener("click", () => openModal("edit", s));
        }
      }

      if (delBtn) {
        delBtn.dataset.delSupplier = s.id;
        if (!isAdmin) delBtn.classList.add("hidden");
      }
      if (adminNote && !isAdmin) {
        adminNote.classList.remove("hidden");
      }

      frag.appendChild(clone);
    });

    list.innerHTML = "";
    list.appendChild(frag);

    if (isAdmin) {
      list.querySelectorAll("[data-del-supplier]").forEach((btn) => {
        btn.addEventListener("click", async () => {
          const id = btn.dataset.delSupplier;
          if (!id) return;
          const ok = await modalConfirm("确定删除该供应商？", { danger: true, confirmText: "删除" });
          if (!ok) return;
          btn.disabled = true;
          try {
            const { data } = await fetchJSON(`/api/suppliers/${id}`, { method: "DELETE" });
            if (data && data.code === 0) {
              load();
            }
          } catch (err) {
            // ignore
          } finally {
            btn.disabled = false;
          }
        });
      });
    }
  }

  function updatePager(total, page, pageSize) {
    const totalPages = Math.max(1, Math.ceil((total || 0) / (pageSize || 1)));
    pageEl && (pageEl.textContent = String(page));
    totalPagesEl && (totalPagesEl.textContent = String(totalPages));
    if (prevBtn) prevBtn.disabled = page <= 1;
    if (nextBtn) nextBtn.disabled = page >= totalPages;
  }

  async function load(keyword = state.keyword, page = state.page) {
    statusEl && (statusEl.textContent = "加载中...");
    statusInline && (statusInline.textContent = "加载中...");
    state.keyword = keyword || "";
    try {
      const params = new URLSearchParams();
      if (state.keyword) params.set("keyword", state.keyword);
      params.set("page", String(page || 1));
      params.set("page_size", String(state.pageSize));
      const query = params.toString() ? `?${params.toString()}` : "";
      const { data } = await fetchJSON(`/api/suppliers${query}`);
      if (!data || data.code !== 0) throw new Error();
      const payload = data.data || {};
      const items = payload.items || [];
      const total = payload.total ?? items.length;
      const currentPage = payload.page || page || 1;
      const pageSize = payload.page_size || state.pageSize;
      state = { ...state, page: currentPage, pageSize, total };
      render(items, total);
      updatePager(total, currentPage, pageSize);
      statusEl && (statusEl.textContent = state.keyword ? `已过滤：${state.keyword}` : "");
      statusInline && (statusInline.textContent = state.keyword ? `已过滤：${state.keyword}` : "最新列表");
    } catch (err) {
      render([], 0);
      updatePager(0, 1, state.pageSize);
      statusEl && (statusEl.textContent = "加载失败");
      statusInline && (statusInline.textContent = "加载失败");
    }
  }

  async function handleCreate() {
    if (!createBtn || !nameInput) return;
    const name = (nameInput.value || "").trim();
    if (!name) {
      createStatus && (createStatus.textContent = "名称必填");
      nameInput.focus();
      return;
    }
    const payload = {
      name,
      address: (addressInput?.value || "").trim(),
      contact: (contactInput?.value || "").trim(),
      phone: (phoneInput?.value || "").trim(),
    };

    createBtn.disabled = true;
    createStatus && (createStatus.textContent = "提交中...");
    try {
      const url = state.editingId ? `/api/suppliers/${state.editingId}` : "/api/suppliers";
      const method = state.editingId ? "PUT" : "POST";
      const { data } = await fetchJSON(url, {
        method,
        body: JSON.stringify(payload),
      });
      if (!data || data.code !== 0) throw new Error(data?.message || "创建失败");
      createStatus && (createStatus.textContent = state.editingId ? "已更新" : "已保存，列表已更新");
      nameInput.value = "";
      addressInput && (addressInput.value = "");
      contactInput && (contactInput.value = "");
      phoneInput && (phoneInput.value = "");
      modal && modal.classList.add("hidden");
      state.editingId = null;
      load(state.keyword, state.page);
    } catch (err) {
      createStatus && (createStatus.textContent = err.message || "创建失败");
    } finally {
      createBtn.disabled = false;
    }
  }

  function openModal(mode = "create", supplier = null) {
    state.editingId = mode === "edit" && supplier ? supplier.id : null;
    if (mode === "edit" && supplier) {
      nameInput && (nameInput.value = supplier.name || "");
      addressInput && (addressInput.value = supplier.address || "");
      contactInput && (contactInput.value = supplier.contact || "");
      phoneInput && (phoneInput.value = supplier.phone || "");
      createStatus && (createStatus.textContent = "修改后保存");
    } else {
      nameInput && (nameInput.value = "");
      addressInput && (addressInput.value = "");
      contactInput && (contactInput.value = "");
      phoneInput && (phoneInput.value = "");
      createStatus && (createStatus.textContent = "");
    }
    if (modal) {
      modal.classList.remove("hidden");
      nameInput && nameInput.focus();
    }
  }

  function closeModal() {
    if (modal) modal.classList.add("hidden");
    state.editingId = null;
  }

  load();
  if (search) {
    search.addEventListener(
      "input",
      debounce((e) => {
        state.page = 1;
        load(e.target.value || "", 1);
      }, 300)
    );
  }
  if (refreshBtn) {
    refreshBtn.addEventListener("click", () => {
      search && (search.value = "");
      load("");
    });
  }
  openModalBtn && openModalBtn.addEventListener("click", openModal);
  closeModalBtn && closeModalBtn.addEventListener("click", closeModal);
  cancelModalBtn && cancelModalBtn.addEventListener("click", closeModal);
  modal && modal.addEventListener("click", (e) => {
    if (e.target === modal) closeModal();
  });
  if (createBtn) {
    createBtn.addEventListener("click", handleCreate);
    [nameInput, addressInput, contactInput, phoneInput].forEach((inp) => {
      inp && inp.addEventListener("keyup", (e) => {
        if (e.key === "Enter") handleCreate();
      });
    });
  }
}
