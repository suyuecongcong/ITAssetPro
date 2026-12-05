package errx

import (
	"fmt"
	"net/http"
)

// Code 业务错误码
type Code int

const (
	CodeOK           Code = 0
	CodeBadRequest   Code = 400
	CodeUnauthorized Code = 401
	CodeForbidden    Code = 403
	CodeNotFound     Code = 404
	CodeConflict     Code = 409
	CodeInternal     Code = 500
	CodeDatabase     Code = 5001
	CodeValidation   Code = 4001
)

// Error 统一业务错误类型
type Error struct {
	code    Code
	message string
	cause   error
}

// New 创建业务错误
func New(code Code, msg string) *Error {
	return &Error{code: code, message: msg}
}

// Newf 创建带格式化的业务错误
func Newf(code Code, format string, args ...any) *Error {
	return &Error{code: code, message: fmt.Sprintf(format, args...)}
}

// Wrap 包装底层错误
func Wrap(cause error, code Code, msg string) *Error {
	return &Error{code: code, message: msg, cause: cause}
}

// Wrapf 包装底层错误（格式化消息）
func Wrapf(cause error, code Code, format string, args ...any) *Error {
	return &Error{code: code, message: fmt.Sprintf(format, args...), cause: cause}
}

// 便捷构造函数

func BadRequest(msg string) *Error   { return New(CodeBadRequest, msg) }
func Unauthorized(msg string) *Error { return New(CodeUnauthorized, msg) }
func Forbidden(msg string) *Error    { return New(CodeForbidden, msg) }
func NotFound(resource string) *Error {
	return Newf(CodeNotFound, "%s不存在", resource)
}
func Conflict(msg string) *Error            { return New(CodeConflict, msg) }
func Internal(msg string) *Error            { return New(CodeInternal, msg) }
func Database(err error, msg string) *Error { return Wrap(err, CodeDatabase, msg) }
func Validation(msg string) *Error          { return New(CodeValidation, msg) }

// Error 实现 error 接口
func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %v", e.message, e.cause)
	}
	return e.message
}

// Unwrap 实现 errors.Unwrap
func (e *Error) Unwrap() error { return e.cause }

// Code 返回错误码
func (e *Error) Code() Code { return e.code }

// Message 返回错误消息（不含 cause）
func (e *Error) Message() string { return e.message }

// HTTPStatus 将错误码映射为 HTTP 状态码
func (e *Error) HTTPStatus() int {
	switch {
	case e.code == CodeOK:
		return http.StatusOK
	case e.code == CodeBadRequest || e.code == CodeValidation:
		return http.StatusBadRequest
	case e.code == CodeUnauthorized:
		return http.StatusUnauthorized
	case e.code == CodeForbidden:
		return http.StatusForbidden
	case e.code == CodeNotFound:
		return http.StatusNotFound
	case e.code == CodeConflict:
		return http.StatusConflict
	case e.code == CodeDatabase:
		return http.StatusInternalServerError
	default:
		if int(e.code) >= 400 && int(e.code) < 600 {
			return int(e.code)
		}
		return http.StatusInternalServerError
	}
}

// GetCode 从 error 中提取错误码，如果不是 errx.Error 返回 CodeInternal
func GetCode(err error) Code {
	if e, ok := err.(*Error); ok {
		return e.code
	}
	return CodeInternal
}

// GetHTTPStatus 从 error 中提取 HTTP 状态码
func GetHTTPStatus(err error) int {
	if e, ok := err.(*Error); ok {
		return e.HTTPStatus()
	}
	return http.StatusInternalServerError
}

// GetMessage 从 error 中提取消息
func GetMessage(err error) string {
	if e, ok := err.(*Error); ok {
		return e.Message()
	}
	return err.Error()
}
