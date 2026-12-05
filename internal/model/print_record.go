package model

import (
	"strings"
	"time"

	"gorm.io/gorm/clause"
)

const (
	PrintTypeAssetLabel    = "asset_label"
	PrintTypeAcceptance    = "acceptance_capitalization"
	PrintTypeAssetOutbound = "asset_outbound"
)

// PrintRecord 统一打印持久化记录
// print_type + record_id 唯一，重复打印将更新打印人和打印时间
// record_id 使用字符串，兼容 workflow_id / detail_id / asset_id 等多类型主键。
type PrintRecord struct {
	ID              int64     `gorm:"primaryKey" json:"id"`
	PrintType       string    `gorm:"size:64;not null;index:idx_print_records_type_record,unique" json:"print_type"`
	RecordID        string    `gorm:"size:128;not null;index:idx_print_records_type_record,unique;index" json:"record_id"`
	PrintedByUserID int64     `gorm:"index" json:"printed_by_user_id"`
	PrintedByName   string    `gorm:"size:100" json:"printed_by_name"`
	PrintedAt       time.Time `gorm:"index" json:"printed_at"`
	CreatedAt       time.Time `gorm:"autoCreateTime" json:"created_at"`
	UpdatedAt       time.Time `gorm:"autoUpdateTime" json:"updated_at"`
}

func nextPrintRecordID() int64 {
	return time.Now().UnixNano()
}

func (PrintRecord) TableName() string {
	return "print_records"
}

func normalizePrintRecordIDs(recordIDs []string) []string {
	if len(recordIDs) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(recordIDs))
	result := make([]string, 0, len(recordIDs))
	for _, raw := range recordIDs {
		id := strings.TrimSpace(raw)
		if id == "" {
			continue
		}
		if _, exists := seen[id]; exists {
			continue
		}
		seen[id] = struct{}{}
		result = append(result, id)
	}
	return result
}

// UpsertPrintRecords 将记录标记为已打印（幂等）
func UpsertPrintRecords(printType string, recordIDs []string, printedByUserID int64, printedByName string) error {
	printType = strings.TrimSpace(printType)
	if printType == "" {
		return nil
	}
	normalized := normalizePrintRecordIDs(recordIDs)
	if len(normalized) == 0 {
		return nil
	}
	now := time.Now()
	records := make([]PrintRecord, 0, len(normalized))
	for _, rid := range normalized {
		records = append(records, PrintRecord{
			ID:              nextPrintRecordID(),
			PrintType:       printType,
			RecordID:        rid,
			PrintedByUserID: printedByUserID,
			PrintedByName:   strings.TrimSpace(printedByName),
			PrintedAt:       now,
			CreatedAt:       now,
			UpdatedAt:       now,
		})
	}
	return DB.Clauses(clause.OnConflict{
		Columns: []clause.Column{{Name: "print_type"}, {Name: "record_id"}},
		DoUpdates: clause.Assignments(map[string]interface{}{
			"printed_by_user_id": printedByUserID,
			"printed_by_name":    strings.TrimSpace(printedByName),
			"printed_at":         now,
			"updated_at":         now,
		}),
	}).Create(&records).Error
}

// LoadPrintRecordMap 按类型批量读取打印记录
func LoadPrintRecordMap(printType string, recordIDs []string) (map[string]PrintRecord, error) {
	result := make(map[string]PrintRecord)
	printType = strings.TrimSpace(printType)
	if printType == "" {
		return result, nil
	}
	normalized := normalizePrintRecordIDs(recordIDs)
	if len(normalized) == 0 {
		return result, nil
	}
	var rows []PrintRecord
	if err := DB.Where("print_type = ?", printType).Where("record_id IN ?", normalized).Find(&rows).Error; err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.RecordID] = row
	}
	return result, nil
}
