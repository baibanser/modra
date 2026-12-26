package controller

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// WeighController 提供通用拖拽排序（P2 仅支持 auth_rule 的 weigh 字段）。
type WeighController struct {
	db   *database.DB
	menu *service.MenuService
}

// NewWeighController 构造排序控制器。
func NewWeighController(db *database.DB, menu *service.MenuService) *WeighController {
	return &WeighController{db: db, menu: menu}
}

func parseIDList(raw json.RawMessage) []int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var arr []any
	if err := json.Unmarshal(raw, &arr); err == nil {
		out := make([]int64, 0, len(arr))
		for _, it := range arr {
			if n, ok := it.(float64); ok && n > 0 {
				out = append(out, int64(n))
			}
		}
		return out
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		out := make([]int64, 0)
		for _, p := range strings.Split(str, ",") {
			if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && n > 0 {
				out = append(out, n)
			}
		}
		return out
	}
	return nil
}

// Weigh POST /admin/api/ajax/weigh：按传入顺序重排同父级兄弟节点的 weight（复用原有权重集合，保证降序稳定）。
func (ctl *WeighController) Weigh(c *risego.Context) error {
	identity := service.IdentityFrom(c)
	if identity == nil || identity.Access == nil {
		return response.Fail(c, "请先登录")
	}
	var req struct {
		Table    string          `json:"table"`
		IDs      json.RawMessage `json:"ids"`
		ChangeID int64           `json:"changeid"`
		Field    string          `json:"field"`
		PK       string          `json:"pk"`
		PID      *int64          `json:"pid"`
		Orderway string          `json:"orderway"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	tbl := ""
	switch req.Table {
	case "auth_rule":
		if !identity.Access.Super && !identity.Access.HasNode("auth/rule/edit") {
			return response.Fail(c, "你没有权限访问")
		}
		tbl = `"auth_rule"`
	case "category":
		if !identity.Access.Super && !identity.Access.HasNode("category/edit") {
			return response.Fail(c, "你没有权限访问")
		}
		tbl = `"category"`
	default:
		return response.Fail(c, "参数错误")
	}
	if req.Field != "" && req.Field != "weigh" {
		return response.Fail(c, "参数错误")
	}
	if req.PK != "" && req.PK != "id" {
		return response.Fail(c, "参数错误")
	}
	order := parseIDList(req.IDs)
	if len(order) == 0 {
		return response.Fail(c, "参数错误")
	}

	ctx := c.Request().Context()
	// 读取规则现有 id/pid/weigh
	type node struct {
		id, pid int64
		weigh   int
	}
	rows, err := ctl.db.Query(ctx, `SELECT "id","pid","weigh" FROM `+tbl)
	if err != nil {
		return errs.Wrap(err, "internal_error", "查询规则权重失败")
	}
	byID := map[int64]node{}
	for rows.Next() {
		var n node
		if err := rows.Scan(&n.id, &n.pid, &n.weigh); err != nil {
			rows.Close()
			return errs.Wrap(err, "internal_error", "读取规则权重失败")
		}
		byID[n.id] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return errs.Wrap(err, "internal_error", "读取规则权重失败")
	}

	// 过滤不存在的 id；若指定 pid 则只保留同父级节点；去重保持传入顺序。
	clean := make([]int64, 0, len(order))
	seen := map[int64]bool{}
	for _, id := range order {
		if seen[id] {
			continue
		}
		n, ok := byID[id]
		if !ok {
			continue
		}
		if req.PID != nil && n.pid != *req.PID {
			continue
		}
		seen[id] = true
		clean = append(clean, id)
	}
	if len(clean) == 0 {
		return response.Fail(c, "参数错误")
	}

	// 按传入顺序依次分配降序权重集合。
	weights := make([]int, 0, len(clean))
	for _, id := range clean {
		weights = append(weights, byID[id].weigh)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(weights)))

	service.SetOperationTitle(c, "拖拽排序")
	err = ctl.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for i, id := range clean {
			if _, err := tx.Exec(ctx, `UPDATE `+tbl+` SET "weigh"=$1 WHERE "id"=$2`, weights[i], id); err != nil {
				return errs.Wrap(err, "internal_error", "更新规则权重失败")
			}
		}
		return nil
	})
	if err != nil {
		return response.Error(c, err)
	}
	if req.Table == "auth_rule" {
		ctl.menu.Invalidate(ctx)
	}
	return response.Success(c, "", nil)
}
