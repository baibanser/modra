package cms

import (
	"encoding/json"
	"strings"

	adminservice "github.com/baibanser/modra/app/admin/service"
	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// ChannelController 栏目管理接口（含栏目授权与单页联动）。
type ChannelController struct {
	svc *domain.Service
}

// NewChannelController 构造栏目控制器。
func NewChannelController(svc *domain.Service) *ChannelController {
	return &ChannelController{svc: svc}
}

// Index GET /cms/channel/index 树形栏目列表。
func (ctl *ChannelController) Index(c *risego.Context) error {
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	modelID := c.QueryInt64("model_id", 0)
	search := c.Query("search")
	roots, err := ctl.svc.ChannelTree(c.Request().Context(), sc, modelID, search)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Tree(c, int64(countChannelNodes(roots)), roots)
}

func countChannelNodes(nodes []*domain.Channel) int {
	n := 0
	for _, node := range nodes {
		n++
		n += countChannelNodes(node.Children)
	}
	return n
}

// Add POST /cms/channel/add 新增栏目。
func (ctl *ChannelController) Add(c *risego.Context) error {
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	var req struct {
		Row domain.ChannelSaveInput `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "添加栏目")
	id, err := ctl.svc.SaveChannel(c.Request().Context(), sc, req.Row)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET/POST /cms/channel/edit 编辑栏目。
func (ctl *ChannelController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	id := c.QueryInt64("id", 0)
	if id > 0 && c.Request().Method == "GET" {
		sc, ok, err := scopeFrom(c, ctl.svc)
		if !ok {
			return response.Fail(c, "请先登录")
		}
		if err != nil {
			return response.Error(c, err)
		}
		row, err := ctl.svc.GetChannel(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		if err := ctl.svc.RequireChannel(sc, id); err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64                   `json:"id"`
		Row domain.ChannelSaveInput `json:"row"`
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
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	adminservice.SetOperationTitle(c, "编辑栏目")
	if _, err := ctl.svc.SaveChannel(ctx, sc, req.Row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Del POST /cms/channel/del 删除栏目。
func (ctl *ChannelController) Del(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "删除栏目")
	if err := ctl.svc.DeleteChannels(c.Request().Context(), sc, ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Multi POST /cms/channel/multi 批量更新栏目（weigh/status/iscontribute/isnav/isnewtab）。
func (ctl *ChannelController) Multi(c *risego.Context) error {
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
	adminservice.SetOperationTitle(c, "批量更新栏目")
	if err := ctl.svc.MultiUpdateChannel(c.Request().Context(), sc, ids, parseMultiParams(req.Params)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Admin GET/POST /cms/channel/admin 栏目授权列表/保存/移除。
func (ctl *ChannelController) Admin(c *risego.Context) error {
	ctx := c.Request().Context()
	if c.Request().Method == "GET" {
		sc, ok, err := scopeFrom(c, ctl.svc)
		if !ok {
			return response.Fail(c, "请先登录")
		}
		if err != nil {
			return response.Error(c, err)
		}
		admins, err := ctl.svc.ChannelAdminList(ctx)
		if err != nil {
			return response.Error(c, err)
		}
		tree, err := ctl.svc.ChannelTree(ctx, sc, 0, "")
		if err != nil {
			return response.Error(c, err)
		}
		out := map[string]any{"admins": admins, "channels": tree, "selected": []int64{}}
		if adminID := c.QueryInt64("admin_id", 0); adminID > 0 {
			selected, err := ctl.svc.ChannelAdminSelected(ctx, adminID)
			if err != nil {
				return response.Error(c, err)
			}
			out["selected"] = selected
		}
		return response.Success(c, "", out)
	}
	var req struct {
		Act        string          `json:"act"`
		AdminID    int64           `json:"admin_id"`
		AdminIDs   json.RawMessage `json:"admin_ids"`
		ChannelIDs json.RawMessage `json:"channel_ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	if req.Act == "remove" {
		ids := parseIDList(req.AdminIDs)
		if len(ids) == 0 {
			return response.Fail(c, "参数错误")
		}
		adminservice.SetOperationTitle(c, "移除栏目授权")
		if err := ctl.svc.RemoveChannelAdmin(ctx, ids); err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", nil)
	}
	if req.AdminID <= 0 {
		return response.Fail(c, "参数错误")
	}
	adminservice.SetOperationTitle(c, "保存栏目授权")
	if err := ctl.svc.SaveChannelAdmin(ctx, req.AdminID, parseIDList(req.ChannelIDs)); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// SelectPage GET /cms/channel/selectpage 栏目选择器。
func (ctl *ChannelController) SelectPage(c *risego.Context) error {
	sc, ok, err := scopeFrom(c, ctl.svc)
	if !ok {
		return response.Fail(c, "请先登录")
	}
	if err != nil {
		return response.Error(c, err)
	}
	modelID := c.QueryInt64("model_id", 0)
	options, err := ctl.svc.ChannelSelectOptions(c.Request().Context(), sc, modelID)
	if err != nil {
		return response.Error(c, err)
	}
	kw := strings.ToLower(strings.TrimSpace(c.Query("keyValue")))
	rows := make([]map[string]any, 0, len(options))
	for _, o := range options {
		if kw != "" && !strings.Contains(strings.ToLower(o.Name), kw) {
			continue
		}
		rows = append(rows, map[string]any{"id": o.ID, "name": o.Name, "parent_id": o.ParentID, "type": o.Type, "model_id": o.ModelID, "disabled": o.Disabled})
	}
	return response.Table(c, int64(len(rows)), rows)
}

// CheckElementAvailable GET/POST /cms/channel/check_element_available 唯一性校验。
func (ctl *ChannelController) CheckElementAvailable(c *risego.Context) error {
	table := strings.TrimSpace(c.Query("table"))
	if table == "" {
		table = strings.TrimSpace(c.Post("table"))
	}
	if table == "" {
		table = "cms_channel"
	}
	field := strings.TrimSpace(c.Query("field"))
	if field == "" {
		field = strings.TrimSpace(c.Post("field"))
	}
	if field == "" {
		field = "diyname"
	}
	value := c.Query("value")
	if value == "" {
		value = c.Post("value")
	}
	if value == "" && field == "diyname" {
		value = c.Query("diyname")
		if value == "" {
			value = c.Post("diyname")
		}
	}
	excludeID := c.QueryInt64("id", 0)
	if excludeID <= 0 {
		excludeID = c.PostInt64("id")
	}
	available, err := ctl.svc.ElementAvailable(c.Request().Context(), table, field, value, excludeID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"available": available})
}

// GetPageContent GET/POST /cms/channel/get_page_content 获取单页内容（栏目 page 类型联动）。
func (ctl *ChannelController) GetPageContent(c *risego.Context) error {
	typeStr := strings.TrimSpace(c.Query("type"))
	if typeStr == "" {
		typeStr = strings.TrimSpace(c.Post("type"))
	}
	sourceID := c.QueryInt64("source_id", 0)
	if sourceID <= 0 {
		sourceID = c.PostInt64("source_id")
	}
	html := ""
	if typeStr == "page" && sourceID > 0 {
		sc, ok, err := scopeFrom(c, ctl.svc)
		if !ok {
			return response.Fail(c, "请先登录")
		}
		if err != nil {
			return response.Error(c, err)
		}
		content, err := ctl.svc.GetPageContent(c.Request().Context(), sc, sourceID)
		if err != nil {
			return response.Error(c, err)
		}
		html = content
	}
	return response.Success(c, "", map[string]any{"html": html})
}
