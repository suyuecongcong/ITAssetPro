package handler

import (
	"encoding/json"
	"fmt"
	"strconv"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/pkg/logger"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

// LogOperation 记录操作日志
func LogOperation(c *gin.Context, opType, targetType string, targetID interface{}, targetName, description string) {
	userID := middleware.GetCurrentUserID(c)
	role := middleware.GetCurrentRole(c)

	var user model.User
	model.DB.First(&user, userID)

	var targetIDStr string
	switch v := targetID.(type) {
	case int64:
		targetIDStr = strconv.FormatInt(v, 10)
	case int:
		targetIDStr = strconv.Itoa(v)
	case string:
		targetIDStr = v
	default:
		targetIDStr = fmt.Sprintf("%v", v)
	}

	opLog := model.OperationLog{
		ID:          util.GenerateID(),
		UserID:      userID,
		Username:    user.Username,
		UserRole:    role,
		OpType:      opType,
		TargetType:  targetType,
		TargetID:    targetIDStr,
		TargetName:  targetName,
		Description: description,
		IP:          c.ClientIP(),
		UserAgent:   c.Request.UserAgent(),
	}

	if err := model.DB.Create(&opLog).Error; err != nil {
		logger.Error("Failed to create operation log:", "error", err)

	}
}

func LogOperationWithDetailAs(c *gin.Context, userID int64, role string, opType, targetType string, targetID interface{}, targetName, description string, detail interface{}) {
	var user model.User
	model.DB.First(&user, userID)

	var targetIDStr string
	switch v := targetID.(type) {
	case int64:
		targetIDStr = strconv.FormatInt(v, 10)
	case int:
		targetIDStr = strconv.Itoa(v)
	case string:
		targetIDStr = v
	default:
		targetIDStr = fmt.Sprintf("%v", v)
	}

	var detailStr string
	if detail != nil {
		if b, err := json.Marshal(detail); err == nil {
			detailStr = string(b)
		}
	}

	opLog := model.OperationLog{
		ID:          util.GenerateID(),
		UserID:      userID,
		Username:    user.Username,
		UserRole:    role,
		OpType:      opType,
		TargetType:  targetType,
		TargetID:    targetIDStr,
		TargetName:  targetName,
		Description: description,
		Detail:      detailStr,
		IP:          c.ClientIP(),
		UserAgent:   c.Request.UserAgent(),
	}

	if err := model.DB.Create(&opLog).Error; err != nil {
		logger.Error("Failed to create operation log:", "error", err)

	}
}

// LogOperationWithDetail 记录操作日志（带详细信息）
func LogOperationWithDetail(c *gin.Context, opType, targetType string, targetID interface{}, targetName, description string, detail interface{}) {
	userID := middleware.GetCurrentUserID(c)
	role := middleware.GetCurrentRole(c)

	var user model.User
	model.DB.First(&user, userID)

	var targetIDStr string
	switch v := targetID.(type) {
	case int64:
		targetIDStr = strconv.FormatInt(v, 10)
	case int:
		targetIDStr = strconv.Itoa(v)
	case string:
		targetIDStr = v
	default:
		targetIDStr = fmt.Sprintf("%v", v)
	}

	var detailStr string
	if detail != nil {
		if b, err := json.Marshal(detail); err == nil {
			detailStr = string(b)
		}
	}

	opLog := model.OperationLog{
		ID:          util.GenerateID(),
		UserID:      userID,
		Username:    user.Username,
		UserRole:    role,
		OpType:      opType,
		TargetType:  targetType,
		TargetID:    targetIDStr,
		TargetName:  targetName,
		Description: description,
		Detail:      detailStr,
		IP:          c.ClientIP(),
		UserAgent:   c.Request.UserAgent(),
	}

	if err := model.DB.Create(&opLog).Error; err != nil {
		logger.Error("Failed to create operation log:", "error", err)

	}
}
