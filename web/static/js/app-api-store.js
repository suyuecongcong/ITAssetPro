// API 开放平台管理页面 JS
(function() {
    'use strict';

    let keysData = [];
    let editingKeyId = null;
    let logsPage = 1;
    let currentDocsFilter = 'all';

    // Scope 分组颜色映射
    const GROUP_COLORS = {
        '资产管理': {bg:'bg-blue-50',text:'text-blue-700',border:'border-blue-200',tag:'bg-blue-100 text-blue-800'},
        '维修管理': {bg:'bg-orange-50',text:'text-orange-700',border:'border-orange-200',tag:'bg-orange-100 text-orange-800'},
        '通用资产': {bg:'bg-cyan-50',text:'text-cyan-700',border:'border-cyan-200',tag:'bg-cyan-100 text-cyan-800'},
        '无形资产': {bg:'bg-purple-50',text:'text-purple-700',border:'border-purple-200',tag:'bg-purple-100 text-purple-800'},
        '行政资产': {bg:'bg-teal-50',text:'text-teal-700',border:'border-teal-200',tag:'bg-teal-100 text-teal-800'},
        '组织架构': {bg:'bg-indigo-50',text:'text-indigo-700',border:'border-indigo-200',tag:'bg-indigo-100 text-indigo-800'},
        '供应商': {bg:'bg-amber-50',text:'text-amber-700',border:'border-amber-200',tag:'bg-amber-100 text-amber-800'},
        '库存盘点': {bg:'bg-green-50',text:'text-green-700',border:'border-green-200',tag:'bg-green-100 text-green-800'},
        '工作流': {bg:'bg-rose-50',text:'text-rose-700',border:'border-rose-200',tag:'bg-rose-100 text-rose-800'},
        '系统配置': {bg:'bg-gray-50',text:'text-gray-700',border:'border-gray-200',tag:'bg-gray-100 text-gray-800'},
        '统计报表': {bg:'bg-emerald-50',text:'text-emerald-700',border:'border-emerald-200',tag:'bg-emerald-100 text-emerald-800'},
        '数据推送': {bg:'bg-yellow-50',text:'text-yellow-700',border:'border-yellow-200',tag:'bg-yellow-100 text-yellow-800'},
        '特殊权限': {bg:'bg-red-50',text:'text-red-700',border:'border-red-200',tag:'bg-red-100 text-red-800'},
        '设备查询': {bg:'bg-fuchsia-50',text:'text-fuchsia-700',border:'border-fuchsia-200',tag:'bg-fuchsia-100 text-fuchsia-800'},
        '第三方API': {bg:'bg-violet-50',text:'text-violet-700',border:'border-violet-200',tag:'bg-violet-100 text-violet-800'},
        '系统': {bg:'bg-slate-50',text:'text-slate-700',border:'border-slate-200',tag:'bg-slate-100 text-slate-800'},
    };

    function getGroupColor(group) {
        return GROUP_COLORS[group] || {bg:'bg-gray-50',text:'text-gray-700',border:'border-gray-200',tag:'bg-gray-100 text-gray-800'};
    }

    // ---- Tab 切换 ----
    window.switchTab = function(tab) {
        document.querySelectorAll('.tab-content').forEach(el => el.classList.add('hidden'));
        document.querySelectorAll('.tab-btn').forEach(el => {
            el.classList.remove('border-sky-500', 'text-sky-600');
            el.classList.add('border-transparent', 'text-gray-500');
        });
        const panel = document.getElementById('tab-' + tab);
        if (panel) panel.classList.remove('hidden');
        const btn = document.querySelector('.tab-btn[data-tab="' + tab + '"]');
        if (btn) {
            btn.classList.add('border-sky-500', 'text-sky-600');
            btn.classList.remove('border-transparent', 'text-gray-500');
        }
        if (tab === 'logs') loadLogs();
        if (tab === 'stats') loadStats();
        if (tab === 'docs') renderDocs();
        if (tab === 'device') loadDeviceScript();
    };

    // ---- API Key 列表 ----
    async function loadKeys() {
        try {
            const resp = await fetch('/admin/api/api-keys');
            const json = await resp.json();
            if (json.code !== 0) return;
            keysData = json.data || [];
            renderKeys();
            updateTestKeySelect();
            updateLogKeyFilter();
        } catch(e) { console.error('loadKeys error:', e); }
    }

    function renderKeys() {
        const tbody = document.getElementById('keysTableBody');
        const empty = document.getElementById('keysEmpty');
        if (!keysData.length) {
            tbody.innerHTML = '';
            empty.classList.remove('hidden');
            return;
        }
        empty.classList.add('hidden');
        tbody.innerHTML = keysData.map(k => {
            const scopeBadges = (k.scopes || []).map(s => {
                const scopeObj = SCOPES.find(sc => sc.value === s);
                const group = scopeObj ? scopeObj.group : '';
                const color = getGroupColor(group);
                return '<span class="inline-block px-1.5 py-0.5 text-xs rounded ' + color.tag + ' mr-1 mb-1">' + escHtml(s) + '</span>';
            }).join('');
            const categoryBadges = (k.asset_categories || []).map(category =>
                '<span class="inline-block px-1.5 py-0.5 text-xs rounded bg-emerald-50 text-emerald-700 mr-1 mb-1">' +
                escHtml(category === '*' ? '全部' : assetCategoryLabel(category)) + '</span>'
            ).join('');
            const statusBadge = k.enabled
                ? '<span class="inline-block px-2 py-0.5 text-xs rounded-full bg-emerald-50 text-emerald-700">启用</span>'
                : '<span class="inline-block px-2 py-0.5 text-xs rounded-full bg-gray-100 text-gray-500">禁用</span>';
            const expires = k.expires_at ? formatDate(k.expires_at) : '<span class="text-gray-400">永不过期</span>';
            const lastUsed = k.last_used_at ? formatDateTime(k.last_used_at) : '-';
            return '<tr class="border-b border-gray-50 hover:bg-gray-50">' +
                '<td class="py-3 pr-4 font-medium text-gray-900">' + escHtml(k.name) + '</td>' +
                '<td class="py-3 pr-4"><code class="text-xs bg-gray-100 px-1.5 py-0.5 rounded">' + escHtml(k.key_prefix) + '...</code></td>' +
                '<td class="py-3 pr-4 max-w-xs"><div class="flex flex-wrap">' + scopeBadges + '</div></td>' +
                '<td class="py-3 pr-4 max-w-xs"><div class="flex flex-wrap">' + (categoryBadges || '<span class="text-xs text-red-500">未配置</span>') + '</div></td>' +
                '<td class="py-3 pr-4 text-gray-600">' + k.rate_limit + '/min</td>' +
                '<td class="py-3 pr-4">' + statusBadge + '</td>' +
                '<td class="py-3 pr-4 text-gray-500 text-xs">' + expires + '</td>' +
                '<td class="py-3 pr-4 text-gray-500 text-xs">' + lastUsed + '</td>' +
                '<td class="py-3 whitespace-nowrap">' +
                    '<button onclick="editKey(\'' + k.id + '\')" class="text-sky-600 hover:text-sky-800 text-xs mr-3 hover:underline">编辑</button>' +
                    '<button onclick="regenKey(\'' + k.id + '\')" class="text-amber-600 hover:text-amber-800 text-xs mr-3 hover:underline">重新生成</button>' +
                    '<button onclick="revokeKey(\'' + k.id + '\')" class="text-red-600 hover:text-red-800 text-xs hover:underline">' + (k.enabled ? '撤销' : '启用') + '</button>' +
                '</td></tr>';
        }).join('');
    }

    // ---- 创建/编辑 Key ----
    window.showCreateModal = function() {
        editingKeyId = null;
        document.getElementById('keyModalTitle').textContent = '创建 API 密钥';
        document.getElementById('keyModalSubtitle').textContent = '为外部系统分配独立的访问密钥';
        document.getElementById('keySubmitBtn').innerHTML = '<span class="flex items-center gap-1.5"><svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4"></path></svg>创建</span>';
        document.getElementById('keyName').value = '';
        document.getElementById('keyDesc').value = '';
        document.getElementById('keyRateLimit').value = '60';
        document.getElementById('keyExpires').value = '';
        document.getElementById('keyResultBox').classList.add('hidden');
        document.getElementById('keyFormArea').classList.remove('hidden');
        document.getElementById('keyFormFooter').classList.remove('hidden');
        renderScopeSelector([]);
        renderAssetCategorySelector([]);
        document.getElementById('keyModal').classList.remove('hidden');
    };

    window.editKey = function(id) {
        const key = keysData.find(k => k.id === id);
        if (!key) return;
        editingKeyId = id;
        document.getElementById('keyModalTitle').textContent = '编辑 API 密钥';
        document.getElementById('keyModalSubtitle').textContent = key.key_prefix + '... · 创建于 ' + formatDate(key.created_at);
        document.getElementById('keySubmitBtn').innerHTML = '<span class="flex items-center gap-1.5"><svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 13l4 4L19 7"></path></svg>保存</span>';
        document.getElementById('keyName').value = key.name || '';
        document.getElementById('keyDesc').value = key.description || '';
        // match rate limit to select options
        const rlSel = document.getElementById('keyRateLimit');
        const opts = Array.from(rlSel.options).map(o => parseInt(o.value));
        if (opts.includes(key.rate_limit)) {
            rlSel.value = key.rate_limit;
        } else {
            rlSel.value = '60';
        }
        document.getElementById('keyExpires').value = key.expires_at ? key.expires_at.substring(0,10) : '';
        document.getElementById('keyResultBox').classList.add('hidden');
        document.getElementById('keyFormArea').classList.remove('hidden');
        document.getElementById('keyFormFooter').classList.remove('hidden');
        renderScopeSelector(key.scopes || []);
        renderAssetCategorySelector(key.asset_categories || []);
        document.getElementById('keyModal').classList.remove('hidden');
    };

    window.closeKeyModal = function() {
        document.getElementById('keyModal').classList.add('hidden');
    };

    function renderScopeSelector(selected) {
        const container = document.getElementById('scopeSelector');
        const groups = {};
        SCOPES.forEach(s => {
            if (!groups[s.group]) groups[s.group] = [];
            groups[s.group].push(s);
        });
        let html = '';
        for (const [group, items] of Object.entries(groups)) {
            const color = getGroupColor(group);
            const selectedInGroup = items.filter(s => selected.includes(s.value)).length;
            const allSelected = selectedInGroup === items.length;
            const groupCheckState = allSelected ? 'checked' : (selectedInGroup > 0 ? 'indeterminate' : '');

            html += '<div class="rounded-xl border ' + color.border + ' ' + color.bg + '/30 overflow-hidden">' +
                '<div class="flex items-center gap-2 px-3 py-2 ' + color.bg + ' border-b ' + color.border + '">' +
                '<input type="checkbox" class="group-cb form-checkbox h-3.5 w-3.5 text-sky-600 rounded" data-group="' + escHtml(group) + '" ' +
                    (allSelected ? 'checked' : '') + ' onchange="toggleGroup(\'' + escHtml(group) + '\')">' +
                '<span class="text-xs font-bold ' + color.text + ' uppercase tracking-wider">' + escHtml(group) + '</span>' +
                '<span class="ml-auto text-xs ' + color.text + '/60">' + selectedInGroup + '/' + items.length + '</span></div>' +
                '<div class="p-2 space-y-0.5">';

            items.forEach(s => {
                const checked = selected.includes(s.value) ? 'checked' : '';
                const isWrite = s.value.includes(':write') || s.value === '*';
                const scopeTag = isWrite ? '<span class="text-xs px-1 py-0.5 rounded bg-amber-100 text-amber-700">写</span>' :
                    (s.value.includes(':read') ? '<span class="text-xs px-1 py-0.5 rounded bg-emerald-100 text-emerald-700">读</span>' : '');
                html += '<label class="flex items-center gap-2 px-2 py-1.5 rounded-lg hover:bg-white/60 cursor-pointer group/item transition">' +
                    '<input type="checkbox" class="scope-cb form-checkbox h-3.5 w-3.5 text-sky-600 rounded flex-shrink-0" value="' + escHtml(s.value) + '" data-group="' + escHtml(group) + '" ' + checked + ' onchange="updateScopeCount()">' +
                    '<span class="flex items-center gap-1.5 flex-1 min-w-0">' +
                        '<span class="text-xs font-medium text-gray-700">' + escHtml(s.label) + '</span>' +
                        scopeTag +
                    '</span>' +
                    '<span class="text-xs text-gray-400 truncate max-w-[180px] hidden sm:inline">' + escHtml(s.desc || '') + '</span>' +
                '</label>';
            });

            html += '</div></div>';
        }
        container.innerHTML = html;
        updateScopeCount();
    }

    window.updateScopeCount = function() {
        const total = SCOPES.length;
        const checked = document.querySelectorAll('.scope-cb:checked').length;
        const el = document.getElementById('scopeCount');
        if (el) {
            el.textContent = checked + ' / ' + total;
            el.className = checked > 0
                ? 'text-xs px-2 py-0.5 rounded-full bg-sky-100 text-sky-700 font-medium'
                : 'text-xs px-2 py-0.5 rounded-full bg-gray-100 text-gray-500';
        }
    };

    window.selectReadScopes = function() {
        document.querySelectorAll('.scope-cb').forEach(cb => {
            const val = cb.value;
            cb.checked = val.includes(':read');
        });
        updateScopeCount();
    };

    window.selectAllScopes = function() {
        document.querySelectorAll('.scope-cb').forEach(cb => cb.checked = true);
        updateScopeCount();
    };

    window.deselectAllScopes = function() {
        document.querySelectorAll('.scope-cb').forEach(cb => cb.checked = false);
        updateScopeCount();
    };

    function assetCategoryLabel(value) {
        const category = ASSET_CATEGORIES.find(item => item.value === value);
        return category ? category.label : value;
    }

    function renderAssetCategorySelector(selected) {
        const container = document.getElementById('assetCategorySelector');
        const allowAll = selected.includes('*');
        container.innerHTML = ASSET_CATEGORIES.map(category => {
            const checked = allowAll || selected.includes(category.value) ? 'checked' : '';
            return '<label class="flex items-center gap-2 px-3 py-2 rounded-lg border border-gray-200 hover:border-emerald-300 hover:bg-emerald-50/40 cursor-pointer">' +
                '<input type="checkbox" class="asset-category-cb form-checkbox h-4 w-4 text-emerald-600 rounded" value="' + escHtml(category.value) + '" ' + checked + ' onchange="updateAssetCategoryCount()">' +
                '<span class="text-xs font-medium text-gray-700">' + escHtml(category.label) + '</span>' +
            '</label>';
        }).join('');
        updateAssetCategoryCount();
    }

    window.updateAssetCategoryCount = function() {
        const total = document.querySelectorAll('.asset-category-cb').length;
        const selected = document.querySelectorAll('.asset-category-cb:checked').length;
        const count = document.getElementById('assetCategoryCount');
        count.textContent = selected + ' / ' + total;
        count.className = selected > 0
            ? 'text-xs px-2 py-0.5 rounded-full bg-emerald-100 text-emerald-700 font-medium'
            : 'text-xs px-2 py-0.5 rounded-full bg-gray-100 text-gray-500';
    };

    window.selectAllAssetCategories = function() {
        document.querySelectorAll('.asset-category-cb').forEach(cb => { cb.checked = true; });
        updateAssetCategoryCount();
    };

    window.deselectAllAssetCategories = function() {
        document.querySelectorAll('.asset-category-cb').forEach(cb => { cb.checked = false; });
        updateAssetCategoryCount();
    };

    window.toggleGroup = function(group) {
        const cbs = document.querySelectorAll('.scope-cb[data-group="' + group + '"]');
        const allChecked = Array.from(cbs).every(cb => cb.checked);
        cbs.forEach(cb => cb.checked = !allChecked);
        updateScopeCount();
    };

    window.submitKey = async function() {
        const name = document.getElementById('keyName').value.trim();
        const desc = document.getElementById('keyDesc').value.trim();
        const rateLimit = parseInt(document.getElementById('keyRateLimit').value) || 60;
        const expiresAt = document.getElementById('keyExpires').value || null;
        const scopes = Array.from(document.querySelectorAll('.scope-cb:checked')).map(cb => cb.value);
        const selectedCategories = Array.from(document.querySelectorAll('.asset-category-cb:checked')).map(cb => cb.value);
        const assetCategories = selectedCategories.length === ASSET_CATEGORIES.length && ASSET_CATEGORIES.length > 0
            ? ['*']
            : selectedCategories;

        if (!name) return alert('请输入密钥名称');
        if (!scopes.length) return alert('请至少选择一个权限范围');
        const assetScopes = ['*', 'assets:read', 'assets:write', 'assets:assignee-history:read', 'assets:specifications:write', 'device:lookup'];
        if (scopes.some(scope => assetScopes.includes(scope)) && !assetCategories.length) {
            return alert('资产相关权限至少选择一个可访问的资产类别');
        }

        const body = { name, description: desc, scopes, asset_categories: assetCategories, rate_limit: rateLimit, expires_at: expiresAt };

        try {
            let resp;
            if (editingKeyId) {
                body.enabled = true;
                resp = await fetch('/admin/api/api-keys/' + editingKeyId, {
                    method: 'PUT', headers: {'Content-Type':'application/json'}, body: JSON.stringify(body)
                });
            } else {
                resp = await fetch('/admin/api/api-keys', {
                    method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify(body)
                });
            }
            const json = await resp.json();
            if (json.code !== 0) return alert(json.message || '操作失败');

            if (!editingKeyId && json.data && json.data.plain_key) {
                document.getElementById('keyFormArea').classList.add('hidden');
                document.getElementById('keyFormFooter').classList.add('hidden');
                document.getElementById('keyResultBox').classList.remove('hidden');
                document.getElementById('keyResultPlain').textContent = json.data.plain_key;
            } else {
                closeKeyModal();
            }
            loadKeys();
        } catch(e) { alert('请求失败: ' + e.message); }
    };

    window.copyKey = function() {
        const key = document.getElementById('keyResultPlain').textContent;
        navigator.clipboard.writeText(key).then(() => {
            const btn = document.getElementById('copyKeyBtn');
            btn.textContent = '已复制!';
            btn.classList.remove('bg-sky-500', 'hover:bg-sky-600');
            btn.classList.add('bg-emerald-500', 'hover:bg-emerald-600');
            setTimeout(() => {
                btn.textContent = '复制';
                btn.classList.remove('bg-emerald-500', 'hover:bg-emerald-600');
                btn.classList.add('bg-sky-500', 'hover:bg-sky-600');
            }, 2000);
        });
    };

    window.revokeKey = async function(id) {
        const key = keysData.find(k => k.id === id);
        if (!key) return;
        const action = key.enabled ? '撤销' : '启用';
        if (!confirm('确定' + action + '密钥 "' + key.name + '"？')) return;
        try {
            const resp = await fetch('/admin/api/api-keys/' + id, {
                method: 'PUT', headers: {'Content-Type':'application/json'},
                body: JSON.stringify({ name: key.name, description: key.description, scopes: key.scopes, asset_categories: key.asset_categories || [], rate_limit: key.rate_limit, enabled: !key.enabled })
            });
            const json = await resp.json();
            if (json.code !== 0) return alert(json.message);
            loadKeys();
        } catch(e) { alert('操作失败'); }
    };

    window.regenKey = async function(id) {
        if (!confirm('重新生成后旧 Key 将立即失效，确定继续？')) return;
        try {
            const resp = await fetch('/admin/api/api-keys/' + id + '/regenerate', { method: 'POST' });
            const json = await resp.json();
            if (json.code !== 0) return alert(json.message);
            editingKeyId = null;
            document.getElementById('keyModalTitle').textContent = '密钥已重新生成';
            document.getElementById('keyModalSubtitle').textContent = '旧密钥已立即失效，请复制新密钥';
            document.getElementById('keyFormArea').classList.add('hidden');
            document.getElementById('keyFormFooter').classList.add('hidden');
            document.getElementById('keyResultBox').classList.remove('hidden');
            document.getElementById('keyResultPlain').textContent = json.data.plain_key;
            document.getElementById('keyModal').classList.remove('hidden');
            loadKeys();
        } catch(e) { alert('操作失败'); }
    };

    // ---- 接口文档 ----
    window.filterDocs = function(filter) {
        currentDocsFilter = filter;
        document.querySelectorAll('.docs-filter-btn').forEach(btn => {
            if (btn.dataset.filter === filter) {
                btn.className = 'docs-filter-btn text-xs px-3 py-1 rounded-full bg-sky-100 text-sky-700';
            } else {
                btn.className = 'docs-filter-btn text-xs px-3 py-1 rounded-full bg-gray-100 text-gray-600';
            }
        });
        renderDocs();
    };

    function renderDocs() {
        const container = document.getElementById('docsContainer');
        container.innerHTML = '';

        // 按 group 分组
        const groups = {};
        ALL_ENDPOINTS.forEach(ep => {
            if (currentDocsFilter !== 'all' && ep.method !== currentDocsFilter) return;
            const g = ep.group || '其他';
            if (!groups[g]) groups[g] = [];
            groups[g].push(ep);
        });

        for (const [group, endpoints] of Object.entries(groups)) {
            const color = getGroupColor(group);
            let html = '<div class="space-y-2">' +
                '<h3 class="text-sm font-semibold ' + color.text + ' mb-2 flex items-center gap-2">' +
                '<span class="inline-block w-1 h-4 rounded-full ' + color.bg + '"></span>' + escHtml(group) +
                '<span class="text-xs font-normal text-gray-400">(' + endpoints.length + ')</span></h3>';

            endpoints.forEach(ep => {
                const isGet = ep.method === 'GET';
                const methodColor = isGet ? 'bg-emerald-100 text-emerald-700' : 'bg-blue-100 text-blue-700';
                const scopeColor = getGroupColor(ep.group || '');

                html += '<div class="flex items-start gap-3 p-3 rounded-xl border border-gray-100 bg-white hover:bg-gray-50 hover:border-gray-200 transition group">' +
                    '<span class="px-2 py-0.5 text-xs font-bold rounded ' + methodColor + ' flex-shrink-0 mt-0.5">' + ep.method + '</span>' +
                    '<div class="flex-1 min-w-0">' +
                        '<div class="flex items-center gap-2 flex-wrap">' +
                            '<code class="text-sm text-gray-800 font-mono">' + escHtml(ep.path) + '</code>' +
                            '<span class="text-xs px-1.5 py-0.5 rounded ' + scopeColor.tag + '">' + escHtml(ep.scope) + '</span>' +
                        '</div>' +
                        '<div class="text-xs text-gray-500 mt-1">' + escHtml(ep.desc) + '</div>' +
                        (ep.params && ep.params !== '-' ? '<div class="text-xs text-gray-400 mt-0.5 font-mono">参数: ' + escHtml(ep.params) + '</div>' : '') +
                    '</div>' +
                    '<button onclick="fillTest(\'' + ep.method + '\',\'' + escHtml(ep.path) + '\')" class="text-xs text-gray-400 hover:text-sky-600 opacity-0 group-hover:opacity-100 transition flex-shrink-0">测试</button>' +
                '</div>';
            });

            html += '</div>';
            container.innerHTML += html;
        }

        if (!container.innerHTML) {
            container.innerHTML = '<p class="text-gray-400 text-sm text-center py-8">没有匹配的端点</p>';
        }
    }

    window.fillTest = function(method, path) {
        document.getElementById('testMethod').value = method;
        document.getElementById('testPath').value = path.replace('/open/v1', '');
        document.getElementById('testKeyId').scrollIntoView({behavior: 'smooth', block: 'center'});
    };

    // ---- 在线测试 ----
    function updateTestKeySelect() {
        const sel = document.getElementById('testKeyId');
        sel.innerHTML = keysData.filter(k => k.enabled).map(k =>
            '<option value="' + k.id + '">' + escHtml(k.name) + ' (' + escHtml(k.key_prefix) + ')</option>'
        ).join('');
    }

    window.runTest = async function() {
        const keyId = document.getElementById('testKeyId').value;
        const method = document.getElementById('testMethod').value;
        const path = document.getElementById('testPath').value;
        if (!keyId) return alert('请先创建并选择一个 API Key');

        const resultDiv = document.getElementById('testResult');
        resultDiv.classList.remove('hidden');
        resultDiv.querySelector('div').textContent = '请求中...';
        resultDiv.querySelector('div').className = 'bg-gray-900 rounded-xl p-4 text-xs font-mono whitespace-pre-wrap overflow-x-auto max-h-64 overflow-y-auto text-amber-400';

        try {
            const resp = await fetch('/admin/api/test-call', {
                method: 'POST', headers: {'Content-Type':'application/json'},
                body: JSON.stringify({ key_id: keyId, method, path, params: {} })
            });
            const json = await resp.json();
            resultDiv.querySelector('div').textContent = JSON.stringify(json, null, 2);
            resultDiv.querySelector('div').className = 'bg-gray-900 rounded-xl p-4 text-xs font-mono whitespace-pre-wrap overflow-x-auto max-h-64 overflow-y-auto text-emerald-400';
        } catch(e) {
            resultDiv.querySelector('div').textContent = '请求失败: ' + e.message;
            resultDiv.querySelector('div').className = 'bg-gray-900 rounded-xl p-4 text-xs font-mono whitespace-pre-wrap overflow-x-auto max-h-64 overflow-y-auto text-red-400';
        }
    };

    // ---- 调用日志 ----
    function updateLogKeyFilter() {
        const sel = document.getElementById('logKeyFilter');
        sel.innerHTML = '<option value="">全部 Key</option>' +
            keysData.map(k => '<option value="' + k.id + '">' + escHtml(k.name) + '</option>').join('');
    }

    window.loadLogs = async function() {
        const keyId = document.getElementById('logKeyFilter').value;
        const method = document.getElementById('logMethodFilter').value;
        const startDate = document.getElementById('logStartDate').value;
        const endDate = document.getElementById('logEndDate').value;

        const params = new URLSearchParams({ page: logsPage, page_size: 20 });
        if (keyId) params.set('api_key_id', keyId);
        if (method) params.set('method', method);
        if (startDate) params.set('start_date', startDate);
        if (endDate) params.set('end_date', endDate);

        try {
            const resp = await fetch('/admin/api/access-logs?' + params);
            const json = await resp.json();
            const logs = json.data || [];
            const total = json.total || 0;
            const tbody = document.getElementById('logsTableBody');
            tbody.innerHTML = logs.map(l => {
                const statusColor = l.status_code >= 200 && l.status_code < 400 ? 'text-emerald-600 bg-emerald-50' : 'text-red-600 bg-red-50';
                return '<tr class="border-b border-gray-50 hover:bg-gray-50">' +
                    '<td class="py-2 pr-4 text-xs text-gray-500">' + formatDateTime(l.created_at) + '</td>' +
                    '<td class="py-2 pr-4 text-xs">' + escHtml(l.api_key_name || l.api_key_prefix) + '</td>' +
                    '<td class="py-2 pr-4"><span class="text-xs px-1.5 py-0.5 rounded ' + (l.method==='GET'?'bg-emerald-50 text-emerald-700':'bg-blue-50 text-blue-700') + '">' + l.method + '</span></td>' +
                    '<td class="py-2 pr-4 text-xs font-mono">' + escHtml(l.path) + '</td>' +
                    '<td class="py-2 pr-4"><span class="text-xs font-semibold px-1.5 py-0.5 rounded ' + statusColor + '">' + l.status_code + '</span></td>' +
                    '<td class="py-2 pr-4 text-xs text-gray-500">' + l.latency_ms + 'ms</td>' +
                    '<td class="py-2 text-xs text-gray-400">' + escHtml(l.client_ip) + '</td>' +
                    '</tr>';
            }).join('');

            const pagDiv = document.getElementById('logsPagination');
            const totalPages = Math.ceil(total / 20);
            pagDiv.innerHTML = '<span>共 ' + total + ' 条</span>' +
                '<div class="flex gap-2">' +
                '<button onclick="logsPage=Math.max(1,logsPage-1);loadLogs()" class="btn btn-sm btn-secondary" ' + (logsPage<=1?'disabled':'') + '>上一页</button>' +
                '<span class="py-1">' + logsPage + '/' + Math.max(1,totalPages) + '</span>' +
                '<button onclick="logsPage=Math.min(' + totalPages + ',logsPage+1);loadLogs()" class="btn btn-sm btn-secondary" ' + (logsPage>=totalPages?'disabled':'') + '>下一页</button>' +
                '</div>';
        } catch(e) { console.error('loadLogs error:', e); }
    };

    // ---- 使用统计 ----
    async function loadStats() {
        try {
            const resp = await fetch('/admin/api/access-stats');
            const json = await resp.json();
            if (json.code !== 0) return;
            const d = json.data || {};

            const ov = d.overview || {};
            document.getElementById('statTotal').textContent = ov.total_calls || 0;
            document.getElementById('stat24h').textContent = ov.calls_24h || 0;
            document.getElementById('statSuccess').textContent = ov.success_count || 0;
            document.getElementById('statAvgLatency').textContent = (ov.avg_latency_ms || 0) + 'ms';

            const byKeys = d.by_keys || [];
            document.getElementById('statsByKeysBody').innerHTML = byKeys.map(k =>
                '<tr class="border-b border-gray-50"><td class="py-2 pr-4 text-sm">' + escHtml(k.api_key_name) + '</td>' +
                '<td class="py-2 pr-4 text-sm">' + k.total_calls + '</td>' +
                '<td class="py-2 pr-4 text-sm text-emerald-600">' + k.success_count + '</td>' +
                '<td class="py-2 pr-4 text-sm text-red-600">' + k.error_count + '</td>' +
                '<td class="py-2 text-sm">' + k.avg_latency_ms + 'ms</td></tr>'
            ).join('') || '<tr><td colspan="5" class="py-4 text-center text-gray-400">暂无数据</td></tr>';

            const byEndpoints = d.by_endpoints || [];
            document.getElementById('statsByEndpointsBody').innerHTML = byEndpoints.map(e =>
                '<tr class="border-b border-gray-50"><td class="py-2 pr-4 text-sm font-mono">' + escHtml(e.method + ' ' + e.path) + '</td>' +
                '<td class="py-2 pr-4 text-sm">' + e.total_calls + '</td>' +
                '<td class="py-2 pr-4 text-sm text-emerald-600">' + e.success_count + '</td>' +
                '<td class="py-2 text-sm">' + e.avg_latency_ms + 'ms</td></tr>'
            ).join('') || '<tr><td colspan="4" class="py-4 text-center text-gray-400">暂无数据</td></tr>';

            const daily = d.daily_trend || [];
            document.getElementById('dailyTrend').innerHTML = daily.map(d => {
                const maxVal = Math.max(...daily.map(x => x.total), 1);
                const pct = Math.round((d.total / maxVal) * 100);
                return '<div class="flex items-center gap-3 text-xs">' +
                    '<span class="w-20 text-gray-500 flex-shrink-0">' + d.date + '</span>' +
                    '<div class="flex-1 bg-gray-100 rounded-full h-4 overflow-hidden"><div class="bg-sky-500 h-full rounded-full transition-all" style="width:' + pct + '%"></div></div>' +
                    '<span class="w-12 text-right text-gray-700">' + d.total + '</span></div>';
            }).join('') || '<p class="text-gray-400 text-sm">暂无数据</p>';
        } catch(e) { console.error('loadStats error:', e); }
    }

    // ---- 工具函数 ----
    function escHtml(s) {
        if (!s) return '';
        return String(s).replace(/&/g,'&amp;').replace(/</g,'&lt;').replace(/>/g,'&gt;').replace(/"/g,'&quot;');
    }

    function formatDate(d) {
        if (!d) return '';
        return d.substring(0, 10);
    }

    function formatDateTime(d) {
        if (!d) return '';
        return d.substring(0, 19).replace('T', ' ');
    }

    // ---- 第三方 API 管理 ----
    let extAPIData = [];
    let editingExtAPIId = null;

    async function loadDeviceScript() {
        try {
            const resp = await fetch('/admin/api/external-apis');
            const json = await resp.json();
            if (json.code !== 0) return;
            extAPIData = json.data || [];
            renderExtAPITable();
        } catch(e) { console.error('loadExtAPIs error:', e); }
    }

    function renderExtAPITable() {
        const tbody = document.getElementById('extAPITableBody');
        const empty = document.getElementById('extAPIEmpty');
        if (!extAPIData.length) {
            tbody.innerHTML = '';
            empty.classList.remove('hidden');
            return;
        }
        empty.classList.add('hidden');
        tbody.innerHTML = extAPIData.map(a => {
            const statusBadge = a.enabled
                ? '<span class="inline-block px-2 py-0.5 text-xs rounded-full bg-emerald-50 text-emerald-700">启用</span>'
                : '<span class="inline-block px-2 py-0.5 text-xs rounded-full bg-gray-100 text-gray-500">禁用</span>';
            const hasScript = a.script_content ? '<span class="text-xs text-violet-600">有</span>' : '<span class="text-xs text-gray-300">-</span>';
            return '<tr class="border-b border-gray-50 hover:bg-gray-50">' +
                '<td class="py-3 pr-4 font-medium text-gray-900">' + escHtml(a.name) + '</td>' +
                '<td class="py-3 pr-4"><code class="text-xs bg-gray-100 px-1.5 py-0.5 rounded">' + escHtml(a.api_template) + '</code></td>' +
                '<td class="py-3 pr-4">' + hasScript + '</td>' +
                '<td class="py-3 pr-4 text-gray-600">' + a.timeout_sec + 's</td>' +
                '<td class="py-3 pr-4">' + statusBadge + '</td>' +
                '<td class="py-3 whitespace-nowrap">' +
                    '<button onclick="editExtAPI(\'' + a.id + '\')" class="text-sky-600 hover:text-sky-800 text-xs mr-3 hover:underline">编辑</button>' +
                    '<button onclick="deleteExtAPI(\'' + a.id + '\')" class="text-red-600 hover:text-red-800 text-xs hover:underline">删除</button>' +
                '</td></tr>';
        }).join('');
    }

    window.showExtAPIModal = function() {
        editingExtAPIId = null;
        document.getElementById('extAPIModalTitle').textContent = '添加第三方 API';
        document.getElementById('extAPIName').value = '';
        document.getElementById('extAPIDesc').value = '';
        document.getElementById('extAPIURL').value = '';
        document.getElementById('extAPITimeout').value = '10';
        document.getElementById('extAPIMethod').value = 'GET';
        document.getElementById('extAPIEnabled').value = 'true';
        document.getElementById('extAPIScriptType').value = 'python';
        document.getElementById('extAPIScriptContent').value = '';
        document.getElementById('extAPIHeaders').value = '';
        document.getElementById('extAPIModal').classList.remove('hidden');
    };

    window.editExtAPI = function(id) {
        const a = extAPIData.find(x => x.id == id);
        if (!a) return;
        editingExtAPIId = id;
        document.getElementById('extAPIModalTitle').textContent = '编辑第三方 API';
        document.getElementById('extAPIName').value = a.name || '';
        document.getElementById('extAPIDesc').value = a.description || '';
        document.getElementById('extAPIURL').value = a.api_template || '';
        document.getElementById('extAPITimeout').value = a.timeout_sec || 10;
        document.getElementById('extAPIMethod').value = a.method || 'GET';
        document.getElementById('extAPIEnabled').value = String(a.enabled !== false);
        document.getElementById('extAPIHeaders').value = a.headers || '';
        document.getElementById('extAPIScriptType').value = a.script_type || 'python';
        document.getElementById('extAPIScriptContent').value = a.script_content || '';
        document.getElementById('extAPIModal').classList.remove('hidden');
    };

    window.closeExtAPIModal = function() {
        document.getElementById('extAPIModal').classList.add('hidden');
    };

    window.submitExtAPI = async function() {
        const data = {
            name: document.getElementById('extAPIName').value.trim(),
            description: document.getElementById('extAPIDesc').value.trim(),
            api_template: document.getElementById('extAPIURL').value.trim(),
            timeout_sec: parseInt(document.getElementById('extAPITimeout').value) || 10,
            method: document.getElementById('extAPIMethod').value,
            headers: document.getElementById('extAPIHeaders').value.trim(),
            enabled: document.getElementById('extAPIEnabled').value === 'true',
            script_type: document.getElementById('extAPIScriptType').value,
            script_content: document.getElementById('extAPIScriptContent').value,
        };
        if (!data.name) return alert('请输入名称');
        if (!data.api_template) return alert('请输入 API 地址模板');
        try {
            let resp;
            if (editingExtAPIId) {
                resp = await fetch('/admin/api/external-apis/' + editingExtAPIId, {
                    method: 'PUT', headers: {'Content-Type':'application/json'}, body: JSON.stringify(data)
                });
            } else {
                resp = await fetch('/admin/api/external-apis', {
                    method: 'POST', headers: {'Content-Type':'application/json'}, body: JSON.stringify(data)
                });
            }
            const json = await resp.json();
            if (json.code !== 0) return alert(json.message || '操作失败');
            closeExtAPIModal();
            loadDeviceScript();
        } catch(e) { alert('操作失败: ' + e.message); }
    };

    window.deleteExtAPI = async function(id) {
        const a = extAPIData.find(x => x.id == id);
        if (!a) return;
        if (!confirm('确定删除 "' + a.name + '"？')) return;
        try {
            const resp = await fetch('/admin/api/external-apis/' + id, { method: 'DELETE' });
            const json = await resp.json();
            if (json.code !== 0) return alert(json.message);
            loadDeviceScript();
        } catch(e) { alert('删除失败'); }
    };

    window.testExtAPI = async function() {
        const id = editingExtAPIId;
        if (!id) return alert('请先保存后再测试，或编辑已有接口进行测试');
        const testParam = prompt('请输入测试参数值（用于替换 URL 中的占位符）：');
        if (testParam === null) return;
        try {
            const resp = await fetch('/admin/api/external-apis/test', {
                method: 'POST', headers: {'Content-Type':'application/json'},
                body: JSON.stringify({
                    id: parseInt(id),
                    test_param: testParam,
                    script_content: document.getElementById('extAPIScriptContent').value,
                    script_type: document.getElementById('extAPIScriptType').value,
                })
            });
            const json = await resp.json();
            alert('测试结果:\n' + JSON.stringify(json.data || json, null, 2));
        } catch(e) { alert('测试失败: ' + e.message); }
    };

    // ---- 初始化 ----
    document.addEventListener('DOMContentLoaded', function() {
        loadKeys();
        loadStats();
        renderDocs();
    });
})();
