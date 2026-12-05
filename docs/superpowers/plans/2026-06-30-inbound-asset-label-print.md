# 入库流程资产管理员接收后打印资产标签 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 采购入库流程（`purchase_entry`）中，资产管理员在第 2 步「资产接收」通过后，前端弹窗提示并提供「打印标签」按钮，点击跳转 `/print?tab=asset_label&ids=<逗号分隔>`，资产标签页自动加载并预览这批新资产的标签。

**Architecture:** 后端在第 2 步 approve 的成功响应 `data` 中显式透传 `created_asset_ids`（`[]string`，沿用现有精度安全约定）。前端通用表单提交函数 `initWorkflowForm` 增加 `onSuccess` 钩子；接收页 `initAssetReceivePage` 利用该钩子弹出「打印标签 / 返回待办」二选一弹窗。`app-print.js` 启动时解析 URL 的 `tab`、`ids` 参数，复用现有 `previewLabels(ids)` 直接预览。复用现有标签模板与 `/api/assets/labels` 能力，不新增表、不新增模板。

**Tech Stack:** Go 1.23 + Gin + GORM（后端）；原生 HTML + TailwindCSS + vanilla JS（前端）；`gofpdf` + `go-qrcode`（标签 PDF，已有）。

**Spec:** `docs/superpowers/specs/2026-06-30-inbound-asset-label-print-design.md`

---

## File Structure

| 文件 | 责任 | 改动类型 |
|------|------|---------|
| `internal/handler/workflow.go` | 新增 `buildPurchaseEntryStep2ResponseData` 纯函数；第 2 步 approve 响应改用它 | Modify + Add |
| `internal/handler/workflow_test.go` | 为上述纯函数加单元测试 | Add test |
| `web/static/js/app-workflow-entry.js` | `initWorkflowForm` 加 `onSuccess` 钩子；`initAssetReceivePage` 弹窗逻辑 | Modify |
| `web/static/js/app-print.js` | 启动时解析 URL `tab`/`ids`，自动预览 | Modify |

---

## Task 1: 后端第 2 步响应透传 created_asset_ids（TDD）

**Files:**
- Modify: `internal/handler/workflow.go`（新增 helper，并在 `HandleStep` 第 2 步 approve 分支 `workflow.go:6444` 处替换响应构造）
- Test: `internal/handler/workflow_test.go`

**背景事实（已核实）：**
- 第 2 步 approve 分支位于 `internal/handler/workflow.go:6408-6446`，`createdAssetIDs := toInt64Slice(workflow.FormData["created_asset_ids"])` 已在 `workflow.go:6414`。
- `workflow.FormData["created_asset_ids"]` 由 `createAssetFromWorkflowIdle` 在 `workflow.go:8133` 写入，类型为 `[]string`（`int64SliceToStringSlice` 转换，目的就是避免 Snowflake ID 超过 float64 精度）。
- 当前响应：`util.SuccessWithMessage(c, "资产已创建（闲置状态），等待IT分配", workflow)`（`workflow.go:6444`），`data` 即整个 workflow 对象。
- 响应封装：`util.SuccessWithMessage(c *gin.Context, message string, data interface{})`（`internal/util/response.go:56`），`data` 为 `interface{}`。
- 该 `return` 为第 2 步接收专用；前端 `initWorkflowForm` 仅用 `data.code` 判断成功（见 Task 2），不依赖 `data.data` 是 workflow 对象，故将 `data` 改为 `gin.H` 安全。

- [ ] **Step 1: 先核查无其他消费方依赖该响应 data 形态**

  Run: `grep -rn "资产已创建（闲置状态），等待IT分配" internal/ web/`
  Expected: 仅命中 `internal/handler/workflow.go:6444` 一处（响应构造点）。前端不应有按字符串匹配该消息来解析 `data.data` 为 workflow 的代码。

  再 Run: `grep -rn "created_asset_ids" web/`
  Expected: 无命中（前端目前未消费该字段）——确认本次新增前端消费不会与旧逻辑冲突。

