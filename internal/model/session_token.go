package model

import (
	"time"

	"gorm.io/gorm"
)

// SessionToken 登录会话表，存储颁发的 JWT，用于数据库侧校验/失效处理
type SessionToken struct {
	ID        int64     `gorm:"primaryKey" json:"id"`
	Token     string    `gorm:"uniqueIndex;size:512;not null" json:"token"`
	UserID    int64     `gorm:"index;not null" json:"user_id"`
	ExpiresAt time.Time `json:"expires_at"`
	Revoked   bool      `gorm:"default:false" json:"revoked"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

func (SessionToken) TableName() string {
	return "session_tokens"
}

// CreateSessionToken 记录新的会话
func CreateSessionToken(token string, userID int64, expiresAt time.Time) error {
	st := SessionToken{
		Token:     token,
		UserID:    userID,
		ExpiresAt: expiresAt,
	}
	return DB.Create(&st).Error
}

// GetActiveSessionToken 按 token 查询未过期且未注销的会话
func GetActiveSessionToken(token string) (*SessionToken, error) {
	var st SessionToken
	if err := DB.Where("token = ? AND revoked = ?", token, false).First(&st).Error; err != nil {
		return nil, err
	}
	if st.ExpiresAt.Before(time.Now()) {
		return nil, gorm.ErrRecordNotFound
	}
	return &st, nil
}

// RevokeSessionToken 将指定 token 标记为已注销
func RevokeSessionToken(token string) error {
	return DB.Model(&SessionToken{}).Where("token = ?", token).Update("revoked", true).Error
}

// TouchSessionToken 更新会话的最后活动时间
func TouchSessionToken(token string) error {
	return DB.Model(&SessionToken{}).Where("token = ? AND revoked = ?", token, false).Update("updated_at", time.Now()).Error
}
