// Package controller 提供前台占位页面（P0 仅验证模板渲染链路）。
package controller

import "github.com/baibanser/risego/v2"

// Index 渲染 /index 占位页。
func Index(c *risego.Context) error {
	return c.View("index/index", map[string]any{"Title": "Modra"})
}
