package modra

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/baibanser/modra/config"
	"github.com/baibanser/modra/database"
	"github.com/baibanser/modra/event"
	"github.com/baibanser/modra/internal/lifecycle"
	"github.com/baibanser/modra/module"
	"github.com/baibanser/modra/observability"
	"github.com/baibanser/modra/routing"
	"github.com/baibanser/modra/web"
)

// App is an isolated Modra application instance.
type App struct {
	modules     []*module.Module
	logger      *slog.Logger
	router      *routing.Router
	cfg         *config.View
	lm          *lifecycle.Machine
	middleware  []web.Middleware
	validator   web.Validator
	renderer    web.Renderer
	consoleOut  io.Writer
	eventBus    *event.Bus
	telemetry   *observability.Telemetry
	dbs         map[string]*database.DB
	backgrounds []backgroundEntry

	handler http.Handler

	mu     sync.Mutex
	server *http.Server
	booted []*module.Module

	bgCancel context.CancelFunc
	bgDone   chan struct{}
}

type backgroundEntry struct {
	name string
	run  func(context.Context) error
}

// Option configures an App.
type Option func(*App)

// Modules appends application modules.
func Modules(mods ...*module.Module) Option {
	return func(a *App) {
		a.modules = append(a.modules, mods...)
	}
}

// Config sets the App configuration view. A nil view is ignored.
func Config(v *config.View) Option {
	return func(a *App) {
		if v != nil {
			a.cfg = v
		}
	}
}

// DB registers a caller-opened database. name=="" is the default database.
// The App pings registered DBs on Boot and closes them on Shutdown.
func DB(name string, db *database.DB) Option {
	return func(a *App) {
		if db == nil {
			return
		}
		if a.dbs == nil {
			a.dbs = make(map[string]*database.DB)
		}
		a.dbs[name] = db
	}
}

// ConsoleOutput sets the writer used by RunConsole. A nil writer is ignored.
func ConsoleOutput(out io.Writer) Option {
	return func(a *App) {
		if out != nil {
			a.consoleOut = out
		}
	}
}

// EventBus sets the App event bus. A nil bus is ignored; when omitted the App
// creates a default bus.
func EventBus(bus *event.Bus) Option {
	return func(a *App) {
		if bus != nil {
			a.eventBus = bus
		}
	}
}

// Background registers a long-running component started by RunHTTP and stopped
// before module Shutdown and database Close. A nil run function is ignored;
// names must be unique non-empty strings validated during Configure.
func Background(name string, run func(context.Context) error) Option {
	return func(a *App) {
		if run == nil {
			return
		}
		a.backgrounds = append(a.backgrounds, backgroundEntry{name: name, run: run})
	}
}

// Telemetry sets explicit observability providers. A nil telemetry is ignored.
func Telemetry(t *observability.Telemetry) Option {
	return func(a *App) {
		if t != nil {
			a.telemetry = t
		}
	}
}

// Logger sets the App logger. A nil logger is ignored.
func Logger(l *slog.Logger) Option {
	return func(a *App) {
		if l != nil {
			a.logger = l
		}
	}
}

// Middleware appends global middleware. They run inside ErrorHandler, before
// dispatch.
func Middleware(mw ...web.Middleware) Option {
	return func(a *App) {
		a.middleware = append(a.middleware, mw...)
	}
}

// Validator sets the request validator. A nil validator is ignored.
func Validator(v web.Validator) Option {
	return func(a *App) {
		if v != nil {
			a.validator = v
		}
	}
}

// Renderer sets the template renderer. A nil renderer is ignored.
func Renderer(r web.Renderer) Option {
	return func(a *App) {
		if r != nil {
			a.renderer = r
		}
	}
}

// New creates an App. It performs no I/O; configuration and validation happen
// in Configure.
func New(opts ...Option) *App {
	a := &App{
		logger:     defaultLogger(),
		router:     routing.New(),
		cfg:        config.New(nil),
		lm:         lifecycle.New(),
		consoleOut: os.Stdout,
		dbs:        make(map[string]*database.DB),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(a)
		}
	}
	if a.eventBus == nil {
		if a.telemetry != nil {
			a.eventBus = event.NewBus(event.WithTelemetry(a.telemetry))
		} else {
			a.eventBus = event.NewBus()
		}
	}
	return a
}

func defaultLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
}

// Logger returns the App logger.
func (a *App) Logger() *slog.Logger { return a.logger }

// Config returns the App configuration snapshot.
func (a *App) Config() *config.View { return a.cfg }

// DB returns the default database, or nil when none is registered.
func (a *App) DB() *database.DB {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.dbs[""]
}

// NamedDB returns a named database.
func (a *App) NamedDB(name string) (*database.DB, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	db, ok := a.dbs[name]
	if !ok || db == nil {
		return nil, fmt.Errorf("%w: %s", ErrUnknownDB, name)
	}
	return db, nil
}

// Router returns the App router. It is frozen after Configure.
func (a *App) Router() *routing.Router { return a.router }

// EventBus returns the App event bus.
func (a *App) EventBus() *event.Bus {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.eventBus
}

// Telemetry returns the configured telemetry, or nil.
func (a *App) Telemetry() *observability.Telemetry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.telemetry
}

// Modules returns a copy of the registered modules.
func (a *App) Modules() []*module.Module {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]*module.Module, len(a.modules))
	copy(out, a.modules)
	return out
}

// State returns the current lifecycle state.
func (a *App) State() State { return a.lm.State() }

// Configure validates modules, orders them by dependency, mounts routes, and
// freezes the router.
func (a *App) Configure(ctx context.Context) error {
	owner, err := a.lm.BeginConfigure()
	if err != nil {
		return err
	}
	if !owner {
		return fmt.Errorf("%w: configure in progress", ErrInvalidState)
	}
	if err := a.configure(ctx); err != nil {
		a.lm.FinishConfigure(err)
		return err
	}
	a.lm.FinishConfigure(nil)
	return nil
}

func (a *App) configure(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	seen := make(map[string]bool, len(a.modules))
	rootCount := 0
	for _, m := range a.modules {
		if m == nil {
			return errors.New("modra: nil module")
		}
		if err := m.Validate(); err != nil {
			return fmt.Errorf("module %q: %w", m.Name(), err)
		}
		if seen[m.Name()] {
			return fmt.Errorf("modra: duplicate module %q", m.Name())
		}
		seen[m.Name()] = true
		if m.Exposed() && m.Prefix() == "" {
			rootCount++
		}
	}
	if rootCount > 1 {
		return errors.New("modra: multiple root modules")
	}
	if err := a.validateCommandNames(); err != nil {
		return err
	}
	seenBackgrounds := make(map[string]bool, len(a.backgrounds))
	for _, bg := range a.backgrounds {
		if strings.TrimSpace(bg.name) == "" {
			return errors.New("modra: background name must not be empty")
		}
		if seenBackgrounds[bg.name] {
			return fmt.Errorf("modra: duplicate background %q", bg.name)
		}
		seenBackgrounds[bg.name] = true
	}

	for _, m := range a.modules {
		section := a.cfg.Sub("modules." + m.Name())
		if err := config.ValidateModuleSection(section); err != nil {
			return fmt.Errorf("module %q config: %w", m.Name(), err)
		}
		if target := m.ConfigTarget(); target != nil {
			if err := config.Decode(section.Sub("module"), target); err != nil {
				return fmt.Errorf("module %q config: %w", m.Name(), err)
			}
		}
	}

	sorted, err := sortModules(a.modules)
	if err != nil {
		return err
	}

	var listeners []event.Listener
	for _, m := range sorted {
		listeners = append(listeners, m.Listeners()...)
	}

	for _, m := range sorted {
		m.Mount(a.router)
	}
	a.router.Freeze()
	if err := a.router.Err(); err != nil {
		return err
	}
	if err := a.eventBus.Listen(listeners...); err != nil {
		return fmt.Errorf("modra: register listeners: %w", err)
	}

	a.mu.Lock()
	a.modules = sorted
	a.handler = a.buildHandler()
	a.mu.Unlock()
	return nil
}

