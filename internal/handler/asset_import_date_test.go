package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ITAssetPro/internal/model"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

func TestParseAssetImportDate(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  string
	}{
		{input: ""},
		{input: "  "},
		{input: "2028-09-15", want: "2028-09-15"},
		{input: "2028/09/15", want: "2028-09-15"},
		{input: "2028.09.15", want: "2028-09-15"},
		{input: "2028/9/15", want: "2028-09-15"},
		{input: "2027/9/11", want: "2027-09-11"},
		{input: "2028/9/5", want: "2028-09-05"},
		{input: "2028-9-5", want: "2028-09-05"},
		{input: "2028.9.5", want: "2028-09-05"},
		{input: " 2028/09/5 ", want: "2028-09-05"},
		{input: "2028/2/29", want: "2028-02-29"},
	} {
		t.Run(tc.input, func(t *testing.T) {
			got, err := parseDateValue(tc.input)
			if err != nil {
				t.Fatalf("parse %q: %v", tc.input, err)
			}
			if tc.want == "" {
				if got != nil {
					t.Fatalf("blank date parsed as %v", got)
				}
			} else if got == nil || got.Format("2006-01-02") != tc.want {
				t.Fatalf("parse %q = %v, want %s", tc.input, got, tc.want)
			}
		})
	}
	for _, input := range []string{"2027/2/29", "2028/2/30", "2028/13/1", "2028/0/1", "2028/9/0", "09/15/2028", "not a date"} {
		t.Run(input, func(t *testing.T) {
			if got, err := parseDateValue(input); err == nil {
				t.Fatalf("invalid date %q accepted as %v", input, got)
			}
		})
	}
}

func TestAssetExportReimportWarrantyDate(t *testing.T) {
	for _, mode := range []string{"preview", "commit"} {
		for _, dateKind := range []string{"exported text", "unpadded text", "Excel date cell"} {
			t.Run(mode+"/"+dateKind, func(t *testing.T) {
				db := withAssetImportChangeTestDB(t)
				operator := seedAssetImportOperator(t, db)
				asset := seedAssetImportExisting(t, db, "WARRANTY-001", "WARRANTY-SN-001", "ThinkPad", "机房")
				warranty := time.Date(2028, 9, 15, 0, 0, 0, 0, time.UTC)
				if err := db.Model(&asset).Update("warranty_end_date", warranty).Error; err != nil {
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
					t.Fatalf("export status=%d body=%s", export.Code, export.Body.String())
				}
				f, openErr := excelize.OpenReader(bytes.NewReader(export.Body.Bytes()))
				if openErr != nil {
					t.Fatal(openErr)
				}
				t.Cleanup(func() { _ = f.Close() })
				sheet := f.GetSheetName(0)
				// Simulate editing only the location, with Excel/WPS date formatting on save.
				if err := f.SetCellValue(sheet, "J2", "苏州-四楼机房"); err != nil {
					t.Fatal(err)
				}
				if dateKind == "unpadded text" {
					if err := f.SetCellValue(sheet, "R2", "2028/9/15"); err != nil {
						t.Fatal(err)
					}
				} else if dateKind == "Excel date cell" {
					if err := f.SetCellValue(sheet, "R2", warranty); err != nil {
						t.Fatal(err)
					}
					format := "yyyy/m/d"
					style, styleErr := f.NewStyle(&excelize.Style{CustomNumFmt: &format})
					if styleErr != nil {
						t.Fatal(styleErr)
					}
					if err := f.SetCellStyle(sheet, "R2", "R2", style); err != nil {
						t.Fatal(err)
					}
				}
				buf, writeErr := f.WriteToBuffer()
				if writeErr != nil {
					t.Fatal(writeErr)
				}
				recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, buf.Bytes(), map[string][]string{
					"mode": {mode}, "confirm_changes": {"all"},
				})
				if recorder.Code != http.StatusOK || response.Code != 0 || response.Data.FailCount != 0 || response.Data.UpdatedCount != 1 {
					t.Fatalf("reimport failed: status=%d body=%s", recorder.Code, recorder.Body.String())
				}
				if len(response.Data.ChangePreviews) != 1 || len(response.Data.ChangePreviews[0].Fields) != 1 || response.Data.ChangePreviews[0].Fields[0].Field != "location" {
					t.Fatalf("expected only location to change, got %+v", response.Data.ChangePreviews)
				}
				var saved model.ITAsset
				if err := db.First(&saved, asset.ID).Error; err != nil {
					t.Fatal(err)
				}
				wantLocation := "机房"
				if mode == "commit" {
					wantLocation = "苏州-四楼机房"
				}
				if saved.Location != wantLocation || saved.WarrantyEndDate == nil || saved.WarrantyEndDate.Format("2006-01-02") != "2028-09-15" {
					t.Fatalf("unexpected saved location=%q warranty=%v", saved.Location, saved.WarrantyEndDate)
				}
			})
		}
	}
}
