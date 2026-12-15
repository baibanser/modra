package session

import (
	"bufio"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/baibanser/modra/web"
)

const maxSessionCookieLen = 4096

// Config configures a cookie session manager.
type Config struct {
	Key        []byte
	CookieName string
	Secure     bool
	SameSite   http.SameSite
	MaxAge     time.Duration
}

// Manager loads and saves encrypted cookie sessions.
type Manager struct {
	cfg  Config
	aead cipher.AEAD
}

type payload struct {
	ID      string         `json:"id"`
	Values  map[string]any `json:"values"`
	Expires time.Time      `json:"expires"`
}

// New creates a cookie session manager. Key must be 32 bytes.
func New(cfg Config) (*Manager, error) {
	if len(cfg.Key) != 32 {
		return nil, errors.New("session: key must be 32 bytes")
	}
	if cfg.CookieName == "" {
		cfg.CookieName = "modra_session"
	}
	if cfg.SameSite == 0 {
		cfg.SameSite = http.SameSiteLaxMode
	}
	if cfg.MaxAge <= 0 {
		cfg.MaxAge = 24 * time.Hour
	}
	key := append([]byte(nil), cfg.Key...)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, fmt.Errorf("session: cipher: %w", err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, fmt.Errorf("session: gcm: %w", err)
	}
	return &Manager{cfg: cfg, aead: aead}, nil
}

// Middleware loads the session, attaches it to the Context, and saves it
// before the response headers are written.
func (m *Manager) Middleware() web.Middleware {
	return func(next web.Handler) web.Handler {
		return func(c *web.Context) error {
			s := m.load(c.Request())
			c.SetSession(s)

			sw := &sessionWriter{ResponseWriter: c.Response(), mgr: m, session: s}
			c.SetResponse(sw)

			err := next(c)
			if saveErr := sw.saveIfNeeded(); saveErr != nil && err == nil {
				err = saveErr
			}
			return err
		}
	}
}

func (m *Manager) load(r *http.Request) *Session {
	cookie, err := r.Cookie(m.cfg.CookieName)
	if err != nil || cookie.Value == "" || len(cookie.Value) > maxSessionCookieLen {
		return newSession(m)
	}

	raw, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || len(raw) < m.aead.NonceSize() {
		return newSession(m)
	}
	nonce := raw[:m.aead.NonceSize()]
	ciphertext := raw[m.aead.NonceSize():]
	plain, err := m.aead.Open(nil, nonce, ciphertext, nil)
	if err != nil {
		return newSession(m)
	}

	var p payload
	if err := json.Unmarshal(plain, &p); err != nil {
		return newSession(m)
	}
	if p.ID == "" || time.Now().After(p.Expires) {
		return newSession(m)
	}
	if p.Values == nil {
		p.Values = make(map[string]any)
	}
	return &Session{mgr: m, id: p.ID, values: p.Values}
}

func (m *Manager) save(w http.ResponseWriter, s *Session) error {
	if s == nil {
		return nil
	}
	if s.destroyed {
		//nolint:gosec // Secure is application-configured; HttpOnly and SameSite are always set.
		http.SetCookie(w, &http.Cookie{
			Name:     m.cfg.CookieName,
			Value:    "",
			Path:     "/",
			MaxAge:   -1,
			HttpOnly: true,
			Secure:   m.cfg.Secure,
			SameSite: m.cfg.SameSite,
		})
		return nil
	}
	if !s.dirty {
		return nil
	}

	expires := time.Now().Add(m.cfg.MaxAge)
	p := payload{ID: s.id, Values: s.values, Expires: expires}
	plain, err := json.Marshal(p)
	if err != nil {
		return fmt.Errorf("session: encode: %w", err)
	}

	nonce := make([]byte, m.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return fmt.Errorf("session: nonce: %w", err)
	}
	sealed := m.aead.Seal(nil, nonce, plain, nil)
	value := base64.RawURLEncoding.EncodeToString(append(nonce, sealed...))
	if len(value) > 3800 {
		return fmt.Errorf("session: cookie too large (%d bytes)", len(value))
	}

	//nolint:gosec // Secure is application-configured; HttpOnly and SameSite are always set.
	http.SetCookie(w, &http.Cookie{
		Name:     m.cfg.CookieName,
		Value:    value,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(m.cfg.MaxAge.Seconds()),
		HttpOnly: true,
		Secure:   m.cfg.Secure,
		SameSite: m.cfg.SameSite,
	})
	return nil
}

