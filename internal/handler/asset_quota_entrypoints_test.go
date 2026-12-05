package handler

import (
	"fmt"
	"net/http"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

func seedITAssetQuotaTestRows(t *testing.T, db *gorm.DB, count int) []model.ITAsset {
	t.Helper()
	assets := make([]model.ITAsset, count)
	for i := range assets {
		assets[i] = model.ITAsset{
			AssetNo: fmt.Sprintf("ENTRY-%04d", i), SN: fmt.Sprintf("ENTRY-SN-%04d", i),
			Category: model.CategoryNB, Name: "Quota fixture", Status: model.ITAssetStatusIdle, Location: "机房",
		}
	}
	if err := db.CreateInBatches(&assets, 100).Error; err != nil {
		t.Fatalf("seed IT quota assets: %v", err)
	}
	return assets
}

func TestITAssetQuotaCreationEntryPoints(t *testing.T) {
	for _, entry := range []string{"manual", "open API"} {
		for _, initialCount := range []int{999, 1000, 1001} {
			t.Run(fmt.Sprintf("%s/count_%d", entry, initialCount), func(t *testing.T) {
				db := withAssetImportChangeTestDB(t)
				operator := seedAssetImportOperator(t, db)
				assets := seedITAssetQuotaTestRows(t, db, initialCount+1)
				// Deleted assets do not consume the active asset quota.
				if err := db.Delete(&assets[len(assets)-1]).Error; err != nil {
					t.Fatal(err)
				}
				for attempt := 0; attempt < 2; attempt++ {
					c, rec := newOpenAPIAssetContext(http.MethodPost, "/api/assets", map[string]interface{}{
						"asset_no": fmt.Sprintf("QUOTA-NEW-%d", attempt), "sn": fmt.Sprintf("QUOTA-NEW-SN-%d", attempt),
						"category": model.CategoryNB, "name": "New notebook", "location": "机房",
					}, model.StringList{model.CategoryNB})
					c.Set("user_id", operator.ID)
					c.Set("role", model.RoleAdmin)
					c.Set("roles", []string{model.RoleAdmin})
					if entry == "manual" {
						NewAssetHandler().Create(c)
					} else {
						NewOpenAPIHandler().PushAsset(c)
					}
					wantStatus := http.StatusBadRequest
					if initialCount == 999 && attempt == 0 {
						wantStatus = http.StatusOK
					}
					if rec.Code != wantStatus {
						t.Fatalf("attempt=%d status=%d want=%d body=%s", attempt, rec.Code, wantStatus, rec.Body.String())
					}
				}
				var count int64
				if err := db.Model(&model.ITAsset{}).Count(&count).Error; err != nil {
					t.Fatal(err)
				}
				wantCount := int64(initialCount)
				if initialCount == 999 {
					wantCount = 1000
				}
				if count != wantCount {
					t.Fatalf("asset count=%d, want %d", count, wantCount)
				}
			})
		}
	}
}

func TestITAssetQuotaAllowsUpdatesAboveLimit(t *testing.T) {
	for _, entry := range []string{"manual", "open API"} {
		t.Run(entry, func(t *testing.T) {
			db := withAssetImportChangeTestDB(t)
			operator := seedAssetImportOperator(t, db)
			assets := seedITAssetQuotaTestRows(t, db, 1001)
			c, rec := newOpenAPIAssetContext(http.MethodPut, "/api/assets/1", map[string]interface{}{
				"asset_no": assets[0].AssetNo, "location": "苏州-四楼机房",
			}, model.StringList{model.CategoryNB})
			c.Set("user_id", operator.ID)
			c.Set("role", model.RoleAdmin)
			c.Set("roles", []string{model.RoleAdmin})
			if entry == "manual" {
				c.AddParam("id", fmt.Sprint(assets[0].ID))
				NewAssetHandler().Update(c)
			} else {
				NewOpenAPIHandler().PushAsset(c)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("update at quota failed: status=%d body=%s", rec.Code, rec.Body.String())
			}
			var saved model.ITAsset
			if err := db.First(&saved, assets[0].ID).Error; err != nil {
				t.Fatal(err)
			}
			if saved.Location != "苏州-四楼机房" {
				t.Fatalf("location=%q", saved.Location)
			}
		})
	}
}

func TestLicenseStatusUsesCurrentITAssetCount(t *testing.T) {
	db := withAssetImportChangeTestDB(t)
	assets := seedITAssetQuotaTestRows(t, db, 1002)
	if err := db.Delete(&assets[len(assets)-1]).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Asset{AssetNo: "LEGACY-ONLY", SN: "LEGACY-ONLY-SN"}).Error; err != nil {
		t.Fatal(err)
	}
	c, rec := newOpenAPIAssetContext(http.MethodGet, "/api/license/status", nil, nil)
	NewLicenseHandler().GetStatus(c)
	payload := decodeOpenAPIResponse(t, rec)
	if rec.Code != http.StatusOK || responseCode(t, payload) != 0 {
		t.Fatalf("license status failed: %s", rec.Body.String())
	}
	data := payload["data"].(map[string]interface{})
	if data["asset_count"] != float64(1001) || data["asset_limit"] != float64(1000) {
		t.Fatalf("license usage should report 1001/1000, got %v", data)
	}
}
