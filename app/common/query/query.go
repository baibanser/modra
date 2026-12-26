// Package query 实现后台列表查询的核心子集（P2）：解析 FastAdmin 的
// offset/limit/page/sort/order/filter/op/search 参数，在字段白名单约束下生成
// 参数化 WHERE 与 ORDER BY 片段。标识符只来自调用方的 allowed 白名单常量。
package query

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/risego/v2/errs"
)

// Kind 是字段类型，决定参数解析与操作符行为。
type Kind string

// 支持的字段类型。
const (
	KindText Kind = "text"
	KindInt  Kind = "int"
	KindTime Kind = "time"
)

// Field 描述白名单中的一个可筛选/排序字段。
// Column 可选：为已由调用方拼装好的受控列表达式（如 `a."title"`、`m."custom"`），
// 为空时按白名单键名生成 `"field"`；限定列/表达式由调用方负责校验标识符。
type Field struct {
	Kind   Kind
	Column string
}

func columnOf(field string, meta Field) string {
	if meta.Column != "" {
		return meta.Column
	}
	return quote(field)
}

// Params 是从请求解析出的原始列表参数。
type Params struct {
	Offset    int
	Limit     int
	Page      int
	Sort      string
	Order     string
	FilterRaw string
	OpRaw     string
	Search    string
}

// SQL 是生成的分页查询片段。Where 可能为空字符串。
type SQL struct {
	Where   string
	Args    []any
	OrderBy string
	Limit   int
	Offset  int
}

var identRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

var shanghai = func() *time.Location {
	if loc, err := time.LoadLocation("Asia/Shanghai"); err == nil {
		return loc
	}
	return time.FixedZone("Asia/Shanghai", 8*3600)
}()

// Parse 从 HTTP 请求查询参数解析列表参数。
func Parse(r *http.Request) Params {
	q := r.URL.Query()
	atoi := func(s string) int {
		n, _ := strconv.Atoi(strings.TrimSpace(s))
		return n
	}
	return Params{
		Offset:    atoi(q.Get("offset")),
		Limit:     atoi(q.Get("limit")),
		Page:      atoi(q.Get("page")),
		Sort:      q.Get("sort"),
		Order:     q.Get("order"),
		FilterRaw: q.Get("filter"),
		OpRaw:     q.Get("op"),
		Search:    strings.TrimSpace(q.Get("search")),
	}
}

// MaxOffset 限制最大分页偏移量，防止深分页扫描拖垮数据库。
const MaxOffset = 1000000

// NormalizeLimit 规范化 limit：<=0 → 10，>1000 → 1000。
func NormalizeLimit(limit int) int {
	if limit <= 0 {
		return 10
	}
	if limit > 1000 {
		return 1000
	}
	return limit
}

type argBuilder struct {
	args []any
}

func (a *argBuilder) add(v any) string {
	a.args = append(a.args, v)
	return "$" + strconv.Itoa(len(a.args))
}

func quote(col string) string { return `"` + col + `"` }

func allowedField(allowed map[string]Field, field string) (Field, bool) {
	if !identRe.MatchString(field) {
		return Field{}, false
	}
	f, ok := allowed[field]
	return f, ok
}

// Build 按白名单构造查询片段。无效的 sort/filter 字段会被忽略（不报错）；
// 非法 JSON 的 filter/op 返回错误。
func Build(p Params, allowed map[string]Field, searchFields []string, defaultSort, defaultOrder string) (*SQL, error) {
	return BuildWithFixed(p, allowed, searchFields, defaultSort, defaultOrder, nil)
}

// FixedCond 是调用方固定的过滤条件；SQL 中的「?」按顺序替换为参数占位符，Args 为对应参数。
// 典型用法：`a."deletetime" IS NULL`、`a."channel_id" = ANY(?::bigint[])`。
type FixedCond struct {
	SQL  string
	Args []any
}

func (a *argBuilder) addFixed(cond FixedCond) string {
	if len(cond.Args) == 0 {
		return cond.SQL
	}
	var sb strings.Builder
	argIdx := 0
	for i := 0; i < len(cond.SQL); i++ {
		if cond.SQL[i] == '?' && argIdx < len(cond.Args) {
			sb.WriteString(a.add(cond.Args[argIdx]))
			argIdx++
			continue
		}
		sb.WriteByte(cond.SQL[i])
	}
	return sb.String()
}

