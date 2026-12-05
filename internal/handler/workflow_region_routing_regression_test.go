package handler

import (
	"net/http"
	"testing"

	"ITAssetPro/internal/model"
)

func routingInt64Ptr(value int64) *int64 {
	return &value
}

func TestResolveInventoryWorkflowLocationUsesAssetIDFromFormData(t *testing.T) {
	db := setupWorkflowLocationCacheTestDB(t)
	createWorkflowLocationCacheAsset(t, db, 3101, "北京", "")
	createWorkflowLocationCacheAsset(t, db, 3102, "上海", "上海二楼")
	createWorkflowLocationCacheAsset(t, db, 3901, "错误的任务号地点", "")

	tests := []struct {
		name       string
		workflow   *model.WorkflowInstance
		preloadIDs []int64
		want       string
	}{
		{
			name: "normal numeric inventory asset id overrides task business id",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeInventory,
				BusinessID:   3901,
				FormData:     model.FormData{"asset_id": int64(3101)},
			},
			preloadIDs: []int64{3101, 3901},
			want:       "北京",
		},
		{
			name: "normal string inventory asset id resolves pending location",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeInventory,
				BusinessID:   9902,
				FormData:     model.FormData{"asset_id": "3102"},
			},
			preloadIDs: []int64{3102},
			want:       "上海二楼",
		},
		{
			name: "boundary explicit form location remains authoritative",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeInventory,
				BusinessID:   3901,
				FormData:     model.FormData{"pending_location": "苏州"},
			},
			preloadIDs: []int64{3901},
			want:       "苏州",
		},
		{
			name: "boundary zero task id still uses inventory asset id",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeInventory,
				FormData:     model.FormData{"asset_id": int64(3101)},
			},
			preloadIDs: []int64{3101},
			want:       "北京",
		},
		{
			name: "boundary non inventory workflow keeps business id semantics",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeRepair,
				BusinessID:   3901,
				FormData:     model.FormData{"asset_id": int64(3101)},
			},
			preloadIDs: []int64{3101, 3901},
			want:       "错误的任务号地点",
		},
		{
			name: "error inventory missing asset id never treats task id as asset id",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeInventory,
				BusinessID:   3901,
			},
			preloadIDs: []int64{3901},
			want:       "",
		},
		{
			name: "error invalid inventory asset id never falls back to task id",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeInventory,
				BusinessID:   3901,
				FormData:     model.FormData{"asset_id": "invalid"},
			},
			preloadIDs: []int64{3901},
			want:       "",
		},
		{
			name: "error missing inventory asset returns empty location",
			workflow: &model.WorkflowInstance{
				BusinessType: model.BusinessTypeInventory,
				BusinessID:   9903,
				FormData:     model.FormData{"asset_id": int64(3999)},
			},
			preloadIDs: []int64{3999},
			want:       "",
		},
		{
			name:     "error nil workflow returns empty location",
			workflow: nil,
			want:     "",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cache := newWorkflowPendingResolveCache()
			cache.preloadAssets(test.preloadIDs)
			if got := resolveWorkflowLocationForRole(test.workflow, cache); got != test.want {
				t.Fatalf("resolveWorkflowLocationForRole() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestResolveRepairPendingRolesIncludesRegionalAssetAdmin(t *testing.T) {
	withWorkflowHandlerTemplateTestDB(t)

	tests := []struct {
		name     string
		workflow *model.WorkflowInstance
		want     []string
	}{
		{
			name: "normal repair IT step includes regional asset admin",
			workflow: &model.WorkflowInstance{
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeRepair,
				CurrentStep:  2,
				CurrentRole:  model.RoleITEngineer,
			},
			want: []string{model.RoleITEngineer, model.RoleAssetAdmin},
		},
		{
			name: "normal upgrade IT step includes regional asset admin",
			workflow: &model.WorkflowInstance{
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeRepair,
				CurrentStep:  2,
				CurrentRole:  model.RoleITEngineer,
				FormData:     model.FormData{"request_category": model.ITRepairCategoryUpgrade},
			},
			want: []string{model.RoleITEngineer, model.RoleAssetAdmin},
		},
		{
			name: "boundary submit step does not add handling roles",
			workflow: &model.WorkflowInstance{
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeRepair,
				CurrentStep:  1,
				CurrentRole:  model.RoleEmployee,
			},
			want: []string{model.RoleEmployee},
		},
		{
			name: "boundary configured asset admin role includes collaborative IT engineer",
			workflow: &model.WorkflowInstance{
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeRepair,
				CurrentStep:  2,
				CurrentRole:  model.RoleAssetAdmin,
			},
			want: []string{model.RoleAssetAdmin, model.RoleITEngineer},
		},
		{
			name: "boundary missing current role uses legacy IT role and adds asset admin",
			workflow: &model.WorkflowInstance{
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeRepair,
				CurrentStep:  2,
			},
			want: []string{model.RoleITEngineer, model.RoleAssetAdmin},
		},
		{
			name:     "error nil workflow returns no pending roles",
			workflow: nil,
			want:     nil,
		},
		{
			name: "error invalid repair step does not add regional role",
			workflow: &model.WorkflowInstance{
				AssetType:    model.AssetTypeIT,
				BusinessType: model.BusinessTypeRepair,
				CurrentStep:  0,
				CurrentRole:  model.RoleITEngineer,
			},
			want: []string{model.RoleITEngineer},
		},
		{
			name: "error unrelated workflow does not add regional role",
			workflow: &model.WorkflowInstance{
				BusinessType: "unknown",
				CurrentStep:  2,
				CurrentRole:  model.RoleITEngineer,
			},
			want: []string{model.RoleITEngineer},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := resolveWorkflowPendingRolesForInstance(test.workflow)
			if len(got) != len(test.want) {
				t.Fatalf("resolveWorkflowPendingRolesForInstance() = %v, want %v", got, test.want)
			}
			for i := range test.want {
				if got[i] != test.want[i] {
					t.Fatalf("resolveWorkflowPendingRolesForInstance() = %v, want %v", got, test.want)
				}
			}
		})
	}
}

func TestFilterRepairPendingWorkflowsIncludesRegionalAssetAdmin(t *testing.T) {
	db := withAssetLifecycleTestDB(t)

	const (
		deptID       int64 = 3150
		assetAdminID int64 = 3151
	)
	createLifecycleDeptAndUsers(t, db, deptID, "维修区域待办测试部",
		lifecycleUser(assetAdminID, "suzhou_asset_admin", model.RoleAssetAdmin, deptID),
	)
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:   "总部",
			Source: model.StorageLocationSourceBuiltin,
			RoleAssignments: map[string][]int64{
				model.RoleAssetAdmin: {assetAdminID},
			},
		},
		{
			Name:       "苏州",
			ParentName: "总部",
			Source:     model.StorageLocationSourceManual,
		},
	}); err != nil {
		t.Fatalf("save repair storage location assignments: %v", err)
	}
	asset := model.ITAsset{
		AssetNo:  "REPAIR-LOC-SZ",
		SN:       "REPAIR-LOC-SN-SZ",
		Category: model.CategoryPC,
		Name:     "苏州维修资产",
		Status:   model.ITAssetStatusInUse,
		Location: "苏州",
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create repair asset: %v", err)
	}

	workflows := []model.WorkflowInstance{{
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeRepair,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		CurrentRole:  model.RoleITEngineer,
		Status:       model.WorkflowStatusPending,
	}}
	got := filterPendingWorkflowsForUser(
		workflows,
		assetAdminID,
		[]string{model.RoleAssetAdmin},
		"suzhou_asset_admin",
		"suzhou_asset_admin",
	)
	if len(got) != 1 || got[0].BusinessID != asset.ID {
		t.Fatalf("regional asset-admin pending workflows = %v, want repair for asset %d", got, asset.ID)
	}
}

