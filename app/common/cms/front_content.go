package cms

import (
	"context"
	"net/url"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// FrontPage 是公开单页 DTO。
type FrontPage struct {
	ID          int64  `json:"id" db:"id"`
	Title       string `json:"title" db:"title"`
	Diyname     string `json:"diyname" db:"diyname"`
	Type        string `json:"type" db:"type"`
	Flag        string `json:"flag" db:"flag"`
	Image       string `json:"image" db:"image"`
	SeoTitle    string `json:"seotitle" db:"seotitle"`
	Keywords    string `json:"keywords" db:"keywords"`
	Description string `json:"description" db:"description"`
	Content     string `json:"content" db:"content"`
	Views       int64  `json:"views" db:"views"`
	Slug        string `json:"slug" db:"-"`
	URL         string `json:"url" db:"-"`
	UpdateTime  string `json:"updatetime" db:"updatetime"`
}

// FrontPageRef 是单页轻量列表项。
type FrontPageRef struct {
	ID      int64  `json:"id"`
	Title   string `json:"title"`
	Diyname string `json:"diyname"`
	URL     string `json:"url"`
}

// FrontSpecialRef 是专题公开引用。
type FrontSpecialRef struct {
	ID    int64  `json:"id"`
	Title string `json:"title"`
	URL   string `json:"url"`
}

// FrontSpecial 是公开专题 DTO。
type FrontSpecial struct {
	ID          int64      `json:"id" db:"id"`
	Title       string     `json:"title" db:"title"`
	TagIDs      string     `json:"tag_ids" db:"tag_ids"`
	Flag        string     `json:"flag" db:"flag"`
	Label       string     `json:"label" db:"label"`
	Image       string     `json:"image" db:"image"`
	Banner      string     `json:"banner" db:"banner"`
	Diyname     string     `json:"diyname" db:"diyname"`
	Slug        string     `json:"slug" db:"-"`
	SeoTitle    string     `json:"seotitle" db:"seotitle"`
	Keywords    string     `json:"keywords" db:"keywords"`
	Description string     `json:"description" db:"description"`
	Intro       string     `json:"intro" db:"intro"`
	Views       int64      `json:"views" db:"views"`
	URL         string     `json:"url" db:"-"`
	Tags        []FrontTag `json:"tags,omitempty" db:"-"`
}

// FrontBlock 是公开区块 DTO。
type FrontBlock struct {
	ID        int64  `json:"id" db:"id"`
	Type      string `json:"type" db:"type"`
	Name      string `json:"name" db:"name"`
	Title     string `json:"title" db:"title"`
	Image     string `json:"image" db:"image"`
	URL       string `json:"url" db:"url"`
	Content   string `json:"content" db:"content"`
	Weigh     int64  `json:"weigh" db:"weigh"`
	BeginTime string `json:"begintime" db:"begintime"`
	EndTime   string `json:"endtime" db:"endtime"`
}

// PageSlug 返回单页伪静态标识：diyname 优先，否则数字 id。
func PageSlug(diyname string, id int64) string {
	if v := strings.TrimSpace(diyname); v != "" {
		return v
	}
	return strconv.FormatInt(id, 10)
}

// PageURL 返回单页伪静态 URL（/page/{slug}.html）。
func PageURL(slug string) string {
	return "/page/" + url.PathEscape(slug) + ".html"
}

// SpecialURL 返回专题伪静态 URL（/special/{slug}.html）。
func SpecialURL(slug string) string {
	return "/special/" + url.PathEscape(slug) + ".html"
}

// SpecialPageURL 返回专题分页伪静态 URL。
func SpecialPageURL(slug string, page int) string {
	if page <= 1 {
		return SpecialURL(slug)
	}
	return "/special/" + url.PathEscape(slug) + "/" + strconv.Itoa(page) + ".html"
}

const frontPageSelectSQL = `SELECT "id",COALESCE("title",'') AS title,COALESCE("diyname",'') AS diyname,
	COALESCE("type",'') AS type,COALESCE("flag",'') AS flag,COALESCE("image",'') AS image,
	COALESCE("seotitle",'') AS seotitle,COALESCE("keywords",'') AS keywords,COALESCE("description",'') AS description,
	COALESCE("content",'') AS content,COALESCE("views",0) AS views,
	COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime
	FROM "cms_page" WHERE "deletetime" IS NULL AND "status"='normal'`

func (s *Service) publicPageByID(ctx context.Context, id int64) (*FrontPage, error) {
	rows, err := database.QueryAs[FrontPage](ctx, s.DB, frontPageSelectSQL+` AND "id"=$1`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询单页失败")
	}
	if len(rows) == 0 {
		return nil, errs.ErrNotFound
	}
	pg := rows[0]
	pg.Content = SanitizeHTML(pg.Content)
	pg.Slug = PageSlug(pg.Diyname, pg.ID)
	pg.URL = PageURL(pg.Slug)
	return &pg, nil
}

// PublicPageBySlug 按 diyname 或数字 id 返回可见单页。
func (s *Service) PublicPageBySlug(ctx context.Context, slug string) (*FrontPage, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, errs.ErrNotFound
	}
	rows, err := database.QueryAs[FrontPage](ctx, s.DB, frontPageSelectSQL+` AND "diyname"=$1 LIMIT 1`, slug)
	if err != nil {
		return nil, dberr.Wrap(err, "查询单页失败")
	}
	if len(rows) > 0 {
		pg := rows[0]
		pg.Content = SanitizeHTML(pg.Content)
		pg.Slug = PageSlug(pg.Diyname, pg.ID)
		pg.URL = PageURL(pg.Slug)
		return &pg, nil
	}
	if id, err := strconv.ParseInt(slug, 10, 64); err == nil && id > 0 {
		return s.publicPageByID(ctx, id)
	}
	return nil, errs.ErrNotFound
}

