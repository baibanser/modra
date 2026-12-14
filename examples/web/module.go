package main

import (
	"github.com/modra-framework/modra/module"
	"github.com/modra-framework/modra/routing"
)

func newModule() *module.Module {
	h := &webHandler{}
	return module.New("web",
		module.Prefix(""),
		module.Routes(func(r *routing.Router) {
			r.Get("/", h.home).Name("home")
			r.Get("/login", h.loginPage).Name("login")
			r.Post("/login", h.login).Name("login.post")
			r.Get("/dashboard", h.dashboard).Name("dashboard")
			r.Post("/logout", h.logout).Name("logout")
		}),
	)
}
