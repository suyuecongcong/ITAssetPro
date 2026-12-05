package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/middleware"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"

	"github.com/gin-gonic/gin"
)

type chatOrchestratorStub struct {
	response    service.ChatResponse
	err         error
	askCalls    int
	streamCalls int
	actor       service.ActorContext
	question    string
	deltas      []string
}

func (s *chatOrchestratorStub) Ask(_ context.Context, actor service.ActorContext, question string) (service.ChatResponse, error) {
	s.askCalls++
	s.actor, s.question = actor, question
	return s.response, s.err
}

func (s *chatOrchestratorStub) Stream(_ context.Context, actor service.ActorContext, question string, onDelta service.ChatStreamCallback) (service.ChatResponse, error) {
	s.streamCalls++
	s.actor, s.question = actor, question
	for _, delta := range s.deltas {
		if err := onDelta(delta); err != nil {
			return service.ChatResponse{}, err
		}
	}
	return s.response, s.err
}

type chatActorResolverStub struct {
	actor     service.ActorContext
	err       error
	calls     int
	userID    int64
	sessionID int64
	requestID string
	clientIP  string
	userAgent string
}

func (s *chatActorResolverStub) Resolve(_ context.Context, userID, sessionID int64, requestID, clientIP, userAgent string) (service.ActorContext, error) {
	s.calls++
	s.userID, s.sessionID, s.requestID, s.clientIP, s.userAgent = userID, sessionID, requestID, clientIP, userAgent
	if s.err != nil {
		return service.ActorContext{}, s.err
	}
	actor := s.actor
	actor.UserID, actor.SessionID = userID, sessionID
	actor.RequestID, actor.ClientIP, actor.UserAgent = requestID, clientIP, userAgent
	if actor.AuthenticatedAt.IsZero() {
		actor.AuthenticatedAt = time.Now().UTC()
	}
	return actor, nil
}

type chatSessionEnsurerStub struct {
	sessionID int64
	err       error
	calls     int
	userID    int64
	requested *util.FlexInt64
	question  string
}

func (s *chatSessionEnsurerStub) ensure(_ context.Context, userID int64, requested *util.FlexInt64, question string) (int64, error) {
	s.calls++
	s.userID, s.requested, s.question = userID, requested, question
	return s.sessionID, s.err
}

func newChatOrchestratorHandlerForTest(orchestrator chatOrchestrator, actorResolver service.ActorResolver, ensurer *chatSessionEnsurerStub) *ChatHandler {
	return &ChatHandler{dependencies: chatDependencies{orchestrator: orchestrator, actors: actorResolver, ensureSession: ensurer.ensure}}
}

func performChatOrchestratorRequest(t *testing.T, handler gin.HandlerFunc, body string, userID int64) *httptest.ResponseRecorder {
	t.Helper()
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/chat/test", bytes.NewBufferString(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Request.Header.Set(middleware.RequestIDHeader, "request-chat-real")
	c.Request.Header.Set("User-Agent", "chat-orchestrator-agent")
	c.Request.RemoteAddr = "192.0.2.88:3456"
	if userID > 0 {
		c.Set("user_id", userID)
	}
	handler(c)
	return recorder
}

func decodeChatResponse(t *testing.T, recorder *httptest.ResponseRecorder) service.ChatResponse {
	t.Helper()
	var response service.ChatResponse
	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode chat response: %v body=%s", err, recorder.Body.String())
	}
	return response
}