// PublicPages 返回可见单页列表（轻量）。
func (s *Service) PublicPages(ctx context.Context) ([]FrontPageRef, error) {
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("title",'') AS title,COALESCE("diyname",'') AS diyname
		FROM "cms_page" WHERE "deletetime" IS NULL AND "status"='normal' ORDER BY "weigh" DESC, "id" DESC`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询单页列表失败")
	}
	defer rows.Close()
	out := make([]FrontPageRef, 0, 8)
	for rows.Next() {
		var id int64
		var title, diyname string
		if err := rows.Scan(&id, &title, &diyname); err != nil {
			return nil, dberr.Wrap(err, "读取单页列表失败")
		}
		out = append(out, FrontPageRef{ID: id, Title: title, Diyname: diyname, URL: PageURL(PageSlug(diyname, id))})
	}
	return out, rows.Err()
}

// IncrementPageViews 单页浏览量 +1（仅前台 SSR 调用）。
func (s *Service) IncrementPageViews(ctx context.Context, id int64) error {
	if id <= 0 {
		return nil
	}
	_, err := s.DB.Exec(ctx, `UPDATE "cms_page" SET "views"="views"+1 WHERE "id"=$1 AND "deletetime" IS NULL AND "status"='normal'`, id)
	if err != nil {
		return dberr.Wrap(err, "更新单页浏览量失败")
	}
	return nil
}

const frontSpecialSelectSQL = `SELECT "id",COALESCE("title",'') AS title,COALESCE("tag_ids",'') AS tag_ids,
	COALESCE("flag",'') AS flag,COALESCE("label",'') AS label,COALESCE("image",'') AS image,
	COALESCE("banner",'') AS banner,COALESCE("diyname",'') AS diyname,COALESCE("seotitle",'') AS seotitle,
	COALESCE("keywords",'') AS keywords,COALESCE("description",'') AS description,COALESCE("intro",'') AS intro,
	COALESCE("views",0) AS views
	FROM "cms_special" WHERE "deletetime" IS NULL AND "status"='normal'`

func (s *Service) loadSpecialTags(ctx context.Context, csv string) ([]FrontTag, error) {
	ids := splitCSV(csv)
	if len(ids) == 0 {
		return nil, nil
	}
	nums := make([]int64, 0, len(ids))
	for _, part := range ids {
		if id, err := strconv.ParseInt(part, 10, 64); err == nil && id > 0 {
			nums = append(nums, id)
		}
	}
	if len(nums) == 0 {
		return nil, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("name",'') AS name,COALESCE("nums",0) AS nums
		FROM "cms_tag" WHERE "id"=ANY($1::bigint[]) AND "status"='normal' ORDER BY "id"`, nums)
	if err != nil {
		return nil, dberr.Wrap(err, "查询标签失败")
	}
	defer rows.Close()
	out := make([]FrontTag, 0, len(nums))
	for rows.Next() {
		var t FrontTag
		if err := rows.Scan(&t.ID, &t.Name, &t.Nums); err != nil {
			return nil, dberr.Wrap(err, "读取标签失败")
		}
		t.URL = TagURL(t.Name)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, dberr.Wrap(err, "查询标签失败")
	}
	return out, nil
}

