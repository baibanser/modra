package cms

import (
	"context"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// Block 是区块模型（cms_block）。
type Block struct {
	ID         int64  `json:"id" db:"id"`
	Type       string `json:"type" db:"type"`
	Name       string `json:"name" db:"name"`
	Title      string `json:"title" db:"title"`
	Image      string `json:"image" db:"image"`
	URL        string `json:"url" db:"url"`
	Content    string `json:"content" db:"content"`
	Weigh      int64  `json:"weigh" db:"weigh"`
	BeginTime  string `json:"begintime" db:"begintime"`
	EndTime    string `json:"endtime" db:"endtime"`
	Status     string `json:"status" db:"status"`
	CreateTime string `json:"createtime" db:"createtime"`
	UpdateTime string `json:"updatetime" db:"updatetime"`
}

// BlockSaveInput 是区块新增/编辑入参。
type BlockSaveInput struct {
	ID        int64  `json:"id"`
	Type      string `json:"type"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	Image     string `json:"image"`
	URL       string `json:"url"`
	Content   string `json:"content"`
	Weigh     int64  `json:"weigh"`
	BeginTime string `json:"begintime"`
	EndTime   string `json:"endtime"`
	Status    string `json:"status"`
}

// BlockListParams 是区块列表查询参数。
type BlockListParams struct {
	Query query.Params
}

var blockListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"type":       {Kind: query.KindText},
	"name":       {Kind: query.KindText},
	"title":      {Kind: query.KindText},
	"status":     {Kind: query.KindText},
	"weigh":      {Kind: query.KindInt},
	"createtime": {Kind: query.KindTime},
	"begintime":  {Kind: query.KindTime},
	"endtime":    {Kind: query.KindTime},
}

const blockSelectSQL = `SELECT "id",COALESCE("type",'') AS type,COALESCE("name",'') AS name,COALESCE("title",'') AS title,
	COALESCE("image",'') AS image,COALESCE("url",'') AS url,COALESCE("content",'') AS content,COALESCE("weigh",0) AS weigh,
	COALESCE(to_char("begintime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS begintime,
	COALESCE(to_char("endtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS endtime,
	COALESCE("status",'normal') AS status,
	COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
	COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime
	FROM "cms_block"`

// BlockList 查询区块列表。
func (s *Service) BlockList(ctx context.Context, lp BlockListParams) (int64, []Block, error) {
	sql, err := query.Build(lp.Query, blockListFields, []string{"type", "name", "title"}, "weigh", "desc")
	if err != nil {
		return 0, nil, errs.NewError("cms.invalid", err.Error())
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	crows, err := s.DB.Query(ctx, `SELECT count(*)::bigint FROM "cms_block"`+where, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询区块总数失败")
	}
	var total int64
	if crows.Next() {
		_ = crows.Scan(&total)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询区块总数失败")
	}
	order := sql.OrderBy
	if order == "" {
		order = `"weigh" DESC, "id" DESC`
	} else if !strings.Contains(order, `"id"`) {
		order += ", \"id\" DESC"
	}
	listSQL := `SELECT "id",COALESCE("type",'') AS type,COALESCE("name",'') AS name,COALESCE("title",'') AS title,
		COALESCE("image",'') AS image,COALESCE("url",'') AS url,COALESCE("content",'') AS content,COALESCE("weigh",0) AS weigh,
		COALESCE(to_char("begintime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS begintime,
		COALESCE(to_char("endtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS endtime,
		COALESCE("status",'normal') AS status,
		COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
		COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime
		FROM "cms_block"` + where + ` ORDER BY ` + order + ` LIMIT ` + strconv.Itoa(sql.Limit) + ` OFFSET ` + strconv.Itoa(sql.Offset)
	rows, err := database.QueryAs[Block](ctx, s.DB, listSQL, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询区块失败")
	}
	return total, rows, nil
}

// GetBlock 查询区块详情。
func (s *Service) GetBlock(ctx context.Context, id int64) (*Block, error) {
	rows, err := database.QueryAs[Block](ctx, s.DB, blockSelectSQL+` WHERE "id"=$1`, id)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询区块失败")
	}
	if len(rows) == 0 {
		return nil, errs.NewError("cms.not_found", "区块不存在")
	}
	return &rows[0], nil
}

func parseOptionalTimePtr(raw string) (*time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil, nil
	}
	t, err := parseInputTime(raw)
	if err != nil {
		return nil, errs.NewError("cms.invalid", "时间格式非法")
	}
	if t.IsZero() {
		return nil, nil
	}
	return &t, nil
}

// SaveBlock 新增或编辑区块。
func (s *Service) SaveBlock(ctx context.Context, in BlockSaveInput) (int64, error) {
	in.Type = strings.TrimSpace(in.Type)
	in.Name = strings.TrimSpace(in.Name)
	in.Title = strings.TrimSpace(in.Title)
	in.Status = strings.TrimSpace(in.Status)
	if in.Name == "" {
		return 0, errs.NewError("cms.invalid", "区块标识不能为空")
	}
	if len([]rune(in.Name)) > 50 {
		return 0, errs.NewError("cms.invalid", "区块标识不能超过 50 字")
	}
	if in.Title == "" {
		in.Title = in.Name
	}
	if len([]rune(in.Title)) > 100 || len([]rune(in.Type)) > 30 || len([]rune(in.Image)) > 255 || len([]rune(in.URL)) > 255 {
		return 0, errs.NewError("cms.invalid", "字段长度超出限制")
	}
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return 0, errs.NewError("cms.invalid", "区块状态非法")
	}
	// 区块名非空唯一（0014 已建部分唯一索引）；不校验空名。
	rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_block" WHERE "name"=$1 AND "id"<>$2 LIMIT 1`, in.Name, in.ID)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "校验区块标识失败")
	}
	dup := rows.Next()
	rows.Close()
	if dup {
		return 0, errs.NewError("cms.invalid", "区块标识已经存在")
	}
	begin, err := parseOptionalTimePtr(in.BeginTime)
	if err != nil {
		return 0, err
	}
	end, err := parseOptionalTimePtr(in.EndTime)
	if err != nil {
		return 0, err
	}
	if begin != nil && end != nil && begin.After(*end) {
		return 0, errs.NewError("cms.invalid", "开始时间不能晚于结束时间")
	}
	// parsetpl 固定为 0：不做模板解析/脚本执行。
	now := nowUTC()
	if in.ID > 0 {
		if _, err := s.GetBlock(ctx, in.ID); err != nil {
			return 0, err
		}
		if _, err := s.DB.Exec(ctx, `UPDATE "cms_block" SET "type"=$2,"name"=$3,"title"=$4,"image"=$5,"url"=$6,
			"content"=$7,"parsetpl"=0,"weigh"=$8,"begintime"=$9,"endtime"=$10,"status"=$11,"updatetime"=$12 WHERE "id"=$1`,
			in.ID, in.Type, in.Name, in.Title, in.Image, in.URL, in.Content, in.Weigh, begin, end, in.Status, now); err != nil {
			if isUniqueViolation(err) {
				return 0, errs.NewError("cms.invalid", "区块标识已经存在")
			}
			return 0, errs.Wrap(err, "internal_error", "更新区块失败")
		}
		return in.ID, nil
	}
	var id int64
	rows, err = s.DB.Query(ctx, `INSERT INTO "cms_block" ("type","name","title","image","url","content","parsetpl","weigh",
		"begintime","endtime","status","createtime","updatetime")
		VALUES ($1,$2,$3,$4,$5,$6,0,$7,$8,$9,$10,$11,$11) RETURNING "id"`,
		in.Type, in.Name, in.Title, in.Image, in.URL, in.Content, in.Weigh, begin, end, in.Status, now)
	if err != nil {
		if isUniqueViolation(err) {
			return 0, errs.NewError("cms.invalid", "区块标识已经存在")
		}
		return 0, errs.Wrap(err, "internal_error", "新增区块失败")
	}
	if rows.Next() {
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, errs.Wrap(err, "internal_error", "读取区块 ID 失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增区块失败")
	}
	return id, nil
}

// DeleteBlocks 删除区块（区块表无软删除，直接物理删除）。
func (s *Service) DeleteBlocks(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要删除的区块")
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM "cms_block" WHERE "id"=ANY($1::bigint[])`, ids); err != nil {
		return errs.Wrap(err, "internal_error", "删除区块失败")
	}
	return nil
}

// MultiUpdateBlocks 批量更新区块（status/weigh/type）。
func (s *Service) MultiUpdateBlocks(ctx context.Context, ids []int64, fields map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要更新的区块")
	}
	sets := make([]string, 0, 4)
	args := []any{ids}
	idx := 2
	if v, ok := fields["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if st != "normal" && st != "hidden" {
			return errs.NewError("cms.invalid", "区块状态非法")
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
	if len(sets) == 0 {
		return errs.NewError("cms.invalid", "没有可更新的字段")
	}
	sets = append(sets, `"updatetime"=$`+itoa(idx))
	args = append(args, nowUTC())
	if _, err := s.DB.Exec(ctx, `UPDATE "cms_block" SET `+strings.Join(sets, ",")+` WHERE "id"=ANY($1::bigint[])`, args...); err != nil {
		return errs.Wrap(err, "internal_error", "批量更新区块失败")
	}
	return nil
}

// BlockTypes 返回已使用的区块类型列表（去重、非空）。
func (s *Service) BlockTypes(ctx context.Context) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT "type" FROM "cms_block" WHERE COALESCE("type",'')<>'' ORDER BY "type"`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询区块类型失败")
	}
	defer rows.Close()
	out := make([]string, 0, 8)
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取区块类型失败")
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
