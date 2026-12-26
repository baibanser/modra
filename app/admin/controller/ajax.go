package controller

import (
	"html"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/database"
)

// AjaxController 提供清除缓存、分类/地区联动、文件图标等辅助接口。
type AjaxController struct {
	db     *database.DB
	menu   *service.MenuService
	cfgSvc *service.ConfigService
}

// NewAjaxController 构造辅助接口控制器。
func NewAjaxController(db *database.DB, menu *service.MenuService, cfgSvc *service.ConfigService) *AjaxController {
	return &AjaxController{db: db, menu: menu, cfgSvc: cfgSvc}
}

// WipeCache POST /ajax/wipecache 清除配置/菜单缓存；type=browser 由前端自行刷新。
func (ctl *AjaxController) WipeCache(c *risego.Context) error {
	var req struct {
		Type string `json:"type"`
	}
	_ = c.Bind(&req)
	typ := strings.ToLower(strings.TrimSpace(req.Type))
	if typ == "" {
		typ = "all"
	}
	ctx := c.Request().Context()
	if typ != "browser" {
		ctl.cfgSvc.Invalidate(ctx)
		ctl.menu.Invalidate(ctx)
	}
	service.SetOperationTitle(c, "清除缓存")
	return response.Success(c, "", map[string]any{"type": typ})
}

// Category GET /ajax/category?type=&pid= 分类联动（返回 [{value,name}]）。
func (ctl *AjaxController) Category(c *risego.Context) error {
	pid := c.QueryInt64("pid", 0)
	typ := strings.TrimSpace(c.Query("type"))
	args := []any{pid}
	q := `SELECT "id",COALESCE("name",'') FROM "category" WHERE "pid"=$1`
	if typ != "" {
		args = append(args, typ)
		q += ` AND "type"=$2`
	}
	q += ` ORDER BY "weigh" DESC, "id" ASC`
	rows, err := ctl.db.Query(c.Request().Context(), q, args...)
	if err != nil {
		return response.Error(c, dberr.Wrap(err, "查询分类联动失败"))
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return response.Error(c, dberr.Wrap(err, "读取分类联动失败"))
		}
		out = append(out, map[string]any{"value": id, "name": name})
	}
	if err := rows.Err(); err != nil {
		return response.Error(c, dberr.Wrap(err, "读取分类联动失败"))
	}
	return response.Success(c, "", out)
}

// Area GET /ajax/area?province=&city= 省市区联动（数据来自 area 表，未导入时返回空数组）。
func (ctl *AjaxController) Area(c *risego.Context) error {
	province := strings.TrimSpace(c.Query("province"))
	city := strings.TrimSpace(c.Query("city"))
	var pid int64
	switch {
	case province == "":
		pid = 0
	case city == "":
		v, err := strconv.ParseInt(province, 10, 64)
		if err != nil {
			return response.Success(c, "", []any{})
		}
		pid = v
	default:
		v, err := strconv.ParseInt(city, 10, 64)
		if err != nil {
			return response.Success(c, "", []any{})
		}
		pid = v
	}
	rows, err := ctl.db.Query(c.Request().Context(), `SELECT "id",COALESCE("name",'') FROM "area" WHERE "pid"=$1 ORDER BY "id" ASC`, pid)
	if err != nil {
		return response.Error(c, dberr.Wrap(err, "查询地区失败"))
	}
	defer rows.Close()
	out := make([]map[string]any, 0)
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return response.Error(c, dberr.Wrap(err, "读取地区失败"))
		}
		out = append(out, map[string]any{"value": id, "name": name})
	}
	if err := rows.Err(); err != nil {
		return response.Error(c, dberr.Wrap(err, "读取地区失败"))
	}
	return response.Success(c, "", out)
}

// Icon GET /ajax/icon?suffix=png 按扩展名生成轻量 SVG 文件图标。
func (ctl *AjaxController) Icon(c *risego.Context) error {
	ext := strings.ToLower(strings.TrimPrefix(strings.TrimSpace(c.Query("suffix")), "."))
	var b strings.Builder
	for _, r := range ext {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		}
		if b.Len() >= 8 {
			break
		}
	}
	label := strings.ToUpper(b.String())
	if label == "" {
		label = "FILE"
	}
	svg := `<svg xmlns="http://www.w3.org/2000/svg" width="64" height="64" viewBox="0 0 64 64">` +
		`<rect x="4" y="4" width="56" height="56" rx="6" fill="#f4f6f9" stroke="#c8d0da"/>` +
		`<text x="32" y="38" text-anchor="middle" font-family="Arial, sans-serif" font-size="14" font-weight="700" fill="#5a6b82">` +
		html.EscapeString(label) + `</text></svg>`
	c.Response().Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	c.Response().Header().Set("Cache-Control", "public, max-age=3600")
	c.Response().SetBody([]byte(svg))
	return nil
}

// IconList POST /ajax/iconlist 静态扩展名→图标映射。
func (ctl *AjaxController) IconList(c *risego.Context) error {
	return response.Success(c, "", map[string]any{
		"image": "fa-file-image-o", "file": "fa-file-o", "zip": "fa-file-archive-o",
		"video": "fa-file-video-o", "audio": "fa-file-audio-o", "document": "fa-file-text-o",
	})
}
