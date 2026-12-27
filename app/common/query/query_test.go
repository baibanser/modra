package query

import (
	"strings"
	"testing"
	"time"
)

var fields = map[string]Field{
	"id":         {Kind: KindInt},
	"username":   {Kind: KindText},
	"status":     {Kind: KindText},
	"createtime": {Kind: KindTime},
}

func TestBuildFilterOpsAndWhitelist(t *testing.T) {
	p := Params{
		Offset: 20, Limit: 2000, Sort: "username,id; DROP TABLE x", Order: "asc",
		FilterRaw: `{"username":"ad","status":"normal","evil":"1","id":"5"}`,
		OpRaw:     `{"username":"LIKE %...%","id":"IN"}`,
		Search:    "100%_a",
	}
	sql, err := Build(p, fields, []string{"username", "id"}, "id", "desc")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if sql.Limit != 1000 || sql.Offset != 20 {
		t.Fatalf("limit/offset 规范化错误: %d/%d", sql.Limit, sql.Offset)
	}
	if strings.Contains(sql.Where, "evil") {
		t.Fatalf("非白名单字段不应进入 WHERE: %s", sql.Where)
	}
	if !strings.Contains(sql.Where, `"username" ILIKE $`) || !strings.Contains(sql.Where, `"status" = $`) {
		t.Fatalf("操作符映射异常: %s", sql.Where)
	}
	if !strings.Contains(sql.Where, `"id" = ANY(`) {
		t.Fatalf("IN 映射异常: %s", sql.Where)
	}
	if strings.Contains(sql.Where, "CAST(") {
		t.Fatalf("search 不应对整数列做 CAST ILIKE: %s", sql.Where)
	}
	if sql.OrderBy != `"username" ASC` {
		t.Fatalf("order 应忽略非法排序字段并保留白名单字段: %q", sql.OrderBy)
	}
	foundEscaped := false
	for _, a := range sql.Args {
		if s, ok := a.(string); ok && strings.Contains(s, `100\%\_a`) {
			foundEscaped = true
		}
	}
	if !foundEscaped {
		t.Fatalf("LIKE 通配符未转义: %#v", sql.Args)
	}
}

func TestBuildRangeAndDefaults(t *testing.T) {
	sql, err := Build(Params{
		FilterRaw: `{"createtime":"2026-12-01 - 2026-12-21"}`,
		OpRaw:     `{"createtime":"RANGE"}`,
	}, fields, nil, "createtime", "desc")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if sql.Limit != 10 || sql.Offset != 0 || sql.OrderBy != `"createtime" DESC` {
		t.Fatalf("默认值异常: %+v", sql)
	}
	if !strings.Contains(sql.Where, `"createtime" >= $`) || !strings.Contains(sql.Where, `"createtime" <= $`) {
		t.Fatalf("RANGE 条件异常: %s", sql.Where)
	}
	start, ok1 := sql.Args[0].(time.Time)
	end, ok2 := sql.Args[1].(time.Time)
	if !ok1 || !ok2 {
		t.Fatalf("RANGE 参数应为 time.Time: %#v", sql.Args)
	}
	if start.Hour() != 0 || start.Minute() != 0 || end.Hour() != 23 || end.Minute() != 59 || end.Second() != 59 {
		t.Fatalf("日期边界应按站点时区扩展为起止时刻: %v ~ %v", start, end)
	}

	// 显式 page 覆盖 offset
	sql2, _ := Build(Params{Page: 3, Limit: 15}, fields, nil, "id", "desc")
	if sql2.Offset != 30 || sql2.Limit != 15 {
		t.Fatalf("page 换算 offset 错误: %+v", sql2)
	}
}

