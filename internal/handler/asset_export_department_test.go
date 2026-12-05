package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

func exportDepartmentWorkbook(t *testing.T, operator model.User, path string) *excelize.File {
	t.Helper()
	rec := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(rec)
	c.Request = httptest.NewRequest(http.MethodGet, path, nil)
	c.Set("user_id", operator.ID)
	c.Set("role", operator.Role)
	c.Set("roles", []string{operator.Role})
	NewAssetHandler().ExportData(c)
	if rec.Code != http.StatusOK {
		t.Fatalf("export status=%d body=%s", rec.Code, rec.Body.String())
	}
	book, err := excelize.OpenReader(bytes.NewReader(rec.Body.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = book.Close() })
	return book
}

func TestAssetExportExpandsPrimaryDepartmentHierarchyIntoColumns(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	root, platform, group, team := int64(1001), int64(1002), int64(1003), int64(1004)
	departments := []model.Department{
		{ID: root, Name: "苏州同元软控", Code: "D-ROOT"},
		{ID: platform, Name: "平台研发部", Code: "D-PLATFORM", ParentID: &root},
		{ID: group, Name: "Sysplorer组", Code: "D-GROUP", ParentID: &platform},
		{ID: team, Name: "引擎小组", Code: "D-TEAM", ParentID: &group},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatal(err)
	}
	for index, tc := range []struct {
		assetNo string
		primary *int64
		cached  *int64
	}{
		{"DEPT-THREE", &group, &platform},
		{"DEPT-TWO", &platform, &platform},
		{"DEPT-FOUR", &team, nil},
		{"DEPT-FALLBACK", nil, &group},
		{"DEPT-NONE", nil, nil},
	} {
		user := model.User{ID: int64(2001 + index), Username: tc.assetNo, RealName: tc.assetNo, DepartmentID: tc.primary, Status: model.UserStatusActive}
		if err := db.Create(&user).Error; err != nil {
			t.Fatal(err)
		}
		asset := seedAssetImportExisting(t, db, tc.assetNo, tc.assetNo+"-SN", "电脑", "机房")
		if err := db.Model(&asset).Updates(map[string]interface{}{"responsible_user_id": user.ID, "responsible_department_id": tc.cached}).Error; err != nil {
			t.Fatal(err)
		}
	}
	book := exportDepartmentWorkbook(t, operator, "/api/assets/export?fields=responsible,department,asset_no")
	rows, err := book.GetRows("资产清单")
	if err != nil {
		t.Fatal(err)
	}
	wantHeaders := []string{"责任人", "一级部门", "二级部门", "三级部门", "四级部门", "资产编号"}
	if !reflect.DeepEqual(rows[0], wantHeaders) {
		t.Fatalf("headers=%v, want %v", rows[0], wantHeaders)
	}
	wants := map[string][]string{
		"DEPT-THREE":    {"苏州同元软控", "平台研发部", "Sysplorer组", ""},
		"DEPT-TWO":      {"苏州同元软控", "平台研发部", "", ""},
		"DEPT-FOUR":     {"苏州同元软控", "平台研发部", "Sysplorer组", "引擎小组"},
		"DEPT-FALLBACK": {"苏州同元软控", "平台研发部", "Sysplorer组", ""},
		"DEPT-NONE":     {"", "", "", ""},
	}
	if len(rows) != len(wants)+1 {
		t.Fatalf("rows=%d, want %d", len(rows), len(wants)+1)
	}
	for _, row := range rows[1:] {
		if len(row) != len(wantHeaders) {
			t.Fatalf("unexpected row width: %v", row)
		}
		if want, ok := wants[row[5]]; !ok || !reflect.DeepEqual(row[1:5], want) {
			t.Fatalf("asset=%s departments=%v, want %v", row[5], row[1:5], want)
		}
	}
	filtered := exportDepartmentWorkbook(t, operator, "/api/assets/export?fields=asset_no,department&keyword=DEPT-TWO")
	filteredRows, err := filtered.GetRows("资产清单")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(filteredRows[0], []string{"资产编号", "一级部门", "二级部门"}) || len(filteredRows) != 2 {
		t.Fatalf("filtered export did not use its own hierarchy depth: %v", filteredRows)
	}
	withoutDepartment := exportDepartmentWorkbook(t, operator, "/api/assets/export?fields=asset_no,responsible")
	plainRows, err := withoutDepartment.GetRows("资产清单")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(plainRows[0], []string{"资产编号", "责任人"}) {
		t.Fatalf("unselected department columns leaked into export: %v", plainRows[0])
	}
}

