package handler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

const chatSessionIDHeader = "X-Chat-Session-ID"
const chatActionMaxBodyBytes int64 = 4096

type chatActionProposalService interface {
	Confirm(context.Context, service.ActorContext, string) (service.ActionResult, error)
	Cancel(context.Context, service.ActorContext, string) error
}

type chatActionDependencies struct {
	proposals chatActionProposalService
	actors    service.ActorResolver
}

type ChatActionHandler struct {
	dependencies chatActionDependencies
}

func NewChatActionHandler() *ChatActionHandler {
	assetActions := service.NewAssetActionService(model.DB)
	workflowActions := service.NewWorkflowActionService(model.DB)
	return &ChatActionHandler{
		dependencies: chatActionDependencies{
			proposals: service.NewAIActionProposalService(model.DB, assetActions, workflowActions, &service.AIPolicyEngine{}),
			actors:    service.NewDatabaseActorResolver(model.DB),
		},
	}
}

func (h *ChatActionHandler) ConfirmAction(c *gin.Context) {
	actor, proposalID, ok := h.resolveActionRequest(c)
	if !ok {
		return
	}
	result, err := h.dependencies.proposals.Confirm(c.Request.Context(), actor, proposalID)
	if err != nil {
		writeChatActionError(c, err)
		return
	}
	c.JSON(http.StatusOK, service.NewActionResultChatResponse(strconv.FormatInt(actor.SessionID, 10), result))
}

func (h *ChatActionHandler) CancelAction(c *gin.Context) {
	actor, proposalID, ok := h.resolveActionRequest(c)
	if !ok {
		return
	}
	if err := h.dependencies.proposals.Cancel(c.Request.Context(), actor, proposalID); err != nil {
		writeChatActionError(c, err)
		return
	}
	util.Success(c, gin.H{"proposal_id": proposalID, "status": model.AIActionProposalCancelled})
}

func (h *ChatActionHandler) resolveActionRequest(c *gin.Context) (service.ActorContext, string, bool) {
	userID := middleware.GetCurrentUserID(c)
	if userID <= 0 {
		writeChatActionError(c, service.NewUnauthenticatedAIError(errors.New("authenticated user is required")))
		return service.ActorContext{}, "", false
	}
	sessionID, err := strconv.ParseInt(strings.TrimSpace(c.GetHeader(chatSessionIDHeader)), 10, 64)
	if err != nil || sessionID <= 0 {
		writeChatActionError(c, service.NewInvalidArgumentAIError(errors.New("valid X-Chat-Session-ID header is required")))
		return service.ActorContext{}, "", false
	}
	if operationErr := rejectChatActionBody(c); operationErr != nil {
		writeChatActionError(c, operationErr)
		return service.ActorContext{}, "", false
	}
	proposalID := strings.TrimSpace(c.Param("proposal_id"))
	if proposalID == "" {
		writeChatActionError(c, service.NewInvalidArgumentAIError(errors.New("proposal ID is required")))
		return service.ActorContext{}, "", false
	}
	dependencies := h.dependencies
	if dependencies.proposals == nil || dependencies.actors == nil {
		writeChatActionError(c, service.NewDependencyBadGatewayAIError(errors.New("chat action dependencies are unavailable")))
		return service.ActorContext{}, "", false
	}
	actor, err := dependencies.actors.Resolve(
		c.Request.Context(), userID, sessionID,
		strings.TrimSpace(c.GetHeader(middleware.RequestIDHeader)), c.ClientIP(), c.Request.UserAgent(),
	)
	if err != nil {
		writeChatActionError(c, err)
		return service.ActorContext{}, "", false
	}
	return actor, proposalID, true
}

func rejectChatActionBody(c *gin.Context) error {
	if c == nil || c.Request == nil || c.Request.Body == nil {
		return nil
	}
	body, err := io.ReadAll(http.MaxBytesReader(c.Writer, c.Request.Body, chatActionMaxBodyBytes))
	if err != nil {
		return service.NewInvalidArgumentAIError(errors.New("confirmation request body cannot be read"))
	}
	if len(bytes.TrimSpace(body)) != 0 {
		return service.NewInvalidArgumentAIError(errors.New("confirmation accepts no business request body"))
	}
	return nil
}

func writeChatActionError(c *gin.Context, err error) {
	var aiErr *service.AIError
	if !errors.As(err, &aiErr) {
		aiErr = service.NewDependencyBadGatewayAIError(errors.New("chat action failed"))
	}
	status := aiErr.HTTPStatus
	if status < http.StatusBadRequest || status > 599 {
		status = http.StatusBadGateway
	}
	sessionID := ""
	if parsed, parseErr := strconv.ParseInt(strings.TrimSpace(c.GetHeader(chatSessionIDHeader)), 10, 64); parseErr == nil && parsed > 0 {
		sessionID = strconv.FormatInt(parsed, 10)
	}
	c.JSON(status, service.ChatResponse{
		Type:      service.ChatResponseTypeError,
		Error:     &service.PublicAIError{Code: aiErr.Code, Message: aiErr.PublicMessage},
		SessionID: sessionID,
	})
}
