package handler

import (
	"fmt"
	"net/http"
	"testing"

	"ITAssetPro/internal/model"
)

func TestAssetImportQuota(t *testing.T) {
	for _, mode := range []string{"preview", "commit"} {
		for _, tc := range []struct {
			name         string
			currentCount int
			legacyCount  int
			updateCount  int
			newCount     int
			matchSNOnly  bool
			wantRejected bool
		}{
			{name: "update above quota", currentCount: 1001, legacyCount: 1000, updateCount: 1},
			{name: "match existing by serial number", currentCount: 1000, legacyCount: 1000, updateCount: 1, matchSNOnly: true},
			{name: "more than 1000 existing rows", currentCount: 1001, updateCount: 1001},
			{name: "mixed batch reaches quota", currentCount: 999, legacyCount: 999, updateCount: 1, newCount: 1},
			{name: "mixed batch exceeds quota", currentCount: 1000, updateCount: 1, newCount: 1, wantRejected: true},
		} {
			t.Run(mode+"/"+tc.name, func(t *testing.T) {
				db := withAssetImportChangeTestDB(t)
				operator := seedAssetImportOperator(t, db)
				assets := make([]model.ITAsset, tc.currentCount)
				for i := range assets {
					assets[i] = model.ITAsset{
						AssetNo: fmt.Sprintf("QUOTA-%04d", i), SN: fmt.Sprintf("QUOTA-SN-%04d", i),
						Name: "ThinkPad", Model: "ThinkPad", Category: model.CategoryNB,
						Ownership: model.ITAssetOwnershipPublic, Brand: "联想",
						Status: model.ITAssetStatusIdle, Location: "机房",
						Specifications: model.Specifications{CPU: "Intel i5", Memory: "16GB", Storage: "512GB SSD"},
					}
				}
				if err := db.CreateInBatches(&assets, 100).Error; err != nil {
					t.Fatalf("seed IT assets: %v", err)
				}
				if tc.legacyCount > 0 {
					legacy := make([]model.Asset, tc.legacyCount)
					for i := range legacy {
						legacy[i] = model.Asset{AssetNo: fmt.Sprintf("LEGACY-%04d", i), SN: fmt.Sprintf("LEGACY-SN-%04d", i)}
					}
					if err := db.CreateInBatches(&legacy, 100).Error; err != nil {
						t.Fatalf("seed legacy assets: %v", err)
					}
				}
				rows := make([][]string, 0, tc.updateCount+tc.newCount)
				for _, asset := range assets[:tc.updateCount] {
					assetNo := asset.AssetNo
					if tc.matchSNOnly {
						assetNo = "RENAMED-" + assetNo
					}
					rows = append(rows, assetImportChangeRow(assetNo, asset.SN, asset.Model, "苏州-四楼机房"))
				}
				for i := 0; i < tc.newCount; i++ {
					rows = append(rows, assetImportChangeRow(fmt.Sprintf("NEW-%04d", i), fmt.Sprintf("NEW-SN-%04d", i), "ThinkPad", "苏州-四楼机房"))
				}
				workbook := buildAssetImportChangeWorkbook(t, assetTemplateHeaders, rows...)
				recorder, response := performAssetImportChangeRequest(t, operator, model.RoleAdmin, workbook, map[string][]string{
					"mode": {mode}, "confirm_changes": {"all"},
				})
				if tc.wantRejected {
					if recorder.Code != http.StatusBadRequest {
						t.Fatalf("expected quota rejection, status=%d body=%s", recorder.Code, recorder.Body.String())
					}
				} else if recorder.Code != http.StatusOK || response.Code != 0 || response.Data.FailCount != 0 || response.Data.UpdatedCount != tc.updateCount || response.Data.NewCount != tc.newCount {
					t.Fatalf("expected %d updates and %d new assets, status=%d body=%s", tc.updateCount, tc.newCount, recorder.Code, recorder.Body.String())
				}
				wantCount := int64(tc.currentCount)
				wantUpdated := int64(0)
				if mode == "commit" && !tc.wantRejected {
					wantCount += int64(tc.newCount)
					wantUpdated = int64(tc.updateCount)
				}
				var count, updated, flows int64
				if err := db.Model(&model.ITAsset{}).Count(&count).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.Model(&model.ITAsset{}).Where("location = ? AND sn LIKE ?", "苏州-四楼机房", "QUOTA-SN-%").Count(&updated).Error; err != nil {
					t.Fatal(err)
				}
				if err := db.Model(&model.ITAssetFlow{}).Count(&flows).Error; err != nil {
					t.Fatal(err)
				}
				if count != wantCount || updated != wantUpdated {
					t.Fatalf("unexpected persisted assets: count=%d want=%d, updated=%d want=%d", count, wantCount, updated, wantUpdated)
				}
				wantFlows := int64(0)
				if mode == "commit" && !tc.wantRejected {
					wantFlows = int64(tc.updateCount + tc.newCount)
				}
				if flows != wantFlows {
					t.Fatalf("flow count=%d, want=%d", flows, wantFlows)
				}
			})
		}
	}
}
