package service

import (
	"context"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// CategoryService 分类树管理（category）。
type CategoryService struct {
	db     *database.DB
	cfgSvc *ConfigService
}

// NewCategoryService 构造分类服务。
func NewCategoryService(db *database.DB, cfgSvc *ConfigService) *CategoryService {
	return &CategoryService{db: db, cfgSvc: cfgSvc}
}

// CategoryNode 分类树节点。
type CategoryNode struct {
	ID          int64          `json:"id"`
	PID         int64          `json:"pid"`
	Type        string         `json:"type"`
	Name        string         `json:"name"`
	Nickname    string         `json:"nickname"`
	Flag        string         `json:"flag"`
	Image       string         `json:"image"`
	Keywords    string         `json:"keywords"`
	Description string         `json:"description"`
	Diyname     string         `json:"diyname"`
	Weigh       int            `json:"weigh"`
	Status      string         `json:"status"`
	Children    []CategoryNode `json:"children"`
}

// CategorySaveInput 分类新增/编辑入参。
type CategorySaveInput struct {
	PID         int64  `json:"pid"`
	Type        string `json:"type"`
	Name        string `json:"name"`
	Nickname    string `json:"nickname"`
	Flag        string `json:"flag"`
	Image       string `json:"image"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	Diyname     string `json:"diyname"`
	Weigh       int    `json:"weigh"`
	Status      string `json:"status"`
}

func categoryInvalid(msg string) error { return errs.NewError("category.invalid", msg) }

var categoryFlags = []string{"hot", "index", "recommend"}

func (s *CategoryService) allFlat(ctx context.Context) ([]CategoryNode, error) {
	rows, err := s.db.Query(ctx, `SELECT "id","pid",COALESCE("type",''),COALESCE("name",''),COALESCE("nickname",''),COALESCE("flag",''),
		COALESCE("image",''),COALESCE("keywords",''),COALESCE("description",''),COALESCE("diyname",''),"weigh",COALESCE("status",'normal')
		FROM "category" ORDER BY "weigh" DESC, "id" ASC`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询分类失败")
	}
	defer rows.Close()
	out := make([]CategoryNode, 0, 32)
	for rows.Next() {
		var n CategoryNode
		if err := rows.Scan(&n.ID, &n.PID, &n.Type, &n.Name, &n.Nickname, &n.Flag, &n.Image, &n.Keywords,
			&n.Description, &n.Diyname, &n.Weigh, &n.Status); err != nil {
			return nil, dberr.Wrap(err, "读取分类失败")
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

func buildCategoryTree(nodes []CategoryNode, pid int64) []CategoryNode {
	children := map[int64][]CategoryNode{}
	for _, n := range nodes {
		children[n.PID] = append(children[n.PID], n)
	}
	visited := make(map[int64]bool, len(nodes))
	var build func(pid int64) []CategoryNode
	build = func(pid int64) []CategoryNode {
		out := make([]CategoryNode, 0)
		for _, n := range children[pid] {
			if visited[n.ID] {
				continue
			}
			visited[n.ID] = true
			n.Children = build(n.ID)
			if n.Children == nil {
				n.Children = []CategoryNode{}
			}
			out = append(out, n)
		}
		return out
	}
	return build(pid)
}

// Tree 返回分类树（可选 type 过滤与名称模糊搜索）。
func (s *CategoryService) Tree(ctx context.Context, typeFilter, search string) (int64, []CategoryNode, error) {
	all, err := s.allFlat(ctx)
	if err != nil {
		return 0, nil, err
	}
	q := strings.ToLower(strings.TrimSpace(search))
	selected, total := ancestorClosure(all,
		func(n CategoryNode) int64 { return n.ID },
		func(n CategoryNode) int64 { return n.PID },
		func(n CategoryNode) bool {
			if typeFilter != "" && n.Type != typeFilter {
				return false
			}
			if q != "" && !strings.Contains(strings.ToLower(n.Name), q) && !strings.Contains(strings.ToLower(n.Nickname), q) {
				return false
			}
			return true
		})
	visible := make([]CategoryNode, 0, len(selected))
	for _, n := range all {
		if selected[n.ID] {
			visible = append(visible, n)
		}
	}
	return int64(total), buildCategoryTree(visible, 0), nil
}

func (s *CategoryService) findRow(ctx context.Context, id int64) (*CategoryNode, error) {
	all, err := s.allFlat(ctx)
	if err != nil {
		return nil, err
	}
	for i := range all {
		if all[i].ID == id {
			n := all[i]
			return &n, nil
		}
	}
	return nil, nil
}

// categoryDescendants 返回 id 的全部后代 ID。
func categoryDescendants(all []CategoryNode, id int64) []int64 {
	children := map[int64][]int64{}
	for _, n := range all {
		children[n.PID] = append(children[n.PID], n.ID)
	}
	visited := map[int64]bool{id: true}
	out := make([]int64, 0)
	queue := append([]int64(nil), children[id]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if visited[cur] {
			continue
		}
		visited[cur] = true
		out = append(out, cur)
		queue = append(queue, children[cur]...)
	}
	return out
}

func (s *CategoryService) allowedType(ctx context.Context, typ string) bool {
	if s.cfgSvc == nil {
		return typ != ""
	}
	site, err := s.cfgSvc.All(ctx)
	if err != nil {
		return typ != ""
	}
	var keys []string
	raw := strings.TrimSpace(site["categorytype"])
	if raw != "" {
		keys, _ = orderedJSONKeys(raw)
	}
	if len(keys) == 0 {
		return typ != ""
	}
	for _, k := range keys {
		if k == typ {
			return true
		}
	}
	return false
}

func (s *CategoryService) normalizeInput(ctx context.Context, in *CategorySaveInput, selfID int64) error {
	in.Type = strings.TrimSpace(in.Type)
	in.Name = strings.TrimSpace(in.Name)
	in.Nickname = strings.TrimSpace(in.Nickname)
	in.Flag = strings.TrimSpace(in.Flag)
	in.Image = strings.TrimSpace(in.Image)
	in.Keywords = strings.TrimSpace(in.Keywords)
	in.Description = strings.TrimSpace(in.Description)
	in.Diyname = strings.TrimSpace(in.Diyname)
	in.Status = strings.TrimSpace(in.Status)
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return categoryInvalid("状态非法")
	}
	if in.Type == "" {
		return categoryInvalid("请选择分类类型")
	}
	if !s.allowedType(ctx, in.Type) {
		return categoryInvalid("分类类型不在可选范围内")
	}
	if in.Name == "" || len([]rune(in.Name)) > 30 {
		return categoryInvalid("分类名称不能为空且不超过30个字符")
	}
	if len([]rune(in.Nickname)) > 50 || len([]rune(in.Diyname)) > 30 || len(in.Image) > 100 ||
		len([]rune(in.Keywords)) > 255 || len([]rune(in.Description)) > 255 {
		return categoryInvalid("字段长度超出限制")
	}
	// flag 仅允许 hot/index/recommend 的逗号组合
	seen := map[string]bool{}
	cleanFlags := make([]string, 0, 3)
	for _, f := range strings.Split(in.Flag, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		valid := false
		for _, allowed := range categoryFlags {
			if f == allowed {
				valid = true
			}
		}
		if !valid {
			return categoryInvalid("flag 取值仅支持 hot/index/recommend")
		}
		if !seen[f] {
			seen[f] = true
			cleanFlags = append(cleanFlags, f)
		}
	}
	in.Flag = strings.Join(cleanFlags, ",")
	if in.PID < 0 {
		return categoryInvalid("父级分类非法")
	}
	all, err := s.allFlat(ctx)
	if err != nil {
		return err
	}
	if in.PID > 0 {
		found := false
		for _, n := range all {
			if n.ID == in.PID {
				found = true
				break
			}
		}
		if !found {
			return categoryInvalid("父级分类不存在")
		}
		if selfID > 0 {
			if in.PID == selfID {
				return categoryInvalid("不能选择自身作为父级")
			}
			for _, did := range categoryDescendants(all, selfID) {
				if did == in.PID {
					return categoryInvalid("不能选择子分类作为父级")
				}
			}
		}
	}
	return nil
}

// Add 新增分类。
func (s *CategoryService) Add(ctx context.Context, in CategorySaveInput) (int64, error) {
	if err := s.normalizeInput(ctx, &in, 0); err != nil {
		return 0, err
	}
	now := time.Now().UTC()
	rows, err := s.db.Query(ctx, `INSERT INTO "category"
		("pid","type","name","nickname","flag","image","keywords","description","diyname","createtime","updatetime","weigh","status")
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10,$11,$12) RETURNING "id"`,
		in.PID, in.Type, in.Name, in.Nickname, in.Flag, in.Image, in.Keywords, in.Description, in.Diyname, now, in.Weigh, in.Status)
	if err != nil {
		return 0, dberr.Wrap(err, "新增分类失败")
	}
	defer rows.Close()
	if !rows.Next() {
		iterErr := rows.Err()
		if iterErr != nil {
			return 0, dberr.Wrap(iterErr, "新增分类失败")
		}
		return 0, errs.NewError("internal_error", "新增分类失败")
	}
	var id int64
	if err := rows.Scan(&id); err != nil {
		return 0, dberr.Wrap(err, "读取分类 ID 失败")
	}
	if err := rows.Err(); err != nil {
		return 0, dberr.Wrap(err, "新增分类失败")
	}
	return id, nil
}

// EditGet 返回分类编辑数据。
func (s *CategoryService) EditGet(ctx context.Context, id int64) (map[string]any, error) {
	n, err := s.findRow(ctx, id)
	if err != nil {
		return nil, err
	}
	if n == nil {
		return nil, errs.NewError("not_found", "未找到记录")
	}
	return map[string]any{"id": n.ID, "pid": n.PID, "type": n.Type, "name": n.Name, "nickname": n.Nickname, "flag": n.Flag,
		"image": n.Image, "keywords": n.Keywords, "description": n.Description, "diyname": n.Diyname, "weigh": n.Weigh, "status": n.Status}, nil
}

// EditSave 保存分类编辑。
func (s *CategoryService) EditSave(ctx context.Context, id int64, in CategorySaveInput) error {
	existing, err := s.findRow(ctx, id)
	if err != nil {
		return err
	}
	if existing == nil {
		return errs.NewError("not_found", "未找到记录")
	}
	if err := s.normalizeInput(ctx, &in, id); err != nil {
		return err
	}
	if _, err := s.db.Exec(ctx, `UPDATE "category" SET "pid"=$1,"type"=$2,"name"=$3,"nickname"=$4,"flag"=$5,"image"=$6,
		"keywords"=$7,"description"=$8,"diyname"=$9,"weigh"=$10,"status"=$11,"updatetime"=$12 WHERE "id"=$13`,
		in.PID, in.Type, in.Name, in.Nickname, in.Flag, in.Image, in.Keywords, in.Description, in.Diyname, in.Weigh, in.Status, time.Now().UTC(), id); err != nil {
		return dberr.Wrap(err, "保存分类失败")
	}
	return nil
}

// Del 删除分类（存在子分类时拒绝）。
func (s *CategoryService) Del(ctx context.Context, ids []int64) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	for _, id := range ids {
		children, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "category" WHERE "pid"=$1`, id)
		if err != nil {
			return 0, dberr.Wrap(err, "检查子分类失败")
		}
		if children > 0 {
			return 0, categoryInvalid("存在子分类，无法删除")
		}
	}
	r, err := s.db.Exec(ctx, `DELETE FROM "category" WHERE "id" = ANY($1::bigint[])`, ids)
	if err != nil {
		return 0, dberr.Wrap(err, "删除分类失败")
	}
	return r.RowsAffected(), nil
}

