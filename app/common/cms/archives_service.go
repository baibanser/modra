package cms

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/modra/app/common/query"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/shopspring/decimal"
)

// isUniqueViolation 判断底层 PostgreSQL 错误是否为唯一约束冲突（23505）。
func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

// validateChannelIDs 校验副栏目 CSV 中每个栏目均在授权范围内且存在。
func (s *Service) validateChannelIDs(ctx context.Context, sc *Scope, csv string) error {
	for _, raw := range splitCSV(csv) {
		id, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || id <= 0 {
			return errs.NewError("cms.invalid", "副栏目参数非法")
		}
		if err := s.RequireChannel(sc, id); err != nil {
			return err
		}
		ok, err := s.channelExists(ctx, id)
		if err != nil {
			return err
		}
		if !ok {
			return errs.NewError("cms.invalid", "副栏目不存在")
		}
	}
	return nil
}

// archivesQueryFields 是 cms_archives 主表可筛选/排序字段白名单。
var archivesQueryFields = map[string]query.Field{
	"id":          {Kind: query.KindInt, Column: `a."id"`},
	"title":       {Kind: query.KindText, Column: `a."title"`},
	"channel_id":  {Kind: query.KindInt, Column: `a."channel_id"`},
	"model_id":    {Kind: query.KindInt, Column: `a."model_id"`},
	"status":      {Kind: query.KindText, Column: `a."status"`},
	"weigh":       {Kind: query.KindInt, Column: `a."weigh"`},
	"views":       {Kind: query.KindInt, Column: `a."views"`},
	"comments":    {Kind: query.KindInt, Column: `a."comments"`},
	"likes":       {Kind: query.KindInt, Column: `a."likes"`},
	"dislikes":    {Kind: query.KindInt, Column: `a."dislikes"`},
	"user_id":     {Kind: query.KindInt, Column: `a."user_id"`},
	"admin_id":    {Kind: query.KindInt, Column: `a."admin_id"`},
	"createtime":  {Kind: query.KindTime, Column: `a."createtime"`},
	"updatetime":  {Kind: query.KindTime, Column: `a."updatetime"`},
	"publishtime": {Kind: query.KindTime, Column: `a."publishtime"`},
	"deletetime":  {Kind: query.KindTime, Column: `a."deletetime"`},
	"tags":        {Kind: query.KindText, Column: `a."tags"`},
	"seotitle":    {Kind: query.KindText, Column: `a."seotitle"`},
	"keywords":    {Kind: query.KindText, Column: `a."keywords"`},
	"description": {Kind: query.KindText, Column: `a."description"`},
	"diyname":     {Kind: query.KindText, Column: `a."diyname"`},
	"createby":    {Kind: query.KindText, Column: `a."createby"`},
	"memo":        {Kind: query.KindText, Column: `a."memo"`},
	"flag":        {Kind: query.KindText, Column: `a."flag"`},
	"channel_ids": {Kind: query.KindText, Column: `a."channel_ids"`},
	"special_ids": {Kind: query.KindText, Column: `a."special_ids"`},
	"outlink":     {Kind: query.KindText, Column: `a."outlink"`},
	"style":       {Kind: query.KindText, Column: `a."style"`},
}

const archivesBaseColsSQL = `a."id",COALESCE(a."title",'') AS title,a."channel_id",a."model_id",
	COALESCE(a."channel_ids",'') AS channel_ids,COALESCE(a."special_ids",'') AS special_ids,
	COALESCE(a."flag",'') AS flag,COALESCE(a."style",'') AS style,COALESCE(a."image",'') AS image,
	COALESCE(a."images",'') AS images,COALESCE(a."seotitle",'') AS seotitle,COALESCE(a."keywords",'') AS keywords,
	COALESCE(a."description",'') AS description,COALESCE(a."tags",'') AS tags,
	COALESCE(a."price",0) AS price,COALESCE(a."outlink",'') AS outlink,a."weigh",a."views",a."comments",a."likes",a."dislikes",
	COALESCE(a."diyname",'') AS diyname,COALESCE(a."isguest",1) AS isguest,COALESCE(a."iscomment",1) AS iscomment,
	COALESCE(a."memo",'') AS memo,COALESCE(a."status",'normal') AS status,COALESCE(a."createby",'') AS createby,
	a."user_id",COALESCE(a."admin_id",0) AS admin_id,
	COALESCE(to_char(a."createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
	COALESCE(to_char(a."updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
	COALESCE(to_char(a."publishtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS publishtime,
	COALESCE(to_char(a."deletetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS deletetime`

// ArchiveStatusText 返回状态中文名。
func ArchiveStatusText(status string) string {
	switch status {
	case ArchivesStatusNormal:
		return "正常"
	case ArchivesStatusHidden:
		return "隐藏"
	case ArchivesStatusDraft:
		return "草稿"
	case ArchivesStatusPrepare:
		return "待审"
	case ArchivesStatusRejected:
		return "驳回"
	case ArchivesStatusPulloff:
		return "下架"
	}
	return status
}

func fieldKindForQuery(f FieldMeta) (query.Kind, bool) {
	switch f.Type {
	case FieldTypeNumber:
		if f.Decimals == 0 {
			return query.KindInt, true
		}
		return query.KindDecimal, true
	case FieldTypeDate, FieldTypeDatetime:
		return query.KindTime, true
	case FieldTypeTime:
		return query.KindText, true
	default:
		return query.KindText, true
	}
}

func isTextSearchField(f FieldMeta) bool {
	switch f.Type {
	case FieldTypeString, FieldTypeText, FieldTypeSelect, FieldTypeSelects, FieldTypeRadio, FieldTypeCheckbox:
		return true
	}
	return false
}

// ArchiveListParams 是内容列表查询参数。
type ArchiveListParams struct {
	Query      query.Params
	ModelID    int64
	ChannelID  int64
	ChannelIDs []int64
	SpecialID  int64
	Status     string
	Recycle    bool
}

