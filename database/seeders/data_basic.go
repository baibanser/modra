package seeders

// ConfigSeed 系统配置种子（来源：FastAdmin fa_config，group 重命名为 group_key）。
type ConfigSeed struct {
	ID       int64
	Name     string
	GroupKey string
	Title    string
	Tip      string
	Type     string
	Visible  string
	Value    string
	Content  string
	Rule     string
	Extend   string
	Setting  string
}

var ConfigSeeds = []ConfigSeed{
	{1, "name", "basic", "Site name", "请填写站点名称", "string", "", "我的网站", "", "required", "", ""},
	{2, "beian", "basic", "Beian", "粤ICP备15000000号-1", "string", "", "", "", "", "", ""},
	{3, "cdnurl", "basic", "Cdn url", "如果全站静态资源使用第三方云储存请配置该值", "string", "", "", "", "", "", ""},
	{4, "version", "basic", "Version", "如果静态资源有变动请重新配置该值", "string", "", "1.0.1", "", "required", "", ""},
	{5, "timezone", "basic", "Timezone", "", "string", "", "Asia/Shanghai", "", "required", "", ""},
	{6, "forbiddenip", "basic", "Forbidden ip", "一行一条记录", "text", "", "", "", "", "", ""},
	{7, "languages", "basic", "Languages", "", "array", "", "{\"backend\":\"zh-cn\",\"frontend\":\"zh-cn\"}", "", "required", "", ""},
	{8, "fixedpage", "basic", "Fixed page", "请输入左侧菜单栏存在的链接", "string", "", "dashboard", "", "required", "", ""},
	{9, "categorytype", "dictionary", "Category type", "", "array", "", "{\"default\":\"Default\",\"page\":\"Page\",\"article\":\"Article\",\"test\":\"Test\"}", "", "", "", ""},
	{10, "configgroup", "dictionary", "Config group", "", "array", "", "{\"basic\":\"Basic\",\"email\":\"Email\",\"dictionary\":\"Dictionary\",\"user\":\"User\",\"example\":\"Example\"}", "", "", "", ""},
	{11, "mail_type", "email", "Mail type", "选择邮件发送方式", "select", "", "1", "[\"请选择\",\"SMTP\"]", "", "", ""},
	{12, "mail_smtp_host", "email", "Mail smtp host", "错误的配置发送邮件会导致服务器超时", "string", "", "smtp.qq.com", "", "", "", ""},
	{13, "mail_smtp_port", "email", "Mail smtp port", "(不加密默认25,SSL默认465,TLS默认587)", "string", "", "465", "", "", "", ""},
	{14, "mail_smtp_user", "email", "Mail smtp user", "（填写完整用户名）", "string", "", "", "", "", "", ""},
	{15, "mail_smtp_pass", "email", "Mail smtp password", "（填写您的密码或授权码）", "password", "", "", "", "", "", ""},
	{16, "mail_verify_type", "email", "Mail vertify type", "（SMTP验证方式[推荐SSL]）", "select", "", "2", "[\"无\",\"TLS\",\"SSL\"]", "", "", ""},
	{17, "mail_from", "email", "Mail from", "", "string", "", "", "", "", "", ""},
	{18, "attachmentcategory", "dictionary", "Attachment category", "", "array", "", "{\"category1\":\"Category1\",\"category2\":\"Category2\",\"custom\":\"Custom\"}", "", "", "", ""},
}

// CategorySeed 分类种子（13 条）。
type CategorySeed struct {
	ID          int64
	PID         int64
	Type        string
	Name        string
	Nickname    string
	Flag        string
	Image       string
	Keywords    string
	Description string
	Diyname     string
	CreateTime  int64
	UpdateTime  int64
	Weigh       int64
	Status      string
}

