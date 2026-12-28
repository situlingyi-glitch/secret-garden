// Package apperr 定义统一的业务错误结构与错误码。
// 约定：HTTP 状态由 code 推导，handler 只负责返回 code + 可展示文案 + 结构化 data。
package apperr

import (
	"errors"
	"fmt"
)

// Error 是跨层传递的统一错误类型。
type Error struct {
	Code    string // 稳定机器码
	Message string // 可直接展示的本地化文案
	Status  int    // HTTP 状态码
	Data    any    // 结构化补充信息（如 shortage、quote）
	cause   error
}

// Error 实现 error 接口。
func (e *Error) Error() string {
	if e.cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.cause)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap 支持 errors.Is / errors.As 链式判断。
func (e *Error) Unwrap() error { return e.cause }

// WithData 返回带结构化数据的副本，不修改原错误，便于安全复用包级错误。
func (e *Error) WithData(data any) *Error {
	clone := *e
	clone.Data = data
	return &clone
}

// WithCause 返回带底层原因的副本。
func (e *Error) WithCause(cause error) *Error {
	clone := *e
	clone.cause = cause
	return &clone
}

// New 按错误码构造错误，HTTP 状态由码表推导。
func New(code, message string) *Error {
	return &Error{Code: code, Message: message, Status: StatusOf(code)}
}

// Newf 构造带格式化文案的错误。
func Newf(code, format string, args ...any) *Error {
	return New(code, fmt.Sprintf(format, args...))
}

// Invalid 参数校验失败。
func Invalid(message string) *Error {
	return New(CodeValidation, message)
}

// Unauthorized 未登录或登录态失效。
func Unauthorized(message string) *Error {
	return New(CodeUnauthorized, message)
}

// Forbidden 无权限。
func Forbidden(message string) *Error {
	return New(CodeForbidden, message)
}

// Internal 服务端异常；底层错误只进日志，不返回给前端。
func Internal(cause error) *Error {
	return New(CodeInternal, "服务暂时不可用，请稍后重试").WithCause(cause)
}

// NotImplemented 骨架阶段的占位错误：路由已建，能力未实现。
func NotImplemented(operation string) *Error {
	return &Error{
		Code:    CodeNotImplemented,
		Message: "接口尚未实现（脚手架阶段）",
		Status:  StatusOf(CodeNotImplemented),
		Data:    map[string]string{"operation": operation},
	}
}

// As 提取 *Error，便于在中间件里统一处理。
func As(err error) (*Error, bool) {
	var target *Error
	if errors.As(err, &target) {
		return target, true
	}
	return nil, false
}
