package service

import (
	"context"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"
)

func TestReceiveCompletionRejectsEmployeeDepartedAfterAssignment(t *testing.T) {
	setupWeComSyncTestDB(t)
	now := time.Now()
	user := model.User{ID: 901, Username: "departed-recipient", PasswordHash: "x", WeComDepartedAt: &now}
	if err := model.DB.Create(&user).Error; err != nil {
		t.Fatal(err)
	}
	asset := model.ITAsset{ID: 902, AssetNo: "PENDING-DEPARTURE", Status: model.ITAssetStatusPendingAccept, PendingUserID: &user.ID}
	if err := model.DB.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	workflow := &model.WorkflowInstance{BusinessID: asset.ID, FormData: model.FormData{"pending_user_id": user.ID}}
	err := completeAssetReceiveWorkflow(context.Background(), model.DB, ActorContext{}, workflow)
	if err == nil || !strings.Contains(err.Error(), "已离职") {
		t.Fatalf("expected departed recipient rejection, got %v", err)
	}
	var got model.ITAsset
	if err := model.DB.First(&got, asset.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != model.ITAssetStatusPendingAccept || got.ResponsibleUserID != nil {
		t.Fatalf("asset changed: %+v", got)
	}
}
