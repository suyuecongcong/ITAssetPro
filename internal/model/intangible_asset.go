package model

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// IntangibleAsset 无形资产（个体跟踪）
type IntangibleAsset struct {
	ID                         int64          `gorm:"primaryKey" json:"id"`
	AssetNo                    string         `gorm:"uniqueIndex;size:50;not null" json:"asset_no"`
	Category                   string         `gorm:"size:50;not null;index" json:"category"`
	Name                       string         `gorm:"size:100;not null" json:"name"`
	Version                    string         `gorm:"size:50" json:"version"`
	Description                string         `gorm:"size:255" json:"description"`
	LicenseKey                 string         `gorm:"size:255" json:"license_key"`
	RegistrationNo             string         `gorm:"size:100" json:"registration_no"`
	Registrar                  string         `gorm:"size:100" json:"registrar"`
	RegisteredDate             *time.Time     `json:"registered_date"`
	ExpiryDate                 *time.Time     `json:"expiry_date"`
	LicensedQuantity           int            `json:"licensed_quantity"`
	AssignedQuantity           int            `json:"assigned_quantity"`
	Scope                      string         `gorm:"size:255" json:"scope"`
	PurchaseDate               *time.Time     `json:"purchase_date"`
	PurchasePrice              float64        `gorm:"type:decimal(12,2)" json:"purchase_price"`
	SupplierID                 *int64         `gorm:"index" json:"supplier_id"`
	Status                     string         `gorm:"size:20;not null;default:idle;index" json:"status"`
	ResponsibleUserID          *int64         `gorm:"index" json:"responsible_user_id"`
	ResponsibleUser            *User          `gorm:"foreignKey:ResponsibleUserID" json:"responsible_user,omitempty"`
	ResponsibleDeptID          *int64         `gorm:"index" json:"responsible_dept_id"`
	ResponsibleDepartment      *Department    `gorm:"foreignKey:ResponsibleDeptID" json:"responsible_department,omitempty"`
	ResponsibleStorageLocation string         `gorm:"size:200" json:"responsible_storage_location"`
	AccountUsername            string         `gorm:"size:200" json:"account_username"`
	AccountPassword            string         `gorm:"size:500" json:"account_password"`
	AccountBalance             float64        `gorm:"type:decimal(12,2)" json:"account_balance"`
	BoundPhone                 string         `gorm:"size:50" json:"bound_phone"`
	BoundEmail                 string         `gorm:"size:200" json:"bound_email"`
	MembershipLevel            string         `gorm:"size:50" json:"membership_level"`
	MembershipStartDate        *time.Time     `json:"membership_start_date"`
	RemainingCredits           int            `json:"remaining_credits"`
	Remark                     string         `gorm:"type:text" json:"remark"`
	CreatedAt                  time.Time      `json:"created_at"`
	UpdatedAt                  time.Time      `json:"updated_at"`
	DeletedAt                  gorm.DeletedAt `gorm:"index" json:"-"`
}

func (IntangibleAsset) TableName() string { return "intangible_assets" }

// backfillLegacyIntangibleAssignments preserves pre-ledger assignments by
// appending one outbound order/item only when an assigned asset has no ledger.
func backfillLegacyIntangibleAssignments(db *gorm.DB) error {
	if db == nil {
		return fmt.Errorf("db is nil")
	}
	return db.Transaction(func(tx *gorm.DB) error {
		var assets []IntangibleAsset
		if err := tx.Where("assigned_quantity > 0").Find(&assets).Error; err != nil {
			return err
		}
		for _, asset := range assets {
			var count int64
			if err := tx.Model(&IntangibleOutboundOrderItem{}).Where("asset_id = ?", asset.ID).Count(&count).Error; err != nil {
				return err
			}
			if count > 0 {
				continue
			}
			order := IntangibleOutboundOrder{
				OrderNo: fmt.Sprintf("LEGACY-%d", asset.ID), Status: WorkflowStatusCompleted,
				TargetUserID: asset.ResponsibleUserID, TargetDepartmentID: asset.ResponsibleDeptID,
				TargetStorageLocation: asset.ResponsibleStorageLocation, Remark: "历史授权数据自动建账",
			}
			if err := tx.Create(&order).Error; err != nil {
				return err
			}
			item := IntangibleOutboundOrderItem{
				OrderID: order.ID, AssetID: asset.ID, AssetNo: asset.AssetNo, Name: asset.Name,
				AssignedQuantity: asset.AssignedQuantity,
			}
			if err := tx.Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
}
