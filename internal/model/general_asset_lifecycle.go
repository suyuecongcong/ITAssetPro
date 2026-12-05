package model

import (
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
)

const (
	GeneralTrackingBulk   = "bulk"
	GeneralTrackingSerial = "serial"

	FieldTypeText        = "text"
	FieldTypeNumber      = "number"
	FieldTypeBoolean     = "boolean"
	FieldTypeDate        = "date"
	FieldTypeSelect      = "select"
	FieldTypeMultiSelect = "multi_select"

	FieldScopeItem  = "item"
	FieldScopeBatch = "batch"
	FieldScopeUnit  = "unit"

	GeneralTargetUser            = "user"
	GeneralTargetDepartment      = "department"
	GeneralTargetStorageLocation = "storage_location"
	GeneralTargetITAsset         = "it_asset"

	GeneralUnitStatusInStock       = "in_stock"
	GeneralUnitStatusAllocated     = "allocated"
	GeneralUnitStatusPendingReturn = "pending_return"
	GeneralUnitStatusRepairing     = "repairing"
	GeneralUnitStatusScrapped      = "scrapped"
	GeneralUnitStatusMissing       = "missing"

	GeneralAllocationStatusActive        = "active"
	GeneralAllocationStatusPendingReturn = "pending_return"
	GeneralAllocationStatusReturned      = "returned"
	GeneralAllocationStatusRepairing     = "repairing"
	GeneralAllocationStatusScrapped      = "scrapped"
	GeneralAllocationStatusMissing       = "missing"

	GeneralDispositionRestock   = "restock"
	GeneralDispositionRepair    = "repair"
	GeneralDispositionScrap     = "scrap"
	GeneralDispositionMissing   = "missing"
	GeneralDispositionKeepBound = "keep_bound"
)

// JSONAttributes stores category-specific fields without changing the stable
// columns shared by every general item.
type JSONAttributes map[string]interface{}

func (a JSONAttributes) Value() (driver.Value, error) {
	if a == nil {
		return "{}", nil
	}
	return json.Marshal(a)
}

func (a *JSONAttributes) Scan(value interface{}) error {
	if value == nil {
		*a = JSONAttributes{}
		return nil
	}
	data, err := lifecycleJSONBytes(value)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		*a = JSONAttributes{}
		return nil
	}
	var decoded JSONAttributes
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if decoded == nil {
		decoded = JSONAttributes{}
	}
	*a = decoded
	return nil
}

type FieldDefinition struct {
	Key       string   `json:"key"`
	Label     string   `json:"label"`
	Type      string   `json:"type"`
	Scope     string   `json:"scope,omitempty"`
	Required  bool     `json:"required"`
	Unit      string   `json:"unit,omitempty"`
	Options   []string `json:"options,omitempty"`
	Min       *float64 `json:"min,omitempty"`
	Max       *float64 `json:"max,omitempty"`
	SortOrder int      `json:"sort_order"`
}

type FieldSchema []FieldDefinition

func (s FieldSchema) Value() (driver.Value, error) {
	if s == nil {
		return "[]", nil
	}
	return json.Marshal(s)
}

func (s *FieldSchema) Scan(value interface{}) error {
	if value == nil {
		*s = FieldSchema{}
		return nil
	}
	data, err := lifecycleJSONBytes(value)
	if err != nil {
		return err
	}
	if len(data) == 0 {
		*s = FieldSchema{}
		return nil
	}
	var decoded FieldSchema
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	if decoded == nil {
		decoded = FieldSchema{}
	}
	*s = decoded
	return nil
}

func lifecycleJSONBytes(value interface{}) ([]byte, error) {
	switch typed := value.(type) {
	case []byte:
		return typed, nil
	case string:
		return []byte(typed), nil
	default:
		return nil, fmt.Errorf("不支持的 JSON 数据类型: %T", value)
	}
}

func (a AssetCategory) ValidateAttributes(attributes JSONAttributes) error {
	return a.validateAttributesForScope(attributes, "")
}

// ValidateItemAttributes validates fields stored on the shared item record.
// Historical schemas did not declare a scope, so an empty scope remains an
// item-level field for backward compatibility.
func (a AssetCategory) ValidateItemAttributes(attributes JSONAttributes) error {
	return a.validateAttributesForScope(attributes, FieldScopeItem)
}

func (a AssetCategory) validateAttributesForScope(attributes JSONAttributes, scope string) error {
	for _, field := range a.FieldSchema {
		fieldScope := strings.TrimSpace(field.Scope)
		if fieldScope == "" {
			fieldScope = FieldScopeItem
		}
		if scope != "" && fieldScope != scope {
			continue
		}
		key := strings.TrimSpace(field.Key)
		label := strings.TrimSpace(field.Label)
		if label == "" {
			label = key
		}
		value, exists := attributes[key]
		if field.Required && (!exists || emptyLifecycleFieldValue(value)) {
			return fmt.Errorf("%s为必填项", label)
		}
		if !exists || emptyLifecycleFieldValue(value) {
			continue
		}
		if err := validateLifecycleFieldValue(field, value, label); err != nil {
			return err
		}
	}
	return nil
}

