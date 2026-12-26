package cms

import (
	"context"
	"fmt"
	"strings"

	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

var tagListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"name":       {Kind: query.KindText},
	"nums":       {Kind: query.KindInt},
	"status":     {Kind: query.KindText},
	"createtime": {Kind: query.KindTime},
	"updatetime": {Kind: query.KindTime},
}

// TagList 分页查询标签。
func (s *Service) TagList(ctx context.Context, p query.Params) (int64, []map[string]any, error) {
	sql, err := query.Build(p, tagListFields, []string{"name"}, "id", "desc")
	if err != nil {
		return 0, nil, errs.NewError("cms.invalid", err.Error())
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	countSQL := `SELECT count(*)::bigint FROM "cms_tag"` + where
	rows, err := s.DB.Query(ctx, countSQL, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询标签总数失败")
	}
	var total int64
	if rows.Next() {
		_ = rows.Scan(&total)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询标签总数失败")
	}
	order := sql.OrderBy
	if order == "" {
		order = `"id" DESC`
	}
	args := append(append([]any{}, sql.Args...), sql.Limit, sql.Offset)
	listSQL := fmt.Sprintf(`SELECT "id",COALESCE("name",'') AS name,"nums",COALESCE("seotitle",'') AS seotitle,
		COALESCE("keywords",'') AS keywords,COALESCE("description",'') AS description,COALESCE("views",0) AS views,
		COALESCE("autolink",0) AS autolink,
		COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
		COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
		COALESCE("status",'normal') AS status
		FROM "cms_tag"%s ORDER BY %s LIMIT $%d OFFSET $%d`, where, order, len(sql.Args)+1, len(sql.Args)+2)
	listRows, err := s.DB.Query(ctx, listSQL, args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询标签失败")
	}
	defer listRows.Close()
	cols := listRows.Columns()
	out := make([]map[string]any, 0, sql.Limit)
	for listRows.Next() {
		vals, err := listRows.Values()
		if err != nil {
			return 0, nil, errs.Wrap(err, "internal_error", "读取标签失败")
		}
		m := make(map[string]any, len(cols))
		for i, c := range cols {
			m[c] = normalizeDBValue(vals[i])
		}
		out = append(out, m)
	}
	return total, out, listRows.Err()
}

// normalizeDBValue 把 pgx 返回值转为 JSON 友好类型。
func normalizeDBValue(v any) any {
	switch x := v.(type) {
	case nil:
		return nil
	case []byte:
		return string(x)
	case int32:
		return int64(x)
	case int16:
		return int64(x)
	default:
		if t, ok := x.(interface{ Format(string) string }); ok {
			_ = t
		}
		return formatAnyTime(x)
	}
}

// SaveTag 新增/编辑标签。
func (s *Service) SaveTag(ctx context.Context, in TagSaveInput) (int64, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 50 {
		return 0, errs.NewError("cms.invalid", "标签名称不能为空且不超过 50 字")
	}
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return 0, errs.NewError("cms.invalid", "标签状态非法")
	}
	rows, err := s.DB.Query(ctx, `SELECT "id" FROM "cms_tag" WHERE "name"=$1 AND "id"<>$2 LIMIT 1`, in.Name, in.ID)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "校验标签名称失败")
	}
	dup := rows.Next()
	rows.Close()
	if dup {
		return 0, errs.NewError("cms.invalid", "标签名称已经存在")
	}
	now := nowUTC()
	if in.ID > 0 {
		_, err := s.DB.Exec(ctx, `UPDATE "cms_tag" SET "name"=$2,"seotitle"=$3,"keywords"=$4,"description"=$5,
			"autolink"=$6,"status"=$7,"updatetime"=$8 WHERE "id"=$1`,
			in.ID, in.Name, in.SeoTitle, in.Keywords, in.Description, clamp01(in.AutoLink), in.Status, now)
		if err != nil {
			return 0, errs.Wrap(err, "internal_error", "更新标签失败")
		}
		return in.ID, nil
	}
	var id int64
	r, err := s.DB.Query(ctx, `INSERT INTO "cms_tag" ("name","nums","seotitle","keywords","description","autolink","createtime","updatetime","status")
		VALUES ($1,0,$2,$3,$4,$5,$6,$6,$7) RETURNING "id"`,
		in.Name, in.SeoTitle, in.Keywords, in.Description, clamp01(in.AutoLink), now, in.Status)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增标签失败")
	}
	if r.Next() {
		if err := r.Scan(&id); err != nil {
			r.Close()
			return 0, errs.Wrap(err, "internal_error", "读取标签 ID 失败")
		}
	}
	r.Close()
	if err := r.Err(); err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增标签失败")
	}
	return id, nil
}

// DeleteTags 删除标签并清理关联。
func (s *Service) DeleteTags(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要删除的标签")
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM "cms_taggable" WHERE "tag_id"=ANY($1::bigint[])`, ids); err != nil {
			return errs.Wrap(err, "internal_error", "删除标签关联失败")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM "cms_tag" WHERE "id"=ANY($1::bigint[])`, ids); err != nil {
			return errs.Wrap(err, "internal_error", "删除标签失败")
		}
		return nil
	})
}