// ArchiveList 查询内容列表（支持动态字段筛选/排序、栏目授权、回收站）。
func (s *Service) ArchiveList(ctx context.Context, sc *Scope, lp ArchiveListParams) (int64, []map[string]any, error) {
	fixed := make([]query.FixedCond, 0, 4)
	scopeEmpty := false
	if sc != nil && !sc.All {
		ids := sc.IDList()
		if len(ids) == 0 {
			scopeEmpty = true
		} else {
			fixed = append(fixed, query.FixedCond{SQL: `a."channel_id" = ANY(?::bigint[])`, Args: []any{ids}})
		}
	}
	if scopeEmpty {
		return 0, []map[string]any{}, nil
	}
	if lp.Recycle {
		fixed = append(fixed, query.FixedCond{SQL: `a."deletetime" IS NOT NULL`})
	} else {
		fixed = append(fixed, query.FixedCond{SQL: `a."deletetime" IS NULL`})
	}
	if lp.ModelID > 0 {
		fixed = append(fixed, query.FixedCond{SQL: `a."model_id" = ?`, Args: []any{lp.ModelID}})
	}
	if len(lp.ChannelIDs) > 0 {
		fixed = append(fixed, query.FixedCond{SQL: `a."channel_id" = ANY(?::bigint[])`, Args: []any{lp.ChannelIDs}})
	} else if lp.ChannelID > 0 {
		fixed = append(fixed, query.FixedCond{SQL: `a."channel_id" = ?`, Args: []any{lp.ChannelID}})
	}
	if lp.Status != "" && validArchivesStatus(lp.Status) {
		fixed = append(fixed, query.FixedCond{SQL: `a."status" = ?`, Args: []any{lp.Status}})
	}
	if lp.SpecialID > 0 {
		fixed = append(fixed, query.FixedCond{SQL: `? = ANY(string_to_array(COALESCE(a."special_ids",''), ','))`, Args: []any{strconv.FormatInt(lp.SpecialID, 10)}})
	}

	allowed := make(map[string]query.Field, len(archivesQueryFields))
	for k, v := range archivesQueryFields {
		allowed[k] = v
	}
	searchFields := []string{"title", "keywords", "description", "tags", "seotitle"}

	// 主表自定义字段（source=archives）。
	archiveFields, err := s.ListFields(ctx, SourceArchives, 0)
	if err != nil {
		return 0, nil, err
	}
	for _, f := range archiveFields {
		if f.Status != "normal" {
			continue
		}
		kind, ok := fieldKindForQuery(f)
		if !ok {
			continue
		}
		allowed[f.Name] = query.Field{Kind: kind, Column: `a.` + QuoteIdent(f.Name)}
		if isTextSearchField(f) {
			searchFields = append(searchFields, f.Name)
		}
	}

	from := `"cms_archives" a`
	selectDyn := make([]string, 0, 8)
	modelFields := make([]FieldMeta, 0)
	if lp.ModelID > 0 {
		model, err := s.GetModel(ctx, lp.ModelID)
		if err != nil {
			return 0, nil, err
		}
		phys := ModelTableName(model.Table)
		from += ` LEFT JOIN ` + QuoteIdent(phys) + ` m ON m."id"=a."id"`
		modelFields, err = s.ListFields(ctx, SourceModel, lp.ModelID)
		if err != nil {
			return 0, nil, err
		}
		for _, f := range modelFields {
			if f.Status != "normal" {
				continue
			}
			kind, ok := fieldKindForQuery(f)
			if !ok {
				continue
			}
			allowed[f.Name] = query.Field{Kind: kind, Column: `m.` + QuoteIdent(f.Name)}
			if isTextSearchField(f) {
				searchFields = append(searchFields, f.Name)
			}
		}
	}
	for _, f := range archiveFields {
		if f.Status == "normal" {
			selectDyn = append(selectDyn, `a.`+QuoteIdent(f.Name)+` AS `+QuoteIdent("dyn_"+f.Name))
		}
	}
	for _, f := range modelFields {
		if f.Status == "normal" {
			selectDyn = append(selectDyn, `m.`+QuoteIdent(f.Name)+` AS `+QuoteIdent("dyn_"+f.Name))
		}
	}

	sql, err := query.BuildWithFixed(lp.Query, allowed, searchFields, "weigh", "desc", fixed)
	if err != nil {
		return 0, nil, errs.NewError("cms.invalid", err.Error())
	}
	where := ""
	if sql.Where != "" {
		where = " WHERE " + sql.Where
	}
	countSQL := `SELECT count(*)::bigint FROM ` + from + where
	crows, err := s.DB.Query(ctx, countSQL, sql.Args...)
	if err != nil {
		return 0, nil, dberr.Wrap(err, "查询内容总数失败")
	}
	var total int64
	if crows.Next() {
		_ = crows.Scan(&total)
	}
	crows.Close()
	if err := crows.Err(); err != nil {
		return 0, nil, dberr.Wrap(err, "查询内容总数失败")
	}

	order := sql.OrderBy
	if order == "" {
		order = `a."weigh" DESC, a."id" DESC`
	} else if !strings.Contains(order, `a."id"`) {
		order += `, a."id" DESC`
	}
	selectParts := []string{archivesBaseColsSQL}
	selectParts = append(selectParts, selectDyn...)
	args := append(append([]any{}, sql.Args...), sql.Limit, sql.Offset)
	listSQL := fmt.Sprintf(`SELECT %s FROM %s%s ORDER BY %s LIMIT $%d OFFSET $%d`,
		strings.Join(selectParts, ","), from, where, order, len(sql.Args)+1, len(sql.Args)+2)
	rows, err := s.DB.Query(ctx, listSQL, args...)
	if err != nil {
		return 0, nil, dberr.Wrap(err, "查询内容失败")
	}
	cols := rows.Columns()
	out := make([]map[string]any, 0, sql.Limit)
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			rows.Close()
			return 0, nil, dberr.Wrap(err, "读取内容失败")
		}
		m := make(map[string]any, len(cols)+4)
		for i, c := range cols {
			name := c
			if strings.HasPrefix(c, "dyn_") {
				name = strings.TrimPrefix(c, "dyn_")
			}
			m[name] = normalizeDBValue(vals[i])
		}
		if st, ok := m["status"].(string); ok {
			m["status_text"] = ArchiveStatusText(st)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return 0, nil, dberr.Wrap(err, "读取内容失败")
	}
	rows.Close()
	// 主结果集关闭后再查名称映射，避免嵌套占用连接池（对齐审查报告 H1）。
	channelNames, err := s.channelNameMap(ctx)
	if err != nil {
		return 0, nil, err
	}
	modelNames, err := s.modelNameMap(ctx)
	if err != nil {
		return 0, nil, err
	}
	for _, m := range out {
		if cid, ok := asInt64(m["channel_id"]); ok {
			m["channel_name"] = channelNames[cid]
		}
		if mid, ok := asInt64(m["model_id"]); ok {
			m["model_name"] = modelNames[mid]
		}
	}
	return total, out, nil
}

func asInt64(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int32:
		return int64(x), true
	case int:
		return int64(x), true
	case float64:
		return int64(x), true
	}
	return 0, false
}

