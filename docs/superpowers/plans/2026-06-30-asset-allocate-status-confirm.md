# 资产分配状态确认 Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** 在 /assets 页面分配资产时，若选中的资产处于「待归还确认 / 待领用 / 在用」状态，提交分配前必须弹窗二次确认，并在后端对「待领用」资产记录一条取消领用流水，避免静默覆盖原领用人。

**Architecture:**
- 前端：在 `submitAssign()` 提交前遍历选中资产状态，对 `pending_return` / `pending_accept` / `in_use` 三种状态用现有 `window.modalConfirm` 弹窗确认并列出受影响资产编号；取消则中止提交。
- 后端：在 `Allocate` 与 `AllocateBatch` 的「强制回收」分支中新增 `pending_accept` 处理——覆盖原领用人前，参照现有 `in_use`/`pending_return` 流水，写一条 `FlowType=return` 的取消流水，让原领用记录有迹可循。

**Tech Stack:** Go（Gin handler + GORM）、原生 JS + HTML 模板（Tailwind）、`ITAssetFlow` 流水表。

---

## 背景 / 根因（systematic-debugging Phase 1 结论）

**现象：** /assets 分配资产时，选中已处于「归还(pending_return)」或「待领用(pending_accept)」甚至「在用(in_use)」状态的资产，仍可直接分配，无任何确认提示。

**根因：**
- 前端 `web/static/js/app-assets.js` 的 `submitAssign()`（约 2075-2143 行）提交前只校验「领用人必填」「位置必填」，**完全没有检查资产状态，也没有确认弹窗**。
- 后端 `internal/handler/asset.go` 的 `Allocate`（约 5899 行）与 `AllocateBatch`（约 335 行）只拦截「报废」「维修中」两种状态：
  - `pending_return` / `in_use`：静默走「强制回收（重新分配）」流水后分配 —— 有留痕但前端无确认。
  - `pending_accept`：**静默覆盖**原 `PendingUserID`，无流水、无通知。

## 用户已确认的设计决策

1. **确认范围**：`pending_return`（待归还确认）+ `pending_accept`（待领用）+ `in_use`（在用）三种状态，提交分配前都要弹确认。
2. **原领用人处理**：后端对 `pending_accept` 覆盖前**记录一条「取消领用/强制回收」流水**（与 `pending_return`/`in_use` 一致的留痕方式），**不**主动发通知。
3. **提示时机**：在分配弹窗里点「确认分配」提交时二次确认，并列出受影响的具体资产编号。

## 关键代码锚点（来自 Explore 报告）

### 前端 `web/static/js/app-assets.js`
- `assignState` 定义：约 754-762 行（含 `assetId`、`assetIds` 等，**无完整对象**）。
- `assetCache = new Map()`：约 710 行，以字符串 ID 为 key 存完整资产对象；**翻页 `loadAssets` 时会 `clear()`（约 962 行）**。
- `setAssignDefaults(asset)`：约 2019-2033 行。
- `openAssignModalWithAssets(assetList)`：约 2036-2068 行，目前只把 ID 存进 `assignState.assetIds`。
- `submitAssign()`：约 2075-2143 行，发送 `POST /api/assets/:id/allocate` 或 `POST /api/assets/allocate/batch`。
- `assignSelectedBtn` click：约 2187-2207 行，从 `assetCache` 取完整对象传入 `openAssignModalWithAssets`。
- 资产对象字段：含 `id` / `id_str` / `_id` / `status` / `asset_no` / `name` 等。
- 确认弹窗：`window.modalConfirm(message, { title, confirmText, cancelText, danger }) => Promise<boolean>`，定义在 `web/static/js/app-core.js:143-167`。其底层 `show()` 对 **string** body 用 `p.textContent`（**不渲染 HTML/换行**），现有例子 `deleteAsset`（约 1276-1291 行）用纯文本。

