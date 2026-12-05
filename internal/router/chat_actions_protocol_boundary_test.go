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
)

func TestChatActionRealRoutesWrapAuthenticationAndCSRFFailures(t *testing.T) {
	tests := []struct {
		name        string
		action      string
		authMode    string
		csrfMode    string
		wantStatus  int
		wantCode    string
		wantMessage string
	}{
		{"normal/valid confirm reaches typed business error", "confirm", "valid", "valid", 404, service.AIErrorCodeNotFound, "未找到请求的资源。"},
		{"normal/valid cancel reaches typed business error", "cancel", "valid", "valid", 404, service.AIErrorCodeNotFound, "未找到请求的资源。"},
		{"boundary/confirm without bearer token is typed", "confirm", "missing", "valid", 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"boundary/cancel with invalid bearer token is typed", "cancel", "invalid", "valid", 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"boundary/confirm without csrf cookie is typed", "confirm", "valid", "missing_cookie", 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。"},
		{"error/cancel without csrf header is typed", "cancel", "valid", "missing_header", 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。"},
		{"error/confirm with mismatched csrf token is typed", "confirm", "valid", "mismatch", 403, service.AIErrorCodeForbidden, "您没有权限执行此操作。"},
		{"error/cancel with revoked session is typed", "cancel", "revoked", "valid", 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"error/confirm with expired session is typed", "confirm", "expired", "valid", 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
		{"error/cancel with unavailable signed token is typed", "cancel", "invalid", "valid", 401, service.AIErrorCodeUnauthenticated, "登录状态已失效，请重新登录。"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			engine, token, csrfToken := newAIChatProtocolRouter(t)
			switch tc.authMode {
			case "invalid":
				token = "not-a-valid-jwt"
			case "revoked":
				if err := model.DB.Model(&model.SessionToken{}).Where("token = ?", token).Update("revoked", true).Error; err != nil {
					t.Fatal(err)
				}
			case "expired":
				if err := model.DB.Model(&model.SessionToken{}).Where("token = ?", token).Update("expires_at", time.Now().Add(-time.Minute)).Error; err != nil {
					t.Fatal(err)
				}
			}

			request := httptest.NewRequest(http.MethodPost, "/api/chat/actions/missing-proposal/"+tc.action, nil)
			request.RemoteAddr = "198.51.100.121:41000"
			request.Header.Set("X-Chat-Session-ID", "9223372036854775807")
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
			var response service.ChatResponse
			if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode typed action response: %v body=%s", err, recorder.Body.String())
			}
			if recorder.Code != tc.wantStatus || response.Type != service.ChatResponseTypeError || response.Error == nil || response.Error.Code != tc.wantCode || response.Error.Message != tc.wantMessage || response.SessionID != "9223372036854775807" {
				t.Fatalf("status=%d response=%#v body=%s", recorder.Code, response, recorder.Body.String())
			}
			for _, private := range []string{"not-a-valid-jwt", "record not found", "token is expired", "CSRF token"} {
				if strings.Contains(recorder.Body.String(), private) {
					t.Fatalf("response leaked internal detail %q: %s", private, recorder.Body.String())
				}
			}
		})
	}
}