func TestAssetHierarchyExportCanBeEditedAndImported(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	root, platform, group, team := int64(3001), int64(3002), int64(3003), int64(3004)
	departments := []model.Department{
		{ID: root, Name: "公司", Code: "R-ROOT"},
		{ID: platform, Name: "平台研发部", Code: "R-PLATFORM", ParentID: &root},
		{ID: group, Name: "研发组", Code: "R-GROUP", ParentID: &platform},
		{ID: team, Name: "引擎小组", Code: "R-TEAM", ParentID: &group},
		{ID: 3005, Name: "引擎小组", Code: "R-SAME-NAME", ParentID: &root},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatal(err)
	}
	user := model.User{ID: 4001, Username: "hierarchy-owner", RealName: "层级员工", DepartmentID: &team, Status: model.UserStatusActive}
	if err := db.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	asset := seedAssetImportExisting(t, db, "HIERARCHY-ROUNDTRIP", "HIERARCHY-ROUNDTRIP-SN", "电脑", "原机房")
	if err := db.Model(&asset).Updates(map[string]interface{}{"responsible_user_id": user.ID, "responsible_department_id": team, "status": model.ITAssetStatusInUse}).Error; err != nil {
		t.Fatal(err)
	}
	book := exportDepartmentWorkbook(t, operator, "/api/assets/export")
	rows, err := book.GetRows("资产清单")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows[0]) != len(assetExportFieldsDefault)+3 || rows[0][8] != "一级部门" || rows[0][11] != "四级部门" {
		t.Fatalf("default export did not expand the hierarchy: %v", rows[0])
	}
	locationColumn := 0
	for index, header := range rows[0] {
		if header == "存放位置" {
			locationColumn = index + 1
		}
	}
	if locationColumn == 0 {
		t.Fatal("location column missing")
	}
	cell, coordinateErr := excelize.CoordinatesToCellName(locationColumn, 2)
	if coordinateErr != nil {
		t.Fatal(coordinateErr)
	}
	if cellErr := book.SetCellValue("资产清单", cell, "新机房"); cellErr != nil {
		t.Fatal(cellErr)
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	rec, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, buf.Bytes(), map[string][]string{"mode": {"commit"}, "confirm_changes": {"all"}})
	if rec.Code != http.StatusOK || response.Code != 0 || response.Data.FailCount != 0 || response.Data.UpdatedCount != 1 {
		t.Fatalf("reimport status=%d body=%s", rec.Code, rec.Body.String())
	}
	if err := db.First(&asset, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if asset.Location != "新机房" || asset.ResponsibleDepartmentID == nil || *asset.ResponsibleDepartmentID != team || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != user.ID {
		t.Fatalf("reimport lost department hierarchy or responsibility: %#v", asset)
	}
}

