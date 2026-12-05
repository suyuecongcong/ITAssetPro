package service

import (
	"context"
	"reflect"
	"testing"
	"time"

	"ITAssetPro/internal/model"
)

func removeProposalToolVersion(t *testing.T, f *aiActionProposalFixture) int {
	t.Helper()
	version := f.toolVersions["asset.return.request"]
	result := f.db.Unscoped().Delete(&model.AIToolVersion{}, version.ID)
	if result.Error != nil || result.RowsAffected != 1 {
		t.Fatalf("remove proposal tool version rows=%d err=%v", result.RowsAffected, result.Error)
	}
	return version.Version
}

func proposalAuditCount(t *testing.T, f *aiActionProposalFixture, proposalID string) int64 {
	t.Helper()
	var count int64
	if err := f.db.Model(&model.AIToolAuditLog{}).Where("proposal_id = ?", proposalID).Count(&count).Error; err != nil {
		t.Fatalf("count proposal audits: %v", err)
	}
	return count
}

func requireEarlyRejectionAudit(t *testing.T, f *aiActionProposalFixture, proposalID, status, errorCode string, historicalVersion int) model.AIToolAuditLog {
	t.Helper()
	audit := loadProposalAudit(t, f.db, proposalID, status)
	requireProposalAuditVersion(t, audit, historicalVersion)
	if audit.PolicyDecision != "denied" || audit.ErrorCode != errorCode || audit.DenialReason == "" || audit.ResultReference != "" {
		t.Fatalf("early rejection audit fields=%#v", audit)
	}
	return audit
}

func TestAIActionProposalFixRound2OwnerReplayAndPendingOrdering(t *testing.T) {
	t.Run("normal/succeeded owner replay with existing version returns stored result", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		owner := f.actor(t, f.userID, f.sessionID)
		first, err := f.service.Confirm(context.Background(), owner, confirmation.ProposalID)
		if err != nil {
			t.Fatal(err)
		}
		auditsBefore := proposalAuditCount(t, f, confirmation.ProposalID)
		replay, err := f.service.Confirm(context.Background(), owner, confirmation.ProposalID)
		if err != nil || !reflect.DeepEqual(replay, first) {
			t.Fatalf("existing-version replay=%#v err=%v want=%#v", replay, err, first)
		}
		if auditsAfter := proposalAuditCount(t, f, confirmation.ProposalID); auditsAfter != auditsBefore {
			t.Fatalf("idempotent replay audit count=%d want=%d", auditsAfter, auditsBefore)
		}
	})

	t.Run("normal/pending owner with existing version executes and audits historical version", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		result, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		if err != nil || result.Status != model.AIActionProposalSucceeded {
			t.Fatalf("pending confirmation result=%#v err=%v", result, err)
		}
		audit := loadProposalAudit(t, f.db, confirmation.ProposalID, model.AIActionProposalSucceeded)
		requireProposalAuditVersion(t, audit, f.toolVersions["asset.return.request"].Version)
	})

	t.Run("boundary/succeeded owner replay ignores missing historical version row", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		owner := f.actor(t, f.userID, f.sessionID)
		first, err := f.service.Confirm(context.Background(), owner, confirmation.ProposalID)
		if err != nil {
			t.Fatal(err)
		}
		auditsBefore := proposalAuditCount(t, f, confirmation.ProposalID)
		removeProposalToolVersion(t, f)
		replay, err := f.service.Confirm(context.Background(), owner, confirmation.ProposalID)
		if err != nil || !reflect.DeepEqual(replay, first) {
			t.Fatalf("missing-version replay=%#v err=%v want=%#v", replay, err, first)
		}
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalSucceeded {
			t.Fatalf("replayed proposal status=%q want succeeded", proposal.Status)
		}
		if auditsAfter := proposalAuditCount(t, f, confirmation.ProposalID); auditsAfter != auditsBefore {
			t.Fatalf("missing-version replay audit count=%d want=%d", auditsAfter, auditsBefore)
		}
	})

	t.Run("boundary/expired pending proposal wins over missing version lookup", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		historicalVersion := removeProposalToolVersion(t, f)
		if err := f.db.Exec("UPDATE ai_action_proposals SET expires_at = ? WHERE id = ?", time.Now().UTC().Add(-time.Minute), confirmation.ProposalID).Error; err != nil {
			t.Fatal(err)
		}
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeGone, 410)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalExpired {
			t.Fatalf("expired proposal status=%q want expired", proposal.Status)
		}
		requireEarlyRejectionAudit(t, f, confirmation.ProposalID, model.AIActionProposalExpired, AIErrorCodeGone, historicalVersion)
	})

	t.Run("boundary/executing proposal wins over missing version lookup", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		if _, err := model.TransitionAIActionProposal(f.db, confirmation.ProposalID, model.AIActionProposalExecuting); err != nil {
			t.Fatal(err)
		}
		historicalVersion := removeProposalToolVersion(t, f)
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalExecuting {
			t.Fatalf("executing proposal status=%q want executing", proposal.Status)
		}
		requireEarlyRejectionAudit(t, f, confirmation.ProposalID, "rejected", AIErrorCodeConflict, historicalVersion)
	})
}

