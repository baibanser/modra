package controller

import (
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/index/service"
	"github.com/baibanser/risego/v2"
)

// CMSController 渲染 CMS 前台伪静态页面。
type CMSController struct {
	svc *service.CMSService
}

// NewCMSController 构造前台 CMS 控制器。
func NewCMSController(svc *service.CMSService) *CMSController {
	return &CMSController{svc: svc}
}

func noCacheHeaders(c *risego.Context) {
	c.Response().Header().Set("Cache-Control", "no-cache")
}

// Home GET / 与 /index.html 首页。
func (ctl *CMSController) Home(c *risego.Context) error {
	v, err := ctl.svc.Home(c.Request().Context())
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/home", v)
}

// OldIndex GET /index 兼容旧占位入口，301 到首页。
func (ctl *CMSController) OldIndex(c *risego.Context) error {
	return c.Redirect("/", http.StatusMovedPermanently)
}

// Channel GET /c/{slug}.html 栏目页。
func (ctl *CMSController) Channel(c *risego.Context) error {
	slug, ok := cms.StripHTMLSuffix(c.Param("file"))
	if !ok || strings.TrimSpace(slug) == "" {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Channel(c.Request().Context(), slug, 1)
	if err != nil {
		return ctl.fail(c, err)
	}
	if v.RedirectURL != "" {
		return redirectTo(c, v.RedirectURL, http.StatusFound)
	}
	noCacheHeaders(c)
	return c.View("cms/channel", v)
}

// ChannelPage GET /c/{slug}/{page}.html 栏目分页。
func (ctl *CMSController) ChannelPage(c *risego.Context) error {
	slug := strings.TrimSpace(c.Param("slug"))
	page, ok := parsePageFile(c.Param("page"))
	if slug == "" || !ok {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Channel(c.Request().Context(), slug, page)
	if err != nil {
		return ctl.fail(c, err)
	}
	if v.RedirectURL != "" {
		return redirectTo(c, v.RedirectURL, http.StatusFound)
	}
	noCacheHeaders(c)
	return c.View("cms/channel", v)
}

// Article GET /article/{id}.html 内容详情。
func (ctl *CMSController) Article(c *risego.Context) error {
	body, ok := cms.StripHTMLSuffix(c.Param("file"))
	if !ok {
		return ctl.notFound(c)
	}
	id, err := strconv.ParseInt(strings.TrimSpace(body), 10, 64)
	if err != nil || id <= 0 {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Archive(c.Request().Context(), id)
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/archive", v)
}

// Tag GET /tag/{name}.html 标签列表。
func (ctl *CMSController) Tag(c *risego.Context) error {
	name, ok := cms.StripHTMLSuffix(c.Param("file"))
	if !ok || strings.TrimSpace(name) == "" {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Tag(c.Request().Context(), name, 1)
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/tag", v)
}

// TagPage GET /tag/{name}/{page}.html 标签分页。
func (ctl *CMSController) TagPage(c *risego.Context) error {
	name := strings.TrimSpace(c.Param("name"))
	page, ok := parsePageFile(c.Param("page"))
	if name == "" || !ok {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Tag(c.Request().Context(), name, page)
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/tag", v)
}

// Search GET /search.html 站内搜索。
func (ctl *CMSController) Search(c *risego.Context) error {
	page := c.QueryInt("page", 1)
	if page < 1 {
		page = 1
	}
	v, err := ctl.svc.Search(c.Request().Context(), c.Query("q"), page)
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/search", v)
}

// Page GET /page/{slug}.html 单页详情。
func (ctl *CMSController) Page(c *risego.Context) error {
	slug, ok := cms.StripHTMLSuffix(c.Param("file"))
	if !ok || strings.TrimSpace(slug) == "" {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Page(c.Request().Context(), slug)
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/page", v)
}

// Special GET /special/{slug}.html 专题详情。
func (ctl *CMSController) Special(c *risego.Context) error {
	slug, ok := cms.StripHTMLSuffix(c.Param("file"))
	if !ok || strings.TrimSpace(slug) == "" {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Special(c.Request().Context(), slug, 1)
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/special", v)
}

// SpecialPage GET /special/{slug}/{page}.html 专题分页。
func (ctl *CMSController) SpecialPage(c *risego.Context) error {
	slug := strings.TrimSpace(c.Param("slug"))
	page, ok := parsePageFile(c.Param("page"))
	if slug == "" || !ok {
		return ctl.notFound(c)
	}
	v, err := ctl.svc.Special(c.Request().Context(), slug, page)
	if err != nil {
		return ctl.fail(c, err)
	}
	noCacheHeaders(c)
	return c.View("cms/special", v)
}

// NotFoundHandler 处理未匹配的页面路径（可选注册兜底；当前由 ServeMux 404 接管）。
func (ctl *CMSController) NotFoundHandler(c *risego.Context) error {
	return ctl.notFound(c)
}

func parsePageFile(file string) (int, bool) {
	body, ok := cms.StripHTMLSuffix(file)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(body))
	if err != nil || n <= 0 {
		return 0, false
	}
	return n, true
}

func (ctl *CMSController) notFound(c *risego.Context) error {
	v := ctl.svc.NotFound(c.Request().Context(), "")
	return renderStatus(c, http.StatusNotFound, "cms/404", v)
}

func (ctl *CMSController) fail(c *risego.Context, err error) error {
	if service.IsNotFound(err) {
		return ctl.notFound(c)
	}
	if logger := c.Logger(); logger != nil {
		logger.Error("CMS 前台页面渲染失败", "err", err, "path", c.Request().URL.Path)
	}
	v := ctl.svc.NotFound(c.Request().Context(), "系统繁忙，请稍后重试")
	v.Heading = "系统繁忙"
	return renderStatus(c, http.StatusInternalServerError, "cms/404", v)
}

// renderStatus 使用全局 view 渲染模板并按指定状态码直写响应（用于 404/500 HTML 页面）。
func renderStatus(c *risego.Context, status int, name string, data any) error {
	vm := c.App().ViewManager()
	if vm == nil {
		return c.JSON(map[string]any{"error": http.StatusText(status)})
	}
	var sb strings.Builder
	if err := vm.Render(&sb, name, data); err != nil {
		return err
	}
	body := sb.String()
	c.ServeHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(status)
		if status != http.StatusNoContent {
			_, _ = io.WriteString(w, body)
		}
	}))
	return nil
}

func redirectTo(c *risego.Context, target string, status int) error {
	c.ServeHTTP(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Location", target)
		w.Header().Set("Cache-Control", "no-cache")
		w.WriteHeader(status)
	}))
	return nil
}
