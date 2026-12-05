package router

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ITAssetPro/internal/model"
	"ITAssetPro/internal/service"
	"ITAssetPro/internal/util"
)

func TestChatStreamRealRouteWrapsPreHandlerFailuresAsSSEFinal(t *testing.T) {
	tests := []struct {
		name        string
		authMode    string
		csrfMode    string
		body        string
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{"normal/missing bearer token", "missing", "valid", `{"question":"查询我的设备"}`, 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"normal/invalid bearer token", "invalid", "valid", `{"question":"查询我的设备"}`, 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"boundary/missing csrf cookie", "valid", "missing_cookie", `{"question":"查询我的设备"}`, 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。"},
		{"boundary/missing csrf header", "valid", "missing_header", `{"question":"查询我的设备"}`, 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。"},
		{"boundary/mismatched csrf token", "valid", "mismatch", `{"question":"查询我的设备"}`, 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。"},
		{"error/unregistered signed token", "unregistered", "valid", `{"question":"查询我的设备"}`, 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"error/revoked session token", "revoked", "valid", `{"question":"查询我的设备"}`, 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"error/expired session token", "expired", "valid", `{"question":"查询我的设备"}`, 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"boundary/valid middleware reaches malformed JSON validation", "valid", "valid", `{"question":`, 422, service.AIErrorCodeInvalidArgument, "请求参数不正确，请检查后重试。"},
		{"boundary/valid middleware reaches blank question validation", "valid", "valid", `{"question":"   "}`, 422, service.AIErrorCodeInvalidArgument, "请求参数不正确，请检查后重试。"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			engine, token, csrfToken := newAIChatProtocolRouter(t)
			switch tc.authMode {
			case "invalid":
				token = "not-a-valid-jwt"
			case "unregistered":
				var err error
				token, err = util.GenerateToken(9701, "chat-action-rate-user", model.RoleEmployee, 1)
				if err != nil {
					t.Fatal(err)
				}
			case "revoked":
				if err := model.DB.Model(&model.SessionToken{}).Where("token = ?", token).Update("revoked", true).Error; err != nil {
					t.Fatal(err)
				}
			case "expired":
				if err := model.DB.Model(&model.SessionToken{}).Where("token = ?", token).Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
					t.Fatal(err)
				}
			}

			request := httptest.NewRequest(http.MethodPost, "/api/chat/stream", strings.NewReader(tc.body))
			request.Header.Set("Content-Type", "application/json")
			request.RemoteAddr = "198.51.100.120:41000"
			if tc.authMode != "missing" {
				request.Header.Set("Authorization", "Bearer "+token)
			}
			if tc.csrfMode != "missing_cookie" {
				request.AddCookie(&http.Cookie{Name: "csrf_token", Value: csrfToken})
			}
			switch tc.csrfMode {
			case "valid":
				request.Header.Set("X-CSRF-Token", csrfToken)
			case "mismatch":
				request.Header.Set("X-CSRF-Token", "different-token")
			}

			recorder := httptest.NewRecorder()
			engine.ServeHTTP(recorder, request)
			response := decodeRouterSSEFinal(t, recorder.Body.String())
			if recorder.Code != tc.wantStatus || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/event-stream") {
				t.Fatalf("status=%d content-type=%q body=%s", recorder.Code, recorder.Header().Get("Content-Type"), recorder.Body.String())
			}
			if response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != tc.wantCode || response.Error.Message != tc.wantMessage {
				t.Fatalf("response=%#v want code=%q message=%q", response, tc.wantCode, tc.wantMessage)
			}
			for _, private := range []string{"not-a-valid-jwt", "token is expired", "record not found", "CSRF token"} {
				if strings.Contains(recorder.Body.String(), private) {
					t.Fatalf("SSE response leaked internal detail %q: %s", private, recorder.Body.String())
				}
			}
		})
	}
}

func decodeRouterSSEFinal(t *testing.T, body string) service.ChatResponse {
	t.Helper()
	if strings.Count(body, "event: final\n") != 1 || strings.Contains(body, "event: delta\n") {
		t.Fatalf("want one SSE final event and no delta event, body=%s", body)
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
		t.Fatalf("decode SSE final response: %v data=%s", err, data)
	}
	return response
}
