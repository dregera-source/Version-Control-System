// Package problem строит ответы об ошибках в формате RFC 9457 (FR-API-003).
//
// Коды ошибок стабильны: клиенты и агенты ИИ ветвятся по полю code, а не по тексту.
package problem

import (
	"context"
	"encoding/json"
	"net/http"

	"platform.example/platform/internal/core/apitypes"
	"platform.example/platform/internal/core/reqctx"
)

// ContentType — тип содержимого ответа об ошибке.
const ContentType = "application/problem+json"

// Code — стабильный машинный код ошибки.
type Code string

const (
	CodeInvalidRequest   Code = "invalid_request"
	CodeValidationFailed Code = "validation_failed"
	CodeNotFound         Code = "not_found"
	CodeRouteNotFound    Code = "route_not_found"
	CodeMethodNotAllowed Code = "method_not_allowed"
	CodeConflict         Code = "conflict"
	CodeInternal         Code = "internal"
	CodeUnavailable      Code = "unavailable"
)

var titles = map[Code]string{
	CodeInvalidRequest:   "Request could not be parsed",
	CodeValidationFailed: "Request failed validation",
	CodeNotFound:         "Resource not found",
	CodeRouteNotFound:    "No such endpoint",
	CodeMethodNotAllowed: "Method not allowed for this endpoint",
	CodeConflict:         "Request conflicts with current state",
	CodeInternal:         "Internal error",
	CodeUnavailable:      "Service temporarily unavailable",
}

var retryable = map[Code]bool{
	CodeInternal:    true,
	CodeUnavailable: true,
}

// New возвращает ошибку с кодом code и HTTP-статусом status.
// Из ctx берутся trace_id и instance.
func New(ctx context.Context, status int, code Code, detail string) apitypes.Problem {
	p := apitypes.Problem{
		Type:   "urn:platform:error:" + string(code),
		Title:  titles[code],
		Status: status,
		Code:   string(code),
	}
	if detail != "" {
		p.Detail = &detail
	}
	if r := retryable[code]; r {
		p.Retryable = &r
	}
	if info := reqctx.From(ctx); info.ID != "" {
		p.TraceId = &info.ID
		p.Instance = &info.Path
	}
	return p
}

// WithHint добавляет к ошибке подсказку по исправлению.
func WithHint(p apitypes.Problem, hint string) apitypes.Problem {
	p.Hint = &hint
	return p
}

// BadRequest — запрос не удалось разобрать (неверный JSON, параметр не того типа).
func BadRequest(ctx context.Context, detail string) apitypes.Problem {
	return New(ctx, http.StatusBadRequest, CodeInvalidRequest, detail)
}

// Invalid — запрос разобран, но значения полей недопустимы.
func Invalid(ctx context.Context, fields ...apitypes.FieldError) apitypes.Problem {
	p := New(ctx, http.StatusUnprocessableEntity, CodeValidationFailed, "")
	if len(fields) > 0 {
		p.Errors = &fields
	}
	return p
}

// Field описывает ошибку одного поля.
func Field(name, message string) apitypes.FieldError {
	return apitypes.FieldError{Field: name, Message: message}
}

// NotFound — запрошенный ресурс не существует.
func NotFound(ctx context.Context, detail string) apitypes.Problem {
	return New(ctx, http.StatusNotFound, CodeNotFound, detail)
}

// Conflict — запрос противоречит текущему состоянию.
func Conflict(ctx context.Context, detail, hint string) apitypes.Problem {
	return WithHint(New(ctx, http.StatusConflict, CodeConflict, detail), hint)
}

// Internal — непредвиденная ошибка сервера. Подробности пишутся в лог, а не клиенту.
func Internal(ctx context.Context) apitypes.Problem {
	return WithHint(New(ctx, http.StatusInternalServerError, CodeInternal, ""),
		"Повторите запрос; если ошибка повторяется, найдите trace_id в логах сервера.")
}

// Write отправляет ошибку клиенту.
func Write(w http.ResponseWriter, p apitypes.Problem) {
	w.Header().Set("Content-Type", ContentType)
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}