func (s *Service) channelNameMap(ctx context.Context) (map[int64]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("name",'') FROM "cms_channel"`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询栏目名称失败")
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			out[id] = name
		}
	}
	return out, rows.Err()
}

func (s *Service) modelNameMap(ctx context.Context) (map[int64]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("name",'') FROM "cms_model"`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询模型名称失败")
	}
	defer rows.Close()
	out := map[int64]string{}
	for rows.Next() {
		var id int64
		var name string
		if err := rows.Scan(&id, &name); err == nil {
			out[id] = name
		}
	}
	return out, rows.Err()
}

// ArchiveFormFields 返回内容表单的动态字段描述（模型字段 + 主表自定义字段）。
func (s *Service) ArchiveFormFields(ctx context.Context, modelID int64) ([]FieldFormDescriptor, error) {
	out := make([]FieldFormDescriptor, 0, 8)
	afields, err := s.FormFields(ctx, SourceArchives, 0)
	if err != nil {
		return nil, err
	}
	out = append(out, afields...)
	if modelID > 0 {
		mfields, err := s.FormFields(ctx, SourceModel, modelID)
		if err != nil {
			return nil, err
		}
		out = append(out, mfields...)
	}
	return out, nil
}

// ArchiveDetail 返回内容详情（含动态字段值、正文与字段描述，用于编辑回填）。
func (s *Service) ArchiveDetail(ctx context.Context, sc *Scope, id int64) (map[string]any, []FieldFormDescriptor, error) {
	// 先取主表关键字段用于范围判定。
	rows, err := s.DB.Query(ctx, `SELECT "channel_id","model_id" FROM "cms_archives" WHERE "id"=$1`, id)
	if err != nil {
		return nil, nil, dberr.Wrap(err, "查询内容失败")
	}
	var channelID, modelID int64
	if !rows.Next() {
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return nil, nil, dberr.Wrap(iterErr, "查询内容失败")
		}
		return nil, nil, errs.NewError("cms.not_found", "内容不存在")
	}
	if err := rows.Scan(&channelID, &modelID); err != nil {
		rows.Close()
		return nil, nil, dberr.Wrap(err, "读取内容失败")
	}
	iterErr := rows.Err()
	rows.Close()
	if iterErr != nil {
		return nil, nil, dberr.Wrap(iterErr, "读取内容失败")
	}
	if sc != nil && !sc.All && !sc.Can(channelID) {
		return nil, nil, errs.NewError("cms.forbidden", "你没有权限操作该内容")
	}
	fields, err := s.ArchiveFormFields(ctx, modelID)
	if err != nil {
		return nil, nil, err
	}
	afields, _ := s.ListFields(ctx, SourceArchives, 0)
	mfields, _ := s.ListFields(ctx, SourceModel, modelID)
	selectParts := []string{archivesBaseColsSQL, `COALESCE(m."content",'') AS content`}
	from := `"cms_archives" a`
	if modelID > 0 {
		model, err := s.GetModel(ctx, modelID)
		if err != nil {
			return nil, nil, err
		}
		from += ` LEFT JOIN ` + QuoteIdent(ModelTableName(model.Table)) + ` m ON m."id"=a."id"`
	}
	for _, f := range afields {
		selectParts = append(selectParts, `a.`+QuoteIdent(f.Name)+` AS `+QuoteIdent("dyn_"+f.Name))
	}
	for _, f := range mfields {
		selectParts = append(selectParts, `m.`+QuoteIdent(f.Name)+` AS `+QuoteIdent("dyn_"+f.Name))
	}
	detailSQL := `SELECT ` + strings.Join(selectParts, ",") + ` FROM ` + from + ` WHERE a."id"=$1`
	drows, err := s.DB.Query(ctx, detailSQL, id)
	if err != nil {
		return nil, nil, dberr.Wrap(err, "查询内容详情失败")
	}
	defer drows.Close()
	if !drows.Next() {
		if err := drows.Err(); err != nil {
			return nil, nil, dberr.Wrap(err, "读取内容详情失败")
		}
		return nil, nil, errs.NewError("cms.not_found", "内容不存在")
	}
	vals, err := drows.Values()
	if err != nil {
		return nil, nil, dberr.Wrap(err, "读取内容详情失败")
	}
	if err := drows.Err(); err != nil {
		return nil, nil, dberr.Wrap(err, "读取内容详情失败")
	}
	cols := drows.Columns()
	row := make(map[string]any, len(cols))
	fieldsMap := make(map[string]any)
	for i, c := range cols {
		v := normalizeDBValue(vals[i])
		if strings.HasPrefix(c, "dyn_") {
			fieldsMap[strings.TrimPrefix(c, "dyn_")] = v
			continue
		}
		row[c] = v
	}
	row["fields"] = fieldsMap
	return row, fields, nil
}

// decodeFieldInput 把 JSON 入参值规范为字符串/切片等基础类型。
func decodeFieldInput(raw any) any {
	switch v := raw.(type) {
	case json.Number:
		return v.String()
	case float64:
		if v == math.Trunc(v) {
			return strconv.FormatInt(int64(v), 10)
		}
		return strconv.FormatFloat(v, 'f', -1, 64)
	case []any:
		parts := make([]string, 0, len(v))
		for _, it := range v {
			parts = append(parts, toString(it))
		}
		return strings.Join(parts, ",")
	case map[string]any:
		b, _ := json.Marshal(v)
		return string(b)
	case nil:
		return nil
	default:
		return v
	}
}

