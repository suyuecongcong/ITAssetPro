package service

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"

	"ITAssetPro/internal/model"

	"gorm.io/gorm"
)

type confirmationQueryObservation struct {
	table  string
	locked bool
}

func captureConfirmationQueries(t *testing.T, db *gorm.DB, callbackName string) (*[]confirmationQueryObservation, func()) {
	t.Helper()
	var mu sync.Mutex
	observations := make([]confirmationQueryObservation, 0, 32)
	if err := db.Callback().Query().Before("gorm:query").Register(callbackName, func(tx *gorm.DB) {
		if tx.Statement == nil {
			return
		}
		table := tx.Statement.Table
		if tx.Statement.Schema != nil && tx.Statement.Schema.Table != "" {
			table = tx.Statement.Schema.Table
		}
		_, locked := tx.Statement.Clauses["FOR"]
		mu.Lock()
		observations = append(observations, confirmationQueryObservation{table: table, locked: locked})
		mu.Unlock()
	}); err != nil {
		t.Fatalf("register confirmation query observer: %v", err)
	}
	return &observations, func() {
		if err := db.Callback().Query().Remove(callbackName); err != nil {
			t.Fatalf("remove confirmation query observer: %v", err)
		}
	}
}

func firstConfirmationQuery(t *testing.T, observations []confirmationQueryObservation, table string) confirmationQueryObservation {
	t.Helper()
	for _, observation := range observations {
		if observation.table == table {
			return observation
		}
	}
	t.Fatalf("confirmation did not query table %q: %#v", table, observations)
	return confirmationQueryObservation{}
}

func TestAIConfirmationAuthorizationSnapshotUsesSerializableLockedReads(t *testing.T) {
	f := newAIActionProposalFixture(t)
	confirmation := f.prepareReturn(t)
	actor := f.actor(t, f.userID, f.sessionID)
	observations, stop := captureConfirmationQueries(t, f.db, "test:ai-confirmation-authorization-locks")

	_, err := f.service.Confirm(context.Background(), actor, confirmation.ProposalID)
	stop()
	if err != nil {
		t.Fatalf("confirm return proposal: %v", err)
	}

	cases := []struct {
		name  string
		table string
	}{
		{name: "normal/proposal is claimed under a row lock", table: "ai_action_proposals"},
		{name: "normal/linked business asset is locked before preview", table: "it_assets"},
		{name: "boundary/write switch settings are locked", table: "app_settings"},
		{name: "boundary/tool version is locked", table: "ai_tool_versions"},
		{name: "boundary/logical tool is locked", table: "tool_definitions"},
		{name: "error/actor deactivation cannot race confirmation", table: "users"},
		{name: "error/department role revocation cannot race confirmation", table: "department_role_assignments"},
		{name: "error/IT assignment revocation cannot race confirmation", table: "department_it_engineer_assignments"},
		{name: "error/department scope changes cannot race confirmation", table: "departments"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first := firstConfirmationQuery(t, *observations, tc.table)
			if !first.locked {
				t.Fatalf("first confirmation query for %s was not locked", tc.table)
			}
		})
	}

	t.Run("boundary/confirmation transaction declares serializable isolation", func(t *testing.T) {
		source, err := os.ReadFile("ai_action_proposal.go")
		if err != nil {
			t.Fatal(err)
		}
		confirmStart := strings.Index(string(source), "func (s *AIActionProposalService) Confirm")
		cancelStart := strings.Index(string(source), "func (s *AIActionProposalService) Cancel")
		if confirmStart < 0 || cancelStart <= confirmStart {
			t.Fatal("cannot isolate Confirm implementation")
		}
		confirmSource := string(source)[confirmStart:cancelStart]
		if !strings.Contains(confirmSource, "&sql.TxOptions{Isolation: sql.LevelSerializable}") {
			t.Fatal("Confirm transaction does not declare serializable isolation")
		}
	})
}

func TestAIConfirmationLocksWorkflowAssetBeforeSummaryRevalidation(t *testing.T) {
	f := newAIActionProposalFixture(t)
	setProposalUserRole(t, f, f.userID, model.RoleITEngineer)
	workflow := createAIWorkflowApprovalFixture(t, f, "AI-LOCK-TRANSFER", model.BusinessTypeTransfer, 2, 3, model.RoleITEngineer, f.targetUserID)
	confirmation, err := prepareAIWorkflowDecision(t, f, f.userID, "workflow.approve", workflow.ID, "已核对")
	if err != nil {
		t.Fatalf("prepare transfer approval: %v", err)
	}
	actor := f.actor(t, f.userID, f.sessionID)
	observations, stop := captureConfirmationQueries(t, f.db, "test:ai-confirmation-workflow-asset-lock")

	_, err = f.service.Confirm(context.Background(), actor, confirmation.ProposalID)
	stop()
	if err != nil {
		t.Fatalf("confirm transfer approval: %v", err)
	}
	if first := firstConfirmationQuery(t, *observations, "it_assets"); !first.locked {
		t.Fatal("workflow-linked asset was read without a lock before summary revalidation")
	}
}
