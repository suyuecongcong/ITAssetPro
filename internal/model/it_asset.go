package model

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// ITAsset IT 设备资产模型（从 Asset 演化，保留全部字段）
type ITAsset struct {
	InboundWithdrawn        bool           `gorm:"not null;default:false" json:"-"`
	ID                      int64          `gorm:"primaryKey" json:"id"`
	AssetNo                 string         `gorm:"uniqueIndex:idx_it_assets_asset_no,where:inbound_withdrawn = false OR deleted_at IS NULL;size:50;not null" json:"asset_no"`
	Category                string         `gorm:"size:20;not null" json:"category"`
	Ownership               string         `gorm:"size:20;not null;default:public" json:"ownership"`
	Name                    string         `gorm:"size:100;not null" json:"name"`
	Brand                   string         `gorm:"size:50" json:"brand"`
	Model                   string         `gorm:"size:100" json:"model"`
	SN                      string         `gorm:"uniqueIndex:idx_it_assets_sn,where:inbound_withdrawn = false OR deleted_at IS NULL;size:100" json:"sn"`
	Specifications          Specifications `gorm:"type:text" json:"specifications"`
	PurchaseDate            *time.Time     `json:"purchase_date"`
	PurchasePrice           float64        `gorm:"type:decimal(12,2)" json:"purchase_price"`
	Supplier                string         `gorm:"size:100" json:"supplier"`
	WarrantyYears           int            `json:"warranty_years"`
	WarrantyEndDate         *time.Time     `json:"warranty_end_date"`
	Status                  string         `gorm:"size:20;not null;default:idle" json:"status"`
	InboundDate             *time.Time     `json:"inbound_date"`
	Location                string         `gorm:"size:200" json:"location"`
	ResponsibleUserID       *int64         `gorm:"index" json:"responsible_user_id"`
	ResponsibleUser         *User          `gorm:"foreignKey:ResponsibleUserID" json:"responsible_user,omitempty"`
	ResponsibleDepartmentID *int64         `gorm:"index" json:"responsible_department_id"`
	ResponsibleDepartment   *Department    `gorm:"foreignKey:ResponsibleDepartmentID" json:"responsible_department,omitempty"`
	PendingUserID           *int64         `gorm:"index" json:"pending_user_id"`
	PendingUser             *User          `gorm:"foreignKey:PendingUserID" json:"pending_user,omitempty"`
	PendingDepartmentID     *int64         `gorm:"index" json:"pending_department_id"`
	PendingDepartment       *Department    `gorm:"foreignKey:PendingDepartmentID" json:"pending_department,omitempty"`
	PendingLocation         string         `gorm:"size:200" json:"pending_location"`
	ReturnRequestedByID     *int64         `gorm:"index" json:"return_requested_by_id"`
	ReturnRequestedBy       *User          `gorm:"foreignKey:ReturnRequestedByID" json:"return_requested_by,omitempty"`
	ReturnRequestRemark     string         `gorm:"size:500" json:"return_request_remark"`
	ReturnRequestedAt       *time.Time     `json:"return_requested_at"`
	PhotoURL                string         `gorm:"size:255" json:"photo_url"`
	QRCodeURL               string         `gorm:"size:255" json:"qr_code_url"`
	FinanceAssetNo          string         `gorm:"size:50" json:"finance_asset_no"`
	IsFixedAsset            bool           `gorm:"not null;default:false;index" json:"is_fixed_asset"`
	AssetLevel              string         `gorm:"size:20;index" json:"asset_level"`
	OriginalValue           float64        `gorm:"type:decimal(12,2)" json:"original_value"`
	DepreciationYears       int            `json:"depreciation_years"`
	NetValue                float64        `gorm:"type:decimal(12,2)" json:"net_value"`
	InvoiceNo               string         `gorm:"size:100" json:"invoice_no"`
	ContractNo              string         `gorm:"size:100" json:"contract_no"`
	PurchaseOrderNo         string         `gorm:"size:100" json:"purchase_order_no"`
	PurchaseRequestNo       string         `gorm:"size:100" json:"purchase_request_no"`
	CreatedAt               time.Time      `json:"created_at"`
	UpdatedAt               time.Time      `json:"updated_at"`
	DeletedAt               gorm.DeletedAt `gorm:"index" json:"-"`
}

func (ITAsset) TableName() string { return "it_assets" }

func (a *ITAsset) IsIdle() bool  { return a.Status == ITAssetStatusIdle }
func (a *ITAsset) IsInUse() bool { return a.Status == ITAssetStatusInUse }

func (a *ITAsset) GetOwnershipName() string {
	switch strings.ToLower(strings.TrimSpace(a.Ownership)) {
	case ITAssetOwnershipPersonal:
		return "个人资产"
	default:
		return "公共资产"
	}
}

func (a *ITAsset) GetCategoryName() string {
	if name, ok := AssetCategoryLabelMap()[strings.TrimSpace(a.Category)]; ok {
		return name
	}
	return a.Category
}

func (a *ITAsset) GetStatusName() string {
	names := map[string]string{
		ITAssetStatusIdle:          "闲置",
		ITAssetStatusPendingAccept: "待接受",
		ITAssetStatusPendingReturn: "待归还确认",
		ITAssetStatusInUse:         "在用",
		ITAssetStatusMaintenance:   "维修中",
		ITAssetStatusInTransit:     "寄回中",
		ITAssetStatusScrapped:      "已报废",
		ITAssetStatusDisposed:      "已处置",
	}
	if name, ok := names[a.Status]; ok {
		return name
	}
	return a.Status
}

// ITAssetFromAsset 从旧 Asset 结构体转换为 ITAsset
func ITAssetFromAsset(a *Asset) *ITAsset {
	if a == nil {
		return nil
	}
	return &ITAsset{
		ID:                      a.ID,
		AssetNo:                 a.AssetNo,
		Category:                a.Category,
		Ownership:               a.Ownership,
		Name:                    a.Name,
		Brand:                   a.Brand,
		Model:                   a.Model,
		SN:                      a.SN,
		Specifications:          a.Specifications,
		PurchaseDate:            a.PurchaseDate,
		PurchasePrice:           a.PurchasePrice,
		Supplier:                a.Supplier,
		WarrantyYears:           a.WarrantyYears,
		WarrantyEndDate:         a.WarrantyEndDate,
		Status:                  a.Status,
		Location:                a.Location,
		ResponsibleUserID:       a.ResponsibleUserID,
		ResponsibleDepartmentID: a.ResponsibleDepartmentID,
		PendingUserID:           a.PendingUserID,
		PendingDepartmentID:     a.PendingDepartmentID,
		PendingLocation:         a.PendingLocation,
		ReturnRequestedByID:     a.ReturnRequestedByID,
		ReturnRequestRemark:     a.ReturnRequestRemark,
		ReturnRequestedAt:       a.ReturnRequestedAt,
		PhotoURL:                a.PhotoURL,
		QRCodeURL:               a.QRCodeURL,
		FinanceAssetNo:          a.FinanceAssetNo,
		OriginalValue:           a.OriginalValue,
		DepreciationYears:       a.DepreciationYears,
		NetValue:                a.NetValue,
		InvoiceNo:               a.InvoiceNo,
		ContractNo:              a.ContractNo,
		PurchaseOrderNo:         a.PurchaseOrderNo,
		PurchaseRequestNo:       a.PurchaseRequestNo,
		CreatedAt:               a.CreatedAt,
		UpdatedAt:               a.UpdatedAt,
		DeletedAt:               a.DeletedAt,
	}
}
