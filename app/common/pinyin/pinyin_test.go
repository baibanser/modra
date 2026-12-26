package pinyin

import "testing"

func TestConvert(t *testing.T) {
	py, full := Convert("系统配置")
	if py != "xtpz" {
		t.Fatalf("py = %q，期望 xtpz", py)
	}
	if full != "xitongpeizhi" {
		t.Fatalf("pinyin = %q，期望 xitongpeizhi", full)
	}
	if py, _ := Convert(""); py != "" {
		t.Fatalf("空标题应返回空串，得到 %q", py)
	}
}
