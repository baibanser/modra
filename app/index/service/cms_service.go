package service

import (
	"context"
	"errors"
	"html/template"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// CMSService 组装 CMS 前台 SSR 页面 ViewModel。
type CMSService struct {
	front *cms.Service
}

// NewCMSService 构造前台页面服务。
func NewCMSService(db *database.DB) *CMSService {
	return &CMSService{front: cms.New(db, nil)}
}

// Meta 是页面 SEO meta。
type Meta struct {
	Title       string
	Keywords    string
	Description string
	Canonical   string
}

// NavItem 是顶部导航项。
type NavItem struct {
	Name     string
	URL      string
	NewTab   bool
	Active   bool
	Children []NavItem
}

// BaseView 是全部页面的公共布局数据。
type BaseView struct {
	Site        cms.PublicSite
	Meta        Meta
	Nav         []NavItem
	CurrentPath string
	Year        int
	HasDBData   bool
}

// PageLink 是分页链接项（Ellipsis 为真时仅显示省略号）。
type PageLink struct {
	Page     int
	URL      string
	Label    string
	Current  bool
	Ellipsis bool
}

// Pagination 是伪静态分页视图数据。
type Pagination struct {
	Pages      []PageLink
	PrevURL    string
	NextURL    string
	HasPrev    bool
	HasNext    bool
	Current    int
	TotalPages int
	Total      int64
}

// BlockView 是前台区块视图（ContentSafe 为清洗后的安全 HTML）。
type BlockView struct {
	cms.FrontBlock
	ContentSafe template.HTML
}

// HomeView 是首页视图。
type HomeView struct {
	BaseView
	Archives []cms.FrontArchiveCard
	Blocks   map[string][]BlockView
}

// ChannelView 是栏目页视图（列表/频道封面/单页占位/外链跳转）。
type ChannelView struct {
	BaseView
	Channel         *cms.FrontChannel
	Archives        []cms.FrontArchiveCard
	Pagination      Pagination
	Notice          string
	RedirectURL     string
	Page            *cms.FrontPage
	PageContentSafe template.HTML
	Blocks          map[string][]BlockView
}

// ArchiveView 是内容详情页视图。
type ArchiveView struct {
	BaseView
	Archive     *cms.FrontArchiveDetail
	ContentSafe template.HTML
	Blocks      map[string][]BlockView
}

// PageView 是单页详情视图。
type PageView struct {
	BaseView
	Page        *cms.FrontPage
	ContentSafe template.HTML
	Blocks      map[string][]BlockView
}

// SpecialView 是专题详情视图。
type SpecialView struct {
	BaseView
	Special    *cms.FrontSpecial
	Archives   []cms.FrontArchiveCard
	Pagination Pagination
	Blocks     map[string][]BlockView
}

// TagView 是标签列表页视图。
type TagView struct {
	BaseView
	TagName    string
	Archives   []cms.FrontArchiveCard
	Pagination Pagination
}

// SearchView 是搜索页视图。
type SearchView struct {
	BaseView
	Keyword    string
	Total      int64
	Archives   []cms.FrontArchiveCard
	Pagination Pagination
}

// NotFoundView 是 404/错误页视图。
type NotFoundView struct {
	BaseView
	Heading string
	Message string
}

func (s *CMSService) baseView(ctx context.Context, meta Meta, currentPath string) BaseView {
	site := s.front.PublicSiteInfo(ctx)
	base := BaseView{Site: site, Meta: meta, CurrentPath: currentPath, Year: time.Now().Year()}
	tree, err := s.front.PublicChannelTree(ctx)
	if err != nil {
		return base
	}
	base.HasDBData = true
	base.Nav = buildNav(tree, currentPath)
	return base
}

func buildNav(nodes []*cms.FrontChannel, currentPath string) []NavItem {
	out := make([]NavItem, 0, len(nodes))
	for _, n := range nodes {
		if n.IsNav != 1 {
			continue
		}
		item := NavItem{Name: n.Name, URL: n.URL, NewTab: n.IsNewTab == 1, Active: currentPath == n.URL}
		for _, child := range n.Children {
			if child.IsNav != 1 {
				continue
			}
			item.Children = append(item.Children, NavItem{
				Name: child.Name, URL: child.URL, NewTab: child.IsNewTab == 1, Active: currentPath == child.URL,
			})
		}
		out = append(out, item)
	}
	return out
}

func metaTitle(title, sitename string) string {
	title = strings.TrimSpace(title)
	sitename = strings.TrimSpace(sitename)
	switch {
	case title == "" && sitename == "":
		return "CMS"
	case title == "":
		return sitename
	case sitename == "":
		return title
	default:
		return title + " - " + sitename
	}
}

func (s *CMSService) siteSitename(ctx context.Context) string {
	site := s.front.PublicSiteInfo(ctx)
	if site.Sitename != "" {
		return site.Sitename
	}
	return "CMS"
}

func (s *CMSService) loadBlocks(ctx context.Context, types ...string) map[string][]BlockView {
	out := make(map[string][]BlockView, len(types))
	for _, t := range types {
		rows, err := s.front.PublicBlocks(ctx, t, "", 20)
		if err != nil || len(rows) == 0 {
			continue
		}
		items := make([]BlockView, 0, len(rows))
		for _, b := range rows {
			items = append(items, BlockView{FrontBlock: b, ContentSafe: template.HTML(b.Content)})
		}
		out[t] = items
	}
	return out
}

// Home 构建首页视图。
func (s *CMSService) Home(ctx context.Context) (*HomeView, error) {
	site := s.front.PublicSiteInfo(ctx)
	title := site.Title
	if title == "" {
		title = site.Sitename
	}
	meta := Meta{Title: title, Keywords: site.Keywords, Description: site.Description, Canonical: "/"}
	base := s.baseView(ctx, meta, "/")
	page, err := s.front.PublicArchives(ctx, cms.FrontArchiveQuery{Page: 1, Limit: 10})
	if err != nil {
		return nil, err
	}
	return &HomeView{BaseView: base, Archives: page.Rows, Blocks: s.loadBlocks(ctx, "home_banner", "home_notice", "home_bottom")}, nil
}

// Channel 构建栏目页视图；page 为页码；RedirectURL 非空表示外链栏目需要跳转。
func (s *CMSService) Channel(ctx context.Context, slug string, page int) (*ChannelView, error) {
	ch, err := s.front.PublicChannelBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if page <= 0 {
		page = 1
	}
	currentPath := ch.URL
	if page > 1 {
		currentPath = cms.FrontChannelPageURL(ch, page)
	}
	sitename := s.siteSitename(ctx)
	title := ch.SeoTitle
	if title == "" {
		title = ch.Name
	}
	keywords := ch.Keywords
	if keywords == "" {
		keywords = s.front.PublicSiteInfo(ctx).Keywords
	}
	desc := ch.Description
	if desc == "" {
		desc = s.front.PublicSiteInfo(ctx).Description
	}
	meta := Meta{Title: metaTitle(title, sitename), Keywords: keywords, Description: desc, Canonical: currentPath}
	// 外链栏目：校验后交由控制器 302。
	if ch.Type == cms.ChannelTypeLink {
		target, ok := safeOutlink(ch.Outlink)
		if !ok {
			return nil, errs.ErrNotFound
		}
		v := &ChannelView{BaseView: s.baseView(ctx, meta, currentPath), Channel: ch, RedirectURL: target}
		return v, nil
	}
	v := &ChannelView{BaseView: s.baseView(ctx, meta, currentPath), Channel: ch,
		Blocks: s.loadBlocks(ctx, "channel_sidebar", "channel_bottom")}
	// 单页栏目：渲染绑定的单页内容；未绑定或单页不可见时给出占位提示。
	if ch.Type == cms.ChannelTypePage {
		if ch.Page != nil {
			v.Page = ch.Page
			v.PageContentSafe = template.HTML(ch.Page.Content)
			if err := s.front.IncrementPageViews(ctx, ch.Page.ID); err == nil {
				v.Page.Views++
			}
		} else {
			v.Notice = "单页内容暂未启用"
		}
		return v, nil
	}
	limit := int(ch.Pagesize)
	if limit <= 0 || limit > 50 {
		limit = 10
	}
	includeChildren := ch.Type == cms.ChannelTypeChannel
	q := cms.FrontArchiveQuery{Page: page, Limit: limit, ChannelSlug: ch.Slug, IncludeChildren: includeChildren}
	result, err := s.front.PublicArchives(ctx, q)
	if err != nil {
		return nil, err
	}
	totalPages := int((result.Total + int64(limit) - 1) / int64(limit))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
		q.Page = page
		result, err = s.front.PublicArchives(ctx, q)
		if err != nil {
			return nil, err
		}
	}
	v.Archives = result.Rows
	v.Pagination = buildPagination(page, limit, result.Total, func(n int) string {
		return cms.FrontChannelPageURL(ch, n)
	})
	return v, nil
}

