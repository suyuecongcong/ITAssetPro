package model

import "errors"

var (
	// ErrNotFound 表示资源不存在
	ErrNotFound = errors.New("not found")
	// ErrForbidden 表示无权限访问
	ErrForbidden = errors.New("forbidden")
	// ErrInvalidArgument 表示请求参数非法
	ErrInvalidArgument = errors.New("invalid argument")
)
