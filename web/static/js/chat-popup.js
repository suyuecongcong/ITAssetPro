(() => {
  // 检查是否在聊天页面，如果是则不初始化弹窗
  const page = document.body.dataset.page;
  if (page === 'chat') {
    return;
  }

  // 获取DOM元素
  const container = document.getElementById('chatPopupContainer');
  const toggleBtn = document.getElementById('chatToggleBtn');
  const popup = document.getElementById('chatPopup');
  const header = document.getElementById('chatPopupHeader');
  const closeBtn = document.getElementById('chatPopupCloseBtn');
  const minimizeBtn = document.getElementById('chatPopupMinimizeBtn');
  const clearBtn = document.getElementById('chatPopupClearBtn');
  const thread = document.getElementById('chatPopupThread');
  const questionInput = document.getElementById('chatPopupQuestion');
  const sendBtn = document.getElementById('chatPopupSendBtn');
  const statusEl = document.getElementById('chatPopupStatus');
  const suggestionsContainer = document.getElementById('chatPopupSuggestions');
  const suggestionsWrapper = document.getElementById('chatPopupSuggestionsWrapper');
  const historySidebar = document.getElementById('chatHistorySidebar');
  const historyToggleBtn = document.getElementById('chatHistoryToggleBtn');
  const historyCloseBtn = document.getElementById('chatHistoryCloseBtn');
  const historyList = document.getElementById('chatHistoryList');
  const newSessionBtn = document.getElementById('chatNewSessionBtn');
  const deleteModal = document.getElementById('chatDeleteModal');
  const deleteModalContent = document.getElementById('chatDeleteModalContent');
  const deleteConfirmBtn = document.getElementById('chatDeleteConfirm');
  const deleteCancelBtn = document.getElementById('chatDeleteCancel');
  const actionModal = document.getElementById('chatActionModal');
  const actionModalContent = document.getElementById('chatActionModalContent');
  const actionModalTitle = document.getElementById('chatActionModalTitle');
  const actionModalSummary = document.getElementById('chatActionModalSummary');
  const actionModalExpiry = document.getElementById('chatActionModalExpiry');
  const actionModalError = document.getElementById('chatActionModalError');
  const actionCancelBtn = document.getElementById('chatActionCancel');
  const actionConfirmBtn = document.getElementById('chatActionConfirm');
  const actionBusyIcon = document.getElementById('chatActionBusyIcon');
  const actionConfirmLabel = document.getElementById('chatActionConfirmLabel');
  const flowStepsEl = document.getElementById('chatFlowSteps');
  const flowHintEl = document.getElementById('chatFlowHint');
  const flowDetailEl = document.getElementById('chatFlowDetail');
  const flowToggleEl = document.getElementById('chatFlowToggle');
  const flowArrowEl = document.getElementById('chatFlowArrow');
  const flowBodyEl = document.getElementById('chatFlowBody');
  const flowIndicatorEl = document.getElementById('chatFlowIndicator');
  const charCountEl = document.getElementById('chatCharCount');
  const statusIndicatorEl = document.getElementById('chatStatusIndicator');

  const publicErrorMessages = Object.freeze({
    invalid_argument: '请求信息有误，请检查后重试。',
    clarification_required: '请补充必要信息后再继续。',
    unauthenticated: '登录状态已失效，请刷新页面后重新登录。',
    forbidden: '当前账号无权执行此操作，或相关功能已关闭。',
    not_found: '未找到相关数据，请核对后重试。',
    conflict: '数据已发生变化，请刷新后重试。',
    gone: '本次请求已失效，请重新发起。',
    rate_limited: '请求过于频繁，请稍后再试。',
    dependency_bad_gateway: '服务暂时不可用，请稍后重试。',
    dependency_timeout: '服务响应超时，请稍后重试。',
  });
  const publicSourceLabels = Object.freeze({
    realtime: '实时业务数据',
    tool: '实时业务数据',
    knowledge: '知识库资料',
    knowledge_base: '知识库资料',
  });

  // 状态管理
  const state = {
    isOpen: false,
    loading: false,
    isMinimized: false,
    isDragging: false,
    dragOffset: { x: 0, y: 0 },
    historyOpen: false,
    currentSessionId: null,
    sessionsLoaded: false,
    pendingDeleteSessionId: null,
    deleteFocusTarget: null,
    actionController: null,
    flowTimer: null,
    flowExpanded: false,
  };

  const showFlowDetail = (step) => {
    if (!flowDetailEl) return;
    const details = {
      question: '提交问题：问题已收到。',
      intent: '理解问题：正在判断您需要办理或查询的事项。',
      tool: '查询业务信息：正在核对您有权查看的数据。',
      rag: '查找相关资料：正在查找可供参考的资料。',
      llm: '整理答复：正在为您整理回答。',
    };
    const content = details[step] || '';
    if (content) {
      flowDetailEl.textContent = content;
      flowDetailEl.classList.remove('hidden');
      // 若面板已展开，滚动到详情区域
      if (state.flowExpanded && flowBodyEl) {
        flowBodyEl.scrollTop = flowBodyEl.scrollHeight;
      }
    } else {
      flowDetailEl.classList.add('hidden');
      flowDetailEl.textContent = '';
    }
  };

  const createFallbackSuggestionConfig = () => ({
    default: [
      '闲置资产有多少台？',
      '在用资产有多少台？',
    ],
    asset: [
      '任意一台资产配置是什么？',
      '任意一台资产是谁在用？',
      '任意一台资产保修到什么时候？'
    ],
    specification: [
      '哪台笔记本是32G内存？',
      '有哪些设备是1TB硬盘？',
    ],
    time: [
      '最近一次盘点是什么时间？',
      '盘点完成了多少台？',
      '待归还资产有多少台？'
    ],
    model: [
      '笔记本有多少台？',
      '台式机有多少台？',
      '服务器有多少台？'
    ],
    user: [
      '我名下资产数量是多少？',
      '各部门资产数量汇总'
    ],
    maintenance: [
      '维修单总数是多少？',
      '待处理维修有多少单？',
      '维修完成有多少单？'
    ],
    inventory: [
      '最近一次盘点计划详情',
      '盘点完成情况统计',
      '盘点异常数量是多少？'
    ],
    overview: [
      '资产总览是什么？',
      '各品牌设备数量汇总',
      '各部门资产数量汇总'
    ],
    directory: [
      '供应商有哪些？',
      '部门列表有哪些？',
      'IT工程师有谁？'
    ]
  });

  let suggestionConfig = createFallbackSuggestionConfig();

  const normalizeSuggestionList = (list, fallback, max = 3) => {
    const result = [];
    const seen = new Set();
    const append = (arr) => {
      if (!Array.isArray(arr)) return;
      arr.forEach((item) => {
        if (result.length >= max) return;
        const text = String(item || '').trim();
        if (!text || seen.has(text)) return;
        seen.add(text);
        result.push(text);
      });
    };
    append(list);
    if (result.length < max) {
      append(fallback);
    }
    return result;
  };

  const normalizeSuggestionConfig = (raw) => {
    const fallback = createFallbackSuggestionConfig();
    const source = raw && typeof raw === 'object' ? raw : {};
    return {
      default: normalizeSuggestionList(source.default, fallback.default, 3),
      asset: normalizeSuggestionList(source.asset, fallback.asset, 3),
      specification: normalizeSuggestionList(source.specification, fallback.specification, 3),
      time: normalizeSuggestionList(source.time, fallback.time, 3),
      model: normalizeSuggestionList(source.model, fallback.model, 3),
      user: normalizeSuggestionList(source.user, fallback.user, 3),
      maintenance: normalizeSuggestionList(source.maintenance, fallback.maintenance, 3),
      inventory: normalizeSuggestionList(source.inventory, fallback.inventory, 3),
      overview: normalizeSuggestionList(source.overview, fallback.overview, 3),
      directory: normalizeSuggestionList(source.directory, fallback.directory, 3),
    };
  };

  const loadSuggestionConfig = async () => {
    try {
      const resp = await fetch('/api/chat/suggestions');
      if (!resp.ok) return;
      const json = await resp.json();
      const data = json && Object.prototype.hasOwnProperty.call(json, 'data') ? json.data : json;
      suggestionConfig = normalizeSuggestionConfig(data);
      if (questionInput && !questionInput.value.trim()) {
        showSuggestions(suggestionConfig.default);
      }
    } catch (_) {
      // ignore and keep fallback suggestions
    }
  };

  // 初始化
  const init = () => {
    if (!container) return;
    
    // 显示容器
    container.classList.remove('hidden');
    
    initActionController();

    // 绑定事件
    bindEvents();
    
    // 显示默认推荐
    showSuggestions(suggestionConfig.default);
    loadSuggestionConfig();

    // 初始化流程显示
    resetFlow();
  };

  // 绑定事件
  const bindEvents = () => {
    // 打开/关闭弹窗
    if (toggleBtn) {
      toggleBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        togglePopup();
      });
    }
    if (closeBtn) {
      closeBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        closePopup();
      });
    }
    if (minimizeBtn) {
      minimizeBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        minimizePopup();
      });
    }
    if (clearBtn) {
      clearBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        if (state.currentSessionId) {
          openDeleteModal(state.currentSessionId);
        } else {
          clearConversation();
        }
      });
    }
    
    // 发送消息 - 使用onclick而不是addEventListener
    if (sendBtn) {
      sendBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        sendQuestion();
      });
    }
    
    // 键盘事件
    if (questionInput) {
      questionInput.onkeydown = (e) => {
        if ((e.ctrlKey || e.metaKey) && e.key === 'Enter') {
          e.preventDefault();
          sendQuestion();
        }
      };
      
      questionInput.oninput = handleInputChange;
      questionInput.onfocus = () => {
        if (!questionInput.value.trim()) {
          showSuggestions(suggestionConfig.default);
        }
      };
      questionInput.onblur = () => {
        setTimeout(() => {
          if (document.activeElement === questionInput) return;
          if (popup && popup.contains(document.activeElement)) return;
          hideSuggestions();
        }, 200);
      };
      
      // 字符计数
      questionInput.addEventListener('input', () => {
        const length = questionInput.value.length;
        if (charCountEl) {
          charCountEl.textContent = `${length}/200`;
          charCountEl.style.color = length > 180 ? '#ef4444' : '#9ca3af';
        }
        // 限制输入长度
        if (length > 200) {
          questionInput.value = questionInput.value.substring(0, 200);
        }
      });
    }
    
    // 历史记录侧边栏
    if (historyToggleBtn) {
      historyToggleBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        toggleHistory();
      });
    }
    if (historyCloseBtn) {
      historyCloseBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        closeHistory();
      });
    }
    if (newSessionBtn) {
      newSessionBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        startNewSession();
      });
    }
    if (deleteConfirmBtn) {
      deleteConfirmBtn.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        const id = state.pendingDeleteSessionId;
        if (!id) {
          closeDeleteModal();
          return;
        }
        // 先关闭弹窗，再执行删除，防止点击穿透
        const modalToClose = deleteModal;
        closeDeleteModal();
        // 使用setTimeout确保弹窗完全关闭后再执行删除
        setTimeout(() => {
          deleteSession(id);
        }, 100);
      });
    }
    if (deleteCancelBtn) {
      deleteCancelBtn.addEventListener('click', closeDeleteModal);
    }
    if (deleteModal) {
      const overlay = deleteModal.querySelector('[data-modal-overlay]');
      if (overlay) {
        overlay.addEventListener('click', (e) => {
          e.preventDefault();
          e.stopPropagation();
          closeDeleteModal();
        });
      }
      deleteModal.addEventListener('keydown', (event) => {
        if (event.key === 'Escape') {
          event.preventDefault();
          event.stopPropagation();
          closeDeleteModal();
          return;
        }
        if (event.key !== 'Tab') return;
        const controls = [deleteCancelBtn, deleteConfirmBtn].filter((element) => element && !element.disabled);
        if (!controls.length) {
          event.preventDefault();
          if (deleteModalContent) deleteModalContent.focus();
          return;
        }
        const first = controls[0];
        const last = controls[controls.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first.focus();
        }
      });
    }

    if (historySidebar) {
      historySidebar.addEventListener('keydown', (event) => {
        if (!state.historyOpen || window.innerWidth >= 640) return;
        if (event.key === 'Escape') {
          event.preventDefault();
          event.stopPropagation();
          closeHistory();
          return;
        }
        if (event.key !== 'Tab') return;
        const controls = Array.from(historySidebar.querySelectorAll('button')).filter((element) => !element.disabled);
        if (!controls.length) return;
        const first = controls[0];
        const last = controls[controls.length - 1];
        if (event.shiftKey && document.activeElement === first) {
          event.preventDefault();
          last.focus();
        } else if (!event.shiftKey && document.activeElement === last) {
          event.preventDefault();
          first.focus();
        }
      });
    }

    document.addEventListener('focusin', (event) => {
      const deleteOpen = deleteModal && !deleteModal.classList.contains('hidden');
      if (deleteOpen && !deleteModal.contains(event.target)) {
        const fallback = deleteCancelBtn && !deleteCancelBtn.disabled ? deleteCancelBtn : deleteModalContent;
        if (fallback) fallback.focus();
        return;
      }
      const actionOpen = actionModal && !actionModal.classList.contains('hidden');
      if (!state.historyOpen || window.innerWidth >= 640 || actionOpen || deleteOpen) return;
      if (!historySidebar.contains(event.target) && historyCloseBtn) historyCloseBtn.focus();
    });

    // 流程面板折叠/展开
    if (flowToggleEl) {
      flowToggleEl.addEventListener('click', (e) => {
        e.preventDefault();
        e.stopPropagation();
        toggleFlowPanel();
      });
    }

    // 拖拽功能
    if (header) {
      header.onmousedown = startDrag;
      document.onmousemove = drag;
      document.onmouseup = endDrag;
    }
    
    // 点击外部关闭弹窗 - 使用更简单的方法
    const handleDocumentClick = (e) => {
      if (!state.isOpen || !container) return;
      const path = typeof e.composedPath === 'function' ? e.composedPath() : [];
      if (path.includes(container) || container.contains(e.target)) return;
      if (actionModal && (path.includes(actionModal) || actionModal.contains(e.target))) return;
      closePopup();
    };
    document.addEventListener('click', handleDocumentClick);
    
    // 阻止弹窗内部点击事件冒泡
    if (container) {
      container.addEventListener('click', (e) => {
        e.stopPropagation();
      });
    }
    if (popup) {
      popup.addEventListener('click', (e) => {
        e.stopPropagation();
      });
    }
  };

  // 拖拽功能
  const startDrag = (e) => {
    if (e.target.closest('button')) return;
    
    state.isDragging = true;
    const rect = popup.getBoundingClientRect();
    state.dragOffset.x = e.clientX - rect.left;
    state.dragOffset.y = e.clientY - rect.top;
    
    // 保存原始position和位置
    state.originalPosition = popup.style.position;
    state.originalLeft = popup.style.left;
    state.originalTop = popup.style.top;
    state.originalRight = popup.style.right;
    state.originalBottom = popup.style.bottom;
    
    // 改为fixed定位以便相对于视口定位
    popup.style.position = 'fixed';
    popup.style.left = `${rect.left}px`;
    popup.style.top = `${rect.top}px`;
    popup.style.right = 'auto';
    popup.style.bottom = 'auto';
    
    popup.style.cursor = 'grabbing';
    e.preventDefault();
  };

  const drag = (e) => {
    if (!state.isDragging) return;
    
    // Calculate position relative to viewport since container is fixed positioned
    let newX = e.clientX - state.dragOffset.x;
    let newY = e.clientY - state.dragOffset.y;
    
    // 限制在视口内
    const maxX = window.innerWidth - popup.offsetWidth;
    const maxY = window.innerHeight - popup.offsetHeight;
    
    newX = Math.max(0, Math.min(newX, maxX));
    newY = Math.max(0, Math.min(newY, maxY));
    
    // 更新位置 - use viewport coordinates for fixed positioning
    popup.style.left = `${newX}px`;
    popup.style.top = `${newY}px`;
    popup.style.right = 'auto';
    popup.style.bottom = 'auto';
  };

  const endDrag = () => {
    if (!state.isDragging) return;
    
    state.isDragging = false;
    popup.style.cursor = '';
    
    // 保持fixed定位，这样弹窗可以独立于container
    // 不恢复到absolute定位，因为那会导致位置跳转
  };

  // 切换弹窗状态
  const togglePopup = () => {
    if (state.isOpen) {
      closePopup();
    } else {
      openPopup();
    }
  };

  // 打开弹窗
  const openPopup = () => {
    if (state.isMinimized) {
      state.isMinimized = false;
      popup.classList.remove('hidden');
    } else {
      popup.classList.remove('hidden');
    }
    state.isOpen = true;
    if (toggleBtn) {
      toggleBtn.setAttribute('aria-expanded', 'true');
      toggleBtn.setAttribute('aria-label', '关闭智能问答');
    }
    if (questionInput) questionInput.focus();
  };

  // 关闭弹窗
  const closePopup = () => {
    const shouldRestoreLauncherFocus = popup && popup.contains(document.activeElement);
    popup.classList.add('hidden');
    state.isOpen = false;
    
    // 关闭历史侧边栏
    if (state.historyOpen) {
      closeHistory(false);
    }
    if (toggleBtn) {
      toggleBtn.setAttribute('aria-expanded', 'false');
      toggleBtn.setAttribute('aria-label', '打开智能问答');
      if (shouldRestoreLauncherFocus) toggleBtn.focus();
    }
    
    // 清空对话历史
    setTimeout(() => {
      if (thread) {
        thread.innerHTML = '';
      }
      state.currentSessionId = null;
      state.sessionsLoaded = false;
      showSuggestions(suggestionConfig.default);
    }, 300);
  };

  // 最小化弹窗
  const minimizePopup = () => {
    popup.classList.add('hidden');
    state.isMinimized = true;
    state.isOpen = false;
    if (toggleBtn) {
      toggleBtn.setAttribute('aria-expanded', 'false');
      toggleBtn.setAttribute('aria-label', '打开智能问答');
      toggleBtn.focus();
    }
  };

  // 根据关键词获取推荐提问
  const getSuggestions = (text) => {
    const lowerText = text.toLowerCase();
    let suggestions = suggestionConfig.default;
    
    if (lowerText.includes('设备') || lowerText.includes('资产') || lowerText.includes('电脑')) {
      suggestions = [...suggestionConfig.asset, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('时间') || lowerText.includes('什么时候') || lowerText.includes('何时')) {
      suggestions = [...suggestionConfig.time, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('型号') || lowerText.includes('配置') || lowerText.includes('性能')) {
      suggestions = [...suggestionConfig.model, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('谁') || lowerText.includes('使用人') || lowerText.includes('分配')) {
      suggestions = [...suggestionConfig.user, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('cpu') || lowerText.includes('内存') || lowerText.includes('存储') || lowerText.includes('显卡') || lowerText.includes('屏幕')) {
      suggestions = [...suggestionConfig.specification, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('维修') || lowerText.includes('故障') || lowerText.includes('升级')) {
      suggestions = [...suggestionConfig.maintenance, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('盘点') || lowerText.includes('库存')) {
      suggestions = [...suggestionConfig.inventory, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('总览') || lowerText.includes('汇总') || lowerText.includes('概况') || lowerText.includes('品牌')) {
      suggestions = [...suggestionConfig.overview, ...suggestionConfig.default.slice(0, 1)];
    } else if (lowerText.includes('供应商') || lowerText.includes('部门列表') || lowerText.includes('工程师') || lowerText.includes('用户')) {
      suggestions = [...suggestionConfig.directory, ...suggestionConfig.default.slice(0, 1)];
    }
    
    return suggestions.slice(0, 2);
  };

  // 显示推荐提问
  const showSuggestions = (suggestions) => {
    if (!suggestionsContainer || !suggestionsWrapper) return;
    
    if (suggestions.length === 0) {
      suggestionsContainer.classList.add('hidden');
      return;
    }
    
    const buttons = suggestions.map((suggestion) => {
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'chat-popup-suggest px-3 py-1.5 text-xs bg-gray-100 text-gray-700 rounded-full border border-gray-200 hover:bg-blue-50 hover:text-blue-700 hover:border-blue-300 transition-colors';
      button.dataset.question = suggestion;
      button.textContent = suggestion;
      return button;
    });
    suggestionsWrapper.replaceChildren(...buttons);
    
    suggestionsContainer.classList.remove('hidden');
    
    // 绑定点击事件
    suggestionsWrapper.querySelectorAll('.chat-popup-suggest').forEach(btn => {
      btn.onclick = function(e) {
        e.preventDefault();
        e.stopPropagation();
        const question = this.dataset.question || '';
        if (questionInput) {
          questionInput.value = question;
          questionInput.focus();
        }
        const suggestions = getSuggestions(question);
        showSuggestions(suggestions);
      };
    });
  };

  // 隐藏推荐提问
  const hideSuggestions = () => {
    if (suggestionsContainer) {
      suggestionsContainer.classList.add('hidden');
    }
  };

  // 处理输入变化
  const handleInputChange = () => {
    const value = questionInput ? questionInput.value.trim() : '';
    
    if (value.length > 0) {
      const suggestions = getSuggestions(value);
      showSuggestions(suggestions);
    } else {
      showSuggestions(suggestionConfig.default);
    }
  };

  // 添加消息到对话区域
  const appendMessage = (role, content) => {
    const wrapper = document.createElement('div');
    wrapper.className = role === 'user' ? 'flex justify-end' : 'flex justify-start';
    const bubble = document.createElement('div');
    bubble.className = role === 'user'
      ? 'bg-blue-600 text-white px-3 py-2 rounded-2xl rounded-tr-sm max-w-[80%] text-sm shadow'
      : 'bg-gray-100 text-gray-800 px-3 py-2 rounded-2xl rounded-tl-sm max-w-[80%] text-sm shadow';
    bubble.textContent = content;
    wrapper.appendChild(bubble);
    thread.appendChild(wrapper);
    thread.scrollTop = thread.scrollHeight;
    return bubble;
  };

  const selectActionIcon = (action) => {
    if (!actionModal) return;
    let selected = 'default';
    if (action === 'asset.return.request') selected = 'return';
    if (action === 'asset.assign') selected = 'assign';
    if (action && action.startsWith('workflow.')) selected = 'workflow';
    actionModal.querySelectorAll('[data-chat-action-icon]').forEach((icon) => {
      icon.classList.toggle('hidden', icon.dataset.chatActionIcon !== selected);
    });
  };

  const renderActionModal = (confirmation) => {
    if (!actionModal || !actionModalContent || !actionModalTitle || !actionModalSummary) return null;
    actionModalTitle.textContent = confirmation.title;
    actionModalSummary.replaceChildren();
    confirmation.summary.forEach((entry) => {
      const row = document.createElement('div');
      row.className = 'grid min-w-0 grid-cols-2 gap-3 py-2.5 text-sm';
      const label = document.createElement('dt');
      label.className = 'min-w-0 break-words font-medium text-gray-600';
      label.style.overflowWrap = 'anywhere';
      label.textContent = entry.label;
      const value = document.createElement('dd');
      value.className = 'min-w-0 break-words text-gray-900';
      value.style.overflowWrap = 'anywhere';
      value.textContent = entry.value;
      row.append(label, value);
      actionModalSummary.appendChild(row);
    });
    if (!confirmation.summary.length) {
      const empty = document.createElement('div');
      empty.className = 'py-3 text-sm text-gray-500';
      empty.textContent = '无额外明细';
      actionModalSummary.appendChild(empty);
    }
    if (actionModalExpiry) {
      actionModalExpiry.textContent = confirmation.expiresAt
        ? `确认有效期：${confirmation.expiresAt}`
        : '';
      actionModalExpiry.classList.toggle('hidden', !confirmation.expiresAt);
    }
    if (actionModalError) {
      actionModalError.textContent = '';
      actionModalError.classList.add('hidden');
    }
    selectActionIcon(confirmation.action);
    actionModal.classList.remove('hidden');
    actionModal.setAttribute('aria-hidden', 'false');
    actionModalContent.setAttribute('aria-busy', 'false');
    if (actionCancelBtn) actionCancelBtn.focus();

    return {
      setBusy(value) {
        if (actionCancelBtn) actionCancelBtn.disabled = value;
        if (actionConfirmBtn) actionConfirmBtn.disabled = value;
        if (actionBusyIcon) actionBusyIcon.classList.toggle('hidden', !value);
        if (actionConfirmLabel) actionConfirmLabel.textContent = value ? '正在执行…' : '确认执行';
        actionModalContent.setAttribute('aria-busy', value ? 'true' : 'false');
      },
      setError(message) {
        if (!actionModalError) return;
        actionModalError.textContent = message;
        actionModalError.classList.toggle('hidden', !message);
      },
    };
  };

  const closeActionModal = (focusTarget) => {
    if (actionModal) {
      actionModal.classList.add('hidden');
      actionModal.setAttribute('aria-hidden', 'true');
    }
    if (actionCancelBtn) actionCancelBtn.disabled = false;
    if (actionConfirmBtn) actionConfirmBtn.disabled = false;
    if (actionBusyIcon) actionBusyIcon.classList.add('hidden');
    if (actionConfirmLabel) actionConfirmLabel.textContent = '确认执行';
    if (focusTarget && typeof focusTarget.focus === 'function') focusTarget.focus();
  };

  const getCSRFToken = () => {
    if (typeof window._getCookie === 'function') return window._getCookie('csrf_token');
    const meta = document.querySelector('meta[name="csrf-token"]');
    return meta ? meta.content : '';
  };

  const initActionController = () => {
    if (!window.ITAssetAIAction || !actionModal) return;
    state.actionController = window.ITAssetAIAction.createController({
      fetchImpl: (...args) => fetch(...args),
      getCSRFToken,
      getSessionID: () => state.currentSessionId,
      renderModal: renderActionModal,
      closeModal: closeActionModal,
      renderResult: (response, target) => renderChatResponse(response, target),
    });

    if (actionCancelBtn) {
      actionCancelBtn.addEventListener('click', () => state.actionController.cancel());
    }
    if (actionConfirmBtn) {
      actionConfirmBtn.addEventListener('click', () => state.actionController.confirm());
    }
    actionModal.addEventListener('keydown', (event) => {
      if (event.key === 'Escape') {
        event.preventDefault();
        event.stopPropagation();
        state.actionController.cancel();
        return;
      }
      if (event.key !== 'Tab') return;
      const controls = [actionCancelBtn, actionConfirmBtn].filter((element) => element && !element.disabled);
      if (!controls.length) {
        event.preventDefault();
        actionModalContent.focus();
        return;
      }
      const first = controls[0];
      const last = controls[controls.length - 1];
      if (event.shiftKey && document.activeElement === first) {
        event.preventDefault();
        last.focus();
      } else if (!event.shiftKey && document.activeElement === last) {
        event.preventDefault();
        first.focus();
      }
    });
    document.addEventListener('focusin', (event) => {
      if (actionModal.classList.contains('hidden') || actionModal.contains(event.target)) return;
      const fallback = actionCancelBtn && !actionCancelBtn.disabled ? actionCancelBtn : actionModalContent;
      fallback.focus();
    });
  };

  const renderAnswerResponse = (response, bubble) => {
    bubble.textContent = typeof response.answer === 'string' ? response.answer : '';
    if (!Array.isArray(response.sources)) return;
    const labels = [];
    response.sources.forEach((source) => {
      if (!source || typeof source !== 'object' || Array.isArray(source)) return;
      const type = typeof source.type === 'string' ? source.type.trim().toLowerCase() : '';
      const label = publicSourceLabels[type];
      if (label && !labels.includes(label)) labels.push(label);
    });
    if (!labels.length) return;
    const sourceLine = document.createElement('div');
    sourceLine.className = 'mt-2 border-t border-gray-200 pt-2 text-[11px] text-gray-500';
    sourceLine.textContent = `数据来源：${labels.join('、')}`;
    bubble.appendChild(sourceLine);
  };

  const renderClarificationResponse = (response, bubble) => {
    const clarification = response && response.clarification && typeof response.clarification === 'object'
      ? response.clarification
      : {};
    bubble.textContent = typeof clarification.message === 'string'
      ? clarification.message
      : '请补充信息后重试。';
    if (!Array.isArray(clarification.choices) || !clarification.choices.length) return;
    const choices = document.createElement('div');
    choices.className = 'mt-2 flex flex-wrap gap-2';
    clarification.choices.forEach((choice) => {
      if (!choice || typeof choice.label !== 'string') return;
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'rounded-md border border-blue-200 bg-white px-2.5 py-1.5 text-xs text-blue-700 hover:bg-blue-50 focus:outline-none focus:ring-2 focus:ring-blue-500';
      button.textContent = choice.label;
      button.addEventListener('click', () => {
        if (!questionInput) return;
        questionInput.value = choice.label;
        questionInput.focus();
      });
      choices.appendChild(button);
    });
    bubble.appendChild(choices);
  };

  const renderActionResultResponse = (response, bubble) => {
    const result = response && response.action_result && typeof response.action_result === 'object'
      ? response.action_result
      : {};
    const reference = typeof result.result_reference === 'string' ? result.result_reference.trim() : '';
    bubble.textContent = reference ? `操作已完成，参考编号：${reference}` : '操作已完成。';
  };

  const renderErrorResponse = (response, bubble) => {
    const code = response && response.error && typeof response.error.code === 'string'
      ? response.error.code.trim()
      : '';
    bubble.textContent = publicErrorMessages[code] || '请求失败，请稍后重试。';
  };

  const readSSEFinalPayload = async (response) => {
    if (!response || !response.body || typeof response.body.getReader !== 'function') return null;
    const reader = response.body.getReader();
    const decoder = new TextDecoder('utf-8');
    let buffer = '';

    const parseFinalBlock = (block) => {
      let eventType = '';
      const dataLines = [];
      block.split(/\r?\n/).forEach((line) => {
        if (line.startsWith('event:')) eventType = line.slice(6).trim();
        if (line.startsWith('data:')) dataLines.push(line.slice(5).trimStart());
      });
      if (eventType !== 'final' || !dataLines.length) return null;
      try {
        const payload = JSON.parse(dataLines.join('\n'));
        return payload && typeof payload === 'object' && !Array.isArray(payload) ? payload : null;
      } catch (_) {
        return null;
      }
    };

    try {
      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const blocks = buffer.split(/\r?\n\r?\n/);
        buffer = blocks.pop() || '';
        for (const block of blocks) {
          const payload = parseFinalBlock(block);
          if (payload) return payload;
        }
      }
      buffer += decoder.decode();
      return null;
    } catch (_) {
      return null;
    }
  };

  const renderChatResponse = (response, bubble) => {
    const target = bubble || appendMessage('assistant', '');
    if (!response || typeof response !== 'object') {
      target.textContent = '无法安全显示此响应，请重试。';
      return false;
    }
    if (typeof response.session_id === 'string' && response.session_id.trim()) {
      state.currentSessionId = response.session_id.trim();
    }
    switch (response.type) {
      case 'answer':
        renderAnswerResponse(response, target);
        return true;
      case 'clarification':
        renderClarificationResponse(response, target);
        return true;
      case 'action_confirmation':
        const presentation = window.ITAssetAIAction
          && typeof window.ITAssetAIAction.normalizeConfirmation === 'function'
          ? window.ITAssetAIAction.normalizeConfirmation(response)
          : null;
        target.textContent = presentation ? presentation.title : '需要确认后才能执行此操作。';
        target.tabIndex = -1;
        return state.actionController
          ? state.actionController.handleResponse(response, target)
          : false;
      case 'action_result':
        renderActionResultResponse(response, target);
        return true;
      case 'error':
        renderErrorResponse(response, target);
        return true;
      default:
        target.textContent = '无法安全显示此响应，请重试。';
        return false;
    }
  };

  // ========= 流程可视化 =========
  const toggleFlowPanel = () => {
    state.flowExpanded = !state.flowExpanded;
    if (flowBodyEl) {
      flowBodyEl.classList.toggle('hidden', !state.flowExpanded);
    }
    if (flowArrowEl) {
      flowArrowEl.style.transform = state.flowExpanded ? 'rotate(90deg)' : '';
    }
    if (flowToggleEl) {
      flowToggleEl.setAttribute('aria-expanded', state.flowExpanded ? 'true' : 'false');
    }
  };

  const setFlowHint = (text) => {
    if (flowHintEl) flowHintEl.textContent = text;
    
    // 根据状态更新指示器颜色
    if (flowIndicatorEl) {
      if (text.includes('完成')) {
        flowIndicatorEl.className = 'w-2 h-2 bg-green-500 rounded-full animate-pulse';
      } else if (text.includes('中') || text.includes('进行')) {
        flowIndicatorEl.className = 'w-2 h-2 bg-blue-500 rounded-full animate-pulse';
      } else if (text.includes('失败') || text.includes('出错')) {
        flowIndicatorEl.className = 'w-2 h-2 bg-red-500 rounded-full animate-pulse';
      } else {
        flowIndicatorEl.className = 'w-2 h-2 bg-gray-500 rounded-full animate-pulse';
      }
    }
  };

  const renderFlow = (steps) => {
    if (!flowStepsEl) return;
    const buttons = steps.map((step) => {
      const button = document.createElement('button');
      const base = 'px-2 py-1 rounded-full border text-[11px] flex items-center gap-1 cursor-pointer focus:outline-none focus:ring-2 focus:ring-blue-500';
      const icon = step.state === 'done' ? '✅' : step.state === 'active' ? '⏳' : '•';
      const stateLabel = step.state === 'done' ? '已完成' : step.state === 'active' ? '处理中' : '等待处理';
      let color = 'border-gray-200 text-gray-500 bg-white';
      if (step.state === 'active') color = 'border-blue-200 text-blue-700 bg-blue-50';
      if (step.state === 'done') color = 'border-green-200 text-green-700 bg-green-50';
      button.className = `${base} ${color}`;
      button.setAttribute('type', 'button');
      button.dataset.step = step.key;
      button.setAttribute('aria-label', `${step.label}：${stateLabel}，查看处理详情`);
      button.textContent = `${icon} ${step.label}`;
      button.addEventListener('click', () => showFlowDetail(step.key));
      return button;
    });
    flowStepsEl.replaceChildren(...buttons);
  };

  const resetFlow = () => {
    setFlowHint('等待提问');
    if (flowDetailEl) {
      flowDetailEl.classList.add('hidden');
      flowDetailEl.textContent = '';
    }
    // 折叠面板
    state.flowExpanded = false;
    if (flowBodyEl) flowBodyEl.classList.add('hidden');
    if (flowArrowEl) flowArrowEl.style.transform = '';
    if (flowToggleEl) flowToggleEl.setAttribute('aria-expanded', 'false');
    renderFlow([
      { key: 'question', label: '提交问题', state: 'pending' },
      { key: 'intent', label: '理解问题', state: 'pending' },
      { key: 'tool', label: '查询业务信息', state: 'pending' },
      { key: 'rag', label: '查找相关资料', state: 'pending' },
      { key: 'llm', label: '整理答复', state: 'pending' },
    ]);
  };

  const setFlow = (updates) => {
    if (!flowStepsEl) return;
    const current = [];
    flowStepsEl.querySelectorAll('[data-step]').forEach((el) => {
      current.push({
        key: el.dataset.step,
        label: el.textContent.replace(/^✅\s?|^⏳\s?|^•\s?/, ''),
        state: el.classList.contains('bg-green-50')
          ? 'done'
          : el.classList.contains('bg-blue-50')
          ? 'active'
          : 'pending',
      });
    });
    const next = current.map((item) => updates[item.key] ? { ...item, ...updates[item.key] } : item);
    renderFlow(next);
  };

  // 更新状态
  const updateStatus = (text) => {
    if (statusEl) {
      statusEl.textContent = text;
    }
  };

  // 设置加载状态
  const setLoading = (value) => {
    state.loading = value;
    if (sendBtn) {
      sendBtn.disabled = value;
      sendBtn.classList.toggle('opacity-60', value);
    }
    updateStatus(value ? '正在生成回答…' : '准备就绪');
    
    // 更新状态指示器
    if (statusIndicatorEl) {
      if (value) {
        statusIndicatorEl.className = 'w-2 h-2 bg-yellow-500 rounded-full animate-pulse';
      } else {
        statusIndicatorEl.className = 'w-2 h-2 bg-green-500 rounded-full';
      }
    }
    
    // 更新流程指示器
    if (flowIndicatorEl) {
      flowIndicatorEl.style.display = value ? 'block' : 'none';
    }
  };

  // 发送问题
  const sendQuestion = async () => {
    if (state.loading) return;
    
    const question = questionInput ? questionInput.value.trim() : '';
    if (!question) {
      updateStatus('请输入问题');
      return;
    }
    
    appendMessage('user', question);
    if (questionInput) questionInput.value = '';
    hideSuggestions();
    setLoading(true);

    // 初始化流程可视化
    clearTimeout(state.flowTimer);
    renderFlow([
      { key: 'question', label: '提交问题', state: 'done' },
      { key: 'intent', label: '理解问题', state: 'active' },
      { key: 'tool', label: '查询业务信息', state: 'pending' },
      { key: 'rag', label: '查找相关资料', state: 'pending' },
      { key: 'llm', label: '整理答复', state: 'pending' },
    ]);
    setFlowHint('正在理解问题…');

    state.flowTimer = setTimeout(() => {
      setFlow({ intent: { state: 'done' }, tool: { state: 'active' } });
      setFlowHint('正在查询业务信息…');
      showFlowDetail('intent');
    }, 600);

    const payload = { question };
    if (state.currentSessionId) {
      payload.session_id = state.currentSessionId;
    }

    const assistantBubble = appendMessage('assistant', '');
    try {
      const resp = await fetch('/api/chat/stream', {
        method: 'POST',
        headers: {
          'Content-Type': 'application/json',
        },
        body: JSON.stringify(payload),
      });
      
      if (!resp.ok) {
        const errorPayload = await readSSEFinalPayload(resp);
        if (errorPayload && errorPayload.type === 'error') {
          renderChatResponse(errorPayload, assistantBubble);
        } else {
          assistantBubble.textContent = '请求失败，请稍后重试。';
        }
        setFlowHint('请求出错');
        return;
      }
      if (!resp.body) {
        assistantBubble.textContent = '请求失败，请稍后重试';
        return;
      }
      
      const reader = resp.body.getReader();
      const decoder = new TextDecoder('utf-8');
      let buffer = '';
      let finalResponseType = '';
      let hasPublicResponse = false;

      const processChunk = (text) => {
        buffer += text;
        const parts = buffer.split('\n\n');
        buffer = parts.pop() || '';
        for (const part of parts) {
          const line = part.split('\n')
            .filter((item) => item.startsWith('data:'))
            .map((item) => item.slice(5).trimStart())
            .join('\n')
            .trim();
          if (!line) continue;
          if (line === '[DONE]') return;
          
          let payload;
          try {
            payload = JSON.parse(line);
          } catch (e) {
            continue;
          }
          
          if (payload.type) {
            finalResponseType = payload.type;
            renderChatResponse(payload, assistantBubble);
            hasPublicResponse = true;
            continue;
          }

          if (Object.prototype.hasOwnProperty.call(payload, 'error')) {
            assistantBubble.textContent = '请求失败，请稍后重试。';
            setFlowHint('请求出错');
            finalResponseType = 'error';
            hasPublicResponse = true;
            continue;
          }

          if (typeof payload.delta === 'string') {
            // 进入LLM阶段
            setFlow({ tool: { state: 'done' }, rag: { state: 'done' }, llm: { state: 'active' } });
            setFlowHint('正在整理答复…');
            assistantBubble.textContent += payload.delta;
            hasPublicResponse = true;
            thread.scrollTop = thread.scrollHeight;
          }
        }
      };

      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        processChunk(decoder.decode(value, { stream: true }));
      }

      if (!hasPublicResponse) {
        assistantBubble.textContent = '无法安全显示此响应，请重试。';
        finalResponseType = 'error';
      }
      
      // 对话完成后显示新的推荐
      setTimeout(() => {
        const suggestions = getSuggestions(assistantBubble.textContent);
        showSuggestions(suggestions);
      }, 500);

      // 完成流程提示
      setFlow({ llm: { state: 'done' } });
      if (finalResponseType === 'action_confirmation') {
        setFlowHint('等待用户确认');
      } else if (finalResponseType === 'error') {
        setFlowHint('请求出错');
      } else {
        setFlowHint('答复已完成');
      }
      showFlowDetail('llm');

      // 刷新历史记录列表
      if (state.sessionsLoaded) {
        state.sessionsLoaded = false;
        loadSessions();
      }
      
    } catch (err) {
      assistantBubble.textContent = '请求失败，请稍后重试';
      setFlowHint('请求失败');
      showFlowDetail('llm');
    } finally {
      setLoading(false);
    }
  };

  // 清空对话
  const clearConversation = () => {
    if (state.loading) return;
    
    const confirmed = window.confirm('确认删除当前对话？');
    if (!confirmed) return;
    
    if (state.currentSessionId) {
      deleteSession(state.currentSessionId);
      return;
    }
    
    if (thread) {
      thread.innerHTML = '';
    }
    hideSuggestions();
    updateStatus('已清空对话');
    showSuggestions(suggestionConfig.default);
  };

  // ========== 历史记录侧边栏 ==========

  const toggleHistory = () => {
    if (state.historyOpen) {
      closeHistory();
    } else {
      openHistory();
    }
  };

  const openHistory = () => {
    if (!historySidebar || !popup) return;
    state.historyOpen = true;
    historySidebar.classList.remove('hidden');
    historySidebar.setAttribute('aria-hidden', 'false');
    if (window.innerWidth < 640) {
      historySidebar.setAttribute('role', 'dialog');
      historySidebar.setAttribute('aria-modal', 'true');
    } else {
      historySidebar.removeAttribute('role');
      historySidebar.removeAttribute('aria-modal');
    }
    // 桌面端展宽以容纳侧栏；移动端由全宽覆盖层承载历史记录。
    popup.style.width = window.innerWidth >= 640 ? `${384 + 224}px` : '';
    if (historyToggleBtn) {
      historyToggleBtn.classList.add('text-blue-600');
      historyToggleBtn.classList.remove('text-gray-400');
      historyToggleBtn.setAttribute('aria-expanded', 'true');
      historyToggleBtn.setAttribute('aria-label', '关闭历史记录');
    }
    if (historyCloseBtn) historyCloseBtn.focus();
    if (!state.sessionsLoaded) {
      loadSessions();
    }
  };

  const closeHistory = (restoreFocus = true) => {
    if (!historySidebar || !popup) return;
    state.historyOpen = false;
    historySidebar.classList.add('hidden');
    historySidebar.setAttribute('aria-hidden', 'true');
    historySidebar.removeAttribute('role');
    historySidebar.removeAttribute('aria-modal');
    popup.style.width = ''; // 恢复默认宽度
    if (historyToggleBtn) {
      historyToggleBtn.classList.remove('text-blue-600');
      historyToggleBtn.classList.add('text-gray-400');
      historyToggleBtn.setAttribute('aria-expanded', 'false');
      historyToggleBtn.setAttribute('aria-label', '打开历史记录');
      if (restoreFocus) historyToggleBtn.focus();
    }
  };

  const loadSessions = async () => {
    if (!historyList) return;
    historyList.innerHTML = '<div class="px-2 py-3 text-xs text-gray-400 text-center">正在加载…</div>';
    try {
      const resp = await fetch('/api/chat/sessions?page=1&page_size=30');
      if (!resp.ok) throw new Error('请求失败');
      const json = await resp.json();
      const sessions = (json.data && json.data.list) || json.data || [];
      state.sessionsLoaded = true;
      
      if (!sessions || sessions.length === 0) {
        historyList.innerHTML = '<div class="px-2 py-6 text-xs text-gray-400 text-center">暂无历史记录</div>';
        return;
      }

      historyList.innerHTML = '';
      sessions.forEach(session => {
        const item = document.createElement('div');
        const isActive = String(state.currentSessionId || '') === String(session.id);
        item.className = 'relative border-b border-gray-100 group';
        const title = typeof session.title === 'string' && session.title.trim() ? session.title : '未命名会话';
        const time = session.updated_at ? formatTime(session.updated_at) : '';

        const openBtn = document.createElement('button');
        openBtn.className = 'w-full px-3 py-2 pr-9 text-left hover:bg-blue-50 transition-colors focus:outline-none focus:ring-2 focus:ring-inset focus:ring-blue-500 ' + (isActive ? 'bg-blue-50' : '');
        openBtn.setAttribute('type', 'button');
        openBtn.dataset.sessionOpen = String(session.id);
        openBtn.setAttribute('aria-label', `打开会话：${title}`);
        openBtn.setAttribute('aria-current', isActive ? 'page' : 'false');

        const titleEl = document.createElement('div');
        titleEl.className = 'text-xs font-medium text-gray-800 truncate flex-1 ' + (isActive ? 'text-blue-700' : '');
        titleEl.textContent = title;
        openBtn.appendChild(titleEl);

        if (time) {
          const timeEl = document.createElement('div');
          timeEl.className = 'text-[10px] text-gray-400 mt-0.5';
          timeEl.textContent = time;
          openBtn.appendChild(timeEl);
        }
        openBtn.addEventListener('click', () => loadSessionMessages(session.id, title));
        item.appendChild(openBtn);
        
        if (!isActive) {
          const deleteBtn = document.createElement('button');
          deleteBtn.className = 'chat-history-delete absolute right-2 top-2 p-1 text-gray-400 hover:text-red-600 hover:bg-red-50 rounded transition-colors opacity-0 group-hover:opacity-100 focus:opacity-100 focus:outline-none focus:ring-2 focus:ring-red-500';
          deleteBtn.setAttribute('type', 'button');
          deleteBtn.setAttribute('aria-label', `删除会话：${title}`);
          deleteBtn.innerHTML = `
            <svg class="w-3 h-3" fill="none" stroke="currentColor" viewBox="0 0 24 24" aria-hidden="true">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"></path>
            </svg>
          `;
          deleteBtn.title = '删除会话';
          deleteBtn.addEventListener('click', (e) => {
            e.preventDefault();
            e.stopPropagation();
            openDeleteModal(session.id);
          });
          item.appendChild(deleteBtn);
        }
        historyList.appendChild(item);
      });
    } catch (err) {
      historyList.innerHTML = '<div class="px-2 py-3 text-xs text-red-400 text-center">加载失败</div>';
    }
  };

  const openDeleteModal = (sessionId) => {
    if (!deleteModal) {
      deleteSession(sessionId);
      return;
    }
    state.pendingDeleteSessionId = sessionId;
    state.deleteFocusTarget = document.activeElement;
    deleteModal.classList.remove('hidden');
    deleteModal.setAttribute('aria-hidden', 'false');
    
    // 添加显示动画
    const modalContent = deleteModalContent;
    if (modalContent) {
      // 强制重绘后添加动画类
      modalContent.offsetHeight;
      modalContent.classList.remove('scale-95', 'opacity-0');
      modalContent.classList.add('scale-100', 'opacity-100');
    }
    if (deleteCancelBtn) deleteCancelBtn.focus();
  };

  const closeDeleteModal = () => {
    if (!deleteModal) return;
    const focusTarget = state.deleteFocusTarget;
    deleteModal.setAttribute('aria-hidden', 'true');
    
    // 添加关闭动画
    const modalContent = deleteModalContent;
    const finishClose = () => {
      deleteModal.classList.add('hidden');
      state.pendingDeleteSessionId = null;
      state.deleteFocusTarget = null;
      if (focusTarget && typeof focusTarget.focus === 'function') focusTarget.focus();
    };
    if (modalContent) {
      modalContent.classList.remove('scale-100', 'opacity-100');
      modalContent.classList.add('scale-95', 'opacity-0');
      
      // 等待动画完成后隐藏弹窗
      setTimeout(finishClose, 300);
    } else {
      finishClose();
    }
  };

  const deleteSession = async (sessionId) => {
    if (!sessionId) return;
    try {
      const dr = await fetch(`/api/chat/session/${sessionId}`, {
        method: 'DELETE',
        credentials: 'same-origin',
        headers: {
          'Accept': 'application/json'
        }
      });
      if (!dr.ok) throw new Error('delete_failed');
      let res = null;
      try {
        res = await dr.json();
      } catch (_) {
        res = { code: 0 };
      }
      if (res && res.code !== 0) throw new Error('delete_failed');
      if (state.currentSessionId && String(state.currentSessionId) === String(sessionId)) {
        state.currentSessionId = null;
        if (thread) thread.innerHTML = '';
        showSuggestions(suggestionConfig.default);
      }
      updateStatus('已删除会话');
      state.sessionsLoaded = false;
      loadSessions();
    } catch (_) {
      updateStatus('删除失败，请稍后重试。');
    }
  };

  const loadSessionMessages = async (sessionId, title) => {
    if (!thread) return;
    state.currentSessionId = sessionId;
    thread.innerHTML = '';
    hideSuggestions();
    updateStatus('正在打开会话…');

    // 刷新侧边栏高亮
    if (historyList) {
      historyList.querySelectorAll('[data-session-open]').forEach(el => {
        const isCurrent = String(el.dataset.sessionOpen) === String(sessionId);
        el.classList.toggle('bg-blue-50', isCurrent);
        el.setAttribute('aria-current', isCurrent ? 'page' : 'false');
      });
    }

    try {
      const resp = await fetch(`/api/chat/history?session_id=${sessionId}&page=1&page_size=100`);
      if (!resp.ok) throw new Error('请求失败');
      const json = await resp.json();
      const messages = (json.data && json.data.list) || json.data || [];
      
      if (!messages || messages.length === 0) {
        updateStatus('此会话暂无消息');
        showSuggestions(suggestionConfig.default);
        return;
      }

      // 按时间正序显示
      const sorted = [...messages].reverse();
      sorted.forEach(msg => {
        if (msg.question) appendMessage('user', msg.question);
        if (msg.answer) appendMessage('assistant', msg.answer);
      });

      updateStatus(`已打开“${title || '会话'}”`);
    } catch (err) {
      updateStatus('加载失败');
    }
  };

  const startNewSession = () => {
    state.currentSessionId = null;
    if (thread) thread.innerHTML = '';
    showSuggestions(suggestionConfig.default);
    updateStatus('新会话');
    if (questionInput) questionInput.focus();
    // 刷新侧边栏高亮
    if (historyList) {
      historyList.querySelectorAll('[data-session-open]').forEach(el => {
        el.classList.remove('bg-blue-50');
        el.setAttribute('aria-current', 'false');
      });
    }
  };

  const formatTime = (timeStr) => {
    try {
      const d = new Date(timeStr);
      const now = new Date();
      const diffMs = now - d;
      const diffMin = Math.floor(diffMs / 60000);
      if (diffMin < 1) return '刚刚';
      if (diffMin < 60) return diffMin + '分钟前';
      const diffHour = Math.floor(diffMin / 60);
      if (diffHour < 24) return diffHour + '小时前';
      const diffDay = Math.floor(diffHour / 24);
      if (diffDay < 7) return diffDay + '天前';
      return d.toLocaleDateString('zh-CN', { month: 'numeric', day: 'numeric' });
    } catch (_) {
      return '';
    }
  };

  const escapeHtml = (str) => {
    const div = document.createElement('div');
    div.textContent = str;
    return div.innerHTML;
  };

  // 初始化
  init();
})();
