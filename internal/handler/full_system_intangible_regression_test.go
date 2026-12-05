package handler

import (
	"net/http"
	"strconv"
	"testing"

	"ITAssetPro/internal/model"
)

func TestIntangibleAssetUpdateRequiresManagePermission(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	deptID := int64(6101)
	employeeID := int64(6102)
	createLifecycleDeptAndUsers(t, db, deptID, "无形资产权限回归测试部",
		lifecycleUser(employeeID, "intangible_update_employee", model.RoleEmployee, deptID),
	)
	asset := model.IntangibleAsset{
		ID: 6103, AssetNo: "WX-PERM-001", Category: "software_license",
		Name: "原始名称", LicenseKey: "原始授权码", LicensedQuantity: 3,
		Status: IntangibleStatusIdle,
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}

	recorder := callGeneralLifecycleHandler(t, http.MethodPut, "/api/intangible-assets/6103", map[string]interface{}{
		"name": "越权名称", "license_key": "越权授权码",
	}, setLifecycleUserContext(employeeID, model.RoleEmployee), NewIntangibleAssetHandler().Update)
	if recorder.Code != http.StatusForbidden {
		t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
	}

	var got model.IntangibleAsset
	if err := db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Name != asset.Name || got.LicenseKey != asset.LicenseKey {
		t.Fatalf("asset mutated after forbidden update: name=%q license_key=%q", got.Name, got.LicenseKey)
	}
}

func TestIntangibleAssetCreateRejectsInvalidQuantities(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	for _, tc := range []struct {
		name, assetNo      string
		licensed, assigned int
	}{
		{name: "negative assigned", assetNo: "WX-QTY-NEG", licensed: 3, assigned: -1},
		{name: "assigned exceeds licensed", assetNo: "WX-QTY-OVER", licensed: 3, assigned: 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := callGeneralLifecycleHandler(t, http.MethodPost, "/api/intangible-assets", map[string]interface{}{
				"asset_no": tc.assetNo, "category": "software_license", "name": tc.name,
				"licensed_quantity": tc.licensed, "assigned_quantity": tc.assigned,
			}, setLifecycleUserContext(6104, model.RoleAssetAdmin), NewIntangibleAssetHandler().Create)
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			var count int64
			if err := db.Model(&model.IntangibleAsset{}).Where("asset_no = ?", tc.assetNo).Count(&count).Error; err != nil {
				t.Fatal(err)
			}
			if count != 0 {
				t.Fatalf("invalid asset persisted: count=%d", count)
			}
		})
	}
}

func TestIntangibleAssetUpdateRejectsInvalidQuantities(t *testing.T) {
	db := withAssetLifecycleTestDB(t)
	asset := model.IntangibleAsset{ID: 6105, AssetNo: "WX-QTY-UPD", Category: "software_license", Name: "数量更新", LicensedQuantity: 3, AssignedQuantity: 1, Status: IntangibleStatusIdle}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	for _, assigned := range []int{-1, 4} {
		recorder := callGeneralLifecycleHandler(t, http.MethodPut, "/api/intangible-assets/"+strconv.FormatInt(asset.ID, 10), map[string]interface{}{"assigned_quantity": assigned}, setLifecycleUserContext(6106, model.RoleAssetAdmin), NewIntangibleAssetHandler().Update)
		if recorder.Code != http.StatusBadRequest {
			t.Fatalf("assigned=%d status=%d body=%s", assigned, recorder.Code, recorder.Body.String())
		}
		var got model.IntangibleAsset
		if err := db.First(&got, asset.ID).Error; err != nil {
			t.Fatal(err)
		}
		if got.AssignedQuantity != asset.AssignedQuantity {
			t.Fatalf("assigned quantity persisted: got=%d", got.AssignedQuantity)
		}
	}
}
