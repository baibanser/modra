package cms

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/microcosm-cc/bluemonday"
)

// PublicSite 是前台可公开的站点配置子集（不含栏目授权等后台配置）。
type PublicSite struct {
	Sitename    string `json:"sitename"`
	Sitelogo    string `json:"sitelogo"`
	Title       string `json:"title"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
}

// FrontChannel 是公开栏目 DTO。
type FrontChannel struct {
	ID          int64           `json:"id"`
	ParentID    int64           `json:"parent_id"`
	Type        string          `json:"type"`
	ModelID     int64           `json:"model_id"`
	Name        string          `json:"name"`
	Image       string          `json:"image"`
	Flag        string          `json:"flag"`
	SeoTitle    string          `json:"seotitle"`
	Keywords    string          `json:"keywords"`
	Description string          `json:"description"`
	Diyname     string          `json:"diyname"`
	Slug        string          `json:"slug"`
	Outlink     string          `json:"outlink"`
	URL         string          `json:"url"`
	IsNav       int64           `json:"isnav"`
	IsNewTab    int64           `json:"isnewtab"`
	Items       int64           `json:"items"`
	Pagesize    int64           `json:"-"`
	LinkType    string          `json:"-"`
	LinkID      int64           `json:"-"`
	Page        *FrontPage      `json:"page,omitempty"`
	Children    []*FrontChannel `json:"children,omitempty"`
}

// FrontArchiveCard 是公开内容列表/卡片 DTO。
type FrontArchiveCard struct {
	ID          int64    `json:"id"`
	Title       string   `json:"title"`
	Diyname     string   `json:"diyname"`
	ChannelID   int64    `json:"channel_id"`
	ChannelName string   `json:"channel_name"`
	ChannelSlug string   `json:"channel_slug"`
	ModelID     int64    `json:"model_id"`
	Image       string   `json:"image"`
	Flag        string   `json:"flag"`
	Description string   `json:"description"`
	Tags        []string `json:"tags"`
	Views       int64    `json:"views"`
	PublishTime string   `json:"publishtime"`
	CreateTime  string   `json:"createtime"`
	URL         string   `json:"url"`
	ChannelURL  string   `json:"channel_url"`
}

// FrontArchiveRef 是上一篇/下一篇引用。
type FrontArchiveRef struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// FrontDisplayField 是前台展示用动态字段（已按元数据顺序整理）。
type FrontDisplayField struct {
	Name  string `json:"name"`
	Title string `json:"title"`
	Value string `json:"value"`
}

// FrontArchiveDetail 是公开内容详情 DTO。
type FrontArchiveDetail struct {
	FrontArchiveCard
	SeoTitle      string              `json:"seotitle"`
	Keywords      string              `json:"keywords"`
	ModelName     string              `json:"model_name"`
	Content       string              `json:"content"` // 已白名单清洗的 HTML
	Fields        map[string]any      `json:"fields"`
	Channel       *FrontChannel       `json:"channel,omitempty"`
	Prev          *FrontArchiveRef    `json:"prev,omitempty"`
	Next          *FrontArchiveRef    `json:"next,omitempty"`
	Specials      []FrontSpecialRef   `json:"specials,omitempty"`
	DisplayFields []FrontDisplayField `json:"-"`
}

// FrontTag 是公开标签 DTO。
type FrontTag struct {
	ID   int64  `json:"id" db:"id"`
	Name string `json:"name" db:"name"`
	Nums int64  `json:"nums" db:"nums"`
	URL  string `json:"url" db:"-"`
}

// FrontArchiveQuery 是公开内容列表查询参数。
type FrontArchiveQuery struct {
	Page            int
	Limit           int
	ChannelID       int64
	ChannelSlug     string
	IncludeChildren bool
	Tag             string
	SpecialSlug     string
	Keyword         string
	Sort            string
	Order           string
}

// FrontArchivePage 是公开内容分页结果。
type FrontArchivePage struct {
	Total int64              `json:"total"`
	Page  int                `json:"page"`
	Limit int                `json:"limit"`
	Rows  []FrontArchiveCard `json:"rows"`
}

// SanitizeHTML 使用白名单策略清洗富文本内容（前台详情与 API 共用）。
func SanitizeHTML(raw string) string {
	return frontHTMLPolicy().Sanitize(raw)
}

var frontHTMLPolicy = func() func() *bluemonday.Policy {
	syncPolicy := func() *bluemonday.Policy {
		p := bluemonday.UGCPolicy()
		p.AllowRelativeURLs(true)
		p.AddTargetBlankToFullyQualifiedLinks(true)
		return p
	}
	var cached *bluemonday.Policy
	return func() *bluemonday.Policy {
		if cached == nil {
			cached = syncPolicy()
		}
		return cached
	}
}()

// StripHTMLSuffix 校验伪静态文件名：必须以 .html 结尾且主体非空。
func StripHTMLSuffix(file string) (string, bool) {
	if !strings.HasSuffix(file, ".html") {
		return "", false
	}
	body := strings.TrimSuffix(file, ".html")
	if body == "" {
		return "", false
	}
	return body, true
}

// ChannelSlug 返回栏目伪静态标识：diyname 优先，否则数字 ID。
func ChannelSlug(ch Channel) string {
	if v := strings.TrimSpace(ch.Diyname); v != "" {
		return v
	}
	return strconv.FormatInt(ch.ID, 10)
}

// ChannelURL 返回栏目伪静态 URL（/c/{slug}.html）。
func ChannelURL(ch Channel) string {
	return "/c/" + url.PathEscape(ChannelSlug(ch)) + ".html"
}

// FrontChannelPageURL 返回公开栏目 DTO 的分页伪静态 URL。
func FrontChannelPageURL(ch *FrontChannel, page int) string {
	if ch == nil {
		return "/"
	}
	if page <= 1 {
		return ch.URL
	}
	return "/c/" + url.PathEscape(ch.Slug) + "/" + strconv.Itoa(page) + ".html"
}

// ChannelPageURL 返回栏目分页伪静态 URL。
func ChannelPageURL(ch Channel, page int) string {
	if page <= 1 {
		return ChannelURL(ch)
	}
	return "/c/" + url.PathEscape(ChannelSlug(ch)) + "/" + strconv.Itoa(page) + ".html"
}

// ArchiveURL 返回内容详情伪静态 URL（/article/{id}.html）。
func ArchiveURL(id int64) string {
	return "/article/" + strconv.FormatInt(id, 10) + ".html"
}

// TagURL 返回标签伪静态 URL（/tag/{name}.html）。
func TagURL(name string) string {
	return "/tag/" + url.PathEscape(name) + ".html"
}

// TagPageURL 返回标签分页伪静态 URL。
func TagPageURL(name string, page int) string {
	if page <= 1 {
		return TagURL(name)
	}
	return "/tag/" + url.PathEscape(name) + "/" + strconv.Itoa(page) + ".html"
}

// SearchURL 返回搜索页伪静态 URL。
func SearchURL() string { return "/search.html" }

// PublicSiteInfo 返回公开站点配置。
func (s *Service) PublicSiteInfo(ctx context.Context) PublicSite {
	return PublicSite{
		Sitename:    strings.TrimSpace(s.ConfigValue(ctx, "sitename")),
		Sitelogo:    strings.TrimSpace(s.ConfigValue(ctx, "sitelogo")),
		Title:       strings.TrimSpace(s.ConfigValue(ctx, "title")),
		Keywords:    strings.TrimSpace(s.ConfigValue(ctx, "keywords")),
		Description: strings.TrimSpace(s.ConfigValue(ctx, "description")),
	}
}

// publicChannelState 计算可见栏目（自身及所有祖先均为 normal）。
type publicChannelState struct {
	visible []Channel
	byID    map[int64]Channel
	tree    []*FrontChannel
	nodes   map[int64]*FrontChannel
}

func (s *Service) loadPublicChannels(ctx context.Context) (*publicChannelState, error) {
	all, err := s.ChannelFlat(ctx, nil)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]Channel, len(all))
	for _, ch := range all {
		byID[ch.ID] = ch
	}
	statusMemo := make(map[int64]bool, len(all))
	var chainVisible func(id int64, depth int) bool
	chainVisible = func(id int64, depth int) bool {
		if v, ok := statusMemo[id]; ok {
			return v
		}
		ch, ok := byID[id]
		if !ok {
			statusMemo[id] = false
			return false
		}
		okVis := ch.Status == "normal"
		// 父链任一节点隐藏/缺失均视为不可见；depth 上限防御异常数据成环。
		if okVis && ch.ParentID > 0 && ch.ParentID != id && depth < 64 {
			okVis = chainVisible(ch.ParentID, depth+1)
		} else if okVis && ch.ParentID > 0 && depth >= 64 {
			okVis = false
		}
		statusMemo[id] = okVis
		return okVis
	}
	state := &publicChannelState{byID: map[int64]Channel{}, nodes: map[int64]*FrontChannel{}}
	for _, ch := range all {
		if !chainVisible(ch.ID, 0) {
			continue
		}
		state.visible = append(state.visible, ch)
		state.byID[ch.ID] = ch
		node := toFrontChannel(ch)
		if ch.Type == ChannelTypePage && ch.LinkID > 0 {
			if pg, err := s.publicPageByID(ctx, ch.LinkID); err == nil {
				node.Page = pg
			}
		}
		state.nodes[ch.ID] = node
	}
	// 按权重顺序挂树。
	for _, ch := range state.visible {
		node := state.nodes[ch.ID]
		if ch.ParentID > 0 {
			if p, ok := state.nodes[ch.ParentID]; ok && p.ID != node.ID {
				p.Children = append(p.Children, node)
				continue
			}
		}
		state.tree = append(state.tree, node)
	}
	return state, nil
}

func toFrontChannel(ch Channel) *FrontChannel {
	slug := ChannelSlug(ch)
	return &FrontChannel{
		ID: ch.ID, ParentID: ch.ParentID, Type: ch.Type, ModelID: ch.ModelID, Name: ch.Name,
		Image: ch.Image, Flag: ch.Flag, SeoTitle: ch.SeoTitle, Keywords: ch.Keywords, Description: ch.Description,
		Diyname: ch.Diyname, Slug: slug, Outlink: ch.Outlink, URL: "/c/" + url.PathEscape(slug) + ".html",
		IsNav: ch.IsNav, IsNewTab: ch.IsNewTab, Items: ch.Items, Pagesize: ch.Pagesize,
		LinkType: ch.LinkType, LinkID: ch.LinkID,
	}
}

// PublicChannelTree 返回可见栏目树。
func (s *Service) PublicChannelTree(ctx context.Context) ([]*FrontChannel, error) {
	state, err := s.loadPublicChannels(ctx)
	if err != nil {
		return nil, err
	}
	return state.tree, nil
}

// PublicChannelBySlug 按 diyname 或数字 id 查询可见栏目（含子栏目树）。
func (s *Service) PublicChannelBySlug(ctx context.Context, slug string) (*FrontChannel, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, errs.ErrNotFound
	}
	state, err := s.loadPublicChannels(ctx)
	if err != nil {
		return nil, err
	}
	var found *FrontChannel
	for _, ch := range state.visible {
		if ch.Diyname != "" && ch.Diyname == slug {
			found = state.nodes[ch.ID]
			break
		}
	}
	if found == nil {
		if id, err := strconv.ParseInt(slug, 10, 64); err == nil {
			found = state.nodes[id]
		}
	}
	if found == nil {
		return nil, errs.ErrNotFound
	}
	return found, nil
}

func flattenFrontTree(nodes []*FrontChannel, out *[]*FrontChannel) {
	for _, n := range nodes {
		*out = append(*out, n)
		flattenFrontTree(n.Children, out)
	}
}

// collectChannelIDs 返回栏目自身及（可选）全部可见后代 ID。
func collectVisibleDescendants(state *publicChannelState, rootID int64, includeChildren bool) []int64 {
	if _, ok := state.byID[rootID]; !ok {
		return nil
	}
	if !includeChildren {
		return []int64{rootID}
	}
	children := map[int64][]int64{}
	for _, ch := range state.visible {
		children[ch.ParentID] = append(children[ch.ParentID], ch.ID)
	}
	out := make([]int64, 0, 8)
	queue := []int64{rootID}
	seen := map[int64]bool{}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		out = append(out, cur)
		queue = append(queue, children[cur]...)
	}
	return out
}

func archiveAllowedChannelType(t string) bool {
	return t == ChannelTypeList || t == ChannelTypeChannel
}

func escapeLikeFront(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return r.Replace(s)
}

func (s *Service) frontArgBuilder() (func(any) string, *[]any) {
	var args []any
	return func(v any) string {
		args = append(args, v)
		return "$" + strconv.Itoa(len(args))
	}, &args
}

// PublicArchives 公开内容分页查询（固定可见性条件，不暴露后台筛选协议）。
func (s *Service) PublicArchives(ctx context.Context, q FrontArchiveQuery) (*FrontArchivePage, error) {
	page := q.Page
	if page <= 0 {
		page = 1
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 10
	}
	if limit > 50 {
		limit = 50
	}
	state, err := s.loadPublicChannels(ctx)
	if err != nil {
		return nil, err
	}
	allowed := make([]int64, 0, len(state.visible))
	for _, ch := range state.visible {
		if archiveAllowedChannelType(ch.Type) {
			allowed = append(allowed, ch.ID)
		}
	}
	if len(allowed) == 0 {
		return &FrontArchivePage{Total: 0, Page: page, Limit: limit, Rows: []FrontArchiveCard{}}, nil
	}
	// 栏目过滤
	channelIDs := allowed
	if strings.TrimSpace(q.ChannelSlug) != "" {
		var ch *FrontChannel
		for _, c := range state.visible {
			if c.Diyname != "" && c.Diyname == strings.TrimSpace(q.ChannelSlug) {
				ch = state.nodes[c.ID]
				break
			}
		}
		if ch == nil {
			if id, err := strconv.ParseInt(strings.TrimSpace(q.ChannelSlug), 10, 64); err == nil {
				ch = state.nodes[id]
			}
		}
		if ch == nil || !archiveAllowedChannelType(ch.Type) {
			return &FrontArchivePage{Total: 0, Page: page, Limit: limit, Rows: []FrontArchiveCard{}}, nil
		}
		channelIDs = collectVisibleDescendants(state, ch.ID, q.IncludeChildren)
	} else if q.ChannelID > 0 {
		if _, ok := state.nodes[q.ChannelID]; !ok || !archiveAllowedChannelType(state.byID[q.ChannelID].Type) {
			return &FrontArchivePage{Total: 0, Page: page, Limit: limit, Rows: []FrontArchiveCard{}}, nil
		}
		channelIDs = collectVisibleDescendants(state, q.ChannelID, q.IncludeChildren)
	}
	if len(channelIDs) == 0 {
		return &FrontArchivePage{Total: 0, Page: page, Limit: limit, Rows: []FrontArchiveCard{}}, nil
	}
	// 仅保留可见且允许承载内容的栏目
	allowedSet := make(map[int64]bool, len(allowed))
	for _, id := range allowed {
		allowedSet[id] = true
	}
	filteredChannels := make([]int64, 0, len(channelIDs))
	for _, id := range channelIDs {
		if allowedSet[id] {
			filteredChannels = append(filteredChannels, id)
		}
	}
	if len(filteredChannels) == 0 {
		return &FrontArchivePage{Total: 0, Page: page, Limit: limit, Rows: []FrontArchiveCard{}}, nil
	}

	addArg, argsPtr := s.frontArgBuilder()
	conds := []string{
		`a."deletetime" IS NULL`,
		`a."status"='normal'`,
		`(a."publishtime" IS NULL OR a."publishtime" <= now())`,
		`a."channel_id" = ANY(` + addArg(filteredChannels) + `::bigint[])`,
	}
	if sp := strings.TrimSpace(q.SpecialSlug); sp != "" {
		spID, ok, err := s.publicSpecialIDBySlug(ctx, sp)
		if err != nil {
			return nil, err
		}
		if !ok {
			return &FrontArchivePage{Total: 0, Page: page, Limit: limit, Rows: []FrontArchiveCard{}}, nil
		}
		ph := addArg(strconv.FormatInt(spID, 10))
		conds = append(conds, ph+` = ANY(string_to_array(COALESCE(a."special_ids",''), ','))`)
	}
	if tag := strings.TrimSpace(q.Tag); tag != "" {
		ph := addArg(tag)
		conds = append(conds, `EXISTS (SELECT 1 FROM "cms_taggable" tg INNER JOIN "cms_tag" t ON t."id"=tg."tag_id" WHERE tg."archives_id"=a."id" AND t."status"='normal' AND t."name"=`+ph+`)`)
	}
	if kw := strings.TrimSpace(q.Keyword); kw != "" {
		pattern := "%" + escapeLikeFront(kw) + "%"
		ph := addArg(pattern)
		conds = append(conds, `(COALESCE(a."title",'') ILIKE `+ph+` ESCAPE '\' OR COALESCE(a."keywords",'') ILIKE `+ph+` ESCAPE '\' OR COALESCE(a."description",'') ILIKE `+ph+` ESCAPE '\' OR COALESCE(a."tags",'') ILIKE `+ph+` ESCAPE '\')`)
	}
	where := " WHERE " + strings.Join(conds, " AND ")

	countSQL := `SELECT count(*)::bigint FROM "cms_archives" a` + where
	rows, err := s.DB.Query(ctx, countSQL, *argsPtr...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询内容总数失败")
	}
	var total int64
	if rows.Next() {
		_ = rows.Scan(&total)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, dberr.Wrap(err, "查询内容总数失败")
	}
	if total == 0 {
		return &FrontArchivePage{Total: 0, Page: page, Limit: limit, Rows: []FrontArchiveCard{}}, nil
	}

	sortCols := map[string]string{
		"publishtime": `a."publishtime"`,
		"createtime":  `a."createtime"`,
		"weigh":       `a."weigh"`,
		"views":       `a."views"`,
		"id":          `a."id"`,
	}
	orderExpr := `a."publishtime" DESC NULLS LAST, a."id" DESC`
	if col, ok := sortCols[strings.ToLower(strings.TrimSpace(q.Sort))]; ok {
		dir := "DESC"
		if strings.EqualFold(strings.TrimSpace(q.Order), "asc") {
			dir = "ASC"
		}
		orderExpr = col + " " + dir
		if !strings.EqualFold(strings.TrimSpace(q.Sort), "id") {
			orderExpr += ", a.\"id\" DESC"
		}
	}
	listArgs := append([]any{}, *argsPtr...)
	limitPH := addArgTo(&listArgs, limit)
	offsetPH := addArgTo(&listArgs, (page-1)*limit)
	listSQL := `SELECT a."id",COALESCE(a."title",'') AS title,COALESCE(a."diyname",'') AS diyname,
		a."channel_id",a."model_id",COALESCE(a."image",'') AS image,COALESCE(a."flag",'') AS flag,
		COALESCE(a."description",'') AS description,COALESCE(a."tags",'') AS tags,a."views",
		COALESCE(to_char(a."publishtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS publishtime,
		COALESCE(to_char(a."createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
		COALESCE(c."name",'') AS channel_name,COALESCE(c."diyname",'') AS channel_diyname
		FROM "cms_archives" a INNER JOIN "cms_channel" c ON c."id"=a."channel_id"` + where +
		` ORDER BY ` + orderExpr + ` LIMIT ` + limitPH + ` OFFSET ` + offsetPH
	raw, err := database.QueryAs[frontArchiveRow](ctx, s.DB, listSQL, listArgs...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询内容失败")
	}
	cards := make([]FrontArchiveCard, 0, len(raw))
	for _, r := range raw {
		card := r.card()
		if ch, ok := state.byID[r.ChannelID]; ok {
			card.ChannelSlug = ChannelSlug(ch)
			card.ChannelURL = ChannelURL(ch)
		}
		cards = append(cards, card)
	}
	return &FrontArchivePage{Total: total, Page: page, Limit: limit, Rows: cards}, nil
}