func (s *Service) fillSpecialURL(spc *FrontSpecial) {
	spc.Slug = PageSlug(spc.Diyname, spc.ID)
	spc.URL = SpecialURL(spc.Slug)
}

func (s *Service) publicSpecialByID(ctx context.Context, id int64) (*FrontSpecial, error) {
	rows, err := database.QueryAs[FrontSpecial](ctx, s.DB, frontSpecialSelectSQL+` AND "id"=$1`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询专题失败")
	}
	if len(rows) == 0 {
		return nil, errs.ErrNotFound
	}
	spc := rows[0]
	s.fillSpecialURL(&spc)
	tags, err := s.loadSpecialTags(ctx, spc.TagIDs)
	if err != nil {
		return nil, err
	}
	spc.Tags = tags
	return &spc, nil
}

// PublicSpecialBySlug 按 diyname 或数字 id 返回可见专题。
func (s *Service) PublicSpecialBySlug(ctx context.Context, slug string) (*FrontSpecial, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return nil, errs.ErrNotFound
	}
	rows, err := database.QueryAs[FrontSpecial](ctx, s.DB, frontSpecialSelectSQL+` AND "diyname"=$1 LIMIT 1`, slug)
	if err != nil {
		return nil, dberr.Wrap(err, "查询专题失败")
	}
	if len(rows) > 0 {
		spc := rows[0]
		s.fillSpecialURL(&spc)
		tags, err := s.loadSpecialTags(ctx, spc.TagIDs)
		if err != nil {
			return nil, err
		}
		spc.Tags = tags
		return &spc, nil
	}
	if id, err := strconv.ParseInt(slug, 10, 64); err == nil && id > 0 {
		return s.publicSpecialByID(ctx, id)
	}
	return nil, errs.ErrNotFound
}

// publicSpecialIDBySlug 解析可见专题 ID（供内容列表按专题过滤）。
func (s *Service) publicSpecialIDBySlug(ctx context.Context, slug string) (int64, bool, error) {
	slug = strings.TrimSpace(slug)
	if slug == "" {
		return 0, false, nil
	}
	var id int64
	rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_special"
		WHERE "deletetime" IS NULL AND "status"='normal' AND "diyname"=$1 LIMIT 1`, slug)
	if err != nil {
		return 0, false, dberr.Wrap(err, "查询专题失败")
	}
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, false, dberr.Wrap(err, "读取专题失败")
		}
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return 0, false, dberr.Wrap(iterErr, "查询专题失败")
		}
		return id, true, nil
	}
	iterErr := rows.Err()
	rows.Close()
	if iterErr != nil {
		return 0, false, dberr.Wrap(iterErr, "查询专题失败")
	}
	if num, err := strconv.ParseInt(slug, 10, 64); err == nil && num > 0 {
		rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_special"
			WHERE "deletetime" IS NULL AND "status"='normal' AND "id"=$1`, num)
		if err != nil {
			return 0, false, dberr.Wrap(err, "查询专题失败")
		}
		ok := rows.Next()
		if ok {
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return 0, false, dberr.Wrap(err, "读取专题失败")
			}
		}
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return 0, false, dberr.Wrap(iterErr, "查询专题失败")
		}
		return id, ok, nil
	}
	return 0, false, nil
}