// fieldValueForDB 按字段类型把入参转为可写库的值；空值返回 nil。
func fieldValueForDB(f FieldMeta, raw any) (any, error) {
	raw = decodeFieldInput(raw)
	if raw == nil {
		return nil, nil
	}
	s := strings.TrimSpace(toString(raw))
	if s == "" {
		return nil, nil
	}
	switch f.Type {
	case FieldTypeNumber:
		if f.Decimals == 0 {
			n, err := strconv.ParseInt(s, 10, 32)
			if err != nil {
				return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」必须为32位整数")
			}
			return n, nil
		}
		d, err := decimal.NewFromString(s)
		if err != nil {
			return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」必须为数字")
		}
		scale := 0
		if exp := d.Exponent(); exp < 0 {
			scale = int(-exp)
		}
		if scale > int(f.Decimals) {
			return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」小数位不能超过"+itoa64(f.Decimals))
		}
		maxIntDigits := 18 - int(f.Decimals)
		intPart := d.Abs().Truncate(0).String()
		if len(intPart) > maxIntDigits {
			return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」超出数字范围")
		}
		return d.String(), nil
	case FieldTypeDate:
		if _, err := time.ParseInLocation(dateLayout, s, cmsLoc); err != nil {
			return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」必须为日期（YYYY-MM-DD）")
		}
		return s, nil
	case FieldTypeDatetime:
		t, err := parseInputTime(s)
		if err != nil {
			return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」必须为日期时间")
		}
		return t, nil
	case FieldTypeTime:
		if len(s) == 5 {
			s += ":00"
		}
		if _, err := time.Parse("15:04:05", s); err != nil {
			return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」必须为时间（HH:MM:SS）")
		}
		return s, nil
	case FieldTypeArray:
		if !json.Valid([]byte(s)) {
			parts := splitCSV(s)
			b, _ := json.Marshal(parts)
			return string(b), nil
		}
		return s, nil
	default:
		if f.Type == FieldTypeString || f.Type == FieldTypeSelect || f.Type == FieldTypeSelects ||
			f.Type == FieldTypeRadio || f.Type == FieldTypeCheckbox || f.Type == FieldTypeImage ||
			f.Type == FieldTypeImages || f.Type == FieldTypeFile || f.Type == FieldTypeFiles || f.Type == FieldTypeSelectPage {
			if f.Length > 0 && len([]rune(s)) > int(f.Length) {
				return nil, errs.NewError("cms.invalid", "字段「"+f.Title+"」长度不能超过"+itoa64(f.Length))
			}
		}
		return s, nil
	}
}

func fieldRequired(f FieldMeta) bool {
	for _, r := range strings.Split(f.Rule, ",") {
		if strings.TrimSpace(r) == "required" {
			return true
		}
	}
	return false
}

func fieldEmpty(v any) bool {
	if v == nil {
		return true
	}
	switch x := decodeFieldInput(v).(type) {
	case string:
		return strings.TrimSpace(x) == ""
	case nil:
		return true
	}
	return false
}