### 后端 `internal/handler/asset.go`
- 状态常量在 `internal/model/it_asset_constants.go`：`ITAssetStatusIdle="idle"`、`ITAssetStatusPendingAccept="pending_accept"`、`ITAssetStatusPendingReturn="pending_return"`、`ITAssetStatusInUse="in_use"` 等；流转类型 `ITFlowTypeReturn="return"`。
- `Allocate` 强制回收分支：约 6004-6024 行，`if asset.Status == ITAssetStatusInUse || asset.Status == ITAssetStatusPendingReturn` 创建 `recallFlow` 并清空 `ResponsibleUserID` 等。
- `AllocateBatch` 强制回收分支：约 464-482 行，同构（事务内 `tx.Create`）。
- 最终赋值（单资产约 6026-6031 行 / 批量约 484-493 行）：`asset.PendingUserID=&userID; ...; asset.Status=ITAssetStatusPendingAccept`。

---

## 文件结构

| 文件 | 责任 | 改动 |
|------|------|------|
| `internal/handler/asset.go` | 分配业务逻辑 | `Allocate` / `AllocateBatch` 强制回收分支扩展 `pending_accept` |
| `internal/handler/*_test.go`（或对应 handler 测试） | 后端测试 | 新增 `pending_accept` 重新分配产生取消流水的测试 |
| `web/static/js/app-assets.js` | 前端分配交互 | `assignState` 加 `assetList`；`openAssignModalWithAssets` 赋值；`submitAssign` 加状态确认 |

---

## Task 1：后端 — pending_accept 重新分配记录取消流水（TDD）

**Files:**
- Modify: `internal/handler/asset.go`（`Allocate` 约 6004-6024 行；`AllocateBatch` 约 464-482 行）
- Test: 先定位现有 allocate 相关测试文件（在 `internal/handler/` 下寻找 `TestAllocate` / `TestAllocateBatch` 或类似），在其旁边新增测试。

> **实现者必读：** 在写任何代码前，**完整阅读** `Allocate`（约 5899-6236 行）与 `AllocateBatch`（约 335-601 行）现有强制回收分支的 `recallFlow` 构造代码，逐字段复制其结构（`AssetID` / `FlowType` / `FromUserID` / `FromDeptID` / `ToUserID` / `OperatorID` / `Reason` / `Remark` / `SnapshotBefore` / `SnapshotAfter` 等，以实际代码为准）。本计划不重复贴整段 struct，以免与真实字段漂移。

- [ ] **Step 1：定位并读懂现有测试与流水构造**

  Run: `grep -rn "func TestAllocate" internal/handler/`（找到单资产分配测试）；`grep -rn "recallFlow\|强制回收" internal/handler/asset.go`（定位两处强制回收代码）。
  阅读 `Allocate` 约 6000-6035 行、`AllocateBatch` 约 460-495 行的 `recallFlow` 创建与字段清空代码，记录精确字段名与变量名（如 operatorID 来源、Snapshot 的构造方式）。

- [ ] **Step 2：写失败测试（单资产 pending_accept 重新分配产生取消流水）**

  参照现有 `TestAllocate` 的 setup（构造用户、部门、资产、设置登录态/权限），新增测试，要点：
  - 构造一个 `Status = ITAssetStatusPendingAccept`、`PendingUserID = 原领用人A` 的资产。
  - 调用 `Allocate`，目标领用人为 `用户B`。
  - 断言：
    1. 资产最终 `Status == ITAssetStatusPendingAccept`，`PendingUserID` 指向 `用户B`。
    2. 新增了一条 `ITAssetFlow`，`FlowType == ITFlowTypeReturn`，`FromUserID == 原领用人A`，`Reason` 含「取消领用」。
  - （如项目 handler 测试不便直连 DB，按现有测试的 DB/事务 setup 模式照搬。）

- [ ] **Step 3：跑测试，确认失败**

  Run: `go test ./internal/handler/ -run '<新建测试名>' -v`
  Expected: FAIL（当前 `pending_accept` 不会产生取消流水，断言 2 失败）。

