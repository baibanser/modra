package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// ConfigOption 是配置中心下拉选项。
type ConfigOption struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

// ConfigRow 是配置项完整行。
type ConfigRow struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	GroupKey string `json:"group_key"`
	Title    string `json:"title"`
	Tip      string `json:"tip"`
	Type     string `json:"type"`
	Visible  string `json:"visible"`
	Value    string `json:"value"`
	Content  string `json:"content"`
	Rule     string `json:"rule"`
	Extend   string `json:"extend"`
	Setting  string `json:"setting"`
}

// ConfigGroup 是配置分组（Tab）。
type ConfigGroup struct {
	Name  string      `json:"name"`
	Title string      `json:"title"`
	List  []ConfigRow `json:"list"`
}

// ConfigIndexResult 配置中心首页数据。
type ConfigIndexResult struct {
	GroupList []ConfigGroup  `json:"group_list"`
	TypeList  []ConfigOption `json:"type_list"`
	RuleList  []ConfigOption `json:"rule_list"`
}

// configTypes 对齐 Config::getTypeList() 的 23 种可选类型（不含内部 bool）。
var configTypes = []ConfigOption{
	{"string", "单行文本"}, {"password", "密码"}, {"text", "多行文本"}, {"editor", "富文本"},
	{"number", "数字"}, {"date", "日期"}, {"time", "时间"}, {"datetime", "日期时间"},
	{"datetimerange", "日期时间区间"}, {"select", "单选下拉"}, {"selects", "多选下拉"},
	{"image", "单图"}, {"images", "多图"}, {"file", "单文件"}, {"files", "多文件"},
	{"switch", "开关"}, {"checkbox", "复选框"}, {"radio", "单选框"}, {"city", "省市区"},
	{"selectpage", "远程单选"}, {"selectpages", "远程多选"}, {"array", "键值对"}, {"custom", "自定义"},
}

var configRules = []ConfigOption{
	{"required", "必填"}, {"email", "邮箱"}, {"mobile", "手机号"}, {"url", "URL"},
	{"number", "数字"}, {"integer", "整数"}, {"username", "用户名"}, {"password", "密码"},
	{"digits", "数字串"},
}

var configTypeSet = func() map[string]bool {
	m := map[string]bool{"bool": true}
	for _, t := range configTypes {
		m[t.Value] = true
	}
	return m
}()

var configNameRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]{0,29}$`)

// dictConfigNames 是需要翻译展示标签（保留键）的字典类型配置项。
var dictConfigNames = map[string]bool{"categorytype": true, "configgroup": true, "attachmentcategory": true}

// configGroupLabels 对齐 FastAdmin general/config.php 的分组标签（与通用字典中的 Email/User 文案不同）。
var configGroupLabels = map[string]string{
	"Basic":      "基础配置",
	"Email":      "邮件配置",
	"Dictionary": "字典配置",
	"User":       "会员配置",
	"Example":    "示例分组",
}

func configGroupLabel(raw string) string {
	if v, ok := configGroupLabels[raw]; ok {
		return v
	}
	return i18n.T(raw)
}

// translateDictLabels 对字典 JSON 的显示标签做 zh-cn 翻译，保留键与顺序；非对象原样返回。
func translateDictLabels(raw string) string {
	return translateDictValues(raw, i18n.T)
}

// translateConfigGroupLabels 对配置分组字典（configgroup）的显示标签翻译，使用分组专用文案
// （邮件配置/会员配置，区别于通用字典的 Email/User）。
func translateConfigGroupLabels(raw string) string {
	return translateDictValues(raw, configGroupLabel)
}

func translateDictValues(raw string, translate func(string) string) string {
	keys, vals := orderedJSONKeys(raw)
	if len(keys) == 0 {
		return raw
	}
	var b strings.Builder
	b.WriteByte('{')
	for i, k := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		vb, _ := json.Marshal(translate(vals[k]))
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.String()
}

// configTables 是配置项 selectpage 允许查询的业务表白名单（排除 admin 等敏感表）。
var configTables = []string{"users", "user_group", "auth_group", "category", "config", "attachment"}

// sensitiveConfigColumns 是远程搜索/字段清单禁止暴露的敏感列名。
var sensitiveConfigColumns = map[string]bool{
	"password": true, "token": true, "salt": true, "secret": true, "safecode": true,
	"session": true, "sessionid": true, "verification": true, "value": true, "content": true,
}

func sensitiveConfigColumn(col string) bool {
	return sensitiveConfigColumns[strings.ToLower(strings.TrimSpace(col))]
}

func configInvalid(msg string) error { return errs.NewError("config.invalid", msg) }

func orderedJSONKeys(raw string) ([]string, map[string]string) {
	keys := make([]string, 0)
	vals := map[string]string{}
	dec := json.NewDecoder(strings.NewReader(strings.TrimSpace(raw)))
	tok, err := dec.Token()
	if err != nil {
		return keys, vals
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return keys, vals
	}
	for dec.More() {
		kt, err := dec.Token()
		if err != nil {
			break
		}
		k, ok := kt.(string)
		if !ok {
			break
		}
		var v any
		if err := dec.Decode(&v); err != nil {
			break
		}
		keys = append(keys, k)
		switch x := v.(type) {
		case string:
			vals[k] = x
		default:
			b, _ := json.Marshal(x)
			vals[k] = string(b)
		}
	}
	return keys, vals
}

func (s *ConfigService) allRows(ctx context.Context) ([]ConfigRow, error) {
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("name",''),COALESCE("group_key",''),COALESCE("title",''),COALESCE("tip",''),
		COALESCE("type",''),COALESCE("visible",''),COALESCE("value",''),COALESCE("content",''),COALESCE("rule",''),
		COALESCE("extend",''),COALESCE("setting",'') FROM "config" ORDER BY "id" ASC`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询配置失败")
	}
	defer rows.Close()
	out := make([]ConfigRow, 0, 32)
	for rows.Next() {
		var r ConfigRow
		if err := rows.Scan(&r.ID, &r.Name, &r.GroupKey, &r.Title, &r.Tip, &r.Type, &r.Visible, &r.Value, &r.Content,
			&r.Rule, &r.Extend, &r.Setting); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取配置失败")
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Index 返回按 configgroup 顺序分组的配置列表、23 种类型与规则清单。
func (s *ConfigService) Index(ctx context.Context) (*ConfigIndexResult, error) {
	all, err := s.allRows(ctx)
	if err != nil {
		return nil, err
	}
	groupKeys := []string{"basic", "email", "dictionary", "user", "example"}
	groupTitles := map[string]string{"basic": "基础配置", "email": "邮件配置", "dictionary": "字典配置", "user": "会员配置", "example": "示例分组"}
	for _, r := range all {
		if r.Name == "configgroup" {
			if keys, vals := orderedJSONKeys(r.Value); len(keys) > 0 {
				groupKeys = keys
				for k, v := range vals {
					groupTitles[k] = configGroupLabel(v)
				}
			}
			break
		}
	}
	order := map[string]int{}
	for i, k := range groupKeys {
		order[k] = i
	}
	grouped := map[string][]ConfigRow{}
	for _, r := range all {
		if _, ok := order[r.GroupKey]; !ok {
			continue // 不在 configgroup 中的分组不展示
		}
		r.Title = i18n.T(r.Title)
		if r.Name == "configgroup" {
			r.Value = translateConfigGroupLabels(r.Value)
		} else if dictConfigNames[r.Name] {
			r.Value = translateDictLabels(r.Value)
		}
		grouped[r.GroupKey] = append(grouped[r.GroupKey], r)
	}
	res := &ConfigIndexResult{TypeList: configTypes, RuleList: configRules}
	for _, k := range groupKeys {
		list := grouped[k]
		if list == nil {
			list = []ConfigRow{}
		}
		// 与 FastAdmin 一致：空分组也展示标签页。
		res.GroupList = append(res.GroupList, ConfigGroup{Name: k, Title: groupTitles[k], List: list})
	}
	return res, nil
}

// SaveValues 按配置名批量更新 value（忽略 cdnurl），校验配置项存在性与规则/类型后写库并清缓存。
func (s *ConfigService) SaveValues(ctx context.Context, row map[string]string) error {
	if len(row) == 0 {
		return configInvalid("参数错误")
	}
	names := make([]string, 0, len(row))
	for name := range row {
		if name == "cdnurl" || strings.TrimSpace(name) == "" {
			continue
		}
		names = append(names, name)
	}
	if len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	all, err := s.allRows(ctx)
	if err != nil {
		return err
	}
	byName := make(map[string]ConfigRow, len(all))
	for _, r := range all {
		byName[r.Name] = r
	}
	for _, name := range names {
		meta, ok := byName[name]
		if !ok {
			return configInvalid("配置项不存在: " + name)
		}
		if verr := validateConfigValue(meta, row[name]); verr != nil {
			return verr
		}
	}
	err = s.db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for _, name := range names {
			if _, err := tx.Exec(ctx, `UPDATE "config" SET "value"=$1 WHERE "name"=$2`, row[name], name); err != nil {
				return errs.Wrap(err, "internal_error", "保存配置失败")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.Invalidate(ctx)
	return nil
}

var (
	configNumberRe  = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	configIntegerRe = regexp.MustCompile(`^-?\d+$`)
	configDigitsRe  = regexp.MustCompile(`^\d+$`)
	configUserRe    = regexp.MustCompile(`^[A-Za-z0-9_]{3,30}$`)
	configPassRe    = regexp.MustCompile(`^\S{6,30}$`)
)

// validateConfigValue 校验配置值：长度、array/switch 类型与 config.rule（支持 | 分隔多规则）。
func validateConfigValue(meta ConfigRow, val string) error {
	title := i18n.T(meta.Title)
	if len([]byte(val)) > 65535 {
		return configInvalid("配置项「" + title + "」的值长度超出限制")
	}
	for _, raw := range strings.Split(meta.Rule, "|") {
		rule := strings.ToLower(strings.TrimSpace(raw))
		if rule == "" {
			continue
		}
		if msg := checkConfigRule(rule, val); msg != "" {
			return configInvalid("配置项「" + title + "」" + msg)
		}
	}
	if meta.Type == "array" && strings.TrimSpace(val) != "" {
		var v any
		if err := json.Unmarshal([]byte(val), &v); err != nil {
			return configInvalid("配置项「" + title + "」必须为合法 JSON")
		}
	}
	if meta.Type == "switch" && val != "" && val != "0" && val != "1" {
		return configInvalid("配置项「" + title + "」开关取值只能为 0 或 1")
	}
	return nil
}

// checkConfigRule 校验单条规则；非必填规则对空值放行（与前端校验行为一致）。
func checkConfigRule(rule, val string) string {
	v := strings.TrimSpace(val)
	if rule == "required" {
		if v == "" {
			return "不能为空"
		}
		return ""
	}
	if v == "" {
		return ""
	}
	switch rule {
	case "email":
		if !emailRe.MatchString(v) || len(v) > 100 {
			return "邮箱格式不正确"
		}
	case "mobile":
		if !mobileRe.MatchString(v) {
			return "手机号格式不正确"
		}
	case "url":
		u, err := url.Parse(v)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "URL 格式不正确"
		}
	case "number":
		if !configNumberRe.MatchString(v) {
			return "必须为数字"
		}
	case "integer":
		if !configIntegerRe.MatchString(v) {
			return "必须为整数"
		}
	case "digits":
		if !configDigitsRe.MatchString(v) {
			return "必须为数字串"
		}
	case "username":
		if !configUserRe.MatchString(v) {
			return "用户名须为 3-30 位字母数字下划线"
		}
	case "password":
		if !configPassRe.MatchString(v) {
			return "密码须为 6-30 位非空白字符"
		}
	}
	return ""
}

// ConfigSaveInput 配置项元数据新增/编辑入参。
type ConfigSaveInput struct {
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

func (s *ConfigService) normalizeInput(ctx context.Context, in *ConfigSaveInput, selfID int64) error {
	in.Name = strings.TrimSpace(in.Name)
	in.GroupKey = strings.TrimSpace(in.GroupKey)
	in.Title = strings.TrimSpace(in.Title)
	in.Tip = strings.TrimSpace(in.Tip)
	in.Type = strings.TrimSpace(in.Type)
	in.Visible = strings.TrimSpace(in.Visible)
	in.Rule = strings.TrimSpace(in.Rule)
	in.Extend = strings.TrimSpace(in.Extend)
	in.Setting = strings.TrimSpace(in.Setting)
	if !configNameRe.MatchString(in.Name) {
		return configInvalid("变量名必须以字母/下划线开头，仅含字母数字下划线且不超过30个字符")
	}
	if in.GroupKey == "" {
		return configInvalid("请选择配置分组")
	}
	if in.Title == "" || len([]rune(in.Title)) > 100 {
		return configInvalid("配置标题不能为空且不超过100个字符")
	}
	if len([]rune(in.Tip)) > 100 {
		return configInvalid("配置提示不能超过100个字符")
	}
	if !configTypeSet[in.Type] {
		return configInvalid("配置类型非法")
	}
	if len(in.Visible) > 255 || len(in.Rule) > 100 || len(in.Extend) > 255 || len(in.Setting) > 255 {
		return configInvalid("字段长度超出限制")
	}
	if in.Setting != "" {
		var m map[string]any
		if err := json.Unmarshal([]byte(in.Setting), &m); err != nil {
			return configInvalid("配置 setting 必须为 JSON 对象")
		}
	}
	// 分组必须存在于 configgroup
	all, err := s.allRows(ctx)
	if err != nil {
		return err
	}
	validGroup := false
	for _, r := range all {
		if r.Name == "configgroup" {
			if keys, _ := orderedJSONKeys(r.Value); len(keys) > 0 {
				for _, k := range keys {
					if k == in.GroupKey {
						validGroup = true
					}
				}
			} else {
				validGroup = true
			}
		}
		if strings.EqualFold(r.Name, in.Name) && r.ID != selfID {
			return configInvalid("变量名已存在")
		}
	}
	if !validGroup {
		return configInvalid("配置分组不存在")
	}
	return nil
}

// AddConfig 新增配置项。
func (s *ConfigService) AddConfig(ctx context.Context, in ConfigSaveInput) (int64, error) {
	if err := s.normalizeInput(ctx, &in, 0); err != nil {
		return 0, err
	}
	rows, err := s.db.Query(ctx, `INSERT INTO "config" ("name","group_key","title","tip","type","visible","value","content","rule","extend","setting")
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING "id"`,
		in.Name, in.GroupKey, in.Title, in.Tip, in.Type, in.Visible, in.Value, in.Content, in.Rule, in.Extend, in.Setting)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "新增配置失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return 0, errs.NewError("internal_error", "新增配置失败")
	}
	var id int64
	if err := rows.Scan(&id); err != nil {
		return 0, errs.Wrap(err, "internal_error", "读取配置 ID 失败")
	}
	s.Invalidate(ctx)
	return id, rows.Err()
}

// EditGet 返回配置项元数据。
func (s *ConfigService) EditGet(ctx context.Context, id int64) (*ConfigRow, error) {
	all, err := s.allRows(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			r := all[i]
			return &r, nil
		}
	}
	return nil, errs.NewError("not_found", "未找到记录")
}

// EditConfig 保存配置项元数据。
func (s *ConfigService) EditConfig(ctx context.Context, id int64, in ConfigSaveInput) error {
	if _, err := s.EditGet(ctx, id); err != nil {
		return err
	}
	if err := s.normalizeInput(ctx, &in, id); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE "config" SET "name"=$1,"group_key"=$2,"title"=$3,"tip"=$4,"type"=$5,"visible"=$6,
		"value"=$7,"content"=$8,"rule"=$9,"extend"=$10,"setting"=$11 WHERE "id"=$12`,
		in.Name, in.GroupKey, in.Title, in.Tip, in.Type, in.Visible, in.Value, in.Content, in.Rule, in.Extend, in.Setting, id); err != nil {
		return errs.Wrap(err, "internal_error", "保存配置失败")
	}
	s.Invalidate(ctx)
	return nil
}

// DelConfig 删除配置项。
func (s *ConfigService) DelConfig(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	r, err := s.db.Exec(ctx, `DELETE FROM "config" WHERE "id" = ANY($1::bigint[])`, ids)
	if err != nil {
		return 0, errs.Wrap(err, "internal_error", "删除配置失败")
	}
	s.Invalidate(ctx)
	return r.RowsAffected(), nil
}

// ExistsName 判断变量名是否已存在（排除 id）。
func (s *ConfigService) ExistsName(ctx context.Context, name string, excludeID int64) (bool, error) {
	n, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "config" WHERE lower("name")=lower($1) AND "id"<>$2`, strings.TrimSpace(name), excludeID)
	if err != nil {
		return false, errs.Wrap(err, "internal_error", "校验变量名失败")
	}
	return n > 0, nil
}

