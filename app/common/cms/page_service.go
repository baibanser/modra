package cms

import (
	"context"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// Page 是单页模型（cms_page）。
type Page struct {
	ID          int64  `json:"id" db:"id"`
	CategoryID  int64  `json:"category_id" db:"category_id"`
	AdminID     int64  `json:"admin_id" db:"admin_id"`
	Type        string `json:"type" db:"type"`
	Title       string `json:"title" db:"title"`
	SeoTitle    string `json:"seotitle" db:"seotitle"`
	Keywords    string `json:"keywords" db:"keywords"`
	Description string `json:"description" db:"description"`
	Flag        string `json:"flag" db:"flag"`
	Image       string `json:"image" db:"image"`
	Content     string `json:"content" db:"content"`
	Icon        string `json:"icon" db:"icon"`
	Views       int64  `json:"views" db:"views"`
	Diyname     string `json:"diyname" db:"diyname"`
	ShowTpl     string `json:"showtpl" db:"showtpl"`
	Weigh       int64  `json:"weigh" db:"weigh"`
	Status      string `json:"status" db:"status"`
	CreateTime  string `json:"createtime" db:"createtime"`
	UpdateTime  string `json:"updatetime" db:"updatetime"`
	DeleteTime  string `json:"deletetime" db:"deletetime"`
}

// PageSaveInput 是单页新增/编辑入参。
type PageSaveInput struct {
	ID          int64  `json:"id"`
	CategoryID  int64  `json:"category_id"`
	Type        string `json:"type"`
	Title       string `json:"title"`
	SeoTitle    string `json:"seotitle"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Flag        string `json:"flag"`
	Image       string `json:"image"`
	Content     string `json:"content"`
	Icon        string `json:"icon"`
	Diyname     string `json:"diyname"`
	ShowTpl     string `json:"showtpl"`
	Weigh       int64  `json:"weigh"`
	Status      string `json:"status"`
}

// PageListParams 是单页列表查询参数。
type PageListParams struct {
	Query   query.Params
	Recycle bool
}

var pageListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"title":      {Kind: query.KindText},
	"diyname":    {Kind: query.KindText},
	"type":       {Kind: query.KindText},
	"status":     {Kind: query.KindText},
	"weigh":      {Kind: query.KindInt},
	"views":      {Kind: query.KindInt},
	"createtime": {Kind: query.KindTime},
}

const pageSelectSQL = `SELECT "id","category_id",COALESCE("admin_id",0) AS admin_id,COALESCE("type",'') AS type,
	COALESCE("title",'') AS title,COALESCE("seotitle",'') AS seotitle,COALESCE("keywords",'') AS keywords,
	COALESCE("description",'') AS description,COALESCE("flag",'') AS flag,COALESCE("image",'') AS image,
	COALESCE("content",'') AS content,COALESCE("icon",'') AS icon,COALESCE("views",0) AS views,
	COALESCE("diyname",'') AS diyname,COALESCE("showtpl",'') AS showtpl,COALESCE("weigh",0) AS weigh,
	COALESCE("status",'normal') AS status,
	COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
	COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
	COALESCE(to_char("deletetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS deletetime
	FROM "cms_page"`

// PageList 查询单页列表（支持回收站）。
func (s *Service) PageList(ctx context.Context, lp PageListParams) (int64, []Page, error) {
	fixed := []query.FixedCond{}
	if lp.Recycle {
		fixed = append(fixed, query.FixedCond{SQL: `"deletetime" IS NOT NULL`})
	} else {
		fixed = append(fixed, query.FixedCond{SQL: `"deletetime" IS NULL`})
	}
	sql, err := query.BuildWithFixed(lp.Query, pageListFields, []string{"title", "diyname"}, "weigh", "desc", fixed)
	if err != nil {
		return 0, nil, errs.NewError("cms.invalid", err.Error())
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	crows, err := s.DB.Query(ctx, `SELECT count(*)::bigint FROM "cms_page"`+where, sql.Args...)
	if err != nil {
		return 0, nil, dberr.Wrap(err, "查询单页总数失败")
	}
	var total int64
	if crows.Next() {
		_ = crows.Scan(&total)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return 0, nil, dberr.Wrap(err, "查询单页总数失败")
	}
	order := sql.OrderBy
	if order == "" {
		order = `"weigh" DESC, "id" DESC`
	} else if !strings.Contains(order, `"id"`) {
		order += ", \"id\" DESC"
	}
	listSQL := `SELECT "id","category_id",COALESCE("admin_id",0) AS admin_id,COALESCE("type",'') AS type,
		"title","seotitle","keywords","description","flag","image","icon","views","diyname","showtpl","weigh","status",
		'' AS content,
		COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
		COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
		COALESCE(to_char("deletetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS deletetime
		FROM "cms_page"` + where + ` ORDER BY ` + order + ` LIMIT ` + strconv.Itoa(sql.Limit) + ` OFFSET ` + strconv.Itoa(sql.Offset)
	rows, err := database.QueryAs[Page](ctx, s.DB, listSQL, sql.Args...)
	if err != nil {
		return 0, nil, dberr.Wrap(err, "查询单页失败")
	}
	return total, rows, nil
}

// GetPage 查询单页详情。
func (s *Service) GetPage(ctx context.Context, id int64) (*Page, error) {
	rows, err := database.QueryAs[Page](ctx, s.DB, pageSelectSQL+` WHERE "id"=$1`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询单页失败")
	}
	if len(rows) == 0 {
		return nil, errs.NewError("cms.not_found", "单页不存在")
	}
	return &rows[0], nil
}

func validatePageInput(in *PageSaveInput) error {
	in.Title = strings.TrimSpace(in.Title)
	in.Diyname = strings.TrimSpace(in.Diyname)
	in.Type = strings.TrimSpace(in.Type)
	in.Status = strings.TrimSpace(in.Status)
	if in.Title == "" {
		return errs.NewError("cms.invalid", "单页标题不能为空")
	}
	if len([]rune(in.Title)) > 50 {
		return errs.NewError("cms.invalid", "单页标题不能超过 50 字")
	}
	if len([]rune(in.Diyname)) > 100 {
		return errs.NewError("cms.invalid", "自定义名称不能超过 100 字")
	}
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return errs.NewError("cms.invalid", "单页状态非法")
	}
	if len([]rune(in.Flag)) > 100 || len([]rune(in.Image)) > 255 || len([]rune(in.Icon)) > 50 || len([]rune(in.ShowTpl)) > 50 {
		return errs.NewError("cms.invalid", "字段长度超出限制")
	}
	if len([]rune(in.SeoTitle)) > 255 || len([]rune(in.Keywords)) > 255 || len([]rune(in.Description)) > 255 {
		return errs.NewError("cms.invalid", "SEO 字段长度超出限制")
	}
	return nil
}

func (s *Service) pageDiynameExists(ctx context.Context, diyname string, excludeID int64) (bool, error) {
	if diyname == "" {
		return false, nil
	}
	rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_page" WHERE "diyname"=$1 AND "id"<>$2 LIMIT 1`, diyname, excludeID)
	if err != nil {
		return false, dberr.Wrap(err, "校验单页自定义名称失败")
	}
	defer rows.Close()
	return rows.Next(), rows.Err()
}

// SavePage 新增或编辑单页（in.ID > 0 编辑）。
func (s *Service) SavePage(ctx context.Context, actor Actor, in PageSaveInput) (int64, error) {
	if err := validatePageInput(&in); err != nil {
		return 0, err
	}
	dup, err := s.pageDiynameExists(ctx, in.Diyname, in.ID)
	if err != nil {
		return 0, err
	}
	if dup {
		return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
	}
	now := nowUTC()
	if in.ID > 0 {
		if _, err := s.GetPage(ctx, in.ID); err != nil {
			return 0, err
		}
		if _, err := s.DB.Exec(ctx, `UPDATE "cms_page" SET "category_id"=$2,"type"=$3,"title"=$4,"seotitle"=$5,"keywords"=$6,
			"description"=$7,"flag"=$8,"image"=$9,"content"=$10,"icon"=$11,"diyname"=$12,"showtpl"=$13,"weigh"=$14,
			"status"=$15,"updatetime"=$16 WHERE "id"=$1`,
			in.ID, in.CategoryID, in.Type, in.Title, in.SeoTitle, in.Keywords, in.Description, in.Flag, in.Image,
			in.Content, in.Icon, in.Diyname, in.ShowTpl, in.Weigh, in.Status, now); err != nil {
			if isUniqueViolation(err) {
				return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
			}
			return 0, dberr.Wrap(err, "更新单页失败")
		}
		s.InvalidatePublicChannelCache(ctx)
		return in.ID, nil
	}
	var id int64
	rows, err := s.DB.Query(ctx, `INSERT INTO "cms_page" ("category_id","admin_id","type","title","seotitle","keywords",
		"description","flag","image","content","icon","diyname","showtpl","weigh","status","createtime","updatetime")
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$16) RETURNING "id"`,
		in.CategoryID, actor.AdminID, in.Type, in.Title, in.SeoTitle, in.Keywords, in.Description, in.Flag, in.Image,
		in.Content, in.Icon, in.Diyname, in.ShowTpl, in.Weigh, in.Status, now)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
		}
		return 0, dberr.Wrap(err, "新增单页失败")
	}
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, dberr.Wrap(err, "读取单页 ID 失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, dberr.Wrap(err, "新增单页失败")
	}
	s.InvalidatePublicChannelCache(ctx)
	return id, nil
}

// SetPageDeleted 批量软删除（restore=false）或还原（restore=true）。
func (s *Service) SetPageDeleted(ctx context.Context, ids []int64, restore bool) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要操作的单页")
	}
	now := nowUTC()
	var err error
	if restore {
		_, err = s.DB.Exec(ctx, `UPDATE "cms_page" SET "deletetime"=NULL,"updatetime"=$2 WHERE "id"=ANY($1::bigint[])`, ids, now)
	} else {
		_, err = s.DB.Exec(ctx, `UPDATE "cms_page" SET "deletetime"=$2,"updatetime"=$2 WHERE "id"=ANY($1::bigint[])`, ids, now)
	}
	if err != nil {
		return dberr.Wrap(err, "更新单页回收站状态失败")
	}
	s.InvalidatePublicChannelCache(ctx)
	return nil
}

