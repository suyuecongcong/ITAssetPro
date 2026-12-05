# /assets 与 /workflow/pending 流程图梳理

> 本文基于当前后端实现，聚焦：
> 1) 资产管理页面 `/assets` 的权限可见流程；
> 2) 待办页面 `/workflow/pending` 的待办筛选与处理流程；
> 3) 盘点场景下“资产管理员可看见 IT 工程师盘点（含二/三级部门范围）”的实现逻辑。

## 1. 路由入口

- `/assets` 页面与资产接口：`/assets`、`/api/assets`
- `/workflow/pending` 页面与待办接口：`/workflow/pending`、`/api/workflow/pending`

```mermaid
flowchart LR
    A[用户访问] --> B{路由}
    B -->|/assets| C[AssetHandler.ListPage]
    B -->|/api/assets| D[AssetHandler.List]
    B -->|/workflow/pending| E[WorkflowHandler.PendingListPage]
    B -->|/api/workflow/pending| F[WorkflowHandler.GetPendingList]
```

---

## 2. `/assets` 资产可见权限流程

### 2.1 判定主流程

```mermaid
flowchart TD
    A[进入 AssetHandler.List] --> B{canViewAllAssets?}
    B -->|是| C[可查看全量资产]
    B -->|否| D{是否 scoped IT 工程师?}

    D -->|是| E[按部门范围过滤资产]
    D -->|否| F[仅看本人相关资产
responsible_user_id = me
或 pending_user_id = me]

    E --> G[部门范围条件:
责任/待分配部门 in scopedDeptIDs
或责任/待分配人的部门 in scopedDeptIDs
或责任/待分配人就是本人]

    C --> H[返回分页结果]
    F --> H
    G --> H
```

### 2.2 scoped IT 与 explicit IT 区分

```mermaid
flowchart TD
    A[当前用户含 IT 角色?] --> B{是否显式 IT?
users.role=it_engineer
或 user_roles 含 it_engineer}
    B -->|是| C[不进入 scoped 限制
保持全局可见]
    B -->|否| D[尝试读取部门 IT 负责范围
ResolveDepartmentITEngineerScopeForUser]
    D -->|有范围| E[scoped IT: 仅部门范围可见]
    D -->|无范围| F[按其他角色逻辑处理]
```

---

## 3. `/workflow/pending` 待办筛选流程

### 3.1 待办列表获取总流程（status=pending）

```mermaid
flowchart TD
    A[GetPendingList status=pending] --> B[buildWorkflowPendingQuery: 先查 workflow_instances.status=pending]
    B --> C[applyPendingWorkflowFilterSelect 取轻量字段]
    C --> D[filterPendingWorkflowsForUser 二次过滤]
    D --> E[分页切片]
    E --> F[按页面ID回查详情 + Steps + Handler]
    F --> G[组装业务名/步骤名并返回]
```

### 3.2 `filterPendingWorkflowsForUser` 核心匹配

```mermaid
flowchart TD
    A[遍历每条 pending workflow] --> B{Admin?}
    B -->|是| C[直接命中全部]
    B -->|否| D{盘点流程且 task.assignee_id == 当前用户?}
    D -->|是| E[命中]
    D -->|否| F[计算 pendingRoles]

    F --> G{显式 IT 且 pendingRoles 含 ITEngineer?}
    G -->|是| E
    G -->|否| H[对每个 pendingRole:
若用户具备该角色
再校验 userID 是否在 resolveWorkflowPendingUserIDsForRoleWithCache 结果中]

    H -->|命中| E
    H -->|未命中| I{current_role 是否等于
用户名/真实名别名?}
    I -->|是| E
    I -->|否| J[剔除]
```

---

## 4. 盘点协同（资产管理员可看见 IT 工程师盘点）流程

### 4.1 盘点待办角色扩展

盘点业务类型在 step=1 时，系统会把 `AssetAdmin` 和 `ITEngineer` 一并纳入待办候选角色（协同处理）。

```mermaid
flowchart LR
    A[workflow.business_type=inventory
current_step=1] --> B[resolveWorkflowPendingRolesForInstance]
    B --> C[默认当前步骤角色]
    B --> D[追加 AssetAdmin]
    B --> E[追加 ITEngineer]
```

### 4.2 资产管理员看到 IT 工程师盘点（含二/三级部门范围）

```mermaid
flowchart TD
    A[inventory workflow] --> B[读取 task.assignee_id]
    B --> C{assignee 是 AssetAdmin?}
    C -->|是| D[仅派给该 assignee]
    C -->|否| E{assignee 是 ITEngineer?}

    E -->|是| F[解析该流程对应 deptID]
    F --> G[在 AssetAdmin 列表中按部门树过滤
filterRoleUserIDsByDepartmentWithCache]
    G --> H[允许部门范围 = 本部门 + 父部门 + 子孙部门]
    H --> I[返回匹配到的资产管理员]

    E -->|否| J[其他情况按默认角色解析]
```

> 这里的“二级/三级盘点流程可见”，在实现上体现为**部门层级（父/子树）范围可见**，并非 workflow step 2/3。

---

## 5. 待办处理权限（`POST /api/workflow/:id/handle`）

