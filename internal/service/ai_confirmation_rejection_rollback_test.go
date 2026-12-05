package service

import (
	"context"
	"fmt"
	"sync/atomic"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

func TestAIConfirmationPreflightRejectionRollsBackIncidentalWrites(t *testing.T) {
	tests := []struct {
		name       string
		driftState string
	}{
		{"normal/maintenance drift is rolled back", model.ITAssetStatusMaintenance},
		{"normal/idle drift is rolled back", model.ITAssetStatusIdle},
		{"boundary/pending accept drift is rolled back", model.ITAssetStatusPendingAccept},
		{"boundary/pending return drift is rolled back", model.ITAssetStatusPendingReturn},
		{"boundary/scrapped drift is rolled back", model.ITAssetStatusScrapped},
		{"error/disposed drift is rolled back", model.ITAssetStatusDisposed},
		{"error/blank drift is rolled back", ""},
		{"error/unknown drift is rolled back", "unknown_state"},
	}

	for index, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			f := newAIActionProposalFixture(t)
			confirmation := f.prepareReturn(t)
			var injectionHits atomic.Int32
			callbackName := fmt.Sprintf("test:confirmation_rejection_rollback_%d", index)
			if err := f.db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
				if tx.Statement == nil || tx.Statement.Schema == nil || tx.Statement.Schema.Table != "it_assets" {
					return
				}
				if _, locked := tx.Statement.Clauses["FOR"]; !locked || !injectionHits.CompareAndSwap(0, 1) {
					return
				}
				if err := tx.Session(&gorm.Session{SkipHooks: true}).Model(&model.ITAsset{}).Where("id = ?", f.asset.ID).UpdateColumn("status", tc.driftState).Error; err != nil {
					tx.AddError(err)
				}
			}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = f.db.Callback().Query().Remove(callbackName) })

			_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
			if injectionHits.Load() != 1 {
				t.Fatalf("preflight injection hit count=%d, want 1", injectionHits.Load())
			}
			requireProposalAIError(t, err, AIErrorCodeConflict, 409)
			if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
				t.Fatalf("proposal status=%q, want invalidated", proposal.Status)
			}
			var asset model.ITAsset
			if err := f.db.First(&asset, f.asset.ID).Error; err != nil {
				t.Fatal(err)
			}
			if asset.Status != model.ITAssetStatusInUse || asset.ReturnRequestedByID != nil {
				t.Fatalf("preflight write escaped rejection rollback=%#v", asset)
			}
			var workflows int64
			if err := f.db.Model(&model.WorkflowInstance{}).Where("business_type = ? AND business_id = ?", model.BusinessTypeReturn, f.asset.ID).Count(&workflows).Error; err != nil || workflows != 0 {
				t.Fatalf("workflow count=%d err=%v", workflows, err)
			}
		})
	}
}
