package model

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// AIToolAuditLog is append-only evidence of AI tool selection, policy, and execution.
type AIToolAuditLog struct {
	ID                  int64      `gorm:"primaryKey" json:"id"`
	TraceID             string     `gorm:"size:100;index:idx_ai_tool_audit_logs_trace_id" json:"trace_id"`
	RequestID           string     `gorm:"size:100" json:"request_id"`
	SessionID           string     `gorm:"size:100;index:idx_ai_tool_audit_logs_session_id" json:"session_id"`
	ProposalID          string     `gorm:"size:100;index:idx_ai_tool_audit_logs_proposal_id" json:"proposal_id"`
	UserID              int64      `gorm:"index:idx_ai_tool_audit_logs_user_id" json:"user_id"`
	EffectiveRoles      string     `gorm:"type:text" json:"effective_roles"`
	DepartmentScopes    string     `gorm:"type:text" json:"department_scopes"`
	LocationScopes      string     `gorm:"type:text" json:"location_scopes"`
	ToolKey             string     `gorm:"size:100;index:idx_ai_tool_audit_logs_tool_key" json:"tool_key"`
	ToolVersion         int        `json:"tool_version"`
	OperationType       string     `gorm:"size:20" json:"operation_type"`
	ResourceType        string     `gorm:"size:100" json:"resource_type"`
	ResourceID          string     `gorm:"size:100" json:"resource_id"`
	SanitizedParams     string     `gorm:"type:text" json:"sanitized_params"`
	PolicyDecision      string     `gorm:"size:50;index:idx_ai_tool_audit_logs_policy_decision" json:"policy_decision"`
	DenialReason        string     `gorm:"type:text" json:"denial_reason"`
	ConfirmationShownAt *time.Time `json:"confirmation_shown_at"`
	ConfirmedAt         *time.Time `json:"confirmed_at"`
	ExecutionStatus     string     `gorm:"size:50;index:idx_ai_tool_audit_logs_execution_status" json:"execution_status"`
	ResultReference     string     `gorm:"size:100" json:"result_reference"`
	ErrorCode           string     `gorm:"size:100" json:"error_code"`
	LatencyMS           int64      `json:"latency_ms"`
	ClientIP            string     `gorm:"size:64" json:"client_ip"`
	UserAgent           string     `gorm:"type:text" json:"user_agent"`
	CreatedAt           time.Time  `gorm:"index:idx_ai_tool_audit_logs_created_at" json:"created_at"`
}

func (AIToolAuditLog) TableName() string { return "ai_tool_audit_logs" }

// BeforeUpdate enforces append-only audit evidence for all model-level writes.
func (AIToolAuditLog) BeforeUpdate(*gorm.DB) error {
	return fmt.Errorf("AI tool audit rows are immutable")
}

// BeforeDelete enforces append-only audit evidence for all model-level deletes.
func (AIToolAuditLog) BeforeDelete(*gorm.DB) error {
	return fmt.Errorf("AI tool audit rows are immutable")
}
