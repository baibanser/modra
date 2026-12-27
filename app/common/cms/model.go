// Package cms 实现 CMS 领域层：模型/字段/栏目/内容/标签/配置以及动态模型表 DDL。
// 本包不依赖 app/admin、app/index、app/api，供 admin 控制器与后续前台 API 复用。
package cms

import (
	"time"

	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
)

// Service 是 CMS 领域服务入口。
type Service struct {
	DB    *database.DB
	Cache cache.Store
}

// New 构造 CMS 服务。
func New(db *database.DB, store cache.Store) *Service {
	return &Service{DB: db, Cache: store}
}

// Actor 是操作者上下文（由 admin 控制器传入，避免 common 层依赖 admin 包）。
type Actor struct {
	AdminID int64
	Super   bool
}

// 栏目类型。
const (
	ChannelTypeChannel = "channel"
	ChannelTypeList    = "list"
	ChannelTypePage    = "page"
	ChannelTypeLink    = "link"
)

// 内容状态。
const (
	ArchivesStatusNormal   = "normal"
	ArchivesStatusHidden   = "hidden"
	ArchivesStatusDraft    = "draft"
	ArchivesStatusPrepare  = "prepare"
	ArchivesStatusRejected = "rejected"
	ArchivesStatusPulloff  = "pulloff"
)

// 字段来源（一期开放三种）。
const (
	SourceModel    = "model"
	SourceArchives = "archives"
	SourceChannel  = "channel"
	SourcePage     = "page"
	SourceSpecial  = "special"
	SourceBlock    = "block"
	SourceDiyform  = "diyform"
)

// 字段类型。
const (
	FieldTypeString     = "string"
	FieldTypeText       = "text"
	FieldTypeEditor     = "editor"
	FieldTypeNumber     = "number"
	FieldTypeDate       = "date"
	FieldTypeDatetime   = "datetime"
	FieldTypeTime       = "time"
	FieldTypeSelect     = "select"
	FieldTypeSelects    = "selects"
	FieldTypeRadio      = "radio"
	FieldTypeCheckbox   = "checkbox"
	FieldTypeImage      = "image"
	FieldTypeImages     = "images"
	FieldTypeFile       = "file"
	FieldTypeFiles      = "files"
	FieldTypeArray      = "array"
	FieldTypeSelectPage = "selectpage"
)

// FieldTypes 是字段类型清单（按表单控件分组，供前端/配置使用）。
type FieldTypeMeta struct {
	Type  string `json:"type"`
	Title string `json:"title"`
}

// FieldTypeList 返回支持的字段类型清单。
func FieldTypeList() []FieldTypeMeta {
	return []FieldTypeMeta{
		{FieldTypeString, "单行文本"},
		{FieldTypeText, "多行文本"},
		{FieldTypeEditor, "富文本"},
		{FieldTypeNumber, "数字"},
		{FieldTypeDate, "日期"},
		{FieldTypeDatetime, "日期时间"},
		{FieldTypeTime, "时间"},
		{FieldTypeSelect, "下拉单选"},
		{FieldTypeSelects, "下拉多选"},
		{FieldTypeRadio, "单选"},
		{FieldTypeCheckbox, "复选"},
		{FieldTypeImage, "单图"},
		{FieldTypeImages, "多图"},
		{FieldTypeFile, "单文件"},
		{FieldTypeFiles, "多文件"},
		{FieldTypeArray, "数组"},
	}
}

// FieldMeta 是字段元数据模型（cms_fields 行）。
type FieldMeta struct {
	ID           int64  `json:"id" db:"id"`
	Source       string `json:"source" db:"source"`
	SourceID     int64  `json:"source_id" db:"source_id"`
	Name         string `json:"name" db:"name"`
	Type         string `json:"type" db:"type"`
	Title        string `json:"title" db:"title"`
	Content      string `json:"content" db:"content"`
	FilterList   string `json:"filterlist" db:"filterlist"`
	DefaultValue string `json:"defaultvalue" db:"defaultvalue"`
	Rule         string `json:"rule" db:"rule"`
	Msg          string `json:"msg" db:"msg"`
	Ok           string `json:"ok" db:"ok"`
	Tip          string `json:"tip" db:"tip"`
	Decimals     int64  `json:"decimals" db:"decimals"`
	Length       int64  `json:"length" db:"length"`
	Minimum      int64  `json:"minimum" db:"minimum"`
	Maximum      int64  `json:"maximum" db:"maximum"`
	Extend       string `json:"extend" db:"extend"`
	Setting      string `json:"setting" db:"setting"`
	FaVisible    string `json:"favisible" db:"favisible"`
	Weigh        int64  `json:"weigh" db:"weigh"`
	CreateTime   string `json:"createtime" db:"createtime"`
	UpdateTime   string `json:"updatetime" db:"updatetime"`
	IsOrder      int64  `json:"isorder" db:"isorder"`
	IsContribute int64  `json:"iscontribute" db:"iscontribute"`
	IsFilter     int64  `json:"isfilter" db:"isfilter"`
	IsPublic     int64  `json:"ispublic" db:"ispublic"`
	Status       string `json:"status" db:"status"`
	IsSystem     bool   `json:"issystem"`
	Disabled     bool   `json:"disabled"`
}

