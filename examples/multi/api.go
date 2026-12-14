package main

import (
	"net/http"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

type apiConfig struct {
	Version string `json:"version"`
}

type apiHandler struct {
	db  *database.DB
	cfg *apiConfig
}

type apiToken struct {
	ID    int64  `db:"id" json:"id"`
	Token string `db:"token" json:"token"`
}

func newAPIModule(db *database.DB) *module.Module {
	h := &apiHandler{db: db, cfg: &apiConfig{}}
	return module.New("api",
		module.Prefix("/api"),
		module.Config(h.cfg),
		module.Migrations(migration.Source{
			Module: "api",
			Migrations: []migration.Migration{
				{
					Name: "001_create_api_tokens",
					Up:   `create table api_tokens (id bigserial primary key, token text not null)`,
					Down: `drop table api_tokens`,
				},
			},
		}),
		module.Middleware(moduleTagMiddleware("api")),
		module.Routes(func(r *routing.Router) {
			r.Get("/ping", h.ping).Name("ping")
			r.Get("/tokens", h.list).Name("tokens.index")
		}),
	)
}

func (h *apiHandler) ping(c *web.Context) error {
	return c.JSON(http.StatusOK, map[string]any{
		"module":  "api",
		"version": h.cfg.Version,
	})
}

func (h *apiHandler) list(c *web.Context) error {
	tokens := make([]apiToken, 0)
	if err := h.db.Table("api_tokens").
		Select("id", "token").
		OrderBy("id", database.Asc).
		Scan(c.Context(), &tokens); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"module":  "api",
		"version": h.cfg.Version,
		"total":   len(tokens),
		"items":   tokens,
	})
}
