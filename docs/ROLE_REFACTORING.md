# 部门角色管理系统重构文档

## 概述

本次重构将全局角色分配系统改造为基于部门的层级角色管理系统，实现了更细粒度的权限控制和部门层级继承机制。

## 主要变更

### 1. 数据模型变更

#### 新增表：`department_role_assignments`
```sql
CREATE TABLE department_role_assignments (
    id BIGSERIAL PRIMARY KEY,
    department_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    role VARCHAR(50) NOT NULL,
    created_at TIMESTAMP,
    updated_at TIMESTAMP,
    FOREIGN KEY (department_id) REFERENCES departments(id),
    FOREIGN KEY (user_id) REFERENCES users(id),
    UNIQUE(department_id, user_id, role)
);
```

#### 保留表：`user_roles`
- 仅用于管理员(admin)角色的向后兼容
- 其他角色(purchase, asset_admin, it_engineer, finance)已迁移到部门级别

### 2. 角色分配规则

#### 可分配角色
- **采购 (purchase)** - 可在任意层级部门分配
- **资产管理员 (asset_admin)** - 可在任意层级部门分配
- **IT工程师 (it_engineer)** - 可在任意层级部门分配
- **财务 (finance)** - 可在任意层级部门分配
- **管理员 (admin)** - 仅可在一级部门分配

#### 权限继承规则
1. **一级部门角色**：可处理本部门及所有子孙部门的流程
2. **二级及以下部门角色**：可处理本部门及其子部门的流程

### 3. 功能变更

#### 移除的功能
- `/admin/role-assignments` 全局角色分配页面
- 相关API端点：
  - `GET /api/admin/role-assignments`
  - `GET /api/admin/assignable-users`
  - `PUT /api/admin/roles/:role/users`

#### 新增的功能
- 在 `/admin/personnel` 部门管理页面中集成角色分配
- 新API端点：
  - `PUT /api/departments/:id/roles` - 更新部门角色分配
  - `GET /api/departments` - 返回包含 role_assignments 字段

#### UI变更
- 部门树节点双击/右键打开角色分配弹窗
- 支持同时为一个部门分配多个角色
- 一级部门显示"管理员"角色选项，其他部门隐藏该选项
- 实时显示每个角色已分配的用户

## 核心代码变更

### 模型层 (internal/model/)

#### 新增文件
1. **department_role_assignment.go** - 部门角色分配模型
   - `GetDepartmentRoleUsers()` - 获取部门某角色的用户
   - `SetDepartmentRoleUsers()` - 设置部门某角色的用户
   - `GetUserDepartmentRoles()` - 获取用户在部门的角色
   - `HasDepartmentRole()` - 检查用户是否拥有部门角色

2. **department_role_helpers.go** - 层级角色解析助手
   - `GetUserEffectiveRolesInDepartment()` - 获取用户在部门的有效角色(含继承)
   - `GetUsersWithRoleInDepartment()` - 获取部门拥有某角色的所有用户
   - `GetDepartmentAncestorIDs()` - 获取部门的祖先ID列表
   - `GetDepartmentDescendantIDs()` - 获取部门的子孙ID列表
   - `HasUserRoleInDepartment()` - 检查用户在部门的角色
   - `isRoleEffectiveForDepartment()` - 判断角色分配是否对目标部门有效

### 业务逻辑层 (internal/handler/, internal/service/)

#### 修改的文件
1. **workflow.go** 
   - `resolveRoleUserIDs()` - 从 `user_roles` 改为查询 `department_role_assignments`
   - `filterRoleUserIDsByDepartment()` - 使用新的层级助手函数

2. **todo_notifier.go**
   - 镜像 workflow.go 的角色解析逻辑
   - 确保通知接收者与待办可见性一致

3. **user.go**
   - `GetDepartments()` - 返回包含每个部门的角色分配信息
   - `UpdateDepartmentRoles()` - 新增处理器，更新部门角色分配

### 前端变更 (web/)

#### 模板变更
1. **删除**: `templates/admin/role_assignments.html`
2. **修改**: `templates/personnel/index.html`
   - 新增部门角色分配弹窗 `#deptRoleModal`
   - 更新部门树描述文字

3. **修改**: `templates/admin/index.html`
   - 移除"用户角色分配"卡片链接

#### JavaScript变更
**main.js** - `initDepartmentsTabContent()`
- 新增 ~370行 角色分配UI逻辑
- 支持多角色选择和切换
- 用户搜索和批量分配功能
- 一级部门自动显示管理员角色选项

## 数据迁移

### 迁移脚本
位置：`cmd/migrate_roles/main.go`

