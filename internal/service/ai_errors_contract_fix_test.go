package service

import (
	"errors"
	"strings"
	"testing"
)

func TestAIErrorConstructorsExposeStableChineseBusinessMessages(t *testing.T) {
	privateCause := errors.New("private database host and credential")
	tests := []struct {
		name        string
		build       func(error) *AIError
		wantCode    string
		wantStatus  int
		wantMessage string
	}{
		{"normal/invalid argument", NewInvalidArgumentAIError, AIErrorCodeInvalidArgument, 422, "请求参数不正确，请检查后重试。"},
		{"normal/clarification required", NewClarificationAIError, AIErrorCodeClarification, 422, "还需要补充信息才能继续。"},
		{"boundary/unauthenticated", NewUnauthenticatedAIError, AIErrorCodeUnauthenticated, 401, "登录状态已失效，请重新登录。"},
		{"boundary/forbidden", NewForbiddenAIError, AIErrorCodeForbidden, 403, "您没有权限执行此操作。"},
		{"boundary/not found", NewNotFoundAIError, AIErrorCodeNotFound, 404, "未找到请求的资源。"},
		{"error/conflict", NewConflictAIError, AIErrorCodeConflict, 409, "数据已发生变化，请刷新后重试。"},
		{"error/gone", NewGoneAIError, AIErrorCodeGone, 410, "请求的资源已失效，请重新发起操作。"},
		{"error/rate limited", NewRateLimitedAIError, AIErrorCodeRateLimited, 429, "操作过于频繁，请稍后再试。"},
		{"error/dependency bad gateway", NewDependencyBadGatewayAIError, AIErrorCodeDependencyBadGateway, 502, "所需服务暂时不可用，请稍后再试。"},
		{"error/dependency timeout", NewDependencyTimeoutAIError, AIErrorCodeDependencyTimeout, 504, "所需服务响应超时，请稍后再试。"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.build(privateCause)
			if got.Code != tc.wantCode || got.HTTPStatus != tc.wantStatus || got.PublicMessage != tc.wantMessage {
				t.Fatalf("AIError = %#v, want code=%q status=%d message=%q", got, tc.wantCode, tc.wantStatus, tc.wantMessage)
			}
			if !errors.Is(got, privateCause) {
				t.Fatal("typed error no longer retains its internal cause for server-side diagnostics")
			}
			if strings.Contains(got.PublicMessage, "private") || strings.Contains(got.PublicMessage, "credential") {
				t.Fatalf("public message leaked the internal cause: %q", got.PublicMessage)
			}
		})
	}
}
