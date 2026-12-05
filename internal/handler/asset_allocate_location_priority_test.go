package handler

import (
	"net/http"
	"strconv"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func TestAllocateBatchUsesCurrentPositionManagerBeforeDepartment(t *testing.T) {
	for _, tt := range []struct {
		name          string
		assetLocation string
		assetDept     int64
		targetDept    int64
		wantStatus    int
	}{
		{name: "normal/unowned stock can be assigned outside the manager department", assetLocation: "武汉", targetDept: 8602, wantStatus: http.StatusOK},
		{name: "error/another managed position cannot be taken through department scope", assetLocation: "北京", assetDept: 8601, targetDept: 8601, wantStatus: http.StatusForbidden},
	} {
		t.Run(tt.name, func(t *testing.T) {
			db := withAllocatePendingAcceptTestDB(t)
			if err := db.AutoMigrate(&model.UserDepartmentAssignment{}, &model.AssetReceiveBatchEvent{}); err != nil {
				t.Fatal(err)
			}
			departments := []model.Department{
				{ID: 8600, Name: "总公司", Code: "position-root"},
				{ID: 8601, Name: "管理部门", Code: "position-manager", ParentID: locationTestID(8600)},
				{ID: 8602, Name: "其他部门", Code: "position-other", ParentID: locationTestID(8600)},
			}
			if err := db.Create(&departments).Error; err != nil {
				t.Fatal(err)
			}
			users := []model.User{
				{ID: 8611, Username: "position-manager", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: locationTestID(8601)},
				{ID: 8612, Username: "position-target", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: &tt.targetDept},
				{ID: 8613, Username: "position-other-manager", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: locationTestID(8602)},
			}
			if err := db.Create(&users).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.DepartmentRoleAssignment{DepartmentID: 8601, UserID: 8611, Role: model.RoleAssetAdmin}).Error; err != nil {
				t.Fatal(err)
			}
			if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
				{Name: "武汉", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {8611}}},
				{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {8613}}},
			}); err != nil {
				t.Fatal(err)
			}
			asset := model.ITAsset{ID: 8620, AssetNo: "POSITION-8620", Category: model.CategoryPC,
				Name: "待分配资产", Status: model.ITAssetStatusIdle, Location: tt.assetLocation}
			if tt.assetDept > 0 {
				asset.ResponsibleDepartmentID = &tt.assetDept
			}
			if err := db.Create(&asset).Error; err != nil {
				t.Fatal(err)
			}
			rec := callReturnLinkageHandler(t, http.MethodPost, "/api/assets/allocate/batch", map[string]any{
				"asset_ids": []string{strconv.FormatInt(asset.ID, 10)},
				"user_id":   "8612", "department_id": strconv.FormatInt(tt.targetDept, 10),
				"location": "武汉", "ownership": "public",
			}, func(c *gin.Context) {
				c.Set("user_id", int64(8611))
				c.Set("role", model.RoleAssetAdmin)
				c.Set("roles", []string{model.RoleAssetAdmin})
			}, NewAssetHandler().AllocateBatch)
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			var got model.ITAsset
			if err := db.First(&got, asset.ID).Error; err != nil {
				t.Fatal(err)
			}
			if tt.wantStatus == http.StatusOK {
				if got.Status != model.ITAssetStatusPendingAccept || got.PendingUserID == nil || *got.PendingUserID != 8612 {
					t.Fatalf("assigned asset = %#v", got)
				}
			} else if got.Status != model.ITAssetStatusIdle || got.PendingUserID != nil {
				t.Fatalf("forbidden assignment mutated asset = %#v", got)
			}
		})
	}
}

func locationTestID(id int64) *int64 { return &id }
