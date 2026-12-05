package model

import (
	"strings"
	"time"
)

// Supplier 供应商信息
type Supplier struct {
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Name        string    `gorm:"size:200;uniqueIndex;not null" json:"name"`
	Address     string    `gorm:"size:255" json:"address"`
	Contact     string    `gorm:"size:100" json:"contact"`
	Phone       string    `gorm:"size:100" json:"phone"`
	CreatedByID int64     `gorm:"index" json:"created_by_id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// UpdateSupplier 更新供应商信息
func UpdateSupplier(id int64, name, address, contact, phone string) (*Supplier, error) {
	var supplier Supplier
	if err := DB.First(&supplier, id).Error; err != nil {
		return nil, err
	}

	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return nil, nil
	}

	updates := map[string]interface{}{
		"name":       cleanName,
		"address":    strings.TrimSpace(address),
		"contact":    strings.TrimSpace(contact),
		"phone":      strings.TrimSpace(phone),
		"updated_at": time.Now(),
	}

	if err := DB.Model(&supplier).Updates(updates).Error; err != nil {
		return nil, err
	}

	supplier.Name = cleanName
	supplier.Address = strings.TrimSpace(address)
	supplier.Contact = strings.TrimSpace(contact)
	supplier.Phone = strings.TrimSpace(phone)

	return &supplier, nil
}

// UpsertSupplier 保存或更新供应商基础信息
func UpsertSupplier(name, address, contact, phone string, createdBy int64) (*Supplier, error) {
	cleanName := strings.TrimSpace(name)
	if cleanName == "" {
		return nil, nil
	}

	var supplier Supplier
	tx := DB.Where("name = ?", cleanName).First(&supplier)
	if tx.Error == nil {
		updates := map[string]interface{}{}
		if addr := strings.TrimSpace(address); addr != "" {
			updates["address"] = addr
		}
		if ct := strings.TrimSpace(contact); ct != "" {
			updates["contact"] = ct
		}
		if ph := strings.TrimSpace(phone); ph != "" {
			updates["phone"] = ph
		}
		if len(updates) > 0 {
			DB.Model(&supplier).Updates(updates)
		}
		return &supplier, nil
	}

	supplier = Supplier{
		Name:        cleanName,
		Address:     strings.TrimSpace(address),
		Contact:     strings.TrimSpace(contact),
		Phone:       strings.TrimSpace(phone),
		CreatedByID: createdBy,
	}
	if err := DB.Create(&supplier).Error; err != nil {
		return nil, err
	}
	return &supplier, nil
}

// ListSuppliers 按关键词模糊匹配名称（分页）
func ListSuppliers(keyword string, page, pageSize int) ([]Supplier, int64, error) {
	var suppliers []Supplier
	var total int64

	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}

	q := DB.Model(&Supplier{})
	kw := strings.TrimSpace(keyword)
	if kw != "" {
		pattern := "%%%" + kw + "%%%"
		q = q.Where("name LIKE ?", pattern)
	}

	if err := q.Count(&total).Error; err != nil {
		return nil, 0, err
	}

	if err := q.Order("updated_at DESC, created_at DESC").Offset((page - 1) * pageSize).Limit(pageSize).Find(&suppliers).Error; err != nil {
		return nil, 0, err
	}
	return suppliers, total, nil
}

// DeleteSupplier 删除供应商
func DeleteSupplier(id int64) error {
	return DB.Delete(&Supplier{}, id).Error
}