func TestAssetDepartmentImportPreservesHierarchyIdentity(t *testing.T) {
	for _, tc := range []struct {
		name       string
		department int64
		lookalike  int64
		legacyName string
	}{
		{name: "single level root with duplicate leaf name", department: 5003, lookalike: 5002},
		{name: "legacy literal slash name", department: 5006, lookalike: 5005, legacyName: "A/B"},
		{name: "slash inside hierarchy component", department: 5007, lookalike: 5008},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db := withAssetImportChangeTestDB(t)
			operator := seedAssetImportOperator(t, db)
			otherRoot, rootA, childB := int64(5001), int64(5004), int64(5005)
			departments := []model.Department{
				{ID: otherRoot, Name: "其他公司", Code: "I-OTHER"},
				{ID: 5002, Name: "技术部", Code: "I-OTHER-TECH", ParentID: &otherRoot},
				{ID: 5003, Name: "技术部", Code: "I-ROOT-TECH"},
				{ID: rootA, Name: "A", Code: "I-A"},
				{ID: childB, Name: "B", Code: "I-B", ParentID: &rootA},
				{ID: 5006, Name: "A/B", Code: "I-SLASH-ROOT"},
				{ID: 5007, Name: "B/C", Code: "I-SLASH-CHILD", ParentID: &rootA},
				{ID: 5008, Name: "C", Code: "I-C", ParentID: &childB},
			}
			if err := db.Create(&departments).Error; err != nil {
				t.Fatal(err)
			}
			owner := model.User{ID: 6001, Username: "correct-owner", RealName: "重名员工", DepartmentID: &tc.department, Status: model.UserStatusActive}
			lookalike := model.User{ID: 6002, Username: "lookalike-owner", RealName: owner.RealName, DepartmentID: &tc.lookalike, Status: model.UserStatusActive}
			if err := db.Create(&[]model.User{owner, lookalike}).Error; err != nil {
				t.Fatal(err)
			}
			asset := seedAssetImportExisting(t, db, "DEPT-IDENTITY", "DEPT-IDENTITY-SN", "电脑", "原机房")
			if err := db.Model(&asset).Updates(map[string]interface{}{"responsible_user_id": owner.ID, "responsible_department_id": tc.department, "status": model.ITAssetStatusInUse}).Error; err != nil {
				t.Fatal(err)
			}
			var workbook []byte
			if tc.legacyName != "" {
				row := assetImportChangeRow(asset.AssetNo, asset.SN, asset.Model, "新机房")
				row[5], row[7], row[8] = "在用", owner.RealName, tc.legacyName
				workbook = buildAssetImportChangeWorkbook(t, assetTemplateHeaders, row)
			} else {
				book := exportDepartmentWorkbook(t, operator, "/api/assets/export")
				rows, err := book.GetRows("资产清单")
				if err != nil {
					t.Fatal(err)
				}
				for column, header := range rows[0] {
					if header != "存放位置" {
						continue
					}
					cell, coordinateErr := excelize.CoordinatesToCellName(column+1, 2)
					if coordinateErr != nil {
						t.Fatal(coordinateErr)
					}
					if cellErr := book.SetCellValue("资产清单", cell, "新机房"); cellErr != nil {
						t.Fatal(cellErr)
					}
				}
				buffer, err := book.WriteToBuffer()
				if err != nil {
					t.Fatal(err)
				}
				workbook = buffer.Bytes()
			}
			rec, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {"commit"}, "confirm_changes": {"all"}})
			if rec.Code != http.StatusOK || response.Code != 0 || response.Data.FailCount != 0 || response.Data.UpdatedCount != 1 {
				t.Fatalf("import status=%d body=%s", rec.Code, rec.Body.String())
			}
			if err := db.First(&asset, asset.ID).Error; err != nil {
				t.Fatal(err)
			}
			if asset.Location != "新机房" || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != owner.ID || asset.ResponsibleDepartmentID == nil || *asset.ResponsibleDepartmentID != tc.department {
				t.Fatalf("import changed department or owner: user=%v department=%v location=%s", asset.ResponsibleUserID, asset.ResponsibleDepartmentID, asset.Location)
			}
		})
	}
}

