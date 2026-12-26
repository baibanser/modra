package cms

import (
	"context"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// Special 是专题模型（cms_special）。
type Special struct {
	ID          int64  `json:"id" db:"id"`
	AdminID     int64  `json:"admin_id" db:"admin_id"`
	Title       string `json:"title" db:"title"`
	TagIDs      string `json:"tag_ids" db:"tag_ids"`
	Flag        string `json:"flag" db:"flag"`
	Label       string `json:"label" db:"label"`
	Image       string `json:"image" db:"image"`
	Banner      string `json:"banner" db:"banner"`
	Diyname     string `json:"diyname" db:"diyname"`
	SeoTitle    string `json:"seotitle" db:"seotitle"`
	Keywords    string `json:"keywords" db:"keywords"`
	Description string `json:"description" db:"description"`
	Intro       string `json:"intro" db:"intro"`
	Views       int64  `json:"views" db:"views"`
	Template    string `json:"template" db:"template"`
	Status      string `json:"status" db:"status"`
	CreateTime  string `json:"createtime" db:"createtime"`
	UpdateTime  string `json:"updatetime" db:"updatetime"`
	DeleteTime  string `json:"deletetime" db:"deletetime"`
}

// SpecialSaveInput 是专题新增/编辑入参。
type SpecialSaveInput struct {
	ID          int64  `json:"id"`
	Title       string `json:"title"`
	TagIDs      string `json:"tag_ids"`
	Flag        string `json:"flag"`
	Label       string `json:"label"`
	Image       string `json:"image"`
	Banner      string `json:"banner"`
	Diyname     string `json:"diyname"`
	SeoTitle    string `json:"seotitle"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Intro       string `json:"intro"`
	Template    string `json:"template"`
	Status      string `json:"status"`
}

// SpecialListParams 是专题列表查询参数。
type SpecialListParams struct {
	Query   query.Params
	Recycle bool
}

var specialListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"title":      {Kind: query.KindText},
	"diyname":    {Kind: query.KindText},
	"label":      {Kind: query.KindText},
	"status":     {Kind: query.KindText},
	"views":      {Kind: query.KindInt},
	"createtime": {Kind: query.KindTime},
}

const specialSelectSQL = `SELECT "id",COALESCE("admin_id",0) AS admin_id,COALESCE("title",'') AS title,
	COALESCE("tag_ids",'') AS tag_ids,COALESCE("flag",'') AS flag,COALESCE("label",'') AS label,
	COALESCE("image",'') AS image,COALESCE("banner",'') AS banner,COALESCE("diyname",'') AS diyname,
	COALESCE("seotitle",'') AS seotitle,COALESCE("keywords",'') AS keywords,COALESCE("description",'') AS description,
	COALESCE("intro",'') AS intro,COALESCE("views",0) AS views,COALESCE("template",'') AS template,
	COALESCE("status",'normal') AS status,
	COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
	COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
	COALESCE(to_char("deletetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS deletetime
	FROM "cms_special"`

// SpecialList 查询专题列表（支持回收站）。
func (s *Service) SpecialList(ctx context.Context, lp SpecialListParams) (int64, []Special, error) {
	fixed := []query.FixedCond{}
	if lp.Recycle {
		fixed = append(fixed, query.FixedCond{SQL: `"deletetime" IS NOT NULL`})
	} else {
		fixed = append(fixed, query.FixedCond{SQL: `"deletetime" IS NULL`})
	}
	sql, err := query.BuildWithFixed(lp.Query, specialListFields, []string{"title", "diyname", "label"}, "id", "desc", fixed)
	if err != nil {
		return 0, nil, errs.NewError("cms.invalid", err.Error())
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	crows, err := s.DB.Query(ctx, `SELECT count(*)::bigint FROM "cms_special"`+where, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询专题总数失败")
	}
	var total int64
	if crows.Next() {
		_ = crows.Scan(&total)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询专题总数失败")
	}
	order := sql.OrderBy
	if order == "" {
		order = `"id" DESC`
	}
	listSQL := `SELECT "id",COALESCE("admin_id",0) AS admin_id,COALESCE("title",'') AS title,
		COALESCE("tag_ids",'') AS tag_ids,COALESCE("flag",'') AS flag,COALESCE("label",'') AS label,
		COALESCE("image",'') AS image,COALESCE("banner",'') AS banner,COALESCE("diyname",'') AS diyname,
		COALESCE("seotitle",'') AS seotitle,COALESCE("keywords",'') AS keywords,COALESCE("description",'') AS description,
		COALESCE("intro",'') AS intro,COALESCE("views",0) AS views,COALESCE("template",'') AS template,
		COALESCE("status",'normal') AS status,
		COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
		COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
		COALESCE(to_char("deletetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS deletetime
		FROM "cms_special"` + where + ` ORDER BY ` + order + ` LIMIT ` + strconv.Itoa(sql.Limit) + ` OFFSET ` + strconv.Itoa(sql.Offset)
	rows, err := database.QueryAs[Special](ctx, s.DB, listSQL, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询专题失败")
	}
	return total, rows, nil
}

// GetSpecial 查询专题详情。
func (s *Service) GetSpecial(ctx context.Context, id int64) (*Special, error) {
	rows, err := database.QueryAs[Special](ctx, s.DB, specialSelectSQL+` WHERE "id"=$1`, id)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询专题失败")
	}
	if len(rows) == 0 {
		return nil, errs.NewError("cms.not_found", "专题不存在")
	}
	return &rows[0], nil
}

func (s *Service) validateTagIDs(ctx context.Context, raw string) (string, error) {
	ids := splitCSV(raw)
	out := make([]string, 0, len(ids))
	for _, part := range ids {
		id, err := strconv.ParseInt(part, 10, 64)
		if err != nil || id <= 0 {
			return "", errs.NewError("cms.invalid", "专题标签参数非法")
		}
		rows, err := s.DB.Query(ctx, `SELECT 1 FROM "cms_tag" WHERE "id"=$1`, id)
		if err != nil {
			return "", errs.Wrap(err, "internal_error", "校验专题标签失败")
		}
		ok := rows.Next()
		rows.Close()
		if err := rows.Err(); err != nil {
			return "", errs.Wrap(err, "internal_error", "校验专题标签失败")
		}
		if !ok {
			return "", errs.NewError("cms.invalid", "专题标签不存在")
		}
		out = append(out, part)
	}
	return strings.Join(out, ","), nil
}

// SaveSpecial 新增或编辑专题（in.ID > 0 编辑）。
func (s *Service) SaveSpecial(ctx context.Context, actor Actor, in SpecialSaveInput) (int64, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Diyname = strings.TrimSpace(in.Diyname)
	in.Status = strings.TrimSpace(in.Status)
	if in.Title == "" {
		return 0, errs.NewError("cms.invalid", "专题标题不能为空")
	}
	if len([]rune(in.Title)) > 100 {
		return 0, errs.NewError("cms.invalid", "专题标题不能超过 100 字")
	}
	if len([]rune(in.Diyname)) > 100 {
		return 0, errs.NewError("cms.invalid", "自定义名称不能超过 100 字")
	}
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return 0, errs.NewError("cms.invalid", "专题状态非法")
	}
	if len([]rune(in.Label)) > 50 || len([]rune(in.Keywords)) > 100 || len([]rune(in.Template)) > 100 {
		return 0, errs.NewError("cms.invalid", "字段长度超出限制")
	}
	if len([]rune(in.SeoTitle)) > 255 || len([]rune(in.Description)) > 255 || len([]rune(in.Intro)) > 255 ||
		len([]rune(in.Image)) > 255 || len([]rune(in.Banner)) > 255 || len([]rune(in.Flag)) > 100 {
		return 0, errs.NewError("cms.invalid", "字段长度超出限制")
	}
	if len([]rune(in.TagIDs)) > 1500 {
		return 0, errs.NewError("cms.invalid", "标签集合过长")
	}
	tagIDs, err := s.validateTagIDs(ctx, in.TagIDs)
	if err != nil {
		return 0, err
	}
	in.TagIDs = tagIDs
	if in.Diyname != "" {
		rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_special" WHERE "diyname"=$1 AND "id"<>$2 LIMIT 1`, in.Diyname, in.ID)
		if err != nil {
			return 0, errs.Wrap(err, "internal_error", "校验专题自定义名称失败")
		}
		dup := rows.Next()
		rows.Close()
		if dup {
			return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
		}
	}
	now := nowUTC()
	if in.ID > 0 {
		if _, err := s.GetSpecial(ctx, in.ID); err != nil {
			return 0, err
		}
		if _, err := s.DB.Exec(ctx, `UPDATE "cms_special" SET "title"=$2,"tag_ids"=$3,"flag"=$4,"label"=$5,"image"=$6,
			"banner"=$7,"diyname"=$8,"seotitle"=$9,"keywords"=$10,"description"=$11,"intro"=$12,"template"=$13,
			"status"=$14,"updatetime"=$15 WHERE "id"=$1`,
			in.ID, in.Title, in.TagIDs, in.Flag, in.Label, in.Image, in.Banner, in.Diyname, in.SeoTitle, in.Keywords,
			in.Description, in.Intro, in.Template, in.Status, now); err != nil {
			if isUniqueViolation(err) {
				return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
			}
			return 0, errs.Wrap(err, "internal_error", "更新专题失败")
		}
		return in.ID, nil
	}
	var id int64
	rows, err := s.DB.Query(ctx, `INSERT INTO "cms_special" ("admin_id","title","tag_ids","flag","label","image","banner",
		"diyname","seotitle","keywords","description","intro","template","status","createtime","updatetime")
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$15) RETURNING "id"`,
		actor.AdminID, in.Title, in.TagIDs, in.Flag, in.Label, in.Image, in.Banner, in.Diyname, in.SeoTitle, in.Keywords,
		in.Description, in.Intro, in.Template, in.Status, now)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
		}
		return 0, errs.Wrap(err, "internal_error", "新增专题失败")
	}
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, errs.Wrap(err, "internal_error", "读取专题 ID 失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增专题失败")
	}
	return id, nil
}