func TestBuildLikeAlwaysContains(t *testing.T) {
	for _, kw := range []string{"abc%", "a_b", `c\d`, "plain"} {
		sql, err := Build(Params{FilterRaw: `{"username":"` + strings.ReplaceAll(kw, `\`, `\\`) + `"}`, OpRaw: `{"username":"LIKE"}`}, fields, nil, "id", "desc")
		if err != nil {
			t.Fatalf("Build(%q): %v", kw, err)
		}
		expected := "%" + likePattern(kw, false) + "%"
		if len(sql.Args) != 1 || sql.Args[0] != expected {
			t.Fatalf("LIKE %q 参数 = %#v，期望 %q", kw, sql.Args, expected)
		}
		if !strings.Contains(sql.Where, `"username" ILIKE $1 ESCAPE '\'`) {
			t.Fatalf("LIKE %q WHERE 异常: %s", kw, sql.Where)
		}
	}
	likePct, err := Build(Params{FilterRaw: `{"username":"abc%"}`, OpRaw: `{"username":"LIKE %...%"}`}, fields, nil, "id", "desc")
	if err != nil || len(likePct.Args) != 1 || likePct.Args[0] != `%abc\%%` {
		t.Fatalf("LIKE %%...%% 转义/包裹异常: %#v err=%v", likePct, err)
	}
}

func TestBuildLargeIntFilterPrecision(t *testing.T) {
	const bigID int64 = 9007199254740993 // > 2^53，float64 会丢失为 ...992
	sql, err := Build(Params{FilterRaw: `{"id":9007199254740993}`, OpRaw: `{"id":"="}`}, fields, nil, "id", "desc")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(sql.Args) != 1 || sql.Args[0] != bigID {
		t.Fatalf("大整数过滤精度丢失: %#v", sql.Args)
	}
	inSQL, err := Build(Params{FilterRaw: `{"id":["9007199254740993"]}`, OpRaw: `{"id":"IN"}`}, fields, nil, "id", "desc")
	if err != nil {
		t.Fatalf("Build IN: %v", err)
	}
	vals, _ := inSQL.Args[0].([]any)
	if len(vals) != 1 || vals[0] != bigID {
		t.Fatalf("IN 大整数精度丢失: %#v", inSQL.Args)
	}
}

func TestSearchIntEqualityAndOffsetCap(t *testing.T) {
	sql, err := Build(Params{Search: "123"}, fields, []string{"username", "id"}, "id", "desc")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !strings.Contains(sql.Where, `"id" = $`) || !strings.Contains(sql.Where, `"username" ILIKE $`) {
		t.Fatalf("整数搜索应为等值匹配: %s", sql.Where)
	}
	if len(sql.Args) != 2 || sql.Args[1] != int64(123) {
		t.Fatalf("整数搜索参数异常: %#v", sql.Args)
	}
	nonNumeric, err := Build(Params{Search: "abc"}, fields, []string{"username", "id"}, "id", "desc")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if strings.Contains(nonNumeric.Where, `"id"`) {
		t.Fatalf("非数字搜索不应包含整数字段条件: %s", nonNumeric.Where)
	}
	if _, err := Build(Params{Offset: MaxOffset + 1}, fields, nil, "id", "desc"); err == nil {
		t.Fatal("超过最大偏移量应返回错误")
	}
}

func TestBuildInvalidJSONAndUnknownOp(t *testing.T) {
	if _, err := Build(Params{FilterRaw: "{bad"}, fields, nil, "id", "desc"); err == nil {
		t.Fatal("非法 filter JSON 应报错")
	}
	sql, err := Build(Params{FilterRaw: `{"username":"a"}`, OpRaw: `{"username":"BOGUS_OP"}`}, fields, nil, "id", "desc")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if sql.Where != "" {
		t.Fatalf("未识别操作符应被忽略，得到 %q", sql.Where)
	}
}

func TestBuildFindInSet(t *testing.T) {
	sql, err := Build(Params{
		FilterRaw: `{"username":"hot,index"}`,
		OpRaw:     `{"username":"FINDIN"}`,
	}, fields, nil, "id", "desc")
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if !strings.Contains(sql.Where, `string_to_array(COALESCE("username",''), ',') @> $1::text[]`) {
		t.Fatalf("FINDIN 条件异常: %s", sql.Where)
	}
	args, ok := sql.Args[0].([]string)
	if !ok || len(args) != 2 || args[0] != "hot" || args[1] != "index" {
		t.Fatalf("FINDIN 参数拆分异常: %#v", sql.Args)
	}
	notSQL, _ := Build(Params{FilterRaw: `{"username":"hot"}`, OpRaw: `{"username":"NOT FIND_IN_SET"}`}, fields, nil, "id", "desc")
	if !strings.Contains(notSQL.Where, "NOT (string_to_array") {
		t.Fatalf("NOT FIND_IN_SET 条件异常: %s", notSQL.Where)
	}
}

func TestBuildQualifiedColumnsAndFixedWhere(t *testing.T) {
	allowed := map[string]Field{
		"title": {Kind: KindText, Column: `a."title"`},
		"hits":  {Kind: KindInt, Column: `m."hits"`},
	}
	sql, err := BuildWithFixed(Params{
		FilterRaw: `{"title":"新闻","hits":10}`,
		OpRaw:     `{"title":"LIKE %...%"}`,
		Search:    "abc",
		Sort:      "hits,title",
		Order:     "desc,asc",
	}, allowed, []string{"title"}, "hits", "desc", []FixedCond{
		{SQL: `a."deletetime" IS NULL`},
		{SQL: `a."channel_id" = ANY(?::bigint[])`, Args: []any{[]int64{1, 2}}},
	})
	if err != nil {
		t.Fatalf("BuildWithFixed: %v", err)
	}
	if !strings.Contains(sql.Where, `a."deletetime" IS NULL`) {
		t.Fatalf("固定条件缺失: %s", sql.Where)
	}
	if !strings.Contains(sql.Where, `a."channel_id" = ANY($1::bigint[])`) {
		t.Fatalf("固定条件占位符编号错误: %s", sql.Where)
	}
	if !strings.Contains(sql.Where, `a."title" ILIKE $3`) || !strings.Contains(sql.Where, `m."hits" = $2`) {
		t.Fatalf("限定列条件错误: %s", sql.Where)
	}
	if !strings.Contains(sql.Where, `(a."title" ILIKE $4 ESCAPE`) {
		t.Fatalf("搜索应使用限定列: %s", sql.Where)
	}
	if sql.OrderBy != `m."hits" DESC, a."title" ASC` {
		t.Fatalf("限定列排序错误: %q", sql.OrderBy)
	}
	if len(sql.Args) != 4 {
		t.Fatalf("参数数量错误: %#v", sql.Args)
	}
}

func TestBuildBetweenTypedRanges(t *testing.T) {
	// 整型 BETWEEN
	sql, err := Build(Params{FilterRaw: `{"id":"1,10"}`, OpRaw: `{"id":"BETWEEN"}`}, fields, nil, "id", "desc")
	if err != nil {
		t.Fatalf("整型 BETWEEN 失败: %v", err)
	}
	if !strings.Contains(sql.Where, `"id" >= $1`) || !strings.Contains(sql.Where, `"id" <= $2`) {
		t.Fatalf("整型 BETWEEN 条件异常: %s", sql.Where)
	}
	if len(sql.Args) != 2 || sql.Args[0] != int64(1) || sql.Args[1] != int64(10) {
		t.Fatalf("整型 BETWEEN 参数异常: %#v", sql.Args)
	}
	// 文本 BETWEEN 不应按时间解析
	sql, err = Build(Params{FilterRaw: `{"username":"a,c"}`, OpRaw: `{"username":"BETWEEN"}`}, fields, nil, "id", "desc")
	if err != nil {
		t.Fatalf("文本 BETWEEN 失败: %v", err)
	}
	if len(sql.Args) != 2 || sql.Args[0] != "a" || sql.Args[1] != "c" {
		t.Fatalf("文本 BETWEEN 参数异常: %#v", sql.Args)
	}
	// NOT BETWEEN 必须保留 NOT
	sql, err = Build(Params{FilterRaw: `{"createtime":"2026-12-01,2026-12-21"}`, OpRaw: `{"createtime":"NOT BETWEEN"}`}, fields, nil, "id", "desc")
	if err != nil {
		t.Fatalf("NOT BETWEEN 失败: %v", err)
	}
	if !strings.HasPrefix(sql.Where, "NOT (") || !strings.Contains(sql.Where, `"createtime" >= $1`) {
		t.Fatalf("NOT BETWEEN 缺少 NOT: %s", sql.Where)
	}
	// decimal 类型
	decimalFields := map[string]Field{"price": {Kind: KindDecimal}}
	sql, err = Build(Params{FilterRaw: `{"price":"1.5,2.50"}`, OpRaw: `{"price":"BETWEEN"}`}, decimalFields, nil, "price", "desc")
	if err != nil {
		t.Fatalf("decimal BETWEEN 失败: %v", err)
	}
	if len(sql.Args) != 2 || sql.Args[0] != "1.5" || sql.Args[1] != "2.5" {
		t.Fatalf("decimal BETWEEN 参数异常: %#v", sql.Args)
	}
	if _, err := Build(Params{FilterRaw: `{"price":"abc,2"}`, OpRaw: `{"price":"BETWEEN"}`}, decimalFields, nil, "price", "desc"); err == nil {
		t.Fatal("decimal 非法范围应报错")
	}
}

func TestBuildLikeRejectsNonText(t *testing.T) {
	cases := []struct {
		name   string
		fields map[string]Field
		filter string
		op     string
	}{
		{"integer", fields, `{"id":"1"}`, `{"id":"LIKE"}`},
		{"decimal", map[string]Field{"price": {Kind: KindDecimal}}, `{"price":"1"}`, `{"price":"LIKE %...%"}`},
		{"time", fields, `{"createtime":"2026-01-01"}`, `{"createtime":"LIKE"}`},
	}
	for _, tc := range cases {
		if _, err := Build(Params{FilterRaw: tc.filter, OpRaw: tc.op}, tc.fields, nil, "id", "desc"); err == nil {
			t.Errorf("%s LIKE 应返回参数错误", tc.name)
		}
	}
}

func TestBuildFixedCondPlaceholdersAndQuotes(t *testing.T) {
	sql, err := BuildWithFixed(Params{Limit: 10}, fields, nil, "id", "desc", []FixedCond{
		{SQL: `replace("username", '?', '') = ?`, Args: []any{"x"}},
	})
	if err != nil {
		t.Fatalf("字面量 ? 不应计为占位符: %v", err)
	}
	if !strings.Contains(sql.Where, `replace("username", '?', '') = $1`) {
		t.Fatalf("固定条件占位符替换异常: %s", sql.Where)
	}
	if _, err := BuildWithFixed(Params{Limit: 10}, fields, nil, "id", "desc", []FixedCond{
		{SQL: `"id" = ? AND "id" = ?`, Args: []any{1}},
	}); err == nil {
		t.Fatal("占位符多于参数应报错")
	}
	if _, err := BuildWithFixed(Params{Limit: 10}, fields, nil, "id", "desc", []FixedCond{
		{SQL: `"id" = ?`, Args: []any{1, 2}},
	}); err == nil {
		t.Fatal("参数多于占位符应报错")
	}
}