// SaveArchive 新增/编辑内容：主表与模型表在同一事务内维护，并同步标签。
func (s *Service) SaveArchive(ctx context.Context, actor Actor, sc *Scope, in ArchiveSaveInput) (int64, error) {
	title := strings.TrimSpace(in.Title)
	if title == "" {
		return 0, errs.NewError("cms.invalid", "标题不能为空")
	}
	if len([]rune(title)) > 255 {
		return 0, errs.NewError("cms.invalid", "标题不能超过 255 字")
	}
	ch, err := s.GetChannel(ctx, in.ChannelID)
	if err != nil {
		return 0, errs.NewError("cms.invalid", "栏目不存在")
	}
	if ch.Type != ChannelTypeList && ch.Type != ChannelTypeChannel {
		return 0, errs.NewError("cms.invalid", "只能选择列表或频道类型栏目")
	}
	if ch.ModelID <= 0 {
		return 0, errs.NewError("cms.invalid", "栏目未绑定模型")
	}
	if err := s.RequireChannel(sc, ch.ID); err != nil {
		return 0, err
	}
	model, err := s.GetModel(ctx, ch.ModelID)
	if err != nil {
		return 0, errs.NewError("cms.invalid", "模型不存在")
	}
	status := strings.TrimSpace(in.Status)
	if status != "" && !validArchivesStatus(status) {
		return 0, errs.NewError("cms.invalid", "内容状态非法")
	}

	var oldChannelID int64
	var oldModelID int64
	var oldPublish *time.Time
	var oldStatus string
	var oldDiyname string
	if in.ID > 0 {
		rows, err := s.DB.Query(ctx, `SELECT "channel_id","model_id","publishtime","status","diyname" FROM "cms_archives" WHERE "id"=$1`, in.ID)
		if err != nil {
			return 0, dberr.Wrap(err, "查询内容失败")
		}
		if !rows.Next() {
			iterErr := rows.Err()
			rows.Close()
			if iterErr != nil {
				return 0, dberr.Wrap(iterErr, "查询内容失败")
			}
			return 0, errs.NewError("cms.not_found", "内容不存在")
		}
		var pub *time.Time
		if err := rows.Scan(&oldChannelID, &oldModelID, &pub, &oldStatus, &oldDiyname); err != nil {
			rows.Close()
			return 0, dberr.Wrap(err, "读取内容失败")
		}
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return 0, dberr.Wrap(iterErr, "读取内容失败")
		}
		oldPublish = pub
		if oldModelID != ch.ModelID {
			return 0, errs.NewError("cms.invalid", "仅支持在同一模型的栏目间移动内容")
		}
		if err := s.RequireChannel(sc, oldChannelID); err != nil {
			return 0, err
		}
	}
	if status == "" {
		if in.ID > 0 {
			// 编辑时省略 status 保留原状态，避免草稿/隐藏/驳回内容被误发布。
			status = oldStatus
			if status == "" {
				status = ArchivesStatusNormal
			}
		} else {
			status = ArchivesStatusNormal
		}
	}
	diyname := strings.TrimSpace(in.Diyname)
	if diyname == "" && in.ID > 0 {
		diyname = strings.TrimSpace(oldDiyname)
	}
	if diyname != "" {
		ok, err := s.ElementAvailable(ctx, "cms_archives", "diyname", diyname, in.ID)
		if err != nil {
			return 0, err
		}
		if !ok {
			return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
		}
	}
	channelIDs := normalizeCSV(in.ChannelIDs)
	if channelIDs != "" {
		if err := s.validateChannelIDs(ctx, sc, channelIDs); err != nil {
			return 0, err
		}
	}

	// 字段定义
	afields, err := s.ListFields(ctx, SourceArchives, 0)
	if err != nil {
		return 0, err
	}
	mfields, err := s.ListFields(ctx, SourceModel, model.ID)
	if err != nil {
		return 0, err
	}
	if in.Fields == nil {
		in.Fields = map[string]any{}
	}
	// 校验必填
	for _, f := range append(append([]FieldMeta{}, afields...), mfields...) {
		if fieldRequired(f) && fieldEmpty(in.Fields[f.Name]) {
			msg := f.Msg
			if msg == "" {
				msg = "字段「" + f.Title + "」不能为空"
			}
			return 0, errs.NewError("cms.invalid", msg)
		}
	}
	archiveVals, err := buildDynamicValues(afields, in.Fields)
	if err != nil {
		return 0, err
	}
	modelVals, err := buildDynamicValues(mfields, in.Fields)
	if err != nil {
		return 0, err
	}

	now := nowUTC()
	pubTime := now
	if strings.TrimSpace(in.PublishTime) != "" {
		pt, err := parseInputTime(in.PublishTime)
		if err != nil {
			return 0, errs.NewError("cms.invalid", "发布时间格式非法")
		}
		pubTime = pt
	} else if in.ID > 0 && oldPublish != nil {
		pubTime = *oldPublish
	}
	flag := strings.TrimSpace(in.Flag)
	weigh := in.Weigh
	if weigh == 0 && hasFlag(flag, "top") {
		weigh = 9999
	}
	isComment := int64(1)
	if in.IsComment != nil {
		isComment = clamp01(*in.IsComment)
	}
	isGuest := int64(1)
	if in.IsGuest != nil {
		isGuest = clamp01(*in.IsGuest)
	}
	createBy := ""
	if actor.AdminID > 0 {
		rows, err := s.DB.Query(ctx, `SELECT COALESCE("username",'') FROM "admin" WHERE "id"=$1`, actor.AdminID)
		if err != nil {
			return 0, dberr.Wrap(err, "查询创建人失败")
		}
		if rows.Next() {
			if err := rows.Scan(&createBy); err != nil {
				rows.Close()
				return 0, dberr.Wrap(err, "读取创建人失败")
			}
		}
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return 0, dberr.Wrap(iterErr, "查询创建人失败")
		}
	}

	var archiveID int64
	err = s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if in.ID > 0 {
			// 更新主表（基础列 + 主表自定义字段）
			sets := []string{}
			args := []any{}
			add := func(col string, val any) {
				args = append(args, val)
				sets = append(sets, QuoteIdent(col)+`=$`+itoa(len(args)))
			}
			add("channel_id", ch.ID)
			add("channel_ids", channelIDs)
			add("special_ids", normalizeCSV(in.SpecialIDs))
			add("title", title)
			add("flag", flag)
			add("style", in.Style)
			add("image", in.Image)
			add("images", in.Images)
			add("seotitle", in.SeoTitle)
			add("keywords", in.Keywords)
			add("description", in.Description)
			add("tags", normalizeCSV(in.Tags))
			add("weigh", weigh)
			add("diyname", diyname)
			add("outlink", strings.TrimSpace(in.Outlink))
			add("memo", in.Memo)
			add("status", status)
			add("iscomment", isComment)
			add("isguest", isGuest)
			add("publishtime", pubTime)
			add("updatetime", now)
			for _, f := range afields {
				add(f.Name, archiveVals[f.Name])
			}
			args = append(args, in.ID)
			if _, err := tx.Exec(ctx, `UPDATE "cms_archives" SET `+strings.Join(sets, ",")+` WHERE "id"=$`+itoa(len(args)), args...); err != nil {
				return dberr.Wrap(err, "更新内容失败")
			}
			archiveID = in.ID
		} else {
			cols := []string{"channel_id", "channel_ids", "model_id", "special_ids", "admin_id", "title", "flag", "style",
				"image", "images", "seotitle", "keywords", "description", "tags", "weigh", "diyname", "outlink", "memo",
				"status", "iscomment", "isguest", "publishtime", "createtime", "updatetime", "createby"}
			vals := []any{ch.ID, channelIDs, model.ID, normalizeCSV(in.SpecialIDs), actor.AdminID, title, flag,
				in.Style, in.Image, in.Images, in.SeoTitle, in.Keywords, in.Description, normalizeCSV(in.Tags), weigh,
				diyname, strings.TrimSpace(in.Outlink), in.Memo, status, isComment, isGuest,
				pubTime, now, now, createBy}
			ph := make([]string, 0, len(cols)+len(afields))
			for i := range cols {
				ph = append(ph, `$`+itoa(i+1))
			}
			for _, f := range afields {
				cols = append(cols, f.Name)
				vals = append(vals, archiveVals[f.Name])
				ph = append(ph, `$`+itoa(len(vals)))
			}
			qcols := make([]string, 0, len(cols))
			for _, c := range cols {
				qcols = append(qcols, QuoteIdent(c))
			}
			rows, err := tx.Query(ctx, `INSERT INTO "cms_archives" (`+strings.Join(qcols, ",")+`) VALUES (`+strings.Join(ph, ",")+`) RETURNING "id"`, vals...)
			if err != nil {
				return dberr.Wrap(err, "新增内容失败")
			}
			if rows.Next() {
				if err := rows.Scan(&archiveID); err != nil {
					rows.Close()
					return dberr.Wrap(err, "读取内容 ID 失败")
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return dberr.Wrap(err, "新增内容失败")
			}
		}

		// 模型表行（正文 + 模型自定义字段）
		phys := ModelTableName(model.Table)
		cols := []string{"id", "content"}
		vals := []any{archiveID, in.Content}
		updateSets := []string{`"content"=EXCLUDED."content"`}
		for _, f := range mfields {
			cols = append(cols, f.Name)
			vals = append(vals, modelVals[f.Name])
		}
		ph := make([]string, 0, len(cols))
		qcols := make([]string, 0, len(cols))
		for i, c := range cols {
			qcols = append(qcols, QuoteIdent(c))
			ph = append(ph, `$`+itoa(i+1))
		}
		for _, f := range mfields {
			updateSets = append(updateSets, QuoteIdent(f.Name)+`=EXCLUDED.`+QuoteIdent(f.Name))
		}
		upsert := `INSERT INTO ` + QuoteIdent(phys) + ` (` + strings.Join(qcols, ",") + `) VALUES (` + strings.Join(ph, ",") +
			`) ON CONFLICT ("id") DO UPDATE SET ` + strings.Join(updateSets, ",")
		if _, err := tx.Exec(ctx, upsert, vals...); err != nil {
			return dberr.Wrap(err, "保存模型字段值失败")
		}

		// 同步标签
		normalizedTags, err := s.SyncArchiveTagsTx(ctx, tx, archiveID, in.Tags)
		if err != nil {
			return err
		}
		if normalizedTags != normalizeCSV(in.Tags) {
			if _, err := tx.Exec(ctx, `UPDATE "cms_archives" SET "tags"=$2 WHERE "id"=$1`, archiveID, normalizedTags); err != nil {
				return dberr.Wrap(err, "更新标签失败")
			}
		}
		// 刷新栏目内容数
		chIDs := []int64{ch.ID}
		if oldChannelID > 0 && oldChannelID != ch.ID {
			chIDs = append(chIDs, oldChannelID)
		}
		if err := refreshChannelItems(ctx, tx, chIDs...); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		if diyname != "" && isUniqueViolation(err) {
			return 0, errs.NewError("cms.invalid", "自定义 URL 名称已经存在")
		}
		return 0, err
	}
	return archiveID, nil
}

func normalizeCSV(raw string) string { return strings.Join(splitCSV(raw), ",") }

func hasFlag(flag, target string) bool {
	for _, f := range splitCSV(flag) {
		if f == target {
			return true
		}
	}
	return false
}

