package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"

	"gorm.io/gorm"
)

func assignmentPreviousUserJSON(t *testing.T, db *gorm.DB, operationLogID int64) json.RawMessage {
	t.Helper()
	var log model.OperationLog
	if err := db.First(&log, operationLogID).Error; err != nil {
		t.Fatalf("load assignment operation log: %v", err)
	}
	var detail map[string]json.RawMessage
	if err := json.Unmarshal([]byte(log.Detail), &detail); err != nil {
		t.Fatalf("decode assignment detail: %v", err)
	}
	raw, ok := detail["previous_responsible_user"]
	if !ok {
		t.Fatalf("previous_responsible_user missing from %s", log.Detail)
	}
	return raw
}

func requirePreviousUserObject(t *testing.T, raw json.RawMessage, id int64, username, realName string) {
	t.Helper()
	var user struct {
		ID       int64  `json:"id"`
		Username string `json:"username"`
		RealName string `json:"real_name"`
	}
	if err := json.Unmarshal(raw, &user); err != nil {
		t.Fatalf("decode previous responsible user %s: %v", raw, err)
	}
	if user.ID != id || user.Username != username || user.RealName != realName {
		t.Fatalf("previous responsible user=%s", raw)
	}
}

func requireEmptyPreviousUserObject(t *testing.T, raw json.RawMessage) {
	t.Helper()
	var object map[string]any
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatalf("previous responsible user must be an object, got %s: %v", raw, err)
	}
	if object == nil || len(object) != 0 {
		t.Fatalf("previous responsible user=%s, want {}", raw)
	}
}

func createHistoricalActionUser(t *testing.T, db *gorm.DB, id int64) model.User {
	t.Helper()
	user := model.User{
		ID: id, Username: fmt.Sprintf("historical-user-%d", id), RealName: fmt.Sprintf("历史用户%d", id),
		Role: model.RoleEmployee, Status: model.UserStatusActive,
	}
	if err := db.Create(&user).Error; err != nil {
		t.Fatalf("create historical user: %v", err)
	}
	return user
}

func TestAssetActionServiceFixRound2PresentResponsibleUserAudit(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6350, model.ITAssetStatusInUse, &f.ownerID, &f.departmentID, "HQ")

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign asset: %v", err)
	}
	requirePreviousUserObject(t, assignmentPreviousUserJSON(t, f.db, result.OperationLogID), f.ownerID, "asset-action-owner", "归还员工")
}

func TestAssetActionServiceFixRound2PresentPendingUserAudit(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6351, model.ITAssetStatusPendingAccept, nil, &f.departmentID, "HQ")
	asset.PendingUserID = &f.ownerID
	asset.PendingDepartmentID = &f.departmentID
	asset.PendingLocation = "HQ-Old"
	asset.ResponsibleUserID = nil
	if err := f.db.Save(&asset).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-New", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("reassign pending asset: %v", err)
	}
	requirePreviousUserObject(t, assignmentPreviousUserJSON(t, f.db, result.OperationLogID), f.ownerID, "asset-action-owner", "归还员工")
}

func TestAssetActionServiceFixRound2NoHistoricalUserUsesEmptyObject(t *testing.T) {
	f := newAssetActionFixture(t)
	asset := f.createAsset(t, 6352, model.ITAssetStatusIdle, nil, &f.departmentID, "HQ")

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign unowned asset: %v", err)
	}
	requireEmptyPreviousUserObject(t, assignmentPreviousUserJSON(t, f.db, result.OperationLogID))
}

func TestAssetActionServiceFixRound2SoftDeletedResponsibleUserIsAudited(t *testing.T) {
	f := newAssetActionFixture(t)
	historical := createHistoricalActionUser(t, f.db, 6353)
	asset := f.createAsset(t, 6354, model.ITAssetStatusInUse, &historical.ID, &f.departmentID, "HQ")
	if err := f.db.Delete(&historical).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign asset with soft-deleted responsible user: %v", err)
	}
	requirePreviousUserObject(t, assignmentPreviousUserJSON(t, f.db, result.OperationLogID), historical.ID, historical.Username, historical.RealName)
}

