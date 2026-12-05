package handler

import (
	"strconv"
	"strings"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

func createRepairCompletionFixture(t *testing.T, db *gorm.DB, fixtureID int64, assetStatus, requestCategory string) (model.WorkflowInstance, model.ITAsset, model.ITRepairOrder, int64) {
	t.Helper()

	operatorID := fixtureID + 1000
	departmentID := fixtureID + 2000
	user := lifecycleUser(operatorID, "repair_operator_"+strconv.FormatInt(fixtureID, 10), model.RoleITEngineer, departmentID)
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create operator: %v", err)
	}

	asset := model.ITAsset{
		ID:                fixtureID,
		AssetNo:           "IT-REPAIR-" + strconv.FormatInt(fixtureID, 10),
		Category:          model.CategoryPC,
		Name:              "Repair completion fixture",
		SN:                "SN-REPAIR-" + strconv.FormatInt(fixtureID, 10),
		Status:            assetStatus,
		ResponsibleUserID: &operatorID,
	}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatalf("create asset: %v", err)
	}

	repair := model.ITRepairOrder{
		ID:               fixtureID + 100,
		OrderNo:          "WX-REPAIR-" + strconv.FormatInt(fixtureID, 10),
		Status:           model.ITOrderStatusPending,
		AssetID:          asset.ID,
		FaultDescription: "mainboard failure",
		RepairType:       model.ITRepairTypeManual,
		RequestCategory:  requestCategory,
		ApplicantID:      operatorID,
	}
	if err := db.Create(&repair).Error; err != nil {
		t.Fatalf("create repair order: %v", err)
	}

	workflow := model.WorkflowInstance{
		ID:           "wf-repair-complete-" + strconv.FormatInt(fixtureID, 10),
		AssetType:    model.AssetTypeIT,
		BusinessType: model.BusinessTypeRepair,
		BusinessID:   asset.ID,
		CurrentStep:  2,
		TotalSteps:   2,
		Status:       model.WorkflowStatusCompleted,
		InitiatorID:  operatorID,
		FormData: model.FormData{
			"repair_id":        strconv.FormatInt(repair.ID, 10),
			"asset_id":         strconv.FormatInt(asset.ID, 10),
			"request_category": requestCategory,
		},
	}
	return workflow, asset, repair, operatorID
}

func loadRepairCompletionState(t *testing.T, db *gorm.DB, assetID, repairID int64) (model.ITAsset, model.ITRepairOrder) {
	t.Helper()
	var asset model.ITAsset
	if err := db.First(&asset, assetID).Error; err != nil {
		t.Fatalf("load asset: %v", err)
	}
	var repair model.ITRepairOrder
	if err := db.First(&repair, repairID).Error; err != nil {
		t.Fatalf("load repair order: %v", err)
	}
	return asset, repair
}

