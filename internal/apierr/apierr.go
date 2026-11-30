// Package apierr is the one error type and envelope of /api/v1, the MCP
// servers and the admin SPA: {"error":{"code","message","fields"}}. Domain
// packages return these for every failure a caller can act on; anything
// else becomes a 500 whose cause goes only to the log.
package apierr

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Stable codes. Clients branch on these, never on the message.
const (
	CodeUnauthorized     = "unauthorized"
	CodeForbidden        = "forbidden"
	CodeNotFound         = "not_found"
	CodeMethodNotAllowed = "method_not_allowed"
	CodeValidation       = "validation"
	CodeConflict         = "conflict"
	CodeTooLarge         = "too_large"
	CodeRateLimited      = "rate_limited"
	CodeUnavailable      = "unavailable"
	CodeInternal         = "internal"
)

// Error is an API error: an HTTP status, a stable code, a message that says
// what went wrong and how to fix the call, and for a validation error the
// fields at fault.
type Error struct {
	Status     int
	Code       string
	Message    string
	Fields     map[string]string
	RetryAfter time.Duration // sent as Retry-After when positive
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

// Body is the wire envelope.
type Body struct {
	Error Detail `json:"error"`
}

// Detail is Body's one member.
type Detail struct {
	Code    string            `json:"code" jsonschema:"stable code: unauthorized, forbidden, not_found, method_not_allowed, validation, conflict, too_large, rate_limited, unavailable or internal"`
	Message string            `json:"message" jsonschema:"what went wrong and how to fix the call"`
	Fields  map[string]string `json:"fields,omitempty" jsonschema:"for validation: each field at fault and what is wrong with it"`
}

// Body returns e as the envelope.
func (e *Error) Body() Body {
	return Body{Error: Detail{Code: e.Code, Message: e.Message, Fields: e.Fields}}
}

// Field is a 400 about one input field; msg is shown beside it.
func Field(field, msg string, args ...any) *Error {
	m := fmt.Sprintf(msg, args...)
	return &Error{Status: http.StatusBadRequest, Code: CodeValidation, Message: m, Fields: map[string]string{field: m}}
}

// Validation is a 400 naming several fields. The message lists them.
func Validation(fields map[string]string) *Error {
	names := make([]string, 0, len(fields))
	for k := range fields {
		names = append(names, k)
	}
	sort.Strings(names)
	parts := make([]string, len(names))
	for i, n := range names {
		parts[i] = n + " " + fields[n]
	}
	return &Error{Status: http.StatusBadRequest, Code: CodeValidation, Message: strings.Join(parts, "; "), Fields: fields}
}

// Invalid is a 400 not about one field.
func Invalid(msg string, args ...any) *Error {
	return &Error{Status: http.StatusBadRequest, Code: CodeValidation, Message: fmt.Sprintf(msg, args...)}
}

// NotFound is a 404, "<what> not found", with an optional hint.
func NotFound(what, hint string) *Error {
	m := what + " not found"
	if hint != "" {
		m += "; " + hint
	}
	return &Error{Status: http.StatusNotFound, Code: CodeNotFound, Message: m}
}

// Conflict is a 409: the call is valid but the data's state refuses it.
func Conflict(msg string, args ...any) *Error {
	return &Error{Status: http.StatusConflict, Code: CodeConflict, Message: fmt.Sprintf(msg, args...)}
}

// Forbidden is a 403.
func Forbidden(msg string, args ...any) *Error {
	return &Error{Status: http.StatusForbidden, Code: CodeForbidden, Message: fmt.Sprintf(msg, args...)}
}

// Unauthorized is a 401.
func Unauthorized(msg string) *Error {
	return &Error{Status: http.StatusUnauthorized, Code: CodeUnauthorized, Message: msg}
}

// TooLarge is a 413.
func TooLarge(msg string) *Error {
	return &Error{Status: http.StatusRequestEntityTooLarge, Code: CodeTooLarge, Message: msg}
}

// RateLimited is a 429 with Retry-After.
func RateLimited(wait time.Duration) *Error {
	return &Error{Status: http.StatusTooManyRequests, Code: CodeRateLimited,
		Message: "too many requests; wait Retry-After seconds and try again", RetryAfter: wait}
}

// Unavailable is a 503.
func Unavailable(msg string) *Error {
	return &Error{Status: http.StatusServiceUnavailable, Code: CodeUnavailable, Message: msg, RetryAfter: time.Minute}
}

// FromStatus is an error for a status another layer decided (sign-in).
func FromStatus(status int, msg string) *Error {
	code := map[int]string{401: CodeUnauthorized, 403: CodeForbidden, 404: CodeNotFound, 503: CodeUnavailable}[status]
	if code == "" {
		code = CodeInternal
	}
	return &Error{Status: status, Code: code, Message: msg}
}

// As returns the *Error in err's chain. Anything else is logged with op
// and becomes a 500 "internal error": an underlying error's text never
// reaches a caller.
func As(log *slog.Logger, op string, err error) *Error {
	var e *Error
	if errors.As(err, &e) && e != nil && e.Status >= 400 && e.Status <= 599 {
		return e
	}
	if log == nil {
		log = slog.Default()
	}
	log.Error("api: operation failed", "op", op, "err", err)
	return &Error{Status: http.StatusInternalServerError, Code: CodeInternal, Message: "internal error; nothing was changed by the failed step. Try again, and report it if it persists."}
}