func TestAssetActionServiceFixRound2SoftDeletedPendingUserIsAudited(t *testing.T) {
	f := newAssetActionFixture(t)
	historical := createHistoricalActionUser(t, f.db, 6355)
	asset := f.createAsset(t, 6356, model.ITAssetStatusPendingAccept, nil, &f.departmentID, "HQ")
	asset.PendingUserID = &historical.ID
	asset.PendingDepartmentID = &f.departmentID
	asset.PendingLocation = "HQ-Old"
	if err := f.db.Save(&asset).Error; err != nil {
		t.Fatal(err)
	}
	if err := f.db.Delete(&historical).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-New", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("reassign asset with soft-deleted pending user: %v", err)
	}
	requirePreviousUserObject(t, assignmentPreviousUserJSON(t, f.db, result.OperationLogID), historical.ID, historical.Username, historical.RealName)
}

func TestAssetActionServiceFixRound2HardDeletedHistoricalUserDoesNotBlock(t *testing.T) {
	f := newAssetActionFixture(t)
	historical := createHistoricalActionUser(t, f.db, 6357)
	asset := f.createAsset(t, 6358, model.ITAssetStatusInUse, &historical.ID, &f.departmentID, "HQ")
	if err := f.db.Unscoped().Delete(&historical).Error; err != nil {
		t.Fatal(err)
	}

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign asset with deleted historical user: %v", err)
	}
	requireEmptyPreviousUserObject(t, assignmentPreviousUserJSON(t, f.db, result.OperationLogID))
}

func TestAssetActionServiceFixRound2DanglingHistoricalUserDoesNotBlock(t *testing.T) {
	f := newAssetActionFixture(t)
	danglingUserID := int64(6359)
	asset := f.createAsset(t, 6360, model.ITAssetStatusInUse, &danglingUserID, &f.departmentID, "HQ")

	result, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	if err != nil {
		t.Fatalf("assign asset with dangling historical user: %v", err)
	}
	requireEmptyPreviousUserObject(t, assignmentPreviousUserJSON(t, f.db, result.OperationLogID))
}

func TestAssetActionServiceFixRound2HistoricalUserQueryFailureRemainsAtomic(t *testing.T) {
	f := newAssetActionFixture(t)
	historical := createHistoricalActionUser(t, f.db, 6361)
	asset := f.createAsset(t, 6362, model.ITAssetStatusInUse, &historical.ID, &f.departmentID, "HQ")
	callbackName := "test:fail_historical_user_audit_query"
	scopedTargetLookupSeen := false
	historicalLookupInterceptions := 0
	if err := f.db.Callback().Query().After("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement.Schema == nil || tx.Statement.Schema.Table != "users" {
			return
		}
		user, ok := tx.Statement.Dest.(*model.User)
		if !ok {
			return
		}
		if !tx.Statement.Unscoped {
			if user.ID == f.targetID {
				scopedTargetLookupSeen = true
			}
			return
		}
		if user.ID == historical.ID {
			historicalLookupInterceptions++
			tx.AddError(errors.New("forced historical user query failure"))
		}
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.db.Callback().Query().Remove(callbackName) })

	var target model.User
	if err := f.db.First(&target, f.targetID).Error; err != nil {
		t.Fatalf("scoped target lookup was intercepted: %v", err)
	}
	if !scopedTargetLookupSeen {
		t.Fatal("scoped target lookup was not observed by the injection guard")
	}

	_, err := service.NewAssetActionService(f.db).Assign(context.Background(), f.managerActor(), service.AssignAssetInput{
		AssetID: asset.ID, TargetUserID: f.targetID, Location: "HQ-Desk", ResourceVersion: assetActionResourceVersion(asset),
	})
	if historicalLookupInterceptions != 1 {
		t.Fatalf("unscoped historical-user callback fired %d times, want 1", historicalLookupInterceptions)
	}
	requireActionAIError(t, err, service.AIErrorCodeDependencyBadGateway)
	var got model.ITAsset
	if err := f.db.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusInUse || got.ResponsibleUserID == nil || *got.ResponsibleUserID != historical.ID || got.PendingUserID != nil {
		t.Fatalf("asset mutated after audit query failure=%#v", got)
	}
	requireCounts(t, f.db, asset.ID, 0, 0, 0, 0)
}
