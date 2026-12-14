package main

import (
	"net/http"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/database/migration"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

type adminConfig struct {
	PageSize int `json:"page_size"`
}

type adminHandler struct {
	db  *database.DB
	cfg *adminConfig
}

type adminUser struct {
	ID   int64  `db:"id" json:"id"`
	Name string `db:"name" json:"name"`
}

func newAdminModule(db *database.DB) *module.Module {
	h := &adminHandler{db: db, cfg: &adminConfig{}}
	return module.New("admin",
		module.Prefix("/admin"),
		module.Config(h.cfg),
		module.Migrations(migration.Source{
			Module: "admin",
			Migrations: []migration.Migration{
				{
					Name: "001_create_admin_users",
					Up:   `create table admin_users (id bigserial primary key, name text not null)`,
					Down: `drop table admin_users`,
				},
			},
		}),
		module.Middleware(moduleTagMiddleware("admin")),
		module.Routes(func(r *routing.Router) {
			r.Get("/users", h.list).Name("users.index")
		}),
	)
}

func (h *adminHandler) list(c *web.Context) error {
	users := make([]adminUser, 0)
	if err := h.db.Table("admin_users").
		Select("id", "name").
		OrderBy("id", database.Asc).
		Scan(c.Context(), &users); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, map[string]any{
		"module":    "admin",
		"page_size": h.cfg.PageSize,
		"total":     len(users),
		"items":     users,
	})
}

func moduleTagMiddleware(tag string) web.Middleware {
	return func(next web.Handler) web.Handler {
		return func(c *web.Context) error {
			c.SetHeader("X-Module", tag)
			return next(c)
		}
	}
}
