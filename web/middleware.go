package web

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"strconv"
	"time"
)

// RequestID sets or generates X-Request-ID and exposes it via Context.RequestID.
func RequestID() Middleware {
	return func(next Handler) Handler {
		return func(c *Context) error {
			id := c.r.Header.Get("X-Request-ID")
			if id == "" {
				id = newRequestID()
			}
			c.requestID = id
			c.SetHeader("X-Request-ID", id)
			return next(c)
		}
	}
}

func newRequestID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return strconv.FormatInt(time.Now().UnixNano(), 16)
}

// ErrorHandler maps returned errors to JSON error responses.
func ErrorHandler(logger *slog.Logger) Middleware {
	return func(next Handler) Handler {
		return func(c *Context) error {
			err := next(c)
			if err == nil {
				return nil
			}

			var he *HTTPError
			if errors.As(err, &he) {
				if he.Status >= http.StatusInternalServerError && logger != nil {
					logger.Error("request failed",
						"error", err,
						"status", he.Status,
						"request_id", c.RequestID(),
						"method", c.r.Method,
						"path", c.r.URL.Path,
					)
				}
				if c.wroteAlready() {
					return err
				}
				return c.writeError(he)
			}

			if errors.Is(err, sql.ErrNoRows) {
				if c.wroteAlready() {
					return err
				}
				return c.writeError(ErrNotFound)
			}

			var validationErr interface {
				ValidationErrors() map[string][]string
			}
			if errors.As(err, &validationErr) {
				if c.wroteAlready() {
					return err
				}
				return c.writeError(&HTTPError{
					Status:  http.StatusUnprocessableEntity,
					Code:    "validation_failed",
					Message: "validation failed",
					Fields:  validationErr.ValidationErrors(),
				})
			}

			if c.wroteAlready() {
				return err
			}
			if logger != nil {
				logger.Error("request failed",
					"error", err,
					"request_id", c.RequestID(),
					"method", c.r.Method,
					"path", c.r.URL.Path,
				)
			}
			return c.writeError(ErrInternal)
		}
	}
}

// Recovery converts panics into 500 responses and logs the stack.
func Recovery(logger *slog.Logger) Middleware {
	return func(next Handler) Handler {
		return func(c *Context) (err error) {
			defer func() {
				if r := recover(); r != nil {
					if logger != nil {
						logger.Error("panic recovered",
							"panic", r,
							"stack", string(debug.Stack()),
							"request_id", c.RequestID(),
							"method", c.r.Method,
							"path", c.r.URL.Path,
						)
					}
					if c.wroteAlready() {
						err = nil
						return
					}
					err = c.writeError(ErrInternal)
				}
			}()
			return next(c)
		}
	}
}
