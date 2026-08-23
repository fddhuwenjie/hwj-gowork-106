// Package domain 定义领域类型、状态转换表与纯函数业务规则，不依赖其他内部包。
package domain

import "fmt"

// 错误码，由 HTTP 层映射为状态码。
const (
	CodeValidation             = "VALIDATION"
	CodeNotFound               = "NOT_FOUND"
	CodeConflict               = "CONFLICT"
	CodeStateConflict          = "STATE_CONFLICT"
	CodeStateIllegal           = "STATE_ILLEGAL"
	CodeWindowConflict         = "WINDOW_CONFLICT"
	CodeCapabilityInsufficient = "CAPABILITY_INSUFFICIENT"
	CodeMeasureIncomplete      = "MEASURE_INCOMPLETE"
	CodeRuleViolation          = "RULE_VIOLATION"
	CodeFrozen                 = "FROZEN"
	CodeInternal               = "INTERNAL"
)

// Error 领域错误，携带稳定错误码与可读信息。
type Error struct {
	Code    string
	Message string
	Details map[string]any
}

// Error 实现 error 接口。
func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// WithDetail 附加上下文细节。
func (e *Error) WithDetail(key string, v any) *Error {
	if e.Details == nil {
		e.Details = map[string]any{}
	}
	e.Details[key] = v
	return e
}

// New 创建领域错误。
func New(code, msg string) *Error { return &Error{Code: code, Message: msg} }

// Newf 按格式创建领域错误。
func Newf(code, format string, args ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, args...)}
}

// Validation 入参校验失败。
func Validation(msg string) *Error { return New(CodeValidation, msg) }

// NotFound 对象不存在。
func NotFound(entity string, id int64) *Error {
	return Newf(CodeNotFound, "%s(%d) 不存在", entity, id)
}

// Conflict 唯一性或引用冲突。
func Conflict(msg string) *Error { return New(CodeConflict, msg) }

// StateConflict 乐观锁版本冲突。
func StateConflict(entity string, id int64) *Error {
	return Newf(CodeStateConflict, "%s(%d) 版本冲突，请刷新后重试", entity, id)
}

// StateIllegal 非法状态转换。
func StateIllegal(entity string, from, to string) *Error {
	return Newf(CodeStateIllegal, "%s 不允许从 %s 转换为 %s", entity, from, to)
}

// RuleViolation 业务规则不满足。
func RuleViolation(msg string) *Error { return New(CodeRuleViolation, msg) }

// Frozen 拓扑被未关闭批次冻结。
func Frozen(msg string) *Error { return New(CodeFrozen, msg) }