- [ ] **Step 2: 写失败测试（纯函数，不依赖 DB）**

  在 `internal/handler/workflow_test.go` 末尾追加：

  ```go
  func TestBuildPurchaseEntryStep2ResponseData_TunnelsCreatedAssetIDs(t *testing.T) {
      wf := &model.WorkflowInstance{
          FormData: map[string]interface{}{
              "created_asset_ids": []string{"123456789012345678", "987654321098765432"},
          },
      }
      resp := buildPurchaseEntryStep2ResponseData(wf)

      ids, ok := resp["created_asset_ids"].([]string)
      if !ok {
          t.Fatalf("created_asset_ids 应为 []string 以避免 Snowflake ID 精度丢失，实际类型 %T", resp["created_asset_ids"])
      }
      if len(ids) != 2 || ids[0] != "123456789012345678" || ids[1] != "987654321098765432" {
          t.Fatalf("created_asset_ids 透传不正确: %#v", ids)
      }
      if resp["workflow"] != wf {
          t.Fatalf("workflow 应原样回传")
      }
  }

  func TestBuildPurchaseEntryStep2ResponseData_NoAssets(t *testing.T) {
      wf := &model.WorkflowInstance{FormData: map[string]interface{}{}}
      resp := buildPurchaseEntryStep2ResponseData(wf)
      ids, ok := resp["created_asset_ids"].([]string)
      if !ok || len(ids) != 0 {
          t.Fatalf("无资产时应为空 []string，实际 %#v", resp["created_asset_ids"])
      }
  }
  ```

- [ ] **Step 3: 运行测试，确认失败**

  Run: `go test ./internal/handler/ -run TestBuildPurchaseEntryStep2ResponseData -v`
  Expected: FAIL / 编译错误（`undefined: buildPurchaseEntryStep2ResponseData`）。

- [ ] **Step 4: 实现 helper 函数**

  在 `internal/handler/workflow.go` 中、`createAssetFromWorkflowIdle` 附近（例如 `workflow.go:7818` 该函数定义之后）新增：

  ```go
  // buildPurchaseEntryStep2ResponseData 构造采购入库第2步「资产接收」通过后的成功响应 data。
  // created_asset_ids 以 []string 透传，沿用 FormData 中已有的精度安全约定（避免 Snowflake ID 超 float64 精度），
  // 供前端弹窗「打印标签」按钮拼接 /print?ids= 使用。
  func buildPurchaseEntryStep2ResponseData(workflow *model.WorkflowInstance) gin.H {
      ids, _ := workflow.FormData["created_asset_ids"].([]string)
      if ids == nil {
          ids = []string{}
      }
      return gin.H{
          "workflow":          workflow,
          "created_asset_ids": ids,
      }
  }
  ```

- [ ] **Step 5: 在第 2 步 approve 分支替换响应构造**

  将 `internal/handler/workflow.go:6444`：

  ```go
      util.SuccessWithMessage(c, "资产已创建（闲置状态），等待IT分配", workflow)
  ```

  替换为：

  ```go
      util.SuccessWithMessage(c, "资产已创建（闲置状态），等待IT分配", buildPurchaseEntryStep2ResponseData(&workflow))
  ```

- [ ] **Step 6: 运行测试，确认通过**

  Run: `go test ./internal/handler/ -run TestBuildPurchaseEntryStep2ResponseData -v`
  Expected: PASS（两个用例均通过）。

- [ ] **Step 7: 编译并跑全量 handler 测试，确认无回归**

  Run: `go build ./... && go test ./internal/handler/ ./internal/util/`
  Expected: 编译通过；现有测试无回归。

- [ ] **Step 8: Commit**

  ```bash
  git add internal/handler/workflow.go internal/handler/workflow_test.go
  git commit -m "feat(workflow): 入库第2步接收响应透传created_asset_ids供前端打印标签"
  ```

---

## Task 2: 前端接收成功弹窗 + 打印标签按钮