// RuleList 返回可选校验规则。
func (s *ConfigService) RuleList() []ConfigOption { return configRules }

// TypeList 返回 23 种配置类型。
func (s *ConfigService) TypeList() []ConfigOption { return configTypes }

// ConfigTables 返回允许 selectpage 查询的表白名单。
func (s *ConfigService) ConfigTables() []string { return append([]string(nil), configTables...) }

func tableAllowed(table string) bool {
	for _, t := range configTables {
		if t == table {
			return true
		}
	}
	return false
}

// TableList 返回白名单内的业务表清单。
func (s *ConfigService) TableList(ctx context.Context) ([]string, error) {
	rows, err := s.db.Query(ctx, `SELECT table_name FROM information_schema.tables
		WHERE table_schema=current_schema() AND table_name = ANY($1::text[]) ORDER BY table_name`, configTables)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询数据表失败")
	}
	defer rows.Close()
	out := make([]string, 0, len(configTables))
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取数据表失败")
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// FieldsList 返回白名单表的字段清单。
func (s *ConfigService) FieldsList(ctx context.Context, table string) ([]string, error) {
	if !tableAllowed(table) {
		return nil, configInvalid("数据表不在允许范围内")
	}
	rows, err := s.db.Query(ctx, `SELECT column_name FROM information_schema.columns
		WHERE table_schema=current_schema() AND table_name=$1 ORDER BY ordinal_position`, table)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询表字段失败")
	}
	defer rows.Close()
	out := make([]string, 0, 24)
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取表字段失败")
		}
		if sensitiveConfigColumn(c) {
			continue
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ConfigSelectPageResult 配置 selectpage 结果。
type ConfigSelectPageResult struct {
	Total int64            `json:"total"`
	Rows  []map[string]any `json:"rows"`
}

// ConfigSelectPage 按配置项 setting.table/primarykey/field 做白名单远程搜索。
func (s *ConfigService) ConfigSelectPage(ctx context.Context, configID int64, keyValue string, page, limit int) (*ConfigSelectPageResult, error) {
	row, err := s.EditGet(ctx, configID)
	if err != nil {
		return nil, err
	}
	var setting struct {
		Table      string `json:"table"`
		PrimaryKey string `json:"primarykey"`
		Field      string `json:"field"`
	}
	if err := json.Unmarshal([]byte(row.Setting), &setting); err != nil || setting.Table == "" {
		return nil, configInvalid("该配置项未正确设置远程搜索数据源")
	}
	if !tableAllowed(setting.Table) || !identRe.MatchString(setting.PrimaryKey) || !identRe.MatchString(setting.Field) {
		return nil, configInvalid("数据源不合法")
	}
	if sensitiveConfigColumn(setting.PrimaryKey) || sensitiveConfigColumn(setting.Field) {
		return nil, configInvalid("数据源字段不在允许范围内")
	}
	// 校验列真实存在
	for _, col := range []string{setting.PrimaryKey, setting.Field} {
		n, cerr := countOf(ctx, s.db, `SELECT count(*)::bigint FROM information_schema.columns
			WHERE table_schema=current_schema() AND table_name=$1 AND column_name=$2`, setting.Table, col)
		if cerr != nil || n == 0 {
			return nil, configInvalid("数据源字段不存在")
		}
	}
	if page <= 0 {
		page = 1
	}
	if limit <= 0 {
		limit = 10
	}
	if limit > 100 {
		limit = 100
	}
	args := make([]any, 0, 3)
	where := ""
	if kw := strings.TrimSpace(keyValue); kw != "" {
		args = append(args, "%"+likeEscape(kw)+"%")
		where = fmt.Sprintf(` WHERE COALESCE(CAST("%s" AS TEXT),'') ILIKE $1 ESCAPE '\'`, setting.Field)
	}
	total, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "`+setting.Table+`"`+where, args...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "统计远程搜索数据失败")
	}
	qargs := append([]any{}, args...)
	lp := addArg(&qargs, limit)
	op := addArg(&qargs, (page-1)*limit)
	rows, err := s.db.Query(ctx, fmt.Sprintf(`SELECT CAST("%s" AS TEXT) AS id, CAST("%s" AS TEXT) AS name FROM "%s"`,
		setting.PrimaryKey, setting.Field, setting.Table)+where+` ORDER BY "`+setting.Table+`"."`+setting.PrimaryKey+`" ASC LIMIT `+lp+` OFFSET `+op, qargs...)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询远程搜索数据失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, limit)
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取远程搜索数据失败")
		}
		out = append(out, map[string]any{"id": id, "name": name})
	}
	return &ConfigSelectPageResult{Total: total, Rows: out}, rows.Err()
}

var identRe = regexp.MustCompile(`^[a-zA-Z_][a-zA-Z0-9_]*$`)

var _ = time.Now