func TestCreateAdminInventoryPlanPrefersStorageLocationAssignees(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	_ = captureInventoryAssignmentNotifications(t)

	const (
		deptID              int64 = 3200
		adminID             int64 = 3201
		departmentITID      int64 = 3202
		shanghaiITID        int64 = 3203
		headquartersITID    int64 = 3204
		chengduAssetAdminID int64 = 3205
	)
	createLifecycleDeptAndUsers(t, db, deptID, "区域盘点测试部",
		lifecycleUser(adminID, "inventory_admin", model.RoleAdmin, deptID),
		lifecycleUser(departmentITID, "department_it", model.RoleITEngineer, deptID),
		lifecycleUser(shanghaiITID, "shanghai_it", model.RoleITEngineer, deptID),
		lifecycleUser(headquartersITID, "headquarters_it", model.RoleITEngineer, deptID),
		lifecycleUser(chengduAssetAdminID, "chengdu_asset_admin", model.RoleAssetAdmin, deptID),
	)
	if err := db.Create(&model.DepartmentRoleAssignment{
		ID:           32021,
		DepartmentID: deptID,
		UserID:       departmentITID,
		Role:         model.RoleITEngineer,
	}).Error; err != nil {
		t.Fatalf("create department IT assignment: %v", err)
	}
	if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
		{
			Name:   "上海",
			Source: model.StorageLocationSourceBuiltin,
			RoleAssignments: map[string][]int64{
				model.RoleITEngineer: {shanghaiITID},
			},
		},
		{
			Name:   "总部",
			Source: model.StorageLocationSourceBuiltin,
			RoleAssignments: map[string][]int64{
				model.RoleITEngineer: {headquartersITID},
			},
		},
		{
			Name:       "苏州",
			ParentName: "总部",
			Source:     model.StorageLocationSourceManual,
		},
		{
			Name:   "成都",
			Source: model.StorageLocationSourceBuiltin,
			RoleAssignments: map[string][]int64{
				model.RoleAssetAdmin: {chengduAssetAdminID},
			},
		},
	}); err != nil {
		t.Fatalf("save storage location assignments: %v", err)
	}

	assets := []model.ITAsset{
		{AssetNo: "INV-LOC-SH", SN: "INV-LOC-SN-SH", Category: model.CategoryPC, Name: "上海资产", Status: model.ITAssetStatusIdle, Location: "上海", ResponsibleDepartmentID: routingInt64Ptr(deptID)},
		{AssetNo: "INV-LOC-SZ", SN: "INV-LOC-SN-SZ", Category: model.CategoryPC, Name: "苏州资产", Status: model.ITAssetStatusIdle, Location: "苏州", ResponsibleDepartmentID: routingInt64Ptr(deptID)},
		{AssetNo: "INV-LOC-CD", SN: "INV-LOC-SN-CD", Category: model.CategoryPC, Name: "成都资产", Status: model.ITAssetStatusIdle, Location: "成都", ResponsibleDepartmentID: routingInt64Ptr(deptID)},
		{AssetNo: "INV-LOC-BLANK", SN: "INV-LOC-SN-BLANK", Category: model.CategoryPC, Name: "无区域资产", Status: model.ITAssetStatusIdle, ResponsibleDepartmentID: routingInt64Ptr(deptID)},
		{AssetNo: "INV-LOC-PENDING", SN: "INV-LOC-SN-PENDING", Category: model.CategoryPC, Name: "待入库上海资产", Status: model.ITAssetStatusPendingAccept, Location: "北京", PendingLocation: "上海", ResponsibleDepartmentID: routingInt64Ptr(deptID)},
	}
	if err := db.Create(&assets).Error; err != nil {
		t.Fatalf("create inventory assets: %v", err)
	}
	assetIDs := make([]int64, 0, len(assets))
	for _, asset := range assets {
		assetIDs = append(assetIDs, asset.ID)
	}

	callJSONHandler(t, http.MethodPost, "/admin/api/inventory/plans", map[string]interface{}{
		"name":      "区域盘点指派回归",
		"due_date":  "2026-08-31",
		"type":      "admin",
		"asset_ids": assetIDs,
	}, setLifecycleUserContext(adminID, model.RoleAdmin), (&AdminHandler{}).CreateInventoryPlan)

	var tasks []model.InventoryTask
	if err := db.Find(&tasks).Error; err != nil {
		t.Fatalf("load inventory tasks: %v", err)
	}
	if len(tasks) != len(assets) {
		t.Fatalf("created task count = %d, want %d", len(tasks), len(assets))
	}
	wantByAssetID := map[int64]int64{
		assets[0].ID: shanghaiITID,
		assets[1].ID: headquartersITID,
		assets[2].ID: chengduAssetAdminID,
		assets[3].ID: departmentITID,
		assets[4].ID: shanghaiITID,
	}
	for _, task := range tasks {
		if want := wantByAssetID[task.AssetID]; task.AssigneeID != want {
			t.Errorf("asset %d assignee = %d, want %d", task.AssetID, task.AssigneeID, want)
		}
	}
}