// Modelx 是内容模型（cms_model 行）。
type Modelx struct {
	ID         int64  `json:"id" db:"id"`
	Name       string `json:"name" db:"name"`
	Table      string `json:"table" db:"table"`
	Fields     string `json:"fields" db:"fields"`
	ChannelTpl string `json:"channeltpl" db:"channeltpl"`
	ListTpl    string `json:"listtpl" db:"listtpl"`
	ShowTpl    string `json:"showtpl" db:"showtpl"`
	CreateTime string `json:"createtime" db:"createtime"`
	UpdateTime string `json:"updatetime" db:"updatetime"`
	Setting    string `json:"setting" db:"setting"`
}

// Channel 是栏目（cms_channel 行）。
type Channel struct {
	ID           int64      `json:"id" db:"id"`
	Type         string     `json:"type" db:"type"`
	ModelID      int64      `json:"model_id" db:"model_id"`
	ParentID     int64      `json:"parent_id" db:"parent_id"`
	Name         string     `json:"name" db:"name"`
	Image        string     `json:"image" db:"image"`
	Flag         string     `json:"flag" db:"flag"`
	SeoTitle     string     `json:"seotitle" db:"seotitle"`
	Keywords     string     `json:"keywords" db:"keywords"`
	Description  string     `json:"description" db:"description"`
	Diyname      string     `json:"diyname" db:"diyname"`
	Outlink      string     `json:"outlink" db:"outlink"`
	LinkType     string     `json:"linktype" db:"linktype"`
	LinkID       int64      `json:"linkid" db:"linkid"`
	Items        int64      `json:"items" db:"items"`
	Weigh        int64      `json:"weigh" db:"weigh"`
	ChannelTpl   string     `json:"channeltpl" db:"channeltpl"`
	ListTpl      string     `json:"listtpl" db:"listtpl"`
	ShowTpl      string     `json:"showtpl" db:"showtpl"`
	Pagesize     int64      `json:"pagesize" db:"pagesize"`
	Vip          int64      `json:"vip" db:"vip"`
	ListType     int64      `json:"listtype" db:"listtype"`
	IsContribute int64      `json:"iscontribute" db:"iscontribute"`
	IsNav        int64      `json:"isnav" db:"isnav"`
	IsNewTab     int64      `json:"isnewtab" db:"isnewtab"`
	CreateTime   string     `json:"createtime" db:"createtime"`
	UpdateTime   string     `json:"updatetime" db:"updatetime"`
	Status       string     `json:"status" db:"status"`
	ModelName    string     `json:"model_name" db:"model_name"`
	Children     []*Channel `json:"children,omitempty"`
}

// ChannelSaveInput 是栏目新增/编辑入参。
type ChannelSaveInput struct {
	ID           int64  `json:"id"`
	Type         string `json:"type"`
	ModelID      int64  `json:"model_id"`
	ParentID     int64  `json:"parent_id"`
	Name         string `json:"name"`
	Image        string `json:"image"`
	Flag         string `json:"flag"`
	SeoTitle     string `json:"seotitle"`
	Keywords     string `json:"keywords"`
	Description  string `json:"description"`
	Diyname      string `json:"diyname"`
	Outlink      string `json:"outlink"`
	LinkType     string `json:"linktype"`
	LinkID       int64  `json:"linkid"`
	Weigh        int64  `json:"weigh"`
	ChannelTpl   string `json:"channeltpl"`
	ListTpl      string `json:"listtpl"`
	ShowTpl      string `json:"showtpl"`
	Pagesize     int64  `json:"pagesize"`
	IsContribute int64  `json:"iscontribute"`
	IsNav        int64  `json:"isnav"`
	IsNewTab     int64  `json:"isnewtab"`
	Status       string `json:"status"`
}

