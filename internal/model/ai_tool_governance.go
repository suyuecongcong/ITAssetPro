package model

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	AIToolOperationRead  = "read"
	AIToolOperationWrite = "write"

	AIToolRiskNormal    = "normal"
	AIToolRiskSensitive = "sensitive"
	AIToolRiskHigh      = "high"

	AIToolReviewDraft         = "draft"
	AIToolReviewPendingReview = "pending_review"
	AIToolReviewApproved      = "approved"
	AIToolReviewRejected      = "rejected"
)

var reviewAIToolVersionBeforeCAS func(*gorm.DB, *AIToolVersion) error

// AIToolVersion is an immutable, reviewed version of one logical tool key.
type AIToolVersion struct {
	ID                   int64      `gorm:"primaryKey" json:"id"`
	ToolDefinitionID     int64      `gorm:"not null;uniqueIndex:idx_ai_tool_versions_definition_version" json:"tool_definition_id"`
	Version              int        `gorm:"not null;uniqueIndex:idx_ai_tool_versions_definition_version" json:"version"`
	ImplementationKey    string     `gorm:"size:100;not null;index:idx_ai_tool_versions_implementation_key" json:"implementation_key"`
	OperationType        string     `gorm:"size:20;not null" json:"operation_type"`
	RiskLevel            string     `gorm:"size:20;not null" json:"risk_level"`
	RequiredPermissions  string     `gorm:"type:text;not null" json:"required_permissions"`
	InputSchema          string     `gorm:"type:text;not null" json:"input_schema"`
	ParameterPolicy      string     `gorm:"type:text;not null" json:"parameter_policy"`
	OutputPolicy         string     `gorm:"type:text;not null" json:"output_policy"`
	ConfirmationRequired bool       `gorm:"not null;default:false" json:"confirmation_required"`
	ReviewStatus         string     `gorm:"size:30;not null;index:idx_ai_tool_versions_review_status" json:"review_status"`
	ReviewedBy           *int64     `json:"reviewed_by"`
	ReviewedAt           *time.Time `json:"reviewed_at"`
	ReviewReason         string     `gorm:"type:text;not null;default:''" json:"review_reason"`
	CreatedBy            int64      `gorm:"not null" json:"created_by"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

func (AIToolVersion) TableName() string { return "ai_tool_versions" }

// CreateAIToolVersion records a pending version and leaves an already active version unchanged.
func CreateAIToolVersion(db *gorm.DB, logicalID, createdBy int64, draft AIToolVersion) (*AIToolVersion, error) {
	if db == nil {
		return nil, fmt.Errorf("create AI tool version: database is nil")
	}
	if logicalID <= 0 || createdBy <= 0 {
		return nil, fmt.Errorf("create AI tool version: logical tool and creator are required")
	}
	if err := validateAIToolVersionDraft(draft); err != nil {
		return nil, err
	}
	var created AIToolVersion
	err := db.Transaction(func(tx *gorm.DB) error {
		var tool ToolDefinition
		if err := tx.First(&tool, logicalID).Error; err != nil {
			return fmt.Errorf("create AI tool version: load logical tool: %w", err)
		}
		var nextVersion int
		if err := tx.Model(&AIToolVersion{}).Where("tool_definition_id = ?", logicalID).Select("COALESCE(MAX(version), 0) + 1").Scan(&nextVersion).Error; err != nil {
			return fmt.Errorf("create AI tool version: find next version: %w", err)
		}
		draft.ID = 0
		draft.ToolDefinitionID = logicalID
		draft.Version = nextVersion
		draft.ReviewStatus = AIToolReviewPendingReview
		draft.ReviewedBy = nil
		draft.ReviewedAt = nil
		draft.CreatedBy = createdBy
		draft.CreatedAt = time.Time{}
		draft.UpdatedAt = time.Time{}
		if err := tx.Create(&draft).Error; err != nil {
			return fmt.Errorf("create AI tool version: insert: %w", err)
		}
		created = draft
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &created, nil
}

func validateAIToolVersionDraft(draft AIToolVersion) error {
	if strings.TrimSpace(draft.ImplementationKey) == "" {
		return fmt.Errorf("create AI tool version: implementation key is required")
	}
	if draft.OperationType != AIToolOperationRead && draft.OperationType != AIToolOperationWrite {
		return fmt.Errorf("create AI tool version: unsupported operation type %q", draft.OperationType)
	}
	if draft.RiskLevel != AIToolRiskNormal && draft.RiskLevel != AIToolRiskSensitive && draft.RiskLevel != AIToolRiskHigh {
		return fmt.Errorf("create AI tool version: unsupported risk level %q", draft.RiskLevel)
	}
	if draft.OperationType == AIToolOperationWrite && !draft.ConfirmationRequired {
		return fmt.Errorf("create AI tool version: write tools require confirmation")
	}
	for _, policy := range []struct {
		name  string
		value string
	}{
		{name: "input schema", value: draft.InputSchema},
		{name: "parameter policy", value: draft.ParameterPolicy},
		{name: "output policy", value: draft.OutputPolicy},
	} {
		if !json.Valid([]byte(policy.value)) {
			return fmt.Errorf("create AI tool version: invalid %s JSON", policy.name)
		}
	}
	return nil
}

// ReviewAIToolVersion approves or rejects a pending version. Repeating approval is idempotent.
func ReviewAIToolVersion(db *gorm.DB, versionID, reviewerID int64, decision string) (*AIToolVersion, error) {
	reason := ""
	if decision == AIToolReviewRejected {
		reason = "rejected"
	}
	return ReviewAIToolVersionWithReason(db, versionID, reviewerID, decision, reason)
}

// ReviewAIToolVersionWithReason records the immutable reviewer decision and its rationale.
func ReviewAIToolVersionWithReason(db *gorm.DB, versionID, reviewerID int64, decision, reason string) (*AIToolVersion, error) {
	if db == nil {
		return nil, fmt.Errorf("review AI tool version: database is nil")
	}
	if versionID <= 0 || reviewerID <= 0 {
		return nil, fmt.Errorf("review AI tool version: version and reviewer are required")
	}
	if decision != AIToolReviewApproved && decision != AIToolReviewRejected {
		return nil, fmt.Errorf("review AI tool version: unsupported decision %q", decision)
	}
	reason = strings.TrimSpace(reason)
	if decision == AIToolReviewRejected && reason == "" {
		return nil, fmt.Errorf("review AI tool version: rejection reason is required")
	}
	if decision == AIToolReviewApproved && reason != "" {
		return nil, fmt.Errorf("review AI tool version: approval reason must be empty")
	}
	var reviewed AIToolVersion
	err := db.Transaction(func(tx *gorm.DB) error {
		var version AIToolVersion
		if err := tx.First(&version, versionID).Error; err != nil {
			return fmt.Errorf("review AI tool version: load version: %w", err)
		}
		if version.ReviewStatus == AIToolReviewApproved && decision == AIToolReviewApproved {
			if err := validateApprovedAIToolVersionIsActive(tx, version); err != nil {
				return err
			}
			reviewed = version
			return nil
		}
		if version.ReviewStatus != AIToolReviewPendingReview {
			return fmt.Errorf("review AI tool version: cannot transition %s to %s", version.ReviewStatus, decision)
		}
		now := time.Now().UTC()
		if reviewAIToolVersionBeforeCAS != nil {
			if err := reviewAIToolVersionBeforeCAS(tx, &version); err != nil {
				return err
			}
		}
		result := tx.Set("allow_ai_tool_version_review", true).Model(&AIToolVersion{}).Where("id = ? AND review_status = ?", version.ID, AIToolReviewPendingReview).Updates(map[string]interface{}{
			"review_status": decision,
			"reviewed_by":   reviewerID,
			"reviewed_at":   now,
			"review_reason": reason,
		})
		if result.Error != nil {
			return fmt.Errorf("review AI tool version: update version: %w", result.Error)
		}
		if result.RowsAffected != 1 {
			var current AIToolVersion
			if err := tx.First(&current, version.ID).Error; err != nil {
				return fmt.Errorf("review AI tool version: reload conflict: %w", err)
			}
			if current.ReviewStatus == AIToolReviewApproved && decision == AIToolReviewApproved {
				if err := validateApprovedAIToolVersionIsActive(tx, current); err != nil {
					return err
				}
				reviewed = current
				return nil
			}
			return fmt.Errorf("review AI tool version: concurrent transition conflict")
		}
		version.ReviewStatus = decision
		version.ReviewedBy = &reviewerID
		version.ReviewedAt = &now
		version.ReviewReason = reason
		if decision == AIToolReviewApproved {
			activation := tx.Model(&ToolDefinition{}).Where("id = ?", version.ToolDefinitionID).Update("active_version_id", version.ID)
			if activation.Error != nil {
				return fmt.Errorf("review AI tool version: activate version: %w", activation.Error)
			}
			if activation.RowsAffected != 1 {
				return fmt.Errorf("review AI tool version: logical tool does not exist")
			}
		}
		if err := tx.First(&version, version.ID).Error; err != nil {
			return fmt.Errorf("review AI tool version: reload reviewed version: %w", err)
		}
		reviewed = version
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &reviewed, nil
}

func validateApprovedAIToolVersionIsActive(tx *gorm.DB, version AIToolVersion) error {
	var tool ToolDefinition
	if err := tx.First(&tool, version.ToolDefinitionID).Error; err != nil {
		return fmt.Errorf("review AI tool version: load logical tool for idempotent approval: %w", err)
	}
	if tool.ActiveVersionID == nil || *tool.ActiveVersionID != version.ID {
		return fmt.Errorf("review AI tool version: approved version is not active")
	}
	return nil
}

// LoadExecutableAIToolVersion returns only an enabled logical tool with an approved active version.
func LoadExecutableAIToolVersion(db *gorm.DB, toolKey string) (*ToolDefinition, *AIToolVersion, error) {
	if db == nil {
		return nil, nil, fmt.Errorf("load executable AI tool version: database is nil")
	}
	var tool ToolDefinition
	if err := db.Where("name = ? AND ai_enabled = ?", strings.TrimSpace(toolKey), true).First(&tool).Error; err != nil {
		return nil, nil, fmt.Errorf("load executable AI tool version: logical tool: %w", err)
	}
	if tool.ActiveVersionID == nil {
		return nil, nil, fmt.Errorf("load executable AI tool version: no active version")
	}
	var version AIToolVersion
	if err := db.Where("id = ? AND tool_definition_id = ? AND review_status = ?", *tool.ActiveVersionID, tool.ID, AIToolReviewApproved).First(&version).Error; err != nil {
		return nil, nil, fmt.Errorf("load executable AI tool version: active version: %w", err)
	}
	return &tool, &version, nil
}

// BeforeUpdate prevents direct mutation of a version snapshot. Only the review API may change review fields.
func (version *AIToolVersion) BeforeUpdate(tx *gorm.DB) error {
	_, reviewAllowed := tx.Get("allow_ai_tool_version_review")
	if version.ID != 0 {
		var persisted AIToolVersion
		err := tx.Session(&gorm.Session{NewDB: true}).Where("id = ?", version.ID).First(&persisted).Error
		if err != nil && err != gorm.ErrRecordNotFound {
			return fmt.Errorf("load AI tool version for immutability check: %w", err)
		}
		if err == gorm.ErrRecordNotFound {
			return fmt.Errorf("AI tool version snapshot is immutable")
		}
		if err == nil && (!sameAIToolVersionSnapshot(*version, persisted) || !sameAIToolVersionReview(*version, persisted)) {
			return fmt.Errorf("AI tool version snapshot is immutable")
		}
	}
	for _, field := range []string{
		"ID", "ToolDefinitionID", "Version", "ImplementationKey", "OperationType", "RiskLevel",
		"RequiredPermissions", "InputSchema", "ParameterPolicy", "OutputPolicy",
		"ConfirmationRequired", "CreatedBy", "CreatedAt",
	} {
		if statementChangesField(tx, field) {
			return fmt.Errorf("AI tool version %s is immutable", field)
		}
	}
	if !reviewAllowed {
		for _, field := range []string{"ReviewStatus", "ReviewedBy", "ReviewedAt", "ReviewReason", "UpdatedAt"} {
			if statementChangesField(tx, field) {
				return fmt.Errorf("AI tool version review snapshot must use ReviewAIToolVersion")
			}
		}
	}
	return nil
}

func sameAIToolVersionSnapshot(current, persisted AIToolVersion) bool {
	return current.ToolDefinitionID == persisted.ToolDefinitionID &&
		current.Version == persisted.Version &&
		current.ImplementationKey == persisted.ImplementationKey &&
		current.OperationType == persisted.OperationType &&
		current.RiskLevel == persisted.RiskLevel &&
		current.RequiredPermissions == persisted.RequiredPermissions &&
		current.InputSchema == persisted.InputSchema &&
		current.ParameterPolicy == persisted.ParameterPolicy &&
		current.OutputPolicy == persisted.OutputPolicy &&
		current.ConfirmationRequired == persisted.ConfirmationRequired &&
		current.CreatedBy == persisted.CreatedBy &&
		current.CreatedAt.Equal(persisted.CreatedAt) &&
		current.UpdatedAt.Equal(persisted.UpdatedAt)
}

func sameAIToolVersionReview(current, persisted AIToolVersion) bool {
	if current.ID != persisted.ID || current.ReviewStatus != persisted.ReviewStatus || current.ReviewReason != persisted.ReviewReason || !sameInt64Pointer(current.ReviewedBy, persisted.ReviewedBy) {
		return false
	}
	if current.ReviewedAt == nil || persisted.ReviewedAt == nil {
		return current.ReviewedAt == nil && persisted.ReviewedAt == nil
	}
	return current.ReviewedAt.Equal(*persisted.ReviewedAt)
}

func sameInt64Pointer(a, b *int64) bool {
	return (a == nil && b == nil) || (a != nil && b != nil && *a == *b)
}

func statementChangesField(tx *gorm.DB, field string) bool {
	if tx.Statement.Changed(field) {
		return true
	}
	updates, ok := tx.Statement.Dest.(map[string]interface{})
	if !ok {
		return false
	}
	if _, ok := updates[field]; ok {
		return true
	}
	if tx.Statement.Schema != nil {
		if schemaField := tx.Statement.Schema.LookUpField(field); schemaField != nil {
			_, ok := updates[schemaField.DBName]
			return ok
		}
	}
	return false
}
