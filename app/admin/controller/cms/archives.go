package cms

import (
	"encoding/json"
	"strconv"
	"strings"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// ArchivesController 内容管理接口。
type ArchivesController struct {
	svc *domain.Service
}

// NewArchivesController 构造内容控制器。
func NewArchivesController(svc *domain.Service) *ArchivesController {
	return &ArchivesController{svc: svc}
}

// requireNode 二次校验权限节点（用于复用 cms/archives/edit 的批量动作）。
func requireNode(c *risego.Context, node string) bool {
	id := adminservice.IdentityFrom(c)
	if id == nil || id.Access == nil {
		return false
	}
	return id.Access.Super || id.Access.HasNode(node)
}

// list 公共列表实现（回收站复用）。
func (ctl *ArchivesController) list(c *risego.Context, recycle bool) error {
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	channelIDs := make([]int64, 0)
	for _, raw := range strings.Split(c.Query("channel_id"), ",") {
		if id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64); err == nil && id > 0 {
			channelIDs = append(channelIDs, id)
		}
	}
	lp := domain.ArchiveListParams{
		Query:      query.Parse(c.Request()),
		ModelID:    c.QueryInt64("model_id", 0),
		ChannelID:  c.QueryInt64("channel_id", 0),
		ChannelIDs: channelIDs,
		SpecialID:  c.QueryInt64("special_id", 0),
		Status:     strings.TrimSpace(c.Query("status")),
		Recycle:    recycle,
	}
	total, rows, err := ctl.svc.ArchiveList(c.Request().Context(), sc, lp)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, total, rows)
}

// Index GET /cms/archives/index 内容列表。
func (ctl *ArchivesController) Index(c *risego.Context) error { return ctl.list(c, false) }

// RecycleBin GET /cms/archives/recyclebin 回收站列表。
func (ctl *ArchivesController) RecycleBin(c *risego.Context) error { return ctl.list(c, true) }

