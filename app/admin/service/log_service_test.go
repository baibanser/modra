package service

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMaskParamsNormalizesKeyVariants(t *testing.T) {
	in := map[string]any{
		"old_password": "a",
		"new-password": "b",
		"access_token": "c",
		"__token__":    "d",
		"_csrf":        "e",
		"nested": map[string]any{
			"client-secret": "f",
			"Nickname":      "ok",
		},
		"list": []any{map[string]any{"Password": "g"}},
	}
	out := MaskParams(in).(map[string]any)
	for _, k := range []string{"old_password", "new-password", "access_token", "__token__", "_csrf"} {
		if out[k] != "***" {
			t.Errorf("%s 未脱敏: %#v", k, out[k])
		}
	}
	nested := out["nested"].(map[string]any)
	if nested["client-secret"] != "***" || nested["Nickname"] != "ok" {
		t.Errorf("嵌套脱敏异常: %#v", nested)
	}
	if got := out["list"].([]any)[0].(map[string]any)["Password"]; got != "***" {
		t.Errorf("切片嵌套脱敏异常: %#v", got)
	}
}

func TestBuildLogContentTruncatesLargeValues(t *testing.T) {
	large := strings.Repeat("中", 5000)
	raw := BuildLogContent(map[string]any{"content": large, "title": "t"}, "成功", "ok")
	if len(raw) > logContentMaxBytes {
		t.Fatalf("日志正文超过上限: %d", len(raw))
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("日志正文应为合法 JSON: %v", err)
	}
	params := parsed["params"].(map[string]any)
	content := params["content"].(string)
	if len([]rune(content)) != logFieldMaxRunes {
		t.Fatalf("单字段应截断为 %d 字符，实际 %d", logFieldMaxRunes, len([]rune(content)))
	}

	many := map[string]any{}
	for i := 0; i < 200; i++ {
		many[strings.Repeat("k", 10)+string(rune('a'+i%26))+string(rune('a'+i/26))] = large
	}
	raw = BuildLogContent(map[string]any{"rows": many}, "成功", "ok")
	if len(raw) > logContentMaxBytes {
		t.Fatalf("大对象日志正文超过上限: %d", len(raw))
	}
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		t.Fatalf("整体截断后仍应为合法 JSON: %v", err)
	}
	if parsed["truncated"] != true {
		t.Fatalf("整体截断应带 truncated 标记: %v", parsed)
	}
}
