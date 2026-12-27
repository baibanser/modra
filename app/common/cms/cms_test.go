package cms

import (
	"encoding/json"
	"testing"
)

func TestValidFieldNameAndModelTable(t *testing.T) {
	for _, ok := range []string{"hits", "photo_url", "a1"} {
		if !ValidFieldName(ok) {
			t.Errorf("字段名 %q 应为合法", ok)
		}
	}
	for _, bad := range []string{"", "Hits", "1abc", "content", "id", "url", "orderby", "a-b"} {
		if ValidFieldName(bad) {
			t.Errorf("字段名 %q 应为非法", bad)
		}
	}
	for _, ok := range []string{"news", "product", "m_1"} {
		if !ValidModelTable(ok) {
			t.Errorf("模型表名 %q 应为合法", ok)
		}
	}
	for _, bad := range []string{"", "News", "1abc", "cms_x", "auth_rule", "users", "news-copy"} {
		if ValidModelTable(bad) {
			t.Errorf("模型表名 %q 应为非法", bad)
		}
	}
}

func TestFieldColumnTypeAndDefault(t *testing.T) {
	cases := []struct {
		in   FieldSaveInput
		want string
	}{
		{FieldSaveInput{Type: FieldTypeString}, "varchar(255)"},
		{FieldSaveInput{Type: FieldTypeString, Length: 100}, "varchar(100)"},
		{FieldSaveInput{Type: FieldTypeImages}, "varchar(1500)"},
		{FieldSaveInput{Type: FieldTypeEditor}, "text"},
		{FieldSaveInput{Type: FieldTypeArray}, "text"},
		{FieldSaveInput{Type: FieldTypeNumber}, "integer"},
		{FieldSaveInput{Type: FieldTypeNumber, Decimals: 2}, "numeric(18,2)"},
		{FieldSaveInput{Type: FieldTypeDate}, "date"},
		{FieldSaveInput{Type: FieldTypeDatetime}, "timestamptz"},
		{FieldSaveInput{Type: FieldTypeTime}, "time"},
	}
	for _, c := range cases {
		got, err := FieldColumnType(c.in)
		if err != nil || got != c.want {
			t.Errorf("FieldColumnType(%+v) = %q, %v；期望 %q", c.in, got, err, c.want)
		}
	}
	if _, err := FieldColumnType(FieldSaveInput{Type: FieldTypeNumber, Decimals: 9}); err == nil {
		t.Error("小数位超范围应报错")
	}
	if _, err := FieldColumnType(FieldSaveInput{Type: FieldTypeString, Length: 5000}); err == nil {
		t.Error("长度超范围应报错")
	}
	if _, err := FieldColumnType(FieldSaveInput{Type: "nope"}); err == nil {
		t.Error("非法类型应报错")
	}
	if lit, err := defaultLiteral(FieldSaveInput{Type: FieldTypeString, DefaultValue: "a'b"}); err != nil || lit != "'a''b'" {
		t.Errorf("字符串默认值字面量错误: %q %v", lit, err)
	}
	if _, err := defaultLiteral(FieldSaveInput{Type: FieldTypeNumber, DefaultValue: "1;drop table x"}); err == nil {
		t.Error("非法数字默认值应报错")
	}
	if _, err := defaultLiteral(FieldSaveInput{Type: FieldTypeDate, DefaultValue: "2026/01/01"}); err == nil {
		t.Error("非法日期默认值应报错")
	}
}

func TestConfigJSONRoundTrip(t *testing.T) {
	arrDef := ConfigDef{Name: "flagtype", Type: "array", Value: `{"index":"首页"}`}
	jb, err := ConfigDefaultJSONB(arrDef)
	if err != nil {
		t.Fatal(err)
	}
	if json.Valid([]byte(jb)) == false || jb != `{"index":"首页"}` {
		t.Fatalf("array 默认值应保留为 JSON 对象: %s", jb)
	}
	if got := jsonbToText(jb); got != `{"index":"首页"}` {
		t.Fatalf("array 回读错误: %s", got)
	}
	strDef := ConfigDef{Name: "sitename", Type: "string", Value: "我的网站"}
	jb, err = ConfigDefaultJSONB(strDef)
	if err != nil {
		t.Fatal(err)
	}
	if jb != `"我的网站"` {
		t.Fatalf("字符串默认值应存为 JSON 字符串: %s", jb)
	}
	if got := jsonbToText(jb); got != "我的网站" {
		t.Fatalf("字符串回读错误: %q", got)
	}
	if _, err := textToJSONB(arrDef, "not json"); err == nil {
		t.Error("array 非 JSON 应报错")
	}
	if _, err := textToJSONB(arrDef, `"scalar"`); err == nil {
		t.Error("array 标量 JSON 应报错")
	}
}

