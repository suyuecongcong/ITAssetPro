package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

type chatActionServiceStub struct {
	confirmResult service.ActionResult
	confirmErr    error
	cancelErr     error
	confirmCalls  int
	cancelCalls   int
	actor         service.ActorContext
	proposalID    string
}

func (s *chatActionServiceStub) Confirm(_ context.Context, actor service.ActorContext, proposalID string) (service.ActionResult, error) {
	s.confirmCalls++
	s.actor = actor
	s.proposalID = proposalID
	return s.confirmResult, s.confirmErr
}

func (s *chatActionServiceStub) Cancel(_ context.Context, actor service.ActorContext, proposalID string) error {
	s.cancelCalls++
	s.actor = actor
	s.proposalID = proposalID
	return s.cancelErr
}

type chatActionActorResolverStub struct {
	actor service.ActorContext
	err   error
	calls int
	user  int64
	sess  int64
	req   string
	ip    string
	ua    string
}

func (r *chatActionActorResolverStub) Resolve(_ context.Context, userID, sessionID int64, requestID, clientIP, userAgent string) (service.ActorContext, error) {
	r.calls++
	r.user, r.sess, r.req, r.ip, r.ua = userID, sessionID, requestID, clientIP, userAgent
	if r.err != nil {
		return service.ActorContext{}, r.err
	}
	actor := r.actor
	actor.UserID, actor.SessionID = userID, sessionID
	actor.RequestID, actor.ClientIP, actor.UserAgent = requestID, clientIP, userAgent
	if actor.AuthenticatedAt.IsZero() {
		actor.AuthenticatedAt = time.Now().UTC()
	}
	return actor, nil
}

func performChatActionRequest(t *testing.T, method, target, session, body string, userID int64, handle gin.HandlerFunc) (*httptest.ResponseRecorder, util.Response) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(method, target, bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set("User-Agent", "chat-action-test")
	c.Request.Header.Set(middleware.RequestIDHeader, "chat-action-request")
	if session != "" {
		c.Request.Header.Set("X-Chat-Session-ID", session)
	}
	if userID > 0 {
		c.Set("user_id", userID)
	}
	parts := strings.Split(strings.Trim(target, "/"), "/")
	if len(parts) >= 2 {
		c.Params = gin.Params{{Key: "proposal_id", Value: parts[len(parts)-2]}}
	}
	handle(c)
	var response util.Response
	if recorder.Body.Len() > 0 {
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode chat action response: %v body=%s", err, recorder.Body.String())
		}
	}
	return recorder, response
}

func newChatActionHandlerForTest(t *testing.T, actionService chatActionProposalService, resolver service.ActorResolver) *ChatActionHandler {
	t.Helper()
	return &ChatActionHandler{dependencies: chatActionDependencies{proposals: actionService, actors: resolver}}
}

func TestChatActionConfirmAndCancelUseOnlyProposalAndSessionContext(t *testing.T) {
	t.Run("normal/confirm passes path proposal and authenticated session context", func(t *testing.T) {
		stub := &chatActionServiceStub{confirmResult: service.ActionResult{
			Type: "action_result", ProposalID: "proposal-ok", Action: "workflow.approve",
			ResourceType: "workflow", ResourceID: "TASK12-WF-REJECT", Status: model.AIActionProposalSucceeded,
			Result: map[string]any{"workflow_id": "TASK12-WF-REJECT", "display_no": "TASK12-WF-REJECT", "step_id": "internal-step", "operation_log_id": "internal-log"},
		}}
		resolver := &chatActionActorResolverStub{actor: service.ActorContext{EffectiveRoles: []string{model.RoleEmployee}}}
		h := newChatActionHandlerForTest(t, stub, resolver)
		recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-ok/confirm", "9101", "", 9001, h.ConfirmAction)
		var response service.ChatResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode action result response: %v body=%s", err, recorder.Body.String())
		}
		if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeActionResult || response.SessionID != "9101" || response.ActionResult == nil || stub.confirmCalls != 1 || stub.cancelCalls != 0 || stub.proposalID != "proposal-ok" {
			t.Fatalf("confirm status=%d response=%#v stub=%#v", recorder.Code, response, stub)
		}
		requirePublicActionResultWireContract(t, recorder.Body.Bytes())
		if resolver.user != 9001 || resolver.sess != 9101 || resolver.req != "chat-action-request" || resolver.ua != "chat-action-test" || stub.actor.UserID != 9001 || stub.actor.SessionID != 9101 {
			t.Fatalf("resolved/forwarded actor resolver=%#v actor=%#v", resolver, stub.actor)
		}
	})

	t.Run("normal/cancel passes only path proposal and session context", func(t *testing.T) {
		stub := &chatActionServiceStub{}
		resolver := &chatActionActorResolverStub{}
		h := newChatActionHandlerForTest(t, stub, resolver)
		recorder, response := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-cancel/cancel", "9102", " \n\t ", 9002, h.CancelAction)
		if recorder.Code != http.StatusOK || response.Code != 0 || stub.cancelCalls != 1 || stub.confirmCalls != 0 || stub.proposalID != "proposal-cancel" || stub.actor.SessionID != 9102 {
			t.Fatalf("cancel status=%d response=%#v stub=%#v", recorder.Code, response, stub)
		}
	})
}

func openChatActionMemoryLifecycleDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open(filepath.Join(t.TempDir(), "chat-action-memory.db")), &gorm.Config{DisableForeignKeyConstraintWhenMigrating: true})
	if err != nil {
		t.Fatalf("open chat action memory database: %v", err)
	}
	if err := db.AutoMigrate(
		&model.ToolDefinition{}, &model.AIToolVersion{}, &model.AIToolAuditLog{},
		&model.AIActionProposal{}, &model.ChatSessionMemory{},
	); err != nil {
		t.Fatalf("migrate chat action memory database: %v", err)
	}
	if sqlDB, err := db.DB(); err == nil {
		t.Cleanup(func() { _ = sqlDB.Close() })
	}
	return db
}

func seedChatActionLifecycleProposal(t *testing.T, db *gorm.DB, proposalID string, userID, sessionID int64, succeeded bool) {
	t.Helper()
	logical := model.ToolDefinition{Name: "asset.return.request." + proposalID, Title: "Return", Enabled: true, AIEnabled: true}
	if err := db.Create(&logical).Error; err != nil {
		t.Fatalf("create lifecycle logical tool: %v", err)
	}
	version := model.AIToolVersion{
		ToolDefinitionID: logical.ID, Version: 1, ImplementationKey: "asset.return.request",
		OperationType: model.AIToolOperationWrite, RiskLevel: model.AIToolRiskHigh,
		RequiredPermissions: `["asset.return.self"]`, InputSchema: `{"type":"object"}`,
		ParameterPolicy: `{"allowed":["asset_id"],"required":["asset_id"]}`, OutputPolicy: `{}`,
		ConfirmationRequired: true, ReviewStatus: model.AIToolReviewApproved, CreatedBy: userID,
	}
	if err := db.Create(&version).Error; err != nil {
		t.Fatalf("create lifecycle tool version: %v", err)
	}
	created, err := model.CreateAIActionProposal(db, model.AIActionProposal{
		ID: proposalID, SessionID: strconv.FormatInt(sessionID, 10), UserID: userID,
		ToolVersionID: version.ID, Action: "asset.return.request", ResourceType: "it_asset", ResourceID: "7001",
		NormalizedParams: `{"asset_id":"7001"}`, Summary: `{"asset_no":"IT-7001"}`, ParamsHash: "fixture-hash", ResourceVersion: "v1",
	})
	if err != nil {
		t.Fatalf("create lifecycle proposal: %v", err)
	}
	if !succeeded {
		return
	}
	if _, err := model.TransitionAIActionProposal(db, created.ID, model.AIActionProposalExecuting); err != nil {
		t.Fatalf("transition lifecycle proposal to executing: %v", err)
	}
	result, _ := json.Marshal(service.ActionResult{
		Type: "action_result", ProposalID: proposalID, Action: "asset.return.request",
		ResourceType: "it_asset", ResourceID: "7001", Status: model.AIActionProposalSucceeded,
		ResultReference: "IT-7001", Result: map[string]any{"workflow_id": "WF-7001"},
	})
	if _, err := model.FinalizeAIActionProposal(db, created.ID, model.AIActionProposalSucceeded, string(result), "IT-7001", ""); err != nil {
		t.Fatalf("finalize lifecycle proposal: %v", err)
	}
}

