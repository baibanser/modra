package service

import (
	"os"
	"reflect"
	"regexp"
	"testing"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/modra/database/seeders"
)

func testRules() []model.AuthRule {
	return []model.AuthRule{
		{ID: 1, Name: "dashboard", Title: "Dashboard", Icon: "fa fa-dashboard", IsMenu: 1, Weigh: 100, Status: "normal"},
		{ID: 13, Name: "dashboard/index", Title: "Index", IsMenu: 0, PID: 1, Weigh: 90, Status: "normal"},
		{ID: 2, Name: "general", Title: "General", Icon: "fa fa-cogs", IsMenu: 1, Weigh: 80, Status: "normal"},
		{ID: 6, Name: "general/config", Title: "Config", Icon: "fa fa-cog", IsMenu: 1, PID: 2, Weigh: 70, Status: "normal"},
		{ID: 18, Name: "general/config/index", IsMenu: 0, PID: 6, Weigh: 60, Status: "normal"},
	}
}

func TestMenusRequireIndexNode(t *testing.T) {
	a := &Access{Rules: testRules(), Nodes: map[string]struct{}{"dashboard": {}, "general": {}, "general/config": {}, "general/config/index": {}}}
	menus := a.Menus()
	if len(menus) != 1 || menus[0].Name != "general" {
		t.Fatalf("未拥有 dashboard/index 时不应显示 dashboard，得到 %+v", menus)
	}
	if len(menus[0].Children) != 1 || menus[0].Children[0].Name != "general/config" {
		t.Fatalf("子菜单构建异常: %+v", menus[0].Children)
	}
	if menus[0].Icon != "fa fa-cogs fa-fw" {
		t.Fatalf("icon 应追加 fa-fw，得到 %q", menus[0].Icon)
	}
	// 拥有 dashboard/index 后 dashboard 显示
	a.Nodes["dashboard/index"] = struct{}{}
	menus = a.Menus()
	if len(menus) != 2 || menus[0].Name != "dashboard" {
		t.Fatalf("拥有 dashboard/index 后应显示 dashboard: %+v", menus)
	}
	if menus[0].Children == nil || len(menus[0].Children) != 0 {
		t.Fatalf("叶子菜单 children 应为空切片: %#v", menus[0].Children)
	}
}

func TestMenusHideChildrenWhenParentHidden(t *testing.T) {
	a := &Access{Rules: testRules(), Nodes: map[string]struct{}{"general/config": {}, "general/config/index": {}}}
	if menus := a.Menus(); len(menus) != 0 {
		t.Fatalf("父节点无权限时子节点不应显示: %+v", menus)
	}
}

