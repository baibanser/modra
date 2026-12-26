package seeders

// RuleSeed 权限规则种子（来源：FastAdmin 1.6.11 安装 SQL fa_auth_rule，剔除插件节点 4、55–60、63–65 共 72 条，另增本项目日志节点 2 条，共 74 条）。
type RuleSeed struct {
	ID         int64
	Type       string
	PID        int64
	Name       string
	Title      string
	Icon       string
	URL        string
	Condition  string
	Remark     string
	IsMenu     int
	MenuType   *string
	Extend     string
	Py         string
	Pinyin     string
	CreateTime int64
	UpdateTime int64
	Weigh      int
	Status     string
}

var RuleSeeds = []RuleSeed{
	{1, "file", 0, "dashboard", "Dashboard", "fa fa-dashboard", "", "", "Dashboard tips", 1, nil, "", "kzt", "kongzhitai", 1491635035, 1491635035, 143, "normal"},
	{2, "file", 0, "general", "General", "fa fa-cogs", "", "", "", 1, nil, "", "cggl", "changguiguanli", 1491635035, 1491635035, 137, "normal"},
	{3, "file", 0, "category", "Category", "fa fa-leaf", "", "", "Category tips", 1, nil, "", "flgl", "fenleiguanli", 1491635035, 1491635035, 119, "normal"},
	{5, "file", 0, "auth", "Auth", "fa fa-group", "", "", "", 1, nil, "", "qxgl", "quanxianguanli", 1491635035, 1491635035, 99, "normal"},
	{6, "file", 2, "general/config", "Config", "fa fa-cog", "", "", "Config tips", 1, nil, "", "xtpz", "xitongpeizhi", 1491635035, 1491635035, 60, "normal"},
	{7, "file", 2, "general/attachment", "Attachment", "fa fa-file-image-o", "", "", "Attachment tips", 1, nil, "", "fjgl", "fujianguanli", 1491635035, 1491635035, 53, "normal"},
	{8, "file", 2, "general/profile", "Profile", "fa fa-user", "", "", "", 1, nil, "", "grzl", "gerenziliao", 1491635035, 1491635035, 34, "normal"},
	{9, "file", 5, "auth/admin", "Admin", "fa fa-user", "", "", "Admin tips", 1, nil, "", "glygl", "guanliyuanguanli", 1491635035, 1491635035, 118, "normal"},
	{10, "file", 5, "auth/adminlog", "Admin log", "fa fa-list-alt", "", "", "Admin log tips", 1, nil, "", "glyrz", "guanliyuanrizhi", 1491635035, 1491635035, 113, "normal"},
	{11, "file", 5, "auth/group", "Group", "fa fa-group", "", "", "Group tips", 1, nil, "", "jsz", "juesezu", 1491635035, 1491635035, 109, "normal"},
	{12, "file", 5, "auth/rule", "Rule", "fa fa-bars", "", "", "Rule tips", 1, nil, "", "cdgz", "caidanguize", 1491635035, 1491635035, 104, "normal"},
	{13, "file", 1, "dashboard/index", "View", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 136, "normal"},
	{14, "file", 1, "dashboard/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 135, "normal"},
	{15, "file", 1, "dashboard/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 133, "normal"},
	{16, "file", 1, "dashboard/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 134, "normal"},
	{17, "file", 1, "dashboard/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 132, "normal"},
	{18, "file", 6, "general/config/index", "View", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 52, "normal"},
	{19, "file", 6, "general/config/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 51, "normal"},
	{20, "file", 6, "general/config/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 50, "normal"},
	{21, "file", 6, "general/config/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 49, "normal"},
	{22, "file", 6, "general/config/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 48, "normal"},
	{23, "file", 7, "general/attachment/index", "View", "fa fa-circle-o", "", "", "Attachment tips", 0, nil, "", "", "", 1491635035, 1491635035, 59, "normal"},
	{24, "file", 7, "general/attachment/select", "Select attachment", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 58, "normal"},
	{25, "file", 7, "general/attachment/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 57, "normal"},
	{26, "file", 7, "general/attachment/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 56, "normal"},
	{27, "file", 7, "general/attachment/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 55, "normal"},
	{28, "file", 7, "general/attachment/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 54, "normal"},
	{29, "file", 8, "general/profile/index", "View", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 33, "normal"},
	{30, "file", 8, "general/profile/update", "Update profile", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 32, "normal"},
	{31, "file", 8, "general/profile/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 31, "normal"},
	{32, "file", 8, "general/profile/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 30, "normal"},
	{33, "file", 8, "general/profile/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 29, "normal"},
	{34, "file", 8, "general/profile/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 28, "normal"},
	{35, "file", 3, "category/index", "View", "fa fa-circle-o", "", "", "Category tips", 0, nil, "", "", "", 1491635035, 1491635035, 142, "normal"},
	{36, "file", 3, "category/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 141, "normal"},
	{37, "file", 3, "category/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 140, "normal"},
	{38, "file", 3, "category/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 139, "normal"},
	{39, "file", 3, "category/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 138, "normal"},
	{40, "file", 9, "auth/admin/index", "View", "fa fa-circle-o", "", "", "Admin tips", 0, nil, "", "", "", 1491635035, 1491635035, 117, "normal"},
	{41, "file", 9, "auth/admin/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 116, "normal"},
	{42, "file", 9, "auth/admin/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 115, "normal"},
	{43, "file", 9, "auth/admin/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 114, "normal"},
	{44, "file", 10, "auth/adminlog/index", "View", "fa fa-circle-o", "", "", "Admin log tips", 0, nil, "", "", "", 1491635035, 1491635035, 112, "normal"},
	{45, "file", 10, "auth/adminlog/detail", "Detail", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 111, "normal"},
	{46, "file", 10, "auth/adminlog/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 110, "normal"},
	{47, "file", 11, "auth/group/index", "View", "fa fa-circle-o", "", "", "Group tips", 0, nil, "", "", "", 1491635035, 1491635035, 108, "normal"},
	{48, "file", 11, "auth/group/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 107, "normal"},
	{49, "file", 11, "auth/group/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 106, "normal"},
	{50, "file", 11, "auth/group/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 105, "normal"},
	{51, "file", 12, "auth/rule/index", "View", "fa fa-circle-o", "", "", "Rule tips", 0, nil, "", "", "", 1491635035, 1491635035, 103, "normal"},
	{52, "file", 12, "auth/rule/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 102, "normal"},
	{53, "file", 12, "auth/rule/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 101, "normal"},
	{54, "file", 12, "auth/rule/del", "Delete", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 100, "normal"},
	{66, "file", 0, "user", "User", "fa fa-user-circle", "", "", "", 1, nil, "", "hygl", "huiyuanguanli", 1491635035, 1491635035, 0, "normal"},
	{67, "file", 66, "user/user", "User", "fa fa-user", "", "", "", 1, nil, "", "hygl", "huiyuanguanli", 1491635035, 1491635035, 0, "normal"},
	{68, "file", 67, "user/user/index", "View", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{69, "file", 67, "user/user/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{70, "file", 67, "user/user/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{71, "file", 67, "user/user/del", "Del", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{72, "file", 67, "user/user/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{73, "file", 66, "user/group", "User group", "fa fa-users", "", "", "", 1, nil, "", "hyfz", "huiyuanfenzu", 1491635035, 1491635035, 0, "normal"},
	{74, "file", 73, "user/group/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{75, "file", 73, "user/group/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{76, "file", 73, "user/group/index", "View", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{77, "file", 73, "user/group/del", "Del", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{78, "file", 73, "user/group/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{79, "file", 66, "user/rule", "User rule", "fa fa-circle-o", "", "", "", 1, nil, "", "hygz", "huiyuanguize", 1491635035, 1491635035, 0, "normal"},
	{80, "file", 79, "user/rule/index", "View", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{81, "file", 79, "user/rule/del", "Del", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{82, "file", 79, "user/rule/add", "Add", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{83, "file", 79, "user/rule/edit", "Edit", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{84, "file", 79, "user/rule/multi", "Multi", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	// 本项目新增：会员余额/积分变动日志权限节点（FastAdmin 核心无对应页面）。
	{85, "file", 66, "user/money_log/index", "Balance log", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
	{86, "file", 66, "user/score_log/index", "Score log", "fa fa-circle-o", "", "", "", 0, nil, "", "", "", 1491635035, 1491635035, 0, "normal"},
}

func ptrString(s string) *string { return &s }