```mermaid
flowchart TD
    A[HandleStep] --> B{workflow.status 是否 pending?}
    B -->|否| X[拒绝处理]
    B -->|是| C{scoped IT 用户?}
    C -->|是| D[校验 workflow 所属部门是否在 scope]
    D -->|不在| X
    D -->|在| E[继续]
    C -->|否| E

    E --> F{按 business_type 判断可处理角色}
    F -->|inventory| G[AssetAdmin/ITEngineer/Admin 可处理]
    F -->|return step2| H[AssetAdmin/ITEngineer/Admin 可处理]
    F -->|asset_receive| I[step1 管理角色; step2 员工/目标人]
    F -->|其他| J[按当前步骤角色或 Admin]

    G --> K[记录步骤并推进/结束流程]
    H --> K
    I --> K
    J --> K
```

---

## 6. 关键实现锚点（代码定位）

- 路由定义：`internal/router/routes.go`
- 资产可见范围：`internal/handler/asset.go`
  - `getITEngineerScopedDepartmentIDs`
  - `canViewAllAssets`
  - `List`
- 待办查询与过滤：`internal/handler/workflow.go`
  - `buildWorkflowPendingQuery`
  - `GetPendingList`
  - `filterPendingWorkflowsForUser`
  - `resolveWorkflowPendingUserIDsForRoleWithCache`
  - `filterRoleUserIDsByDepartmentWithCache`
- 盘点任务创建与 assignee：`internal/handler/admin_inventory.go`
  - `createInventoryTaskWithWorkflow`
- workflow 模板（盘点默认步骤角色）：`internal/model/workflow_template.go`、`internal/model/workflow.go`

---



## 系统全流程清单（大白话总览）

下面按“谁发起 -> 谁处理 -> 怎么结束”列出目前系统内核心业务流程。

### 固定资产主流程（workflow）

1. **采购入库（purchase_entry）**
   - 发起：采购
   - 处理：采购申请 -> 资产管理员接收 -> IT 分配 -> 财务建卡
   - 结束：完成后资产进入系统台账

2. **资产下发/领用（asset_receive）**
   - 发起：IT/资产管理员发起下发
   - 处理：第1步管理角色下发，第2步目标责任人确认
   - 结束：确认后责任人/责任部门落到资产上

3. **资产归还（return）**
   - 发起：员工（责任人）
   - 处理：资产管理员/IT（协同可处理）确认回收
   - 结束：通过后资产回收；拒绝则撤销归还申请标记

4. **资产维修/扩容（repair）**
   - 发起：员工
   - 处理：IT 处理（按部门 IT 优先，支持逐级兜底）
   - 结束：维修完成或流程拒绝

5. **资产报废（scrap）**
   - 发起：员工（责任人）
   - 处理：IT 评估 -> 资产管理员核对 -> 财务确认 -> 采购回收
   - 结束：资产进入报废闭环

6. **资产转移（transfer）**
   - 发起：当前责任人
   - 处理：目标责任人同意/拒绝
   - 结束：同意则责任人切换，拒绝则维持原状

7. **质保到期（warranty_expiring）**
   - 发起：系统/业务触发
   - 处理：IT 处理
   - 结束：处理完成归档

8. **资产盘点（inventory）**
   - 发起：管理员创建盘点计划后自动生成任务
   - 处理：盘点责任人执行；资产管理员和 IT 可协同查看/处理待办
   - 结束：任务完成或到期关闭

### 9.2 通用资产流程（general assets）

9. **通用资产领用（general_apply）**
   - 发起：员工
   - 处理：IT 审批
   - 结束：通过后出库给员工

10. **通用资产退回（general_return）**
    - 发起：员工
    - 处理：IT 确认回收
    - 结束：库存回补

11. **通用资产分配（general_assign）**
    - 发起：IT
    - 处理：目标员工确认
    - 结束：确认后持有关系生效

### 9.3 盘点计划分派子流程（admin inventory）

12. **负责人模式（responsible）**
    - 有责任人就派给责任人
    - 无责任人就跳过该资产

13. **管理员模式（admin）**
    - 不看责任人，直接走兜底分派链路
    - 兜底顺序：部门 IT -> 全局 IT -> 资产管理员 -> 系统管理员

14. **闲置模式（idle）**
    - 只处理“无责任人资产”
    - 分派走同样兜底链路

15. **综合模式（mixed）**
    - 有责任人：给责任人
    - 无责任人：走兜底链路（部门 IT -> 全局 IT -> 资产管理员 -> 管理员）

### 9.4 待办中心流程（/workflow/pending）

16. **待办拉取**
    - 先查 pending 工作流
    - 再按“当前用户可处理范围”做二次过滤

17. **待办可见规则（重点）**
    - Admin：可见全部
    - 显式 IT：保留全局可见
    - scoped IT：仅本部门范围（含层级）可见
    - 盘点支持“资产管理员 + IT”协同可见

18. **待办处理（HandleStep）**
    - 先校验流程状态与权限
    - 记录处理步骤
    - 推进到下一步或结束（通过/拒绝）

### 9.5 资产页面相关子流程（/assets）

19. **资产列表可见**
    - 全局角色看全量
    - scoped IT 按部门范围过滤
    - 普通员工仅看与自己相关资产

20. **资产分配与批量分配**
    - 管理角色分配责任人/部门
    - 被分配人可在待确认列表中确认

21. **归还待办列表**
    - 只给可审批归还的角色
    - scoped IT 继续按部门范围收敛

22. **资产流转记录**
    - 每次关键动作记入 flows，供审计和追踪
