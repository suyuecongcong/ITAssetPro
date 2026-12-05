package model

import (
	"time"
)

// #nosec G101 -- these are operation type identifiers (e.g. "asset_create", "login"), not credentials.
// 操作类型常量
const (
	OpTypeAssetCreate    = "asset_create"     // 资产创建
	OpTypeAssetUpdate    = "asset_update"     // 资产更新
	OpTypeAssetDelete    = "asset_delete"     // 资产删除
	OpTypeAssetAllocate  = "asset_allocate"   // 资产分配
	OpTypeAssetAccept    = "asset_accept"     // 资产接受
	OpTypeAssetReturn    = "asset_return"     // 资产归还
	OpTypeAssetTransfer  = "asset_transfer"   // 资产转移
	OpTypeAssetDispose   = "asset_dispose"    // 资产处置
	OpTypeAssetExport    = "asset_export"     // 资产导出
	OpTypeAssetImport    = "asset_import"     // 资产导入
	OpTypeRepairCreate   = "repair_create"    // 维修申请创建
	OpTypeRepairHandle   = "repair_handle"    // 维修申请处理
	OpTypeUpgradeCreate  = "upgrade_create"   // 扩容申请创建
	OpTypeUpgradeHandle  = "upgrade_handle"   // 扩容申请处理
	OpTypeWorkflowCreate = "workflow_create"  // 工作流创建
	OpTypeWorkflowHandle = "workflow_handle"  // 工作流处理
	OpTypeUserCreate     = "user_create"      // 用户创建
	OpTypeUserUpdate     = "user_update"      // 用户更新
	OpTypeUserDelete     = "user_delete"      // 用户删除
	OpTypeUserResetPwd   = "user_reset_pwd"   // 用户密码重置
	OpTypeCategoryCreate = "category_create"  // 类别创建
	OpTypeCategoryUpdate = "category_update"  // 类别更新
	OpTypeCategoryDelete = "category_delete"  // 类别删除
	OpTypeDeptCreate     = "dept_create"      // 部门创建
	OpTypeDeptUpdate     = "dept_update"      // 部门更新
	OpTypeDeptDelete     = "dept_delete"      // 部门删除
	OpTypeRoleAssign     = "role_assign"      // 用户角色分配
	OpTypeRoleLabel      = "role_label"       // 角色标签更新
	OpTypeWeComSyncUsers = "wecom_sync_users" // 企业微信成员同步
	OpTypeLogin          = "login"            // 登录
	OpTypeLogout         = "logout"           // 登出
	OpTypeDBConfig       = "db_config"        // 数据库配置变更
)

// OperationLog 操作日志
type OperationLog struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	UserID      int64     `gorm:"index;not null" json:"user_id"`
	User        *User     `gorm:"foreignKey:UserID" json:"user,omitempty"`
	Username    string    `gorm:"size:50" json:"username"`
	UserRole    string    `gorm:"size:20" json:"user_role"`
	OpType      string    `gorm:"size:50;not null;index" json:"op_type"`
	TargetType  string    `gorm:"size:50" json:"target_type"`   // asset, user, workflow, repair, etc.
	TargetID    string    `gorm:"size:50" json:"target_id"`     // 目标对象ID
	TargetName  string    `gorm:"size:200" json:"target_name"`  // 目标对象名称
	Description string    `gorm:"type:text" json:"description"` // 操作描述
	Detail      string    `gorm:"type:text" json:"detail"`      // 详细信息（JSON格式）
	IP          string    `gorm:"size:50" json:"ip"`
	UserAgent   string    `gorm:"size:500" json:"user_agent"`
	CreatedAt   time.Time `gorm:"index" json:"created_at"`
}

// TableName 指定表名
func (OperationLog) TableName() string {
	return "operation_logs"
}

// #nosec G101 -- operation type label map keys/values are not credentials.
// GetOpTypeName 获取操作类型中文名
func (o *OperationLog) GetOpTypeName() string {
	names := map[string]string{
		OpTypeAssetCreate:    "资产创建",
		OpTypeAssetUpdate:    "资产更新",
		OpTypeAssetDelete:    "资产删除",
		OpTypeAssetAllocate:  "资产分配",
		OpTypeAssetAccept:    "资产接受",
		OpTypeAssetReturn:    "资产归还",
		OpTypeAssetTransfer:  "资产转移",
		OpTypeAssetDispose:   "资产处置",
		OpTypeAssetExport:    "台账导出",
		OpTypeAssetImport:    "资产导入",
		OpTypeRepairCreate:   "维修申请",
		OpTypeRepairHandle:   "维修处理",
		OpTypeUpgradeCreate:  "扩容申请",
		OpTypeUpgradeHandle:  "扩容处理",
		OpTypeWorkflowCreate: "流程创建",
		OpTypeWorkflowHandle: "流程处理",
		OpTypeUserCreate:     "用户创建",
		OpTypeUserUpdate:     "用户更新",
		OpTypeUserDelete:     "用户删除",
		OpTypeUserResetPwd:   "密码重置",
		OpTypeCategoryCreate: "类别创建",
		OpTypeCategoryUpdate: "类别更新",
		OpTypeCategoryDelete: "类别删除",
		OpTypeDeptCreate:     "部门创建",
		OpTypeDeptUpdate:     "部门更新",
		OpTypeDeptDelete:     "部门删除",
		OpTypeRoleAssign:     "角色分配",
		OpTypeRoleLabel:      "角色标签",
		OpTypeWeComSyncUsers: "企微成员同步",
		OpTypeLogin:          "用户登录",
		OpTypeLogout:         "用户登出",
	}
	if name, ok := names[o.OpType]; ok {
		return name
	}
	return o.OpType
}

// GetUserRoleName 获取用户角色中文名
func (o *OperationLog) GetUserRoleName() string {
	names := map[string]string{
		RoleAdmin:      "系统管理员",
		RolePurchase:   "采购",
		RoleAssetAdmin: "资产管理员",
		RoleITEngineer: "IT工程师",
		RoleFinance:    "财务",
		RoleEmployee:   "普通员工",
	}
	if name, ok := names[o.UserRole]; ok {
		return name
	}
	return o.UserRole
}
