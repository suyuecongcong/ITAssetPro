package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"ITAssetPro/internal/service"
)

func TestChatActionErrorsPreserveStableAIErrorCodes(t *testing.T) {
	tests := []struct {
		name        string
		operation   string
		err         *service.AIError
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{"normal/confirm invalid argument", "confirm", service.NewInvalidArgumentAIError(errors.New("private invalid cause")), 422, service.AIErrorCodeInvalidArgument, "请求参数不正确，请检查后重试。"},
		{"normal/cancel clarification", "cancel", service.NewClarificationAIError(errors.New("private clarification cause")), 422, service.AIErrorCodeClarification, "还需要补充信息才能继续。"},
		{"boundary/confirm unauthenticated", "confirm", service.NewUnauthenticatedAIError(errors.New("private auth cause")), 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"boundary/cancel forbidden", "cancel", service.NewForbiddenAIError(errors.New("private permission cause")), 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。"},
		{"boundary/confirm not found", "confirm", service.NewNotFoundAIError(errors.New("private lookup cause")), 404, service.AIErrorCodeNotFound, "未找到请求的资源。"},
		{"error/cancel conflict", "cancel", service.NewConflictAIError(errors.New("private conflict cause")), 409, service.AIErrorCodeConflict, "数据已发生变化，请刷新后重试。"},
		{"error/confirm gone", "confirm", service.NewGoneAIError(errors.New("private gone cause")), 410, service.AIErrorCodeGone, "请求的资源已失效，请重新发起操作。"},
		{"error/cancel rate limited", "cancel", service.NewRateLimitedAIError(errors.New("private rate cause")), 429, service.AIErrorCodeRateLimited, "操作过于频繁，请稍后再试。"},
		{"error/confirm dependency unavailable", "confirm", service.NewDependencyBadGatewayAIError(errors.New("private upstream cause")), 502, service.AIErrorCodeDependencyBadGateway, "所需服务暂时不可用，请稍后再试。"},
		{"error/cancel dependency timeout", "cancel", service.NewDependencyTimeoutAIError(errors.New("private timeout cause")), 504, service.AIErrorCodeDependencyTimeout, "所需服务响应超时，请稍后再试。"},
	}

	for index, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			stub := &chatActionServiceStub{}
			if tc.operation == "confirm" {
				stub.confirmErr = tc.err
			} else {
				stub.cancelErr = tc.err
			}
			h := newChatActionHandlerForTest(t, stub, &chatActionActorResolverStub{})
			target := "/api/chat/actions/proposal-stable-" + strconv.Itoa(index) + "/" + tc.operation
			handle := h.ConfirmAction
			if tc.operation == "cancel" {
				handle = h.CancelAction
			}

			recorder, _ := performChatActionRequest(t, http.MethodPost, target, "9601", "", 9061, handle)
			response := decodeChatActionErrorResponse(t, recorder.Body.Bytes())
			if recorder.Code != tc.wantStatus || response.Type != service.ChatResponseTypeError || response.Error == nil {
				t.Fatalf("status=%d response=%#v body=%s", recorder.Code, response, recorder.Body.String())
			}
			if response.Error.Code != tc.wantCode || response.Error.Message != tc.wantMessage || response.SessionID != "9601" {
				t.Fatalf("response=%#v, want code=%q message=%q session=9601", response, tc.wantCode, tc.wantMessage)
			}
			if strings.Contains(strings.ToLower(recorder.Body.String()), "private") {
				t.Fatalf("action error leaked its internal cause: %s", recorder.Body.String())
			}
		})
	}
}