func addArgTo(args *[]any, v any) string {
	*args = append(*args, v)
	return "$" + strconv.Itoa(len(*args))
}

type frontArchiveRow struct {
	ID             int64  `db:"id"`
	Title          string `db:"title"`
	Diyname        string `db:"diyname"`
	ChannelID      int64  `db:"channel_id"`
	ModelID        int64  `db:"model_id"`
	Image          string `db:"image"`
	Flag           string `db:"flag"`
	Description    string `db:"description"`
	Tags           string `db:"tags"`
	Views          int64  `db:"views"`
	PublishTime    string `db:"publishtime"`
	CreateTime     string `db:"createtime"`
	ChannelName    string `db:"channel_name"`
	ChannelDiyname string `db:"channel_diyname"`
	SeoTitle       string `db:"seotitle"`
	Keywords       string `db:"keywords"`
	SpecialIDs     string `db:"special_ids"`
}

func (r frontArchiveRow) card() FrontArchiveCard {
	tags := splitCSV(r.Tags)
	slug := r.ChannelDiyname
	if strings.TrimSpace(slug) == "" {
		slug = strconv.FormatInt(r.ChannelID, 10)
	}
	return FrontArchiveCard{
		ID: r.ID, Title: r.Title, Diyname: r.Diyname, ChannelID: r.ChannelID, ChannelName: r.ChannelName,
		ChannelSlug: slug, ModelID: r.ModelID, Image: r.Image, Flag: r.Flag, Description: r.Description,
		Tags: tags, Views: r.Views, PublishTime: r.PublishTime, CreateTime: r.CreateTime,
		URL: ArchiveURL(r.ID), ChannelURL: "/c/" + url.PathEscape(slug) + ".html",
	}
}

