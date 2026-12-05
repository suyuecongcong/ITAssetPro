package service

import "fmt"

const (
	AIErrorCodeInvalidArgument      = "invalid_argument"
	AIErrorCodeClarification        = "clarification_required"
	AIErrorCodeUnauthenticated      = "unauthenticated"
	AIErrorCodeForbidden            = "forbidden"
	AIErrorCodeNotFound             = "not_found"
	AIErrorCodeConflict             = "conflict"
	AIErrorCodeGone                 = "gone"
	AIErrorCodeRateLimited          = "rate_limited"
	AIErrorCodeDependencyBadGateway = "dependency_bad_gateway"
	AIErrorCodeDependencyTimeout    = "dependency_timeout"
)

// AIError carries the public error contract without exposing an internal cause.
type AIError struct {
	Code          string `json:"Code"`
	HTTPStatus    int    `json:"-"`
	PublicMessage string `json:"PublicMessage"`
	Cause         error  `json:"-"`
}

func (e *AIError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %v", e.Code, e.Cause)
	}
	return e.Code
}

func (e *AIError) Unwrap() error { return e.Cause }

func newAIError(code string, status int, message string, cause error) *AIError {
	return &AIError{Code: code, HTTPStatus: status, PublicMessage: message, Cause: cause}
}

func NewInvalidArgumentAIError(cause error) *AIError {
	return newAIError(AIErrorCodeInvalidArgument, 422, "请求参数不正确，请检查后重试。", cause)
}
func NewClarificationAIError(cause error) *AIError {
	return newAIError(AIErrorCodeClarification, 422, "还需要补充信息才能继续。", cause)
}
func NewUnauthenticatedAIError(cause error) *AIError {
	return newAIError(AIErrorCodeUnauthenticated, 401, "登录状态已失效，请重新登录。", cause)
}
func NewForbiddenAIError(cause error) *AIError {
	return newAIError(AIErrorCodeForbidden, 403, "您没有权限执行此操作。", cause)
}
func NewNotFoundAIError(cause error) *AIError {
	return newAIError(AIErrorCodeNotFound, 404, "未找到请求的资源。", cause)
}
func NewConflictAIError(cause error) *AIError {
	return newAIError(AIErrorCodeConflict, 409, "数据已发生变化，请刷新后重试。", cause)
}
func NewGoneAIError(cause error) *AIError {
	return newAIError(AIErrorCodeGone, 410, "请求的资源已失效，请重新发起操作。", cause)
}
func NewRateLimitedAIError(cause error) *AIError {
	return newAIError(AIErrorCodeRateLimited, 429, "操作过于频繁，请稍后再试。", cause)
}
func NewDependencyBadGatewayAIError(cause error) *AIError {
	return newAIError(AIErrorCodeDependencyBadGateway, 502, "所需服务暂时不可用，请稍后再试。", cause)
}
func NewDependencyTimeoutAIError(cause error) *AIError {
	return newAIError(AIErrorCodeDependencyTimeout, 504, "所需服务响应超时，请稍后再试。", cause)
}