func sortModules(mods []*module.Module) ([]*module.Module, error) {
	byName := make(map[string]*module.Module, len(mods))
	for _, m := range mods {
		byName[m.Name()] = m
	}

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(mods))
	out := make([]*module.Module, 0, len(mods))

	var visit func(m *module.Module, path []string) error
	visit = func(m *module.Module, path []string) error {
		switch state[m.Name()] {
		case visited:
			return nil
		case visiting:
			return fmt.Errorf("module dependency cycle: %s", strings.Join(append(path, m.Name()), " -> "))
		}

		state[m.Name()] = visiting
		for _, dep := range m.DependsOn() {
			dm, ok := byName[dep]
			if !ok {
				return fmt.Errorf("module %q depends on unknown module %q", m.Name(), dep)
			}
			if err := visit(dm, append(path, m.Name())); err != nil {
				return err
			}
		}
		state[m.Name()] = visited
		out = append(out, m)
		return nil
	}

	for _, m := range mods {
		if err := visit(m, nil); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (a *App) buildHandler() http.Handler {
	h := web.Handler(func(c *web.Context) error {
		return a.router.Dispatch(c)
	})
	for i := len(a.middleware) - 1; i >= 0; i-- {
		h = a.middleware[i](h)
	}
	h = web.ErrorHandler(a.logger)(h)
	if a.telemetry != nil {
		h = a.telemetry.HTTPMiddleware()(h)
	}
	h = web.RequestID()(h)
	h = web.Recovery(a.logger)(h)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := web.NewContext(w, r,
			web.WithValidator(a.validator),
			web.WithRenderer(a.renderer),
		)
		if err := h(c); err != nil {
			attrs := []any{
				"error", err,
				"request_id", c.RequestID(),
				"method", r.Method,
				"path", r.URL.Path,
			}
			if traceID := observability.TraceID(c.Context()); traceID != "" {
				attrs = append(attrs, "trace_id", traceID)
			}
			a.logger.Error("request failed", attrs...)
		}
	})
}

// Handler returns the App HTTP handler. It is valid after Boot; before
// Configure it returns a 500 handler.
func (a *App) Handler() http.Handler {
	a.mu.Lock()
	h := a.handler
	a.mu.Unlock()
	if h != nil {
		return h
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":{"code":"internal","message":"app not configured"}}`))
	})
}

// Boot runs module boot hooks once. Concurrent callers share the result.
func (a *App) Boot(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	wait, owner, err := a.lm.BeginBoot()
	if err != nil {
		return err
	}
	if !owner {
		select {
		case <-wait:
			return a.lm.BootResult()
		case <-ctx.Done():
			return ctx.Err()
		}
	}

	err = a.bootModules(ctx)
	a.lm.FinishBoot(err)
	return err
}

func (a *App) bootModules(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	a.mu.Lock()
	a.booted = nil
	a.mu.Unlock()

	if err := a.pingDBs(ctx); err != nil {
		return err
	}

	for _, m := range a.modules {
		if err := ctx.Err(); err != nil {
			a.rollbackBoot()
			return err
		}
		if err := m.Boot(ctx); err != nil {
			a.rollbackBoot()
			return fmt.Errorf("module %q boot: %w", m.Name(), err)
		}
		a.mu.Lock()
		a.booted = append(a.booted, m)
		a.mu.Unlock()
	}
	if err := ctx.Err(); err != nil {
		a.rollbackBoot()
		return err
	}
	return nil
}

func (a *App) pingDBs(ctx context.Context) error {
	a.mu.Lock()
	dbs := make(map[string]*database.DB, len(a.dbs))
	for name, db := range a.dbs {
		dbs[name] = db
	}
	a.mu.Unlock()

	for name, db := range dbs {
		if err := db.Ping(ctx); err != nil {
			return fmt.Errorf("database %q ping: %w", name, err)
		}
	}
	return nil
}

func (a *App) rollbackBoot() {
	a.mu.Lock()
	booted := append([]*module.Module{}, a.booted...)
	a.booted = nil
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	for i := len(booted) - 1; i >= 0; i-- {
		if err := booted[i].Shutdown(ctx); err != nil {
			a.logger.Error("module rollback failed", "module", booted[i].Name(), "error", err)
		}
	}
}

