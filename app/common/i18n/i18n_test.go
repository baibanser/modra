package i18n

import (
	"encoding/json"
	"testing"
)

func TestTranslation(t *testing.T) {
	cases := map[string]string{
		"Dashboard":       "控制台",
		"General":         "常规管理",
		"Site name":       "站点名称",
		"Admin group":     "超级管理组",
		"Dashboard tips":  "用于展示当前系统中的统计数据、统计报表及重要实时数据",
		"Balance log":     "余额日志",
		"Not A Known Key": "Not A Known Key",
		"控制台":             "控制台",
	}
	for key, want := range cases {
		if got := T(key); got != want {
			t.Errorf("T(%q) = %q，期望 %q", key, got, want)
		}
	}
}

func TestDictIsCopyAndValidJSON(t *testing.T) {
	dict := Dict()
	if dict["Dashboard"] != "控制台" {
		t.Fatalf("Dict 缺少 Dashboard 翻译: %v", dict["Dashboard"])
	}
	dict["Dashboard"] = "tampered"
	if got := T("Dashboard"); got != "控制台" {
		t.Fatalf("Dict 返回副本被修改后影响了内部字典: %q", got)
	}
	if _, err := json.Marshal(Dict()); err != nil {
		t.Fatalf("字典无法序列化: %v", err)
	}
}
