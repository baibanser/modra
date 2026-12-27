package cms

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

const configCacheKey = "cms:config"

// ConfigGroupMeta 是配置分组页签元数据。
type ConfigGroupMeta struct {
	Key   string `json:"name"`
	Title string `json:"title"`
}

// ConfigGroups 是保留的配置分组页签（顺序即页面展示顺序）。
var ConfigGroups = []ConfigGroupMeta{
	{Key: "basic", Title: "基础"},
}

// ConfigDef 是配置项元数据定义（单一来源：代码常量）。
// 值存储在 cms_config 表，不污染全局 config 与 /index/init。
type ConfigDef struct {
	Name     string
	GroupKey string
	Title    string
	Tip      string
	Type     string
	Value    string
	Content  string
	Rule     string
	Extend   string
	Setting  string
}

// ConfigDefs 是裁剪后的 CMS 配置项（6 项）。
// 说明：本项目不支持前台会员投稿与文章评论，因此移除了审核/投稿/评论相关配置；
// 伪静态、主题、前台分页/加载模式、支付与会员分成、未实现模块（专题/单页/区块/自动链接/蜘蛛日志等）
// 与蜘蛛/下载字典、缓存策略项也一并裁剪，避免出现“有配置项但代码不生效”的情况。
var ConfigDefs = []ConfigDef{
	{Name: "sitename", GroupKey: "basic", Title: "站点名称", Type: "string", Value: "我的CMS网站", Rule: "required"},
	{Name: "sitelogo", GroupKey: "basic", Title: "站点Logo", Type: "image", Value: ""},
	{Name: "title", GroupKey: "basic", Title: "首页标题", Type: "string", Value: ""},
	{Name: "keywords", GroupKey: "basic", Title: "首页关键字", Type: "string", Value: ""},
	{Name: "description", GroupKey: "basic", Title: "首页描述", Type: "string", Value: ""},
	{Name: "channelallocate", GroupKey: "basic", Title: "栏目授权", Tip: "开启后非超级管理员仅能管理被授权的栏目及内容", Type: "radio", Value: "0", Content: `{"1":"是","0":"否"}`},
}

var configDefMap = func() map[string]ConfigDef {
	m := make(map[string]ConfigDef, len(ConfigDefs))
	for _, d := range ConfigDefs {
		m[d.Name] = d
	}
	return m
}()

