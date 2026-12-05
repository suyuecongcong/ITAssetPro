package handler

import (
	"testing"
	"time"

	"ITAssetPro/internal/model"
)

func TestBuildITAssetAnomalies_FlagsInactiveResponsibleUser(t *testing.T) {
	inactiveUserID := int64(7)
	inactive := &model.User{ID: inactiveUserID, Status: model.UserStatusInactive}
	asset := model.ITAsset{
		ID:                1001,
		AssetNo:           "TY-MON-403400270009",
		Status:            model.ITAssetStatusInUse,
		ResponsibleUserID: &inactiveUserID,
		ResponsibleUser:   inactive,
	}

	anomalies := buildITAssetAnomalies(asset, assetAnomalyContext{})
	if !hasAnomalyFlag(anomalies, "responsible_user_inactive") {
		t.Fatalf("expected inactive responsible user anomaly, got %#v", anomalies)
	}
}

func TestBuildITAssetAnomalies_FlagsRegionDepartmentMismatch(t *testing.T) {
	deptID := int64(88)
	asset := model.ITAsset{
		ID:                      1002,
		AssetNo:                 "TY-MON-403400270009",
		Status:                  model.ITAssetStatusIdle,
		ResponsibleDepartmentID: &deptID,
		Location:                "武汉",
	}
	ctx := assetAnomalyContext{
		regionsByPrefix: map[string]model.PersonnelRegion{
			"0027": {Name: "武汉", CodePrefix: "0027", DepartmentID: 97},
		},
		regionsByName: map[string]model.PersonnelRegion{
			"武汉": {Name: "武汉", CodePrefix: "0027", DepartmentID: 97},
		},
		normalizedDepartmentByID: map[int64]int64{
			88: 88,
			97: 97,
		},
	}

	anomalies := buildITAssetAnomalies(asset, ctx)
	if !hasAnomalyFlag(anomalies, "region_department_mismatch") {
		t.Fatalf("expected region mismatch anomaly, got %#v", anomalies)
	}
}

func TestBuildITAssetAnomalies_DepartureHandoverLifecycle(t *testing.T) {
	now := time.Now()
	departed := &model.User{ID: 71, Status: model.UserStatusActive, WeComDepartedAt: &now}
	employed := &model.User{ID: 72, Status: model.UserStatusActive}
	for _, tc := range []struct {
		name, status string
		owner        *model.User
		want         bool
	}{
		{"retained departed account", model.ITAssetStatusInUse, departed, true},
		{"return awaiting confirmation", model.ITAssetStatusPendingReturn, departed, true},
		{"returned to stock", model.ITAssetStatusIdle, nil, false},
		{"transferred to employed user", model.ITAssetStatusInUse, employed, false},
		{"disposed", model.ITAssetStatusDisposed, departed, false},
		{"scrapped", model.ITAssetStatusScrapped, departed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			asset := model.ITAsset{Status: tc.status, ResponsibleUser: tc.owner}
			if tc.owner != nil {
				asset.ResponsibleUserID = &tc.owner.ID
			}
			anomalies := buildITAssetAnomalies(asset, assetAnomalyContext{})
			if got := hasAnomalyFlag(anomalies, "responsible_user_departed"); got != tc.want {
				t.Fatalf("anomalies=%#v, want departure %v", anomalies, tc.want)
			}
			if tc.want && anomalies[0].Label != "责任人已离职 · 设备待交接" {
				t.Fatalf("label=%s", anomalies[0].Label)
			}
		})
	}
}
