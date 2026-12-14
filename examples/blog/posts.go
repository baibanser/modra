package main

import (
	"net/http"
	"strconv"
	"time"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

type Post struct {
	ID        int64     `db:"id" json:"id"`
	Title     string    `db:"title" json:"title"`
	Body      string    `db:"body" json:"body"`
	Published bool      `db:"published" json:"published"`
	CreatedAt time.Time `db:"created_at" json:"created_at"`
}

type blogHandler struct {
	db *database.DB
}

type postInput struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Published bool   `json:"published"`
}

type postPage struct {
	Items []Post `json:"items"`
	Page  int    `json:"page"`
	Size  int    `json:"size"`
	Pages int    `json:"pages"`
	Total int64  `json:"total"`
}

func newModule(db *database.DB) *module.Module {
	h := &blogHandler{db: db}
	return module.New("blog",
		module.Prefix(""),
		module.Migrations(blogMigrationSource()),
		module.Routes(func(r *routing.Router) {
			r.Get("/posts", h.list).Name("posts.index")
			r.Get("/posts/{id}", h.show).Name("posts.show")
			r.Post("/posts", h.create).Name("posts.create")
			r.Put("/posts/{id}", h.update).Name("posts.update")
			r.Delete("/posts/{id}", h.delete).Name("posts.delete")
		}),
	)
}

func (h *blogHandler) list(c *web.Context) error {
	page, err := queryInt(c, "page", 1)
	if err != nil {
		return err
	}
	size, err := queryInt(c, "size", 20)
	if err != nil {
		return err
	}
	if size > 100 {
		size = 100
	}

	posts := make([]Post, 0)
	meta, err := h.db.Table("posts").
		Select("id", "title", "body", "published", "created_at").
		OrderBy("id", database.Desc).
		Paginate(c.Context(), page, size, &posts)
	if err != nil {
		return err
	}

	return c.JSON(http.StatusOK, postPage{
		Items: posts,
		Page:  meta.Page,
		Size:  meta.Size,
		Pages: meta.Pages,
		Total: meta.Total,
	})
}

func (h *blogHandler) show(c *web.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var post Post
	if err := h.db.Table("posts").
		Select("id", "title", "body", "published", "created_at").
		FindByID(c.Context(), id, &post); err != nil {
		return err
	}
	return c.JSON(http.StatusOK, post)
}

func (h *blogHandler) create(c *web.Context) error {
	var in postInput
	if err := c.BindJSON(&in); err != nil {
		return err
	}
	if err := validatePost(in); err != nil {
		return err
	}
	id, err := h.db.Table("posts").InsertGetID(c.Context(), map[string]any{
		"title":     in.Title,
		"body":      in.Body,
		"published": in.Published,
	})
	if err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]any{"id": id})
}

func (h *blogHandler) update(c *web.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	var in postInput
	if err := c.BindJSON(&in); err != nil {
		return err
	}
	if err := validatePost(in); err != nil {
		return err
	}
	tag, err := h.db.Table("posts").WhereEq("id", id).Update(c.Context(), map[string]any{
		"title":     in.Title,
		"body":      in.Body,
		"published": in.Published,
	})
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return web.ErrNotFound
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *blogHandler) delete(c *web.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	tag, err := h.db.Table("posts").WhereEq("id", id).Delete(c.Context())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return web.ErrNotFound
	}
	return c.NoContent(http.StatusNoContent)
}

func validatePost(in postInput) error {
	if in.Title == "" {
		return web.Errorf(http.StatusUnprocessableEntity, "validation_failed", "title is required")
	}
	if in.Body == "" {
		return web.Errorf(http.StatusUnprocessableEntity, "validation_failed", "body is required")
	}
	return nil
}

func pathID(c *web.Context) (int64, error) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		return 0, web.Errorf(http.StatusBadRequest, "invalid_id", "invalid post id")
	}
	return id, nil
}

func queryInt(c *web.Context, name string, fallback int) (int, error) {
	raw := c.Query(name)
	if raw == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 1 {
		return 0, web.Errorf(http.StatusBadRequest, "invalid_pagination", "invalid %s", name)
	}
	return n, nil
}
