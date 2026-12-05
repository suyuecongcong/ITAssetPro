package service

import (
	"slices"
	"testing"

	"ITAssetPro/internal/model"
)

func TestResolveWorkflowPendingUserIDs_LocationPriority(t *testing.T) {
	const (
		departmentID         int64 = 10
		locationUserID       int64 = 101
		parentLocationUserID int64 = 102
		departmentUserID     int64 = 103
		inactiveLocationID   int64 = 104
		assetID              int64 = 1001
	)

	tests := []struct {
		name             string
		businessType     string
		role             string
		assetLocation    string
		formLocation     string
		locations        []model.PersonnelStorageLocation
		malformedSetting bool
		want             []int64
	}{
		{
			name:          "normal direct location IT engineer overrides department",
			businessType:  model.BusinessTypeReturn,
			role:          model.RoleITEngineer,
			assetLocation: "北京",
			locations: []model.PersonnelStorageLocation{
				{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {locationUserID}}},
			},
			want: []int64{locationUserID},
		},
		{
			name:          "normal purchase location role overrides department",
			businessType:  model.BusinessTypePurchaseEntry,
			role:          model.RolePurchase,
			assetLocation: "北京",
			formLocation:  "北京",
			locations: []model.PersonnelStorageLocation{
				{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RolePurchase: {locationUserID}}},
			},
			want: []int64{locationUserID},
		},
		{
			name:          "boundary child location inherits nearest configured parent",
			businessType:  model.BusinessTypeReturn,
			role:          model.RoleITEngineer,
			assetLocation: "北京",
			locations: []model.PersonnelStorageLocation{
				{Name: "总部", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {parentLocationUserID}}},
				{Name: "北京", ParentName: "总部", Source: model.StorageLocationSourceManual},
			},
			want: []int64{parentLocationUserID},
		},
		{
			name:          "boundary exact location overrides configured parent and department",
			businessType:  model.BusinessTypeReturn,
			role:          model.RoleITEngineer,
			assetLocation: "北京",
			locations: []model.PersonnelStorageLocation{
				{Name: "总部", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {parentLocationUserID}}},
				{Name: "北京", ParentName: "总部", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {locationUserID}}},
			},
			want: []int64{locationUserID},
		},
		{
			name:          "boundary empty location falls back to department",
			businessType:  model.BusinessTypeReturn,
			role:          model.RoleITEngineer,
			assetLocation: "",
			locations: []model.PersonnelStorageLocation{
				{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {locationUserID}}},
			},
			want: []int64{departmentUserID},
		},
		{
			name:          "error unknown location falls back to department",
			businessType:  model.BusinessTypeReturn,
			role:          model.RoleITEngineer,
			assetLocation: "未知地点",
			locations: []model.PersonnelStorageLocation{
				{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {locationUserID}}},
			},
			want: []int64{departmentUserID},
		},
		{
			name:          "error inactive location assignee falls back to department",
			businessType:  model.BusinessTypeReturn,
			role:          model.RoleITEngineer,
			assetLocation: "北京",
			locations: []model.PersonnelStorageLocation{
				{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleITEngineer: {inactiveLocationID}}},
			},
			want: []int64{departmentUserID},
		},
		{
			name:             "error malformed location setting falls back to department",
			businessType:     model.BusinessTypeReturn,
			role:             model.RoleITEngineer,
			assetLocation:    "北京",
			malformedSetting: true,
			want:             []int64{departmentUserID},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			setupInventoryTaskServiceTestDB(t)
			if err := model.DB.AutoMigrate(&model.AppSetting{}); err != nil {
				t.Fatalf("migrate app settings: %v", err)
			}

			department := model.Department{ID: departmentID, Name: "测试部门", Code: "test-dept"}
			if err := model.DB.Create(&department).Error; err != nil {
				t.Fatalf("create department: %v", err)
			}
			users := []model.User{
				{ID: locationUserID, Username: "location-user", PasswordHash: "x", Status: model.UserStatusActive},
				{ID: parentLocationUserID, Username: "parent-location-user", PasswordHash: "x", Status: model.UserStatusActive},
				{ID: departmentUserID, Username: "department-user", PasswordHash: "x", Status: model.UserStatusActive},
				{ID: inactiveLocationID, Username: "inactive-location-user", PasswordHash: "x", Status: model.UserStatusInactive},
			}
			if err := model.DB.Create(&users).Error; err != nil {
				t.Fatalf("create users: %v", err)
			}
			if err := model.DB.Create(&model.DepartmentRoleAssignment{
				DepartmentID: departmentID,
				UserID:       departmentUserID,
				Role:         tt.role,
			}).Error; err != nil {
				t.Fatalf("create department role assignment: %v", err)
			}

			if tt.malformedSetting {
				if err := model.SetSettingValue(model.PersonnelStorageLocationSettingKey, "{"); err != nil {
					t.Fatalf("save malformed location setting: %v", err)
				}
			} else if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, tt.locations); err != nil {
				t.Fatalf("save location settings: %v", err)
			}

			responsibleDepartmentID := departmentID
			asset := model.ITAsset{
				ID:                      assetID,
				AssetNo:                 "TEST-ASSET-001",
				Category:                "computer",
				Ownership:               model.ITAssetOwnershipPublic,
				Name:                    "测试资产",
				Status:                  model.ITAssetStatusInUse,
				Location:                tt.assetLocation,
				ResponsibleDepartmentID: &responsibleDepartmentID,
			}
			if err := model.DB.Create(&asset).Error; err != nil {
				t.Fatalf("create asset: %v", err)
			}

			formData := model.FormData{"department_id": departmentID, "asset_id": assetID}
			if tt.formLocation != "" {
				formData["location"] = tt.formLocation
			}
			workflow := &model.WorkflowInstance{
				ID:           "wf-location-priority",
				BusinessType: tt.businessType,
				BusinessID:   assetID,
				CurrentStep:  1,
				CurrentRole:  tt.role,
				Status:       model.WorkflowStatusPending,
				FormData:     formData,
			}

			got := resolveWorkflowPendingUserIDs(workflow, tt.role)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("resolved users = %v, want %v", got, tt.want)
			}
		})
	}
}