**Files:**
- Modify: `web/static/js/app-workflow-entry.js`（`initWorkflowForm` 行 487-531；`initAssetReceivePage` 行 540-543 的 `initWorkflowForm` 调用）

**背景事实（已核实）：**
- `initWorkflowForm(formId, options)`（`app-workflow-entry.js:487`）返回 `submitForm`；成功分支在 `:504-513`，目前固定 `setTimeout(()=>window.location.href="/workflow/pending",1000)`。
- `initAssetReceivePage` 在 `:540-543` 调用 `initWorkflowForm("#receiveForm", {...})`；表单 submit 在 `:1123-1137` 调 `submitForm({action:"approve",...})`。
- 请求路径 `/api/workflow/${workflowId}/handle`（`:498`）；响应体 `{code, message, data}`，Task 1 后 `data.data.created_asset_ids` 为 `[]string`。
- 项目为多页应用，无前端测试框架；本任务以手动验证为准。

- [ ] **Step 1: 给 initWorkflowForm 增加 onSuccess 钩子**

  在 `web/static/js/app-workflow-entry.js` 的 `initWorkflowForm` 内，将成功分支（约 `:504-513`）改为：

  ```js
        const { data } = await fetchJSON(`/api/workflow/${workflowId}/handle`, {
          method: "POST",
          body: JSON.stringify(payload),
        });
        if (data && data.code === 0) {
          if (typeof options.onSuccess === "function") {
            const handled = options.onSuccess(data);
            if (handled === false) return; // 调用方自行处理后续（如弹窗），跳过默认跳转
          }
          if (successBox && successMessage) {
            successBox.textContent = successMessage;
            toggle(successBox, true);
          }
          if (redirect) {
            setTimeout(() => {
              window.location.href = "/workflow/pending";
            }, 1000);
          }
        } else {
  ```

  说明：`onSuccess(data)` 返回 `false` 时跳过默认「跳待办」；其余情况保持原行为（其他调用方未传 `onSuccess`，不受影响）。

- [ ] **Step 2: 定位项目现有弹窗/确认框组件**

  Run: `grep -nE "modal|Modal|dialog|Dialog|confirm|toast" web/static/js/app-workflow-entry.js web/static/js/main.js web/static/js/app-*.js | head -40`
  目的：优先复用项目既有弹窗组件实现二按钮弹窗，保持风格一致。若存在通用 `showModal`/`openModal`/`toast` 等，记下其调用方式；若无，则用 Step 3 的自包含实现。

- [ ] **Step 3: 新增接收成功弹窗函数**

  在 `app-workflow-entry.js` 中新增（若 Step 2 找到通用弹窗组件，则改用该组件渲染同样内容与按钮行为；否则用以下自包含实现）：

  ```js
  // 入库第2步接收成功后弹窗：提示已接收资产数，提供「打印标签」与「返回待办」。
  // ids 为 []string（后端透传，已避免 Snowflake ID 精度丢失）。
  function showAssetReceiveSuccessModal(ids) {
    const url = `/print?tab=asset_label&ids=${encodeURIComponent(ids.join(","))}`;
    const overlay = document.createElement("div");
    overlay.className = "fixed inset-0 bg-black/40 flex items-center justify-center z-[9999]";
    const box = document.createElement("div");
    box.className = "bg-white rounded-lg p-6 min-w-[320px] text-center";
    const msg = document.createElement("p");
    msg.className = "m-0 mb-4 text-gray-800";
    msg.textContent = `已接收 ${ids.length} 个资产，是否立即打印资产标签？`;
    const printBtn = document.createElement("button");
    printBtn.className = "mx-2 px-4 py-2 bg-blue-600 text-white rounded cursor-pointer";
    printBtn.textContent = "打印标签";
    printBtn.addEventListener("click", () => { window.location.href = url; });
    const backBtn = document.createElement("button");
    backBtn.className = "mx-2 px-4 py-2 bg-gray-500 text-white rounded cursor-pointer";
    backBtn.textContent = "返回待办";
    backBtn.addEventListener("click", () => { overlay.remove(); window.location.href = "/workflow/pending"; });
    box.appendChild(msg);
    box.appendChild(printBtn);
    box.appendChild(backBtn);
    overlay.appendChild(box);
    document.body.appendChild(overlay);
  }
  ```

  注：使用 Tailwind class（项目已用 Tailwind），与现有风格一致。

