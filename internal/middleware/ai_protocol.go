package middleware

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"ITAssetPro/internal/service"

	"github.com/gin-gonic/gin"
)

const chatActionSessionIDHeader = "X-Chat-Session-ID"

func abortAIChatStreamAuthentication(c *gin.Context, cause string) bool {
	aiErr := service.NewUnauthenticatedAIError(errors.New(cause))
	return abortAIChatStreamError(c, aiErr) || abortAIChatActionError(c, aiErr)
}

func abortAIChatStreamForbidden(c *gin.Context, cause string) bool {
	aiErr := service.NewForbiddenAIError(errors.New(cause))
	return abortAIChatStreamError(c, aiErr) || abortAIChatActionError(c, aiErr)
}

func abortAIChatStreamError(c *gin.Context, aiErr *service.AIError) bool {
	if c == nil || c.Request == nil || c.Request.Method != http.MethodPost || c.Request.URL.Path != "/api/chat/stream" {
		return false
	}
	response := service.ChatResponse{
		Type:  service.ChatResponseTypeError,
		Error: &service.PublicAIError{Code: aiErr.Code, Message: aiErr.PublicMessage},
	}
	payload, _ := json.Marshal(response)
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(aiErr.HTTPStatus)
	_, _ = fmt.Fprintf(c.Writer, "event: final\ndata: %s\n\n", payload)
	c.Writer.Flush()
	c.Abort()
	return true
}

func abortAIChatActionRateLimited(c *gin.Context, cause string) bool {
	if !isAIChatActionCommandRequest(c) {
		return false
	}
	return abortAIChatActionError(c, service.NewRateLimitedAIError(errors.New(cause)))
}

func abortAIChatActionError(c *gin.Context, aiErr *service.AIError) bool {
	if !isAIChatActionCommandRequest(c) {
		return false
	}
	sessionID := ""
	if parsed, err := strconv.ParseInt(strings.TrimSpace(c.GetHeader(chatActionSessionIDHeader)), 10, 64); err == nil && parsed > 0 {
		sessionID = strconv.FormatInt(parsed, 10)
	}
	c.AbortWithStatusJSON(aiErr.HTTPStatus, service.ChatResponse{
		Type:      service.ChatResponseTypeError,
		Error:     &service.PublicAIError{Code: aiErr.Code, Message: aiErr.PublicMessage},
		SessionID: sessionID,
	})
	return true
}

func isAIChatActionCommandRequest(c *gin.Context) bool {
	if c == nil || c.Request == nil || c.Request.Method != http.MethodPost {
		return false
	}
	parts := strings.Split(strings.Trim(c.Request.URL.Path, "/"), "/")
	return len(parts) == 5 && parts[0] == "api" && parts[1] == "chat" && parts[2] == "actions" && parts[3] != "" && (parts[4] == "confirm" || parts[4] == "cancel")
}
