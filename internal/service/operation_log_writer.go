package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/util"

	"gorm.io/gorm"
)

// OperationLogWriter persists business audit records without depending on Gin.
type OperationLogWriter struct {
	DB *gorm.DB
}

func (w *OperationLogWriter) Write(ctx context.Context, actor ActorContext, opType, targetType, targetID, targetName, description string, detail any) (int64, error) {
	if w == nil || w.DB == nil {
		return 0, errors.New("operation log database is required")
	}
	if actor.UserID <= 0 {
		return 0, errors.New("operation log actor is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	var user model.User
	if err := w.DB.WithContext(ctx).Select("id", "username").First(&user, actor.UserID).Error; err != nil {
		return 0, err
	}
	detailJSON, err := operationLogDetailJSON(detail, actor.RequestID)
	if err != nil {
		return 0, err
	}
	log := model.OperationLog{
		ID:          util.GenerateID(),
		UserID:      actor.UserID,
		Username:    user.Username,
		UserRole:    operationLogActorRole(actor),
		OpType:      strings.TrimSpace(opType),
		TargetType:  strings.TrimSpace(targetType),
		TargetID:    strings.TrimSpace(targetID),
		TargetName:  strings.TrimSpace(targetName),
		Description: description,
		Detail:      detailJSON,
		IP:          actor.ClientIP,
		UserAgent:   actor.UserAgent,
	}
	if err := w.DB.WithContext(ctx).Create(&log).Error; err != nil {
		return 0, err
	}
	return log.ID, nil
}

func operationLogDetailJSON(detail any, requestID string) (string, error) {
	var payload map[string]any
	if detail != nil {
		encoded, err := json.Marshal(detail)
		if err != nil {
			return "", err
		}
		if err := json.Unmarshal(encoded, &payload); err != nil || payload == nil {
			payload = map[string]any{"detail": detail}
		}
	}
	if payload == nil {
		payload = map[string]any{}
	}
	if traceID := strings.TrimSpace(requestID); traceID != "" {
		payload["trace_id"] = traceID
		payload["request_id"] = traceID
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	return string(encoded), nil
}

func operationLogActorRole(actor ActorContext) string {
	for _, role := range actor.EffectiveRoles {
		role = strings.TrimSpace(role)
		if role != "" && role != model.RoleEmployee {
			return role
		}
	}
	for _, role := range actor.EffectiveRoles {
		if role = strings.TrimSpace(role); role != "" {
			return role
		}
	}
	return model.RoleEmployee
}