- [ ] **Step 4: 在 initAssetReceivePage 接入 onSuccess**

  将 `app-workflow-entry.js:540-543`：

  ```js
      const submitForm = initWorkflowForm("#receiveForm", {
        errorSelector: "#receiveError",
        submitSelector: "#receiveSubmit",
      });
  ```

  改为：

  ```js
      const submitForm = initWorkflowForm("#receiveForm", {
        errorSelector: "#receiveError",
        submitSelector: "#receiveSubmit",
        onSuccess: (data) => {
          const ids = (data && data.data && data.data.created_asset_ids) || [];
          if (Array.isArray(ids) && ids.length > 0) {
            showAssetReceiveSuccessModal(ids);
            return false; // 阻止默认跳待办，由弹窗按钮决定去向
          }
          // 未创建资产：维持原有提示 + 跳待办（不返回 false）
        },
      });
  ```

- [ ] **Step 5: 手动验证（前端无单测框架）**

  启动应用，以资产管理员账号进入一个 `purchase_entry` 第 2 步待办：
  - 提交「接收」→ 出现弹窗「已接收 N 个资产，是否立即打印资产标签？」，含「打印标签」「返回待办」两按钮。
  - 点「打印标签」→ 浏览器跳转至 `/print?tab=asset_label&ids=...`（Task 3 完成后此处会自动预览；Task 3 前可先核对 URL 正确）。
  - 点「返回待办」→ 跳 `/workflow/pending`。
  Expected: 弹窗与跳转 URL 符合预期，URL 中 ids 为逗号分隔的字符串。

- [ ] **Step 6: Commit**

  ```bash
  git add web/static/js/app-workflow-entry.js
  git commit -m "feat(workflow): 资产接收成功弹窗提供打印标签按钮跳转/print"
  ```

---

## Task 3: /print 页解析 URL 参数自动预览标签

**Files:**
- Modify: `web/static/js/app-print.js`（`initPrintPage` 末尾，约 `:219` `switchTab('label')` 之后）

**背景事实（已核实）：**
- `initPrintPage`（`app-print.js:4`）默认 `switchTab('label')`（`:219`）。
- `previewLabels(ids)`（`:734`）已存在，接收 id 数组，调 `GET /api/assets/labels?ids=id1,id2`，在 iframe 预览 PDF 并提供下载。**直接复用，不新建 UI。**
- 当前 `app-print.js` 不解析任何 URL 参数。

- [ ] **Step 1: 在 initPrintPage 末尾新增 URL 参数解析**

  在 `app-print.js` 的 `initPrintPage` 中 `switchTab('label');`（约 `:219`）之后，追加：

  ```js
      // 支持从 URL 直接预览指定资产标签：/print?tab=label&ids=1,2,3
      // 用于入库第2步接收成功后「打印标签」按钮跳入。
      try {
        const params = new URLSearchParams(window.location.search);
        const urlTab = params.get("tab");
        const urlIds = params.get("ids");
        if (urlTab === "label" && urlIds) {
          const ids = urlIds.split(",").map((s) => s.trim()).filter(Boolean);
          if (ids.length > 0) {
            switchTab("label");
            previewLabels(ids);
          }
        }
      } catch (e) {
        // 参数解析失败不影响页面默认可用性
      }
  ```

  说明：`previewLabels` 内部会清空 `labelState.selection` 并 `loadLabels(true)`，对直接预览无副作用；ids 由后端在本流程内生成，鉴权沿用 `/api/assets/labels` 现有访问控制。