func newRealChatActionHandler(t *testing.T, db *gorm.DB, userID, sessionID int64) *ChatActionHandler {
	t.Helper()
	actor := &chatActionActorResolverStub{actor: service.ActorContext{
		UserID: userID, SessionID: sessionID, EffectiveRoles: []string{model.RoleEmployee}, AuthenticatedAt: time.Now().UTC(),
	}}
	return newChatActionHandlerForTest(t, service.NewAIActionProposalService(db, nil, nil, nil), actor)
}

func TestChatActionFixRound1ResponseAndPendingMemoryLifecycle(t *testing.T) {
	const userID, sessionID = int64(9701), int64(9801)

	t.Run("normal/real confirm returns top-level action_result and clears matching marker", func(t *testing.T) {
		db := openChatActionMemoryLifecycleDB(t)
		seedChatActionLifecycleProposal(t, db, "proposal-confirm", userID, sessionID, true)
		if err := db.Create(&model.ChatSessionMemory{SessionID: "9801", UserID: userID, PendingProposalID: "proposal-confirm", MemoryVersion: 4}).Error; err != nil {
			t.Fatal(err)
		}
		handler := newRealChatActionHandler(t, db, userID, sessionID)
		recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-confirm/confirm", "9801", "", userID, handler.ConfirmAction)

		var response service.ChatResponse
		if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode confirm response: %v body=%s", err, recorder.Body.String())
		}
		if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeActionResult || response.SessionID != "9801" || response.ActionResult == nil || response.ActionResult.ResultReference != "IT-7001" {
			t.Fatalf("confirm response=%#v status=%d", response, recorder.Code)
		}
		requirePublicActionResultWireContract(t, recorder.Body.Bytes())
		var stored model.AIActionProposal
		if err := db.First(&stored, "id = ?", "proposal-confirm").Error; err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stored.ResultSnapshot, `"workflow_id":"WF-7001"`) {
			t.Fatalf("internal result snapshot lost audit detail: %s", stored.ResultSnapshot)
		}
		var memory model.ChatSessionMemory
		if err := db.Where("session_id = ?", "9801").First(&memory).Error; err != nil {
			t.Fatal(err)
		}
		if memory.PendingProposalID != "" || memory.MemoryVersion != 5 {
			t.Fatalf("confirmed memory marker=%q version=%d", memory.PendingProposalID, memory.MemoryVersion)
		}
	})

	t.Run("boundary/real cancel clears only its matching pending marker", func(t *testing.T) {
		db := openChatActionMemoryLifecycleDB(t)
		seedChatActionLifecycleProposal(t, db, "proposal-cancel", userID, sessionID, false)
		if err := db.Create(&model.ChatSessionMemory{SessionID: "9801", UserID: userID, PendingProposalID: "proposal-cancel", MemoryVersion: 7}).Error; err != nil {
			t.Fatal(err)
		}
		handler := newRealChatActionHandler(t, db, userID, sessionID)
		recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-cancel/cancel", "9801", "", userID, handler.CancelAction)
		if recorder.Code != http.StatusOK {
			t.Fatalf("cancel status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		var memory model.ChatSessionMemory
		if err := db.Where("session_id = ?", "9801").First(&memory).Error; err != nil {
			t.Fatal(err)
		}
		if memory.PendingProposalID != "" || memory.MemoryVersion != 8 {
			t.Fatalf("canceled memory marker=%q version=%d", memory.PendingProposalID, memory.MemoryVersion)
		}
	})

	t.Run("boundary/confirm preserves a newer nonmatching pending marker", func(t *testing.T) {
		db := openChatActionMemoryLifecycleDB(t)
		seedChatActionLifecycleProposal(t, db, "proposal-old", userID, sessionID, true)
		if err := db.Create(&model.ChatSessionMemory{SessionID: "9801", UserID: userID, PendingProposalID: "proposal-newer", MemoryVersion: 9}).Error; err != nil {
			t.Fatal(err)
		}
		handler := newRealChatActionHandler(t, db, userID, sessionID)
		recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-old/confirm", "9801", "", userID, handler.ConfirmAction)
		if recorder.Code != http.StatusOK {
			t.Fatalf("confirm status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		var memory model.ChatSessionMemory
		if err := db.Where("session_id = ?", "9801").First(&memory).Error; err != nil {
			t.Fatal(err)
		}
		if memory.PendingProposalID != "proposal-newer" || memory.MemoryVersion != 9 {
			t.Fatalf("newer marker changed to %q version=%d", memory.PendingProposalID, memory.MemoryVersion)
		}
	})

	t.Run("error/failed cancel preserves pending marker", func(t *testing.T) {
		db := openChatActionMemoryLifecycleDB(t)
		seedChatActionLifecycleProposal(t, db, "proposal-owned", userID, sessionID, false)
		if err := db.Create(&model.ChatSessionMemory{SessionID: "9801", UserID: userID, PendingProposalID: "proposal-owned", MemoryVersion: 2}).Error; err != nil {
			t.Fatal(err)
		}
		handler := newRealChatActionHandler(t, db, userID+1, sessionID)
		recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-owned/cancel", "9801", "", userID+1, handler.CancelAction)
		if recorder.Code != http.StatusForbidden {
			t.Fatalf("cancel status=%d body=%s", recorder.Code, recorder.Body.String())
		}
		var memory model.ChatSessionMemory
		if err := db.Where("session_id = ?", "9801").First(&memory).Error; err != nil {
			t.Fatal(err)
		}
		if memory.PendingProposalID != "proposal-owned" || memory.MemoryVersion != 2 {
			t.Fatalf("failed cancel changed marker=%q version=%d", memory.PendingProposalID, memory.MemoryVersion)
		}
	})
}

func requirePublicActionResultWireContract(t *testing.T, body []byte) {
	t.Helper()
	var envelope map[string]any
	if err := json.Unmarshal(body, &envelope); err != nil {
		t.Fatalf("decode public action result: %v body=%s", err, body)
	}
	result, ok := envelope["action_result"].(map[string]any)
	if !ok {
		t.Fatalf("public action_result type=%T body=%s", envelope["action_result"], body)
	}
	allowed := map[string]bool{"type": true, "status": true, "result_reference": true}
	for key := range result {
		if !allowed[key] {
			t.Fatalf("public action_result exposed field %q: %s", key, body)
		}
	}
}

func TestChatActionRejectsMissingAuthenticationOrSession(t *testing.T) {
	tests := []struct {
		name    string
		userID  int64
		session string
		want    int
	}{
		{"error/missing authenticated user", 0, "9201", http.StatusUnauthorized},
		{"boundary/missing chat session header", 9003, "", http.StatusUnprocessableEntity},
		{"error/non-numeric chat session header", 9003, "not-a-session", http.StatusUnprocessableEntity},
		{"error/zero chat session header", 9003, "0", http.StatusUnprocessableEntity},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &chatActionServiceStub{}
			resolver := &chatActionActorResolverStub{}
			h := newChatActionHandlerForTest(t, stub, resolver)
			recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-auth/confirm", tc.session, "", tc.userID, h.ConfirmAction)
			if recorder.Code != tc.want || stub.confirmCalls != 0 || resolver.calls != 0 {
				t.Fatalf("status=%d want=%d service_calls=%d resolver_calls=%d", recorder.Code, tc.want, stub.confirmCalls, resolver.calls)
			}
		})
	}
}

func TestChatActionRejectsBusinessPayload(t *testing.T) {
	for _, operation := range []string{"confirm", "cancel"} {
		t.Run("error/"+operation+" rejects business JSON", func(t *testing.T) {
			stub := &chatActionServiceStub{}
			resolver := &chatActionActorResolverStub{}
			h := newChatActionHandlerForTest(t, stub, resolver)
			handle := h.ConfirmAction
			if operation == "cancel" {
				handle = h.CancelAction
			}
			target := "/api/chat/actions/proposal-payload/" + operation
			recorder, _ := performChatActionRequest(t, http.MethodPost, target, "9301", `{"asset_id":"forged","action":"approve"}`, 9004, handle)
			response := decodeChatActionErrorResponse(t, recorder.Body.Bytes())
			if recorder.Code != http.StatusUnprocessableEntity || response.Error == nil || response.Error.Code != service.AIErrorCodeInvalidArgument || stub.confirmCalls != 0 || stub.cancelCalls != 0 || resolver.calls != 0 {
				t.Fatalf("payload status=%d response=%#v service=%#v resolver=%#v", recorder.Code, response, stub, resolver)
			}
		})
	}
}

func TestChatActionBodySizeAndEOFContract(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantCalls  int
	}{
		{"boundary/exactly 4096 whitespace bytes is accepted", strings.Repeat(" ", 4096), http.StatusOK, 1},
		{"boundary/over 4096 whitespace bytes is rejected", strings.Repeat(" ", 4097), http.StatusUnprocessableEntity, 0},
		{"error/long whitespace prefix cannot hide trailing JSON", strings.Repeat(" ", 5000) + `{"asset_id":"forged"}`, http.StatusUnprocessableEntity, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &chatActionServiceStub{confirmResult: service.ActionResult{Type: "action_result", ProposalID: "proposal-body-limit", Status: model.AIActionProposalSucceeded}}
			resolver := &chatActionActorResolverStub{}
			h := newChatActionHandlerForTest(t, stub, resolver)
			recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-body-limit/confirm", "9351", tc.body, 9004, h.ConfirmAction)
			if recorder.Code != tc.wantStatus || stub.confirmCalls != tc.wantCalls {
				t.Fatalf("body length=%d status=%d want=%d service_calls=%d want=%d", len(tc.body), recorder.Code, tc.wantStatus, stub.confirmCalls, tc.wantCalls)
			}
		})
	}
}

