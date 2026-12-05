package model

import (
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	AIActionProposalPendingConfirmation = "pending_confirmation"
	AIActionProposalExecuting           = "executing"
	AIActionProposalSucceeded           = "succeeded"
	AIActionProposalFailed              = "failed"
	AIActionProposalCancelled           = "cancelled"
	AIActionProposalExpired             = "expired"
	AIActionProposalInvalidated         = "invalidated"
)

var aiActionProposalBeforeCAS func(*gorm.DB, *AIActionProposal) error

// AIActionProposal is the immutable server-side record used for one write confirmation.
type AIActionProposal struct {
	ID               string     `gorm:"size:100;primaryKey" json:"id"`
	SessionID        string     `gorm:"size:100;not null;index:idx_ai_action_proposals_user_session_status,priority:2" json:"session_id"`
	UserID           int64      `gorm:"not null;index:idx_ai_action_proposals_user_session_status,priority:1" json:"user_id"`
	ToolVersionID    int64      `gorm:"not null" json:"tool_version_id"`
	Action           string     `gorm:"size:100;not null" json:"action"`
	ResourceType     string     `gorm:"size:100;not null" json:"resource_type"`
	ResourceID       string     `gorm:"size:100;not null" json:"resource_id"`
	NormalizedParams string     `gorm:"type:text;not null" json:"normalized_params"`
	Summary          string     `gorm:"type:text;not null" json:"summary"`
	ParamsHash       string     `gorm:"size:64;not null" json:"params_hash"`
	ResourceVersion  string     `gorm:"size:100" json:"resource_version"`
	Status           string     `gorm:"size:30;not null;index:idx_ai_action_proposals_user_session_status,priority:3" json:"status"`
	ExpiresAt        time.Time  `gorm:"not null;index:idx_ai_action_proposals_expires_at" json:"expires_at"`
	ConfirmedAt      *time.Time `json:"confirmed_at"`
	ExecutedAt       *time.Time `json:"executed_at"`
	ResultSnapshot   string     `gorm:"type:text" json:"result_snapshot"`
	ResultReference  string     `gorm:"size:100" json:"result_reference"`
	ErrorCode        string     `gorm:"size:100" json:"error_code"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
	createExpiresAt  time.Time
	createCreatedAt  time.Time
	createUpdatedAt  time.Time
}

func (AIActionProposal) TableName() string { return "ai_action_proposals" }

// NewAIActionProposal applies the five-minute, second-precision proposal default.
func NewAIActionProposal(proposal AIActionProposal) AIActionProposal {
	now := time.Now().UTC().Truncate(time.Second)
	proposal.Status = AIActionProposalPendingConfirmation
	proposal.ExpiresAt = now.Add(5 * time.Minute)
	proposal.ConfirmedAt = nil
	proposal.ExecutedAt = nil
	proposal.ResultSnapshot = ""
	proposal.ResultReference = ""
	proposal.ErrorCode = ""
	proposal.CreatedAt = now
	proposal.UpdatedAt = now
	proposal.createExpiresAt = proposal.ExpiresAt
	proposal.createCreatedAt = proposal.CreatedAt
	proposal.createUpdatedAt = proposal.UpdatedAt
	return proposal
}

// BeforeCreate is the final persistence guard for server-owned lifecycle and result fields.
func (proposal *AIActionProposal) BeforeCreate(*gorm.DB) error {
	if err := validateAIActionProposalPayload(*proposal); err != nil {
		return err
	}
	if proposal.Status != AIActionProposalPendingConfirmation || proposal.ConfirmedAt != nil || proposal.ExecutedAt != nil || proposal.ResultSnapshot != "" || proposal.ResultReference != "" || proposal.ErrorCode != "" {
		return fmt.Errorf("create AI action proposal: invalid initial lifecycle or result fields")
	}
	if proposal.createExpiresAt.IsZero() || proposal.createCreatedAt.IsZero() || proposal.createUpdatedAt.IsZero() ||
		!proposal.ExpiresAt.Equal(proposal.createExpiresAt) || !proposal.CreatedAt.Equal(proposal.createCreatedAt) || !proposal.UpdatedAt.Equal(proposal.createUpdatedAt) {
		return fmt.Errorf("create AI action proposal: invalid server-owned timestamps")
	}
	return nil
}

// CreateAIActionProposal validates input and persists a constructor-initialized proposal.
func CreateAIActionProposal(db *gorm.DB, proposal AIActionProposal) (*AIActionProposal, error) {
	if db == nil {
		return nil, fmt.Errorf("create AI action proposal: database is nil")
	}
	if err := validateAIActionProposal(proposal); err != nil {
		return nil, err
	}
	proposal = NewAIActionProposal(proposal)
	if err := db.Create(&proposal).Error; err != nil {
		return nil, fmt.Errorf("create AI action proposal: %w", err)
	}
	return &proposal, nil
}

func validateAIActionProposal(proposal AIActionProposal) error {
	if err := validateAIActionProposalPayload(proposal); err != nil {
		return err
	}
	if proposal.Status != "" || proposal.ConfirmedAt != nil || proposal.ExecutedAt != nil || proposal.ResultSnapshot != "" || proposal.ResultReference != "" || proposal.ErrorCode != "" {
		return fmt.Errorf("create AI action proposal: lifecycle and result fields must be empty")
	}
	return nil
}

func validateAIActionProposalPayload(proposal AIActionProposal) error {
	for _, required := range []struct {
		name  string
		value string
	}{
		{"id", proposal.ID},
		{"session ID", proposal.SessionID},
		{"action", proposal.Action},
		{"resource type", proposal.ResourceType},
		{"resource ID", proposal.ResourceID},
		{"resource version", proposal.ResourceVersion},
		{"normalized params", proposal.NormalizedParams},
		{"summary", proposal.Summary},
		{"params hash", proposal.ParamsHash},
	} {
		if strings.TrimSpace(required.value) == "" {
			return fmt.Errorf("create AI action proposal: %s is required", required.name)
		}
	}
	if proposal.UserID <= 0 || proposal.ToolVersionID <= 0 {
		return fmt.Errorf("create AI action proposal: user and tool version are required")
	}
	return nil
}

// BeforeUpdate blocks direct changes to confirmation payload, lifecycle, and result fields.
func (proposal *AIActionProposal) BeforeUpdate(tx *gorm.DB) error {
	_, transitionAllowed := tx.Get("allow_ai_action_proposal_transition")
	var persisted AIActionProposal
	if proposal.ID != "" {
		err := tx.Session(&gorm.Session{NewDB: true}).Where("id = ?", proposal.ID).First(&persisted).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("load AI action proposal for immutability check: %w", err)
		}
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("AI action proposal snapshot is immutable")
		}
		if err == nil && (!sameAIActionProposalSnapshot(*proposal, persisted) || !sameAIActionProposalLifecycle(*proposal, persisted)) {
			return fmt.Errorf("AI action proposal confirmation payload is immutable")
		}
	}
	for _, field := range []string{
		"ID", "UserID", "SessionID", "ToolVersionID", "Action", "ResourceType", "ResourceID",
		"NormalizedParams", "Summary", "ParamsHash", "ResourceVersion", "ExpiresAt", "CreatedAt",
	} {
		if statementChangesField(tx, field) {
			return fmt.Errorf("AI action proposal %s is immutable", field)
		}
	}
	if !transitionAllowed {
		for _, field := range []string{"Status", "ConfirmedAt", "ExecutedAt", "ResultSnapshot", "ResultReference", "ErrorCode", "UpdatedAt"} {
			if statementChangesField(tx, field) {
				return fmt.Errorf("AI action proposal lifecycle fields must use controlled transition APIs")
			}
		}
	}
	return nil
}

func sameAIActionProposalLifecycle(current, persisted AIActionProposal) bool {
	return current.Status == persisted.Status && sameTimePointer(current.ConfirmedAt, persisted.ConfirmedAt) && sameTimePointer(current.ExecutedAt, persisted.ExecutedAt) && current.ResultSnapshot == persisted.ResultSnapshot && current.ResultReference == persisted.ResultReference && current.ErrorCode == persisted.ErrorCode
}

func sameTimePointer(a, b *time.Time) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && a.Equal(*b))
}

func sameAIActionProposalSnapshot(current, persisted AIActionProposal) bool {
	return current.ID == persisted.ID &&
		current.UserID == persisted.UserID &&
		current.SessionID == persisted.SessionID &&
		current.ToolVersionID == persisted.ToolVersionID &&
		current.Action == persisted.Action &&
		current.ResourceType == persisted.ResourceType &&
		current.ResourceID == persisted.ResourceID &&
		current.NormalizedParams == persisted.NormalizedParams &&
		current.Summary == persisted.Summary &&
		current.ParamsHash == persisted.ParamsHash &&
		current.ResourceVersion == persisted.ResourceVersion &&
		current.ExpiresAt.Equal(persisted.ExpiresAt) &&
		current.CreatedAt.Equal(persisted.CreatedAt) &&
		current.UpdatedAt.Equal(persisted.UpdatedAt)
}

// TransitionAIActionProposal applies one legal proposal-state transition without altering confirmation payload.
func TransitionAIActionProposal(db *gorm.DB, proposalID, nextStatus string) (*AIActionProposal, error) {
	if nextStatus == AIActionProposalSucceeded || nextStatus == AIActionProposalFailed {
		return nil, fmt.Errorf("transition AI action proposal: terminal transitions must use FinalizeAIActionProposal")
	}
	return transitionAIActionProposal(db, proposalID, nextStatus, "", "", "")
}

// FinalizeAIActionProposal records controlled result data only for an executing terminal transition.
func FinalizeAIActionProposal(db *gorm.DB, proposalID, nextStatus, resultSnapshot, resultReference, errorCode string) (*AIActionProposal, error) {
	if nextStatus != AIActionProposalSucceeded && nextStatus != AIActionProposalFailed {
		return nil, fmt.Errorf("finalize AI action proposal: terminal status is required")
	}
	return transitionAIActionProposal(db, proposalID, nextStatus, resultSnapshot, resultReference, errorCode)
}

func transitionAIActionProposal(db *gorm.DB, proposalID, nextStatus, resultSnapshot, resultReference, errorCode string) (*AIActionProposal, error) {
	if db == nil {
		return nil, fmt.Errorf("transition AI action proposal: database is nil")
	}
	if strings.TrimSpace(proposalID) == "" {
		return nil, fmt.Errorf("transition AI action proposal: proposal ID is required")
	}
	var transitioned AIActionProposal
	err := db.Transaction(func(tx *gorm.DB) error {
		var proposal AIActionProposal
		if err := tx.Where("id = ?", proposalID).First(&proposal).Error; err != nil {
			return fmt.Errorf("transition AI action proposal: load proposal: %w", err)
		}
		if !isAIActionProposalTransitionAllowed(proposal.Status, nextStatus) {
			return fmt.Errorf("transition AI action proposal: cannot transition %s to %s", proposal.Status, nextStatus)
		}
		if aiActionProposalBeforeCAS != nil {
			if err := aiActionProposalBeforeCAS(tx, &proposal); err != nil {
				return err
			}
		}
		now := time.Now().UTC().Truncate(time.Second)
		updates := map[string]interface{}{"status": nextStatus, "updated_at": now}
		if nextStatus == AIActionProposalExecuting {
			updates["confirmed_at"] = now
		}
		if nextStatus == AIActionProposalSucceeded || nextStatus == AIActionProposalFailed {
			updates["executed_at"] = now
			updates["result_snapshot"], updates["result_reference"], updates["error_code"] = resultSnapshot, resultReference, errorCode
		}
		result := tx.Set("allow_ai_action_proposal_transition", true).Model(&AIActionProposal{}).Where("id = ? AND status = ?", proposal.ID, proposal.Status).Updates(updates)
		if result.Error != nil {
			return fmt.Errorf("transition AI action proposal: update proposal: %w", result.Error)
		}
		if result.RowsAffected != 1 {
			return fmt.Errorf("transition AI action proposal: concurrent transition conflict")
		}
		proposal.Status = nextStatus
		proposal.UpdatedAt = now
		if confirmedAt, ok := updates["confirmed_at"].(time.Time); ok {
			proposal.ConfirmedAt = &confirmedAt
		}
		if executedAt, ok := updates["executed_at"].(time.Time); ok {
			proposal.ExecutedAt = &executedAt
		}
		if nextStatus == AIActionProposalSucceeded || nextStatus == AIActionProposalFailed {
			proposal.ResultSnapshot, proposal.ResultReference, proposal.ErrorCode = resultSnapshot, resultReference, errorCode
		}
		transitioned = proposal
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &transitioned, nil
}

func isAIActionProposalTransitionAllowed(current, next string) bool {
	switch current {
	case AIActionProposalPendingConfirmation:
		return next == AIActionProposalExecuting || next == AIActionProposalCancelled || next == AIActionProposalExpired || next == AIActionProposalInvalidated
	case AIActionProposalExecuting:
		return next == AIActionProposalSucceeded || next == AIActionProposalFailed
	default:
		return false
	}
}
