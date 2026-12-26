package response

import (
	"encoding/json"

	"github.com/baibanser/risego/v2"
)

// Table 输出 FastAdmin 列表结构 {total, rows}（不包 code 包络）。
func Table(c *risego.Context, total int64, rows any) error {
	if rows == nil {
		rows = []any{}
	}
	body, err := json.Marshal(map[string]any{"total": total, "rows": rows})
	if err != nil {
		return err
	}
	c.Response().Header().Set("Content-Type", "application/json; charset=utf-8")
	c.Response().Header().Set("Cache-Control", "no-store")
	c.Response().SetBody(body)
	return nil
}

// Tree 输出树形列表结构 {total, rows}（rows 为嵌套 children 的根节点）。
func Tree(c *risego.Context, total int64, rows any) error {
	return Table(c, total, rows)
}