// DestroyPages 真实删除单页；被栏目 page 类型绑定时拒绝。
func (s *Service) DestroyPages(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要删除的单页")
	}
	for _, id := range ids {
		rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_channel" WHERE "type"='page' AND "linkid"=$1 LIMIT 1`, id)
		if err != nil {
			return dberr.Wrap(err, "校验单页栏目绑定失败")
		}
		bound := rows.Next()
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return dberr.Wrap(iterErr, "校验单页栏目绑定失败")
		}
		if bound {
			return errs.NewError("cms.invalid", "单页已被栏目绑定，无法删除")
		}
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM "cms_page" WHERE "id"=ANY($1::bigint[])`, ids); err != nil {
		return dberr.Wrap(err, "删除单页失败")
	}
	s.InvalidatePublicChannelCache(ctx)
	return nil
}

// MultiUpdatePages 批量更新单页（status/weigh/type）。
func (s *Service) MultiUpdatePages(ctx context.Context, ids []int64, fields map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要更新的单页")
	}
	sets := make([]string, 0, 4)
	args := []any{ids}
	idx := 2
	if v, ok := fields["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if st != "normal" && st != "hidden" {
			return errs.NewError("cms.invalid", "单页状态非法")
		}
		sets = append(sets, `"status"=$`+itoa(idx))
		args = append(args, st)
		idx++
	}
	if v, ok := fields["weigh"]; ok {
		sets = append(sets, `"weigh"=$`+itoa(idx))
		args = append(args, toInt64(v))
		idx++
	}
	if v, ok := fields["type"]; ok {
		sets = append(sets, `"type"=$`+itoa(idx))
		args = append(args, strings.TrimSpace(toString(v)))
		idx++
	}
	if len(sets) == 0 {
		return errs.NewError("cms.invalid", "没有可更新的字段")
	}
	sets = append(sets, `"updatetime"=$`+itoa(idx))
	args = append(args, nowUTC())
	if _, err := s.DB.Exec(ctx, `UPDATE "cms_page" SET `+strings.Join(sets, ",")+` WHERE "id"=ANY($1::bigint[])`, args...); err != nil {
		return dberr.Wrap(err, "批量更新单页失败")
	}
	s.InvalidatePublicChannelCache(ctx)
	return nil
}

// PageSelectList 返回单页下拉列表（供栏目绑定/后台选择）。
func (s *Service) PageSelectList(ctx context.Context, keyword string) ([]map[string]any, error) {
	args := []any{}
	where := ` WHERE "deletetime" IS NULL`
	if kw := strings.TrimSpace(keyword); kw != "" {
		args = append(args, "%"+escapeLikeFront(kw)+"%")
		where += ` AND ("title" ILIKE $1 ESCAPE '\' OR "diyname" ILIKE $1 ESCAPE '\')`
	}
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("title",'') AS title,COALESCE("diyname",'') AS diyname,COALESCE("status",'normal') AS status
		FROM "cms_page"`+where+` ORDER BY "weigh" DESC, "id" DESC LIMIT 200`, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询单页列表失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, 16)
	for rows.Next() {
		var id int64
		var title, diyname, status string
		if err := rows.Scan(&id, &title, &diyname, &status); err != nil {
			return nil, dberr.Wrap(err, "读取单页列表失败")
		}
		out = append(out, map[string]any{"id": id, "title": title, "name": title, "diyname": diyname, "status": status})
	}
	return out, rows.Err()
}

// pageExists 判断单页是否存在且未删除。
func (s *Service) pageExists(ctx context.Context, id int64) (bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT 1 FROM "cms_page" WHERE "id"=$1 AND "deletetime" IS NULL`, id)
	if err != nil {
		return false, dberr.Wrap(err, "查询单页失败")
	}
	defer rows.Close()
	ok := rows.Next()
	return ok, rows.Err()
}