func TestChatActionMapsTypedErrorsWithoutLeakingCause(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"unauthenticated", service.NewUnauthenticatedAIError(errors.New("private auth cause")), 401, service.AIErrorCodeUnauthenticated},
		{"forbidden", service.NewForbiddenAIError(errors.New("private permission cause")), 403, service.AIErrorCodeForbidden},
		{"not found", service.NewNotFoundAIError(errors.New("private lookup cause")), 404, service.AIErrorCodeNotFound},
		{"conflict", service.NewConflictAIError(errors.New("private conflict cause")), 409, service.AIErrorCodeConflict},
		{"gone", service.NewGoneAIError(errors.New("private gone cause")), 410, service.AIErrorCodeGone},
		{"invalid", service.NewInvalidArgumentAIError(errors.New("private validation cause")), 422, service.AIErrorCodeInvalidArgument},
		{"rate limited", service.NewRateLimitedAIError(errors.New("private limiter cause")), 429, service.AIErrorCodeRateLimited},
	}
	for index, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &chatActionServiceStub{confirmErr: tc.err}
			resolver := &chatActionActorResolverStub{}
			h := newChatActionHandlerForTest(t, stub, resolver)
			target := "/api/chat/actions/proposal-error-" + strconv.Itoa(index) + "/confirm"
			recorder, _ := performChatActionRequest(t, http.MethodPost, target, "9401", "", 9005, h.ConfirmAction)
			response := decodeChatActionErrorResponse(t, recorder.Body.Bytes())
			if recorder.Code != tc.status || response.Error == nil || response.Error.Code != tc.code || stub.confirmCalls != 1 {
				t.Fatalf("mapped status=%d response=%#v calls=%d", recorder.Code, response, stub.confirmCalls)
			}
			if strings.Contains(strings.ToLower(recorder.Body.String()), "private") {
				t.Fatalf("public response leaked internal cause: %s", recorder.Body.String())
			}
		})
	}
}

func TestChatActionActorResolutionFailureIsSanitized(t *testing.T) {
	stub := &chatActionServiceStub{}
	resolver := &chatActionActorResolverStub{err: service.NewForbiddenAIError(errors.New("private actor database detail"))}
	h := newChatActionHandlerForTest(t, stub, resolver)
	recorder, _ := performChatActionRequest(t, http.MethodPost, "/api/chat/actions/proposal-resolver/confirm", "9501", "", 9006, h.ConfirmAction)
	if recorder.Code != http.StatusForbidden || stub.confirmCalls != 0 || strings.Contains(strings.ToLower(recorder.Body.String()), "private") {
		t.Fatalf("resolver failure status=%d body=%s service_calls=%d", recorder.Code, recorder.Body.String(), stub.confirmCalls)
	}
}