// buildDynamicValues 校验并转换字段值。
func buildDynamicValues(fields []FieldMeta, input map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(fields))
	for _, f := range fields {
		raw, ok := input[f.Name]
		if !ok {
			out[f.Name] = nil
			continue
		}
		v, err := fieldValueForDB(f, raw)
		if err != nil {
			return nil, err
		}
		out[f.Name] = v
	}
	return out, nil
}

func refreshChannelItems(ctx context.Context, tx *database.Tx, ids ...int64) error {
	clean := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			clean = append(clean, id)
		}
	}
	if len(clean) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `UPDATE "cms_channel" c SET "items"=(
		SELECT count(*) FROM "cms_archives" a WHERE a."channel_id"=c."id" AND a."deletetime" IS NULL AND a."status"='normal'
	) WHERE c."id"=ANY($1::bigint[])`, clean); err != nil {
		return dberr.Wrap(err, "更新栏目内容数失败")
	}
	return nil
}

// archiveChannelIDs 从 scope 映射中提取去重后的栏目 ID 列表。
func archiveChannelIDs(scopes map[int64][2]int64) []int64 {
	seen := map[int64]bool{}
	out := make([]int64, 0, len(scopes))
	for _, cm := range scopes {
		if cm[0] > 0 && !seen[cm[0]] {
			seen[cm[0]] = true
			out = append(out, cm[0])
		}
	}
	return out
}

// loadArchiveScopes 批量查询内容所属栏目/模型并校验授权（单条 SQL，避免 N+1）。
func (s *Service) loadArchiveScopes(ctx context.Context, sc *Scope, ids []int64) (map[int64][2]int64, error) {
	return s.loadArchiveScopesWith(ctx, s.DB, sc, ids, false)
}

// loadArchiveScopesWith 在指定查询器上批量校验内容范围；lock=true 时加行锁以封堵并发移动竞态。
func (s *Service) loadArchiveScopesWith(ctx context.Context, q queryRunner, sc *Scope, ids []int64, lock bool) (map[int64][2]int64, error) {
	unique := make([]int64, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	if len(unique) == 0 {
		return map[int64][2]int64{}, nil
	}
	sqlStr := `SELECT "id","channel_id","model_id" FROM "cms_archives" WHERE "id"=ANY($1::bigint[])`
	if lock {
		sqlStr += ` FOR UPDATE`
	}
	rows, err := q.Query(ctx, sqlStr, unique)
	if err != nil {
		return nil, dberr.Wrap(err, "查询内容失败")
	}
	defer rows.Close()
	out := make(map[int64][2]int64, len(unique))
	for rows.Next() {
		var id, cid, mid int64
		if err := rows.Scan(&id, &cid, &mid); err != nil {
			return nil, dberr.Wrap(err, "读取内容失败")
		}
		if err := s.RequireChannel(sc, cid); err != nil {
			return nil, err
		}
		out[id] = [2]int64{cid, mid}
	}
	if err := rows.Err(); err != nil {
		return nil, dberr.Wrap(err, "读取内容失败")
	}
	if len(out) != len(unique) {
		return nil, errs.NewError("cms.not_found", "内容不存在")
	}
	return out, nil
}

// scanArchiveBaseTx 在事务内读取内容主表基础列。
func scanArchiveBaseTx(ctx context.Context, tx *database.Tx, id int64) (map[string]any, error) {
	rows, err := tx.Query(ctx, `SELECT `+archivesBaseColsSQL+` FROM "cms_archives" a WHERE a."id"=$1`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询内容失败")
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, dberr.Wrap(err, "查询内容失败")
		}
		return nil, errs.NewError("cms.not_found", "内容不存在")
	}
	vals, err := rows.Values()
	if err != nil {
		return nil, dberr.Wrap(err, "读取内容失败")
	}
	cols := rows.Columns()
	m := make(map[string]any, len(cols))
	for i, c := range cols {
		m[c] = normalizeDBValue(vals[i])
	}
	return m, rows.Err()
}

// SetArchiveDeleted 批量软删（restore=false）或还原（restore=true）。
func (s *Service) SetArchiveDeleted(ctx context.Context, sc *Scope, ids []int64, restore bool) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择内容")
	}
	now := nowUTC()
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		chIDs := archiveChannelIDs(scopes)
		if restore {
			_, err = tx.Exec(ctx, `UPDATE "cms_archives" SET "deletetime"=NULL,"updatetime"=$2
				WHERE "id"=ANY($1::bigint[]) AND "channel_id"=ANY($3::bigint[])`, ids, now, chIDs)
		} else {
			_, err = tx.Exec(ctx, `UPDATE "cms_archives" SET "deletetime"=$2,"updatetime"=$2
				WHERE "id"=ANY($1::bigint[]) AND "channel_id"=ANY($3::bigint[])`, ids, now, chIDs)
		}
		if err != nil {
			return dberr.Wrap(err, "更新回收站状态失败")
		}
		return refreshChannelItems(ctx, tx, chIDs...)
	})
}

