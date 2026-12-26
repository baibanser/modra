package cms

import (
	"strings"

	domain "github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/modra/app/common/pinyin"
	"github.com/baibanser/modra/app/common/response"
	"github.com/baibanser/risego/v2"
)

// AjaxController CMS 辅助接口（只读，登录即可）。
type AjaxController struct {
	svc *domain.Service
}

// NewAjaxController 构造辅助控制器。
func NewAjaxController(svc *domain.Service) *AjaxController {
	return &AjaxController{svc: svc}
}

// GetFieldsList GET/POST /cms/ajax/get_fields_list 字段元数据清单。
func (ctl *AjaxController) GetFieldsList(c *risego.Context) error {
	source := strings.TrimSpace(c.Query("source"))
	if source == "" {
		source = strings.TrimSpace(c.Post("source"))
	}
	if source == "" {
		source = domain.SourceModel
	}
	sourceID := c.QueryInt64("source_id", 0)
	if sourceID <= 0 {
		sourceID = c.PostInt64("source_id")
	}
	fields, err := ctl.svc.FormFields(c.Request().Context(), source, sourceID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"fields": fields})
}

// GetFieldsHtml GET/POST /cms/ajax/get_fields_html 内容表单字段描述。
func (ctl *AjaxController) GetFieldsHtml(c *risego.Context) error {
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

// GetTitlePinyin GET/POST /cms/ajax/get_title_pinyin 标题转拼音（py 首字母与 pinyin 全拼）。
func (ctl *AjaxController) GetTitlePinyin(c *risego.Context) error {
	title := c.Query("title")
	if title == "" {
		title = c.Post("title")
	}
	py, full := pinyin.Convert(title)
	return response.Success(c, "", map[string]any{"py": py, "pinyin": full})
}

// GetTemplateList GET /cms/ajax/get_template_list 内置模板名清单（占位）。
func (ctl *AjaxController) GetTemplateList(c *risego.Context) error {
	return response.Success(c, "", map[string]any{
		"channel": []string{"channel_news", "channel_product", "channel_default"},
		"list":    []string{"list_news", "list_product", "list_default"},
		"show":    []string{"show_news", "show_product", "show_default"},
		"page":    []string{"page_about", "page_default"},
		"special": []string{"special_default"},
		"block":   []string{"block_default"},
	})
}

// CheckElementAvailable GET/POST /cms/ajax/check_element_available 通用唯一性校验。
func (ctl *AjaxController) CheckElementAvailable(c *risego.Context) error {
	table := firstNonEmpty(c.Query("table"), c.Post("table"), "cms_archives")
	field := firstNonEmpty(c.Query("field"), c.Post("field"), "diyname")
	value := firstNonEmpty(c.Query("value"), c.Post("value"), c.Query("diyname"), c.Post("diyname"))
	excludeID := c.QueryInt64("id", 0)
	if excludeID <= 0 {
		excludeID = c.PostInt64("id")
	}
	ok, err := ctl.svc.ElementAvailable(c.Request().Context(), table, field, value, excludeID)
	if err != nil {
		return response.Error(c, err)
	}
	return response.Success(c, "", map[string]any{"available": ok})
}

// GetLinkList GET /cms/ajax/get_link_list 外链选择占位数据。
func (ctl *AjaxController) GetLinkList(c *risego.Context) error {
	return response.Success(c, "", map[string]any{"list": []map[string]any{}})
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
