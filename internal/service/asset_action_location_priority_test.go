package service_test

import (
	"context"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
)

func TestAssetAssignmentLocationManagerPrecedesDepartmentScope(t *testing.T) {
	tests := []struct {
		name            string
		locations       []model.PersonnelStorageLocation
		assetLocation   string
		assetOtherDept  bool
		assetUnassigned bool
		targetOutside   bool
		invalidTargetID bool
		destination     string
		assign          bool
		wantForbidden   bool
	}{
		{
			name:          "normal/position manager assigns unowned returned stock across departments",
			assetLocation: "HQ", assetUnassigned: true, targetOutside: true, destination: "HQ", assign: true,
		},
		{
			name:          "normal/position manager assigns another department asset without department gate",
			assetLocation: "HQ", assetOtherDept: true, targetOutside: true, destination: "HQ-Desk",
		},
		{
			name:          "boundary/child position inherits parent manager",
			assetLocation: "HQ-Store", assetUnassigned: true, targetOutside: true, destination: "HQ-Desk",
			locations: []model.PersonnelStorageLocation{
				{Name: "HQ", Source: model.StorageLocationSourceManual},
				{Name: "HQ-Store", ParentName: "HQ", Source: model.StorageLocationSourceManual},
			},
		},
		{
			name:          "boundary/unconfigured asset position falls back to managed department",
			assetLocation: "Unmapped", destination: "HQ",
		},
		{
			name:          "boundary/unconfigured position rejects outside department target",
			assetLocation: "Unmapped", targetOutside: true, destination: "HQ", wantForbidden: true,
		},
		{
			name:          "error/another position manager blocks department-based override",
			assetLocation: "HQ", destination: "HQ", wantForbidden: true,
			locations: []model.PersonnelStorageLocation{{Name: "HQ", Source: model.StorageLocationSourceManual,
				RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {6299}}}},
		},
		{
			name:          "error/manager of destination cannot take asset from another managed position",
			assetLocation: "Remote", destination: "HQ", wantForbidden: true,
			locations: []model.PersonnelStorageLocation{
				{Name: "HQ", Source: model.StorageLocationSourceManual},
				{Name: "Remote", Source: model.StorageLocationSourceManual,
					RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {6299}}},
			},
		},
		{
			name:          "error/position manager cannot choose an unowned destination",
			assetLocation: "HQ", destination: "Remote", wantForbidden: true,
		},
		{
			name:          "error/requested department must belong to target even with position authority",
			assetLocation: "HQ", destination: "HQ", invalidTargetID: true, wantForbidden: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newAssetActionFixture(t)
			locations := tt.locations
			if locations == nil {
				locations = []model.PersonnelStorageLocation{{Name: "HQ", Source: model.StorageLocationSourceManual}}
			}
			for i := range locations {
				if locations[i].Name == "HQ" && locations[i].RoleAssignments == nil {
					locations[i].RoleAssignments = map[string][]int64{model.RoleAssetAdmin: {f.managerID}}
				}
			}
			if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, locations); err != nil {
				t.Fatal(err)
			}
			var deptID *int64
			if !tt.assetUnassigned {
				deptID = &f.departmentID
				if tt.assetOtherDept {
					deptID = &f.otherDepartment
				}
			}
			asset := f.createAsset(t, 8401, model.ITAssetStatusIdle, nil, deptID, tt.assetLocation)
			targetID := f.targetID
			requestedDeptID := f.childDepartment
			if tt.targetOutside {
				targetID = f.outsiderID
				requestedDeptID = f.otherDepartment
			}
			if tt.invalidTargetID {
				requestedDeptID = f.otherDepartment
			}
			input := service.AssignAssetInput{
				AssetID: asset.ID, TargetUserID: targetID, DepartmentID: &requestedDeptID,
				Location: tt.destination,
			}
			actor := f.managerActor()
			svc := service.NewAssetActionService(f.db)
			if tt.assign {
				input.ResourceVersion = assetActionResourceVersion(asset)
				_, err := svc.Assign(context.Background(), actor, input)
				if err != nil {
					t.Fatalf("assignment denied: %v", err)
				}
				var assigned model.ITAsset
				if err := f.db.First(&assigned, asset.ID).Error; err != nil {
					t.Fatal(err)
				}
				if assigned.PendingUserID == nil || *assigned.PendingUserID != targetID || assigned.PendingDepartmentID == nil || *assigned.PendingDepartmentID != requestedDeptID {
					t.Fatalf("assigned asset = %#v, want target %d in department %d", assigned, targetID, requestedDeptID)
				}
				return
			}
			_, err := svc.PreviewAssign(context.Background(), actor, input)
			if tt.wantForbidden {
				requireActionAIError(t, err, service.AIErrorCodeForbidden)
				assertAssetAssignmentWasNotWritten(t, f, asset.ID)
			} else if err != nil {
				t.Fatalf("preview denied: %v", err)
			}
		})
	}
}
