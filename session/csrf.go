package session

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"mime"
	"net/http"
	"strings"

	"github.com/baibanser/modra/web"
)

const (
	csrfKey         = "_csrf"
	maxCSRFFormBody = 1 << 20
	bearerPrefix    = "Bearer "
)

// CSRFToken returns the session CSRF token, generating one if needed.
func CSRFToken(s web.Session) (string, error) {
	if s == nil {
		return "", errors.New("session: CSRF requires an active session")
	}
	if token, ok := s.Get(csrfKey).(string); ok && token != "" {
		return token, nil
	}
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b[:])
	s.Set(csrfKey, token)
	return token, nil
}

// CSRFMiddleware rejects unsafe requests without a matching session token.
func CSRFMiddleware() web.Middleware {
	return func(next web.Handler) web.Handler {
		return func(c *web.Context) error {
			switch c.Request().Method {
			case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
				return next(c)
			}
			if hasBearerToken(c.Header("Authorization")) {
				return next(c)
			}

			s := c.Session()
			if s == nil {
				return web.Errorf(http.StatusForbidden, "csrf_failed", "invalid CSRF token")
			}
			expected, _ := s.Get(csrfKey).(string)
			if expected == "" {
				return web.Errorf(http.StatusForbidden, "csrf_failed", "invalid CSRF token")
			}

			token := c.Header("X-CSRF-Token")
			if token == "" {
				if contentType := c.Header("Content-Type"); contentType != "" {
					if mediaType, _, err := mime.ParseMediaType(contentType); err == nil && strings.HasPrefix(mediaType, "multipart/") {
						return web.Errorf(http.StatusForbidden, "csrf_failed", "invalid CSRF token")
					}
				}
				if c.Request().ContentLength > maxCSRFFormBody {
					return web.Errorf(http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds %d bytes", maxCSRFFormBody)
				}
				if c.Request().Body != nil {
					c.Request().Body = http.MaxBytesReader(c.Response(), c.Request().Body, maxCSRFFormBody)
				}
				if err := c.Request().ParseForm(); err != nil {
					var maxErr *http.MaxBytesError
					if errors.As(err, &maxErr) {
						return web.Errorf(http.StatusRequestEntityTooLarge, "payload_too_large", "request body exceeds %d bytes", maxCSRFFormBody)
					}
					return web.Errorf(http.StatusBadRequest, "invalid_form", "invalid form body")
				}
				token = c.Request().PostFormValue("_csrf")
			}
			if subtle.ConstantTimeCompare([]byte(token), []byte(expected)) != 1 {
				return web.Errorf(http.StatusForbidden, "csrf_failed", "invalid CSRF token")
			}
			return next(c)
		}
	}
}

func hasBearerToken(header string) bool {
	if len(header) <= len(bearerPrefix) || !strings.EqualFold(header[:len(bearerPrefix)], bearerPrefix) {
		return false
	}
	return strings.TrimSpace(header[len(bearerPrefix):]) != ""
}