func TestAIActionProposalFixRound2MissingVersionSecurityAndTerminalSemantics(t *testing.T) {
	t.Run("error/pending missing version invalidates with conflict and creation-audit version", func(t *testing.T) {
		f := newAIActionProposalFixture(t)
		confirmation := f.prepareReturn(t)
		historicalVersion := removeProposalToolVersion(t, f)
		_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
		requireProposalAIError(t, err, AIErrorCodeConflict, 409)
		if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalInvalidated {
			t.Fatalf("missing-version proposal status=%q want invalidated", proposal.Status)
		}
		requireEarlyRejectionAudit(t, f, confirmation.ProposalID, model.AIActionProposalInvalidated, AIErrorCodeConflict, historicalVersion)
	})

	for _, mismatch := range []struct {
		name      string
		userID    int64
		sessionID func(*aiActionProposalFixture) int64
	}{
		{name: "error/wrong user is forbidden before missing version is observable", userID: 8102, sessionID: func(f *aiActionProposalFixture) int64 { return f.sessionID }},
		{name: "error/wrong session is forbidden before missing version is observable", userID: 8101, sessionID: func(f *aiActionProposalFixture) int64 { return f.sessionID + 1 }},
	} {
		t.Run(mismatch.name, func(t *testing.T) {
			f := newAIActionProposalFixture(t)
			confirmation := f.prepareReturn(t)
			historicalVersion := removeProposalToolVersion(t, f)
			_, err := f.service.Confirm(context.Background(), f.actor(t, mismatch.userID, mismatch.sessionID(f)), confirmation.ProposalID)
			requireProposalAIError(t, err, AIErrorCodeForbidden, 403)
			if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != model.AIActionProposalPendingConfirmation {
				t.Fatalf("mismatched actor changed proposal to %q", proposal.Status)
			}
			audit := requireEarlyRejectionAudit(t, f, confirmation.ProposalID, "rejected", AIErrorCodeForbidden, historicalVersion)
			if audit.UserID != mismatch.userID {
				t.Fatalf("rejection audit user=%d want caller %d", audit.UserID, mismatch.userID)
			}
		})
	}

	for _, terminalStatus := range []string{
		model.AIActionProposalCancelled,
		model.AIActionProposalInvalidated,
		model.AIActionProposalFailed,
	} {
		t.Run("error/"+terminalStatus+" status wins over missing version lookup", func(t *testing.T) {
			f := newAIActionProposalFixture(t)
			confirmation := f.prepareReturn(t)
			if terminalStatus == model.AIActionProposalFailed {
				if _, err := model.TransitionAIActionProposal(f.db, confirmation.ProposalID, model.AIActionProposalExecuting); err != nil {
					t.Fatal(err)
				}
				if _, err := model.FinalizeAIActionProposal(f.db, confirmation.ProposalID, terminalStatus, "", "", AIErrorCodeDependencyBadGateway); err != nil {
					t.Fatal(err)
				}
			} else if _, err := model.TransitionAIActionProposal(f.db, confirmation.ProposalID, terminalStatus); err != nil {
				t.Fatal(err)
			}
			historicalVersion := removeProposalToolVersion(t, f)
			_, err := f.service.Confirm(context.Background(), f.actor(t, f.userID, f.sessionID), confirmation.ProposalID)
			requireProposalAIError(t, err, AIErrorCodeGone, 410)
			if proposal := loadProposal(t, f.db, confirmation.ProposalID); proposal.Status != terminalStatus {
				t.Fatalf("terminal proposal status=%q want=%q", proposal.Status, terminalStatus)
			}
			requireEarlyRejectionAudit(t, f, confirmation.ProposalID, "rejected", AIErrorCodeGone, historicalVersion)
		})
	}
}