// DestroyArchives 真实删除：清理主表、模型表行、taggable 并重算标签计数。
func (s *Service) DestroyArchives(ctx context.Context, sc *Scope, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择内容")
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		for id, cm := range scopes {
			phys := ""
			if cm[1] > 0 {
				rows, err := tx.Query(ctx, `SELECT COALESCE("table",'') FROM "cms_model" WHERE "id"=$1`, cm[1])
				if err != nil {
					return dberr.Wrap(err, "查询模型失败")
				}
				if rows.Next() {
					var logical string
					if err := rows.Scan(&logical); err != nil {
						rows.Close()
						return dberr.Wrap(err, "读取模型失败")
					}
					if ValidModelTable(logical) {
						phys = ModelTableName(logical)
					}
				}
				iterErr := rows.Err()
				rows.Close()
				if iterErr != nil {
					return dberr.Wrap(iterErr, "读取模型失败")
				}
			}
			if phys != "" {
				if _, err := tx.Exec(ctx, `DELETE FROM `+QuoteIdent(phys)+` WHERE "id"=$1`, id); err != nil {
					return dberr.Wrap(err, "删除模型字段值失败")
				}
			}
		}
		// 标签关联与计数
		tagRows, err := tx.Query(ctx, `SELECT DISTINCT "tag_id" FROM "cms_taggable" WHERE "archives_id"=ANY($1::bigint[])`, ids)
		if err != nil {
			return dberr.Wrap(err, "查询标签关联失败")
		}
		tagIDs := make([]int64, 0, 8)
		for tagRows.Next() {
			var tid int64
			if err := tagRows.Scan(&tid); err != nil {
				tagRows.Close()
				return dberr.Wrap(err, "读取标签关联失败")
			}
			tagIDs = append(tagIDs, tid)
		}
		tagIterErr := tagRows.Err()
		tagRows.Close()
		if tagIterErr != nil {
			return dberr.Wrap(tagIterErr, "查询标签关联失败")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM "cms_taggable" WHERE "archives_id"=ANY($1::bigint[])`, ids); err != nil {
			return dberr.Wrap(err, "清理标签关联失败")
		}
		if _, err := tx.Exec(ctx, `DELETE FROM "cms_archives" WHERE "id"=ANY($1::bigint[])`, ids); err != nil {
			return dberr.Wrap(err, "删除内容失败")
		}
		if len(tagIDs) > 0 {
			if _, err := tx.Exec(ctx, `UPDATE "cms_tag" t SET "nums"=(SELECT count(*) FROM "cms_taggable" x WHERE x."tag_id"=t."id")
				WHERE t."id"=ANY($1::bigint[])`, tagIDs); err != nil {
				return dberr.Wrap(err, "更新标签计数失败")
			}
		}
		return refreshChannelItems(ctx, tx, archiveChannelIDs(scopes)...)
	})
}

// MultiUpdateArchives 批量更新内容（status/weigh/flag）。
func (s *Service) MultiUpdateArchives(ctx context.Context, sc *Scope, ids []int64, fields map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择内容")
	}
	sets := make([]string, 0, 5)
	args := []any{ids}
	idx := 2
	if v, ok := fields["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if !validArchivesStatus(st) {
			return errs.NewError("cms.invalid", "内容状态非法")
		}
		sets = append(sets, `"status"=$`+itoa(idx))
		args = append(args, st)
		idx++
	}
	if v, ok := fields["weigh"]; ok {
		sets = append(sets, `"weigh"=$`+itoa(idx))
		args = append(args, toInt64(v))
		idx++
	}
	if v, ok := fields["flag"]; ok {
		flag := normalizeCSV(toString(v))
		sets = append(sets, `"flag"=$`+itoa(idx))
		args = append(args, flag)
		idx++
		// 与单条保存一致：批量置顶时同步权重。
		if _, hasWeigh := fields["weigh"]; !hasWeigh && hasFlag(flag, "top") {
			sets = append(sets, `"weigh"=9999`)
		}
	}
	if len(sets) == 0 {
		return errs.NewError("cms.invalid", "没有可更新的字段")
	}
	sets = append(sets, `"updatetime"=$`+itoa(idx))
	args = append(args, nowUTC())
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		chIDs := archiveChannelIDs(scopes)
		txArgs := append(append([]any{}, args...), chIDs)
		where := ` WHERE "id"=ANY($1::bigint[]) AND "channel_id"=ANY($` + itoa(len(txArgs)) + `::bigint[])`
		if _, err := tx.Exec(ctx, `UPDATE "cms_archives" SET `+strings.Join(sets, ",")+where, txArgs...); err != nil {
			return dberr.Wrap(err, "批量更新内容失败")
		}
		return refreshChannelItems(ctx, tx, chIDs...)
	})
}

// MoveArchives 批量移动内容到目标栏目（仅允许同模型栏目）。
func (s *Service) MoveArchives(ctx context.Context, sc *Scope, ids []int64, targetChannelID int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择内容")
	}
	target, err := s.GetChannel(ctx, targetChannelID)
	if err != nil {
		return errs.NewError("cms.invalid", "目标栏目不存在")
	}
	if target.Type != ChannelTypeList && target.Type != ChannelTypeChannel {
		return errs.NewError("cms.invalid", "目标栏目类型不支持内容")
	}
	if err := s.RequireChannel(sc, target.ID); err != nil {
		return err
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		chSet := map[int64]bool{target.ID: true}
		for _, cm := range scopes {
			if cm[1] != target.ModelID {
				return errs.NewError("cms.invalid", "仅支持在同一模型的栏目间移动")
			}
			chSet[cm[0]] = true
		}
		chIDs := make([]int64, 0, len(chSet))
		for cid := range chSet {
			chIDs = append(chIDs, cid)
		}
		if _, err := tx.Exec(ctx, `UPDATE "cms_archives" SET "channel_id"=$2,"updatetime"=$3
			WHERE "id"=ANY($1::bigint[]) AND "channel_id"=ANY($4::bigint[])`,
			ids, target.ID, nowUTC(), archiveChannelIDs(scopes)); err != nil {
			return dberr.Wrap(err, "移动内容失败")
		}
		return refreshChannelItems(ctx, tx, chIDs...)
	})
}

// CopyArchives 复制内容（含模型表行与标签关联），副本状态为草稿；整批在单事务内完成。
func (s *Service) CopyArchives(ctx context.Context, sc *Scope, ids []int64) ([]int64, error) {
	if len(ids) == 0 {
		return nil, errs.NewError("cms.invalid", "请选择内容")
	}
	// 事务前预加载模型与字段定义，避免事务内使用独立连接。
	pre, err := s.loadArchiveScopes(ctx, sc, ids)
	if err != nil {
		return nil, err
	}
	models := map[int64]*Modelx{}
	mfieldMap := map[int64][]FieldMeta{}
	for _, cm := range pre {
		if cm[1] <= 0 || models[cm[1]] != nil {
			continue
		}
		model, err := s.GetModel(ctx, cm[1])
		if err != nil {
			return nil, err
		}
		fields, err := s.ListFields(ctx, SourceModel, cm[1])
		if err != nil {
			return nil, err
		}
		models[cm[1]] = model
		mfieldMap[cm[1]] = fields
	}
	afields, err := s.ListFields(ctx, SourceArchives, 0)
	if err != nil {
		return nil, err
	}
	now := nowUTC()
	newIDs := make([]int64, 0, len(ids))
	err = s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		for _, id := range ids {
			cm := scopes[id]
			row, err := scanArchiveBaseTx(ctx, tx, id)
			if err != nil {
				return err
			}
			model := models[cm[1]]
			if model == nil {
				return errs.NewError("cms.invalid", "内容模型不存在")
			}
			mfields := mfieldMap[cm[1]]
			title := []rune(toString(row["title"]))
			if len(title) > 250 {
				title = title[:250]
			}
			var newID int64
			// 复制主表
			cols := []string{"channel_id", "channel_ids", "model_id", "special_ids", "admin_id", "title", "flag", "style",
				"image", "images", "seotitle", "keywords", "description", "tags", "weigh", "diyname", "outlink", "memo",
				"status", "iscomment", "isguest", "publishtime", "createtime", "updatetime", "createby"}
			vals := []any{cm[0], normalizeCSV(toString(row["channel_ids"])), cm[1], normalizeCSV(toString(row["special_ids"])),
				0, string(title) + "_copy", toString(row["flag"]), toString(row["style"]), toString(row["image"]),
				toString(row["images"]), toString(row["seotitle"]), toString(row["keywords"]), toString(row["description"]),
				toString(row["tags"]), toInt64(row["weigh"]), "", toString(row["outlink"]), toString(row["memo"]),
				ArchivesStatusDraft, toInt64(row["iscomment"]), toInt64(row["isguest"]), now, now, now, toString(row["createby"])}
			ph := make([]string, 0, len(cols)+len(afields))
			qcols := make([]string, 0, len(cols)+len(afields))
			for i, c := range cols {
				qcols = append(qcols, QuoteIdent(c))
				ph = append(ph, `$`+itoa(i+1))
			}
			for _, f := range afields {
				qcols = append(qcols, QuoteIdent(f.Name))
				vals = append(vals, nil)
				ph = append(ph, `$`+itoa(len(vals)))
			}
			rows, err := tx.Query(ctx, `INSERT INTO "cms_archives" (`+strings.Join(qcols, ",")+`) VALUES (`+strings.Join(ph, ",")+`) RETURNING "id"`, vals...)
			if err != nil {
				return dberr.Wrap(err, "复制内容失败")
			}
			if rows.Next() {
				if err := rows.Scan(&newID); err != nil {
					rows.Close()
					return dberr.Wrap(err, "读取内容 ID 失败")
				}
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return dberr.Wrap(err, "复制内容失败")
			}
			for _, f := range afields {
				sqlStmt := `UPDATE "cms_archives" SET ` + QuoteIdent(f.Name) + `=(SELECT ` + QuoteIdent(f.Name) + ` FROM "cms_archives" WHERE "id"=$1) WHERE "id"=$2`
				if _, err := tx.Exec(ctx, sqlStmt, id, newID); err != nil {
					return dberr.Wrap(err, "复制主表字段值失败")
				}
			}
			phys := QuoteIdent(ModelTableName(model.Table))
			names := mfieldNames(mfields)
			copySQL := `INSERT INTO ` + phys + ` ("id","content") SELECT $1,"content" FROM ` + phys + ` WHERE "id"=$2`
			if len(names) > 0 {
				copySQL = `INSERT INTO ` + phys + ` ("id","content",` + quoteList(names) + `) SELECT $1,"content",` + quoteList(names) + ` FROM ` + phys + ` WHERE "id"=$2`
			}
			if _, err := tx.Exec(ctx, copySQL, newID, id); err != nil {
				return dberr.Wrap(err, "复制模型字段值失败")
			}
			if _, err := s.SyncArchiveTagsTx(ctx, tx, newID, toString(row["tags"])); err != nil {
				return err
			}
			newIDs = append(newIDs, newID)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return newIDs, nil
}

func mfieldNames(fields []FieldMeta) []string {
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		out = append(out, f.Name)
	}
	return out
}

func quoteList(names []string) string {
	out := make([]string, 0, len(names))
	for _, n := range names {
		out = append(out, QuoteIdent(n))
	}
	return strings.Join(out, ",")
}

// SetArchiveTags 批量修改标签并同步关联。
func (s *Service) SetArchiveTags(ctx context.Context, sc *Scope, ids []int64, tags string) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择内容")
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		chIDs := archiveChannelIDs(scopes)
		for _, id := range ids {
			normalized, err := s.SyncArchiveTagsTx(ctx, tx, id, tags)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE "cms_archives" SET "tags"=$2,"updatetime"=$3
				WHERE "id"=$1 AND "channel_id"=ANY($4::bigint[])`, id, normalized, nowUTC(), chIDs); err != nil {
				return dberr.Wrap(err, "更新标签失败")
			}
		}
		return nil
	})
}