type sessionWriter struct {
	http.ResponseWriter
	mgr     *Manager
	session *Session
	once    sync.Once
	err     error
	failed  bool
}

func (w *sessionWriter) WriteHeader(code int) {
	if w.failed {
		return
	}
	if err := w.ensureSaved(); err != nil {
		w.failed = true
		w.writeSaveError()
		return
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *sessionWriter) Write(b []byte) (int, error) {
	if w.failed {
		return len(b), nil
	}
	if err := w.ensureSaved(); err != nil {
		w.failed = true
		w.writeSaveError()
		return len(b), nil
	}
	return w.ResponseWriter.Write(b)
}

func (w *sessionWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (w *sessionWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *sessionWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := w.ResponseWriter.(http.Hijacker); ok {
		return h.Hijack()
	}
	return nil, nil, http.ErrNotSupported
}

func (w *sessionWriter) Push(target string, opts *http.PushOptions) error {
	if p, ok := w.ResponseWriter.(http.Pusher); ok {
		return p.Push(target, opts)
	}
	return http.ErrNotSupported
}

func (w *sessionWriter) ReadFrom(r io.Reader) (int64, error) {
	if w.failed {
		return 0, nil
	}
	if err := w.ensureSaved(); err != nil {
		w.failed = true
		w.writeSaveError()
		return 0, err
	}
	if rf, ok := w.ResponseWriter.(io.ReaderFrom); ok {
		return rf.ReadFrom(r)
	}
	return io.Copy(w.ResponseWriter, r)
}

func (w *sessionWriter) ensureSaved() error {
	w.once.Do(func() {
		w.err = w.mgr.save(w.ResponseWriter, w.session)
	})
	return w.err
}

func (w *sessionWriter) writeSaveError() {
	header := w.ResponseWriter.Header()
	header.Set("Content-Type", "application/json; charset=utf-8")
	header.Del("Content-Length")
	header.Del("Location")
	w.ResponseWriter.WriteHeader(http.StatusInternalServerError)
	_, _ = io.WriteString(w.ResponseWriter, `{"error":{"code":"internal","message":"session error"}}`)
}

func (w *sessionWriter) saveIfNeeded() error {
	if w.failed {
		return w.err
	}
	return w.ensureSaved()
}

func newSession(m *Manager) *Session {
	return &Session{
		mgr:    m,
		id:     randomID(),
		values: make(map[string]any),
	}
}

func randomID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}

// Session is a request session value bag.
type Session struct {
	mgr       *Manager
	id        string
	values    map[string]any
	destroyed bool
	dirty     bool
}

// Get returns a session value.
func (s *Session) Get(key string) any {
	if s == nil {
		return nil
	}
	return s.values[key]
}

// Set stores a session value.
func (s *Session) Set(key string, value any) {
	if s == nil {
		return
	}
	if s.values == nil {
		s.values = make(map[string]any)
	}
	s.values[key] = value
	s.dirty = true
}

// Delete removes a session value.
func (s *Session) Delete(key string) {
	if s == nil {
		return
	}
	delete(s.values, key)
	s.dirty = true
}

// ID returns the session ID.
func (s *Session) ID() string {
	if s == nil {
		return ""
	}
	return s.id
}

// Regenerate rotates the session ID and CSRF token.
func (s *Session) Regenerate(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.id = randomID()
	delete(s.values, csrfKey)
	s.dirty = true
	return nil
}

// Destroy expires the session cookie and clears values.
func (s *Session) Destroy(ctx context.Context) error {
	if s == nil {
		return nil
	}
	s.values = nil
	s.destroyed = true
	s.dirty = true
	return nil
}
