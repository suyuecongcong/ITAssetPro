package handler

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

func TestMapAssetImportPendingStatus(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{"待接受", model.ITAssetStatusPendingAccept},
		{"待接收", model.ITAssetStatusPendingAccept},
		{"pending_accept", model.ITAssetStatusPendingAccept},
		{" PENDING_ACCEPT ", model.ITAssetStatusPendingAccept},
		{"待归还", model.ITAssetStatusPendingReturn},
		{"待归还确认", model.ITAssetStatusPendingReturn},
		{"pending_return", model.ITAssetStatusPendingReturn},
		{" PENDING_RETURN ", model.ITAssetStatusPendingReturn},
		{"闲置", model.ITAssetStatusIdle},
		{"在用", model.ITAssetStatusInUse},
		{"维修中", model.ITAssetStatusMaintenance},
		{"已报废", model.ITAssetStatusScrapped},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := mapStatus(tc.input)
			if err != nil || got != tc.want {
				t.Fatalf("mapStatus(%q) = %q, %v; want %q", tc.input, got, err, tc.want)
			}
		})
	}
	for _, input := range []string{"", " ", "未知状态", "pending"} {
		t.Run("invalid/"+input, func(t *testing.T) {
			if got, err := mapStatus(input); err == nil {
				t.Fatalf("invalid status %q accepted as %q", input, got)
			}
		})
	}
}

func TestAssetImportCreatesPendingStatuses(t *testing.T) {
	for _, mode := range []string{"preview", "commit"} {
		t.Run(mode, func(t *testing.T) {
			db := withAssetImportChangeTestDB(t)
			operator := seedAssetImportOperator(t, db)
			var rows [][]string
			statuses := []string{"待接受", "待归还", "待归还确认", "pending_accept", "pending_return"}
			for i, status := range statuses {
				row := assetImportChangeRow(fmt.Sprintf("PENDING-%d", i), fmt.Sprintf("PENDING-SN-%d", i), "ThinkPad", "机房")
				row[5] = status
				rows = append(rows, row)
			}
			workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders, rows...)
			recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{"mode": {mode}})
			if recorder.Code != http.StatusOK || response.Code != 0 || response.Data.FailCount != 0 || response.Data.NewCount != len(rows) {
				t.Fatalf("import failed: status=%d body=%s", recorder.Code, recorder.Body.String())
			}
			var saved []model.ITAsset
			if err := db.Order("asset_no").Find(&saved).Error; err != nil {
				t.Fatal(err)
			}
			if mode == "preview" {
				if len(saved) != 0 {
					t.Fatalf("preview created %d assets", len(saved))
				}
				return
			}
			if len(saved) != len(rows) {
				t.Fatalf("created %d assets, want %d", len(saved), len(rows))
			}
			for i, want := range []string{model.ITAssetStatusPendingAccept, model.ITAssetStatusPendingReturn, model.ITAssetStatusPendingReturn, model.ITAssetStatusPendingAccept, model.ITAssetStatusPendingReturn} {
				if saved[i].Status != want {
					t.Errorf("asset %s status = %q, want %q", saved[i].AssetNo, saved[i].Status, want)
				}
			}
		})
	}
}

func TestAssetExportReimportPendingStatus(t *testing.T) {
	for _, mode := range []string{"preview", "commit"} {
		for _, status := range []string{model.ITAssetStatusPendingAccept, model.ITAssetStatusPendingReturn} {
			t.Run(mode+"/"+status, func(t *testing.T) {
				db := withAssetImportChangeTestDB(t)
				operator := seedAssetImportOperator(t, db)
				asset := seedAssetImportExisting(t, db, "PENDING-ROUNDTRIP", "PENDING-ROUNDTRIP-SN", "ThinkPad", "机房")
				requestedAt := time.Date(2026, 10, 20, 8, 0, 0, 0, time.UTC)
				if err := db.Model(&asset).Updates(map[string]interface{}{
					"status": status, "pending_user_id": operator.ID, "pending_department_id": int64(123),
					"pending_location": "待接收位置", "return_requested_by_id": operator.ID,
					"return_request_remark": "归还申请备注", "return_requested_at": requestedAt,
				}).Error; err != nil {
					t.Fatal(err)
				}
				gin.SetMode(gin.TestMode)
				export := httptest.NewRecorder()
				c, _ := gin.CreateTestContext(export)
				c.Request = httptest.NewRequest(http.MethodGet, "/api/assets/export", nil)
				c.Set("user_id", operator.ID)
				c.Set("role", model.RoleAdmin)
				c.Set("roles", []string{model.RoleAdmin})
				NewAssetHandler().ExportData(c)
				if export.Code != http.StatusOK {
					t.Fatalf("export failed: status=%d body=%s", export.Code, export.Body.String())
				}
				f, openErr := excelize.OpenReader(bytes.NewReader(export.Body.Bytes()))
				if openErr != nil {
					t.Fatal(openErr)
				}
				t.Cleanup(func() { _ = f.Close() })
				sheet := f.GetSheetName(0)
				if err := f.SetCellValue(sheet, "J2", "苏州4楼机房"); err != nil {
					t.Fatal(err)
				}
				buf, writeErr := f.WriteToBuffer()
				if writeErr != nil {
					t.Fatal(writeErr)
				}
				recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, buf.Bytes(), map[string][]string{"mode": {mode}, "confirm_changes": {"all"}})
				if recorder.Code != http.StatusOK || response.Code != 0 || response.Data.FailCount != 0 || response.Data.UpdatedCount != 1 {
					t.Fatalf("reimport failed: status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				if len(response.Data.ChangePreviews) != 1 || len(response.Data.ChangePreviews[0].Fields) != 1 || response.Data.ChangePreviews[0].Fields[0].Field != "location" {
					t.Fatalf("expected only location change, got %+v", response.Data.ChangePreviews)
				}
				var saved model.ITAsset
				if err := db.First(&saved, asset.ID).Error; err != nil {
					t.Fatal(err)
				}
				wantLocation := "机房"
				if mode == "commit" {
					wantLocation = "苏州4楼机房"
				}
				if saved.Status != status || saved.Location != wantLocation || saved.PendingUserID == nil || *saved.PendingUserID != operator.ID || saved.PendingDepartmentID == nil || *saved.PendingDepartmentID != 123 || saved.PendingLocation != "待接收位置" || saved.ReturnRequestedByID == nil || *saved.ReturnRequestedByID != operator.ID || saved.ReturnRequestRemark != "归还申请备注" || saved.ReturnRequestedAt == nil || !saved.ReturnRequestedAt.Equal(requestedAt) {
					t.Fatalf("status, location or pending workflow fields changed unexpectedly: %+v", saved)
				}
			})
		}
	}
}
