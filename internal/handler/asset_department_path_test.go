package handler

import (
	"encoding/json"
	"testing"

	"ITAssetPro/internal/model"
)

func TestAssetListIncludesPrimaryDepartmentPathsForOwnersAndRecipients(t *testing.T) {
	db := withAssetListAnomalyTestDB(t)
	rootID, parentID, ownerDeptID, recipientDeptID := int64(1), int64(2), int64(3), int64(4)
	departments := []model.Department{
		{ID: rootID, Name: "公司", Code: "ROOT"},
		{ID: parentID, Name: "平台研发部", Code: "PLATFORM", ParentID: &rootID},
		{ID: ownerDeptID, Name: "Sysplorer组", Code: "SYSPLORER", ParentID: &parentID},
		{ID: recipientDeptID, Name: "测试组", Code: "TEST", ParentID: &parentID},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatal(err)
	}
	admin := model.User{ID: 701, Username: "path-admin", Role: model.RoleAdmin, Status: model.UserStatusActive}
	owner := model.User{ID: 702, Username: "path-owner", DepartmentID: &ownerDeptID, Status: model.UserStatusActive}
	recipient := model.User{ID: 703, Username: "path-recipient", DepartmentID: &recipientDeptID, Status: model.UserStatusActive}
	for _, user := range []*model.User{&admin, &owner, &recipient} {
		if err := db.Create(user).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, assignment := range []model.UserDepartmentAssignment{
		{UserID: owner.ID, DepartmentID: parentID},
		{UserID: owner.ID, DepartmentID: ownerDeptID},
		{UserID: recipient.ID, DepartmentID: parentID},
		{UserID: recipient.ID, DepartmentID: recipientDeptID},
	} {
		if err := db.Create(&assignment).Error; err != nil {
			t.Fatal(err)
		}
	}
	asset := model.ITAsset{AssetNo: "PATH-001", Category: model.CategoryNB, Status: model.ITAssetStatusInUse, ResponsibleUserID: &owner.ID, ResponsibleDepartmentID: &ownerDeptID, PendingUserID: &recipient.ID, PendingDepartmentID: &recipientDeptID}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	rec, response := performAssetListRequest(t, admin.ID, model.RoleAdmin, "/api/assets")
	if rec.Code != 200 || response.Total != 1 {
		t.Fatalf("status=%d total=%d", rec.Code, response.Total)
	}
	var payload struct {
		Data []model.ITAsset `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Data) != 1 {
		t.Fatalf("expected one asset, got %d", len(payload.Data))
	}
	for _, tc := range []struct {
		user *model.User
		want string
	}{
		{payload.Data[0].ResponsibleUser, "公司/平台研发部/Sysplorer组"},
		{payload.Data[0].PendingUser, "公司/平台研发部/测试组"},
	} {
		if tc.user == nil || tc.user.Department == nil || tc.user.Department.FullPath != tc.want {
			t.Fatalf("primary department path missing, want %q", tc.want)
		}
		for _, department := range tc.user.Departments {
			if department.ID == *tc.user.DepartmentID && department.FullPath != tc.want {
				t.Fatalf("membership path=%q, want %q", department.FullPath, tc.want)
			}
		}
	}
}
