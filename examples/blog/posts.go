package main

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/modra-framework/modra/database"
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/orm"
	"github.com/modra-framework/modra/routing"
	"github.com/modra-framework/modra/web"
)

type Post struct {
	ID        int64     `db:"id" json:"id"`
	Title     string    `db:"title" json:"title"`
	Body      string    `db:"body" json:"body"`
	Published bool      `db:"published" json:"published"`
	CreatedAt time.Time `db:"created_at" json:"created_at" orm:"createdAt"`
}

func (*Post) TableName() string { return "posts" }

type blogHandler struct {
	posts *orm.Model[Post]
}

type postInput struct {
	Title     string `json:"title"`
	Body      string `json:"body"`
	Published bool   `json:"published"`
}

func newModule(db *database.DB) *module.Module {
	h := &blogHandler{posts: orm.NewModel[Post](db)}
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

	result, err := h.posts.Query().
		OrderBy("id", database.Desc).
		Paginate(c.Context(), page, size)
	if err != nil {
		return err
	}
	return c.JSON(http.StatusOK, result)
}

func (h *blogHandler) show(c *web.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	post, err := h.posts.Query().FindByID(c.Context(), id)
	if err != nil {
		return mapNotFound(err)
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
	post := Post{Title: in.Title, Body: in.Body, Published: in.Published}
	if err := h.posts.Create(c.Context(), &post); err != nil {
		return err
	}
	return c.JSON(http.StatusCreated, map[string]any{"id": post.ID})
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
	post := Post{ID: id, Title: in.Title, Body: in.Body, Published: in.Published}
	if err := h.posts.Save(c.Context(), &post); err != nil {
		return mapNotFound(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func (h *blogHandler) delete(c *web.Context) error {
	id, err := pathID(c)
	if err != nil {
		return err
	}
	if err := h.posts.Delete(c.Context(), id); err != nil {
		return mapNotFound(err)
	}
	return c.NoContent(http.StatusNoContent)
}

func mapNotFound(err error) error {
	if errors.Is(err, database.ErrNoRows) {
		return web.ErrNotFound
	}
	return err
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