// MultiUpdateTags 批量更新标签状态。
func (s *Service) MultiUpdateTags(ctx context.Context, ids []int64, fields map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要更新的标签")
	}
	sets := make([]string, 0, 3)
	args := []any{ids}
	idx := 2
	if v, ok := fields["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if st != "normal" && st != "hidden" {
			return errs.NewError("cms.invalid", "标签状态非法")
		}
		sets = append(sets, `"status"=$2`)
		args = append(args, st)
		idx = 3
	}
	if v, ok := fields["autolink"]; ok {
		sets = append(sets, `"autolink"=$`+itoa(idx))
		args = append(args, clamp01(toInt64(v)))
		idx++
	}
	if len(sets) == 0 {
		return errs.NewError("cms.invalid", "没有可更新的字段")
	}
	if _, err := s.DB.Exec(ctx, `UPDATE "cms_tag" SET `+strings.Join(sets, ",")+` WHERE "id"=ANY($1::bigint[])`, args...); err != nil {
		return errs.Wrap(err, "internal_error", "批量更新标签失败")
	}
	return nil
}

// TagSelectList 返回标签下拉/自动完成列表。
func (s *Service) TagSelectList(ctx context.Context, keyword string) ([]map[string]any, error) {
	keyword = strings.TrimSpace(keyword)
	var rows database.Rows
	var err error
	if keyword == "" {
		rows, err = s.DB.Query(ctx, `SELECT "id","name","nums" FROM "cms_tag" WHERE "status"='normal' ORDER BY "nums" DESC, "id" DESC LIMIT 50`)
	} else {
		rows, err = s.DB.Query(ctx, `SELECT "id","name","nums" FROM "cms_tag" WHERE "status"='normal' AND "name" ILIKE $1 ORDER BY "nums" DESC, "id" DESC LIMIT 50`, "%"+keyword+"%")
	}
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询标签失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, 16)
	for rows.Next() {
		var id, nums int64
		var name string
		if err := rows.Scan(&id, &name, &nums); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取标签失败")
		}
		out = append(out, map[string]any{"id": id, "name": name, "nums": nums})
	}
	return out, rows.Err()
}

// SyncArchiveTagsTx 按标签字符串同步 taggable 并重算受影响标签的 nums。
func (s *Service) SyncArchiveTagsTx(ctx context.Context, tx *database.Tx, archivesID int64, rawTags string) (string, error) {
	names := splitCSV(rawTags)
	// 截断超长标签名并去重。
	clean := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" {
			continue
		}
		if len([]rune(n)) > 50 {
			n = string([]rune(n)[:50])
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		clean = append(clean, n)
	}
	affected := map[int64]bool{}
	// 旧关联
	oldRows, err := tx.Query(ctx, `SELECT "tag_id" FROM "cms_taggable" WHERE "archives_id"=$1`, archivesID)
	if err != nil {
		return "", errs.Wrap(err, "internal_error", "查询标签关联失败")
	}
	for oldRows.Next() {
		var tid int64
		if err := oldRows.Scan(&tid); err == nil {
			affected[tid] = true
		}
	}
	oldRows.Close()
	if err := oldRows.Err(); err != nil {
		return "", errs.Wrap(err, "internal_error", "查询标签关联失败")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM "cms_taggable" WHERE "archives_id"=$1`, archivesID); err != nil {
		return "", errs.Wrap(err, "internal_error", "清理标签关联失败")
	}
	now := nowUTC()
	tagIDs := make([]int64, 0, len(clean))
	for _, name := range clean {
		rows, err := tx.Query(ctx, `INSERT INTO "cms_tag" ("name","nums","createtime","updatetime","status")
			VALUES ($1,0,$2,$2,'normal')
			ON CONFLICT ("name") DO UPDATE SET "updatetime"=EXCLUDED."updatetime"
			RETURNING "id"`, name, now)
		if err != nil {
			return "", errs.Wrap(err, "internal_error", "写入标签失败")
		}
		var tid int64
		if rows.Next() {
			if err := rows.Scan(&tid); err != nil {
				rows.Close()
				return "", errs.Wrap(err, "internal_error", "读取标签 ID 失败")
			}
		}
		rows.Close()
		if tid > 0 {
			tagIDs = append(tagIDs, tid)
			affected[tid] = true
			if _, err := tx.Exec(ctx, `INSERT INTO "cms_taggable" ("tag_id","archives_id","createtime")
				VALUES ($1,$2,$3) ON CONFLICT ("tag_id","archives_id") DO NOTHING`, tid, archivesID, now); err != nil {
				return "", errs.Wrap(err, "internal_error", "写入标签关联失败")
			}
		}
	}
	for tid := range affected {
		if _, err := tx.Exec(ctx, `UPDATE "cms_tag" SET "nums"=(
			SELECT count(*) FROM "cms_taggable" WHERE "tag_id"=$1
		) WHERE "id"=$1`, tid); err != nil {
			return "", errs.Wrap(err, "internal_error", "更新标签计数失败")
		}
	}
	return strings.Join(clean, ","), nil
}