### 运行迁移
```bash
# 试运行（不修改数据库）
go run cmd/migrate_roles/main.go --dry-run

# 正式迁移
go run cmd/migrate_roles/main.go

# 指定配置文件
go run cmd/migrate_roles/main.go --config=/path/to/config.yaml
```

### 迁移逻辑
1. 读取所有 `user_roles` 中的非admin角色
2. 查找每个用户的当前部门
3. 在该部门创建对应的 `department_role_assignments`
4. 跳过无部门的用户（记录警告）
5. 保留admin角色在 `user_roles` 中（向后兼容）

## 部署步骤

### 1. 代码部署
```bash
# 拉取最新代码
git pull origin main

# 编译
go build -o itasset cmd/server/main.go
```

### 2. 数据库迁移
```bash
# 自动创建新表（通过 auto-migration）
# department_role_assignments 表会在应用启动时自动创建

# 或手动执行SQL
```

### 3. 数据迁移
```bash
# 先试运行检查
go run cmd/migrate_roles/main.go --dry-run

# 确认无误后正式迁移
go run cmd/migrate_roles/main.go
```

### 4. 重启服务
```bash
systemctl restart itasset
# 或
./itasset
```

### 5. 验证

#### 检查数据迁移
```sql
-- 查看迁移的角色数量
SELECT role, COUNT(*) 
FROM department_role_assignments 
GROUP BY role;

-- 对比原有角色数量(非admin)
SELECT role, COUNT(*) 
FROM user_roles 
WHERE role != 'admin' 
GROUP BY role;
```

#### 功能测试
1. **角色分配UI**
   - 访问 `/admin/personnel`
   - 切换到"部门管理"标签
   - 双击部门节点打开角色分配弹窗
   - 验证一级部门显示"管理员"选项，其他部门不显示
   - 为部门分配角色并保存

2. **权限验证**
   - 以拥有部门角色的用户登录
   - 检查 `/workflow/pending` 是否显示该部门及子部门的待办
   - 验证能否处理相应流程

3. **通知验证**
   - 创建需要角色处理的流程（如采购入库）
   - 检查企业微信通知是否发送给正确的部门角色用户

## 向后兼容性

### 保留的旧功能
- **Admin角色**: 继续从 `user_roles` 和 `users.role` 字段读取
- **用户模型**: `users.role` 字段保留，主要用于admin
- **角色检查**: 自动fallback到旧表查询admin角色

### 废弃的功能
- 全局角色分配页面（已删除）
- 从 `user_roles` 表分配非admin角色（已迁移）

## 已知限制

### 1. 性能考虑
- 部门层级查询在大型组织(>100个部门)可能需要优化
- 考虑添加部门层级缓存或物化路径

### 2. 数据一致性
- 用户更换部门后，原部门的角色分配不会自动失效
- 建议定期审计角色分配

### 3. 迁移注意事项
- 无部门用户的角色会被跳过
- 需要手动为这些用户分配部门后重新设置角色

## 故障排查

### 问题：角色分配后无法处理流程
**检查**:
```sql
-- 确认角色分配存在
SELECT * FROM department_role_assignments 
WHERE user_id = ? AND role = ?;

-- 确认部门层级关系
SELECT id, name, parent_id FROM departments 
WHERE id IN (SELECT department_id FROM department_role_assignments WHERE user_id = ?);
```

### 问题：一级部门看不到管理员角色选项
**检查**: 部门的 `parent_id` 是否为 NULL 或 0

### 问题：通知未发送给正确用户
**检查**: `internal/service/todo_notifier.go` 的 `resolveRoleUserIDs()` 是否正确查询 `department_role_assignments`

## 技术债务

### 待优化项
1. **缓存机制**: 添加部门层级关系缓存
2. **批量操作**: 支持批量更新多个部门的角色
3. **审计日志**: 记录角色分配变更历史
4. **权限验证**: 某些资产操作的权限检查可能需要进一步更新

### 测试覆盖
- 需要补充部门层级角色解析的单元测试
- 需要端到端测试验证角色继承规则

## 参考

### 相关文件
- 模型: `internal/model/department_role_*.go`
- 助手: `internal/model/department_role_helpers.go`
- 处理器: `internal/handler/user.go:UpdateDepartmentRoles()`
- 迁移: `cmd/migrate_roles/main.go`
- UI: `web/templates/personnel/index.html`
- JS: `web/static/js/main.js:initDepartmentsTabContent()`

### 数据库表结构
```sql
-- 新表
department_role_assignments (department_id, user_id, role)

-- 保留表
user_roles (user_id, role)  -- 仅用于admin
users (id, role)            -- 仅用于admin
```