// SetSpecialDeleted 批量软删除/还原专题。
func (s *Service) SetSpecialDeleted(ctx context.Context, ids []int64, restore bool) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要操作的专题")
	}
	now := nowUTC()
	var err error
	if restore {
		_, err = s.DB.Exec(ctx, `UPDATE "cms_special" SET "deletetime"=NULL,"updatetime"=$2 WHERE "id"=ANY($1::bigint[])`, ids, now)
	} else {
		_, err = s.DB.Exec(ctx, `UPDATE "cms_special" SET "deletetime"=$2,"updatetime"=$2 WHERE "id"=ANY($1::bigint[])`, ids, now)
	}
	if err != nil {
		return errs.Wrap(err, "internal_error", "更新专题回收站状态失败")
	}
	return nil
}

// DestroySpecials 真实删除专题，并清理内容 special_ids 中对这些专题的引用。
func (s *Service) DestroySpecials(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要删除的专题")
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for _, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE "cms_archives"
				SET "special_ids"=array_to_string(array_remove(string_to_array(COALESCE("special_ids",''), ','), $1), ',')
				WHERE $1 = ANY(string_to_array(COALESCE("special_ids",''), ','))`, strconv.FormatInt(id, 10)); err != nil {
				return errs.Wrap(err, "internal_error", "清理内容专题引用失败")
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM "cms_special" WHERE "id"=ANY($1::bigint[])`, ids); err != nil {
			return errs.Wrap(err, "internal_error", "删除专题失败")
		}
		return nil
	})
}