// BuildWithFixed 在 Build 基础上追加固定条件（与 filter/search 用 AND 连接）。
func BuildWithFixed(p Params, allowed map[string]Field, searchFields []string, defaultSort, defaultOrder string, fixed []FixedCond) (*SQL, error) {
	out := &SQL{}
	out.Limit = NormalizeLimit(p.Limit)
	out.Offset = p.Offset
	if out.Offset < 0 {
		out.Offset = 0
	}
	if p.Page > 0 {
		out.Offset = (p.Page - 1) * out.Limit
		if out.Offset < 0 {
			out.Offset = 0
		}
	}
	if out.Offset > MaxOffset {
		return nil, errs.NewError("invalid_argument", fmt.Sprintf("分页偏移量不能超过 %d", MaxOffset))
	}

	var filter map[string]any
	if strings.TrimSpace(p.FilterRaw) != "" {
		if err := decodeJSONUseNumber(p.FilterRaw, &filter); err != nil {
			return nil, errs.NewError("invalid_argument", "filter 不是合法 JSON", errs.WithCause(err))
		}
	}
	var ops map[string]string
	if strings.TrimSpace(p.OpRaw) != "" {
		if err := decodeJSONUseNumber(p.OpRaw, &ops); err != nil {
			return nil, errs.NewError("invalid_argument", "op 不是合法 JSON", errs.WithCause(err))
		}
	}
	ab := &argBuilder{}
	conds := make([]string, 0, len(filter)+len(fixed)+1)
	for _, f := range fixed {
		if c := ab.addFixed(f); c != "" {
			conds = append(conds, c)
		}
	}

	keys := make([]string, 0, len(filter))
	for k := range filter {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, field := range keys {
		meta, ok := allowedField(allowed, field)
		if !ok {
			continue
		}
		cond, err := buildCondition(field, meta, filter[field], strings.ToUpper(strings.TrimSpace(ops[field])), ab)
		if err != nil {
			return nil, err
		}
		if cond != "" {
			conds = append(conds, cond)
		}
	}

	if p.Search != "" {
		orParts := make([]string, 0, len(searchFields))
		for _, field := range searchFields {
			meta, ok := allowedField(allowed, field)
			if !ok || meta.Kind == KindTime {
				continue
			}
			col := columnOf(field, meta)
			if meta.Kind == KindInt {
				// 整数搜索字段改为等值匹配，避免 CAST(id AS TEXT) ILIKE 全表扫描/无法命中主键索引。
				n, err := strconv.ParseInt(strings.TrimSpace(p.Search), 10, 64)
				if err != nil {
					continue
				}
				ph := ab.add(n)
				orParts = append(orParts, col+" = "+ph)
				continue
			}
			ph := ab.add(likePattern(p.Search, true))
			orParts = append(orParts, col+" ILIKE "+ph+` ESCAPE '\'`)
		}
		if len(orParts) > 0 {
			conds = append(conds, "("+strings.Join(orParts, " OR ")+")")
		}
	}

	out.Where = strings.Join(conds, " AND ")
	out.Args = ab.args
	out.OrderBy = buildOrder(p.Sort, p.Order, allowed, defaultSort, defaultOrder)
	return out, nil
}

func decodeJSONUseNumber(raw string, dst any) error {
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return errors.New("存在多余 JSON 数据")
		}
		return err
	}
	return nil
}

func likePattern(v string, wrap bool) string {
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v)
	if wrap {
		return "%" + escaped + "%"
	}
	return escaped
}

func buildOrder(sortRaw, orderRaw string, allowed map[string]Field, defaultSort, defaultOrder string) string {
	sorts := splitCSV(sortRaw)
	orders := splitCSV(orderRaw)
	parts := make([]string, 0, len(sorts))
	for i, field := range sorts {
		meta, ok := allowedField(allowed, field)
		if !ok {
			continue
		}
		dir := "DESC"
		if i < len(orders) && strings.EqualFold(orders[i], "asc") {
			dir = "ASC"
		} else if i < len(orders) && strings.EqualFold(orders[i], "desc") {
			dir = "DESC"
		}
		parts = append(parts, columnOf(field, meta)+" "+dir)
	}
	if len(parts) == 0 && defaultSort != "" {
		if meta, ok := allowedField(allowed, defaultSort); ok {
			dir := "DESC"
			if strings.EqualFold(defaultOrder, "asc") {
				dir = "ASC"
			}
			parts = append(parts, columnOf(defaultSort, meta)+" "+dir)
		}
	}
	return strings.Join(parts, ", ")
}