func TestAssetExportIncludesPendingAssigneeAndPrimaryDepartment(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	root, region, leaf := int64(7001), int64(7002), int64(38)
	departments := []model.Department{
		{ID: root, Name: "苏州同元软控", Code: "P-ROOT"},
		{ID: region, Name: "北方区域公司", Code: "P-REGION", ParentID: &root},
		{ID: leaf, Name: "北区知识工程部", Code: "P-LEAF", ParentID: &region},
	}
	if err := db.Create(&departments).Error; err != nil {
		t.Fatal(err)
	}
	pending := model.User{ID: 38, Username: "pending-owner", RealName: "赵虎", DepartmentID: &leaf, Status: model.UserStatusActive}
	current := model.User{ID: 37, Username: "current-owner", RealName: "原责任人", DepartmentID: &region, Status: model.UserStatusActive}
	if err := db.Create(&[]model.User{pending, current}).Error; err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		assetNo string
		status  string
		current *int64
	}{
		{"TY-DZ-0411", model.ITAssetStatusPendingAccept, nil},
		{"PENDING-TRANSFER", model.ITAssetStatusInUse, &current.ID},
	} {
		asset := seedAssetImportExisting(t, db, tc.assetNo, tc.assetNo+"-SN", "电脑", "机房")
		if err := db.Model(&asset).Updates(map[string]interface{}{
			"status": tc.status, "responsible_user_id": tc.current, "responsible_department_id": &region,
			"pending_user_id": pending.ID, "pending_department_id": region,
		}).Error; err != nil {
			t.Fatal(err)
		}
	}
	book := exportDepartmentWorkbook(t, operator, "/api/assets/export?fields=asset_no,responsible,department")
	rows, err := book.GetRows("资产清单")
	if err != nil {
		t.Fatal(err)
	}
	wantHeaders := []string{"资产编号", "责任人", "一级部门", "二级部门", "三级部门"}
	if !reflect.DeepEqual(rows[0], wantHeaders) || len(rows) != 3 {
		t.Fatalf("pending export headers or rows incorrect: %v", rows)
	}
	for _, row := range rows[1:] {
		want := []string{row[0], "赵虎", "苏州同元软控", "北方区域公司", "北区知识工程部"}
		if !reflect.DeepEqual(row, want) {
			t.Fatalf("pending assignment exported incorrectly: got %v, want %v", row, want)
		}
	}
}

func TestAssetExportPendingAssigneeReimportPreservesOwnership(t *testing.T) {
	for _, mode := range []string{"preview", "commit"} {
		for _, status := range []string{model.ITAssetStatusPendingAccept, model.ITAssetStatusInUse} {
			t.Run(mode+"/"+status, func(t *testing.T) {
				db := withAssetImportChangeTestDB(t)
				operator := seedAssetImportOperator(t, db)
				root, leaf := int64(8001), int64(8002)
				if err := db.Create(&[]model.Department{
					{ID: root, Name: "公司", Code: "PR-ROOT"},
					{ID: leaf, Name: "待接收部门", Code: "PR-LEAF", ParentID: &root},
				}).Error; err != nil {
					t.Fatal(err)
				}
				pending := model.User{ID: 9001, Username: "pending-roundtrip", RealName: "待接收员工", DepartmentID: &leaf, Status: model.UserStatusActive}
				current := model.User{ID: 9002, Username: "current-roundtrip", RealName: "原领用员工", DepartmentID: &root, Status: model.UserStatusActive}
				if err := db.Create(&[]model.User{pending, current}).Error; err != nil {
					t.Fatal(err)
				}
				var currentUser, currentDepartment *int64
				if status == model.ITAssetStatusInUse {
					currentUser, currentDepartment = &current.ID, &root
				}
				asset := seedAssetImportExisting(t, db, "PENDING-OWNER-ROUNDTRIP", "PENDING-OWNER-ROUNDTRIP-SN", "电脑", "原机房")
				if err := db.Model(&asset).Updates(map[string]interface{}{
					"status": status, "responsible_user_id": currentUser, "responsible_department_id": currentDepartment,
					"pending_user_id": pending.ID, "pending_department_id": leaf, "pending_location": "待接收机房",
				}).Error; err != nil {
					t.Fatal(err)
				}
				book := exportDepartmentWorkbook(t, operator, "/api/assets/export")
				rows, err := book.GetRows("资产清单")
				if err != nil {
					t.Fatal(err)
				}
				for column, header := range rows[0] {
					if header == "责任人" && rows[1][column] != pending.RealName {
						t.Fatalf("pending name missing from export: %v", rows[1])
					}
					if header == "存放位置" {
						cell, coordinateErr := excelize.CoordinatesToCellName(column+1, 2)
						if coordinateErr != nil {
							t.Fatal(coordinateErr)
						}
						if cellErr := book.SetCellValue("资产清单", cell, "新机房"); cellErr != nil {
							t.Fatal(cellErr)
						}
					}
				}
				buffer, err := book.WriteToBuffer()
				if err != nil {
					t.Fatal(err)
				}
				rec, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, buffer.Bytes(), map[string][]string{"mode": {mode}, "confirm_changes": {"all"}})
				if rec.Code != http.StatusOK || response.Code != 0 || response.Data.FailCount != 0 || response.Data.UpdatedCount != 1 {
					t.Fatalf("reimport status=%d body=%s", rec.Code, rec.Body.String())
				}
				if len(response.Data.ChangePreviews) != 1 || len(response.Data.ChangePreviews[0].Fields) != 1 || response.Data.ChangePreviews[0].Fields[0].Field != "location" {
					t.Fatalf("reimport changed ownership: %+v", response.Data.ChangePreviews)
				}
				if err := db.First(&asset, asset.ID).Error; err != nil {
					t.Fatal(err)
				}
				wantLocation := "原机房"
				if mode == "commit" {
					wantLocation = "新机房"
				}
				if asset.Location != wantLocation || asset.Status != status || !sameAssetImportInt64Ptr(asset.ResponsibleUserID, currentUser) || !sameAssetImportInt64Ptr(asset.ResponsibleDepartmentID, currentDepartment) || asset.PendingUserID == nil || *asset.PendingUserID != pending.ID || asset.PendingDepartmentID == nil || *asset.PendingDepartmentID != leaf || asset.PendingLocation != "待接收机房" {
					t.Fatalf("reimport changed workflow or ownership: %+v", asset)
				}
			})
		}
	}
}

