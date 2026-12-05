package service

import (
	"testing"

	"ITAssetPro/internal/model"
)

// 盘点逾期待办：部门未配置资产管理员时，盘点责任人本人也应被解析为收件人。
// 验证 resolveWorkflowPendingUserIDs 在 inventory + asset_admin 分支兜底返回 assignee。
func TestResolveWorkflowPendingUserIDs_InventoryIncludesAssignee(t *testing.T) {
	setupInventoryTaskServiceTestDB(t)

	const assigneeID int64 = 101
	if err := model.DB.Create(&model.User{
		ID:       assigneeID,
		Username: "assignee",
		Status:   model.UserStatusActive,
	}).Error; err != nil {
		t.Fatalf("create user: %v", err)
	}
	if err := model.DB.Create(&model.InventoryTask{
		ID: 1, PlanID: 1, AssetID: 1, AssigneeID: assigneeID,
		AssetType: "it",
		Status:    model.InventoryTaskStatusPending,
	}).Error; err != nil {
		t.Fatalf("create inventory task: %v", err)
	}

	instance := &model.WorkflowInstance{
		ID:           "wf-inventory-1",
		BusinessType: model.BusinessTypeInventory,
		BusinessID:   1,
		CurrentRole:  model.RoleAssetAdmin,
		Status:       model.WorkflowStatusPending,
	}
	// 该函数主要读取 instance 内存字段 + 按 BusinessID 查 task；
	// 若 resolveWorkflowITEngineerDepartmentID 内部需要 instance 落库，则取消下行注释。
	// model.DB.Create(instance)

	ids := resolveWorkflowPendingUserIDs(instance, model.RoleAssetAdmin)

	found := false
	for _, id := range ids {
		if id == assigneeID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected assignee id %d in resolved pending user ids, got %v", assigneeID, ids)
	}
}