func safeOutlink(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", false
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https":
		if u.Host == "" {
			return "", false
		}
		return u.String(), true
	case "":
		if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") && !strings.ContainsAny(raw, "\r\n") {
			return raw, true
		}
	}
	return "", false
}

// Archive 构建内容详情页视图（并累加浏览次数）。
func (s *CMSService) Archive(ctx context.Context, id int64) (*ArchiveView, error) {
	detail, err := s.front.PublicArchive(ctx, id)
	if err != nil {
		return nil, err
	}
	if err := s.front.IncrementArchiveViews(ctx, id); err == nil {
		detail.Views++
	}
	sitename := s.siteSitename(ctx)
	title := detail.SeoTitle
	if title == "" {
		title = detail.Title
	}
	keywords := detail.Keywords
	if keywords == "" {
		keywords = strings.Join(detail.Tags, ",")
	}
	desc := detail.Description
	meta := Meta{Title: metaTitle(title, sitename), Keywords: keywords, Description: desc, Canonical: detail.URL}
	base := s.baseView(ctx, meta, detail.URL)
	return &ArchiveView{BaseView: base, Archive: detail, ContentSafe: template.HTML(detail.Content),
		Blocks: s.loadBlocks(ctx, "archive_bottom")}, nil
}

// Tag 构建标签列表页视图。
func (s *CMSService) Tag(ctx context.Context, name string, page int) (*TagView, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errs.ErrNotFound
	}
	if page <= 0 {
		page = 1
	}
	limit := 10
	currentPath := cms.TagURL(name)
	if page > 1 {
		currentPath = cms.TagPageURL(name, page)
	}
	sitename := s.siteSitename(ctx)
	meta := Meta{
		Title:       metaTitle("标签："+name, sitename),
		Keywords:    name,
		Description: "标签「" + name + "」相关内容列表",
		Canonical:   currentPath,
	}
	base := s.baseView(ctx, meta, currentPath)
	result, err := s.front.PublicArchives(ctx, cms.FrontArchiveQuery{Page: page, Limit: limit, Tag: name})
	if err != nil {
		return nil, err
	}
	totalPages := int((result.Total + int64(limit) - 1) / int64(limit))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
		result, err = s.front.PublicArchives(ctx, cms.FrontArchiveQuery{Page: page, Limit: limit, Tag: name})
		if err != nil {
			return nil, err
		}
	}
	pager := buildPagination(page, limit, result.Total, func(n int) string { return cms.TagPageURL(name, n) })
	return &TagView{BaseView: base, TagName: name, Archives: result.Rows, Pagination: pager}, nil
}

