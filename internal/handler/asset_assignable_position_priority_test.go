package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sort"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
)

func TestAssignableOptionsUseSelectedAssetPositionBeforeDepartment(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		departments bool
		wantStatus  int
		wantIDs     []string
	}{
		{name: "normal/users at managed position include outside department", path: "?asset_ids=8620", wantStatus: http.StatusOK, wantIDs: []string{"8611", "8612", "8613", "8614"}},
		{name: "normal/departments at managed position include outside department", path: "?asset_ids=8620", departments: true, wantStatus: http.StatusOK, wantIDs: []string{"8600", "8601", "8602"}},
		{name: "boundary/child position inherits owner for user options", path: "?asset_ids=8623", wantStatus: http.StatusOK, wantIDs: []string{"8611", "8612", "8613", "8614"}},
		{name: "boundary/mixed managed and unconfigured assets use department fallback", path: "?asset_ids=8620,8621", wantStatus: http.StatusOK, wantIDs: []string{"8611", "8614"}},
		{name: "boundary/no selected asset keeps existing department scope", path: "", departments: true, wantStatus: http.StatusOK, wantIDs: []string{"8601"}},
		{name: "error/another manager position cannot open broad user options", path: "?asset_ids=8622", wantStatus: http.StatusForbidden},
		{name: "error/invalid asset id is rejected", path: "?asset_ids=abc", wantStatus: http.StatusBadRequest},
		{name: "error/unknown asset is rejected", path: "?asset_ids=9999", wantStatus: http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db := withAllocatePendingAcceptTestDB(t)
			if err := db.AutoMigrate(&model.UserDepartmentAssignment{}); err != nil {
				t.Fatal(err)
			}
			departments := []model.Department{
				{ID: 8600, Name: "总公司", Code: "options-root"},
				{ID: 8601, Name: "管理部门", Code: "options-managed", ParentID: locationTestID(8600)},
				{ID: 8602, Name: "其他部门", Code: "options-other", ParentID: locationTestID(8600)},
			}
			if err := db.Create(&departments).Error; err != nil {
				t.Fatal(err)
			}
			users := []model.User{
				{ID: 8611, Username: "options-manager", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: locationTestID(8601)},
				{ID: 8612, Username: "options-other-user", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: locationTestID(8602)},
				{ID: 8613, Username: "options-other-manager", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: locationTestID(8602)},
				{ID: 8614, Username: "options-local-user", Role: model.RoleEmployee, Status: model.UserStatusActive, DepartmentID: locationTestID(8601)},
			}
			if err := db.Create(&users).Error; err != nil {
				t.Fatal(err)
			}
			if err := db.Create(&model.DepartmentRoleAssignment{DepartmentID: 8601, UserID: 8611, Role: model.RoleAssetAdmin}).Error; err != nil {
				t.Fatal(err)
			}
			if err := model.SetJSONSetting(model.PersonnelStorageLocationSettingKey, []model.PersonnelStorageLocation{
				{Name: "武汉", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {8611}}},
				{Name: "武汉-库房", ParentName: "武汉", Source: model.StorageLocationSourceManual},
				{Name: "北京", Source: model.StorageLocationSourceManual, RoleAssignments: map[string][]int64{model.RoleAssetAdmin: {8613}}},
			}); err != nil {
				t.Fatal(err)
			}
			assets := []model.ITAsset{
				{ID: 8620, AssetNo: "OPTIONS-8620", SN: "OPTIONS-SN-8620", Category: model.CategoryPC, Name: "武汉设备", Status: model.ITAssetStatusIdle, Location: "武汉"},
				{ID: 8621, AssetNo: "OPTIONS-8621", SN: "OPTIONS-SN-8621", Category: model.CategoryPC, Name: "未配置设备", Status: model.ITAssetStatusIdle, Location: "未配置"},
				{ID: 8622, AssetNo: "OPTIONS-8622", SN: "OPTIONS-SN-8622", Category: model.CategoryPC, Name: "北京设备", Status: model.ITAssetStatusIdle, Location: "北京"},
				{ID: 8623, AssetNo: "OPTIONS-8623", SN: "OPTIONS-SN-8623", Category: model.CategoryPC, Name: "武汉库房设备", Status: model.ITAssetStatusIdle, Location: "武汉-库房"},
			}
			if err := db.Create(&assets).Error; err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			c, _ := gin.CreateTestContext(rec)
			c.Set("user_id", int64(8611))
			c.Set("role", model.RoleAssetAdmin)
			c.Set("roles", []string{model.RoleAssetAdmin})
			c.Request = httptest.NewRequest(http.MethodGet, "/api/assets/assignable/users"+tt.path, nil)
			if tt.departments {
				NewAssetHandler().GetAssignableDepartments(c)
			} else {
				NewAssetHandler().GetAssignableUsers(c)
			}
			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body=%s", rec.Code, tt.wantStatus, rec.Body.String())
			}
			if tt.wantStatus != http.StatusOK {
				return
			}
			var envelope struct {
				Data json.RawMessage `json:"data"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
				t.Fatal(err)
			}
			var rawRows []struct {
				ID string `json:"id"`
			}
			if tt.departments {
				if err := json.Unmarshal(envelope.Data, &rawRows); err != nil {
					t.Fatal(err)
				}
			} else {
				var data struct {
					Users []struct {
						ID string `json:"id"`
					} `json:"users"`
				}
				if err := json.Unmarshal(envelope.Data, &data); err != nil {
					t.Fatal(err)
				}
				rawRows = data.Users
			}
			ids := make([]string, 0, len(rawRows))
			for _, row := range rawRows {
				ids = append(ids, row.ID)
			}
			sort.Strings(ids)
			if !reflect.DeepEqual(ids, tt.wantIDs) {
				t.Fatalf("option IDs = %v, want %v", ids, tt.wantIDs)
			}
		})
	}
}