// Multi 批量更新分类状态（仅 status=normal|hidden）。
func (s *CategoryService) Multi(ctx context.Context, ids []int64, status string) (int64, error) {
	if len(ids) == 0 {
		return 0, errs.NewError("invalid_argument", "参数错误")
	}
	status = strings.TrimSpace(status)
	if status != "normal" && status != "hidden" {
		return 0, categoryInvalid("状态非法")
	}
	r, err := s.db.Exec(ctx, `UPDATE "category" SET "status"=$1,"updatetime"=$2 WHERE "id" = ANY($3::bigint[])`,
		status, time.Now().UTC(), ids)
	if err != nil {
		return 0, dberr.Wrap(err, "批量更新分类失败")
	}
	return r.RowsAffected(), nil
}

// CategorySelectResult 分类选择器结果。
type CategorySelectResult struct {
	Total int64            `json:"total"`
	Rows  []map[string]any `json:"rows"`
}

// SelectPage 分类选择器（登录即可）。
func (s *CategoryService) SelectPage(ctx context.Context, typeFilter string, pid *int64, keyValue string, page, limit int) (*CategorySelectResult, error) {
	if page <= 0 {
		page = 1
	}
	if limit <= 0 || limit > 1000 {
		limit = 1000
	}
	where := make([]string, 0, 3)
	args := make([]any, 0, 3)
	if typeFilter != "" {
		where = append(where, `"type" = `+addArg(&args, typeFilter))
	}
	if pid != nil {
		where = append(where, `"pid" = `+addArg(&args, *pid))
	}
	if kw := strings.TrimSpace(keyValue); kw != "" {
		ph := addArg(&args, "%"+likeEscape(kw)+"%")
		where = append(where, `(COALESCE("name",'') ILIKE `+ph+` ESCAPE '\' OR COALESCE("nickname",'') ILIKE `+ph+` ESCAPE '\')`)
	}
	w := ""
	if len(where) > 0 {
		w = " WHERE " + strings.Join(where, " AND ")
	}
	total, err := countOf(ctx, s.db, `SELECT count(*)::bigint FROM "category"`+w, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "统计分类失败")
	}
	qargs := append([]any{}, args...)
	lp := addArg(&qargs, limit)
	op := addArg(&qargs, (page-1)*limit)
	rows, err := s.db.Query(ctx, `SELECT "id",COALESCE("name",''),COALESCE("nickname",''),"pid",COALESCE("type",'')
		FROM "category"`+w+` ORDER BY "weigh" DESC, "id" ASC LIMIT `+lp+` OFFSET `+op, qargs...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询分类失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, limit)
	for rows.Next() {
		var id, pidVal int64
		var name, nickname, typ string
		if err := rows.Scan(&id, &name, &nickname, &pidVal, &typ); err != nil {
			return nil, dberr.Wrap(err, "读取分类失败")
		}
		out = append(out, map[string]any{"id": id, "name": name, "nickname": nickname, "pid": pidVal, "type": typ})
	}
	return &CategorySelectResult{Total: total, Rows: out}, rows.Err()
}

var _ = json.Marshal
var _ = sort.Ints
var _ = strconv.Itoa