func TestChatHandlerOrchestratorProtocol(t *testing.T) {
	t.Run("normal/Ask resolves real request metadata and returns structured response", func(t *testing.T) {
		orchestrator := &chatOrchestratorStub{response: service.ChatResponse{Type: service.ChatResponseTypeAnswer, Answer: "safe answer", SessionID: "9223372036854775000"}}
		resolver := &chatActorResolverStub{}
		ensurer := &chatSessionEnsurerStub{sessionID: 9223372036854775000}
		h := newChatOrchestratorHandlerForTest(orchestrator, resolver, ensurer)
		requested := "9223372036854775000"

		recorder := performChatOrchestratorRequest(t, h.Ask, fmt.Sprintf(`{"question":"我的设备配置","session_id":"%s"}`, requested), 7001)
		response := decodeChatResponse(t, recorder)
		if recorder.Code != http.StatusOK || response.Type != service.ChatResponseTypeAnswer || orchestrator.askCalls != 1 {
			t.Fatalf("status=%d response=%#v calls=%d", recorder.Code, response, orchestrator.askCalls)
		}
		if resolver.userID != 7001 || resolver.sessionID != ensurer.sessionID || resolver.requestID != "request-chat-real" || resolver.clientIP != "192.0.2.88" || resolver.userAgent != "chat-orchestrator-agent" {
			t.Fatalf("resolver metadata = %#v", resolver)
		}
		if orchestrator.actor.RequestID != "request-chat-real" || orchestrator.actor.SessionID != ensurer.sessionID {
			t.Fatalf("orchestrator actor = %#v", orchestrator.actor)
		}
	})

	t.Run("normal/Stream emits only answer deltas and one schema-identical final event", func(t *testing.T) {
		final := service.ChatResponse{Type: service.ChatResponseTypeAnswer, Answer: "safe stream", SessionID: "8102"}
		orchestrator := &chatOrchestratorStub{response: final, deltas: []string{"safe ", "stream"}}
		h := newChatOrchestratorHandlerForTest(orchestrator, &chatActorResolverStub{}, &chatSessionEnsurerStub{sessionID: 8102})

		recorder := performChatOrchestratorRequest(t, h.Stream, `{"question":"stream it","session_id":"8102"}`, 7102)
		body := recorder.Body.String()
		if recorder.Code != http.StatusOK || orchestrator.streamCalls != 1 || strings.Count(body, "event: final") != 1 || strings.Count(body, "event: delta") != 2 {
			t.Fatalf("status=%d calls=%d body=%s", recorder.Code, orchestrator.streamCalls, body)
		}
		encodedFinal, _ := json.Marshal(final)
		if !strings.Contains(body, "data: "+string(encodedFinal)) {
			t.Fatalf("SSE final is not the ChatResponse schema: %s", body)
		}
		for _, forbidden := range []string{"prompt_system", "prompt_user", "rag_result", "tool_result", "tool_params"} {
			if strings.Contains(body, forbidden) {
				t.Fatalf("SSE leaked %q: %s", forbidden, body)
			}
		}
	})

	t.Run("boundary/question is preserved verbatim through session and orchestrator", func(t *testing.T) {
		orchestrator := &chatOrchestratorStub{response: service.ChatResponse{Type: service.ChatResponseTypeAnswer, Answer: "ok", SessionID: "8103"}}
		ensurer := &chatSessionEnsurerStub{sessionID: 8103}
		h := newChatOrchestratorHandlerForTest(orchestrator, &chatActorResolverStub{}, ensurer)
		question := "  leading space\nand trailing space  "
		body, _ := json.Marshal(AskChatRequest{Question: question})

		recorder := performChatOrchestratorRequest(t, h.Ask, string(body), 7103)
		if recorder.Code != http.StatusOK || ensurer.question != question || orchestrator.question != question {
			t.Fatalf("status=%d ensure=%q orchestrator=%q", recorder.Code, ensurer.question, orchestrator.question)
		}
	})

	t.Run("boundary/action confirmation stream emits no model delta", func(t *testing.T) {
		confirmation := service.ActionConfirmation{Type: "action_confirmation", ProposalID: "proposal-8104", Action: "asset.return.request", Title: "确认归还", Summary: map[string]any{"asset_no": "IT-8104"}}
		orchestrator := &chatOrchestratorStub{response: service.ChatResponse{Type: service.ChatResponseTypeActionConfirmation, Confirmation: &confirmation, SessionID: "8104"}}
		h := newChatOrchestratorHandlerForTest(orchestrator, &chatActorResolverStub{}, &chatSessionEnsurerStub{sessionID: 8104})

		recorder := performChatOrchestratorRequest(t, h.Stream, `{"question":"归还设备"}`, 7104)
		if strings.Contains(recorder.Body.String(), "event: delta") || strings.Count(recorder.Body.String(), "event: final") != 1 {
			t.Fatalf("confirmation SSE contained answer deltas or wrong final count: %s", recorder.Body.String())
		}
	})

	t.Run("boundary/blank question is rejected before session or model", func(t *testing.T) {
		orchestrator := &chatOrchestratorStub{}
		ensurer := &chatSessionEnsurerStub{sessionID: 8105}
		h := newChatOrchestratorHandlerForTest(orchestrator, &chatActorResolverStub{}, ensurer)

		recorder := performChatOrchestratorRequest(t, h.Ask, `{"question":"   "}`, 7105)
		response := decodeChatResponse(t, recorder)
		if recorder.Code != http.StatusUnprocessableEntity || response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != service.AIErrorCodeInvalidArgument || ensurer.calls != 0 || orchestrator.askCalls != 0 {
			t.Fatalf("status=%d response=%#v ensure=%d ask=%d body=%s", recorder.Code, response, ensurer.calls, orchestrator.askCalls, recorder.Body.String())
		}
	})

	t.Run("error/malformed JSON uses the structured 422 response", func(t *testing.T) {
		orchestrator := &chatOrchestratorStub{}
		ensurer := &chatSessionEnsurerStub{sessionID: 8105}
		h := newChatOrchestratorHandlerForTest(orchestrator, &chatActorResolverStub{}, ensurer)

		recorder := performChatOrchestratorRequest(t, h.Ask, `{"question":`, 7105)
		response := decodeChatResponse(t, recorder)
		if recorder.Code != http.StatusUnprocessableEntity || response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != service.AIErrorCodeInvalidArgument || ensurer.calls != 0 || orchestrator.askCalls != 0 {
			t.Fatalf("status=%d response=%#v ensure=%d ask=%d body=%s", recorder.Code, response, ensurer.calls, orchestrator.askCalls, recorder.Body.String())
		}
	})

	t.Run("error/actor resolution maps 401 without invoking orchestrator", func(t *testing.T) {
		orchestrator := &chatOrchestratorStub{}
		resolver := &chatActorResolverStub{err: service.NewUnauthenticatedAIError(errors.New("private user lookup"))}
		h := newChatOrchestratorHandlerForTest(orchestrator, resolver, &chatSessionEnsurerStub{sessionID: 8106})

		recorder := performChatOrchestratorRequest(t, h.Ask, `{"question":"hello"}`, 7106)
		response := decodeChatResponse(t, recorder)
		if recorder.Code != http.StatusUnauthorized || response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != service.AIErrorCodeUnauthenticated || orchestrator.askCalls != 0 || strings.Contains(recorder.Body.String(), "private user lookup") {
			t.Fatalf("status=%d response=%#v body=%s", recorder.Code, response, recorder.Body.String())
		}
	})

	t.Run("error/orchestrator dependency timeout maps 504 without cause leakage", func(t *testing.T) {
		public := service.PublicAIError{Code: service.AIErrorCodeDependencyTimeout, Message: "A required service timed out."}
		orchestrator := &chatOrchestratorStub{response: service.ChatResponse{Type: service.ChatResponseTypeError, Error: &public, SessionID: "8107"}, err: service.NewDependencyTimeoutAIError(errors.New("dial tcp secret.internal:443"))}
		h := newChatOrchestratorHandlerForTest(orchestrator, &chatActorResolverStub{}, &chatSessionEnsurerStub{sessionID: 8107})

		recorder := performChatOrchestratorRequest(t, h.Ask, `{"question":"hello"}`, 7107)
		response := decodeChatResponse(t, recorder)
		if recorder.Code != http.StatusGatewayTimeout || response.Error == nil || response.Error.Code != service.AIErrorCodeDependencyTimeout || strings.Contains(recorder.Body.String(), "secret.internal") {
			t.Fatalf("status=%d response=%#v body=%s", recorder.Code, response, recorder.Body.String())
		}
	})

	t.Run("error/rate limit maps stable 429 in Ask and SSE", func(t *testing.T) {
		for _, stream := range []bool{false, true} {
			t.Run(fmt.Sprintf("stream=%t", stream), func(t *testing.T) {
				public := service.PublicAIError{Code: service.AIErrorCodeRateLimited, Message: "Too many requests. Try again later."}
				orchestrator := &chatOrchestratorStub{response: service.ChatResponse{Type: service.ChatResponseTypeError, Error: &public, SessionID: "8108"}, err: service.NewRateLimitedAIError(errors.New("private bucket key"))}
				h := newChatOrchestratorHandlerForTest(orchestrator, &chatActorResolverStub{}, &chatSessionEnsurerStub{sessionID: 8108})
				handle := h.Ask
				if stream {
					handle = h.Stream
				}

				recorder := performChatOrchestratorRequest(t, handle, `{"question":"hello"}`, 7108)
				var response service.ChatResponse
				if stream {
					response = decodeSingleChatSSEFinal(t, recorder.Body.String())
				} else {
					response = decodeChatResponse(t, recorder)
				}
				if recorder.Code != http.StatusTooManyRequests || response.Error == nil || response.Error.Code != service.AIErrorCodeRateLimited || strings.Contains(recorder.Body.String(), "private bucket key") {
					t.Fatalf("status=%d response=%#v body=%s", recorder.Code, response, recorder.Body.String())
				}
			})
		}
	})
}
