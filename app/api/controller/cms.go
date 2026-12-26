package controller

import (
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/api/service"
	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/errs"
)

// CMSController 提供 CMS 公开只读接口（/api/v1/cms/*）。
type CMSController struct {
	cms *service.CMSService
}

// NewCMSController 构造 CMS 接口控制器。
func NewCMSController(svc *service.CMSService) *CMSController {
	return &CMSController{cms: svc}
}

// Site GET /api/v1/cms/site 站点公开信息。
func (ctl *CMSController) Site(c *risego.Context) error {
	return c.Success("获取成功", ctl.cms.Site(c.Request().Context()))
}

// Channels GET /api/v1/cms/channels 可见栏目树；flat=1 返回扁平列表。
func (ctl *CMSController) Channels(c *risego.Context) error {
	tree, err := ctl.cms.Channels(c.Request().Context())
	if err != nil {
		return err
	}
	if isTruthy(c.Query("flat")) {
		flat := make([]*cms.FrontChannel, 0)
		var walk func(nodes []*cms.FrontChannel)
		walk = func(nodes []*cms.FrontChannel) {
			for _, n := range nodes {
				cp := *n
				cp.Children = nil
				flat = append(flat, &cp)
				walk(n.Children)
			}
		}
		walk(tree)
		return c.Success("获取成功", flat)
	}
	return c.Success("获取成功", tree)
}

// Channel GET /api/v1/cms/channels/{slug} 栏目详情。
func (ctl *CMSController) Channel(c *risego.Context) error {
	slug := strings.TrimSpace(c.Param("slug"))
	if slug == "" {
		return errs.ErrNotFound
	}
	ch, err := ctl.cms.Channel(c.Request().Context(), slug)
	if err != nil {
		return err
	}
	return c.Success("获取成功", ch)
}

func cmsQuery(c *risego.Context) cms.FrontArchiveQuery {
	page := c.QueryInt("page", 1)
	if page <= 0 {
		page = 1
	}
	limit := c.QueryInt("limit", 10)
	return cms.FrontArchiveQuery{
		Page:            page,
		Limit:           limit,
		ChannelSlug:     strings.TrimSpace(c.Query("channel")),
		Tag:             strings.TrimSpace(c.Query("tag")),
		SpecialSlug:     strings.TrimSpace(c.Query("special")),
		Keyword:         strings.TrimSpace(c.Query("q")),
		Sort:            strings.TrimSpace(c.Query("sort")),
		Order:           strings.TrimSpace(c.Query("order")),
		IncludeChildren: isTruthy(c.Query("children")),
	}
}

func isTruthy(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// Archives GET /api/v1/cms/archives 公开内容列表。
func (ctl *CMSController) Archives(c *risego.Context) error {
	res, err := ctl.cms.Archives(c.Request().Context(), cmsQuery(c))
	if err != nil {
		return err
	}
	return c.Success("获取成功", res)
}

// Archive GET /api/v1/cms/archives/{id} 公开内容详情。
func (ctl *CMSController) Archive(c *risego.Context) error {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		return errs.ErrNotFound
	}
	res, err := ctl.cms.Archive(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return c.Success("获取成功", res)
}

// Tags GET /api/v1/cms/tags 公开标签列表。
func (ctl *CMSController) Tags(c *risego.Context) error {
	rows, err := ctl.cms.Tags(c.Request().Context(), c.Query("q"), c.QueryInt("limit", 20))
	if err != nil {
		return err
	}
	return c.Success("获取成功", rows)
}

// Search GET /api/v1/cms/search 搜索内容。
func (ctl *CMSController) Search(c *risego.Context) error {
	q := cmsQuery(c)
	if q.Keyword == "" {
		return c.Success("获取成功", &cms.FrontArchivePage{Total: 0, Page: q.Page, Limit: q.Limit, Rows: []cms.FrontArchiveCard{}})
	}
	res, err := ctl.cms.Search(c.Request().Context(), q)
	if err != nil {
		return err
	}
	return c.Success("获取成功", res)
}

// Pages GET /api/v1/cms/pages 可见单页列表。
func (ctl *CMSController) Pages(c *risego.Context) error {
	rows, err := ctl.cms.Pages(c.Request().Context())
	if err != nil {
		return err
	}
	return c.Success("获取成功", rows)
}

// Page GET /api/v1/cms/pages/{slug} 单页详情。
func (ctl *CMSController) Page(c *risego.Context) error {
	slug := strings.TrimSpace(c.Param("slug"))
	if slug == "" {
		return errs.ErrNotFound
	}
	res, err := ctl.cms.Page(c.Request().Context(), slug)
	if err != nil {
		return err
	}
	return c.Success("获取成功", res)
}

// Specials GET /api/v1/cms/specials 可见专题列表。
func (ctl *CMSController) Specials(c *risego.Context) error {
	rows, err := ctl.cms.Specials(c.Request().Context(), c.QueryInt("limit", 50))
	if err != nil {
		return err
	}
	return c.Success("获取成功", rows)
}

// Special GET /api/v1/cms/specials/{slug} 专题详情。
func (ctl *CMSController) Special(c *risego.Context) error {
	slug := strings.TrimSpace(c.Param("slug"))
	if slug == "" {
		return errs.ErrNotFound
	}
	res, err := ctl.cms.Special(c.Request().Context(), slug)
	if err != nil {
		return err
	}
	return c.Success("获取成功", res)
}

// Blocks GET /api/v1/cms/blocks 可见区块列表（时间窗内）。
func (ctl *CMSController) Blocks(c *risego.Context) error {
	rows, err := ctl.cms.Blocks(c.Request().Context(), c.Query("type"), c.Query("name"), c.QueryInt("limit", 50))
	if err != nil {
		return err
	}
	return c.Success("获取成功", rows)
}
