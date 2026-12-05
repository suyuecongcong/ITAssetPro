package service

import (
	"context"
	"strings"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"
)

// EnsureChatSession returns existing session or creates a new one.
func EnsureChatSession(ctx context.Context, userID int64, sessionID *util.FlexInt64, seed string) (int64, error) {
	if userID <= 0 {
		return 0, model.ErrInvalidArgument
	}
	if sessionID != nil {
		if id := sessionID.Int64(); id > 0 {
			var existing model.ChatSession
			if err := model.DB.WithContext(ctx).First(&existing, "id = ? AND user_id = ?", id, userID).Error; err == nil {
				return existing.ID, nil
			}
		}
	}

	title := strings.TrimSpace(seed)
	if title == "" {
		title = "新的会话"
	}
	if len([]rune(title)) > 40 {
		runes := []rune(title)
		title = string(runes[:40])
	}

	now := time.Now()
	session := model.ChatSession{
		UserID:    userID,
		Title:     title,
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := model.DB.WithContext(ctx).Create(&session).Error; err != nil {
		return 0, err
	}
	return session.ID, nil
}