func TestCompleteRepairWorkflowRestoresAssetStatus(t *testing.T) {
	t.Run("normal repair completion restores maintenance asset to in use", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		workflow, asset, repair, operatorID := createRepairCompletionFixture(t, db, 3101, model.ITAssetStatusMaintenance, model.ITRepairCategoryRepair)

		err := executeWorkflowActionServiceForTest(t, db, &workflow, operatorID, model.RoleITEngineer, map[string]interface{}{
			"handle_result": "mainboard replaced",
		})
		if err != nil {
			t.Fatalf("complete repair workflow: %v", err)
		}

		storedAsset, storedRepair := loadRepairCompletionState(t, db, asset.ID, repair.ID)
		if storedAsset.Status != model.ITAssetStatusInUse {
			t.Fatalf("asset status = %q, want %q", storedAsset.Status, model.ITAssetStatusInUse)
		}
		if storedRepair.Status != model.ITOrderStatusCompleted || storedRepair.HandleResult != "mainboard replaced" {
			t.Fatalf("repair order after completion = %#v", storedRepair)
		}
	})

	t.Run("normal upgrade completion restores maintenance asset and updates specifications", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		workflow, asset, repair, operatorID := createRepairCompletionFixture(t, db, 3201, model.ITAssetStatusMaintenance, model.ITRepairCategoryUpgrade)

		err := executeWorkflowActionServiceForTest(t, db, &workflow, operatorID, model.RoleITEngineer, map[string]interface{}{
			"update_memory": "32 GB",
		})
		if err != nil {
			t.Fatalf("complete upgrade workflow: %v", err)
		}

		storedAsset, storedRepair := loadRepairCompletionState(t, db, asset.ID, repair.ID)
		if storedAsset.Status != model.ITAssetStatusInUse {
			t.Fatalf("asset status = %q, want %q", storedAsset.Status, model.ITAssetStatusInUse)
		}
		if storedAsset.Specifications.Memory != "32 GB" || storedRepair.UpdateMemory != "32 GB" {
			t.Fatalf("specifications were not synchronized: asset=%#v repair=%#v", storedAsset.Specifications, storedRepair)
		}
	})

	t.Run("boundary already in use asset remains in use", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		workflow, asset, repair, operatorID := createRepairCompletionFixture(t, db, 3301, model.ITAssetStatusInUse, model.ITRepairCategoryRepair)

		if err := executeWorkflowActionServiceForTest(t, db, &workflow, operatorID, model.RoleITEngineer, map[string]interface{}{}); err != nil {
			t.Fatalf("complete repair workflow: %v", err)
		}

		storedAsset, _ := loadRepairCompletionState(t, db, asset.ID, repair.ID)
		if storedAsset.Status != model.ITAssetStatusInUse {
			t.Fatalf("asset status = %q, want %q", storedAsset.Status, model.ITAssetStatusInUse)
		}
	})

	t.Run("boundary nil optional form data still restores asset", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		workflow, asset, repair, operatorID := createRepairCompletionFixture(t, db, 3401, model.ITAssetStatusMaintenance, model.ITRepairCategoryRepair)

		if err := executeWorkflowActionServiceForTest(t, db, &workflow, operatorID, model.RoleITEngineer, nil); err != nil {
			t.Fatalf("complete repair workflow with nil form data: %v", err)
		}

		storedAsset, _ := loadRepairCompletionState(t, db, asset.ID, repair.ID)
		if storedAsset.Status != model.ITAssetStatusInUse {
			t.Fatalf("asset status = %q, want %q", storedAsset.Status, model.ITAssetStatusInUse)
		}
	})

	t.Run("boundary repair order asset wins over stale workflow asset id", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		workflow, asset, repair, operatorID := createRepairCompletionFixture(t, db, 3501, model.ITAssetStatusMaintenance, model.ITRepairCategoryRepair)
		workflow.BusinessID = asset.ID + 99
		workflow.FormData["asset_id"] = strconv.FormatInt(asset.ID+99, 10)

		if err := executeWorkflowActionServiceForTest(t, db, &workflow, operatorID, model.RoleITEngineer, map[string]interface{}{}); err != nil {
			t.Fatalf("complete repair workflow with stale workflow asset id: %v", err)
		}

		storedAsset, _ := loadRepairCompletionState(t, db, asset.ID, repair.ID)
		if storedAsset.Status != model.ITAssetStatusInUse {
			t.Fatalf("repair asset status = %q, want %q", storedAsset.Status, model.ITAssetStatusInUse)
		}
	})

	t.Run("error nil workflow is rejected", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		err := executeWorkflowActionServiceForTest(t, db, nil, 3601, model.RoleITEngineer, map[string]interface{}{})
		if err == nil || !strings.Contains(err.Error(), "workflow id is required") {
			t.Fatalf("error = %v, want nil-workflow error", err)
		}
	})

	t.Run("error missing repair id is rejected", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		workflow := model.WorkflowInstance{ID: "wf-missing-repair-id", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeRepair, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2, FormData: model.FormData{}}
		err := executeWorkflowActionServiceForTest(t, db, &workflow, 3701, model.RoleITEngineer, map[string]interface{}{})
		if err == nil || !strings.Contains(err.Error(), "missing repair_id") {
			t.Fatalf("error = %v, want missing-repair-id error", err)
		}
	})

	t.Run("error missing repair order leaves asset unchanged", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		asset := model.ITAsset{ID: 3801, AssetNo: "IT-REPAIR-3801", Category: model.CategoryPC, Name: "Missing repair", SN: "SN-REPAIR-3801", Status: model.ITAssetStatusMaintenance}
		if err := db.Create(&asset).Error; err != nil {
			t.Fatalf("create asset: %v", err)
		}
		workflow := model.WorkflowInstance{ID: "wf-missing-repair", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeRepair, BusinessID: asset.ID, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2, FormData: model.FormData{"repair_id": "999999", "asset_id": "3801"}}

		err := executeWorkflowActionServiceForTest(t, db, &workflow, 3802, model.RoleITEngineer, map[string]interface{}{})
		if err == nil {
			t.Fatal("expected missing repair order error")
		}
		var storedAsset model.ITAsset
		if err := db.First(&storedAsset, asset.ID).Error; err != nil {
			t.Fatalf("load asset: %v", err)
		}
		if storedAsset.Status != model.ITAssetStatusMaintenance {
			t.Fatalf("asset status changed on error: %q", storedAsset.Status)
		}
	})

	t.Run("error missing asset rolls back repair completion", func(t *testing.T) {
		db := withAssetLifecycleTestDB(t)
		repair := model.ITRepairOrder{
			ID:               3901,
			OrderNo:          "WX-REPAIR-3901",
			Status:           model.ITOrderStatusPending,
			AssetID:          999999,
			FaultDescription: "missing asset",
			RepairType:       model.ITRepairTypeManual,
			RequestCategory:  model.ITRepairCategoryRepair,
			ApplicantID:      3902,
		}
		if err := db.Create(&repair).Error; err != nil {
			t.Fatalf("create repair order: %v", err)
		}
		workflow := model.WorkflowInstance{ID: "wf-missing-asset", AssetType: model.AssetTypeIT, BusinessType: model.BusinessTypeRepair, CurrentStep: 2, CurrentRole: model.RoleITEngineer, TotalSteps: 2, FormData: model.FormData{"repair_id": "3901", "asset_id": "999999"}}

		err := executeWorkflowActionServiceForTest(t, db, &workflow, 3902, model.RoleITEngineer, map[string]interface{}{})
		if err == nil {
			t.Fatal("expected missing asset error")
		}
		var storedRepair model.ITRepairOrder
		if err := db.First(&storedRepair, repair.ID).Error; err != nil {
			t.Fatalf("load repair order: %v", err)
		}
		if storedRepair.Status != model.ITOrderStatusPending || storedRepair.HandlerID != nil || storedRepair.HandledAt != nil {
			t.Fatalf("repair order was not rolled back: %#v", storedRepair)
		}
	})
}