// SetArchiveSpecial 批量设置专题 ID 集合。
func (s *Service) SetArchiveSpecial(ctx context.Context, sc *Scope, ids []int64, specialIDs string) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择内容")
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE "cms_archives" SET "special_ids"=$2,"updatetime"=$3
			WHERE "id"=ANY($1::bigint[]) AND "channel_id"=ANY($4::bigint[])`,
			ids, normalizeCSV(specialIDs), nowUTC(), archiveChannelIDs(scopes)); err != nil {
			return dberr.Wrap(err, "更新专题失败")
		}
		return nil
	})
}

// SetArchiveFlag 批量设置内容标志。
func (s *Service) SetArchiveFlag(ctx context.Context, sc *Scope, ids []int64, flag string) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择内容")
	}
	flag = normalizeCSV(flag)
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		scopes, err := s.loadArchiveScopesWith(ctx, tx, sc, ids, true)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE "cms_archives" SET "flag"=$2,"updatetime"=$3
			WHERE "id"=ANY($1::bigint[]) AND "channel_id"=ANY($4::bigint[])`,
			ids, flag, nowUTC(), archiveChannelIDs(scopes)); err != nil {
			return dberr.Wrap(err, "更新标志失败")
		}
		return nil
	})
}

// ArchiveSuggestion 返回标题联想（按授权栏目范围过滤）。
func (s *Service) ArchiveSuggestion(ctx context.Context, sc *Scope, keyword string, limit int) ([]map[string]any, error) {
	keyword = strings.TrimSpace(keyword)
	if limit <= 0 || limit > 20 {
		limit = 10
	}
	args := []any{"%" + keyword + "%", limit}
	scopeSQL := ""
	if sc != nil && !sc.All {
		ids := sc.IDList()
		if len(ids) == 0 {
			return []map[string]any{}, nil
		}
		args = append(args, ids)
		scopeSQL = fmt.Sprintf(` AND "channel_id" = ANY($%d::bigint[])`, len(args))
	}
	rows, err := s.DB.Query(ctx, `SELECT "id",COALESCE("title",'') FROM "cms_archives"
		WHERE "deletetime" IS NULL AND "title" ILIKE $1`+scopeSQL+` ORDER BY "id" DESC LIMIT $2`, args...)
	if err != nil {
		return nil, dberr.Wrap(err, "查询标题失败")
	}
	defer rows.Close()
	out := make([]map[string]any, 0, limit)
	for rows.Next() {
		var id int64
		var title string
		if err := rows.Scan(&id, &title); err != nil {
			return nil, dberr.Wrap(err, "读取标题失败")
		}
		out = append(out, map[string]any{"id": id, "title": title})
	}
	return out, rows.Err()
}
