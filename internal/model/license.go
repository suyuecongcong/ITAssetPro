package model

import "time"

// LicenseStatus 授权状态常量
const (
	LicenseStatusActive  = "active"
	LicenseStatusExpired = "expired"
	LicenseStatusRevoked = "revoked"
)

// License 授权记录
type License struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	LicenseKey  string    `gorm:"type:text;not null" json:"-"`
	DeviceCode  string    `gorm:"type:varchar(64);not null" json:"device_code"`
	ActivatedAt time.Time `gorm:"not null" json:"activated_at"`
	Status      string    `gorm:"type:varchar(20);not null;default:active" json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (License) TableName() string {
	return "licenses"
}