// PublicArchive 按 ID 返回公开内容详情（不可见返回 not_found）。
func (s *Service) PublicArchive(ctx context.Context, id int64) (*FrontArchiveDetail, error) {
	if id <= 0 {
		return nil, errs.ErrNotFound
	}
	state, err := s.loadPublicChannels(ctx)
	if err != nil {
		return nil, err
	}
	baseArgs := []any{id}
	baseSQL := `SELECT a."id",COALESCE(a."title",'') AS title,COALESCE(a."diyname",'') AS diyname,
		a."channel_id",a."model_id",COALESCE(a."image",'') AS image,COALESCE(a."flag",'') AS flag,
		COALESCE(a."description",'') AS description,COALESCE(a."tags",'') AS tags,a."views",
		COALESCE(to_char(a."publishtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS publishtime,
		COALESCE(to_char(a."createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
		COALESCE(a."seotitle",'') AS seotitle,COALESCE(a."keywords",'') AS keywords,
		COALESCE(a."special_ids",'') AS special_ids,
		COALESCE(c."name",'') AS channel_name,COALESCE(c."diyname",'') AS channel_diyname
		FROM "cms_archives" a INNER JOIN "cms_channel" c ON c."id"=a."channel_id"
		WHERE a."id"=$1 AND a."deletetime" IS NULL AND a."status"='normal'
		AND (a."publishtime" IS NULL OR a."publishtime" <= now())`
	rows, err := database.QueryAs[frontArchiveRow](ctx, s.DB, baseSQL, baseArgs...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询内容详情失败")
	}
	if len(rows) == 0 {
		return nil, errs.ErrNotFound
	}
	base := rows[0]
	ch, visible := state.byID[base.ChannelID]
	if !visible || !archiveAllowedChannelType(ch.Type) {
		return nil, errs.ErrNotFound
	}

	model, err := s.GetModel(ctx, base.ModelID)
	if err != nil {
		return nil, errs.ErrNotFound
	}
	modelFields, err := s.ListFields(ctx, SourceModel, base.ModelID)
	if err != nil {
		return nil, err
	}
	archiveFields, err := s.ListFields(ctx, SourceArchives, 0)
	if err != nil {
		return nil, err
	}
	publicField := func(f FieldMeta) bool { return f.Status == "normal" }
	modelCols := make([]FieldMeta, 0, len(modelFields))
	for _, f := range modelFields {
		if publicField(f) {
			modelCols = append(modelCols, f)
		}
	}
	archCols := make([]FieldMeta, 0, len(archiveFields))
	for _, f := range archiveFields {
		if publicField(f) {
			archCols = append(archCols, f)
		}
	}
	phys := QuoteIdent(ModelTableName(model.Table))
	selectParts := []string{`COALESCE(m."content",'') AS content`}
	for _, f := range modelCols {
		selectParts = append(selectParts, `m.`+QuoteIdent(f.Name)+` AS `+QuoteIdent("dyn_"+f.Name))
	}
	for _, f := range archCols {
		selectParts = append(selectParts, `a.`+QuoteIdent(f.Name)+` AS `+QuoteIdent("dyn_"+f.Name))
	}
	dynSQL := `SELECT ` + strings.Join(selectParts, ",") + ` FROM "cms_archives" a LEFT JOIN ` + phys + ` m ON m."id"=a."id" WHERE a."id"=$1`
	dRows, err := s.DB.Query(ctx, dynSQL, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询内容字段失败")
	}
	content := ""
	dyn := map[string]any{}
	if dRows.Next() {
		vals, err := dRows.Values()
		if err != nil {
			dRows.Close()
			return nil, dberr.Wrap(err, "读取内容字段失败")
		}
		cols := dRows.Columns()
		for i, c := range cols {
			v := normalizeDBValue(vals[i])
			if c == "content" {
				content = toString(v)
				continue
			}
			if strings.HasPrefix(c, "dyn_") {
				dyn[strings.TrimPrefix(c, "dyn_")] = v
			}
		}
	}
	dRows.Close()
	if err := dRows.Err(); err != nil {
		return nil, dberr.Wrap(err, "读取内容字段失败")
	}

	detail := &FrontArchiveDetail{
		FrontArchiveCard: base.card(),
		SeoTitle:         base.SeoTitle,
		Keywords:         base.Keywords,
		ModelName:        model.Name,
		Content:          SanitizeHTML(content),
		Fields:           map[string]any{},
		Channel:          toFrontChannel(ch),
	}
	// 公开字段：模型字段 + 主表自定义字段（按元数据顺序）
	allFields := make([]FieldMeta, 0, len(modelCols)+len(archCols))
	allFields = append(allFields, modelCols...)
	allFields = append(allFields, archCols...)
	detail.Channel.Children = nil
	for _, f := range allFields {
		v, ok := dyn[f.Name]
		if ok {
			if f.Type == FieldTypeEditor {
				v = SanitizeHTML(toString(v))
			}
			detail.Fields[f.Name] = v
			if s := displayFieldValue(f, v); s != "" {
				detail.DisplayFields = append(detail.DisplayFields, FrontDisplayField{Name: f.Name, Title: f.Title, Value: s})
			}
		}
	}
	// 上一篇 / 下一篇（同栏目、已发布的可见内容，按 id 顺序）
	prev, err := s.frontNeighbor(ctx, ch, id, true)
	if err == nil {
		detail.Prev = prev
	}
	next, err := s.frontNeighbor(ctx, ch, id, false)
	if err == nil {
		detail.Next = next
	}
	specials, err := s.publicSpecialRefsByCSV(ctx, base.SpecialIDs)
	if err != nil {
		return nil, err
	}
	detail.Specials = specials
	return detail, nil
}

