package seeders

// CMS 一期（P1）权限规则种子：顶级 cms + 站点配置/栏目/内容/模型/字段/标签。
// ID 从 87 起（现有规则最大 ID 为 86，75–86 已占用），并用 CmsRuleSeedNames 做冲突断言。

// CmsRuleSeeds 是 CMS P1 权限/菜单节点。
var CmsRuleSeeds = []RuleSeed{
	{87, "file", 0, "cms", "CMS管理", "fa fa-file-text", "", "", "", 1, nil, "", "cms", "cms", 1491635035, 1491635035, 30, "normal"},

	{88, "file", 87, "cms/config", "站点配置", "fa fa-gears", "", "", "", 1, nil, "", "zdpz", "zhandianpeizhi", 1491635035, 1491635035, 22, "normal"},
	{89, "file", 88, "cms/config/index", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	{90, "file", 87, "cms/channel", "栏目管理", "fa fa-list", "", "", "用于管理网站分类、设置导航分类", 1, nil, "", "lmgl", "lanmuguanli", 1491635035, 1491635035, 20, "normal"},
	{91, "file", 90, "cms/channel/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{92, "file", 90, "cms/channel/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{93, "file", 90, "cms/channel/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{94, "file", 90, "cms/channel/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{95, "file", 90, "cms/channel/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{96, "file", 90, "cms/channel/admin", "栏目授权", "fa fa-circle-o", "", "", "分配管理员可管理的栏目数据，需先开启站点配置栏目授权开关", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	{97, "file", 87, "cms/archives", "内容管理", "fa fa-file-text-o", "", "", "", 1, nil, "", "nrgl", "neirongguanli", 1491635035, 1491635035, 19, "normal"},
	{98, "file", 97, "cms/archives/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{99, "file", 97, "cms/archives/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{100, "file", 97, "cms/archives/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{101, "file", 97, "cms/archives/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{102, "file", 97, "cms/archives/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{103, "file", 97, "cms/archives/recyclebin", "回收站", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{104, "file", 97, "cms/archives/restore", "还原", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{105, "file", 97, "cms/archives/destroy", "真实删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	{106, "file", 87, "cms/modelx", "模型管理", "fa fa-th", "", "", "在线添加修改删除模型，管理模型字段", 1, nil, "", "mxgl", "moxingguanli", 1491635035, 1491635035, 18, "normal"},
	{107, "file", 106, "cms/modelx/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{108, "file", 106, "cms/modelx/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{109, "file", 106, "cms/modelx/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{110, "file", 106, "cms/modelx/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{111, "file", 106, "cms/modelx/duplicate", "复制", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{112, "file", 106, "cms/modelx/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	// 字段管理为隐藏菜单（仅作权限节点，页面内嵌在模型管理中）。
	{113, "file", 87, "cms/fields", "字段管理", "fa fa-fields", "", "", "用于管理模型及来源表字段", 0, nil, "", "zdgl", "ziduanguanli", 1491635035, 1491635035, 0, "normal"},
	{114, "file", 113, "cms/fields/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{115, "file", 113, "cms/fields/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{116, "file", 113, "cms/fields/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{117, "file", 113, "cms/fields/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{118, "file", 113, "cms/fields/duplicate", "复制", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{119, "file", 113, "cms/fields/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	{120, "file", 87, "cms/tag", "标签管理", "fa fa-tags", "", "", "用于管理内容关联的标签", 1, nil, "", "bqgl", "biaoqianguanli", 1491635035, 1491635035, 17, "normal"},
	{121, "file", 120, "cms/tag/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{122, "file", 120, "cms/tag/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{123, "file", 120, "cms/tag/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{124, "file", 120, "cms/tag/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{125, "file", 120, "cms/tag/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	// ---- P2 内容类型：单页 / 专区 / 区块 / 搜索记录 ----
	{126, "file", 87, "cms/page", "单页管理", "fa fa-file", "", "", "用于管理网站的单页内容", 1, nil, "", "dygl", "danyeguanli", 1491635035, 1491635035, 15, "normal"},
	{127, "file", 126, "cms/page/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{128, "file", 126, "cms/page/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{129, "file", 126, "cms/page/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{130, "file", 126, "cms/page/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{131, "file", 126, "cms/page/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{132, "file", 126, "cms/page/recyclebin", "回收站", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{133, "file", 126, "cms/page/restore", "还原", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{134, "file", 126, "cms/page/destroy", "真实删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{135, "file", 126, "cms/page/select", "选择", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	{136, "file", 87, "cms/special", "专题管理", "fa fa-newspaper-o", "", "", "用于管理网站专题", 1, nil, "", "ztgl", "zhuantiguanli", 1491635035, 1491635035, 14, "normal"},
	{137, "file", 136, "cms/special/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{138, "file", 136, "cms/special/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{139, "file", 136, "cms/special/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{140, "file", 136, "cms/special/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{141, "file", 136, "cms/special/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{142, "file", 136, "cms/special/recyclebin", "回收站", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{143, "file", 136, "cms/special/restore", "还原", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{144, "file", 136, "cms/special/destroy", "真实删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{145, "file", 136, "cms/special/select", "选择", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	{146, "file", 87, "cms/block", "区块管理", "fa fa-th-large", "", "", "用于管理站点自定义区块", 1, nil, "", "qkgl", "kuaiangguanli", 1491635035, 1491635035, 16, "normal"},
	{147, "file", 146, "cms/block/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{148, "file", 146, "cms/block/add", "添加", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{149, "file", 146, "cms/block/edit", "修改", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{150, "file", 146, "cms/block/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{151, "file", 146, "cms/block/multi", "批量更新", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{152, "file", 146, "cms/block/selectpage_type", "区块类型", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},

	{153, "file", 87, "cms/search_log", "搜索记录管理", "fa fa-history", "", "", "用于管理网站搜索记录", 1, nil, "", "ssjl", "sousuojilu", 1491635035, 1491635035, 13, "normal"},
	{154, "file", 153, "cms/search_log/index", "查看", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{155, "file", 153, "cms/search_log/del", "删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{156, "file", 153, "cms/search_log/multi", "批量删除", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{157, "file", 153, "cms/search_log/clear", "清空", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
}