// Shutdown closes the HTTP server and runs module shutdown hooks in reverse
// order. It is idempotent.
func (a *App) Shutdown(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	wait, owner, err := a.lm.BeginShutdown()
	if err != nil {
		return err
	}
	if !owner {
		if wait != nil {
			select {
			case <-wait:
				return a.lm.ShutdownResult()
			case <-ctx.Done():
				return ctx.Err()
			}
		}
		return a.lm.ShutdownResult()
	}

	err = a.shutdown(ctx)
	a.lm.FinishShutdown(err)
	return err
}

func (a *App) shutdown(ctx context.Context) error {
	a.mu.Lock()
	srv := a.server
	a.server = nil
	booted := append([]*module.Module{}, a.booted...)
	a.booted = nil
	bgCancel := a.bgCancel
	bgDone := a.bgDone
	a.bgCancel = nil
	a.bgDone = nil
	a.mu.Unlock()

	var errs []error
	if bgCancel != nil {
		bgCancel()
	}

	var srvErrCh chan error
	if srv != nil {
		srvErrCh = make(chan error, 1)
		go func() {
			err := srv.Shutdown(ctx)
			if err != nil {
				_ = srv.Close()
				err = fmt.Errorf("http server shutdown: %w", err)
			}
			srvErrCh <- err
		}()
	}

	bgStopped := true
	if bgDone != nil {
		select {
		case <-bgDone:
		case <-ctx.Done():
			bgStopped = false
			errs = append(errs, fmt.Errorf("background shutdown: %w", ctx.Err()))
		}
	}
	if srvErrCh != nil {
		if err := <-srvErrCh; err != nil {
			errs = append(errs, err)
		}
	}
	if !bgStopped {
		// Keep module and database resources alive while a background
		// component may still be using them.
		return errors.Join(errs...)
	}

	for i := len(booted) - 1; i >= 0; i-- {
		if err := booted[i].Shutdown(ctx); err != nil {
			errs = append(errs, fmt.Errorf("module %q shutdown: %w", booted[i].Name(), err))
		}
	}

	a.mu.Lock()
	dbs := make(map[string]*database.DB, len(a.dbs))
	for name, db := range a.dbs {
		dbs[name] = db
	}
	a.dbs = make(map[string]*database.DB)
	a.mu.Unlock()

	for _, db := range dbs {
		db.Close()
	}
	return errors.Join(errs...)
}

func newHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
}

// RunHTTP serves the App until ctx is canceled or the server fails.
func (a *App) RunHTTP(ctx context.Context, addr string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.lm.BeginRun(); err != nil {
		return err
	}
	handler := a.Handler()

	a.mu.Lock()
	if state := a.lm.State(); state != StateRunning {
		a.mu.Unlock()
		return fmt.Errorf("%w: run from %s", ErrInvalidState, state)
	}
	srv := newHTTPServer(addr, handler)
	bgEntries := append([]backgroundEntry(nil), a.backgrounds...)
	bgCtx, bgCancel := context.WithCancel(context.Background())
	bgDone := make(chan struct{})
	a.server = srv
	a.bgCancel = bgCancel
	a.bgDone = bgDone
	a.mu.Unlock()

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe()
	}()

	bgErrCh := make(chan error, 1)
	var bgWG sync.WaitGroup
	for _, bg := range bgEntries {
		bgWG.Add(1)
		go func(bg backgroundEntry) {
			defer bgWG.Done()
			if err := bg.run(bgCtx); err != nil && bgCtx.Err() == nil {
				select {
				case bgErrCh <- fmt.Errorf("background %q: %w", bg.name, err):
				default:
				}
			}
		}(bg)
	}
	go func() {
		bgWG.Wait()
		close(bgDone)
	}()

	shutdown := func() error {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer shutdownCancel()
		return a.Shutdown(shutdownCtx)
	}

	select {
	case <-ctx.Done():
		shutdownErr := shutdown()
		serveErr := <-errCh
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return errors.Join(shutdownErr, serveErr)
		}
		return shutdownErr

	case bgErr := <-bgErrCh:
		a.lm.Fail(bgErr)
		shutdownErr := shutdown()
		serveErr := <-errCh
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			return errors.Join(bgErr, shutdownErr, serveErr)
		}
		return errors.Join(bgErr, shutdownErr)

	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return shutdown()
		}
		a.lm.Fail(err)
		shutdownErr := shutdown()
		return errors.Join(err, shutdownErr)
	}
}