// Search 构建搜索页视图（记录搜索日志，日志失败不阻断页面）。
func (s *CMSService) Search(ctx context.Context, keyword string, page int) (*SearchView, error) {
	keyword = strings.TrimSpace(keyword)
	if r := []rune(keyword); len(r) > 100 {
		keyword = string(r[:100])
	}
	if page <= 0 {
		page = 1
	}
	limit := 10
	sitename := s.siteSitename(ctx)
	title := "站内搜索"
	if keyword != "" {
		title = "搜索：" + keyword
	}
	meta := Meta{
		Title:       metaTitle(title, sitename),
		Keywords:    keyword,
		Description: "站内内容搜索",
		Canonical:   cms.SearchURL(),
	}
	base := s.baseView(ctx, meta, cms.SearchURL())
	if keyword == "" {
		return &SearchView{
			BaseView: base, Keyword: "", Total: 0, Archives: []cms.FrontArchiveCard{},
			Pagination: buildPagination(1, limit, 0, func(n int) string { return cms.SearchURL() }),
		}, nil
	}
	_ = s.front.LogSearch(ctx, keyword)
	result, err := s.front.PublicArchives(ctx, cms.FrontArchiveQuery{Page: page, Limit: limit, Keyword: keyword})
	if err != nil {
		return nil, err
	}
	totalPages := int((result.Total + int64(limit) - 1) / int64(limit))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
		result, err = s.front.PublicArchives(ctx, cms.FrontArchiveQuery{Page: page, Limit: limit, Keyword: keyword})
		if err != nil {
			return nil, err
		}
	}
	pageURL := func(n int) string {
		if n <= 1 {
			return cms.SearchURL() + "?q=" + url.QueryEscape(keyword)
		}
		return cms.SearchURL() + "?q=" + url.QueryEscape(keyword) + "&page=" + strconv.Itoa(n)
	}
	pager := buildPagination(page, limit, result.Total, pageURL)
	return &SearchView{BaseView: base, Keyword: keyword, Total: result.Total, Archives: result.Rows, Pagination: pager}, nil
}