// PublicSpecials 返回可见专题列表。
func (s *Service) PublicSpecials(ctx context.Context, limit int) ([]FrontSpecial, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	rows, err := database.QueryAs[FrontSpecial](ctx, s.DB, frontSpecialSelectSQL+
		` ORDER BY "id" DESC LIMIT `+strconv.Itoa(limit))
	if err != nil {
		return nil, dberr.Wrap(err, "查询专题列表失败")
	}
	out := make([]FrontSpecial, 0, len(rows))
	for i := range rows {
		s.fillSpecialURL(&rows[i])
		tags, err := s.loadSpecialTags(ctx, rows[i].TagIDs)
		if err != nil {
			return nil, err
		}
		rows[i].Tags = tags
		out = append(out, rows[i])
	}
	return out, nil
}

// publicSpecialRefsByCSV 按内容 special_ids 返回可见专题引用。
func (s *Service) publicSpecialRefsByCSV(ctx context.Context, csv string) ([]FrontSpecialRef, error) {
	parts := splitCSV(csv)
	if len(parts) == 0 {
		return nil, nil
	}
	nums := make([]int64, 0, len(parts))
	for _, p := range parts {
		if id, err := strconv.ParseInt(p, 10, 64); err == nil && id > 0 {
			nums = append(nums, id)
		}
	}
	if len(nums) == 0 {
		return nil, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("title",''),COALESCE("diyname",'')
		FROM "cms_special" WHERE "id"=ANY($1::bigint[]) AND "deletetime" IS NULL AND "status"='normal'`, nums)
	if err != nil {
		return nil, dberr.Wrap(err, "查询专题失败")
	}
	defer rows.Close()
	type ref struct {
		id      int64
		title   string
		diyname string
	}
	found := map[int64]ref{}
	for rows.Next() {
		var r ref
		if err := rows.Scan(&r.id, &r.title, &r.diyname); err != nil {
			return nil, dberr.Wrap(err, "读取专题失败")
		}
		found[r.id] = r
	}
	if err := rows.Err(); err != nil {
		return nil, dberr.Wrap(err, "查询专题失败")
	}
	out := make([]FrontSpecialRef, 0, len(found))
	for _, id := range nums {
		if r, ok := found[id]; ok {
			out = append(out, FrontSpecialRef{ID: r.id, Title: r.title, URL: SpecialURL(PageSlug(r.diyname, r.id))})
		}
	}
	return out, nil
}

// IncrementSpecialViews 专题浏览量 +1（仅前台 SSR 调用）。
func (s *Service) IncrementSpecialViews(ctx context.Context, id int64) error {
	if id <= 0 {
		return nil
	}
	_, err := s.DB.Exec(ctx, `UPDATE "cms_special" SET "views"="views"+1 WHERE "id"=$1 AND "deletetime" IS NULL AND "status"='normal'`, id)
	if err != nil {
		return dberr.Wrap(err, "更新专题浏览量失败")
	}
	return nil
}

// PublicBlocks 返回时间窗内可见区块；type/name 可选精确过滤。
func (s *Service) PublicBlocks(ctx context.Context, blockType, name string, limit int) ([]FrontBlock, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 100 {
		limit = 100
	}
	args := []any{}
	conds := []string{
		`"status"='normal'`,
		`("begintime" IS NULL OR "begintime" <= now())`,
		`("endtime" IS NULL OR "endtime" >= now())`,
	}
	if t := strings.TrimSpace(blockType); t != "" {
		args = append(args, t)
		conds = append(conds, `"type"=$`+strconv.Itoa(len(args)))
	}
	if n := strings.TrimSpace(name); n != "" {
		args = append(args, n)
		conds = append(conds, `"name"=$`+strconv.Itoa(len(args)))
	}
	args = append(args, limit)
	limitPH := `$` + strconv.Itoa(len(args))
	rows, err := database.QueryAs[FrontBlock](ctx, s.DB, `SELECT "id",COALESCE("type",'') AS type,
		COALESCE("name",'') AS name,COALESCE("title",'') AS title,COALESCE("image",'') AS image,
		COALESCE("url",'') AS url,COALESCE("content",'') AS content,COALESCE("weigh",0) AS weigh,
		COALESCE(to_char("begintime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS begintime,
		COALESCE(to_char("endtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS endtime
		FROM "cms_block" WHERE `+strings.Join(conds, " AND ")+` ORDER BY "weigh" DESC, "id" DESC LIMIT `+limitPH, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询区块失败")
	}
	for i := range rows {
		rows[i].Content = SanitizeHTML(rows[i].Content)
	}
	return rows, nil
}