func TestAssetPendingExportReimportDepartmentScope(t *testing.T) {
	for _, mode := range []string{"preview", "commit"} {
		for _, scenario := range []string{"unchanged pending recipient", "unrelated asset", "changed recipient", "changed status", "new asset"} {
			t.Run(mode+"/"+scenario, func(t *testing.T) {
				db := withAssetImportChangeTestDB(t)
				if err := db.AutoMigrate(&model.DepartmentRoleAssignment{}, &model.DepartmentITEngineerAssignment{}, &model.UserDepartmentAssignment{}); err != nil {
					t.Fatal(err)
				}
				admin := seedAssetImportOperator(t, db)
				company, source, destination, unrelated := int64(10001), int64(10002), int64(10003), int64(10004)
				if err := db.Create(&[]model.Department{
					{ID: company, Name: "公司", Code: "S-COMPANY"},
					{ID: source, Name: "原部门", Code: "S-SOURCE", ParentID: &company},
					{ID: destination, Name: "接收部门", Code: "S-DESTINATION", ParentID: &company},
					{ID: unrelated, Name: "无关部门", Code: "S-UNRELATED", ParentID: &company},
				}).Error; err != nil {
					t.Fatal(err)
				}
				currentDepartment := source
				if scenario == "unrelated asset" {
					currentDepartment = unrelated
				}
				engineer := model.User{ID: 11001, Username: "source-engineer", RealName: "原部门工程师", Role: model.RoleITEngineer, DepartmentID: &source, Status: model.UserStatusActive}
				current := model.User{ID: 11002, Username: "source-user", RealName: "原部门员工", DepartmentID: &currentDepartment, Status: model.UserStatusActive}
				pending := model.User{ID: 11003, Username: "destination-user", RealName: "接收员工", DepartmentID: &destination, Status: model.UserStatusActive}
				other := model.User{ID: 11004, Username: "another-user", RealName: "另一个员工", DepartmentID: &destination, Status: model.UserStatusActive}
				if err := db.Create(&[]model.User{engineer, current, pending, other}).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.Create(&model.DepartmentRoleAssignment{UserID: engineer.ID, DepartmentID: source, Role: model.RoleITEngineer}).Error; err != nil {
					t.Fatal(err)
				}
				asset := seedAssetImportExisting(t, db, "SCOPED-PENDING", "SCOPED-PENDING-SN", "电脑", "原机房")
				if err := db.Model(&asset).Updates(map[string]interface{}{
					"status": model.ITAssetStatusInUse, "responsible_user_id": current.ID, "responsible_department_id": currentDepartment,
					"pending_user_id": pending.ID, "pending_department_id": destination,
				}).Error; err != nil {
					t.Fatal(err)
				}
				exporter := engineer
				if scenario == "unrelated asset" {
					exporter = admin
				}
				book := exportDepartmentWorkbook(t, exporter, "/api/assets/export")
				rows, err := book.GetRows("资产清单")
				if err != nil {
					t.Fatal(err)
				}
				if len(rows) != 2 {
					t.Fatalf("expected one asset in scoped export: %v", rows)
				}
				for column, header := range rows[0] {
					value := ""
					switch {
					case header == "存放位置":
						value = "新机房"
					case header == "责任人" && scenario == "changed recipient":
						value = other.RealName
					case header == "状态" && scenario == "changed status":
						value = "待接受"
					case header == "资产编号" && scenario == "new asset":
						value = "NEW-PENDING"
					case header == "序列号" && scenario == "new asset":
						value = "NEW-PENDING-SN"
					}
					if value == "" {
						continue
					}
					cell, coordinateErr := excelize.CoordinatesToCellName(column+1, 2)
					if coordinateErr != nil {
						t.Fatal(coordinateErr)
					}
					if cellErr := book.SetCellValue("资产清单", cell, value); cellErr != nil {
						t.Fatal(cellErr)
					}
				}
				buffer, err := book.WriteToBuffer()
				if err != nil {
					t.Fatal(err)
				}
				rec, response := performAssetImportChangeRequest(t, engineer, engineer.Role, buffer.Bytes(), map[string][]string{"mode": {mode}, "confirm_changes": {"all"}})
				if rec.Code != http.StatusOK || response.Code != 0 {
					t.Fatalf("scoped import status=%d body=%s", rec.Code, rec.Body.String())
				}
				wantLocation := "原机房"
				if scenario == "unchanged pending recipient" {
					if response.Data.FailCount != 0 || response.Data.UpdatedCount != 1 {
						t.Fatalf("own exported asset rejected: %s", rec.Body.String())
					}
					if mode == "commit" {
						wantLocation = "新机房"
					}
				} else if response.Data.FailCount != 1 || response.Data.UpdatedCount != 0 || response.Data.NewCount != 0 {
					t.Fatalf("out-of-scope import accepted: %s", rec.Body.String())
				}
				if err := db.First(&asset, asset.ID).Error; err != nil {
					t.Fatal(err)
				}
				if asset.Location != wantLocation || asset.Status != model.ITAssetStatusInUse || asset.ResponsibleUserID == nil || *asset.ResponsibleUserID != current.ID || asset.ResponsibleDepartmentID == nil || *asset.ResponsibleDepartmentID != currentDepartment || asset.PendingUserID == nil || *asset.PendingUserID != pending.ID || asset.PendingDepartmentID == nil || *asset.PendingDepartmentID != destination {
					t.Fatalf("scoped reimport changed ownership or workflow: %+v", asset)
				}
			})
		}
	}
}

func TestAssetExportLeavesMissingValuesAsBlankCells(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	operator := seedAssetImportOperator(t, db)
	asset := seedAssetImportExisting(t, db, "BLANK-EXPORT", "BLANK-EXPORT-SN", "电脑", "39")
	book := exportDepartmentWorkbook(t, operator, "/api/assets/export?fields=asset_no,responsible,department,location,invoice_no,warranty_years,original_value")
	for _, cell := range []string{"B2", "C2", "E2"} {
		value, err := book.GetCellValue("资产清单", cell)
		if err != nil || value != "" {
			t.Fatalf("missing value %s=%q, err=%v", cell, value, err)
		}
		cellType, err := book.GetCellType("资产清单", cell)
		if err != nil || cellType == excelize.CellTypeSharedString {
			t.Errorf("missing value %s is stored as a shared string reference (type=%v, err=%v); previews can display its index", cell, cellType, err)
		}
	}
	for cell, want := range map[string]string{"A2": asset.AssetNo, "D2": "39", "F2": "0", "G2": "0"} {
		value, err := book.GetCellValue("资产清单", cell)
		if err != nil || value != want {
			t.Errorf("nonempty value %s=%q, want %q, err=%v", cell, value, want, err)
		}
	}
}