func TestArchivesHelpers(t *testing.T) {
	if ArchiveStatusText(ArchivesStatusNormal) != "正常" || ArchiveStatusText("x") != "x" {
		t.Error("状态文案映射错误")
	}
	if got := normalizeCSV(" a, b ,a,,c "); got != "a,b,c" {
		t.Errorf("normalizeCSV = %q", got)
	}
	if !hasFlag("index,top", "top") || hasFlag("index", "top") {
		t.Error("hasFlag 判断错误")
	}
	fields := []FieldMeta{
		{Name: "hits", Title: "点击", Type: FieldTypeNumber, Rule: "required"},
		{Name: "photo", Title: "图片", Type: FieldTypeImages},
		{Name: "on_date", Title: "日期", Type: FieldTypeDate},
	}
	if v, err := fieldValueForDB(fields[0], "12"); err != nil || v != int64(12) {
		t.Errorf("整数转换错误: %v %v", v, err)
	}
	if _, err := fieldValueForDB(fields[0], "abc"); err == nil {
		t.Error("非整数应报错")
	}
	if _, err := fieldValueForDB(fields[2], "2026/01/01"); err == nil {
		t.Error("非法日期应报错")
	}
	if _, err := buildDynamicValues(fields, map[string]any{}); err != nil {
		t.Errorf("空动态值不应报错: %v", err)
	}
}

func TestIdentifierLengthMatchesColumns(t *testing.T) {
	if !ValidFieldName("a12345678901234567890123456789") { // 30 字符，对应 VARCHAR(30)
		t.Error("30 字符字段名应合法")
	}
	if ValidFieldName("a123456789012345678901234567890") { // 31 字符
		t.Error("31 字符字段名应超出列宽被拒绝")
	}
	if !ValidModelTable("a1234567890123456789") { // 20 字符，对应 VARCHAR(20)
		t.Error("20 字符模型表名应合法")
	}
	if ValidModelTable("a12345678901234567890") { // 21 字符
		t.Error("21 字符模型表名应超出列宽被拒绝")
	}
}

func TestSameColumnTypeAndCanConvert(t *testing.T) {
	varchar255 := &columnInfo{DataType: "character varying", CharMax: 255, HasChar: true}
	if !sameColumnType(varchar255, "varchar(255)") {
		t.Error("相同 varchar 长度应判定为同类型")
	}
	if sameColumnType(varchar255, "varchar(500)") {
		t.Error("varchar 长度变更不能判定为同类型")
	}
	num18_2 := &columnInfo{DataType: "numeric", NumPrecision: 18, NumScale: 2}
	if !sameColumnType(num18_2, "numeric(18,2)") {
		t.Error("相同 numeric 精度应判定为同类型")
	}
	if sameColumnType(num18_2, "numeric(18,4)") {
		t.Error("numeric 小数位变更不能判定为同类型")
	}
	if !canConvert(varchar255, "varchar(500)") || canConvert(varchar255, "varchar(100)") {
		t.Error("varchar 只允许扩容")
	}
	if canConvert(num18_2, "integer") || canConvert(num18_2, "numeric(18,1)") {
		t.Error("numeric 转整数或缩窄精度应被禁止")
	}
	if !canConvert(num18_2, "numeric(18,4)") {
		t.Error("numeric 扩大小数位应允许")
	}
	if canConvert(&columnInfo{DataType: "text"}, "varchar(255)") {
		t.Error("text 转 varchar 应被禁止")
	}
}

func TestDefaultLiteralBounds(t *testing.T) {
	if _, err := defaultLiteral(FieldSaveInput{Type: FieldTypeNumber, DefaultValue: "1.5"}); err == nil {
		t.Error("integer 列默认值不能含小数")
	}
	if _, err := defaultLiteral(FieldSaveInput{Type: FieldTypeNumber, DefaultValue: "2147483648"}); err == nil {
		t.Error("integer 列默认值不能越界")
	}
	if _, err := defaultLiteral(FieldSaveInput{Type: FieldTypeNumber, Decimals: 2, DefaultValue: "1.234"}); err == nil {
		t.Error("默认值小数位不能超过字段设置")
	}
	if lit, err := defaultLiteral(FieldSaveInput{Type: FieldTypeDatetime, DefaultValue: "1700000000"}); err != nil || lit == "'1700000000'" {
		t.Errorf("时间戳默认值应格式化为日期时间: %q %v", lit, err)
	}
	if _, err := defaultLiteral(FieldSaveInput{Type: FieldTypeString, Length: 5, DefaultValue: "abcdef"}); err == nil {
		t.Error("默认值长度不能超过 varchar 列宽")
	}
}

func TestFieldValueForDBBoundsAndPrecision(t *testing.T) {
	intField := FieldMeta{Name: "hits", Title: "点击", Type: FieldTypeNumber}
	if v, err := fieldValueForDB(intField, "2147483647"); err != nil || v != int64(2147483647) {
		t.Fatalf("int32 边界应允许: %v %v", v, err)
	}
	if _, err := fieldValueForDB(intField, "2147483648"); err == nil {
		t.Fatal("超出 int32 的整数应被拒绝")
	}
	decField := FieldMeta{Name: "price", Title: "价格", Type: FieldTypeNumber, Decimals: 2}
	if v, err := fieldValueForDB(decField, "1234567890.12"); err != nil || v != "1234567890.12" {
		t.Fatalf("numeric(18,2) 合法值异常: %v %v", v, err)
	}
	if _, err := fieldValueForDB(decField, "1.234"); err == nil {
		t.Fatal("超过字段小数位应被拒绝")
	}
	if _, err := fieldValueForDB(decField, "12345678901234567.12"); err == nil {
		t.Fatal("超出 numeric(18,2) 整数位应被拒绝")
	}
	strField := FieldMeta{Name: "summary", Title: "摘要", Type: FieldTypeString, Length: 4}
	if _, err := fieldValueForDB(strField, "12345"); err == nil {
		t.Fatal("超出 varchar 长度应被拒绝")
	}
}
