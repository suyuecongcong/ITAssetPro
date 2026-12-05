package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type chatOrchestrator interface {
	Ask(context.Context, service.ActorContext, string) (service.ChatResponse, error)
	Stream(context.Context, service.ActorContext, string, service.ChatStreamCallback) (service.ChatResponse, error)
}

type chatDependencies struct {
	orchestrator  chatOrchestrator
	actors        service.ActorResolver
	ensureSession func(context.Context, int64, *util.FlexInt64, string) (int64, error)
}

const chatStreamResponseContextKey = "chat_stream_response"

// ChatHandler handles AI assistant requests.
type ChatHandler struct{ dependencies chatDependencies }

func NewChatHandler() *ChatHandler {
	return &ChatHandler{dependencies: chatDependencies{
		orchestrator:  service.NewDefaultAIOrchestrator(),
		actors:        service.NewDatabaseActorResolver(model.DB),
		ensureSession: service.EnsureChatSession,
	}}
}

type AskChatRequest struct {
	Question     string          `json:"question" binding:"required"`
	TargetUserID *util.FlexInt64 `json:"target_user_id,omitempty"`
	SessionID    *util.FlexInt64 `json:"session_id,omitempty"`
}

type ClearChatRequest struct {
	SessionID *util.FlexInt64 `json:"session_id,omitempty"`
}