// MultiUpdateSpecials 批量更新专题（status）。
func (s *Service) MultiUpdateSpecials(ctx context.Context, ids []int64, fields map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要更新的专题")
	}
	sets := make([]string, 0, 3)
	args := []any{ids}
	idx := 2
	if v, ok := fields["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if st != "normal" && st != "hidden" {
			return errs.NewError("cms.invalid", "专题状态非法")
		}
		sets = append(sets, `"status"=$`+itoa(idx))
		args = append(args, st)
		idx++
	}
	if len(sets) == 0 {
		return errs.NewError("cms.invalid", "没有可更新的字段")
	}
	sets = append(sets, `"updatetime"=$`+itoa(idx))
	args = append(args, nowUTC())
	if _, err := s.DB.Exec(ctx, `UPDATE "cms_special" SET `+strings.Join(sets, ",")+` WHERE "id"=ANY($1::bigint[])`, args...); err != nil {
		return errs.Wrap(err, "internal_error", "批量更新专题失败")
	}
	return nil
}

// SpecialSelectList 返回专题下拉列表。
func (s *Service) SpecialSelectList(ctx context.Context, keyword string) ([]map[string]any, error) {
	args := []any{}
	where := ` WHERE "deletetime" IS NULL`
	if kw := strings.TrimSpace(keyword); kw != "" {
		args = append(args, "%"+escapeLikeFront(kw)+"%")
		where += ` AND ("title" ILIKE $1 ESCAPE '\' OR "diyname" ILIKE $1 ESCAPE '\')`
	}
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("title",'') AS title,COALESCE("diyname",'') AS diyname,COALESCE("status",'normal') AS status
		FROM "cms_special"`+where+` ORDER BY "id" DESC LIMIT 200`, args...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询专题列表失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, 16)
	for rows.Next() {
		var id int64
		var title, diyname, status string
		if err := rows.Scan(&id, &title, &diyname, &status); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取专题列表失败")
		}
		out = append(out, map[string]any{"id": id, "title": title, "name": title, "diyname": diyname, "status": status})
	}
	return out, rows.Err()
}