- [ ] **Step 4：实现 — 扩展 Allocate 强制回收分支**

  在 `Allocate` 强制回收分支（约 6004 行 `if asset.Status == ITAssetStatusInUse || asset.Status == ITAssetStatusPendingReturn`）：
  1. 条件增加 `|| asset.Status == model.ITAssetStatusPendingAccept`。
  2. 进入分支后，按 status 区分：
     - `pending_accept`：`fromUserID = asset.PendingUserID`、`fromDeptID = asset.PendingDepartmentID`、`reason = "取消领用（重新分配）"`。
     - 其他（`in_use` / `pending_return`）：保持现有取值（`ResponsibleUserID` 等）与 `reason = "强制回收（重新分配）"`（以现有代码原文为准）。
  3. 用上述变量构造 `recallFlow`（其余字段照抄现有代码），`model.DB.Create(&recallFlow)`。
  4. 清空字段：`pending_accept` 时清 `PendingUserID` / `PendingDepartmentID` / `PendingLocation`；其他保持现有清空逻辑（`ResponsibleUserID` / `ResponsibleDepartmentID`，`pending_return` 还要清 `ReturnRequestedByID` 等，以现有代码为准）。
  - **注意**：后续「最终赋值」代码（约 6026-6031 行）会把 `PendingUserID` 设为新领用人、`Status` 设为 `pending_accept`，保持不变。

- [ ] **Step 5：跑测试，确认通过**

  Run: `go test ./internal/handler/ -run '<新建测试名>' -v`
  Expected: PASS。

- [ ] **Step 6：扩展 AllocateBatch 强制回收分支（同构）**

  在 `AllocateBatch` 强制回收分支（约 464 行）做与 Step 4 完全相同的扩展（注意这里是事务 `tx.Create`，且在循环内逐资产处理；批量测试可选但建议补一个 `pending_accept` 用例）。

- [ ] **Step 7：跑相关测试全集，确认无回归**

  Run: `go test ./internal/handler/ -v`
  Expected: 全部 PASS（含原有 allocate / accept / return 等测试）。

- [ ] **Step 8：提交**

  ```bash
  git add internal/handler/asset.go internal/handler/*_test.go
  git commit -m "fix(asset): 待领用资产重新分配时记录取消领用流水，避免静默覆盖原领用人"
  ```

---

## Task 2：前端 — submitAssign 提交前状态确认弹窗

**Files:**
- Modify: `web/static/js/app-assets.js`（`assignState` 约 754-762 行；`openAssignModalWithAssets` 约 2036-2068 行；`submitAssign` 约 2075-2143 行）

> **实现者必读：** `modalConfirm` 的 message 是纯文本（`textContent`，不渲染换行/HTML），因此受影响资产编号用「、」拼接、分句用「。」，**不要**用 `\n` 或 HTML 标签。参照 `deleteAsset`（约 1276-1291 行）的调用风格。

- [ ] **Step 1：assignState 增加 assetList 字段**

  在 `assignState` 定义（约 754-762 行）增加一项：`assetList: [],`（与 `assetIds` 同级，用于保留完整资产对象，避免翻页清空 `assetCache` 后跨页选中拿不到状态）。

- [ ] **Step 2：openAssignModalWithAssets 中保存完整资产列表**

  在 `openAssignModalWithAssets(assetList)`（约 2036-2068 行）函数体内，紧挨现有写入 `assignState.assetIds` 的位置，增加：`assignState.assetList = Array.isArray(assetList) ? assetList : [];`