func splitCSV(s string) []string {
	out := make([]string, 0)
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func buildCondition(field string, meta Field, value any, op string, ab *argBuilder) (string, error) {
	if value == nil {
		return "", nil
	}
	col := columnOf(field, meta)
	if s, ok := value.(string); ok {
		trimmed := strings.TrimSpace(s)
		if trimmed == "" {
			return "", nil
		}
		if strings.EqualFold(trimmed, "NULL") && (op == "" || op == "NULL") {
			return col + " IS NULL", nil
		}
		if strings.EqualFold(trimmed, "NOT NULL") && (op == "" || op == "NOT NULL") {
			return col + " IS NOT NULL", nil
		}
	}
	switch op {
	case "NULL":
		return col + " IS NULL", nil
	case "NOT NULL":
		return col + " IS NOT NULL", nil
	case "LIKE", "NOT LIKE", "LIKE %...%", "NOT LIKE %...%":
		neg := strings.HasPrefix(op, "NOT ")
		// 通配符始终先转义为字面量，再统一包裹为包含匹配，避免输入 %/_ 时退化为精确匹配。
		pattern := "%" + likePattern(fmt.Sprint(value), false) + "%"
		ph := ab.add(pattern)
		if neg {
			return col + " NOT ILIKE " + ph + ` ESCAPE '\'`, nil
		}
		return col + " ILIKE " + ph + ` ESCAPE '\'`, nil
	case "", "=":
		ph, err := addTyped(ab, meta, value)
		if err != nil {
			return "", err
		}
		return col + " = " + ph, nil
	case "<>", "!=":
		ph, err := addTyped(ab, meta, value)
		if err != nil {
			return "", err
		}
		return col + " <> " + ph, nil
	case ">", ">=", "<", "<=":
		ph, err := addTyped(ab, meta, value)
		if err != nil {
			return "", err
		}
		return col + " " + op + " " + ph, nil
	case "IN", "NOT IN":
		vals := toStringSlice(value)
		if len(vals) == 0 {
			return "", nil
		}
		list := make([]any, 0, len(vals))
		for _, v := range vals {
			typed, err := typedValue(meta, v)
			if err != nil {
				return "", err
			}
			list = append(list, typed)
		}
		ph := ab.add(list)
		cast := "text[]"
		if meta.Kind == KindInt {
			cast = "bigint[]"
		} else if meta.Kind == KindTime {
			cast = "timestamptz[]"
		}
		if op == "NOT IN" {
			return col + " <> ALL(" + ph + "::" + cast + ")", nil
		}
		return col + " = ANY(" + ph + "::" + cast + ")", nil
	case "BETWEEN", "NOT BETWEEN":
		start, end, err := parseRange(value)
		if err != nil {
			return "", err
		}
		parts := make([]string, 0, 2)
		if start != nil {
			ph, err := addTyped(ab, meta, *start)
			if err != nil {
				return "", err
			}
			parts = append(parts, col+" >= "+ph)
		}
		if end != nil {
			ph, err := addTyped(ab, meta, *end)
			if err != nil {
				return "", err
			}
			parts = append(parts, col+" <= "+ph)
		}
		if len(parts) == 0 {
			return "", nil
		}
		return "(" + strings.Join(parts, " AND ") + ")", nil
	case "RANGE", "NOT RANGE":
		start, end, err := parseRange(value)
		if err != nil {
			return "", err
		}
		parts := make([]string, 0, 2)
		if start != nil {
			ph, err := addTyped(ab, meta, *start)
			if err != nil {
				return "", err
			}
			parts = append(parts, col+" >= "+ph)
		}
		if end != nil {
			ph, err := addTyped(ab, meta, *end)
			if err != nil {
				return "", err
			}
			parts = append(parts, col+" <= "+ph)
		}
		if len(parts) == 0 {
			return "", nil
		}
		expr := "(" + strings.Join(parts, " AND ") + ")"
		if op == "NOT RANGE" {
			return "NOT " + expr, nil
		}
		return expr, nil
	case "FINDIN", "FINDINSET", "FIND_IN_SET", "NOT FINDIN", "NOT FINDINSET", "NOT FIND_IN_SET":
		vals := toStringSlice(value)
		clean := make([]string, 0, len(vals))
		for _, v := range vals {
			if v = strings.TrimSpace(v); v != "" {
				clean = append(clean, v)
			}
		}
		if len(clean) == 0 {
			return "", nil
		}
		ph := ab.add(clean)
		expr := "string_to_array(COALESCE(" + col + ",''), ',') @> " + ph + "::text[]"
		if strings.HasPrefix(op, "NOT ") {
			return "NOT (" + expr + ")", nil
		}
		return expr, nil
	default:
		// 未识别操作符按 FastAdmin 语义忽略
		return "", nil
	}
}

func addTyped(ab *argBuilder, meta Field, value any) (string, error) {
	typed, err := typedValue(meta, value)
	if err != nil {
		return "", err
	}
	return ab.add(typed), nil
}

func typedValue(meta Field, value any) (any, error) {
	switch meta.Kind {
	case KindInt:
		switch v := value.(type) {
		case int:
			return int64(v), nil
		case int64:
			return v, nil
		case float64:
			return int64(v), nil
		case json.Number:
			return v.Int64()
		case string:
			n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			if err != nil {
				return nil, errs.NewError("invalid_argument", "字段需要整数")
			}
			return n, nil
		default:
			return nil, errs.NewError("invalid_argument", "字段需要整数")
		}
	case KindTime:
		return parseTimeValue(value, false)
	default:
		return fmt.Sprint(value), nil
	}
}

func parseTimeValue(value any, endOfDay bool) (time.Time, error) {
	switch v := value.(type) {
	case time.Time:
		return v, nil
	case json.Number:
		if n, err := v.Int64(); err == nil {
			return time.Unix(n, 0).In(shanghai), nil
		}
		if f, err := v.Float64(); err == nil {
			return time.Unix(int64(f), 0).In(shanghai), nil
		}
		return time.Time{}, errs.NewError("invalid_argument", "时间格式非法")
	case float64:
		return time.Unix(int64(v), 0).In(shanghai), nil
	case int64:
		return time.Unix(v, 0).In(shanghai), nil
	case int:
		return time.Unix(int64(v), 0).In(shanghai), nil
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return time.Time{}, errs.NewError("invalid_argument", "时间为空")
		}
		if n, err := strconv.ParseInt(s, 10, 64); err == nil {
			return time.Unix(n, 0).In(shanghai), nil
		}
		if t, err := time.ParseInLocation("2006-01-02 15:04:05", s, shanghai); err == nil {
			return t, nil
		}
		if t, err := time.ParseInLocation("2006-01-02", s, shanghai); err == nil {
			if endOfDay {
				return time.Date(t.Year(), t.Month(), t.Day(), 23, 59, 59, 0, shanghai), nil
			}
			return t, nil
		}
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t, nil
		}
		return time.Time{}, errs.NewError("invalid_argument", fmt.Sprintf("无法解析时间 %q", s))
	default:
		return time.Time{}, errs.NewError("invalid_argument", "时间格式非法")
	}
}

