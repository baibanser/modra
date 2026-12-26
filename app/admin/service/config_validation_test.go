package service

import (
	"strings"
	"testing"
)

func TestConfigValueValidation(t *testing.T) {
	required := ConfigRow{Name: "name", Title: "Site name", Type: "string", Rule: "required"}
	if err := validateConfigValue(required, ""); err == nil || !strings.Contains(err.Error(), "站点名称") {
		t.Fatalf("必填项为空应报错并给出中文标题: %v", err)
	}
	if err := validateConfigValue(required, "我的网站"); err != nil {
		t.Fatalf("合法必填值不应报错: %v", err)
	}
	email := ConfigRow{Name: "mail", Title: "Mail", Type: "string", Rule: "required|email"}
	if err := validateConfigValue(email, "not-an-email"); err == nil {
		t.Fatal("非法邮箱应被拒绝")
	}
	if err := validateConfigValue(email, "a@b.com"); err != nil {
		t.Fatalf("合法邮箱不应报错: %v", err)
	}
	mobile := ConfigRow{Name: "mobile", Title: "Mobile", Type: "string", Rule: "mobile"}
	if err := validateConfigValue(mobile, ""); err != nil {
		t.Fatalf("非必填手机号为空应放行: %v", err)
	}
	if err := validateConfigValue(mobile, "12345"); err == nil {
		t.Fatal("非法手机号应被拒绝")
	}
	urlRow := ConfigRow{Name: "u", Title: "U", Type: "string", Rule: "url"}
	for _, bad := range []string{"ftp://x.com", "not a url", "http://"} {
		if err := validateConfigValue(urlRow, bad); err == nil {
			t.Fatalf("非法 URL 应被拒绝: %q", bad)
		}
	}
	if err := validateConfigValue(urlRow, "https://example.com/x"); err != nil {
		t.Fatalf("合法 URL 不应报错: %v", err)
	}
	num := ConfigRow{Name: "n", Title: "N", Type: "string", Rule: "number"}
	if err := validateConfigValue(num, "12.5"); err != nil {
		t.Fatalf("合法数字不应报错: %v", err)
	}
	if err := validateConfigValue(num, "1e3"); err == nil {
		t.Fatal("非十进制数字应被拒绝")
	}
	integer := ConfigRow{Name: "i", Title: "I", Type: "string", Rule: "integer"}
	if err := validateConfigValue(integer, "1.5"); err == nil {
		t.Fatal("非整数应被拒绝")
	}
	digits := ConfigRow{Name: "d", Title: "D", Type: "string", Rule: "digits"}
	if err := validateConfigValue(digits, "-1"); err == nil {
		t.Fatal("非数字串应被拒绝")
	}
	userRow := ConfigRow{Name: "u", Title: "U", Type: "string", Rule: "username"}
	if err := validateConfigValue(userRow, "ab"); err == nil {
		t.Fatal("过短用户名应被拒绝")
	}
	passRow := ConfigRow{Name: "p", Title: "P", Type: "string", Rule: "password"}
	if err := validateConfigValue(passRow, "123"); err == nil {
		t.Fatal("过短密码应被拒绝")
	}
	array := ConfigRow{Name: "a", Title: "A", Type: "array"}
	if err := validateConfigValue(array, "{bad json"); err == nil {
		t.Fatal("非法 JSON 应被拒绝")
	}
	if err := validateConfigValue(array, `{"k":"v"}`); err != nil {
		t.Fatalf("合法 JSON 不应报错: %v", err)
	}
	sw := ConfigRow{Name: "s", Title: "S", Type: "switch"}
	if err := validateConfigValue(sw, "2"); err == nil {
		t.Fatal("开关非法取值应被拒绝")
	}
	if err := validateConfigValue(sw, "1"); err != nil {
		t.Fatalf("开关合法取值不应报错: %v", err)
	}
	long := ConfigRow{Name: "l", Title: "L", Type: "string"}
	if err := validateConfigValue(long, strings.Repeat("x", 65536)); err == nil {
		t.Fatal("超长值应被拒绝")
	}
}

func TestDictLabelTranslation(t *testing.T) {
	raw := `{"basic":"Basic","email":"Email","dictionary":"Dictionary","user":"User","example":"Example"}`
	got := translateDictLabels(raw)
	want := `{"basic":"基础配置","email":"邮箱","dictionary":"字典配置","user":"会员管理","example":"示例分组"}`
	if got != want {
		t.Fatalf("字典标签翻译/顺序异常:\n got=%s\nwant=%s", got, want)
	}
	if again := translateDictLabels(got); again != got {
		t.Fatalf("中文标签再次翻译应幂等: %s", again)
	}
	if plain := translateDictLabels("not-json"); plain != "not-json" {
		t.Fatalf("非 JSON 应原样返回: %s", plain)
	}
	groupRaw := `{"basic":"Basic","email":"Email","dictionary":"Dictionary","user":"User","example":"Example"}`
	groupWant := `{"basic":"基础配置","email":"邮件配置","dictionary":"字典配置","user":"会员配置","example":"示例分组"}`
	if got := translateConfigGroupLabels(groupRaw); got != groupWant {
		t.Fatalf("配置分组标签翻译异常:\n got=%s\nwant=%s", got, groupWant)
	}
}

func TestPublicSiteWhitelist(t *testing.T) {
	all := map[string]string{
		"name": "我的网站", "cdnurl": "", "fixedpage": "dashboard",
		"categorytype":       `{"default":"Default","page":"Page"}`,
		"attachmentcategory": `{"category1":"Category1"}`,
		"mail_smtp_pass":     "secret-password",
		"mail_smtp_user":     "smtp-user",
		"forbiddenip":        "1.2.3.4",
		"configgroup":        `{"basic":"Basic"}`,
	}
	got := publicSiteFrom(all)
	for _, forbidden := range []string{"mail_smtp_pass", "mail_smtp_user", "forbiddenip", "configgroup"} {
		if _, ok := got[forbidden]; ok {
			t.Fatalf("公开站点配置不应包含敏感键 %q", forbidden)
		}
	}
	if got["name"] != "我的网站" || got["fixedpage"] != "dashboard" {
		t.Fatalf("白名单字段丢失: %#v", got)
	}
	if got["categorytype"] != `{"default":"默认","page":"单页"}` {
		t.Fatalf("categorytype 应仅翻译显示标签: %s", got["categorytype"])
	}
	if got["attachmentcategory"] != `{"category1":"分类一"}` {
		t.Fatalf("attachmentcategory 应仅翻译显示标签: %s", got["attachmentcategory"])
	}
}