- [ ] **Step 3：submitAssign 增加提交前状态确认**

  在 `submitAssign()` 内、构建完 `selectedAssetIds` 之后、**发送 fetch 之前**（即现有「领用人/位置校验」通过之后、构造 `payload` 前后均可，建议放在校验通过后、fetch 前），插入确认逻辑：

  ```javascript
  // 分配前对「待归还确认 / 待领用 / 在用」资产二次确认
  const NEED_CONFIRM = {
    pending_return: "待归还确认（分配将强制回收）",
    pending_accept: "待领用（分配将取消原领用人）",
    in_use: "在用（分配将强制回收当前责任人）",
  };
  const groups = { pending_return: [], pending_accept: [], in_use: [] };
  selectedAssetIds.forEach((id) => {
    const key = String(id);
    const asset = (assignState.assetList || []).find(
      (a) => String(a.id) === key || a.id_str === key || a._id === key
    ) || assetCache.get(key);
    if (asset && NEED_CONFIRM[asset.status]) {
      groups[asset.status].push(asset.asset_no || asset.name || `#${id}`);
    }
  });
  if (Object.values(groups).some((arr) => arr.length > 0)) {
    const parts = [];
    for (const [status, labels] of Object.entries(groups)) {
      if (labels.length > 0) {
        parts.push(`${NEED_CONFIRM[status]}：${labels.join("、")}`);
      }
    }
    const message = `检测到选中资产中有需要先处理的资产。${parts.join("。")}。确认继续分配吗？`;
    const ok = await modalConfirm(message, { title: "确认分配", confirmText: "继续分配", danger: true });
    if (!ok) return;
  }
  ```

  - 依赖：`modalConfirm` 已在文件内多处使用（如 `deleteAsset`），无需额外 import。
  - 行为：全选 `idle` 等无需确认状态时不弹窗、直接提交；含上述三种状态则弹窗；用户取消则 `return` 中止提交。

- [ ] **Step 4：手动验证（前端无自动化测试，逐项确认）**

  启动前端，在 /assets 页面分别验证：
  1. 选中仅 `idle` 资产 → 点确认分配 → **不弹**确认，直接提交。
  2. 选中含 `pending_return` 资产 → 弹窗，文案含「待归还确认（分配将强制回收）」与该资产编号 → 取消则不提交；继续则提交成功。
  3. 选中含 `pending_accept` 资产 → 弹窗，文案含「待领用（分配将取消原领用人）」。
  4. 选中含 `in_use` 资产 → 弹窗，文案含「在用（分配将强制回收当前责任人）」。
  5. 选中混合多种状态 → 弹窗按三类分组列出。
  6. 跨页选中（翻页后 cache 被清空）→ 仍能正确弹窗（依赖 `assignState.assetList`）。

- [ ] **Step 5：提交**

  ```bash
  git add web/static/js/app-assets.js
  git commit -m "fix(asset): 分配提交前对待归还/待领用/在用资产弹窗二次确认"
  ```

---

## Task 3：审查与回归

- [ ] **Step 1：code-reviewer 审查**

  委派 code-reviewer（sonnet）审查 Task 1 + Task 2 的 diff：逻辑正确性（状态分支、字段清空、流水 FromUserID 来源）、边界（空选中、跨页、单/批量）、与现有代码风格一致性、是否多余改动。问题须修复后再继续。

- [ ] **Step 2：全量回归**

  Run: `go test ./... `
  Expected: 全绿。前端按 Task 2 Step 4 复核。

---

## Self-Review

- **Spec 覆盖**：① 三种状态确认弹窗 → Task 2；② pending_accept 后端取消流水 → Task 1；③ 提交时机确认 + 列出资产编号 → Task 2 Step 3。三项用户决策均已覆盖。
- **占位符扫描**：后端 recallFlow 字段未贴整段，但显式要求实现者「逐字段复制现有代码」并给出锚点行号，避免编造漂移字段；前端给出可直接粘贴的完整代码。无 TBD。
- **类型/命名一致性**：前端统一用 `assignState.assetList`、`modalConfirm`、`NEED_CONFIRM`；后端统一 `pending_accept` 分支用「取消领用（重新分配）」reason。前后端状态值均引用同一套常量字面量（`pending_return`/`pending_accept`/`in_use`）。