// parseRange 解析 RANGE/BETWEEN 值：支持 "a - b"、JSON 数组、逗号分隔或单值。
// 仅日期时：起点取 00:00:00，终点取 23:59:59（站点时区）。
func parseRange(value any) (start, end *time.Time, err error) {
	var left, right string
	switch v := value.(type) {
	case []any:
		if len(v) >= 1 && v[0] != nil {
			left = fmt.Sprint(v[0])
		}
		if len(v) >= 2 && v[1] != nil {
			right = fmt.Sprint(v[1])
		}
	case string:
		s := strings.TrimSpace(v)
		if s == "" {
			return nil, nil, nil
		}
		parts := strings.Split(s, " - ")
		if len(parts) == 1 {
			parts = strings.Split(s, ",")
		}
		if len(parts) == 1 {
			left, right = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[0])
		} else {
			left, right = strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1])
		}
	default:
		left = fmt.Sprint(value)
		right = left
	}
	if left != "" {
		t, perr := parseTimeValue(left, false)
		if perr != nil {
			return nil, nil, perr
		}
		start = &t
	}
	if right != "" {
		t, perr := parseTimeValue(right, true)
		if perr != nil {
			return nil, nil, perr
		}
		end = &t
	}
	return start, end, nil
}

func toStringSlice(value any) []string {
	switch v := value.(type) {
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			if item != nil {
				out = append(out, fmt.Sprint(item))
			}
		}
		return out
	case []string:
		return v
	case string:
		out := make([]string, 0)
		for _, p := range strings.Split(v, ",") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, p)
			}
		}
		return out
	default:
		return []string{fmt.Sprint(value)}
	}
}
