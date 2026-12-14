package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modra-framework/modra"
	"github.com/modra-framework/modra/config"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/testkit"
)

func setupMulti(t *testing.T) *modra.App {
	t.Helper()

	db := testkit.NewDB(t)
	ctx := context.Background()

	adminMod := newAdminModule(db)
	apiMod := newAPIModule(db)

	sources := append(adminMod.MigrationSources(), apiMod.MigrationSources()...)
	if err := migration.NewRunner(db).Up(ctx, sources...); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	return testkit.NewApp(
		t,
		testkit.WithModules(adminMod, apiMod),
		testkit.WithConfig(config.New(multiConfigData())),
		testkit.WithAppOptions(modra.DB("", db)),
	)
}

func multiConfigData() map[string]any {
	return map[string]any{
		"modules": map[string]any{
			"admin": map[string]any{
				"module": map[string]any{"page_size": 10},
			},
			"api": map[string]any{
				"module": map[string]any{"version": "v1"},
			},
		},
	}
}

func requestJSON(t *testing.T, app *modra.App, method, path string) (*http.Response, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec.Result(), rec.Body.String()
}

func TestMultiModules(t *testing.T) {
	app := setupMulti(t)

	adminResp, adminBody := requestJSON(t, app, http.MethodGet, "/admin/users")
	if adminResp.StatusCode != http.StatusOK {
		t.Fatalf("admin status = %d, body = %s", adminResp.StatusCode, adminBody)
	}
	if got := adminResp.Header.Get("X-Module"); got != "admin" {
		t.Fatalf("X-Module = %q, want admin", got)
	}
	if !strings.Contains(adminBody, `"page_size":10`) || !strings.Contains(adminBody, `"module":"admin"`) {
		t.Fatalf("admin body = %s", adminBody)
	}

	apiResp, apiBody := requestJSON(t, app, http.MethodGet, "/api/ping")
	if apiResp.StatusCode != http.StatusOK {
		t.Fatalf("api status = %d, body = %s", apiResp.StatusCode, apiBody)
	}
	if got := apiResp.Header.Get("X-Module"); got != "api" {
		t.Fatalf("X-Module = %q, want api", got)
	}
	if !strings.Contains(apiBody, `"version":"v1"`) || !strings.Contains(apiBody, `"module":"api"`) {
		t.Fatalf("api body = %s", apiBody)
	}

	for _, path := range []string{"/api/users", "/admin/ping"} {
		crossResp, crossBody := requestJSON(t, app, http.MethodGet, path)
		if crossResp.StatusCode != http.StatusNotFound {
			t.Fatalf("%s status = %d, want 404 (body %s)", path, crossResp.StatusCode, crossBody)
		}
	}
}

func TestMultiMigrations(t *testing.T) {
	db := testkit.NewDB(t)
	adminMod := newAdminModule(db)
	apiMod := newAPIModule(db)
	sources := append(adminMod.MigrationSources(), apiMod.MigrationSources()...)

	runner := migration.NewRunner(db)
	if err := runner.Up(context.Background(), sources...); err != nil {
		t.Fatalf("Up: %v", err)
	}

	var count int64
	if err := db.QueryRow(context.Background(), `select count(*) from admin_users`).Scan(&count); err != nil {
		t.Fatalf("admin_users: %v", err)
	}
	if err := db.QueryRow(context.Background(), `select count(*) from api_tokens`).Scan(&count); err != nil {
		t.Fatalf("api_tokens: %v", err)
	}

	statuses, err := runner.Status(context.Background(), sources...)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range statuses {
		if !st.Applied {
			t.Fatalf("status = %#v, want applied", st)
		}
	}
}

func TestConfigBlacklist(t *testing.T) {
	app := modra.New(
		modra.Modules(newAdminModule(nil)),
		modra.Config(config.New(map[string]any{
			"modules": map[string]any{
				"admin": map[string]any{
					"database": map[string]any{"dsn": "x"},
				},
			},
		})),
	)
	err := app.Configure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "not allowed") {
		t.Fatalf("Configure error = %v, want not allowed", err)
	}
}

func TestConfigUnknownField(t *testing.T) {
	app := modra.New(
		modra.Modules(newAdminModule(nil)),
		modra.Config(config.New(map[string]any{
			"modules": map[string]any{
				"admin": map[string]any{
					"module": map[string]any{"page_size": 10, "unknown": true},
				},
			},
		})),
	)
	err := app.Configure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("Configure error = %v, want unknown field", err)
	}
}
