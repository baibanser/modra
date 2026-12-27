package service

import (
	"context"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/errs"
)

var logListFields = map[string]query.Field{
	"username":   {Kind: query.KindText},
	"title":      {Kind: query.KindText},
	"url":        {Kind: query.KindText},
	"ip":         {Kind: query.KindText},
	"admin_id":   {Kind: query.KindInt},
	"createtime": {Kind: query.KindTime},
}

// LogListResult 是管理员日志列表结果。
type LogListResult struct {
	Total int64            `json:"total"`
	Rows  []map[string]any `json:"rows"`
}

// List 分页查询管理员日志（默认 createtime DESC, id DESC）。
func (s *LogService) List(ctx context.Context, p query.Params) (*LogListResult, error) {
	return s.list(ctx, p, nil)
}

// ListByAdmin 仅查询指定管理员的日志（固定 admin_id 条件，客户端 filter/op 无法覆盖归属）。
func (s *LogService) ListByAdmin(ctx context.Context, adminID int64, p query.Params) (*LogListResult, error) {
	if adminID <= 0 {
		return nil, errs.NewError("invalid_argument", "参数错误")
	}
	return s.list(ctx, p, []query.FixedCond{{SQL: `"admin_id" = ?`, Args: []any{adminID}}})
}

func (s *LogService) list(ctx context.Context, p query.Params, fixed []query.FixedCond) (*LogListResult, error) {
	sql, err := query.BuildWithFixed(p, logListFields, []string{"username", "title", "url", "ip"}, "createtime", "desc", fixed)
	if err != nil {
		return nil, err
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	var total int64
	rows, err := s.db.Query(ctx, `SELECT count(*)::bigint FROM "admin_log"`+where, sql.Args...)
	if err != nil {
		return nil, dberr.Wrap(err, "统计管理员日志失败")
	}
	if rows.Next() {
		if err := rows.Scan(&total); err != nil {
			rows.Close()
			return nil, dberr.Wrap(err, "读取管理员日志数量失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	args := append([]any{}, sql.Args...)
	limitPh := addArg(&args, sql.Limit)
	offsetPh := addArg(&args, sql.Offset)
	q := `SELECT "id","admin_id",COALESCE("username",''),COALESCE("title",''),COALESCE("url",''),COALESCE("ip",''),COALESCE("useragent",''),"createtime"
		FROM "admin_log"` + where + ` ORDER BY ` + sql.OrderBy + `, "id" DESC LIMIT ` + limitPh + ` OFFSET ` + offsetPh
	list, err := s.db.Query(ctx, q, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询管理员日志失败")
	}
	defer list.Close()
	out := make([]map[string]any, 0, sql.Limit)
	for list.Next() {
		var id, adminID int64
		var username, title, url, ip, ua string
		var ct *time.Time
		if err := list.Scan(&id, &adminID, &username, &title, &url, &ip, &ua, &ct); err != nil {
			return nil, dberr.Wrap(err, "读取管理员日志失败")
		}
		out = append(out, map[string]any{
			"id": id, "admin_id": adminID, "username": username, "title": title, "url": url,
			"ip": ip, "useragent": ua, "createtime": unixOrNil(ct),
		})
	}
	return &LogListResult{Total: total, Rows: out}, list.Err()
}

// Detail 返回单条日志详情（content 为 JSON 文本，前端格式化展示）。
func (s *LogService) Detail(ctx context.Context, id int64) (map[string]any, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","admin_id",COALESCE("username",''),COALESCE("title",''),COALESCE("url",''),
		COALESCE("content",''),COALESCE("ip",''),COALESCE("useragent",''),"createtime" FROM "admin_log" WHERE "id"=$1 LIMIT 1`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询日志详情失败")
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, dberr.Wrap(err, "查询日志详情失败")
		}
		return nil, errs.ErrNotFound.WithMessage("未找到记录")
	}
	var rid, adminID int64
	var username, title, url, content, ip, ua string
	var ct *time.Time
	if err := rows.Scan(&rid, &adminID, &username, &title, &url, &content, &ip, &ua, &ct); err != nil {
		return nil, dberr.Wrap(err, "读取日志详情失败")
	}
	if err := rows.Err(); err != nil {
		return nil, dberr.Wrap(err, "读取日志详情失败")
	}
	return map[string]any{
		"id": rid, "admin_id": adminID, "username": username, "title": title, "url": url,
		"content": content, "ip": ip, "useragent": ua, "createtime": unixOrNil(ct),
	}, nil
}

// Delete 删除日志：all=true 清空，否则按 ids 删除；返回影响行数。
func (s *LogService) Delete(ctx context.Context, ids []int64, all bool) (int64, error) {
	if all {
		r, err := s.db.Exec(ctx, `DELETE FROM "admin_log"`)
		if err != nil {
			return 0, dberr.Wrap(err, "清空管理员日志失败")
		}
		return r.RowsAffected(), nil
	}
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	r, err := s.db.Exec(ctx, `DELETE FROM "admin_log" WHERE "id" = ANY($1::bigint[])`, ids)
	if err != nil {
		return 0, dberr.Wrap(err, "删除管理员日志失败")
	}
	return r.RowsAffected(), nil
}

func addArg(args *[]any, v any) string {
	*args = append(*args, v)
	return "$" + itoa(len(*args))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [20]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}

func unixOrNil(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Unix()
}