func emptyLifecycleFieldValue(value interface{}) bool {
	if value == nil {
		return true
	}
	switch typed := value.(type) {
	case string:
		return strings.TrimSpace(typed) == ""
	case []string:
		return len(typed) == 0
	case []interface{}:
		return len(typed) == 0
	default:
		return false
	}
}

func validateLifecycleFieldValue(field FieldDefinition, value interface{}, label string) error {
	switch field.Type {
	case FieldTypeText, FieldTypeDate:
		if _, ok := value.(string); !ok {
			return fmt.Errorf("%s必须为文本", label)
		}
	case FieldTypeNumber:
		number, ok := lifecycleNumber(value)
		if !ok {
			return fmt.Errorf("%s必须为数字", label)
		}
		if field.Min != nil && number < *field.Min {
			return fmt.Errorf("%s不能小于%g", label, *field.Min)
		}
		if field.Max != nil && number > *field.Max {
			return fmt.Errorf("%s不能大于%g", label, *field.Max)
		}
	case FieldTypeBoolean:
		if _, ok := value.(bool); !ok {
			return fmt.Errorf("%s必须为布尔值", label)
		}
	case FieldTypeSelect:
		selected, ok := value.(string)
		if !ok || !containsLifecycleOption(field.Options, selected) {
			return fmt.Errorf("%s的值不在允许范围内", label)
		}
	case FieldTypeMultiSelect:
		values, ok := lifecycleStringSlice(value)
		if !ok {
			return fmt.Errorf("%s必须为多选值", label)
		}
		for _, selected := range values {
			if !containsLifecycleOption(field.Options, selected) {
				return fmt.Errorf("%s的值不在允许范围内", label)
			}
		}
	default:
		return fmt.Errorf("%s使用了不支持的字段类型%s", label, field.Type)
	}
	return nil
}

func lifecycleNumber(value interface{}) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case float32:
		return float64(typed), true
	case int:
		return float64(typed), true
	case int8:
		return float64(typed), true
	case int16:
		return float64(typed), true
	case int32:
		return float64(typed), true
	case int64:
		return float64(typed), true
	case uint:
		return float64(typed), true
	case uint8:
		return float64(typed), true
	case uint16:
		return float64(typed), true
	case uint32:
		return float64(typed), true
	case uint64:
		return float64(typed), true
	case json.Number:
		parsed, err := typed.Float64()
		return parsed, err == nil
	case string:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(typed), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func lifecycleStringSlice(value interface{}) ([]string, bool) {
	switch typed := value.(type) {
	case []string:
		return typed, true
	case []interface{}:
		values := make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				return nil, false
			}
			values = append(values, text)
		}
		return values, true
	default:
		return nil, false
	}
}

func containsLifecycleOption(options []string, selected string) bool {
	for _, option := range options {
		if option == selected {
			return true
		}
	}
	return false
}

type GeneralStockBatch struct {
	ID                int64          `gorm:"primaryKey" json:"id,string"`
	ItemID            int64          `gorm:"not null;index;uniqueIndex:idx_general_batch_key" json:"item_id,string"`
	Item              *GeneralItem   `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	BatchNo           string         `gorm:"size:64;not null;uniqueIndex:idx_general_batch_key" json:"batch_no"`
	InboundOrderID    *int64         `gorm:"index" json:"inbound_order_id,string,omitempty"`
	SupplierID        *int64         `gorm:"index" json:"supplier_id,string,omitempty"`
	StorageLocation   string         `gorm:"size:100;index" json:"storage_location"`
	Source            string         `gorm:"size:32;index" json:"source"`
	Quantity          int            `gorm:"not null" json:"quantity"`
	AvailableQuantity int            `gorm:"not null;index" json:"available_quantity"`
	UnitPrice         float64        `json:"unit_price"`
	ProductionDate    *time.Time     `json:"production_date,omitempty"`
	ExpiryDate        *time.Time     `json:"expiry_date,omitempty"`
	Attributes        JSONAttributes `gorm:"type:text" json:"attributes"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
}

func (GeneralStockBatch) TableName() string { return "general_stock_batches" }

func legacyGeneralBatchNo(itemID int64) string {
	return fmt.Sprintf("LEGACY-%d", itemID)
}

