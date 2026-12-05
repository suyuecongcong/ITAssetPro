package model

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"time"
)

// #nosec G101 -- these are todo notification trigger identifiers, not credentials.
// Todo notification trigger types
const (
	TodoTriggerImmediate               = "immediate"
	TodoTriggerOverdue                 = "overdue"
	TodoTriggerWarrantyExpiring        = "warranty_expiring"
	TodoTriggerPurchaseEntryAssetAdmin = "purchase_entry_asset_admin"
	TodoTriggerPurchaseEntryITEngineer = "purchase_entry_it_engineer"
	TodoTriggerPurchaseEntryFinance    = "purchase_entry_finance"
	TodoTriggerScrapITEngineer         = "scrap_it_engineer"
	TodoTriggerScrapAssetAdmin         = "scrap_asset_admin"
	TodoTriggerScrapFinance            = "scrap_finance"
	TodoTriggerScrapPurchase           = "scrap_purchase"
	TodoTriggerRepairCreated           = "repair_created"
	TodoTriggerUpgradeCreated          = "upgrade_created"
	TodoTriggerAssetAssigned           = "asset_assigned"
	TodoTriggerAssetReceiveConfirmed   = "asset_receive_confirmed"
	TodoTriggerAssetReceiveCanceled    = "asset_receive_canceled"
	TodoTriggerAssetReturnCreated      = "asset_return_created"
	TodoTriggerTransferCompleted       = "transfer_completed"
	TodoTriggerPurchaseEntryCompleted  = "purchase_entry_completed"
	TodoTriggerInventoryOverdue        = "inventory_overdue"
	TodoTriggerInventoryAssigned       = "inventory_assigned"
	TodoTriggerWorkflowDelegatedFrom   = "workflow_delegated_from"
	TodoTriggerWorkflowDelegatedTo     = "workflow_delegated_to"
)

// StringList stores string slices as JSON in a text column.
type StringList []string

// Value implements driver.Valuer
func (s StringList) Value() (driver.Value, error) {
	if len(s) == 0 {
		return "[]", nil
	}
	return json.Marshal(s)
}

// Scan implements sql.Scanner
func (s *StringList) Scan(value interface{}) error {
	if value == nil {
		*s = StringList{}
		return nil
	}
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, s)
	case string:
		return json.Unmarshal([]byte(v), s)
	default:
		return fmt.Errorf("unsupported StringList value: %T", value)
	}
}

// Int64List stores int64 slices as JSON in a text column.
type Int64List []int64

// Value implements driver.Valuer
func (l Int64List) Value() (driver.Value, error) {
	if len(l) == 0 {
		return "[]", nil
	}
	return json.Marshal(l)
}

// Scan implements sql.Scanner
func (l *Int64List) Scan(value interface{}) error {
	if value == nil {
		*l = Int64List{}
		return nil
	}
	switch v := value.(type) {
	case []byte:
		return json.Unmarshal(v, l)
	case string:
		return json.Unmarshal([]byte(v), l)
	default:
		return fmt.Errorf("unsupported Int64List value: %T", value)
	}
}

// TodoNotificationSetting stores configuration for todo notifications.
type TodoNotificationSetting struct {
	ID              int64      `gorm:"primaryKey" json:"id"`
	Name            string     `gorm:"size:100" json:"name"`
	TriggerType     string     `gorm:"size:32;not null" json:"trigger_type"`
	Enabled         bool       `gorm:"not null;default:false" json:"enabled"`
	IntervalMinutes int        `gorm:"default:60" json:"interval_minutes"`
	OverdueMinutes  int        `gorm:"default:60" json:"overdue_minutes"` // 逾期阈值（分钟）
	TargetRoles     StringList `gorm:"type:text" json:"target_roles"`
	TargetUserIDs   Int64List  `gorm:"type:text" json:"target_user_ids"`
	WebhookURL      string     `gorm:"size:255" json:"webhook_url"`
	LastRunAt       *time.Time `json:"last_run_at"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
}

// TableName overrides the default table name.
func (TodoNotificationSetting) TableName() string {
	return "todo_notification_settings"
}

// IncludesRole checks whether the setting applies to the given role.
func (s *TodoNotificationSetting) IncludesRole(role string) bool {
	if len(s.TargetRoles) == 0 {
		return true
	}
	for _, r := range s.TargetRoles {
		if r == role {
			return true
		}
	}
	return false
}

// IntervalDuration returns the configured duration or a default value.
func (s *TodoNotificationSetting) IntervalDuration() time.Duration {
	minutes := s.IntervalMinutes
	if minutes <= 0 {
		minutes = 60
	}
	return time.Duration(minutes) * time.Minute
}
