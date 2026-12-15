package main

import (
	"errors"
	"net/http"

	"github.com/baibanser/modra/auth"
	"github.com/baibanser/modra/session"
	"github.com/baibanser/modra/validation"
	"github.com/baibanser/modra/view"
	"github.com/baibanser/modra/web"
)

const demoEmail = "admin@example.com"

type loginInput struct {
	Email    string `form:"email" json:"email" validate:"required,email"`
	Password string `form:"password" json:"password" validate:"required,min=6"`
}

type webHandler struct {
	hasher       *auth.PasswordHasher
	passwordHash string
}

func newWebHandler() *webHandler {
	hasher, _ := auth.NewPasswordHasher(4)
	hash, _ := hasher.Hash("secret")
	return &webHandler{hasher: hasher, passwordHash: hash}
}

func (h *webHandler) home(c *web.Context) error {
	return c.Redirect(http.StatusSeeOther, "/login")
}

func (h *webHandler) loginPage(c *web.Context) error {
	token, err := session.CSRFToken(c.Session())
	if err != nil {
		return err
	}
	return c.HTML(http.StatusOK, "login", view.Data{
		"Title":     "Sign in",
		"CSRFToken": token,
		"Fields":    map[string][]string{},
		"Error":     "",
		"Email":     "",
	})
}

func (h *webHandler) login(c *web.Context) error {
	if err := c.Request().ParseForm(); err != nil {
		return web.Errorf(http.StatusBadRequest, "invalid_form", "invalid form body")
	}
	in := loginInput{
		Email:    c.Request().FormValue("email"),
		Password: c.Request().FormValue("password"),
	}
	if err := c.Validate(&in); err != nil {
		return renderLogin(c, http.StatusUnprocessableEntity, "Please check the form.", validationFields(err))
	}
	passwordOK, err := h.hasher.Verify(h.passwordHash, in.Password)
	if err != nil {
		return err
	}
	if in.Email != demoEmail || !passwordOK {
		return renderLogin(c, http.StatusUnprocessableEntity, "Invalid email or password.", nil)
	}

	s := c.Session()
	if s == nil {
		return web.Errorf(http.StatusInternalServerError, "internal", "session not configured")
	}
	if err := s.Regenerate(c.Context()); err != nil {
		return err
	}
	s.Set("user", in.Email)
	return c.Redirect(http.StatusSeeOther, "/dashboard")
}

func (h *webHandler) dashboard(c *web.Context) error {
	s := c.Session()
	if s == nil {
		return c.Redirect(http.StatusSeeOther, "/login")
	}
	user, _ := s.Get("user").(string)
	if user == "" {
		return c.Redirect(http.StatusSeeOther, "/login")
	}
	token, err := session.CSRFToken(s)
	if err != nil {
		return err
	}
	return c.HTML(http.StatusOK, "dashboard", view.Data{
		"Title":     "Dashboard",
		"User":      user,
		"CSRFToken": token,
	})
}

func (h *webHandler) logout(c *web.Context) error {
	if s := c.Session(); s != nil {
		if err := s.Destroy(c.Context()); err != nil {
			return err
		}
	}
	return c.Redirect(http.StatusSeeOther, "/login")
}

func renderLogin(c *web.Context, status int, message string, fields map[string][]string) error {
	token, err := session.CSRFToken(c.Session())
	if err != nil {
		return err
	}
	if fields == nil {
		fields = map[string][]string{}
	}
	return c.HTML(status, "login", view.Data{
		"Title":     "Sign in",
		"CSRFToken": token,
		"Error":     message,
		"Fields":    fields,
		"Email":     c.Request().FormValue("email"),
	})
}

func validationFields(err error) map[string][]string {
	var verrs *validation.Errors
	if errors.As(err, &verrs) {
		return verrs.Fields
	}
	return nil
}