func backfillLegacyGeneralStockBatches(db *gorm.DB) error {
	if db == nil {
		return errors.New("db is nil")
	}
	type generalStockTotal struct {
		ItemID int64
		Total  int
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var totals []generalStockTotal
		if err := tx.Model(&GeneralStock{}).
			Select("item_id, COALESCE(SUM(stock_quantity), 0) AS total").
			Where("stock_quantity > 0").
			Group("item_id").
			Scan(&totals).Error; err != nil {
			return err
		}
		for _, total := range totals {
			var batchCount int64
			if err := tx.Model(&GeneralStockBatch{}).Where("item_id = ?", total.ItemID).Count(&batchCount).Error; err != nil {
				return err
			}
			if batchCount > 0 {
				continue
			}
			batch := GeneralStockBatch{
				ItemID:            total.ItemID,
				BatchNo:           legacyGeneralBatchNo(total.ItemID),
				Source:            "legacy",
				Quantity:          total.Total,
				AvailableQuantity: total.Total,
				Attributes:        JSONAttributes{},
			}
			if err := tx.Create(&batch).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

type GeneralAssetUnit struct {
	ID              int64              `gorm:"primaryKey" json:"id,string"`
	ItemID          int64              `gorm:"not null;index" json:"item_id,string"`
	Item            *GeneralItem       `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	BatchID         int64              `gorm:"not null;index" json:"batch_id,string"`
	Batch           *GeneralStockBatch `gorm:"foreignKey:BatchID" json:"batch,omitempty"`
	UnitNo          string             `gorm:"size:64;index" json:"unit_no"`
	SerialNumber    string             `gorm:"size:128;not null;uniqueIndex" json:"serial_number"`
	Status          string             `gorm:"size:24;not null;index" json:"status"`
	Condition       string             `gorm:"size:32" json:"condition"`
	StorageLocation string             `gorm:"size:100;index" json:"storage_location"`
	Attributes      JSONAttributes     `gorm:"type:text" json:"attributes"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
	DeletedAt       gorm.DeletedAt     `gorm:"index" json:"-"`
}

func (GeneralAssetUnit) TableName() string { return "general_asset_units" }

type GeneralAssetAllocation struct {
	ID                    int64              `gorm:"primaryKey" json:"id,string"`
	PostingKey            string             `gorm:"size:64;index" json:"posting_key"`
	ItemID                int64              `gorm:"not null;index" json:"item_id,string"`
	Item                  *GeneralItem       `gorm:"foreignKey:ItemID" json:"item,omitempty"`
	BatchID               *int64             `gorm:"index" json:"batch_id,string,omitempty"`
	Batch                 *GeneralStockBatch `gorm:"foreignKey:BatchID" json:"batch,omitempty"`
	UnitID                *int64             `gorm:"index" json:"unit_id,string,omitempty"`
	Unit                  *GeneralAssetUnit  `gorm:"foreignKey:UnitID" json:"unit,omitempty"`
	TargetType            string             `gorm:"size:24;not null;index" json:"target_type"`
	TargetUserID          *int64             `gorm:"index" json:"target_user_id,string,omitempty"`
	TargetDepartmentID    *int64             `gorm:"index" json:"target_department_id,string,omitempty"`
	TargetStorageLocation string             `gorm:"size:100;index" json:"target_storage_location,omitempty"`
	TargetITAssetID       *int64             `gorm:"index" json:"target_it_asset_id,string,omitempty"`
	Quantity              int                `gorm:"not null" json:"quantity"`
	Status                string             `gorm:"size:24;not null;index" json:"status"`
	OutboundOrderID       *int64             `gorm:"index" json:"outbound_order_id,string,omitempty"`
	ReturnOrderID         *int64             `gorm:"index" json:"return_order_id,string,omitempty"`
	StartedAt             time.Time          `json:"started_at"`
	EndedAt               *time.Time         `json:"ended_at,omitempty"`
	CreatedAt             time.Time          `json:"created_at"`
	UpdatedAt             time.Time          `json:"updated_at"`
}

func (GeneralAssetAllocation) TableName() string { return "general_asset_allocations" }

func (a GeneralAssetAllocation) Validate() error {
	if a.ItemID <= 0 {
		return errors.New("物料不能为空")
	}
	if a.Quantity <= 0 {
		return errors.New("分配数量必须大于0")
	}
	if a.UnitID != nil && a.Quantity != 1 {
		return errors.New("序列化资产的分配数量必须为1")
	}
	targets := 0
	if a.TargetUserID != nil && *a.TargetUserID > 0 {
		targets++
	}
	if a.TargetDepartmentID != nil && *a.TargetDepartmentID > 0 {
		targets++
	}
	if strings.TrimSpace(a.TargetStorageLocation) != "" {
		targets++
	}
	if a.TargetITAssetID != nil && *a.TargetITAssetID > 0 {
		targets++
	}
	if targets != 1 {
		return errors.New("只能指定一个去向")
	}
	switch a.TargetType {
	case GeneralTargetUser:
		if a.TargetUserID == nil || *a.TargetUserID <= 0 {
			return errors.New("个人去向必须指定用户")
		}
	case GeneralTargetDepartment:
		if a.TargetDepartmentID == nil || *a.TargetDepartmentID <= 0 {
			return errors.New("部门去向必须指定部门")
		}
	case GeneralTargetStorageLocation:
		if strings.TrimSpace(a.TargetStorageLocation) == "" {
			return errors.New("位置去向必须指定存放位置")
		}
	case GeneralTargetITAsset:
		if a.TargetITAssetID == nil || *a.TargetITAssetID <= 0 {
			return errors.New("IT设备去向必须指定设备")
		}
	default:
		return errors.New("不支持的分配去向")
	}
	return nil
}
