package service

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/baibanser/modra/app/admin/model"
	"github.com/baibanser/modra/app/common/i18n"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

const (
	cacheKeyRules         = "admin:menu:rules"
	cacheKeyAccessVersion = "admin:menu:access_version"
	cacheKeyAccessPrefix  = "admin:menu:access"
	accessCacheTTL        = 30 * time.Second
)

// MenuItem 是菜单/权限树节点（嵌套 children，与 FastAdmin 扁平行有意不同）。
type MenuItem struct {
	ID       int64      `json:"id"`
	PID      int64      `json:"pid"`
	Name     string     `json:"name"`
	Title    string     `json:"title"`
	Icon     string     `json:"icon"`
	URL      string     `json:"url"`
	MenuType *string    `json:"menutype"`
	Extend   string     `json:"extend"`
	Py       string     `json:"py"`
	Pinyin   string     `json:"pinyin"`
	Children []MenuItem `json:"children"`
}

// Access 是某管理员的权限集合。
type Access struct {
	Super   bool
	RuleIDs map[int64]struct{}
	Nodes   map[string]struct{}
	Rules   []model.AuthRule // 全部 status='normal' 的规则，已按 weigh DESC, id ASC 排序
}

// MenuService 负责规则缓存、权限集合、菜单树与路径鉴权判定。
type MenuService struct {
	db     *database.DB
	cache  cache.Store
	logger *slog.Logger
	warned sync.Map
}

// NewMenuService 构造菜单/权限服务；cache 可为 nil（测试时直接查库）。
func NewMenuService(db *database.DB, store cache.Store, logger *slog.Logger) *MenuService {
	if logger == nil {
		logger = slog.Default()
	}
	return &MenuService{db: db, cache: store, logger: logger}
}

// Invalidate 清除规则/菜单缓存并递增权限缓存版本（规则/角色组/管理员变更时调用）。
func (s *MenuService) Invalidate(ctx context.Context) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Delete(ctx, cacheKeyRules); err != nil {
		s.logger.Warn("清除菜单缓存失败", "err", err)
	}
	if err := cache.Set[int64](ctx, s.cache, cacheKeyAccessVersion, time.Now().UnixNano(), cache.Forever); err != nil {
		s.logger.Warn("更新权限缓存版本失败", "err", err)
	}
}

func (s *MenuService) accessVersion(ctx context.Context) (int64, error) {
	v, err := cache.Get[int64](ctx, s.cache, cacheKeyAccessVersion)
	if err == nil {
		return v, nil
	}
	if !errors.Is(err, errs.ErrMiss) {
		return 0, err
	}
	v = time.Now().UnixNano()
	if err := cache.Set[int64](ctx, s.cache, cacheKeyAccessVersion, v, cache.Forever); err != nil {
		return 0, err
	}
	return v, nil
}