func (s *Service) frontNeighbor(ctx context.Context, ch Channel, id int64, newer bool) (*FrontArchiveRef, error) {
	sqlStr := `SELECT "id",COALESCE("title",'') FROM "cms_archives"
		WHERE "channel_id"=$1 AND "deletetime" IS NULL AND "status"='normal'
		AND ("publishtime" IS NULL OR "publishtime" <= now()) AND "id" < $2
		ORDER BY "id" DESC LIMIT 1`
	if newer {
		sqlStr = `SELECT "id",COALESCE("title",'') FROM "cms_archives"
			WHERE "channel_id"=$1 AND "deletetime" IS NULL AND "status"='normal'
			AND ("publishtime" IS NULL OR "publishtime" <= now()) AND "id" > $2
			ORDER BY "id" ASC LIMIT 1`
	}
	rows, err := s.DB.Query(ctx, sqlStr, ch.ID, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, dberr.Wrap(err, "查询相邻内容失败")
		}
		return nil, nil
	}
	var rid int64
	var title string
	if err := rows.Scan(&rid, &title); err != nil {
		return nil, dberr.Wrap(err, "读取相邻内容失败")
	}
	if err := rows.Err(); err != nil {
		return nil, dberr.Wrap(err, "查询相邻内容失败")
	}
	return &FrontArchiveRef{ID: rid, Title: title, URL: ArchiveURL(rid)}, nil
}

