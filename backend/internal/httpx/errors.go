package httpx

import (
	"encoding/json"
	"log/slog"
	"net/http"
)

// APIError is the canonical error type carried through handlers. It renders to
// the standard envelope: {"error":{"code","message","details"}}.
type APIError struct {
	Status  int            `json:"-"`
	Code    string         `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *APIError) Error() string { return e.Code + ": " + e.Message }

// WithDetails returns a copy with details attached (fluent).
func (e *APIError) WithDetails(d map[string]any) *APIError {
	cp := *e
	cp.Details = d
	return &cp
}

func newErr(status int, code, msg string) *APIError {
	return &APIError{Status: status, Code: code, Message: msg}
}

// Common constructors.
func ErrBadRequest(msg string) *APIError { return newErr(http.StatusBadRequest, "bad_request", msg) }
func ErrValidation(msg string) *APIError {
	return newErr(http.StatusUnprocessableEntity, "validation_error", msg)
}
func ErrUnauthorized(msg string) *APIError {
	return newErr(http.StatusUnauthorized, "unauthorized", msg)
}
func ErrForbidden(msg string) *APIError { return newErr(http.StatusForbidden, "forbidden", msg) }
func ErrNotFound(msg string) *APIError  { return newErr(http.StatusNotFound, "not_found", msg) }
func ErrConflict(msg string) *APIError  { return newErr(http.StatusConflict, "conflict", msg) }
func ErrTooManyRequests(msg string) *APIError {
	return newErr(http.StatusTooManyRequests, "rate_limited", msg)
}
func ErrInternal() *APIError {
	return newErr(http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
}

// WriteError writes err as the standard envelope. Non-APIError values become a
// generic 500 (their message is logged, never leaked to the client).
func WriteError(w http.ResponseWriter, r *http.Request, err error) {
	apiErr, ok := err.(*APIError)
	if !ok {
		slog.ErrorContext(r.Context(), "unhandled error", "error", err.Error(), "path", r.URL.Path)
		apiErr = ErrInternal()
	}
	if apiErr.Status >= 500 {
		slog.ErrorContext(r.Context(), "server error", "code", apiErr.Code, "message", apiErr.Message, "path", r.URL.Path)
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(apiErr.Status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": apiErr})
}
