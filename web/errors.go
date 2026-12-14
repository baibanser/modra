package web

import (
	"fmt"
	"net/http"
)

// HTTPError is an error that maps directly to an HTTP response.
type HTTPError struct {
	Status  int
	Code    string
	Message string
	Fields  map[string][]string
	Err     error
}

// Error implements error.
func (e *HTTPError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message != "" {
		return e.Message
	}
	if e.Code != "" {
		return e.Code
	}
	return http.StatusText(e.Status)
}

// Unwrap returns the underlying error.
func (e *HTTPError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Errorf creates an HTTPError with a formatted message.
func Errorf(status int, code, format string, args ...any) *HTTPError {
	return &HTTPError{
		Status:  status,
		Code:    code,
		Message: fmt.Sprintf(format, args...),
	}
}

// Common HTTP errors. Treat these as read-only sentinels.
var (
	ErrBadRequest           = &HTTPError{Status: http.StatusBadRequest, Code: "bad_request", Message: "bad request"}
	ErrUnauthorized         = &HTTPError{Status: http.StatusUnauthorized, Code: "unauthorized", Message: "unauthorized"}
	ErrForbidden            = &HTTPError{Status: http.StatusForbidden, Code: "forbidden", Message: "forbidden"}
	ErrNotFound             = &HTTPError{Status: http.StatusNotFound, Code: "not_found", Message: "not found"}
	ErrMethodNotAllowed     = &HTTPError{Status: http.StatusMethodNotAllowed, Code: "method_not_allowed", Message: "method not allowed"}
	ErrConflict             = &HTTPError{Status: http.StatusConflict, Code: "conflict", Message: "conflict"}
	ErrUnprocessable        = &HTTPError{Status: http.StatusUnprocessableEntity, Code: "unprocessable", Message: "unprocessable"}
	ErrUnsupportedMediaType = &HTTPError{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "unsupported media type"}
	ErrPayloadTooLarge      = &HTTPError{Status: http.StatusRequestEntityTooLarge, Code: "payload_too_large", Message: "payload too large"}
	ErrInternal             = &HTTPError{Status: http.StatusInternalServerError, Code: "internal", Message: "internal server error"}
)