func displayFieldValue(f FieldMeta, v any) string {
	if v == nil {
		return ""
	}
	switch f.Type {
	case FieldTypeImages, FieldTypeFiles, FieldTypeSelects, FieldTypeCheckbox:
		return strings.Join(splitCSV(toString(v)), ", ")
	case FieldTypeNumber:
		if fl, ok := v.(float64); ok {
			return strconv.FormatFloat(fl, 'f', -1, 64)
		}
	}
	return strings.TrimSpace(toString(v))
}

// PublicTags 返回公开标签列表。
func (s *Service) PublicTags(ctx context.Context, keyword string, limit int) ([]FrontTag, error) {
	if limit <= 0 {
		limit = 20
	}
	if limit > 100 {
		limit = 100
	}
	args := []any{}
	where := ` WHERE "status"='normal'`
	if kw := strings.TrimSpace(keyword); kw != "" {
		args = append(args, "%"+escapeLikeFront(kw)+"%")
		where += ` AND "name" ILIKE $1 ESCAPE '\'`
	}
	args = append(args, limit)
	limitPH := "$" + strconv.Itoa(len(args))
	rows, err := database.QueryAs[FrontTag](ctx, s.DB,
		`SELECT "id",COALESCE("name",'') AS name,"nums" FROM "cms_tag"`+where+
			` ORDER BY "nums" DESC, "id" DESC LIMIT `+limitPH, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询标签失败")
	}
	out := make([]FrontTag, 0, len(rows))
	for i := range rows {
		rows[i].URL = TagURL(rows[i].Name)
		out = append(out, rows[i])
	}
	return out, nil
}