type chatSessionResponse struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Title     string    `json:"title"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type chatHistoryResponse struct {
	ID           string    `json:"id"`
	UserID       string    `json:"user_id"`
	SessionID    string    `json:"session_id"`
	TargetUserID *string   `json:"target_user_id,omitempty"`
	Question     string    `json:"question"`
	Answer       string    `json:"answer"`
	CreatedAt    time.Time `json:"created_at"`
}

func presentChatSession(session model.ChatSession) chatSessionResponse {
	return chatSessionResponse{
		ID: strconv.FormatInt(session.ID, 10), UserID: strconv.FormatInt(session.UserID, 10),
		Title: session.Title, CreatedAt: session.CreatedAt, UpdatedAt: session.UpdatedAt,
	}
}

func presentChatHistory(history model.ChatHistory) chatHistoryResponse {
	answer := service.SanitizePublicAIText(history.Answer)
	if answer == "" {
		answer = "这条历史回复无法安全显示，请重新提问。"
	}
	response := chatHistoryResponse{
		ID: strconv.FormatInt(history.ID, 10), UserID: strconv.FormatInt(history.UserID, 10),
		SessionID: strconv.FormatInt(history.SessionID, 10), Question: history.Question,
		Answer: answer, CreatedAt: history.CreatedAt,
	}
	if history.TargetUserID != nil {
		value := strconv.FormatInt(*history.TargetUserID, 10)
		response.TargetUserID = &value
	}
	return response
}

// Page renders chat UI.
func (h *ChatHandler) Page(c *gin.Context) {
	userID, _ := c.Get("user_id")
	roleVal, _ := c.Get("role")
	role, _ := roleVal.(string)
	roles := middleware.GetCurrentRoles(c)
	rolesStr := strings.Join(roles, ",")

	var user model.User
	model.DB.Preload("Department").First(&user, userID)

	isAdmin := false
	for _, r := range roles {
		if r == model.RoleAdmin {
			isAdmin = true
			break
		}
	}

	c.HTML(200, "chat.html", gin.H{
		"title":      util.TitleWithSystemName("智能问答"),
		"page_title": "智能问答",
		"user":       user,
		"role":       role,
		"roles":      roles,
		"roles_str":  rolesStr,
		"is_admin":   isAdmin,
		"roles_csv":  rolesStr,
	})
}

func (h *ChatHandler) Ask(c *gin.Context) {
	actor, question, _, ok := h.resolveOrchestratorRequest(c)
	if !ok {
		return
	}
	response, err := h.dependencies.orchestrator.Ask(c.Request.Context(), actor, question)
	if err != nil {
		writeChatOrchestratorError(c, response, err)
		return
	}
	c.JSON(http.StatusOK, response)
}

// Stream streams chat responses via SSE.
func (h *ChatHandler) Stream(c *gin.Context) {
	c.Set(chatStreamResponseContextKey, true)
	actor, question, _, ok := h.resolveOrchestratorRequest(c)
	if !ok {
		return
	}
	ctx := c.Request.Context()
	callback := func(token string) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("Connection", "keep-alive")
		payload, marshalErr := json.Marshal(gin.H{"delta": token})
		if marshalErr != nil {
			return marshalErr
		}
		_, writeErr := fmt.Fprintf(c.Writer, "event: delta\ndata: %s\n\n", payload)
		c.Writer.Flush()
		return writeErr
	}
	response, err := h.dependencies.orchestrator.Stream(ctx, actor, question, callback)
	if err != nil {
		if !c.Writer.Written() {
			writeChatOrchestratorError(c, response, err)
			return
		}
	}
	_ = writeChatSSEFinal(c, http.StatusOK, response)
}

func (h *ChatHandler) resolveOrchestratorRequest(c *gin.Context) (service.ActorContext, string, int64, bool) {
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		writeChatOrchestratorError(c, service.ChatResponse{}, service.NewUnauthenticatedAIError(errors.New("authenticated user is required")))
		return service.ActorContext{}, "", 0, false
	}
	var req AskChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		writeChatOrchestratorError(c, service.ChatResponse{}, service.NewInvalidArgumentAIError(err))
		return service.ActorContext{}, "", 0, false
	}
	if strings.TrimSpace(req.Question) == "" {
		writeChatOrchestratorError(c, service.ChatResponse{}, service.NewInvalidArgumentAIError(errors.New("question is required")))
		return service.ActorContext{}, "", 0, false
	}
	if req.TargetUserID != nil && req.TargetUserID.Int64() != 0 && req.TargetUserID.Int64() != userID {
		writeChatOrchestratorError(c, service.ChatResponse{}, service.NewForbiddenAIError(errors.New("chat identity cannot be overridden")))
		return service.ActorContext{}, "", 0, false
	}
	if h == nil || h.dependencies.orchestrator == nil || h.dependencies.actors == nil || h.dependencies.ensureSession == nil {
		writeChatOrchestratorError(c, service.ChatResponse{}, service.NewDependencyBadGatewayAIError(errors.New("chat dependencies are unavailable")))
		return service.ActorContext{}, "", 0, false
	}
	sessionID, err := h.dependencies.ensureSession(c.Request.Context(), userID, req.SessionID, req.Question)
	if err != nil {
		writeChatOrchestratorError(c, service.ChatResponse{SessionID: strconv.FormatInt(sessionID, 10)}, err)
		return service.ActorContext{}, "", 0, false
	}
	requestID := strings.TrimSpace(c.GetHeader(middleware.RequestIDHeader))
	if requestID == "" {
		requestID = fmt.Sprintf("chat-%d", time.Now().UnixNano())
		c.Header(middleware.RequestIDHeader, requestID)
	}
	actor, err := h.dependencies.actors.Resolve(c.Request.Context(), userID, sessionID, requestID, c.ClientIP(), c.Request.UserAgent())
	if err != nil {
		writeChatOrchestratorError(c, service.ChatResponse{SessionID: strconv.FormatInt(sessionID, 10)}, err)
		return service.ActorContext{}, "", 0, false
	}
	return actor, req.Question, sessionID, true
}

func writeChatOrchestratorError(c *gin.Context, response service.ChatResponse, err error) {
	var aiErr *service.AIError
	if !errors.As(err, &aiErr) {
		aiErr = service.NewDependencyBadGatewayAIError(errors.New("AI chat request failed"))
	}
	response = service.ChatResponse{
		Type:      service.ChatResponseTypeError,
		Error:     &service.PublicAIError{Code: aiErr.Code, Message: aiErr.PublicMessage},
		SessionID: response.SessionID,
	}
	status := aiErr.HTTPStatus
	if status < http.StatusBadRequest || status > 599 {
		status = http.StatusBadGateway
	}
	if stream, _ := c.Get(chatStreamResponseContextKey); stream == true {
		_ = writeChatSSEFinal(c, status, response)
		return
	}
	c.JSON(status, response)
}

func writeChatSSEFinal(c *gin.Context, status int, response service.ChatResponse) error {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("Connection", "keep-alive")
	c.Status(status)
	payload, err := json.Marshal(response)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(c.Writer, "event: final\ndata: %s\n\n", payload); err != nil {
		return err
	}
	c.Writer.Flush()
	return nil
}

// Suggestions returns dynamic suggestion questions for chat popup.
func (h *ChatHandler) Suggestions(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	data := service.BuildChatSuggestionConfig(c.Request.Context(), userID)
	util.Success(c, data)
}

// History returns paged chat histories for current user (admin can query others).
func (h *ChatHandler) History(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}

	var targetUserID int64
	var sessionID int64
	if val := strings.TrimSpace(c.Query("target_user_id")); val != "" {
		if parsed, err := strconv.ParseInt(val, 10, 64); err == nil {
			targetUserID = parsed
		}
	}
	if val := strings.TrimSpace(c.Query("session_id")); val != "" {
		if parsed, err := strconv.ParseInt(val, 10, 64); err == nil {
			sessionID = parsed
		}
	}
	keyword := strings.TrimSpace(c.Query("keyword"))
	queryUserID := userID
	if targetUserID != 0 && targetUserID != userID {
		if !middleware.HasRole(c, model.RoleAdmin) {
			util.Forbidden(c, "无权限查看他人记录")
			return
		}
		queryUserID = targetUserID
	}

	query := model.DB.Model(&model.ChatHistory{}).Where("user_id = ?", queryUserID)
	if sessionID > 0 {
		query = query.Where("session_id = ?", sessionID)
	}
	if keyword != "" {
		like := "%" + keyword + "%"
		query = query.Where("question LIKE ? OR answer LIKE ?", like, like)
	}
	var total int64
	query.Count(&total)

	var records []model.ChatHistory
	if err := query.Order("id DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&records).Error; err != nil {
		util.InternalError(c, "加载历史失败: "+err.Error())
		return
	}

	responses := make([]chatHistoryResponse, 0, len(records))
	for _, record := range records {
		responses = append(responses, presentChatHistory(record))
	}
	util.SuccessPage(c, responses, total, page, pageSize)
}

// Sessions lists sessions for current user (admin can query others).
func (h *ChatHandler) Sessions(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	pageSize, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}

	queryUserID := userID
	if val := strings.TrimSpace(c.Query("target_user_id")); val != "" {
		if parsed, err := strconv.ParseInt(val, 10, 64); err == nil && parsed != userID {
			if !middleware.HasRole(c, model.RoleAdmin) {
				util.Forbidden(c, "无权限查看他人会话")
				return
			}
			queryUserID = parsed
		}
	}

	query := model.DB.Model(&model.ChatSession{}).Where("user_id = ?", queryUserID)
	var total int64
	query.Count(&total)

	var records []model.ChatSession
	if err := query.Order("updated_at DESC").
		Offset((page - 1) * pageSize).Limit(pageSize).
		Find(&records).Error; err != nil {
		util.InternalError(c, "加载会话失败: "+err.Error())
		return
	}
	responses := make([]chatSessionResponse, 0, len(records))
	for _, record := range records {
		responses = append(responses, presentChatSession(record))
	}
	util.SuccessPage(c, responses, total, page, pageSize)
}

// CreateSession creates a new session for current user.
func (h *ChatHandler) CreateSession(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	body := struct {
		Title string `json:"title"`
	}{}
	_ = c.ShouldBindJSON(&body)

	sessionID, err := service.EnsureChatSession(c.Request.Context(), userID, nil, body.Title)
	if err != nil {
		util.InternalError(c, "创建会话失败: "+err.Error())
		return
	}
	var session model.ChatSession
	if err := model.DB.First(&session, sessionID).Error; err != nil {
		util.InternalError(c, "加载会话失败: "+err.Error())
		return
	}
	util.Success(c, presentChatSession(session))
}

// ClearHistory clears chat history for current user, optionally by session.
func (h *ChatHandler) ClearHistory(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}

	var req ClearChatRequest
	_ = c.ShouldBindJSON(&req)
	var sessionID int64
	if req.SessionID != nil {
		sessionID = req.SessionID.Int64()
	}

	ctx := c.Request.Context()
	if sessionID > 0 {
		var session model.ChatSession
		if err := model.DB.WithContext(ctx).
			First(&session, "id = ? AND user_id = ?", sessionID, userID).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				util.NotFound(c, "会话不存在")
				return
			}
			util.InternalError(c, "加载会话失败: "+err.Error())
			return
		}
	}

	query := model.DB.WithContext(ctx).Model(&model.ChatHistory{}).Where("user_id = ?", userID)
	if sessionID > 0 {
		query = query.Where("session_id = ?", sessionID)
	}
	var historyIDs []int64
	_ = query.Pluck("id", &historyIDs).Error
	result := query.Delete(&model.ChatHistory{})
	if result.Error != nil {
		util.InternalError(c, "清空记录失败: "+result.Error.Error())
		return
	}
	service.DeleteChatHistoryVectors(ctx, historyIDs)
	util.Success(c, gin.H{"deleted": result.RowsAffected})
}

// DeleteSession deletes a chat session and its histories for current user.
func (h *ChatHandler) DeleteSession(c *gin.Context) {
	userID := middleware.GetCurrentUserID(c)
	if userID == 0 {
		util.Unauthorized(c, "请先登录")
		return
	}
	sessionID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || sessionID <= 0 {
		util.BadRequest(c, "会话ID无效")
		return
	}

	ctx := c.Request.Context()
	var session model.ChatSession
	if err := model.DB.WithContext(ctx).
		First(&session, "id = ? AND user_id = ?", sessionID, userID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			util.NotFound(c, "会话不存在")
			return
		}
		util.InternalError(c, "加载会话失败: "+err.Error())
		return
	}

	var historyIDs []int64
	_ = model.DB.WithContext(ctx).
		Model(&model.ChatHistory{}).
		Where("user_id = ? AND session_id = ?", userID, sessionID).
		Pluck("id", &historyIDs).Error
	if err := model.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		memoryManager := service.NewAISessionMemoryManager(tx, nil, nil)
		if err := memoryManager.InvalidateSession(ctx, userID, sessionID); err != nil {
			return err
		}
		if err := tx.Where("user_id = ? AND session_id = ?", userID, sessionID).
			Delete(&model.ChatHistory{}).Error; err != nil {
			return err
		}
		if err := tx.Delete(&model.ChatSession{}, "id = ? AND user_id = ?", sessionID, userID).Error; err != nil {
			return err
		}
		return nil
	}); err != nil {
		util.InternalError(c, "删除会话失败: "+err.Error())
		return
	}
	service.DeleteChatHistoryVectors(ctx, historyIDs)
	util.SuccessWithMessage(c, "已删除会话", gin.H{"id": strconv.FormatInt(sessionID, 10)})
}