func TestChatStreamPreDeltaFailuresUseOneStructuredFinalEvent(t *testing.T) {
	tests := []struct {
		name        string
		scenario    string
		body        string
		userID      int64
		wantStatus  int
		wantCode    string
		wantMessage string
		wantSession string
	}{
		{"normal/orchestrator not found", "orchestrator_not_found", `{"question":"查询已删除设备"}`, 7201, 404, service.AIErrorCodeNotFound, "未找到请求的资源。", "8201"},
		{"normal/orchestrator dependency timeout", "orchestrator_timeout", `{"question":"查询设备配置"}`, 7202, 504, service.AIErrorCodeDependencyTimeout, "所需服务响应超时，请稍后再试。", "8202"},
		{"boundary/missing authentication", "missing_auth", `{"question":"查询设备配置"}`, 0, 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。", ""},
		{"boundary/malformed JSON", "malformed_json", `{"question":`, 7204, 422, service.AIErrorCodeInvalidArgument, "请求参数不正确，请检查后重试。", ""},
		{"boundary/blank question", "blank_question", `{"question":"   "}`, 7205, 422, service.AIErrorCodeInvalidArgument, "请求参数不正确，请检查后重试。", ""},
		{"error/identity override", "identity_override", `{"question":"查询设备","target_user_id":"9999"}`, 7206, 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。", ""},
		{"error/session dependency failure", "session_failure", `{"question":"查询设备配置"}`, 7207, 502, service.AIErrorCodeDependencyBadGateway, "所需服务暂时不可用，请稍后再试。", "8207"},
		{"error/actor resolution failure", "actor_failure", `{"question":"查询设备配置"}`, 7208, 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。", "8208"},
		{"error/handler dependencies unavailable", "missing_dependencies", `{"question":"查询设备配置"}`, 7209, 502, service.AIErrorCodeDependencyBadGateway, "所需服务暂时不可用，请稍后再试。", ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			orchestrator := &chatOrchestratorStub{}
			resolver := &chatActorResolverStub{}
			ensurer := &chatSessionEnsurerStub{sessionID: sessionIDForStreamScenario(tc.scenario)}
			h := newChatOrchestratorHandlerForTest(orchestrator, resolver, ensurer)

			switch tc.scenario {
			case "orchestrator_not_found":
				orchestrator.response = service.ChatResponse{Type: service.ChatResponseTypeError, Error: &service.PublicAIError{Code: service.AIErrorCodeNotFound, Message: "legacy public message"}, SessionID: "8201"}
				orchestrator.err = service.NewNotFoundAIError(errors.New("private deleted row"))
			case "orchestrator_timeout":
				orchestrator.response = service.ChatResponse{Type: service.ChatResponseTypeError, Error: &service.PublicAIError{Code: service.AIErrorCodeDependencyTimeout, Message: "legacy public message"}, SessionID: "8202"}
				orchestrator.err = service.NewDependencyTimeoutAIError(errors.New("private upstream address"))
			case "session_failure":
				ensurer.err = service.NewDependencyBadGatewayAIError(errors.New("private session database"))
			case "actor_failure":
				resolver.err = service.NewForbiddenAIError(errors.New("private actor scope"))
			case "missing_dependencies":
				h = &ChatHandler{}
			}

			recorder := performChatOrchestratorRequest(t, h.Stream, tc.body, tc.userID)
			response := decodeSingleChatSSEFinal(t, recorder.Body.String())
			if recorder.Code != tc.wantStatus || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/event-stream") {
				t.Fatalf("status=%d content-type=%q body=%s", recorder.Code, recorder.Header().Get("Content-Type"), recorder.Body.String())
			}
			if response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != tc.wantCode || response.Error.Message != tc.wantMessage || response.SessionID != tc.wantSession {
				t.Fatalf("response=%#v, want code=%q message=%q session=%q", response, tc.wantCode, tc.wantMessage, tc.wantSession)
			}
			if strings.Contains(strings.ToLower(recorder.Body.String()), "private") {
				t.Fatalf("SSE error leaked its internal cause: %s", recorder.Body.String())
			}
		})
	}
}

func decodeChatActionErrorResponse(t *testing.T, body []byte) service.ChatResponse {
	t.Helper()
	var response service.ChatResponse
	if err := json.Unmarshal(body, &response); err != nil {
		t.Fatalf("decode chat action error: %v body=%s", err, body)
	}
	return response
}

func decodeSingleChatSSEFinal(t *testing.T, body string) service.ChatResponse {
	t.Helper()
	if strings.Count(body, "event: final\n") != 1 || strings.Contains(body, "event: delta\n") {
		t.Fatalf("want one final event and no delta events, body=%s", body)
	}
	var data string
	for _, line := range strings.Split(body, "\n") {
		if strings.HasPrefix(line, "data: ") {
			if data != "" {
				t.Fatalf("want one SSE data line, body=%s", body)
			}
			data = strings.TrimPrefix(line, "data: ")
		}
	}
	if data == "" {
		t.Fatalf("missing SSE final data, body=%s", body)
	}
	var response service.ChatResponse
	if err := json.Unmarshal([]byte(data), &response); err != nil {
		t.Fatalf("decode SSE final data: %v data=%s", err, data)
	}
	return response
}

func sessionIDForStreamScenario(scenario string) int64 {
	switch scenario {
	case "orchestrator_not_found":
		return 8201
	case "orchestrator_timeout":
		return 8202
	case "session_failure":
		return 8207
	case "actor_failure":
		return 8208
	default:
		return 8299
	}
}