// Page 构建单页详情视图（并累加浏览量）。
func (s *CMSService) Page(ctx context.Context, slug string) (*PageView, error) {
	pg, err := s.front.PublicPageBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if err := s.front.IncrementPageViews(ctx, pg.ID); err == nil {
		pg.Views++
	}
	sitename := s.siteSitename(ctx)
	title := pg.SeoTitle
	if title == "" {
		title = pg.Title
	}
	keywords := pg.Keywords
	if keywords == "" {
		keywords = s.front.PublicSiteInfo(ctx).Keywords
	}
	desc := pg.Description
	if desc == "" {
		desc = s.front.PublicSiteInfo(ctx).Description
	}
	meta := Meta{Title: metaTitle(title, sitename), Keywords: keywords, Description: desc, Canonical: pg.URL}
	base := s.baseView(ctx, meta, pg.URL)
	return &PageView{BaseView: base, Page: pg, ContentSafe: template.HTML(pg.Content),
		Blocks: s.loadBlocks(ctx, "page_bottom")}, nil
}

// Special 构建专题详情视图（并累加浏览量）。
func (s *CMSService) Special(ctx context.Context, slug string, page int) (*SpecialView, error) {
	spc, err := s.front.PublicSpecialBySlug(ctx, slug)
	if err != nil {
		return nil, err
	}
	if page <= 0 {
		page = 1
	}
	if err := s.front.IncrementSpecialViews(ctx, spc.ID); err == nil {
		spc.Views++
	}
	sitename := s.siteSitename(ctx)
	title := spc.SeoTitle
	if title == "" {
		title = spc.Title
	}
	site := s.front.PublicSiteInfo(ctx)
	keywords := spc.Keywords
	if keywords == "" {
		keywords = site.Keywords
	}
	desc := spc.Description
	if desc == "" {
		desc = spc.Intro
	}
	if desc == "" {
		desc = site.Description
	}
	currentPath := cms.SpecialURL(spc.Slug)
	if page > 1 {
		currentPath = cms.SpecialPageURL(spc.Slug, page)
	}
	meta := Meta{Title: metaTitle(title, sitename), Keywords: keywords, Description: desc, Canonical: currentPath}
	base := s.baseView(ctx, meta, currentPath)
	limit := 10
	q := cms.FrontArchiveQuery{Page: page, Limit: limit, SpecialSlug: spc.Slug}
	result, err := s.front.PublicArchives(ctx, q)
	if err != nil {
		return nil, err
	}
	totalPages := int((result.Total + int64(limit) - 1) / int64(limit))
	if totalPages < 1 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
		q.Page = page
		result, err = s.front.PublicArchives(ctx, q)
		if err != nil {
			return nil, err
		}
	}
	pager := buildPagination(page, limit, result.Total, func(n int) string {
		return cms.SpecialPageURL(spc.Slug, n)
	})
	return &SpecialView{BaseView: base, Special: spc, Archives: result.Rows, Pagination: pager,
		Blocks: s.loadBlocks(ctx, "special_banner")}, nil
}

// NotFound 返回 404/异常页视图（导航加载失败不阻断错误页）。
func (s *CMSService) NotFound(ctx context.Context, message string) *NotFoundView {
	if strings.TrimSpace(message) == "" {
		message = "您访问的页面不存在或已被删除"
	}
	sitename := s.siteSitename(ctx)
	meta := Meta{Title: metaTitle("页面不存在", sitename), Canonical: ""}
	return &NotFoundView{BaseView: s.baseView(ctx, meta, ""), Heading: "页面不存在", Message: message}
}

func buildPagination(current, limit int, total int64, pageURL func(int) string) Pagination {
	totalPages := int((total + int64(limit) - 1) / int64(limit))
	if totalPages < 1 {
		totalPages = 1
	}
	if current < 1 {
		current = 1
	}
	if current > totalPages {
		current = totalPages
	}
	p := Pagination{Current: current, TotalPages: totalPages, Total: total}
	if totalPages <= 1 {
		return p
	}
	if current > 1 {
		p.HasPrev = true
		p.PrevURL = pageURL(current - 1)
	}
	if current < totalPages {
		p.HasNext = true
		p.NextURL = pageURL(current + 1)
	}
	const radius = 2
	left := current - radius
	if left < 1 {
		left = 1
	}
	right := current + radius
	if right > totalPages {
		right = totalPages
	}
	add := func(n int) {
		p.Pages = append(p.Pages, PageLink{Page: n, URL: pageURL(n), Label: strconv.Itoa(n), Current: n == current})
	}
	addEllipsis := func() {
		p.Pages = append(p.Pages, PageLink{Label: "…", Ellipsis: true})
	}
	if left > 1 {
		add(1)
		if left > 2 {
			addEllipsis()
		}
	}
	for n := left; n <= right; n++ {
		add(n)
	}
	if right < totalPages {
		if right < totalPages-1 {
			addEllipsis()
		}
		add(totalPages)
	}
	return p
}

// IsNotFound 判断错误是否应按前台 404 处理。
func IsNotFound(err error) bool { return isNotFound(err) }

func isNotFound(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, errs.ErrNotFound) {
		return true
	}
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code == "not_found" || e.Status == 404
	}
	return false
}