// NormalRules 返回全部 status='normal' 的规则（带缓存）。
func (s *MenuService) NormalRules(ctx context.Context) ([]model.AuthRule, error) {
	loader := func(ctx context.Context) ([]model.AuthRule, error) {
		rows, err := s.db.Query(ctx, `SELECT "id","type","pid","name",COALESCE("title",''),COALESCE("icon",''),
			COALESCE("url",''),COALESCE("condition",''),COALESCE("remark",''),"ismenu","menutype",
			COALESCE("extend",''),COALESCE("py",''),COALESCE("pinyin",''),"weigh","status"
			FROM "auth_rule" WHERE "status"='normal' ORDER BY "weigh" DESC, "id" ASC`)
		if err != nil {
			return nil, errs.Wrap(err, "internal_error", "查询权限规则失败")
		}
		defer rows.Close()
		out := make([]model.AuthRule, 0, 96)
		for rows.Next() {
			var r model.AuthRule
			if err := rows.Scan(&r.ID, &r.Type, &r.PID, &r.Name, &r.Title, &r.Icon, &r.URL, &r.Condition,
				&r.Remark, &r.IsMenu, &r.MenuType, &r.Extend, &r.Py, &r.Pinyin, &r.Weigh, &r.Status); err != nil {
				return nil, errs.Wrap(err, "internal_error", "读取权限规则失败")
			}
			out = append(out, r)
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
		// 带 condition 的规则只在规则加载（或缓存未命中）时告警一次，避免每请求刷屏。
		for _, r := range out {
			if strings.TrimSpace(r.Condition) == "" {
				continue
			}
			key := strconv.FormatInt(r.ID, 10) + ":" + r.Name
			if _, loaded := s.warned.LoadOrStore(key, struct{}{}); !loaded {
				s.logger.Warn("忽略带 condition 的权限节点（首期不求值条件表达式）", "rule", r.Name)
			}
		}
		return out, nil
	}
	if s.cache == nil {
		return loader(ctx)
	}
	return cache.Remember[[]model.AuthRule](ctx, s.cache, cacheKeyRules, 5*time.Minute, loader)
}

// Access 计算管理员权限集合：所属组 rules 并集 ∩ status='normal' 节点；含 * 即超管。
// 启用 cache 时按权限版本号短时缓存，变更时通过 Invalidate 立即失效；缓存异常回退实时计算。
func (s *MenuService) Access(ctx context.Context, adminID int64) (*Access, error) {
	if s.cache == nil {
		return s.loadAccess(ctx, adminID)
	}
	version, verr := s.accessVersion(ctx)
	if verr != nil {
		s.logger.Warn("读取权限缓存版本失败，回退实时计算", "admin_id", adminID, "err", verr)
		return s.loadAccess(ctx, adminID)
	}
	key := fmt.Sprintf("%s:%d:%d", cacheKeyAccessPrefix, version, adminID)
	if a, err := cache.Get[*Access](ctx, s.cache, key); err == nil {
		return a, nil
	} else if !errors.Is(err, errs.ErrMiss) {
		s.logger.Warn("读取权限缓存失败，回退实时计算", "admin_id", adminID, "err", err)
		return s.loadAccess(ctx, adminID)
	}
	a, err := s.loadAccess(ctx, adminID)
	if err != nil {
		return nil, err
	}
	if serr := cache.Set[*Access](ctx, s.cache, key, a, accessCacheTTL); serr != nil {
		s.logger.Warn("写入权限缓存失败", "admin_id", adminID, "err", serr)
	}
	return a, nil
}

func (s *MenuService) loadAccess(ctx context.Context, adminID int64) (*Access, error) {
	rules, err := s.NormalRules(ctx)
	if err != nil {
		return nil, err
	}
	rows, err := s.db.Query(ctx, `SELECT g."rules" FROM "auth_group" g
		INNER JOIN "auth_group_access" a ON a."group_id"=g."id" WHERE a."admin_id"=$1 AND g."status"='normal'`, adminID)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询管理员角色组失败")
	}
	defer rows.Close()
	a := &Access{RuleIDs: map[int64]struct{}{}, Nodes: map[string]struct{}{}, Rules: rules}
	for rows.Next() {
		var rs string
		if err := rows.Scan(&rs); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取角色组规则失败")
		}
		for _, tok := range strings.Split(rs, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "*" {
				a.Super = true
				continue
			}
			if id, err := strconv.ParseInt(tok, 10, 64); err == nil && id > 0 {
				a.RuleIDs[id] = struct{}{}
			}
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// 节点集合 = 组规则并集 ∩ normal 规则；condition 非空的节点按不满足处理（规划 §5.3.1）。
	for _, r := range rules {
		if strings.TrimSpace(r.Condition) != "" {
			continue
		}
		if a.Super {
			a.Nodes[strings.ToLower(r.Name)] = struct{}{}
			continue
		}
		if _, ok := a.RuleIDs[r.ID]; ok {
			a.Nodes[strings.ToLower(r.Name)] = struct{}{}
		}
	}
	return a, nil
}

// HasNode 判断权限节点是否拥有（超管恒真，但需节点存在且无 condition）。
func (a *Access) HasNode(name string) bool {
	if a == nil {
		return false
	}
	_, ok := a.Nodes[strings.ToLower(strings.TrimSpace(name))]
	return ok
}

// RuleNames 返回前端 v-auth 使用的权限节点列表：超管返回 ["*"]。
func (a *Access) RuleNames() []string {
	if a == nil {
		return []string{}
	}
	if a.Super {
		return []string{"*"}
	}
	out := make([]string, 0, len(a.Nodes))
	for name := range a.Nodes {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// Menus 构建 getSidebar 等价菜单树：ismenu=1 且有权限；父不可见则子不展示；
// 若存在同名 <name>/index 规则，管理员还必须拥有该 index 节点。
func (a *Access) Menus() []MenuItem {
	if a == nil || len(a.Rules) == 0 {
		return []MenuItem{}
	}
	// 节点名 -> 规则（用于 <name>/index 校验）。
	byName := make(map[string]model.AuthRule, len(a.Rules))
	for _, r := range a.Rules {
		byName[strings.ToLower(r.Name)] = r
	}
	middlewareAllowed := func(r model.AuthRule) bool {
		lower := strings.ToLower(r.Name)
		if idx, ok := byName[lower+"/index"]; ok {
			_ = idx
			if _, permitted := a.Nodes[lower+"/index"]; !permitted {
				return false
			}
		}
		return true
	}
	allowed := func(r model.AuthRule) bool {
		if r.IsMenu != 1 {
			return false
		}
		if _, ok := a.Nodes[strings.ToLower(r.Name)]; !ok {
			return false
		}
		return middlewareAllowed(r)
	}

	children := make(map[int64][]model.AuthRule)
	for _, r := range a.Rules {
		children[r.PID] = append(children[r.PID], r)
	}
	visited := make(map[int64]bool, len(a.Rules))
	var build func(pid int64) []MenuItem
	build = func(pid int64) []MenuItem {
		out := make([]MenuItem, 0)
		for _, r := range children[pid] {
			if visited[r.ID] {
				continue
			}
			if !allowed(r) {
				continue
			}
			visited[r.ID] = true
			item := MenuItem{
				ID: r.ID, PID: r.PID, Name: r.Name, Title: i18n.T(r.Title), Icon: r.Icon, URL: r.URL,
				MenuType: r.MenuType, Extend: r.Extend, Py: r.Py, Pinyin: r.Pinyin,
				Children: build(r.ID),
			}
			if item.Children == nil {
				item.Children = []MenuItem{}
			}
			if strings.TrimSpace(item.Icon) != "" {
				item.Icon = strings.TrimSpace(item.Icon) + " fa-fw"
			}
			out = append(out, item)
		}
		return out
	}
	return build(0)
}

// 免登录节点（path 为去掉 /admin/api/ 前缀的小写 controller/action）。
var noNeedLogin = map[string]bool{
	"index/login":   true,
	"index/captcha": true,
	"index/init":    true,
	"index/lang":    true,
}

// 登录即可、无需权限节点的动作（严格对齐规划 §5.3.2）。
var noNeedRight = map[string]bool{
	"index/index":                         true,
	"index/logout":                        true,
	"index/refreshmenu":                   true,
	"auth/group/roletree":                 true,
	"general/attachment/classify":         true,
	"general/config/check":                true,
	"general/config/rulelist":             true,
	"category/selectpage":                 true,
	"cms/archives/suggestion":             true,
	"cms/archives/get_channel_model_info": true,
	"cms/channel/selectpage":              true,
	"cms/tag/selectpage":                  true,
	"cms/tag/autocomplete":                true,
	"cms/fields/rulelist":                 true,
	"cms/ajax/get_title_pinyin":           true,
	"cms/ajax/get_template_list":          true,
	"cms/ajax/get_link_list":              true,
}

// cmsNodeAliases 将无独立权限节点的 CMS 动作映射到已有查看/编辑节点，
// 避免任意已登录管理员越权读取单页正文或探测模型/栏目元数据。
var cmsNodeAliases = map[string]string{
	"cms/archives/move":                    "cms/archives/edit",
	"cms/archives/copy":                    "cms/archives/edit",
	"cms/archives/special":                 "cms/archives/edit",
	"cms/archives/tags":                    "cms/archives/edit",
	"cms/archives/flag":                    "cms/archives/edit",
	"cms/config/clear":                     "cms/config/index",
	"cms/archives/get_fields_html":         "cms/archives/index",
	"cms/archives/check_element_available": "cms/archives/index",
	"cms/channel/get_page_content":         "cms/channel/index",
	"cms/channel/check_element_available":  "cms/channel/index",
	"cms/page/check_element_available":     "cms/page/index",
	"cms/special/check_element_available":  "cms/special/index",
	"cms/block/check_element_available":    "cms/block/index",
	"cms/block/selectpage_type":            "cms/block/index",
	"cms/ajax/get_fields_list":             "cms/config/index",
	"cms/ajax/get_fields_html":             "cms/config/index",
	"cms/ajax/check_element_available":     "cms/config/index",
}

// PathFromURL 把请求路径规范化为 controller/action（小写，去掉 /admin/api/ 前缀）。
func PathFromURL(urlPath string) string {
	p := strings.TrimSpace(urlPath)
	if i := strings.Index(strings.ToLower(p), "/admin/api/"); i >= 0 {
		p = p[i+len("/admin/api/"):]
	}
	p = strings.Trim(p, "/")
	return strings.ToLower(p)
}

// IsNoNeedLogin 判断节点是否免除登录校验。
func IsNoNeedLogin(path string) bool {
	return noNeedLogin[strings.ToLower(strings.Trim(path, "/"))]
}

func isNoNeedRight(path string) bool {
	path = strings.ToLower(strings.Trim(path, "/"))
	if noNeedRight[path] {
		return true
	}
	// ajax/* 通配
	if strings.HasPrefix(path, "ajax/") {
		return true
	}
	return false
}

// Authorize 按 FastAdmin Auth::check 语义判定路径访问权限。
// 顺序：auth/rule/* 仅超管 → multi 恒拒绝 → noNeedRight 放行 → 超管 → 权限节点。
func (s *MenuService) Authorize(a *Access, path string) (bool, string) {
	path = strings.ToLower(strings.Trim(path, "/"))
	if strings.HasPrefix(path, "auth/rule/") {
		if a == nil || !a.Super {
			return false, "仅超级管理员可访问"
		}
		return true, ""
	}
	if path == "auth/admin/multi" {
		return false, "管理员禁止批量操作"
	}
	if path == "auth/group/multi" {
		return false, "组别禁止批量操作"
	}
	// 清除缓存属于全局写操作，仅超管或拥有配置查看权限的管理员可用（ajax/* 不再无差别放行）。
	if path == "ajax/wipecache" {
		if a != nil && (a.Super || a.HasNode("general/config/index")) {
			return true, ""
		}
		return false, "你没有权限访问"
	}
	if isNoNeedRight(path) {
		return true, ""
	}
	// CMS 辅助动作与内容批量动作复用已有查看/编辑权限节点。
	if node, ok := cmsNodeAliases[path]; ok {
		if a != nil && (a.Super || a.HasNode(node)) {
			return true, ""
		}
		return false, "你没有权限访问"
	}
	// 会员余额/积分调整接口按规划复用 user/user/edit 权限节点（无独立种子节点）。
	if path == "user/user/adjust" {
		if a != nil && (a.Super || a.HasNode("user/user/edit")) {
			return true, ""
		}
		return false, "你没有权限访问"
	}
	// 配置远程搜索/字段清单复用配置查看权限节点，避免仅登录即可查询白名单表字段。
	if path == "general/config/selectpage" || path == "general/config/get_fields_list" {
		if a != nil && (a.Super || a.HasNode("general/config/index")) {
			return true, ""
		}
		return false, "你没有权限访问"
	}
	if a == nil {
		return false, "你没有权限访问"
	}
	if a.Super {
		return true, ""
	}
	if a.HasNode(path) {
		return true, ""
	}
	return false, "你没有权限访问"
}

// RoleTreeResult 是角色组授权树数据。
type RoleTreeResult struct {
	Tree    []MenuItem `json:"tree"`
	Checked []int64    `json:"checked"`
}

// RoleTree 计算角色组编辑时的可选权限树与已选集合：
// 可选范围 = 父组规则集合（父组为 * 或 pid=0 时为全部规则）；已选 = 当前组规则 ∩ 可选范围。
func (s *MenuService) RoleTree(ctx context.Context, groupID, pid int64) (*RoleTreeResult, error) {
	rules, err := s.NormalRules(ctx)
	if err != nil {
		return nil, err
	}
	normalIDs := make(map[int64]struct{}, len(rules))
	for _, r := range rules {
		normalIDs[r.ID] = struct{}{}
	}
	scope := make(map[int64]struct{}, len(rules))
	if pid == 0 {
		for id := range normalIDs {
			scope[id] = struct{}{}
		}
	} else {
		rulesStr, err := s.groupRules(ctx, pid)
		if err != nil {
			return nil, err
		}
		if rulesStr == "" && pid != 0 {
			// 父组不存在
			return nil, errs.NewError("not_found", "父级角色组不存在")
		}
		if strings.TrimSpace(rulesStr) == "*" {
			for id := range normalIDs {
				scope[id] = struct{}{}
			}
		} else {
			for _, id := range parseRuleIDs(rulesStr) {
				if _, ok := normalIDs[id]; ok {
					scope[id] = struct{}{}
				}
			}
		}
	}

	checked := make([]int64, 0)
	if groupID > 0 {
		rulesStr, err := s.groupRules(ctx, groupID)
		if err != nil {
			return nil, err
		}
		if strings.TrimSpace(rulesStr) == "*" {
			for id := range scope {
				checked = append(checked, id)
			}
		} else {
			for _, id := range parseRuleIDs(rulesStr) {
				if _, ok := scope[id]; ok {
					checked = append(checked, id)
				}
			}
		}
		sort.Slice(checked, func(i, j int) bool { return checked[i] < checked[j] })
	}

	// 只保留 scope 内规则并构树。
	children := make(map[int64][]model.AuthRule)
	for _, r := range rules {
		if _, ok := scope[r.ID]; !ok {
			continue
		}
		children[r.PID] = append(children[r.PID], r)
	}
	var build func(pid int64) []MenuItem
	build = func(pid int64) []MenuItem {
		out := make([]MenuItem, 0)
		for _, r := range children[pid] {
			item := MenuItem{ID: r.ID, PID: r.PID, Name: r.Name, Title: i18n.T(r.Title), Icon: r.Icon, URL: r.URL,
				MenuType: r.MenuType, Extend: r.Extend, Py: r.Py, Pinyin: r.Pinyin, Children: build(r.ID)}
			if item.Children == nil {
				item.Children = []MenuItem{}
			}
			out = append(out, item)
		}
		return out
	}
	return &RoleTreeResult{Tree: build(0), Checked: checked}, nil
}

func (s *MenuService) groupRules(ctx context.Context, groupID int64) (string, error) {
	rows, err := s.db.Query(ctx, `SELECT COALESCE("rules",'') FROM "auth_group" WHERE "id"=$1 LIMIT 1`, groupID)
	if err != nil {
		return "", errs.Wrap(err, "internal_error", "查询角色组规则失败")
	}
	defer rows.Close()
	if !rows.Next() {
		return "", rows.Err()
	}
	var rules string
	if err := rows.Scan(&rules); err != nil {
		return "", errs.Wrap(err, "internal_error", "读取角色组规则失败")
	}
	return rules, rows.Err()
}

func parseRuleIDs(s string) []int64 {
	out := make([]int64, 0)
	for _, tok := range strings.Split(s, ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(tok), 10, 64); err == nil && id > 0 {
			out = append(out, id)
		}
	}
	return out
}
