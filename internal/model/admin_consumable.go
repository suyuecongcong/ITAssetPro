package model

import "time"

// AdminConsumableItem 行政耗材基础信息（数量跟踪）
type AdminConsumableItem struct {
	ID          int64     `gorm:"primaryKey" json:"id"`
	Category    string    `gorm:"size:50;not null;index" json:"category"`
	Name        string    `gorm:"size:100;not null" json:"name"`
	Brand       string    `gorm:"size:100" json:"brand"`
	Model       string    `gorm:"size:100" json:"model"`
	Unit        string    `gorm:"size:20" json:"unit"`
	Description string    `gorm:"size:255" json:"description"`
	Enabled     bool      `gorm:"default:true" json:"enabled"`
	Returnable  bool      `gorm:"not null;default:false" json:"returnable"`
	Repairable  bool      `gorm:"not null;default:false" json:"repairable"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (AdminConsumableItem) TableName() string { return "admin_consumable_items" }

// AdminConsumableStock 行政耗材库存
type AdminConsumableStock struct {
	ID            int64     `gorm:"primaryKey" json:"id"`
	ItemID        int64     `gorm:"index;not null" json:"item_id"`
	StockQuantity int       `gorm:"default:0" json:"stock_quantity"`
	SafetyStock   int       `gorm:"default:0" json:"safety_stock"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func (AdminConsumableStock) TableName() string { return "admin_consumable_stocks" }