// Add POST /cms/archives/add 新增内容。
func (ctl *ArchivesController) Add(c *risego.Context) error {
	actor, ok := actorFrom(c)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	sc, _, err := scopeFrom(c, ctl.svc)
	if err != nil {
		return response.Error(c, err)
	}
	var req struct {
		Row domain.ArchiveSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "添加内容")
	id, err := ctl.svc.SaveArchive(c.Request().Context(), actor, sc, req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/archives/edit 编辑内容（GET 返回 row + fields）。
func (ctl *ArchivesController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	if c.Request().Method == "GET" {
		id := c.QueryInt64("id", 0)
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, fields, err := ctl.svc.ArchiveDetail(ctx, sc, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row, "fields": fields})
	}
	actor, _ := actorFrom(c)
	var req struct {
		ID  int64                   `json:"id"`
		Row domain.ArchiveSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if req.ID <= 0 {
		req.ID = req.Row.ID
	}
	if req.ID <= 0 {
		return response.Fail(c, "参数错误")
	}
	req.Row.ID = req.ID
	adminservice.SetOperationTitle(c, "编辑内容")
	if _, err := ctl.svc.SaveArchive(ctx, actor, sc, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/archives/del 软删除内容（进回收站）。
func (ctl *ArchivesController) Del(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "删除内容")
	if err := ctl.svc.SetArchiveDeleted(c.Request().Context(), sc, ids, false); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Restore POST /cms/archives/restore 还原内容。
func (ctl *ArchivesController) Restore(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "还原内容")
	if err := ctl.svc.SetArchiveDeleted(c.Request().Context(), sc, ids, true); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Destroy POST /cms/archives/destroy 真实删除内容。
func (ctl *ArchivesController) Destroy(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "真实删除内容")
	if err := ctl.svc.DestroyArchives(c.Request().Context(), sc, ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/archives/multi 批量更新（status/weigh/flag）。
func (ctl *ArchivesController) Multi(c *risego.Context) error {
	var req struct {
		IDs    json.RawMessage `json:"ids"`
		Params json.RawMessage `json:"params"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "批量更新内容")
	if err := ctl.svc.MultiUpdateArchives(c.Request().Context(), sc, ids, parseMultiParams(req.Params)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Move POST /cms/archives/move 批量移动（复用 edit 权限）。
func (ctl *ArchivesController) Move(c *risego.Context) error {
	if !requireNode(c, "cms/archives/edit") {
		return response.Fail(c, "你没有权限访问")
	}
	var req struct {
		IDs       json.RawMessage `json:"ids"`
		ChannelID int64           `json:"channel_id"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 || req.ChannelID <= 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "移动内容")
	if err := ctl.svc.MoveArchives(c.Request().Context(), sc, ids, req.ChannelID); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Copy POST /cms/archives/copy 复制内容（复用 edit 权限）。
func (ctl *ArchivesController) Copy(c *risego.Context) error {
	if !requireNode(c, "cms/archives/edit") {
		return response.Fail(c, "你没有权限访问")
	}
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "复制内容")
	newIDs, err := ctl.svc.CopyArchives(c.Request().Context(), sc, ids)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"ids": newIDs})
}

// Special POST /cms/archives/special 批量设置专题（复用 edit 权限）。
func (ctl *ArchivesController) Special(c *risego.Context) error {
	if !requireNode(c, "cms/archives/edit") {
		return response.Fail(c, "你没有权限访问")
	}
	var req struct {
		IDs        json.RawMessage `json:"ids"`
		SpecialIDs string          `json:"special_ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "设置内容专题")
	if err := ctl.svc.SetArchiveSpecial(c.Request().Context(), sc, ids, req.SpecialIDs); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Tags POST /cms/archives/tags 批量设置标签（复用 edit 权限）。
func (ctl *ArchivesController) Tags(c *risego.Context) error {
	if !requireNode(c, "cms/archives/edit") {
		return response.Fail(c, "你没有权限访问")
	}
	var req struct {
		IDs  json.RawMessage `json:"ids"`
		Tags string          `json:"tags"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "设置内容标签")
	if err := ctl.svc.SetArchiveTags(c.Request().Context(), sc, ids, req.Tags); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Flag POST /cms/archives/flag 批量设置标志（复用 edit 权限）。
func (ctl *ArchivesController) Flag(c *risego.Context) error {
	if !requireNode(c, "cms/archives/edit") {
		return response.Fail(c, "你没有权限访问")
	}
	var req struct {
		IDs  json.RawMessage `json:"ids"`
		Flag string          `json:"flag"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDList(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "设置内容标志")
	if err := ctl.svc.SetArchiveFlag(c.Request().Context(), sc, ids, req.Flag); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// GetFieldsHtml GET/POST /cms/archives/get_fields_html 内容表单字段描述。
func (ctl *ArchivesController) GetFieldsHtml(c *risego.Context) error {
	modelID := c.QueryInt64("model_id", 0)
	if modelID <= 0 {
		modelID = c.PostInt64("model_id")
	}
	fields, err := ctl.svc.ArchiveFormFields(c.Request().Context(), modelID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"fields": fields})
}

// GetChannelModelInfo GET/POST /cms/archives/get_channel_model_info 返回栏目与模型信息。
func (ctl *ArchivesController) GetChannelModelInfo(c *risego.Context) error {
	channelID := c.QueryInt64("channel_id", 0)
	if channelID <= 0 {
		channelID = c.PostInt64("channel_id")
	}
	if channelID <= 0 {
		return response.Fail(c, "参数错误")
	}
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	ctx := c.Request().Context()
	ch, err := ctl.svc.GetChannel(ctx, channelID)
	if err != nil {
		return response.Error(c, err)
	}
	if sc != nil && !sc.All && !sc.Can(channelID) {
		return response.Fail(c, "你没有权限访问该栏目")
	}
	var model *domain.Modelx
	if ch.ModelID > 0 {
		model, err = ctl.svc.GetModel(ctx, ch.ModelID)
		if err != nil {
			return response.Error(c, err)
		}
	}
	fields, err := ctl.svc.ArchiveFormFields(ctx, ch.ModelID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"channel": ch, "model": model, "fields": fields})
}

// CheckElementAvailable GET/POST /cms/archives/check_element_available 内容唯一性校验。
func (ctl *ArchivesController) CheckElementAvailable(c *risego.Context) error {
	field := firstNonEmpty(c.Query("field"), c.Post("field"), "diyname")
	value := firstNonEmpty(c.Query("value"), c.Post("value"), c.Query("diyname"), c.Post("diyname"))
	excludeID := c.QueryInt64("id", 0)
	if excludeID <= 0 {
		excludeID = c.PostInt64("id")
	}
	ok, err := ctl.svc.ElementAvailable(c.Request().Context(), "cms_archives", field, value, excludeID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"available": ok})
}

// Suggestion GET /cms/archives/suggestion 标题联想（按授权栏目过滤）。
func (ctl *ArchivesController) Suggestion(c *risego.Context) error {
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	kw := firstNonEmpty(c.Query("q"), c.Query("keyword"), c.Query("term"))
	rows, err := ctl.svc.ArchiveSuggestion(c.Request().Context(), sc, kw, 10)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", rows)
}

// unused guard for strings import.
var _ = strings.TrimSpace
