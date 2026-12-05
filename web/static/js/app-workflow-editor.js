(function () {
  "use strict";

  // ===== React shortcuts =====
  var h = React.createElement;
  var useState = React.useState;
  var useEffect = React.useEffect;
  var useCallback = React.useCallback;
  var useContext = React.useContext;
  var useRef = React.useRef;
  var createContext = React.createContext;
  var Fragment = React.Fragment;

  // ===== React Flow references =====
  var RF = window.ReactFlow;
  var ReactFlowComp = RF.ReactFlow;
  var ReactFlowProvider = RF.ReactFlowProvider;
  var HandleComp = RF.Handle;
  var RFPosition = RF.Position;
  var ControlsComp = RF.Controls;
  var BackgroundComp = RF.Background;
  var useReactFlow = RF.useReactFlow;

  // ===== Constants =====
  var ALL_ROLES = [
    { value: "admin", label: "管理员" },
    { value: "purchase", label: "采购" },
    { value: "asset_admin", label: "资产管理员" },
    { value: "it_engineer", label: "IT工程师" },
    { value: "scoped_it_engineer", label: "二级部门IT工程师" },
    { value: "finance", label: "财务" },
    { value: "employee", label: "员工" },
  ];

  var ROLE_COLORS = {
    admin: { bg: "#fef2f2", text: "#b91c1c", border: "#fecaca" },
    purchase: { bg: "#fffbeb", text: "#b45309", border: "#fde68a" },
    asset_admin: { bg: "#eff6ff", text: "#1d4ed8", border: "#bfdbfe" },
    it_engineer: { bg: "#ecfdf5", text: "#047857", border: "#a7f3d0" },
    scoped_it_engineer: { bg: "#f0fdfa", text: "#0f766e", border: "#99f6e4" },
    finance: { bg: "#f5f3ff", text: "#6d28d9", border: "#ddd6fe" },
    employee: { bg: "#f9fafb", text: "#374151", border: "#e5e7eb" },
  };

  var ROLE_HINTS = {
    employee: {
      next: ["it_engineer", "asset_admin"],
      label: "IT工程师 / 资产管理员",
    },
    purchase: {
      next: ["asset_admin", "finance"],
      label: "资产管理员 / 财务",
    },
    asset_admin: {
      next: ["it_engineer", "finance", "employee"],
      label: "IT工程师 / 财务 / 员工",
    },
    it_engineer: {
      next: ["asset_admin", "employee", "finance"],
      label: "资产管理员 / 员工 / 财务",
    },
    finance: {
      next: ["purchase", "asset_admin"],
      label: "采购 / 资产管理员",
    },
    admin: {
      next: ["asset_admin", "it_engineer"],
      label: "资产管理员 / IT工程师",
    },
  };

  var NODE_GAP_Y = 120;
  var CANVAS_X = 300;
  var ASSET_TYPE_LABELS = {
    it: "IT资产",
    general: "通用资产",
    admin: "行政资产",
    admin_consumable: "行政耗材",
    intangible: "无形资产",
  };

  function getTemplateKey(tpl) {
    if (!tpl) return "";
    return (tpl.asset_type || "it") + "::" + (tpl.business_type || "");
  }

  function getAssetTypeLabel(assetType) {
    assetType = assetType || "it";
    return ASSET_TYPE_LABELS[assetType] || assetType;
  }

  function applyServerRoleLabels(labels) {
    if (!labels) return;
    ALL_ROLES = ALL_ROLES.map(function (role) {
      var label = labels[role.value];
      if (label && String(label).trim()) {
        return Object.assign({}, role, { label: String(label).trim() });
      }
      return role;
    });
  }

  function getRoleLabel(role) {
    for (var i = 0; i < ALL_ROLES.length; i++) {
      if (ALL_ROLES[i].value === role) return ALL_ROLES[i].label;
    }
    return role;
  }

  // 格式化「可处理人」展示：把候选列表 / 加载中 / 加载失败 / 空 渲染为一行字符串
  function formatCandidates(value, role) {
    if (value === "loading") return "加载中…";
    if (value === "error") return "加载失败";
    if (!value || !value.length) {
      return role === "employee" ? "无" : "暂无该角色成员";
    }
    var names = value.map(function (u) { return u.real_name || u.username || ""; }).filter(function (n) { return !!n; });
    if (!names.length) return "暂无该角色成员";
    return names.join(" / ");
  }

  function getRoleColor(role) {
    return ROLE_COLORS[role] || ROLE_COLORS.employee;
  }

  // ===== Data conversion =====
  function stepsToFlow(steps) {
    if (!steps || !steps.length) return { nodes: [], edges: [] };
    var nodes = [];
    var edges = [];
    for (var i = 0; i < steps.length; i++) {
      nodes.push({
        id: "step-" + steps[i].step_no,
        type: "workflowStep",
        position: { x: CANVAS_X, y: i * NODE_GAP_Y },
        data: {
          stepNo: steps[i].step_no,
          role: steps[i].role || "employee",
          name: steps[i].name || "",
        },
        draggable: false,
      });
      if (i > 0) {
        edges.push({
          id: "e-" + steps[i - 1].step_no + "-" + steps[i].step_no,
          source: "step-" + steps[i - 1].step_no,
          target: "step-" + steps[i].step_no,
          type: "smoothstep",
          style: { stroke: "#94a3b8", strokeWidth: 2 },
        });
      }
    }
    return { nodes: nodes, edges: edges };
  }

  function nodesToSteps(nodes) {
    if (!nodes || !nodes.length) return [];
    var sorted = nodes.slice().sort(function (a, b) {
      return a.position.y - b.position.y;
    });
    var steps = [];
    for (var i = 0; i < sorted.length; i++) {
      steps.push({
        step_no: i + 1,
        role: sorted[i].data.role,
        name: sorted[i].data.name,
      });
    }
    return steps;
  }

  function relayout(nodes) {
    var sorted = nodes.slice().sort(function (a, b) {
      return a.position.y - b.position.y;
    });
    var result = [];
    var edges = [];
    for (var i = 0; i < sorted.length; i++) {
      result.push({
        id: "step-" + (i + 1),
        type: "workflowStep",
        position: { x: CANVAS_X, y: i * NODE_GAP_Y },
        data: {
          stepNo: i + 1,
          role: sorted[i].data.role,
          name: sorted[i].data.name,
        },
        draggable: false,
      });
      if (i > 0) {
        edges.push({
          id: "e-" + i + "-" + (i + 1),
          source: "step-" + i,
          target: "step-" + (i + 1),
          type: "smoothstep",
          style: { stroke: "#94a3b8", strokeWidth: 2 },
        });
      }
    }
    return { nodes: result, edges: edges };
  }

  // ===== Editor Context (for node actions) =====
  var EditorActions = createContext(null);

  // ===== Simulation State Context =====
  var SimStateContext = createContext(null);

  // ===== Custom Node: WorkflowStepNode =====
  function WorkflowStepNode(props) {
    var data = props.data || {};
    var selected = props.selected;
    var ctx = useContext(EditorActions);
    var sim = useContext(SimStateContext);
    var colors = getRoleColor(data.role);

    function handleAdd(e) {
      e.stopPropagation();
      if (ctx && ctx.onAddAfter) ctx.onAddAfter(data.stepNo);
    }

    function handleDelete(e) {
      e.stopPropagation();
      if (ctx && ctx.onDelete) ctx.onDelete(data.stepNo);
    }

    // Determine simulation state for this node
    var simClass = "";
    var simBadge = null;
    if (sim && sim.active && !sim.editing) {
      var stepNo = data.stepNo;
      var isDone = sim.completedSteps.indexOf(stepNo) !== -1;
      var isCurrent = sim.currentStep === stepNo && sim.status === "running";
      var isRejected = sim.rejectedStep === stepNo;
      var isComplete = sim.status === "completed" || sim.status === "all_done";

      if (isRejected) {
        simClass = " wf-node--sim-rejected";
        simBadge = h("span", { className: "wf-node__badge wf-node__badge--rejected" }, "\u2717 \u5df2\u62d2\u7edd");
      } else if (isDone) {
        simClass = " wf-node--sim-done";
        simBadge = h("span", { className: "wf-node__badge wf-node__badge--done" }, "\u2713 \u5df2\u901a\u8fc7");
      } else if (isCurrent) {
        simClass = " wf-node--sim-current";
        simBadge = h("span", { className: "wf-node__badge wf-node__badge--current" }, "\u25cf \u5f53\u524d");
      } else if (isComplete) {
        simClass = " wf-node--sim-complete";
      } else {
        simClass = " wf-node--sim-pending";
      }
    }

    return h(
      "div",
      {
        className: "wf-node" + (selected ? " wf-node--selected" : "") + simClass,
      },
      // Target handle (top)
      data.stepNo > 1
        ? h(HandleComp, {
            type: "target",
            position: RFPosition.Top,
            style: {
              background: "#cbd5e1",
              width: 8,
              height: 8,
              border: "none",
            },
          })
        : null,
      // Content
      h(
        "div",
        { className: "wf-node__body" },
        h(
          "div",
          { className: "wf-node__header" },
          h("span", { className: "wf-node__no" }, data.stepNo),
          h(
            "span",
            { className: "wf-node__name" },
            data.name || "\u672a\u547d\u540d\u6b65\u9aa4"
          ),
          simBadge,
          // Only show delete in non-sim mode
          (!sim || !sim.active || sim.editing)
            ? h(
                "button",
                {
                  className: "wf-node__del",
                  onClick: handleDelete,
                  title: "\u5220\u9664",
                },
                "\u00d7"
              )
            : null
        ),
        h(
          "div",
          {
            className: "wf-node__role",
            style: {
              background: colors.bg,
              color: colors.text,
              border: "1px solid " + colors.border,
            },
          },
          getRoleLabel(data.role)
        )
      ),
      // Add button - only in non-sim mode
      (!sim || !sim.active || sim.editing)
        ? h(
            "button",
            {
              className: "wf-node__add",
              onClick: handleAdd,
              title: "\u5728\u540e\u9762\u63d2\u5165\u6b65\u9aa4",
            },
            "+"
          )
        : null,
      // Source handle (bottom)
      h(HandleComp, {
        type: "source",
        position: RFPosition.Bottom,
        style: {
          background: "#cbd5e1",
          width: 8,
          height: 8,
          border: "none",
        },
      })
    );
  }

  // nodeTypes must be stable (defined outside render)
  var NODE_TYPES = { workflowStep: WorkflowStepNode };

  // ===== Component: SimStartModal (select user to start simulation) =====
  function SimStartModal(props) {
    var onClose = props.onClose;
    var onStart = props.onStart;
    var _filtered = useState([]);
    var filtered = _filtered[0];
    var setFiltered = _filtered[1];
    var _keyword = useState("");
    var keyword = _keyword[0];
    var setKeyword = _keyword[1];
    var _selected = useState(null);
    var selected = _selected[0];
    var setSelected = _selected[1];
    var _loading = useState(true);
    var loading = _loading[0];
    var setLoading = _loading[1];

    useEffect(function () {
      var cancelled = false;
      var timer = setTimeout(function () {
        var params = new URLSearchParams({
          page: "1",
          page_size: "20",
          status: "active",
        });
        var kw = keyword.trim();
        if (kw) params.set("keyword", kw);
        setLoading(true);
        fetchJSON("/api/users?" + params.toString())
          .then(function (res) {
            if (!res.data || res.data.code !== 0)
              throw new Error((res.data && res.data.message) || "\u52a0\u8f7d\u5931\u8d25");
            if (cancelled) return;
            var list = res.data.data || [];
            setFiltered(list);
          })
          .catch(function () {
            if (cancelled) return;
            setFiltered([]);
          })
          .finally(function () {
            if (!cancelled) setLoading(false);
          });
      }, keyword.trim() ? 250 : 0);
      return function () {
        cancelled = true;
        clearTimeout(timer);
      };
    }, [keyword]);

    return h(
      "div",
      { className: "wf-sim-overlay", onClick: function (e) { if (e.target === e.currentTarget) onClose(); } },
      h(
        "div",
        { className: "wf-sim-modal" },
        h(
          "div",
          { className: "wf-sim-modal__header" },
          h("span", { className: "wf-sim-modal__title" }, "\u6a21\u62df\u53d1\u8d77\u6d41\u7a0b"),
          h("button", { className: "wf-sim-modal__close", onClick: onClose }, "\u2715")
        ),
        h(
          "div",
          { className: "wf-sim-modal__body" },
          h("input", {
            className: "wf-sim-user-search",
            type: "text",
            placeholder: "\u641c\u7d22\u7528\u6237\u59d3\u540d\u3001\u8d26\u53f7\u6216\u90e8\u95e8...",
            value: keyword,
            onChange: function (e) { setKeyword(e.target.value); },
          }),
          loading
            ? h("div", { style: { textAlign: "center", padding: "24px", color: "#94a3b8", fontSize: "13px" } }, "\u52a0\u8f7d\u4e2d...")
            : filtered.length === 0
              ? h("div", { style: { textAlign: "center", padding: "24px", color: "#94a3b8", fontSize: "13px" } }, keyword ? "\u65e0\u5339\u914d\u7528\u6237" : "\u6682\u65e0\u7528\u6237")
              : h(
                  "div",
                  { className: "wf-sim-user-list" },
                  filtered.map(function (u) {
                    var isSelected = selected && selected.id === u.id;
                    var displayName = u.real_name || u.username || "-";
                    var deptName = u.department ? u.department.name : "";
                    var initial = displayName.charAt(0);
                    return h(
                      "div",
                      {
                        key: u.id,
                        className: "wf-sim-user-item" + (isSelected ? " wf-sim-user-item--selected" : ""),
                        onClick: function () { setSelected(u); },
                      },
                      h("div", { className: "wf-sim-user-avatar" }, initial),
                      h(
                        "div",
                        { className: "wf-sim-user-info" },
                        h("div", { className: "wf-sim-user-name" }, displayName),
                        h("div", { className: "wf-sim-user-dept" }, deptName || u.username || "")
                      ),
                      isSelected ? h("span", { style: { color: "#0ea5e9", fontSize: "16px", fontWeight: "bold" } }, "\u2713") : null
                    );
                  })
                )
        ),
        h(
          "div",
          { className: "wf-sim-modal__footer" },
          h("button", { className: "wf-btn wf-btn--outline", onClick: onClose }, "\u53d6\u6d88"),
          h(
            "button",
            {
              className: "wf-btn wf-btn--sim",
              disabled: !selected,
              onClick: function () { if (selected) onStart(selected); },
            },
            "\u5f00\u59cb\u6a21\u62df"
          )
        )
      )
    );
  }

  // ===== Component: SimControlBar =====
  function SimControlBar(props) {
    var sim = props.sim;
    var onApprove = props.onApprove;
    var onReject = props.onReject;
    var onStop = props.onStop;
    var nodes = props.nodes;

    if (!sim || !sim.active) return null;
    if (sim.status !== "running") return null;

    // Find current step info
    var currentStepNode = null;
    for (var i = 0; i < nodes.length; i++) {
      if (nodes[i].data.stepNo === sim.currentStep) {
        currentStepNode = nodes[i];
        break;
      }
    }
    if (!currentStepNode) return null;

    var data = currentStepNode.data;
    var totalSteps = nodes.length;
    var isLastStep = sim.currentStep >= totalSteps;

    return h(
      "div",
      { className: "wf-sim-bar" },
      h(
        "div",
        { className: "wf-sim-progress" },
        nodes.map(function (n) {
          var idx = n.data.stepNo;
          var isDone = sim.completedSteps.indexOf(idx) !== -1;
          var isCurrent = sim.currentStep === idx;
          var dotClass = "wf-sim-progress__dot";
          if (isDone) dotClass += " wf-sim-progress__dot--done";
          else if (isCurrent) dotClass += " wf-sim-progress__dot--current";
          return h("span", { key: idx, className: dotClass });
        })
      ),
      h(
        "div",
        { className: "wf-sim-bar__info" },
        h("div", { className: "wf-sim-bar__step" }, "\u6b65\u9aa4 " + data.stepNo + "/" + totalSteps + ": " + (data.name || "\u672a\u547d\u540d")),
        h("div", { className: "wf-sim-bar__detail" }, "\u5904\u7406\u89d2\u8272: " + getRoleLabel(data.role) + (sim.initiator ? " | \u53d1\u8d77\u4eba: " + (sim.initiator.real_name || sim.initiator.username) : "") + " | \u53ef\u5904\u7406\u4eba: " + formatCandidates(sim.stepCandidates && sim.stepCandidates[data.stepNo], data.role))
      ),
      h(
        "div",
        { className: "wf-sim-bar__actions" },
        h("button", { className: "wf-btn wf-btn--danger", onClick: onReject }, "\u62d2\u7edd"),
        h("button", { className: "wf-btn wf-btn--success", onClick: onApprove }, isLastStep ? "\u5b8c\u6210" : "\u901a\u8fc7"),
        h("button", { className: "wf-btn wf-btn--outline", onClick: onStop }, "\u7ed3\u675f")
      )
    );
  }

  // ===== Component: SimResultBanner =====
  function SimResultBanner(props) {
    var sim = props.sim;
    var onStop = props.onStop;
    var nodes = props.nodes;

    if (!sim || !sim.active) return null;
    if (sim.status === "running") return null;

    var isCompleted = sim.status === "completed" || sim.status === "all_done";
    var cls = isCompleted ? "wf-sim-result wf-sim-result--completed" : "wf-sim-result wf-sim-result--rejected";

    // \u627e\u5230\u88ab\u62d2\u6b65\u9aa4\u7684\u89d2\u8272\u4e0e\u8282\u70b9\uff08\u7528\u4e8e\u62fc\u63a5\u300c\u8be5\u6b65\u53ef\u5904\u7406\u4eba\u300d\uff09
    var rejectedRole = "";
    var rejectedStepNo = sim.rejectedStep;
    if (!isCompleted && nodes && nodes.length && rejectedStepNo) {
      for (var i = 0; i < nodes.length; i++) {
        if (nodes[i].data && nodes[i].data.stepNo === rejectedStepNo) {
          rejectedRole = nodes[i].data.role || "";
          break;
        }
      }
    }
    var rejectedCandidates = (sim.stepCandidates && sim.stepCandidates[rejectedStepNo]) || null;

    var msg;
    if (isCompleted) {
      msg = "\u6a21\u62df\u5b8c\u6210: \u6d41\u7a0b\u5df2\u987a\u5229\u8d70\u5b8c\u6240\u6709\u6b65\u9aa4";
    } else {
      msg = "\u6a21\u62df\u7ed3\u675f: \u6d41\u7a0b\u5728\u6b65\u9aa4 " + rejectedStepNo + " \u88ab\u62d2\u7edd\uff0c\u8be5\u6b65\u53ef\u5904\u7406\u4eba: " + formatCandidates(rejectedCandidates, rejectedRole);
    }

    return h(
      "div",
      { className: cls },
      h("span", null, msg),
      h(
        "button",
        {
          className: "wf-btn wf-btn--outline",
          style: { marginLeft: "16px", padding: "4px 12px", fontSize: "12px" },
          onClick: onStop,
        },
        "\u5173\u95ed\u6a21\u62df"
      )
    );
  }

  // ===== Component: RoleSelector =====
  function RoleSelector(props) {
    var value = props.value;
    var onChange = props.onChange;
    var _open = useState(false);
    var open = _open[0];
    var setOpen = _open[1];
    var ref = useRef(null);

    useEffect(function () {
      function handleClickOutside(e) {
        if (ref.current && !ref.current.contains(e.target)) {
          setOpen(false);
        }
      }
      document.addEventListener("mousedown", handleClickOutside);
      return function () {
        document.removeEventListener("mousedown", handleClickOutside);
      };
    }, []);

    var currentColor = getRoleColor(value);
    var currentLabel = getRoleLabel(value);

    return h(
      "div",
      { className: "wf-role-select", ref: ref },
      h(
        "button",
        {
          className: "wf-role-select__trigger",
          onClick: function () {
            setOpen(!open);
          },
          style: {
            background: currentColor.bg,
            color: currentColor.text,
            border: "1px solid " + currentColor.border,
          },
        },
        h("span", null, currentLabel),
        h("span", { className: "wf-role-select__arrow" }, open ? "\u25b2" : "\u25bc")
      ),
      open
        ? h(
            "div",
            { className: "wf-role-select__dropdown" },
            ALL_ROLES.map(function (role) {
              var c = getRoleColor(role.value);
              var isActive = role.value === value;
              return h(
                "button",
                {
                  key: role.value,
                  className:
                    "wf-role-select__option" +
                    (isActive ? " wf-role-select__option--active" : ""),
                  style: {
                    background: isActive ? c.bg : undefined,
                    color: isActive ? c.text : undefined,
                  },
                  onClick: function () {
                    onChange(role.value);
                    setOpen(false);
                  },
                },
                h(
                  "span",
                  {
                    className: "wf-role-select__dot",
                    style: { background: c.text },
                  }
                ),
                role.label
              );
            })
          )
        : null
    );
  }

  // ===== Component: NodeEditPanel =====
  function NodeEditPanel(props) {
    var node = props.node;
    var onUpdate = props.onUpdate;
    var onDelete = props.onDelete;
    var onClose = props.onClose;
    var onSuggest = props.onSuggest;

    if (!node) return null;
    var data = node.data || {};
    var hint = ROLE_HINTS[data.role];

    return h(
      "div",
      { className: "wf-edit-panel" },
      h(
        "div",
        { className: "wf-edit-panel__header" },
        h("span", { className: "wf-edit-panel__title" }, "\u7f16\u8f91\u6b65\u9aa4 " + data.stepNo),
        h(
          "button",
          { className: "wf-edit-panel__close", onClick: onClose },
          "\u2715"
        )
      ),
      h(
        "div",
        { className: "wf-edit-panel__body" },
        // Step name
        h("label", { className: "wf-edit-label" }, "\u6b65\u9aa4\u540d\u79f0"),
        h("input", {
          className: "wf-edit-input",
          type: "text",
          value: data.name || "",
          placeholder: "\u8f93\u5165\u6b65\u9aa4\u540d\u79f0",
          onChange: function (e) {
            onUpdate({ name: e.target.value });
          },
        }),
        // Role selector
        h("label", { className: "wf-edit-label" }, "\u5904\u7406\u89d2\u8272"),
        h(RoleSelector, {
          value: data.role,
          onChange: function (role) {
            onUpdate({ role: role });
          },
        }),
        // Hint
        hint
          ? h(
              "div",
              { className: "wf-edit-hint" },
              h(
                "div",
                { className: "wf-edit-hint__title" },
                "\u63a8\u8350\u4e0b\u4e00\u6b65:"
              ),
              h(
                "div",
                { className: "wf-edit-hint__tags" },
                hint.next.map(function (role) {
                  var c = getRoleColor(role);
                  return h(
                    "button",
                    {
                      key: role,
                      className: "wf-edit-hint__tag",
                      style: {
                        background: c.bg,
                        color: c.text,
                        border: "1px solid " + c.border,
                      },
                      onClick: function () {
                        onSuggest(data.stepNo, role);
                      },
                    },
                    "+ " + getRoleLabel(role)
                  );
                })
              )
            )
          : null,
        // Delete
        h(
          "button",
          {
            className: "wf-edit-delete",
            onClick: function () {
              onDelete(data.stepNo);
            },
          },
          "\u5220\u9664\u6b64\u6b65\u9aa4"
        )
      )
    );
  }

  // ===== Component: TemplateSidebar =====
  function TemplateSidebar(props) {
    var templates = props.templates;
    var current = props.current;
    var onSelect = props.onSelect;
    var onSimulate = props.onSimulate;

    return h(
      "div",
      { className: "wf-sidebar" },
      h(
        "div",
        { className: "wf-sidebar__header" },
        h("span", { className: "wf-sidebar__title" }, "\u6d41\u7a0b\u5217\u8868"),
        h(
          "button",
          {
            className: "wf-sidebar__refresh",
            onClick: props.onRefresh,
            title: "\u5237\u65b0",
          },
          "\u21bb"
        )
      ),
      h(
        "div",
        { className: "wf-sidebar__list" },
        templates.length === 0
          ? h("div", { className: "wf-sidebar__empty" }, "\u6682\u65e0\u6d41\u7a0b\u6a21\u677f")
          : templates.map(function (tpl) {
              var active =
                current && getTemplateKey(current) === getTemplateKey(tpl);
              return h(
                "div",
                {
                  key: getTemplateKey(tpl),
                  className: "wf-sidebar__item" +
                    (active ? " wf-sidebar__item--active" : ""),
                  style: { display: "block" },
                },
                h(
                  "div",
                  {
                    onClick: function () { onSelect(tpl); },
                    style: { cursor: "pointer" },
                  },
                  h(
                    "div",
                    { className: "wf-sidebar__item-name" },
                    tpl.name || tpl.business_type
                  ),
                  h(
                    "div",
                    { className: "wf-sidebar__item-meta" },
                    h(
                      "span",
                      { className: "wf-sidebar__item-bt" },
                      getAssetTypeLabel(tpl.asset_type) + " · " + tpl.business_type
                    ),
                    h(
                      "span",
                      {
                        className:
                          "wf-sidebar__item-status" +
                          (tpl.enabled
                            ? " wf-sidebar__item-status--on"
                            : ""),
                      },
                      tpl.enabled ? "\u542f\u7528" : "\u505c\u7528"
                    )
                  )
                ),
                // Simulate button
                tpl.steps && tpl.steps.length > 0
                  ? h(
                      "button",
                      {
                        className: "wf-sidebar__sim-btn",
                        onClick: function (e) {
                          e.stopPropagation();
                          onSimulate(tpl);
                        },
                        title: "\u6a21\u62df\u6b64\u6d41\u7a0b",
                      },
                      "\u25b6 \u6a21\u62df"
                    )
                  : null
              );
            })
      )
    );
  }

  // ===== Component: FlowCanvas (uses useReactFlow hook) =====
  function FlowCanvas(props) {
    var rf = useReactFlow();

    // Fit view when template changes
    useEffect(
      function () {
        setTimeout(function () {
          rf.fitView({ padding: 0.3, duration: 300 });
        }, 100);
      },
      [props.templateId]
    );

    function onNodeClick(_event, node) {
      props.onSelectNode(node);
    }

    function onPaneClick() {
      props.onSelectNode(null);
    }

    return h(
      "div",
      { className: "wf-canvas" },
      h(
        ReactFlowComp,
        {
          nodes: props.nodes,
          edges: props.edges,
          nodeTypes: NODE_TYPES,
          onNodeClick: onNodeClick,
          onPaneClick: onPaneClick,
          fitView: true,
          fitViewOptions: { padding: 0.3 },
          proOptions: { hideAttribution: true },
          minZoom: 0.3,
          maxZoom: 1.5,
          nodesDraggable: false,
          nodesConnectable: false,
          elementsSelectable: true,
          selectNodesOnDrag: false,
        },
        null
      ),
      h(ControlsComp, {
        showInteractive: false,
        position: "bottom-left",
      }),
      h(BackgroundComp, {
        variant: "dots",
        gap: 20,
        size: 1,
        color: "#e2e8f0",
      })
    );
  }

  // ===== Main Component: WorkflowEditor =====
  function WorkflowEditor() {
    var _templates = useState([]);
    var templates = _templates[0];
    var setTemplates = _templates[1];

    var _current = useState(null);
    var current = _current[0];
    var setCurrent = _current[1];

    var _nodes = useState([]);
    var nodes = _nodes[0];
    var setNodes = _nodes[1];

    var _edges = useState([]);
    var edges = _edges[0];
    var setEdges = _edges[1];

    var _selected = useState(null);
    var selected = _selected[0];
    var setSelected = _selected[1];

    var _name = useState("");
    var name = _name[0];
    var setName = _name[1];

    var _enabled = useState(true);
    var enabled = _enabled[0];
    var setEnabled = _enabled[1];

    var _saving = useState(false);
    var saving = _saving[0];
    var setSaving = _saving[1];

    var _toast = useState(null);
    var toast = _toast[0];
    var setToast = _toast[1];

    // Simulation state
    var _simShowStart = useState(false);
    var simShowStart = _simShowStart[0];
    var setSimShowStart = _simShowStart[1];

    var _simActive = useState(false);
    var simActive = _simActive[0];
    var setSimActive = _simActive[1];

    var _simCurrentStep = useState(1);
    var simCurrentStep = _simCurrentStep[0];
    var setSimCurrentStep = _simCurrentStep[1];

    var _simCompletedSteps = useState([]);
    var simCompletedSteps = _simCompletedSteps[0];
    var setSimCompletedSteps = _simCompletedSteps[1];

    var _simRejectedStep = useState(null);
    var simRejectedStep = _simRejectedStep[0];
    var setSimRejectedStep = _simRejectedStep[1];

    var _simStatus = useState(""); // "" | "running" | "completed" | "rejected" | "all_done"
    var simStatus = _simStatus[0];
    var setSimStatus = _simStatus[1];

    var _simInitiator = useState(null);
    var simInitiator = _simInitiator[0];
    var setSimInitiator = _simInitiator[1];

    // 各步骤的「可处理人」候选：{ [stepNo]: [{id, real_name, username}, ...] }
    var _simStepCandidates = useState({});
    var simStepCandidates = _simStepCandidates[0];
    var setSimStepCandidates = _simStepCandidates[1];

    // 预取令牌：每次 startSimulation / stopSim 自增，使在途的过期 prefetch 结果被丢弃
    var simPrefetchToken = useRef(0);

    // Show toast notification
    function showToast(type, msg) {
      setToast({ type: type, msg: msg });
      setTimeout(function () {
        setToast(null);
      }, 3000);
    }

    // Load templates
    function loadTemplates() {
      Promise.all([
        fetchJSON("/admin/api/workflow-templates"),
        fetchJSON("/api/role-labels").catch(function () { return null; }),
      ])
        .then(function (results) {
          var res = results[0];
          var labelsRes = results[1];
          if (labelsRes && labelsRes.data && labelsRes.data.code === 0) {
            applyServerRoleLabels(labelsRes.data.data || {});
          }
          if (!res.data || res.data.code !== 0)
            throw new Error((res.data && res.data.message) || "\u52a0\u8f7d\u5931\u8d25");
          var list = res.data.data || [];
          setTemplates(list);
          // Auto-select
          if (list.length > 0) {
            var key = current ? getTemplateKey(current) : getTemplateKey(list[0]);
            selectTemplate(key, list);
          }
        })
        .catch(function (err) {
          showToast("error", err.message || "\u52a0\u8f7d\u5931\u8d25");
        });
    }

    // Select template
    function selectTemplate(target, list) {
      var tpls = list || templates;
      var tpl = null;
      var key = typeof target === "string" ? target : getTemplateKey(target);
      for (var i = 0; i < tpls.length; i++) {
        if (getTemplateKey(tpls[i]) === key) {
          tpl = tpls[i];
          break;
        }
      }
      if (!tpl) return;
      setCurrent(tpl);
      setName(tpl.name || "");
      setEnabled(tpl.enabled !== false);
      setSelected(null);
      var flow = stepsToFlow(tpl.steps || []);
      setNodes(flow.nodes);
      setEdges(flow.edges);
    }

    // Add node after stepNo
    function addNodeAfter(stepNo) {
      var sorted = nodes.slice().sort(function (a, b) {
        return a.position.y - b.position.y;
      });
      // Insert new node after stepNo
      var insertIdx = -1;
      for (var i = 0; i < sorted.length; i++) {
        if (sorted[i].data.stepNo === stepNo) {
          insertIdx = i;
          break;
        }
      }
      if (insertIdx === -1) return;

      var newNode = {
        id: "step-new-" + Date.now(),
        type: "workflowStep",
        position: { x: CANVAS_X, y: 0 },
        data: { stepNo: 0, role: "employee", name: "" },
        draggable: false,
      };
      sorted.splice(insertIdx + 1, 0, newNode);

      var result = relayout(sorted);
      setNodes(result.nodes);
      setEdges(result.edges);
    }

    // Delete node by stepNo
    function deleteNode(stepNo) {
      if (nodes.length <= 1) {
        showToast("error", "\u81f3\u5c11\u4fdd\u7559\u4e00\u4e2a\u6b65\u9aa4");
        return;
      }
      var filtered = nodes.filter(function (n) {
        return n.data.stepNo !== stepNo;
      });
      var result = relayout(filtered);
      setNodes(result.nodes);
      setEdges(result.edges);
      if (selected && selected.data.stepNo === stepNo) {
        setSelected(null);
      }
    }

    // Update node data
    function updateNodeData(stepNo, patch) {
      var newNodes = nodes.map(function (n) {
        if (n.data.stepNo !== stepNo) return n;
        return Object.assign({}, n, {
          data: Object.assign({}, n.data, patch),
        });
      });
      setNodes(newNodes);
      // Also update selected
      if (selected && selected.data.stepNo === stepNo) {
        setSelected(
          Object.assign({}, selected, {
            data: Object.assign({}, selected.data, patch),
          })
        );
      }
    }

    // Suggest and add next node
    function suggestNode(afterStepNo, role) {
      var sorted = nodes.slice().sort(function (a, b) {
        return a.position.y - b.position.y;
      });
      var insertIdx = -1;
      for (var i = 0; i < sorted.length; i++) {
        if (sorted[i].data.stepNo === afterStepNo) {
          insertIdx = i;
          break;
        }
      }
      if (insertIdx === -1) return;

      var newNode = {
        id: "step-new-" + Date.now(),
        type: "workflowStep",
        position: { x: CANVAS_X, y: 0 },
        data: { stepNo: 0, role: role, name: getRoleLabel(role) + "\u5904\u7406" },
        draggable: false,
      };
      sorted.splice(insertIdx + 1, 0, newNode);

      var result = relayout(sorted);
      setNodes(result.nodes);
      setEdges(result.edges);
      showToast("success", "\u5df2\u63d2\u5165: " + getRoleLabel(role));
    }

    // Save
    function save() {
      if (!current) return;
      var steps = nodesToSteps(nodes);
      // Validate
      for (var i = 0; i < steps.length; i++) {
        if (!steps[i].name || !steps[i].name.trim()) {
          showToast("error", "\u6b65\u9aa4 " + (i + 1) + " \u540d\u79f0\u4e0d\u80fd\u4e3a\u7a7a");
          return;
        }
      }
      setSaving(true);
      fetchJSON(
        "/admin/api/workflow-templates/" +
          encodeURIComponent(current.business_type) +
          "?asset_type=" +
          encodeURIComponent(current.asset_type || "it"),
        {
          method: "PUT",
          body: JSON.stringify({ name: name, enabled: enabled, steps: steps }),
        }
      )
        .then(function (res) {
          if (!res.data || res.data.code !== 0)
            throw new Error((res.data && res.data.message) || "\u4fdd\u5b58\u5931\u8d25");
          showToast("success", "\u4fdd\u5b58\u6210\u529f");
          loadTemplates();
        })
        .catch(function (err) {
          showToast("error", err.message || "\u4fdd\u5b58\u5931\u8d25");
        })
        .finally(function () {
          setSaving(false);
        });
    }

    // Start simulation
    function startSimulation(user) {
      if (!current || !nodes.length) {
        showToast("error", "\u8bf7\u5148\u9009\u62e9\u4e00\u4e2a\u6d41\u7a0b\u6a21\u677f");
        return;
      }
      setSimInitiator(user);
      setSimActive(true);
      setSimCurrentStep(1);
      setSimCompletedSteps([]);
      setSimRejectedStep(null);
      setSimStatus("running");
      setSimShowStart(false);
      setSelected(null);

      // \u81ea\u589e\u9884\u53d6\u4ee4\u724c\uff1a\u8ba9\u4efb\u4f55\u5728\u9014\u7684\u65e7\u8f6e\u6b21 prefetch \u5728\u5b8c\u6210\u65f6\u56e0 token \u4e0d\u5339\u914d\u800c\u4e22\u5f03\u7ed3\u679c
      simPrefetchToken.current = (simPrefetchToken.current || 0) + 1;

      // \u9884\u53d6\u6bcf\u4e2a\u6b65\u9aa4\u5bf9\u5e94\u7684\u300c\u53ef\u5904\u7406\u4eba\u300d\uff1a\u90e8\u95e8\u89d2\u8272\u8c03\u63a5\u53e3\u62c9\u53d6\u8be5\u89d2\u8272\u5168\u90e8\u5728\u804c\u6210\u5458\uff1b
      // employee \u89d2\u8272\u76f4\u63a5\u628a\u53d1\u8d77\u4eba\u4f5c\u4e3a\u5355\u4e00\u5019\u9009\u4eba\u3002
      prefetchSimStepCandidates(user);

      showToast("success", "\u6a21\u62df\u5f00\u59cb: " + (user.real_name || user.username) + " \u53d1\u8d77\u6d41\u7a0b");
    }

    // \u9884\u53d6\u6240\u6709\u6b65\u9aa4\u7684\u53ef\u5904\u7406\u4eba\u5019\u9009\u4eba
    function prefetchSimStepCandidates(user) {
      // \u6355\u83b7\u672c\u8f6e token\uff1a\u82e5\u7528\u6237\u4e2d\u9014 stop / \u91cd\u65b0 start\uff0csimPrefetchToken.current \u4f1a\u53d8\u5316\uff0c
      // \u672c\u8f6e\u5b8c\u6210\u65f6\u6821\u9a8c\u4e0d\u901a\u8fc7\u5373\u4e22\u5f03\u7ed3\u679c\uff0c\u907f\u514d\u8986\u76d6\u65b0\u4e00\u8f6e\u72b6\u6001\u3002
      var myToken = simPrefetchToken.current;

      var steps = (current && current.steps) || [];
      // \u6536\u96c6\u672c\u6b21\u6a21\u62df\u6d89\u53ca\u7684\u6240\u6709\u300c\u90e8\u95e8\u89d2\u8272\u300d\u5e76\u53bb\u91cd
      var deptRoles = {};
      var stepRoles = steps.map(function (s) { return s && s.role ? s.role : "employee"; });
      for (var i = 0; i < stepRoles.length; i++) {
        var r = stepRoles[i];
        if (r && r !== "employee" && !deptRoles[r]) deptRoles[r] = true;
      }
      var roles = Object.keys(deptRoles);

      // \u5148\u7528\u5f53\u524d steps \u6570\u636e\u5efa\u7acb\u5360\u4f4d { stepNo: "loading" }
      // \u6ce8\u610f\uff1a\u6d88\u8d39\u4fa7 SimControlBar / SimResultBanner \u7528 data.stepNo\uff08\u9a7c\u5cf0\uff09\u53d6\u5019\u9009\u4eba\uff0c
      // \u540e\u7aef\u539f\u59cb steps[i].step_no \u662f\u4e0b\u5212\u7ebf\uff0c\u5b58 map \u65f6\u8f6c\u9a7c\u5cf0\u4fdd\u6301\u952e\u4e00\u81f4
      var placeholder = {};
      for (var k = 0; k < steps.length; k++) {
        placeholder[steps[k].step_no] = "loading";
      }
      // \u5360\u4f4d set \u4e5f\u8981\u6821\u9a8c\uff1a\u907f\u514d stop \u4e4b\u540e\u53c8\u88ab\u672c\u8f6e\u7684 placeholder \u8986\u76d6\u56de "loading"
      if (simPrefetchToken.current !== myToken) return;
      setSimStepCandidates(placeholder);

      // employee \u6b65\u9aa4\uff1a\u76f4\u63a5\u653e\u53d1\u8d77\u4eba\u4f5c\u4e3a\u5019\u9009\u4eba
      var next = {};
      for (var m = 0; m < steps.length; m++) {
        if (stepRoles[m] === "employee") {
          next[steps[m].step_no] = [{
            id: user.id,
            real_name: user.real_name || "",
            username: user.username || "",
          }];
        }
      }

      // \u5e76\u53d1\u62c9\u53d6\u6bcf\u4e2a\u90e8\u95e8\u89d2\u8272\u7684\u6210\u5458
      var fetches = roles.map(function (role) {
        return fetchJSON("/admin/api/workflow-role-users?role=" + encodeURIComponent(role))
          .then(function (res) {
            if (res && res.data && res.data.code === 0) {
              return { role: role, members: res.data.data || [] };
            }
            return { role: role, members: [], error: true };
          })
          .catch(function () {
            return { role: role, members: [], error: true };
          });
      });

      Promise.all(fetches).then(function (results) {
        // \u5df2\u8fc7\u671f\uff1a\u88ab stop / \u65b0\u4e00\u8f6e start \u53d6\u4ee3\uff0c\u7ed3\u679c\u76f4\u63a5\u4e22\u5f03
        if (simPrefetchToken.current !== myToken) return;
        // \u5408\u5e76\u5230 next
        for (var i = 0; i < results.length; i++) {
          var item = results[i];
          var members = item.error ? "error" : (item.members || []);
          for (var s = 0; s < steps.length; s++) {
            if (stepRoles[s] === item.role) {
              next[steps[s].step_no] = members;
            }
          }
        }
        setSimStepCandidates(next);
      });
    }

    // Approve current step
    function simApprove() {
      var newCompleted = simCompletedSteps.slice();
      newCompleted.push(simCurrentStep);
      var nextStep = simCurrentStep + 1;
      var totalSteps = nodes.length;

      if (nextStep > totalSteps) {
        // All steps done
        setSimCompletedSteps(newCompleted);
        setSimStatus("completed");
        showToast("success", "\u6a21\u62df\u5b8c\u6210: \u6d41\u7a0b\u5df2\u901a\u8fc7\u6240\u6709\u6b65\u9aa4");
      } else {
        setSimCompletedSteps(newCompleted);
        setSimCurrentStep(nextStep);
      }
    }

    // Reject current step
    function simReject() {
      setSimRejectedStep(simCurrentStep);
      setSimStatus("rejected");
      showToast("error", "\u6a21\u62df\u7ed3\u675f: \u6b65\u9aa4 " + simCurrentStep + " \u88ab\u62d2\u7edd");
    }

    // Stop simulation
    function stopSim() {
      // 自增预取令牌：让任何在途的 prefetch 完成时因 token 不匹配而丢弃结果，
      // 配合下面的 setSimStepCandidates({}) 防止竞态覆盖
      simPrefetchToken.current = (simPrefetchToken.current || 0) + 1;

      setSimActive(false);
      setSimCurrentStep(1);
      setSimCompletedSteps([]);
      setSimRejectedStep(null);
      setSimStatus("");
      setSimInitiator(null);
      setSimStepCandidates({});
      setSelected(null);
    }

    // EditorActions context value
    var editorCtx = {
      onAddAfter: addNodeAfter,
      onDelete: deleteNode,
    };

    // Initial load
    useEffect(function () {
      loadTemplates();
    }, []);

    // Toolbar
    var toolbar = h(
      "div",
      { className: "wf-toolbar" },
      h(
        "div",
        { className: "wf-toolbar__left" },
        h("span", { className: "wf-toolbar__label" }, "\u6d41\u7a0b\u540d\u79f0"),
        h("input", {
          className: "wf-toolbar__input",
          type: "text",
          value: name,
          onChange: function (e) {
            setName(e.target.value);
          },
          placeholder: "\u6d41\u7a0b\u540d\u79f0",
        }),
        h(
          "label",
          { className: "wf-toolbar__check" },
          h("input", {
            type: "checkbox",
            checked: enabled,
            onChange: function (e) {
              setEnabled(e.target.checked);
            },
          }),
          h("span", null, "\u542f\u7528")
        )
      ),
      h(
        "div",
        { className: "wf-toolbar__right" },
        toast
          ? h(
              "div",
              {
                className:
                  "wf-toast wf-toast--" + toast.type,
              },
              toast.msg
            )
          : null,
        h(
          "button",
          {
            className: "wf-btn wf-btn--primary",
            onClick: save,
            disabled: saving,
          },
          saving ? "\u4fdd\u5b58\u4e2d..." : "\u4fdd\u5b58"
        )
      )
    );

    // Simulation context value — editing always allowed
    var simState = {
      active: simActive,
      currentStep: simCurrentStep,
      completedSteps: simCompletedSteps,
      rejectedStep: simRejectedStep,
      status: simStatus,
      initiator: simInitiator,
      stepCandidates: simStepCandidates,
      editing: true,
    };

    // Handle simulate from sidebar
    function handleSimulateFromSidebar(tpl) {
      // Select the template first
      selectTemplate(tpl);
      // Then show user selection modal
      setSimShowStart(true);
    }

    // Main render
    return h(
      "div",
      { className: "wf-editor" },
      toolbar,
      h(
        "div",
        { className: "wf-editor__body" },
        h(TemplateSidebar, {
          templates: templates,
          current: current,
          onSelect: function (bt) {
            selectTemplate(bt);
          },
          onSimulate: handleSimulateFromSidebar,
          onRefresh: loadTemplates,
        }),
        h(
          EditorActions.Provider,
          { value: editorCtx },
          h(
            SimStateContext.Provider,
            { value: simState },
            h(
              ReactFlowProvider,
              null,
              h(
                "div",
                { style: { flex: 1, position: "relative", display: "flex", flexDirection: "column" } },
                h(FlowCanvas, {
                  nodes: nodes,
                  edges: edges,
                  templateId: current ? current.business_type : null,
                  onSelectNode: function (node) {
                    setSelected(node);
                  },
                }),
                h(SimControlBar, {
                  sim: simState,
                  onApprove: simApprove,
                  onReject: simReject,
                  onStop: stopSim,
                  nodes: nodes,
                }),
                h(SimResultBanner, {
                  sim: simState,
                  onStop: stopSim,
                  nodes: nodes,
                }),
              )
            )
          )
        ),
        h(NodeEditPanel, {
          node: selected,
          onUpdate: function (patch) {
            if (selected) updateNodeData(selected.data.stepNo, patch);
          },
          onDelete: deleteNode,
          onClose: function () {
            setSelected(null);
          },
          onSuggest: suggestNode,
        })
      ),
      simShowStart
        ? h(SimStartModal, {
            onClose: function () { setSimShowStart(false); },
            onStart: startSimulation,
          })
        : null
    );
  }

  // ===== Export =====
  window.initWorkflowEditor = function () {
    var root = document.getElementById("wf-editor-root");
    if (!root) return;
    var reactRoot = ReactDOM.createRoot(root);
    reactRoot.render(h(WorkflowEditor));
  };
})();