func TestAuthorizeRules(t *testing.T) {
	s := &MenuService{}
	super := &Access{Super: true, Nodes: map[string]struct{}{"auth/rule/index": {}}}
	limited := &Access{Nodes: map[string]struct{}{"auth/rule/index": {}, "auth/admin/index": {}}}

	cases := []struct {
		name  string
		acc   *Access
		path  string
		allow bool
		msg   string
	}{
		{"超管任意节点", super, "auth/group/index", true, ""},
		{"auth/rule 非超管即使有节点也拒绝", limited, "auth/rule/index", false, "仅超级管理员可访问"},
		{"auth/rule 超管放行", super, "auth/rule/add", true, ""},
		{"admin multi 超管也拒绝", super, "auth/admin/multi", false, "管理员禁止批量操作"},
		{"group multi 超管也拒绝", super, "auth/group/multi", false, "组别禁止批量操作"},
		{"noNeedRight 登录即可", limited, "index/logout", true, ""},
		{"ajax 显式白名单放行", limited, "ajax/upload", true, ""},
		{"ajax 非白名单拒绝", limited, "ajax/unknown", false, "你没有权限访问"},
		{"附件分类受限管理员拒绝", &Access{Nodes: map[string]struct{}{"general/attachment/index": {}}}, "general/attachment/classify", false, "你没有权限访问"},
		{"附件分类需 edit 节点", &Access{Nodes: map[string]struct{}{"general/attachment/edit": {}}}, "general/attachment/classify", true, ""},
		{"角色树受限管理员拒绝", &Access{Nodes: map[string]struct{}{"auth/group/index": {}}}, "auth/group/roletree", false, "你没有权限访问"},
		{"角色树需 edit 节点", &Access{Nodes: map[string]struct{}{"auth/group/edit": {}}}, "auth/group/roletree", true, ""},
		{"有节点放行", limited, "auth/admin/index", true, ""},
		{"无节点拒绝", limited, "auth/admin/add", false, "你没有权限访问"},
		{"配置远程搜索需配置查看节点", limited, "general/config/selectpage", false, "你没有权限访问"},
		{"配置远程搜索有查看节点放行", &Access{Nodes: map[string]struct{}{"general/config/index": {}}}, "general/config/selectpage", true, ""},
		{"字段清单有查看节点放行", &Access{Nodes: map[string]struct{}{"general/config/index": {}}}, "general/config/get_fields_list", true, ""},
		{"超管可访问配置远程搜索", super, "general/config/selectpage", true, ""},
		{"内容批量动作复用 edit 节点", &Access{Nodes: map[string]struct{}{"cms/archives/edit": {}}}, "cms/archives/move", true, ""},
		{"内容批量动作无 edit 节点拒绝", &Access{Nodes: map[string]struct{}{"cms/archives/index": {}}}, "cms/archives/copy", false, "你没有权限访问"},
		{"单页内容需栏目查看节点", &Access{Nodes: map[string]struct{}{"cms/channel/index": {}}}, "cms/channel/get_page_content", true, ""},
		{"单页内容无查看节点拒绝", &Access{Nodes: map[string]struct{}{"cms/channel/add": {}}}, "cms/channel/get_page_content", false, "你没有权限访问"},
		{"字段清单复用配置查看节点", &Access{Nodes: map[string]struct{}{"cms/config/index": {}}}, "cms/ajax/get_fields_list", true, ""},
		{"唯一性检查无配置节点拒绝", &Access{Nodes: map[string]struct{}{"cms/channel/index": {}}}, "cms/ajax/check_element_available", false, "你没有权限访问"},
		{"nil 权限拒绝", nil, "auth/admin/index", false, "你没有权限访问"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ok, msg := s.Authorize(tc.acc, tc.path)
			if ok != tc.allow || msg != tc.msg {
				t.Fatalf("Authorize(%q) = (%v,%q)，期望 (%v,%q)", tc.path, ok, msg, tc.allow, tc.msg)
			}
		})
	}
}

// TestCMSRoutesHavePermissionCoverage 断言每条 CMS 路由均被权限种子、免权限白名单或节点映射覆盖。
func TestCMSRoutesHavePermissionCoverage(t *testing.T) {
	src, err := os.ReadFile("../mount_cms.go")
	if err != nil {
		t.Fatalf("读取 mount_cms.go 失败: %v", err)
	}
	covered := map[string]bool{}
	for _, r := range seeders.CmsRuleSeeds {
		covered[r.Name] = true
	}
	for path := range noNeedRight {
		covered[path] = true
	}
	for path := range cmsNodeAliases {
		covered[path] = true
	}
	re := regexp.MustCompile(`g\.(?:Get|Post)\("/(cms/[^"]+)"`)
	matches := re.FindAllStringSubmatch(string(src), -1)
	if len(matches) == 0 {
		t.Fatal("未解析到 CMS 路由")
	}
	for _, m := range matches {
		if !covered[m[1]] {
			t.Errorf("CMS 路由 %s 缺少权限节点/免权限/映射", m[1])
		}
	}
}

func TestPathAndRuleNames(t *testing.T) {
	if got := PathFromURL("/admin/api/Auth/Rule/index"); got != "auth/rule/index" {
		t.Fatalf("PathFromURL = %q", got)
	}
	if !IsNoNeedLogin("index/init") || IsNoNeedLogin("auth/admin/index") {
		t.Fatal("IsNoNeedLogin 判定错误")
	}
	if got := (&Access{Super: true}).RuleNames(); !reflect.DeepEqual(got, []string{"*"}) {
		t.Fatalf("超管规则列表 = %v", got)
	}
	if got := (&Access{Nodes: map[string]struct{}{"b": {}, "a": {}}}).RuleNames(); !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("普通规则列表 = %v", got)
	}
}
