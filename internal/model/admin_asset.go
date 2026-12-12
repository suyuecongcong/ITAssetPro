package model

import (
	"time"

	"gorm.io/gorm"
)

// AdminAsset 行政固定资产（个体跟踪）
type AdminAsset struct {
	ID                int64          `gorm:"primaryKey" json:"id"`
	AssetNo           string         `gorm:"uniqueIndex;size:50;not null" json:"asset_no"`
	Category          string         `gorm:"size:50;not null;index" json:"category"`
	Name              string         `gorm:"size:100;not null" json:"name"`
	Brand             string         `gorm:"size:50" json:"brand"`
	Model             string         `gorm:"size:100" json:"model"`
	Color             string         `gorm:"size:50" json:"color"`
	Size              string         `gorm:"size:100" json:"size"`
	PurchaseDate      *time.Time     `json:"purchase_date"`
	PurchasePrice     float64        `gorm:"type:decimal(12,2)" json:"purchase_price"`
	SupplierID        *int64         `gorm:"index" json:"supplier_id"`
	FinanceAssetNo    string         `gorm:"size:50" json:"finance_asset_no"`
	IsFixedAsset      bool           `gorm:"not null;default:false;index" json:"is_fixed_asset"`
	AssetLevel        string         `gorm:"size:20;index" json:"asset_level"`
	OriginalValue     float64        `gorm:"type:decimal(12,2)" json:"original_value"`
	NetValue          float64        `gorm:"type:decimal(12,2)" json:"net_value"`
	Status            string         `gorm:"size:20;not null;default:idle;index" json:"status"`
	Location          string         `gorm:"size:200" json:"location"`
	ResponsibleUserID *int64         `gorm:"index" json:"responsible_user_id"`
	ResponsibleDeptID *int64         `gorm:"index" json:"responsible_dept_id"`
	PendingUserID     *int64         `gorm:"index" json:"pending_user_id"`
	PendingDeptID     *int64         `gorm:"index" json:"pending_dept_id"`
	PhotoURL          string         `gorm:"size:255" json:"photo_url"`
	QRCodeURL         string         `gorm:"size:255" json:"qr_code_url"`
	Material          string         `gorm:"size:50" json:"material"`
	LocationDetail    string         `gorm:"size:200" json:"location_detail"`
	SN                string         `gorm:"size:100" json:"sn"`
	WarrantyEndDate   *time.Time     `json:"warranty_end_date"`
	PlateNumber       string         `gorm:"size:50" json:"plate_number"`
	EngineNo          string         `gorm:"size:100" json:"engine_no"`
	InsuranceDate     *time.Time     `json:"insurance_date"`
	PowerRating       string         `gorm:"size:50" json:"power_rating"`
	Remark            string         `gorm:"size:500" json:"remark"`
	CreatedAt         time.Time      `json:"created_at"`
	UpdatedAt         time.Time      `json:"updated_at"`
	DeletedAt         gorm.DeletedAt `gorm:"index" json:"-"`
}

func (AdminAsset) TableName() string { return "admin_assets" }
