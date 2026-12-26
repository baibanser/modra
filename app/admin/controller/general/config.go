package general

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/baibanser/modra/app/admin/service"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// ConfigController 配置中心接口。
type ConfigController struct {
	config   *service.ConfigService
	appDebug bool
}

// NewConfigController 构造配置中心控制器。
func NewConfigController(cfg *service.ConfigService, appDebug bool) *ConfigController {
	return &ConfigController{config: cfg, appDebug: appDebug}
}

// Index GET 返回分组配置；POST 保存配置值（{row:{name:value}}）。
func (ctl *ConfigController) Index(c *risego.Context) error {
	ctx := c.Request().Context()
	if c.Request().Method == http.MethodGet {
		res, err := ctl.config.Index(ctx)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", res)
	}
	var req struct {
		Row map[string]any `json:"row"`
	}
	if err := c.Bind(&req); err != nil || len(req.Row) == 0 {
		return response.Fail(c, "参数错误")
	}
	row := make(map[string]string, len(req.Row))
	for k, v := range req.Row {
		row[k] = valueString(v)
	}
	service.SetOperationTitle(c, "保存系统配置")
	if err := ctl.config.SaveValues(ctx, row); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

func valueString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case bool:
		if x {
			return "1"
		}
		return "0"
	case []any:
		parts := make([]string, 0, len(x))
		for _, it := range x {
			parts = append(parts, valueString(it))
		}
		return strings.Join(parts, ",")
	default:
		return fmt.Sprint(x)
	}
}

type configRowReq struct {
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

func (r configRowReq) toInput() service.ConfigSaveInput {
	return service.ConfigSaveInput{Name: r.Name, GroupKey: r.GroupKey, Title: r.Title, Tip: r.Tip, Type: r.Type,
		Visible: r.Visible, Value: r.Value, Content: r.Content, Rule: r.Rule, Extend: r.Extend, Setting: r.Setting}
}

// Add POST /general/config/add 新增配置项（仅 app_debug=true 可用）。
func (ctl *ConfigController) Add(c *risego.Context) error {
	if !ctl.appDebug {
		return response.Fail(c, "仅开发环境可使用")
	}
	var req struct {
		Row configRowReq `json:"row"`
	}
	if err := c.Bind(&req); err != nil {
		return response.Fail(c, "参数错误")
	}
	service.SetOperationTitle(c, "添加配置")
	id, err := ctl.config.AddConfig(c.Request().Context(), req.Row.toInput())
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Edit GET 返回配置项；POST 保存配置项。
func (ctl *ConfigController) Edit(c *risego.Context) error {
	ctx := c.Request().Context()
	if c.Request().Method == http.MethodGet {
		id := c.QueryInt64("id", 0)
		if id <= 0 {
			return response.Fail(c, "参数错误")
		}
		row, err := ctl.config.EditGet(ctx, id)
		if err != nil {
			return response.Error(c, err)
		}
		return response.Success(c, "", map[string]any{"row": row})
	}
	var req struct {
		ID  int64        `json:"id"`
		Row configRowReq `json:"row"`
	}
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
	service.SetOperationTitle(c, "编辑配置")
	if err := ctl.config.EditConfig(ctx, id, req.Row.toInput()); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"id": id})
}

// Del POST /general/config/del 删除配置项。
func (ctl *ConfigController) Del(c *risego.Context) error {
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
	service.SetOperationTitle(c, "删除配置")
	if _, err := ctl.config.DelConfig(c.Request().Context(), ids); err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", nil)
}

// Check GET /general/config/check 变量名唯一校验。
func (ctl *ConfigController) Check(c *risego.Context) error {
	name := c.Query("name")
	id := c.QueryInt64("id", 0)
	if strings.TrimSpace(name) == "" {
		return response.Success(c, "", map[string]any{"exists": false})
	}
	exists, err := ctl.config.ExistsName(c.Request().Context(), name, id)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"exists": exists})
}

// RuleList GET /general/config/rulelist。
func (ctl *ConfigController) RuleList(c *risego.Context) error {
	return response.Success(c, "", map[string]any{"rule_list": ctl.config.RuleList()})
}

// SelectPage GET /general/config/selectpage 按配置项 setting 做白名单远程搜索。
func (ctl *ConfigController) SelectPage(c *risego.Context) error {
	id := c.QueryInt64("id", 0)
	if id <= 0 {
		return response.Fail(c, "参数错误")
	}
	res, err := ctl.config.ConfigSelectPage(c.Request().Context(), id, c.Query("keyValue"), c.QueryInt("page", 1), c.QueryInt("limit", 10))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Table(c, res.Total, res.Rows)
}

// GetTableList GET /general/config/get_table_list 仅超管。
func (ctl *ConfigController) GetTableList(c *risego.Context) error {
	id := service.IdentityFrom(c)
	if id == nil || id.Access == nil || !id.Access.Super {
		return response.Fail(c, "你没有权限访问")
	}
	tables, err := ctl.config.TableList(c.Request().Context())
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"tables": tables})
}

// GetFieldsList GET /general/config/get_fields_list 白名单表字段清单。
func (ctl *ConfigController) GetFieldsList(c *risego.Context) error {
	fields, err := ctl.config.FieldsList(c.Request().Context(), c.Query("table"))
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"fields": fields})
}

// EmailTest POST /general/config/emailtest 占位实现（首期未接入邮件服务）。
func (ctl *ConfigController) EmailTest(c *risego.Context) error {
	return response.Fail(c, "邮件服务暂未配置，无法发送测试邮件")
}