// LogSearch 记录搜索词（搜索失败不影响页面，调用方可忽略错误）。
func (s *Service) LogSearch(ctx context.Context, keyword string) error {
	kw := strings.TrimSpace(keyword)
	if kw == "" {
		return nil
	}
	if r := []rune(kw); len(r) > 100 {
		kw = string(r[:100])
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO "cms_search_log" ("keywords","nums","createtime","status")
		VALUES ($1,1,$2,'hidden')
		ON CONFLICT ("keywords") DO UPDATE SET
		"nums"="cms_search_log"."nums"+1, "createtime"=EXCLUDED."createtime"`, kw, nowUTC())
	if err != nil {
		return dberr.Wrap(err, "记录搜索日志失败")
	}
	return nil
}

// IncrementArchiveViews 详情页浏览量 +1（仅前台访问调用，API 不调用）。
func (s *Service) IncrementArchiveViews(ctx context.Context, id int64) error {
	if id <= 0 {
		return nil
	}
	_, err := s.DB.Exec(ctx, `UPDATE "cms_archives" SET "views"="views"+1
		WHERE "id"=$1 AND "deletetime" IS NULL AND "status"='normal'`, id)
	if err != nil {
		return dberr.Wrap(err, "更新浏览量失败")
	}
	return nil
}

// FrontChannelsFlat 返回可见栏目扁平列表（供页面选择/测试）。
func (s *Service) FrontChannelsFlat(ctx context.Context) ([]*FrontChannel, error) {
	tree, err := s.PublicChannelTree(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*FrontChannel, 0)
	flattenFrontTree(tree, &out)
	return out, nil
}