// ConfigItem 是前端配置控件使用的条目（与 general/config 的 ConfigItem 字段对齐）。
type ConfigItem struct {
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

// ConfigGroupOut 是配置页分组输出。
type ConfigGroupOut struct {
	Name  string       `json:"name"`
	Title string       `json:"title"`
	List  []ConfigItem `json:"list"`
}

// loadConfigMap 读取完整配置值（含默认值兜底），带请求级 memo 与共享缓存。
func (s *Service) loadConfigMap(ctx context.Context) (map[string]string, error) {
	if memo := publicRequestMemoFrom(ctx); memo != nil {
		memo.mu.Lock()
		if memo.configDone {
			m, err := memo.config, memo.configErr
			memo.mu.Unlock()
			return m, err
		}
		memo.mu.Unlock()
		m, err := s.loadConfigMapUncached(ctx)
		memo.mu.Lock()
		memo.config, memo.configErr, memo.configDone = m, err, true
		memo.mu.Unlock()
		return m, err
	}
	return s.loadConfigMapUncached(ctx)
}

func (s *Service) loadConfigMapUncached(ctx context.Context) (map[string]string, error) {
	loader := func(ctx context.Context) (map[string]string, error) {
		out := make(map[string]string, len(ConfigDefs))
		for _, d := range ConfigDefs {
			out[d.Name] = d.Value
		}
		if s.DB == nil {
			return out, nil
		}
		rows, err := s.DB.Query(ctx, `SELECT "key", "value"::text FROM "cms_config"`)
		if err != nil {
			return nil, dberr.Wrap(err, "读取 CMS 配置失败")
		}
		defer rows.Close()
		for rows.Next() {
			var k, raw string
			if err := rows.Scan(&k, &raw); err != nil {
				return nil, dberr.Wrap(err, "读取 CMS 配置失败")
			}
			if _, ok := configDefMap[k]; !ok {
				continue
			}
			out[k] = jsonbToText(raw)
		}
		if err := rows.Err(); err != nil {
			return nil, dberr.Wrap(err, "读取 CMS 配置失败")
		}
		return out, nil
	}
	if s.Cache == nil {
		return loader(ctx)
	}
	val, err := cache.Remember[map[string]string](ctx, s.Cache, configCacheKey, 5*time.Minute, loader)
	if err != nil {
		return nil, dberr.Wrap(err, "读取 CMS 配置失败")
	}
	return val, nil
}

// InvalidateConfigCache 清除 CMS 配置缓存。
func (s *Service) InvalidateConfigCache(ctx context.Context) {
	if s.Cache == nil {
		return
	}
	_ = s.Cache.Delete(ctx, configCacheKey)
}

// ConfigValue 返回单个配置值（缺失时返回默认值）。
func (s *Service) ConfigValue(ctx context.Context, name string) string {
	m, err := s.loadConfigMap(ctx)
	if err != nil {
		if d, ok := configDefMap[name]; ok {
			return d.Value
		}
		return ""
	}
	if v, ok := m[name]; ok {
		return v
	}
	if d, ok := configDefMap[name]; ok {
		return d.Value
	}
	return ""
}

// ConfigBool 返回布尔配置（"1"/"true" 为真），读取失败时回退默认值。
func (s *Service) ConfigBool(ctx context.Context, name string) bool {
	v := strings.ToLower(strings.TrimSpace(s.ConfigValue(ctx, name)))
	return v == "1" || v == "true" || v == "on" || v == "yes"
}

// ConfigBoolErr 返回布尔配置并透出读取错误，供权限判定做 fail-closed 处理。
func (s *Service) ConfigBoolErr(ctx context.Context, name string) (bool, error) {
	m, err := s.loadConfigMap(ctx)
	if err != nil {
		return false, err
	}
	v, ok := m[name]
	if !ok {
		if d, def := configDefMap[name]; def {
			v = d.Value
		}
	}
	v = strings.ToLower(strings.TrimSpace(v))
	return v == "1" || v == "true" || v == "on" || v == "yes", nil
}

// ConfigGroupsData 返回按分组组装的配置页数据。
func (s *Service) ConfigGroupsData(ctx context.Context) ([]ConfigGroupOut, error) {
	values, err := s.loadConfigMap(ctx)
	if err != nil {
		return nil, err
	}
	byGroup := make(map[string][]ConfigItem, len(ConfigGroups))
	for _, d := range ConfigDefs {
		byGroup[d.GroupKey] = append(byGroup[d.GroupKey], ConfigItem{
			Name: d.Name, GroupKey: d.GroupKey, Title: d.Title, Tip: d.Tip, Type: d.Type,
			Value: values[d.Name], Content: d.Content, Rule: d.Rule, Extend: d.Extend, Setting: d.Setting,
		})
	}
	out := make([]ConfigGroupOut, 0, len(ConfigGroups))
	for _, g := range ConfigGroups {
		out = append(out, ConfigGroupOut{Name: g.Key, Title: g.Title, List: byGroup[g.Key]})
	}
	return out, nil
}

// SaveConfig 保存配置值（只接受已定义的配置项），并清缓存。
func (s *Service) SaveConfig(ctx context.Context, input map[string]string) error {
	if s.DB == nil {
		return errs.NewError("internal_error", "数据库未配置")
	}
	now := nowUTC()
	items := make([][2]string, 0, len(input))
	keys := make([]string, 0, len(input))
	for k := range input {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, name := range keys {
		d, ok := configDefMap[name]
		if !ok {
			continue
		}
		val := input[name]
		jb, err := textToJSONB(d, val)
		if err != nil {
			return err
		}
		items = append(items, [2]string{name, jb})
	}
	if len(items) == 0 {
		return nil
	}
	err := s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for _, it := range items {
			if _, err := tx.Exec(ctx, `INSERT INTO "cms_config" ("key","value","updated_at") VALUES ($1,$2::jsonb,$3)
				ON CONFLICT ("key") DO UPDATE SET "value"=EXCLUDED."value", "updated_at"=EXCLUDED."updated_at"`,
				it[0], it[1], now); err != nil {
				return dberr.Wrap(err, "保存 CMS 配置失败")
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.InvalidateConfigCache(ctx)
	return nil
}

// ConfigDefaultJSONB 返回配置项默认值的 JSONB 文本（供种子写入）。
func ConfigDefaultJSONB(def ConfigDef) (string, error) {
	return textToJSONB(def, def.Value)
}

// textToJSONB 把前端提交的字符串转成 JSONB 文本：array 存原始 JSON 对象/数组，其余存 JSON 字符串。
func textToJSONB(def ConfigDef, val string) (string, error) {
	trimmed := strings.TrimSpace(val)
	if def.Type == "array" {
		if trimmed == "" {
			return "{}", nil
		}
		var tmp any
		if err := json.Unmarshal([]byte(trimmed), &tmp); err != nil {
			return "", errs.NewError("cms.invalid", "配置项 "+def.Name+" 需要合法的 JSON")
		}
		var b []byte
		switch tmp.(type) {
		case map[string]any, []any:
			b, _ = json.Marshal(tmp)
		default:
			return "", errs.NewError("cms.invalid", "配置项 "+def.Name+" 需要 JSON 对象或数组")
		}
		return string(b), nil
	}
	if def.Type == "number" && trimmed != "" {
		var num json.Number
		dec := json.NewDecoder(strings.NewReader(trimmed))
		dec.UseNumber()
		if err := dec.Decode(&num); err == nil {
			return string(num), nil
		}
	}
	b, err := json.Marshal(val)
	if err != nil {
		return "", dberr.Wrap(err, "序列化配置值失败")
	}
	return string(b), nil
}

// jsonbToText 把 JSONB 文本转回前端字符串：JSON 字符串解包，对象/数组保留紧凑 JSON。
func jsonbToText(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if strings.HasPrefix(trimmed, `"`) {
		var s string
		if err := json.Unmarshal([]byte(trimmed), &s); err == nil {
			return s
		}
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err == nil {
		if b, err := json.Marshal(v); err == nil {
			return string(b)
		}
	}
	return trimmed
}

// ErrNotFound 是通用“记录不存在”错误。
var ErrNotFound = errors.New("记录不存在")
