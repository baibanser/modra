package cms

import (
	"context"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// SearchLog 是搜索记录模型（cms_search_log）。
type SearchLog struct {
	ID         int64  `json:"id" db:"id"`
	Keywords   string `json:"keywords" db:"keywords"`
	Nums       int64  `json:"nums" db:"nums"`
	CreateTime string `json:"createtime" db:"createtime"`
	Status     string `json:"status" db:"status"`
}

var searchLogListFields = map[string]query.Field{
	"id":         {Kind: query.KindInt},
	"keywords":   {Kind: query.KindText},
	"nums":       {Kind: query.KindInt},
	"status":     {Kind: query.KindText},
	"createtime": {Kind: query.KindTime},
}

// SearchLogList 查询搜索记录列表（按次数降序）。
func (s *Service) SearchLogList(ctx context.Context, p query.Params) (int64, []SearchLog, error) {
	sql, err := query.Build(p, searchLogListFields, []string{"keywords"}, "nums", "desc")
	if err != nil {
		return 0, nil, errs.NewError("cms.invalid", err.Error())
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	crows, err := s.DB.Query(ctx, `SELECT count(*)::bigint FROM "cms_search_log"`+where, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询搜索记录总数失败")
	}
	var total int64
	if crows.Next() {
		_ = crows.Scan(&total)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询搜索记录总数失败")
	}
	order := sql.OrderBy
	if order == "" {
		order = `"nums" DESC, "id" DESC`
	} else if !strings.Contains(order, `"id"`) {
		order += ", \"id\" DESC"
	}
	listSQL := `SELECT "id",COALESCE("keywords",'') AS keywords,"nums",
		COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
		COALESCE("status",'hidden') AS status
		FROM "cms_search_log"` + where + ` ORDER BY ` + order +
		` LIMIT ` + strconv.Itoa(sql.Limit) + ` OFFSET ` + strconv.Itoa(sql.Offset)
	rows, err := database.QueryAs[SearchLog](ctx, s.DB, listSQL, sql.Args...)
	if err != nil {
		return 0, nil, errs.Wrap(err, "internal_error", "查询搜索记录失败")
	}
	return total, rows, nil
}

// DeleteSearchLogs 批量删除搜索记录。
func (s *Service) DeleteSearchLogs(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要删除的搜索记录")
	}
	if _, err := s.DB.Exec(ctx, `DELETE FROM "cms_search_log" WHERE "id"=ANY($1::bigint[])`, ids); err != nil {
		return errs.Wrap(err, "internal_error", "删除搜索记录失败")
	}
	return nil
}

// ClearSearchLogs 清空全部搜索记录。
func (s *Service) ClearSearchLogs(ctx context.Context) error {
	if _, err := s.DB.Exec(ctx, `DELETE FROM "cms_search_log"`); err != nil {
		return errs.Wrap(err, "internal_error", "清空搜索记录失败")
	}
	return nil
}
