// Package general 提供常规管理控制器（配置中心、附件、个人资料）。
package general

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// AttachmentController 附件管理接口（不含 add/multi）。
type AttachmentController struct {
	attachments *service.AttachmentService
}

// NewAttachmentController 构造附件控制器。
func NewAttachmentController(attachments *service.AttachmentService) *AttachmentController {
	return &AttachmentController{attachments: attachments}
}

func parseIDs(raw json.RawMessage) []int64 {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return nil
	}
	var arr []any
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	if err := dec.Decode(&arr); err == nil {
		out := make([]int64, 0, len(arr))
		for _, it := range arr {
			switch v := it.(type) {
			case json.Number:
				if n, err := v.Int64(); err == nil && n > 0 {
					out = append(out, n)
				}
			case string:
				if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && n > 0 {
					out = append(out, n)
				}
			}
		}
		return out
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		out := make([]int64, 0)
		for _, p := range strings.Split(str, ",") {
			if n, err := strconv.ParseInt(strings.TrimSpace(p), 10, 64); err == nil && n > 0 {
				out = append(out, n)
			}
		}
		return out
	}
	var num json.Number
	decNum := json.NewDecoder(strings.NewReader(s))
	decNum.UseNumber()
	if err := decNum.Decode(&num); err == nil {
		if n, err := num.Int64(); err == nil && n > 0 {
			return []int64{n}
		}
	}
	return nil
}

// Index GET /general/attachment/index 附件列表。
func (ctl *AttachmentController) Index(c *risego.Context) error {
	res, err := ctl.attachments.List(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, res.Total, res.Rows)
}

// Select GET /general/attachment/select 附件选择器数据（分页 + 搜索）。
func (ctl *AttachmentController) Select(c *risego.Context) error {
	res, err := ctl.attachments.List(c.Request().Context(), query.Parse(c.Request()))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, res.Total, res.Rows)
}

type attachmentEditReq struct {
	ID  int64 `json:"id"`
	Row struct {
		Filename string `json:"filename"`
		Category string `json:"category"`
		Extparam string `json:"extparam"`
	} `json:"row"`
}

// Edit POST /general/attachment/edit 编辑附件元数据。
func (ctl *AttachmentController) Edit(c *risego.Context) error {
	var req attachmentEditReq
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	id := req.ID
	if qid := c.QueryInt64("id", 0); qid > 0 {
		id = qid
	}
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "编辑附件")
	if err := ctl.attachments.Edit(c.Request().Context(), id, service.EditInput{
		Filename: req.Row.Filename, Category: req.Row.Category, ExtParam: req.Row.Extparam,
	}); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /general/attachment/del 删除附件。
func (ctl *AttachmentController) Del(c *risego.Context) error {
	var req struct {
		IDs json.RawMessage `json:"ids"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDs(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "删除附件")
	if _, err := ctl.attachments.Del(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Classify POST /general/attachment/classify 批量移动分类（需 general/attachment/edit 权限）。
func (ctl *AttachmentController) Classify(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil || id.Access == nil {
		return response.Fail(c, "请先登录")
	}
	if !id.Access.Super && !id.Access.HasNode("general/attachment/edit") {
		return response.Fail(c, "你没有权限访问")
	}
	var req struct {
		IDs      json.RawMessage `json:"ids"`
		Category string          `json:"category"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	ids := parseIDs(req.IDs)
	if len(ids) == 0 {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "移动附件分类")
	n, err := ctl.attachments.Classify(c.Request().Context(), ids, req.Category)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"updated": n})
}