- [ ] **Step 2: 手动验证**

  - 直接访问 `/print?tab=label&ids=<某个真实资产ID>` → 自动切换到资产标签 tab 并弹出标签预览 modal（iframe 显示 PDF，含下载链接）。
  - 访问 `/print`（无参数）→ 行为与改动前一致（默认 label tab，不自动预览）。
  - 访问 `/print?tab=label`（无 ids）→ 不自动预览，行为不变。
  Expected: 带 ids 时自动预览；无参数时无回归。

- [ ] **Step 3: Commit**

  ```bash
  git add web/static/js/app-print.js
  git commit -m "feat(print): 资产标签页支持URL带ids自动预览标签"
  ```

---

## Task 4: 端到端验证与收尾

**Files:** 无新文件（验证为主）

- [ ] **Step 1: 全量后端测试 + 编译**

  Run: `go build ./... && go test ./...`
  Expected: 编译通过，全部测试通过（含 Task 1 新增测试）。

- [ ] **Step 2: 端到端手动验证完整链路**

  启动应用，跑完整流程：
  1. 采购账号提交一个 `purchase_entry` 采购单（含至少 1 个资产项）。
  2. 切到资产管理员账号，进入第 2 步「资产接收」待办，填写接收信息并提交。
  3. 确认弹出「已接收 N 个资产」弹窗 → 点「打印标签」。
  4. 确认跳转 `/print?tab=asset_label&ids=...` 且自动预览这批资产的标签 PDF。
  5. 点「返回待办」分支另测一次 → 跳 `/workflow/pending`。
  6. 继续把该流程走完（IT 分配 / 报销 / 财务建卡），确认后续步骤不受本次改动影响。
  Expected: 全链路正常，标签 PDF 内容（资产编号/名称/二维码等）正确。

- [ ] **Step 3: 回归核对（只读）**

  Run: `git diff --stat main..HEAD`（或在 worktree 内 `git log --oneline -3`）
  Expected: 改动仅涉及 `workflow.go`、`workflow_test.go`、`app-workflow-entry.js`、`app-print.js` 四个文件，无多余改动。

- [ ] **Step 4: 最终 Commit（若 Step 3 有遗漏的收尾改动）**

  若 Step 1-2 期间产生额外修复：
  ```bash
  git add -A
  git commit -m "test(workflow): 补充入库接收打印标签端到端回归"
  ```
  若无额外改动，跳过本步。

---

## Self-Review

**Spec coverage（对照 spec 各节）：**
- 第 1 节「数据流」→ Task 1（后端透传）+ Task 2（前端弹窗/跳转）+ Task 3（/print 自动预览）。✓
- 第 2 节「后端改动」→ Task 1 Step 4-5（helper + 替换响应）。✓
- 第 3 节「前端改动 3.1 弹窗」→ Task 2 Step 1/3/4。✓
- 第 3 节「前端改动 3.2 /print 自动预览」→ Task 3。✓
- 第 4 节「标签模板复用」→ 无需改动，spec 已声明复用，plan 不触碰模板。✓
- 第 5 节「边界（空数组/多资产/权限/流程未走完）」→ Task 1 Step 2（空数组用例）+ Task 2 Step 4（空数组隐藏按钮）+ Task 4 Step 2（多资产与后续步骤回归）。✓
- 第 6 节「测试（单/多/0 资产）」→ Task 1 Step 2 两个用例 + Task 4 手动。✓

**Placeholder scan：** 无 TBD/TODO；弹窗组件已给自包含实现并说明「优先复用既有组件」。命令与预期输出齐全。✓

**Type consistency：** `created_asset_ids` 全链路为 `[]string`（后端 helper 返回 `[]string`、前端 `data.data.created_asset_ids` 当数组用、URL `join(",")`）；`previewLabels(ids)` 接收字符串数组与现有 `labelState.selection` 用法一致。`buildPurchaseEntryStep2ResponseData` 定义（Task 1 Step 4）与调用（Step 5）、测试（Step 2）签名一致。✓

**风险点（已在 Task 内前置核查）：** Task 1 Step 1 先 grep 确认无其他消费方依赖原响应 data 形态；Task 2 Step 2 先定位既有弹窗组件。✓
