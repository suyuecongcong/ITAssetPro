(() => {
  const genericDisplayError = '无法安全显示此响应，请重试。';
  const maxDisplayLength = 160;

  const actionTitles = {
    'asset.return.request': '申请归还资产',
    'asset.assign': '分配资产',
    'workflow.approve': '批准审批',
    'workflow.reject': '驳回审批',
  };
  const assetStatuses = {
    idle: '闲置',
    in_use: '在用',
    pending_accept: '待接受',
    pending_return: '待归还确认',
    maintenance: '维修中',
    scrapped: '已报废',
    disposed: '已处置',
  };
  const workflowStatuses = {
    pending: '进行中',
    approved: '已通过',
    rejected: '已拒绝',
    completed: '已完成',
  };
  const ownerships = {
    public: '公共资产',
    private: '个人资产',
    personal: '个人资产',
  };
  const workflowTypes = {
    asset_receive: '资产领用',
    return: '归还',
    repair: '维修',
    purchase_entry: '采购入库',
    it_assign: 'IT分配',
    finance_card: '财务建卡',
    scrap: '报废',
    inventory: '资产盘点',
    transfer: '资产转移',
    warranty_expiring: '质保到期',
    general_apply: '通用资产领用',
    general_return: '通用资产退回',
    general_assign: '通用资产分配',
    general_scrap: '通用资产报废',
    purchase_entry_general: '通用资产采购入库',
    admin_inbound: '行政资产入库',
    admin_checkout: '行政资产下发',
    admin_scrap: '行政资产报废',
    admin_return: '行政资产归还',
    admin_repair: '行政资产维修',
    admin_consumable_apply: '行政耗材领用',
    admin_consumable_scrap: '行政耗材报废',
    admin_consumable_inbound: '行政耗材采购入库',
    admin_consumable_return: '行政耗材退回验收',
    intangible_inbound: '无形资产入库',
    intangible_assign: '无形资产授权',
    intangible_return: '无形资产回收',
    intangible_scrap: '无形资产注销',
  };
  const workflowActions = {
    approve: '通过',
    reject: '驳回',
    withdraw: '撤回',
    delegate: '转办',
  };
  const repairCategories = {
    repair: '维修',
    upgrade: '扩容',
  };
  const disposalTypes = {
    scrap: '报废',
    sell: '出售',
    return_supplier: '归还供应商',
    transfer_customer: '移交客户',
  };
  const roles = {
    employee: '普通员工',
    asset_admin: '资产管理员',
    it_engineer: 'IT工程师',
    admin: '系统管理员',
    purchase: '采购',
    finance: '财务',
  };

  const hasText = (value) => typeof value === 'string' && value.trim() !== '';

  const displayText = (value) => {
    if (typeof value !== 'string' && typeof value !== 'number') return '';
    const text = String(value).trim();
    if (!text) return '';
    const characters = Array.from(text);
    return characters.length > maxDisplayLength
      ? `${characters.slice(0, maxDisplayLength).join('')}…`
      : text;
  };

  const localizedEnum = (values, value, fallback) => {
    const key = typeof value === 'string' ? value.trim() : '';
    if (!key) return '';
    return values[key] || fallback;
  };

  const formatProgress = (stepValue, totalValue) => {
    const step = Number(stepValue);
    const total = Number(totalValue);
    const hasStep = Number.isInteger(step) && step > 0;
    const hasTotal = Number.isInteger(total) && total > 0;
    if (hasStep && hasTotal) return `第 ${step} 步，共 ${total} 步`;
    if (hasStep) return `第 ${step} 步`;
    if (hasTotal) return `共 ${total} 步`;
    return '';
  };

  const formatChineseDate = (value) => {
    if (!hasText(value)) return '';
    const date = new Date(value);
    if (Number.isNaN(date.getTime())) return '';
    const pad = (part) => String(part).padStart(2, '0');
    return `${date.getFullYear()}年${date.getMonth() + 1}月${date.getDate()}日 ${pad(date.getHours())}:${pad(date.getMinutes())}`;
  };

  const pushSummaryRow = (rows, label, value) => {
    const text = displayText(value);
    if (text) rows.push({ label, value: text });
  };

  const combineNameAndID = (name, id, idLabel) => {
    const displayName = displayText(name);
    const displayID = displayText(id);
    if (displayName && displayID && displayName !== displayID) {
      return `${displayName}（${idLabel} ${displayID}）`;
    }
    return displayName || displayID;
  };

  const appendWorkflowRows = (rows, workflow) => {
    if (!workflow || typeof workflow !== 'object' || Array.isArray(workflow)) return;
    pushSummaryRow(rows, '流程类型', localizedEnum(workflowTypes, workflow.business_type, '未知流程类型'));
    pushSummaryRow(rows, '当前处理角色', localizedEnum(roles, workflow.current_role, '未知角色'));
    pushSummaryRow(rows, '下一处理角色', localizedEnum(roles, workflow.pending_role, '未知角色'));
    pushSummaryRow(rows, '流程进度', formatProgress(workflow.pending_step || workflow.current_step, workflow.total_steps));
  };

  const normalizeSummary = (source) => {
    const rows = [];
    const hasApplicantName = hasText(source.applicant_name);
    const hasTargetName = hasText(source.target_user_name);
    const hasDepartmentName = hasText(source.department_name);
    const hasTargetDepartmentName = hasText(source.target_department_name);
    const hasPendingUserName = hasText(source.pending_user_name);
    const hasPendingDepartmentName = hasText(source.pending_department_name);
    const hasTransferTargetUserName = hasText(source.transfer_target_user_name);
    const hasTransferTargetDepartmentName = hasText(source.transfer_target_department_name);
    const hasReceiveTargetUserName = hasText(source.receive_target_user_name);
    const hasReceiveTargetDepartmentName = hasText(source.receive_target_department_name);
    const hasDisposalLabel = hasText(source.disposal_label) || hasText(source.disposal_type_name);
    const hasPurchaseDepartmentName = hasText(source.purchase_department_name);
    const workflowDisplayNumber = hasText(source.display_no) ? source.display_no : source.workflow_no;
    const applicant = combineNameAndID(source.applicant_name, source.applicant_id, '用户编号');
    const targetUser = combineNameAndID(source.target_user_name, source.target_user_id, '用户编号');
    const department = combineNameAndID(source.department_name, source.department_id, '部门编号');
    const targetDepartment = combineNameAndID(source.target_department_name, source.target_department_id, '部门编号');
    const pendingUser = combineNameAndID(source.pending_user_name, source.pending_user_id, '用户编号');
    const pendingDepartment = combineNameAndID(source.pending_department_name, source.pending_department_id, '部门编号');
    const transferTargetUser = combineNameAndID(source.transfer_target_user_name, source.transfer_target_user_id, '用户编号');
    const transferTargetDepartment = combineNameAndID(source.transfer_target_department_name, source.transfer_target_department_id, '部门编号');
    const receiveTargetUser = combineNameAndID(source.receive_target_user_name, source.receive_target_user_id, '用户编号');
    const receiveTargetDepartment = combineNameAndID(source.receive_target_department_name, source.receive_target_department_id, '部门编号');
    const purchaseDepartment = combineNameAndID(source.purchase_department_name, source.purchase_department_id, '部门编号');
    const workflowNumber = displayText(workflowDisplayNumber);
    const hasDirectProgress = Object.prototype.hasOwnProperty.call(source, 'current_step')
      || Object.prototype.hasOwnProperty.call(source, 'total_steps');

    Object.entries(source).forEach(([key, value]) => {
      switch (key) {
        case 'applicant_name':
          if (hasApplicantName) pushSummaryRow(rows, '申请人', applicant);
          break;
        case 'applicant_id':
          if (!hasApplicantName) pushSummaryRow(rows, '申请人编号', value);
          break;
        case 'asset_id':
          pushSummaryRow(rows, '资产记录编号', value);
          break;
        case 'asset_name':
          pushSummaryRow(rows, '设备名称', value);
          break;
        case 'asset_no':
          pushSummaryRow(rows, '资产编号', value);
          break;
        case 'current_status':
          pushSummaryRow(rows, '当前状态', localizedEnum(assetStatuses, value, '未知状态'));
          break;
        case 'asset_status':
          if (!Object.prototype.hasOwnProperty.call(source, 'current_status')) {
            pushSummaryRow(rows, '当前状态', localizedEnum(assetStatuses, value, '未知状态'));
          }
          break;
        case 'department_name':
          pushSummaryRow(rows, '部门', department);
          break;
        case 'department_id':
          if (!hasDepartmentName) pushSummaryRow(rows, '部门编号', value);
          break;
        case 'location':
          pushSummaryRow(rows, '存放位置', value);
          break;
        case 'ownership':
          pushSummaryRow(rows, '资产归属', localizedEnum(ownerships, value, '未知归属'));
          break;
        case 'remark':
          pushSummaryRow(rows, '备注', value);
          break;
        case 'target_user_name':
          pushSummaryRow(rows, '接收人', targetUser);
          break;
        case 'target_user_id':
          if (!hasTargetName) pushSummaryRow(rows, '接收人编号', value);
          break;
        case 'target_department_name':
          if (hasTargetDepartmentName) pushSummaryRow(rows, '目标部门', targetDepartment);
          break;
        case 'target_department_id':
          if (!hasTargetDepartmentName) pushSummaryRow(rows, '目标部门编号', value);
          break;
        case 'target_location':
          pushSummaryRow(rows, '转移后位置', value);
          break;
        case 'transfer_target_user_name':
          if (hasTransferTargetUserName) pushSummaryRow(rows, '转移接收人', transferTargetUser);
          break;
        case 'transfer_target_user_id':
          if (!hasTransferTargetUserName) pushSummaryRow(rows, '转移接收人编号', value);
          break;
        case 'transfer_target_department_name':
          if (hasTransferTargetDepartmentName) pushSummaryRow(rows, '转移目标部门', transferTargetDepartment);
          break;
        case 'transfer_target_department_id':
          if (!hasTransferTargetDepartmentName) pushSummaryRow(rows, '转移目标部门编号', value);
          break;
        case 'transfer_target_location':
          pushSummaryRow(rows, '转移后位置', value);
          break;
        case 'transfer_remark':
          pushSummaryRow(rows, '转移说明', value);
          break;
        case 'pending_user_name':
          if (hasPendingUserName) pushSummaryRow(rows, '待接收人', pendingUser);
          break;
        case 'pending_user_id':
          if (!hasPendingUserName) pushSummaryRow(rows, '待接收人编号', value);
          break;
        case 'pending_department_name':
          if (hasPendingDepartmentName) pushSummaryRow(rows, '待接收部门', pendingDepartment);
          break;
        case 'pending_department_id':
          if (!hasPendingDepartmentName) pushSummaryRow(rows, '待接收部门编号', value);
          break;
        case 'pending_location':
          pushSummaryRow(rows, '待存放位置', value);
          break;
        case 'receive_target_user_name':
          if (hasReceiveTargetUserName) pushSummaryRow(rows, '领用人', receiveTargetUser);
          break;
        case 'receive_target_user_id':
          if (!hasReceiveTargetUserName) pushSummaryRow(rows, '领用人编号', value);
          break;
        case 'receive_target_department_name':
          if (hasReceiveTargetDepartmentName) pushSummaryRow(rows, '领用部门', receiveTargetDepartment);
          break;
        case 'receive_target_department_id':
          if (!hasReceiveTargetDepartmentName) pushSummaryRow(rows, '领用部门编号', value);
          break;
        case 'receive_target_location':
          pushSummaryRow(rows, '领用后位置', value);
          break;
        case 'responsible_user': {
          const isUserObject = value && typeof value === 'object' && !Array.isArray(value);
          const realName = isUserObject && hasText(value.name)
            ? value.name
            : isUserObject && hasText(value.real_name)
              ? value.real_name
              : isUserObject
                ? value.username
                : value;
          const userID = isUserObject ? value.id : '';
          pushSummaryRow(rows, '当前使用人', combineNameAndID(realName, userID, '用户编号'));
          break;
        }
        case 'forced_recall':
          if (typeof value === 'boolean') pushSummaryRow(rows, '是否强制收回', value ? '是' : '否');
          break;
        case 'return_location':
          pushSummaryRow(rows, '归还位置', value);
          break;
        case 'return_remark':
          pushSummaryRow(rows, '归还说明', value);
          break;
        case 'request_category':
          pushSummaryRow(rows, '维修类型', localizedEnum(repairCategories, value, '未知维修类型'));
          break;
        case 'repair_category':
          pushSummaryRow(rows, '维修类型', localizedEnum(repairCategories, value, '未知维修类型'));
          break;
        case 'fault_description':
          pushSummaryRow(rows, '故障描述', value);
          break;
        case 'warranty_end_date':
          pushSummaryRow(rows, '质保到期日', value);
          break;
        case 'remaining_days': {
          const days = displayText(value);
          if (days) pushSummaryRow(rows, '剩余天数', `${days} 天`);
          break;
        }
        case 'disposal_type':
          if (!hasDisposalLabel) pushSummaryRow(rows, '处置方式', localizedEnum(disposalTypes, value, ''));
          break;
        case 'disposal_label':
          pushSummaryRow(rows, '处置方式', value);
          break;
        case 'disposal_type_name':
          pushSummaryRow(rows, '处置方式', value);
          break;
        case 'disposal_reason':
          pushSummaryRow(rows, '处置原因', value);
          break;
        case 'scrap_reason':
          pushSummaryRow(rows, '处置原因', value);
          break;
        case 'purchase_department_name':
          if (hasPurchaseDepartmentName) pushSummaryRow(rows, '采购申请部门', purchaseDepartment);
          break;
        case 'purchase_department_id':
          if (!hasPurchaseDepartmentName) pushSummaryRow(rows, '采购申请部门编号', value);
          break;
        case 'purchase_item_count': {
          const count = displayText(value);
          if (count) pushSummaryRow(rows, '采购明细数量', `${count} 项`);
          break;
        }
        case 'inventory_task_id':
          pushSummaryRow(rows, '盘点任务编号', value);
          break;
        case 'workflow':
          appendWorkflowRows(rows, value);
          break;
        case 'business_type':
          pushSummaryRow(rows, '流程类型', localizedEnum(workflowTypes, value, '未知流程类型'));
          break;
        case 'workflow_type':
          pushSummaryRow(rows, '流程类型', localizedEnum(workflowTypes, value, '未知流程类型'));
          break;
        case 'workflow_type_name':
          break;
        case 'status':
          pushSummaryRow(rows, '流程状态', localizedEnum(workflowStatuses, value, '未知状态'));
          break;
        case 'workflow_status':
          pushSummaryRow(rows, '流程状态', localizedEnum(workflowStatuses, value, '未知状态'));
          break;
        case 'current_role':
          pushSummaryRow(rows, '当前处理角色', localizedEnum(roles, value, '未知角色'));
          break;
        case 'pending_role':
          pushSummaryRow(rows, '下一处理角色', localizedEnum(roles, value, '未知角色'));
          break;
        case 'action':
          pushSummaryRow(rows, '处理动作', localizedEnum(workflowActions, value, '未知操作'));
          break;
        case 'decision':
          pushSummaryRow(rows, '处理动作', localizedEnum(workflowActions, value, '未知操作'));
          break;
        case 'comment':
          pushSummaryRow(rows, '处理意见', value);
          break;
        case 'display_no':
          pushSummaryRow(rows, '流程编号', workflowNumber);
          break;
        case 'workflow_no':
          if (!hasText(source.display_no)) pushSummaryRow(rows, '流程编号', workflowNumber);
          break;
        case 'workflow_id':
          break;
        case 'current_step':
          pushSummaryRow(rows, '流程进度', formatProgress(value, source.total_steps));
          break;
        case 'step_no':
          pushSummaryRow(rows, '流程进度', formatProgress(value, source.total_steps));
          break;
        case 'step_name':
          pushSummaryRow(rows, '当前步骤', value);
          break;
        case 'handler_role':
          pushSummaryRow(rows, '当前处理角色', localizedEnum(roles, value, '未知角色'));
          break;
        case 'total_steps':
          if (!hasDirectProgress || Object.prototype.hasOwnProperty.call(source, 'current_step')) break;
          pushSummaryRow(rows, '流程进度', formatProgress(undefined, value));
          break;
        default:
          break;
      }
    });
    return rows;
  };

  const normalizeConfirmation = (response) => {
    if (!response || response.type !== 'action_confirmation') return null;
    const confirmation = response.confirmation;
    if (!confirmation || typeof confirmation !== 'object') return null;
    if (!hasText(confirmation.proposal_id) || !hasText(confirmation.title)) return null;

    const sourceSummary = confirmation.summary && typeof confirmation.summary === 'object'
      && !Array.isArray(confirmation.summary)
      ? confirmation.summary
      : {};
    const action = hasText(confirmation.action) ? confirmation.action.trim() : '';

    return {
      proposalID: confirmation.proposal_id.trim(),
      action,
      title: actionTitles[action] || '确认执行此操作',
      summary: normalizeSummary(sourceSummary),
      expiresAt: formatChineseDate(confirmation.expires_at),
      sessionID: hasText(response.session_id) ? response.session_id.trim() : '',
    };
  };

  const formatPublicError = (status) => {
    switch (status) {
      case 401:
        return '登录状态已失效，请刷新页面后重新登录。';
      case 403:
        return '权限或系统开关已发生变化，请刷新后重新发起操作。';
      case 409:
        return '操作内容已发生变化，请刷新后重新核对。';
      case 410:
        return '本次确认已过期或已取消，请重新发起操作。';
      case 429:
        return '操作过于频繁，请稍后再试。';
      default:
        return '操作未能完成，请稍后重试。';
    }
  };

  const errorResponse = (message) => ({
    type: 'error',
    error: { code: 'client_response_error', message },
  });

  const createController = ({
    fetchImpl,
    getCSRFToken,
    getSessionID,
    renderModal,
    closeModal,
    renderResult,
  }) => {
    let current = null;
    let origin = null;
    let view = null;
    let pending = false;

    const displayGenericError = () => {
      renderResult(errorResponse(genericDisplayError), origin);
    };

    const closeCurrent = () => {
      const focusTarget = origin;
      current = null;
      view = null;
      pending = false;
      closeModal(focusTarget);
    };

    const handleResponse = (response, focusTarget) => {
      if (response && response.type === 'action_confirmation') {
        const normalized = normalizeConfirmation(response);
        if (!normalized) {
          origin = focusTarget || null;
          displayGenericError();
          return false;
        }
        current = normalized;
        origin = focusTarget || null;
        view = renderModal(normalized) || null;
        return true;
      }

      if (response && (response.type === 'answer' || response.type === 'clarification')) {
        return false;
      }
      if (response && (response.type === 'action_result' || response.type === 'error')) {
        renderResult(response, focusTarget || origin);
        return true;
      }

      origin = focusTarget || origin;
      displayGenericError();
      return false;
    };

    const submit = async (command) => {
      if (pending || !current) return false;
      const sessionID = String(getSessionID() || current.sessionID || '').trim();
      const csrfToken = String(getCSRFToken() || '').trim();
      const proposal = current;
      const isCancel = command === 'cancel';
      if (isCancel) closeCurrent();
      if (!sessionID || !csrfToken) {
        if (isCancel) return true;
        if (view && typeof view.setError === 'function') {
          view.setError('页面状态已失效，请刷新后重新发起操作。');
        }
        return false;
      }

      if (!isCancel) pending = true;
      if (!isCancel && view && typeof view.setError === 'function') view.setError('');
      if (!isCancel && view && typeof view.setBusy === 'function') view.setBusy(true);

      try {
        const response = await fetchImpl(
          `/api/chat/actions/${encodeURIComponent(proposal.proposalID)}/${command}`,
          {
            method: 'POST',
            credentials: 'same-origin',
            headers: {
              'X-CSRF-Token': csrfToken,
              'X-Chat-Session-ID': sessionID,
            },
          },
        );
        let payload = {};
        try {
          payload = await response.json();
        } catch (_) {
          payload = {};
        }

        if (!response.ok) {
          if (isCancel) return true;
          const message = formatPublicError(response.status, payload);
          if (response.status === 409 || response.status === 410) {
            const focusTarget = origin;
            closeCurrent();
            renderResult(errorResponse(message), focusTarget);
          } else if (view && typeof view.setError === 'function') {
            view.setError(message);
          }
          return false;
        }

        if (isCancel) return true;
        if (!payload || payload.type !== 'action_result' || !payload.action_result) {
          if (view && typeof view.setError === 'function') view.setError(genericDisplayError);
          return false;
        }

        const focusTarget = origin;
        closeCurrent();
        renderResult(payload, focusTarget);
        return true;
      } catch (_) {
        if (isCancel) return true;
        if (view && typeof view.setError === 'function') {
          view.setError('网络连接异常，操作未能完成，请稍后重试。');
        }
        return false;
      } finally {
        if (!isCancel) pending = false;
        if (!isCancel && current === proposal && view && typeof view.setBusy === 'function') {
          view.setBusy(false);
        }
      }
    };

    return {
      handleResponse,
      confirm: () => submit('confirm'),
      cancel: () => submit('cancel'),
      isPending: () => pending,
    };
  };

  globalThis.ITAssetAIAction = {
    createController,
    normalizeConfirmation,
    formatPublicError,
  };
})();
