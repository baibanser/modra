package cms

import (
	"context"
	"strings"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/errs"
)

// elementFields 是 check_element_available 允许校验的表/字段白名单。
var elementFields = map[string]map[string]bool{
	"cms_model":    {"table": true, "name": true},
	"cms_channel":  {"diyname": true, "name": true},
	"cms_tag":      {"name": true},
	"cms_archives": {"diyname": true},
	"cms_page":     {"diyname": true, "title": true},
	"cms_special":  {"diyname": true, "title": true},
	"cms_block":    {"name": true, "title": true},
}

// ElementAvailable 校验表字段值是否可用（不存在则返回 true）。
// 栏目/内容的 diyname 为空时视作可用（PG 部分唯一索引仅对非空生效）。
func (s *Service) ElementAvailable(ctx context.Context, table, field, value string, excludeID int64) (bool, error) {
	fields, ok := elementFields[table]
	if !ok || !fields[field] {
		return false, errs.NewError("cms.invalid", "不支持的校验字段")
	}
	value = strings.TrimSpace(value)
	if value == "" && field == "diyname" && (table == "cms_channel" || table == "cms_archives" || table == "cms_page" || table == "cms_special") {
		return true, nil
	}
	if value == "" && field == "name" && table == "cms_block" {
		return true, nil
	}
	if value == "" {
		return false, nil
	}
	sqlStr := `SELECT count(*)::bigint FROM ` + QuoteIdent(table) + ` WHERE ` + QuoteIdent(field) + `=$1 AND "id"<>$2`
	rows, err := s.DB.Query(ctx, sqlStr, value, excludeID)
	if err != nil {
		return false, dberr.Wrap(err, "校验唯一性失败")
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		_ = rows.Scan(&n)
	}
	return n == 0, rows.Err()
}
