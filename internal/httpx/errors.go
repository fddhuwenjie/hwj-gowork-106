// Package httpx 提供 HTTP 基础设施：路由、统一错误、分页、中间件、幂等。
package httpx

import (
	"encoding/json"
	"errors"
	"net/http"

	"icesvc/internal/domain"
)

// 错误码到 HTTP 状态码的映射。
var statusByCode = map[string]int{
	domain.CodeValidation:             http.StatusBadRequest,
	domain.CodeNotFound:               http.StatusNotFound,
	domain.CodeConflict:               http.StatusConflict,
	domain.CodeStateConflict:          http.StatusConflict,
	domain.CodeStateIllegal:           http.StatusConflict,
	domain.CodeWindowConflict:         http.StatusConflict,
	domain.CodeFrozen:                 http.StatusConflict,
	domain.CodeCapabilityInsufficient: http.StatusUnprocessableEntity,
	domain.CodeMeasureIncomplete:      http.StatusUnprocessableEntity,
	domain.CodeRuleViolation:          http.StatusUnprocessableEntity,
	domain.CodeInternal:               http.StatusInternalServerError,
}

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

// WriteError 将任意错误转换为统一错误响应。
func WriteError(w http.ResponseWriter, err error) {
	var de *domain.Error
	if !errors.As(err, &de) {
		de = domain.New(domain.CodeInternal, "内部错误")
	}
	status, ok := statusByCode[de.Code]
	if !ok {
		status = http.StatusInternalServerError
	}
	JSON(w, status, errorBody{Error: errorDetail{
		Code:    de.Code,
		Message: de.Message,
		Details: de.Details,
	}})
}

// JSON 写出 JSON 响应。
func JSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if v != nil {
		_ = json.NewEncoder(w).Encode(v)
	}
}

// Decode 解析请求 JSON body。
func Decode(r *http.Request, v any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return domain.Validation("请求体不是合法 JSON 或包含未知字段: " + err.Error())
	}
	return nil
}