var CategorySeeds = []CategorySeed{
	{1, 0, "page", "官方新闻", "news", "recommend", "/assets/img/qrcode.png", "", "", "news", 1491635035, 1491635035, 1, "normal"},
	{2, 0, "page", "移动应用", "mobileapp", "hot", "/assets/img/qrcode.png", "", "", "mobileapp", 1491635035, 1491635035, 2, "normal"},
	{3, 2, "page", "微信公众号", "wechatpublic", "index", "/assets/img/qrcode.png", "", "", "wechatpublic", 1491635035, 1491635035, 3, "normal"},
	{4, 2, "page", "Android开发", "android", "recommend", "/assets/img/qrcode.png", "", "", "android", 1491635035, 1491635035, 4, "normal"},
	{5, 0, "page", "软件产品", "software", "recommend", "/assets/img/qrcode.png", "", "", "software", 1491635035, 1491635035, 5, "normal"},
	{6, 5, "page", "网站建站", "website", "recommend", "/assets/img/qrcode.png", "", "", "website", 1491635035, 1491635035, 6, "normal"},
	{7, 5, "page", "企业管理软件", "company", "index", "/assets/img/qrcode.png", "", "", "company", 1491635035, 1491635035, 7, "normal"},
	{8, 6, "page", "PC端", "website-pc", "recommend", "/assets/img/qrcode.png", "", "", "website-pc", 1491635035, 1491635035, 8, "normal"},
	{9, 6, "page", "移动端", "website-mobile", "recommend", "/assets/img/qrcode.png", "", "", "website-mobile", 1491635035, 1491635035, 9, "normal"},
	{10, 7, "page", "CRM系统 ", "company-crm", "recommend", "/assets/img/qrcode.png", "", "", "company-crm", 1491635035, 1491635035, 10, "normal"},
	{11, 7, "page", "SASS平台软件", "company-sass", "recommend", "/assets/img/qrcode.png", "", "", "company-sass", 1491635035, 1491635035, 11, "normal"},
	{12, 0, "test", "测试1", "test1", "recommend", "/assets/img/qrcode.png", "", "", "test1", 1491635035, 1491635035, 12, "normal"},
	{13, 0, "test", "测试2", "test2", "recommend", "/assets/img/qrcode.png", "", "", "test2", 1491635035, 1491635035, 13, "normal"},
}

// UserRuleSeed 会员规则种子（12 条）。
type UserRuleSeed struct {
	ID         int64
	PID        int64
	Name       string
	Title      string
	Remark     string
	IsMenu     int
	CreateTime int64
	UpdateTime int64
	Weigh      int64
	Status     string
}

var UserRuleSeeds = []UserRuleSeed{
	{1, 0, "index", "Frontend", "", 1, 1491635035, 1491635035, 1, "normal"},
	{2, 0, "api", "API Interface", "", 1, 1491635035, 1491635035, 2, "normal"},
	{3, 1, "user", "User Module", "", 1, 1491635035, 1491635035, 12, "normal"},
	{4, 2, "user", "User Module", "", 1, 1491635035, 1491635035, 11, "normal"},
	{5, 3, "index/user/login", "Login", "", 0, 1491635035, 1491635035, 5, "normal"},
	{6, 3, "index/user/register", "Register", "", 0, 1491635035, 1491635035, 7, "normal"},
	{7, 3, "index/user/index", "User Center", "", 0, 1491635035, 1491635035, 9, "normal"},
	{8, 3, "index/user/profile", "Profile", "", 0, 1491635035, 1491635035, 4, "normal"},
	{9, 4, "api/user/login", "Login", "", 0, 1491635035, 1491635035, 6, "normal"},
	{10, 4, "api/user/register", "Register", "", 0, 1491635035, 1491635035, 8, "normal"},
	{11, 4, "api/user/index", "User Center", "", 0, 1491635035, 1491635035, 10, "normal"},
	{12, 4, "api/user/profile", "Profile", "", 0, 1491635035, 1491635035, 3, "normal"},
}