// ModelSaveInput 是模型新增/编辑入参。
type ModelSaveInput struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Table      string `json:"table"`
	ChannelTpl string `json:"channeltpl"`
	ListTpl    string `json:"listtpl"`
	ShowTpl    string `json:"showtpl"`
}

// FieldSaveInput 是字段新增/编辑入参。
type FieldSaveInput struct {
	ID           int64  `json:"id"`
	Source       string `json:"source"`
	SourceID     int64  `json:"source_id"`
	Name         string `json:"name"`
	OldName      string `json:"oldname"`
	Type         string `json:"type"`
	Title        string `json:"title"`
	Content      string `json:"content"`
	FilterList   string `json:"filterlist"`
	DefaultValue string `json:"defaultvalue"`
	Rule         string `json:"rule"`
	Msg          string `json:"msg"`
	Ok           string `json:"ok"`
	Tip          string `json:"tip"`
	Decimals     int64  `json:"decimals"`
	Length       int64  `json:"length"`
	Minimum      int64  `json:"minimum"`
	Maximum      int64  `json:"maximum"`
	Extend       string `json:"extend"`
	Setting      string `json:"setting"`
	FaVisible    string `json:"favisible"`
	Weigh        int64  `json:"weigh"`
	IsOrder      int64  `json:"isorder"`
	IsContribute int64  `json:"iscontribute"`
	IsFilter     int64  `json:"isfilter"`
	IsPublic     int64  `json:"ispublic"`
	Status       string `json:"status"`
	ConfirmDrop  bool   `json:"confirm_drop"`
}

// Tag 是标签（cms_tag 行）。
type Tag struct {
	ID          int64  `json:"id" db:"id"`
	Name        string `json:"name" db:"name"`
	Nums        int64  `json:"nums" db:"nums"`
	SeoTitle    string `json:"seotitle" db:"seotitle"`
	Keywords    string `json:"keywords" db:"keywords"`
	Description string `json:"description" db:"description"`
	Views       int64  `json:"views" db:"views"`
	AutoLink    int64  `json:"autolink" db:"autolink"`
	CreateTime  string `json:"createtime" db:"createtime"`
	UpdateTime  string `json:"updatetime" db:"updatetime"`
	Status      string `json:"status" db:"status"`
}

// TagSaveInput 是标签新增/编辑入参。
type TagSaveInput struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	SeoTitle    string `json:"seotitle"`
	Keywords    string `json:"keywords"`
	Description string `json:"description"`
	AutoLink    int64  `json:"autolink"`
	Status      string `json:"status"`
}

// ArchiveSaveInput 是内容新增/编辑入参。
type ArchiveSaveInput struct {
	ID          int64          `json:"id"`
	ChannelID   int64          `json:"channel_id"`
	ChannelIDs  string         `json:"channel_ids"`
	SpecialIDs  string         `json:"special_ids"`
	Title       string         `json:"title"`
	Flag        string         `json:"flag"`
	Style       string         `json:"style"`
	Image       string         `json:"image"`
	Images      string         `json:"images"`
	SeoTitle    string         `json:"seotitle"`
	Keywords    string         `json:"keywords"`
	Description string         `json:"description"`
	Tags        string         `json:"tags"`
	Weigh       int64          `json:"weigh"`
	Diyname     string         `json:"diyname"`
	Outlink     string         `json:"outlink"`
	Memo        string         `json:"memo"`
	Status      string         `json:"status"`
	PublishTime string         `json:"publishtime"`
	IsComment   *int64         `json:"iscomment"`
	IsGuest     *int64         `json:"isguest"`
	Content     string         `json:"content"`
	Fields      map[string]any `json:"fields"`
}

// Scope 是栏目授权范围。
type Scope struct {
	All     bool
	Allowed map[int64]bool // 可操作的授权栏目（不含祖先）
	ViewIDs map[int64]bool // 可展示的栏目（授权栏目 + 祖先）
	Ordered []int64        // 授权栏目 ID 列表（稳定顺序）
	AdminID int64
	Super   bool
}

// Can 判断栏目是否在可操作范围内。
func (sc *Scope) Can(channelID int64) bool {
	if sc == nil {
		return false
	}
	if sc.All {
		return true
	}
	return sc.Allowed[channelID]
}

// IDList 返回可操作栏目 ID 列表（用于 SQL = ANY($n::bigint[])）。
func (sc *Scope) IDList() []int64 {
	if sc == nil || sc.All {
		return nil
	}
	return sc.Ordered
}

// nowUTC 返回当前 UTC 时间。
func nowUTC() time.Time { return time.Now().UTC() }
