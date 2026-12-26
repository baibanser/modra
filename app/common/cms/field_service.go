package cms

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"

	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

const fieldSelectSQL = `SELECT "id","source","source_id","name","type","title",
	COALESCE("content"::text,'{}') AS content,
	COALESCE("filterlist"::text,'{}') AS filterlist,
	COALESCE("defaultvalue",'') AS defaultvalue,COALESCE("rule",'') AS rule,COALESCE("msg",'') AS msg,
	COALESCE("ok",'') AS ok,COALESCE("tip",'') AS tip,COALESCE("decimals",0) AS decimals,
	COALESCE("length",0) AS length,COALESCE("minimum",0) AS minimum,COALESCE("maximum",0) AS maximum,
	COALESCE("extend",'') AS extend,
	COALESCE("setting"::text,'{}') AS setting,
	COALESCE("favisible"::text,'{}') AS favisible,
	"weigh",
	COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
	COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
	"isorder","iscontribute","isfilter","status"
	FROM "cms_fields"`

// validFieldSource 校验开放的字段来源（P2 起包含 page/special/block）。
func validFieldSource(source string) bool {
	switch source {
	case SourceModel, SourceArchives, SourceChannel, SourcePage, SourceSpecial, SourceBlock:
		return true
	}
	return false
}

// normJSON 将入参文本归一化为合法 JSON 字符串（空值用 def）。
func normJSON(raw, def string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return def, nil
	}
	var buf bytes.Buffer
	if err := json.Compact(&buf, []byte(trimmed)); err != nil {
		return "", errs.NewError("cms.invalid", "字段配置必须是合法 JSON")
	}
	return buf.String(), nil
}

// listFieldsTx 在事务内查询指定来源的字段元数据。
func (s *Service) listFieldsTx(ctx context.Context, tx *database.Tx, source string, sourceID int64) ([]FieldMeta, error) {
	rows, err := database.QueryAs[FieldMeta](ctx, tx, fieldSelectSQL+` WHERE "source"=$1 AND "source_id"=$2 ORDER BY "weigh" DESC, "id" ASC`, source, sourceID)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询字段失败")
	}
	return rows, nil
}

// ListFields 查询指定来源的字段元数据。
func (s *Service) ListFields(ctx context.Context, source string, sourceID int64) ([]FieldMeta, error) {
	if !validFieldSource(source) {
		return nil, errs.NewError("cms.invalid", "不支持的字段来源")
	}
	if source != SourceModel {
		sourceID = 0
	}
	rows, err := database.QueryAs[FieldMeta](ctx, s.DB, fieldSelectSQL+` WHERE "source"=$1 AND "source_id"=$2 ORDER BY "weigh" DESC, "id" ASC`, source, sourceID)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询字段失败")
	}
	return rows, nil
}

// GetField 按 ID 查询字段。
func (s *Service) GetField(ctx context.Context, id int64) (*FieldMeta, error) {
	rows, err := database.QueryAs[FieldMeta](ctx, s.DB, fieldSelectSQL+` WHERE "id"=$1`, id)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询字段失败")
	}
	if len(rows) == 0 {
		return nil, errs.NewError("cms.not_found", "字段不存在")
	}
	return &rows[0], nil
}

// refreshModelFieldsTx 按字段元数据重建 cms_model.fields 逗号清单。
func (s *Service) refreshModelFieldsTx(ctx context.Context, tx *database.Tx, modelID int64) error {
	if _, err := tx.Exec(ctx, `UPDATE "cms_model" SET "fields"=COALESCE((
		SELECT string_agg("name", ',' ORDER BY "weigh" DESC, "id" ASC)
		FROM "cms_fields" WHERE "source"='model' AND "source_id"=$1
	),''), "updatetime"=$2 WHERE "id"=$1`, modelID, nowUTC()); err != nil {
		return errs.Wrap(err, "internal_error", "更新模型字段清单失败")
	}
	return nil
}

// fieldMetaToInput 由现有字段元数据还原保存入参。
func fieldMetaToInput(m FieldMeta) FieldSaveInput {
	return FieldSaveInput{
		ID: m.ID, Source: m.Source, SourceID: m.SourceID, Name: m.Name, Type: m.Type, Title: m.Title,
		Content: m.Content, FilterList: m.FilterList, DefaultValue: m.DefaultValue, Rule: m.Rule,
		Msg: m.Msg, Ok: m.Ok, Tip: m.Tip, Decimals: m.Decimals, Length: m.Length, Minimum: m.Minimum,
		Maximum: m.Maximum, Extend: m.Extend, Setting: m.Setting, FaVisible: m.FaVisible, Weigh: m.Weigh,
		IsOrder: m.IsOrder, IsContribute: m.IsContribute, IsFilter: m.IsFilter, Status: m.Status,
	}
}

func (s *Service) validateFieldInput(in *FieldSaveInput) error {
	in.Name = strings.TrimSpace(in.Name)
	in.Title = strings.TrimSpace(in.Title)
	in.Type = strings.TrimSpace(in.Type)
	in.Source = strings.TrimSpace(in.Source)
	if !validFieldSource(in.Source) {
		return errs.NewError("cms.invalid", "字段来源仅支持 model/archives/channel/page/special/block")
	}
	if in.Source == SourceModel {
		if in.SourceID <= 0 {
			return errs.NewError("cms.invalid", "模型字段需要指定模型")
		}
	} else {
		in.SourceID = 0
	}
	if !ValidFieldName(in.Name) {
		return errs.NewError("cms.invalid", "字段名称只支持小写字母、数字、下划线，且不能以数字开头或使用保留字")
	}
	if in.Title == "" {
		return errs.NewError("cms.invalid", "字段标题不能为空")
	}
	if len([]rune(in.Title)) > 30 {
		return errs.NewError("cms.invalid", "字段标题不能超过 30 字")
	}
	validType := false
	for _, m := range FieldTypeList() {
		if m.Type == in.Type {
			validType = true
			break
		}
	}
	if !validType {
		return errs.NewError("cms.invalid", "不支持的字段类型")
	}
	if in.Status == "" {
		in.Status = "normal"
	}
	if in.Status != "normal" && in.Status != "hidden" {
		return errs.NewError("cms.invalid", "字段状态非法")
	}
	if in.IsOrder != 0 && in.IsOrder != 1 {
		return errs.NewError("cms.invalid", "是否可排序取值非法")
	}
	if in.IsContribute != 0 && in.IsContribute != 1 {
		return errs.NewError("cms.invalid", "是否可投稿取值非法")
	}
	if in.IsFilter != 0 && in.IsFilter != 1 {
		return errs.NewError("cms.invalid", "是否可筛选取值非法")
	}
	var err error
	if in.Content, err = normJSON(in.Content, "{}"); err != nil {
		return err
	}
	if in.FilterList, err = normJSON(in.FilterList, "{}"); err != nil {
		return err
	}
	if in.Setting, err = normJSON(in.Setting, "{}"); err != nil {
		return err
	}
	if in.FaVisible, err = normJSON(in.FaVisible, "{}"); err != nil {
		return err
	}
	if _, err := FieldColumnType(*in); err != nil {
		return err
	}
	if _, err := defaultLiteral(*in); err != nil {
		return err
	}
	return nil
}

// AddField 新增字段：加物理列与写元数据在同一事务内完成。
func (s *Service) AddField(ctx context.Context, in FieldSaveInput) (int64, error) {
	if err := s.validateFieldInput(&in); err != nil {
		return 0, err
	}
	table, err := s.SourceTable(ctx, in.Source, in.SourceID)
	if err != nil {
		return 0, err
	}
	now := nowUTC()
	var id int64
	err = s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if err := s.AddFieldColumnTx(ctx, tx, table, in); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, `INSERT INTO "cms_fields" ("source","source_id","name","type","title","content","filterlist",
			"defaultvalue","rule","msg","ok","tip","decimals","length","minimum","maximum","extend","setting","favisible","weigh",
			"createtime","updatetime","isorder","iscontribute","isfilter","status")
			VALUES ($1,$2,$3,$4,$5,$6::jsonb,$7::jsonb,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18::jsonb,$19::jsonb,$20,$21,$21,$22,$23,$24,$25)
			RETURNING "id"`,
			in.Source, in.SourceID, in.Name, in.Type, in.Title, in.Content, in.FilterList, in.DefaultValue, in.Rule,
			in.Msg, in.Ok, in.Tip, in.Decimals, in.Length, in.Minimum, in.Maximum, in.Extend, in.Setting, in.FaVisible,
			in.Weigh, now, in.IsOrder, in.IsContribute, in.IsFilter, in.Status)
		if err != nil {
			return errs.Wrap(err, "internal_error", "写入字段失败")
		}
		if rows.Next() {
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return errs.Wrap(err, "internal_error", "读取字段 ID 失败")
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return errs.Wrap(err, "internal_error", "写入字段失败")
		}
		if in.Source == SourceModel {
			return s.refreshModelFieldsTx(ctx, tx, in.SourceID)
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// EditField 编辑字段：物理列改名/改类型与更新元数据在同一事务内完成。
func (s *Service) EditField(ctx context.Context, in FieldSaveInput) error {
	existing, err := s.GetField(ctx, in.ID)
	if err != nil {
		return err
	}
	in.Source = existing.Source
	in.SourceID = existing.SourceID
	if strings.TrimSpace(in.Status) == "" {
		in.Status = existing.Status
	}
	if err := s.validateFieldInput(&in); err != nil {
		return err
	}
	table, err := s.SourceTable(ctx, in.Source, in.SourceID)
	if err != nil {
		return err
	}
	now := nowUTC()
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		if err := s.ModifyFieldColumnTx(ctx, tx, table, existing.Name, in); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE "cms_fields" SET "name"=$2,"type"=$3,"title"=$4,"content"=$5::jsonb,"filterlist"=$6::jsonb,
			"defaultvalue"=$7,"rule"=$8,"msg"=$9,"ok"=$10,"tip"=$11,"decimals"=$12,"length"=$13,"minimum"=$14,"maximum"=$15,
			"extend"=$16,"setting"=$17::jsonb,"favisible"=$18::jsonb,"weigh"=$19,"updatetime"=$20,
			"isorder"=$21,"iscontribute"=$22,"isfilter"=$23,"status"=$24 WHERE "id"=$1`,
			in.ID, in.Name, in.Type, in.Title, in.Content, in.FilterList, in.DefaultValue, in.Rule, in.Msg, in.Ok, in.Tip,
			in.Decimals, in.Length, in.Minimum, in.Maximum, in.Extend, in.Setting, in.FaVisible, in.Weigh, now,
			in.IsOrder, in.IsContribute, in.IsFilter, in.Status); err != nil {
			return errs.Wrap(err, "internal_error", "更新字段失败")
		}
		if in.Source == SourceModel {
			return s.refreshModelFieldsTx(ctx, tx, in.SourceID)
		}
		return nil
	})
}

// DeleteFields 删除字段：物理删列与删元数据在同一事务内完成。
func (s *Service) DeleteFields(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要删除的字段")
	}
	fields := make([]*FieldMeta, 0, len(ids))
	for _, id := range ids {
		f, err := s.GetField(ctx, id)
		if err != nil {
			return err
		}
		fields = append(fields, f)
	}
	modelIDs := map[int64]bool{}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for _, f := range fields {
			table, err := s.SourceTableWith(ctx, tx, f.Source, f.SourceID)
			if err != nil {
				return err
			}
			if err := s.DropFieldColumnTx(ctx, tx, table, f.Name); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM "cms_fields" WHERE "id"=$1`, f.ID); err != nil {
				return errs.Wrap(err, "internal_error", "删除字段失败")
			}
			if f.Source == SourceModel {
				modelIDs[f.SourceID] = true
			}
		}
		for mid := range modelIDs {
			if err := s.refreshModelFieldsTx(ctx, tx, mid); err != nil {
				return err
			}
		}
		return nil
	})
}

// DuplicateField 复制字段（新字段名自动追加 _copy，必要时追加序号）。
func (s *Service) DuplicateField(ctx context.Context, id int64) (int64, error) {
	src, err := s.GetField(ctx, id)
	if err != nil {
		return 0, err
	}
	base := src.Name + "_copy"
	if len(base) > 30 {
		base = src.Name[:30-len("_copy")] + "_copy"
	}
	in := fieldMetaToInput(*src)
	in.ID = 0
	in.Title = src.Title + "副本"
	if len([]rune(in.Title)) > 30 {
		in.Title = string([]rune(src.Title)[:28]) + "副本"
	}
	// 依次尝试 base, base2, base3...
	for i := 0; i < 50; i++ {
		name := base
		if i > 0 {
			suffix := "_" + itoa(i+1)
			name = strings.TrimSuffix(base, "_copy")
			if len(name)+len(suffix) > 30 {
				name = name[:30-len(suffix)]
			}
			name += suffix
		}
		if !ValidFieldName(name) {
			continue
		}
		in.Name = name
		exists, err := s.SchemaColumnExists(ctx, mustSourceTable(ctx, s, src.Source, src.SourceID), name)
		if err != nil {
			return 0, err
		}
		if exists {
			continue
		}
		id, err := s.AddField(ctx, in)
		if err == nil {
			return id, nil
		}
		if !strings.Contains(err.Error(), "已存在") {
			return 0, err
		}
	}
	return 0, errs.NewError("cms.invalid", "无法生成可用的字段名称")
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}

func mustSourceTable(ctx context.Context, s *Service, source string, sourceID int64) string {
	t, err := s.SourceTable(ctx, source, sourceID)
	if err != nil {
		return ""
	}
	return t
}

// MultiUpdateFields 批量更新字段元数据（weigh/status/isorder/isfilter/iscontribute），不触发 DDL。
func (s *Service) MultiUpdateFields(ctx context.Context, ids []int64, fields map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择要更新的字段")
	}
	sets := make([]string, 0, 6)
	args := []any{ids}
	idx := 2
	if v, ok := fields["weigh"]; ok {
		sets = append(sets, `"weigh"=$`+itoa(idx))
		args = append(args, toInt64(v))
		idx++
	}
	if v, ok := fields["status"]; ok {
		st := strings.TrimSpace(toString(v))
		if st != "normal" && st != "hidden" {
			return errs.NewError("cms.invalid", "字段状态非法")
		}
		sets = append(sets, `"status"=$`+itoa(idx))
		args = append(args, st)
		idx++
	}
	for _, key := range []string{"isorder", "isfilter", "iscontribute"} {
		if v, ok := fields[key]; ok {
			sets = append(sets, QuoteIdent(key)+`=$`+itoa(idx))
			args = append(args, clamp01(toInt64(v)))
			idx++
		}
	}
	if len(sets) == 0 {
		return errs.NewError("cms.invalid", "没有可更新的字段")
	}
	sets = append(sets, `"updatetime"=$`+itoa(idx))
	args = append(args, nowUTC())
	if _, err := s.DB.Exec(ctx, `UPDATE "cms_fields" SET `+strings.Join(sets, ",")+` WHERE "id"=ANY($1::bigint[])`, args...); err != nil {
		return errs.Wrap(err, "internal_error", "批量更新字段失败")
	}
	return nil
}

// RuleList 返回字段校验规则清单（目前仅实现 required，避免暴露未生效规则）。
func (s *Service) RuleList() []map[string]string {
	return []map[string]string{
		{"name": "required", "title": "必填"},
	}
}

// FieldFormDescriptor 是前端表单渲染所需的字段描述（供 get_fields_html 返回）。
type FieldFormDescriptor struct {
	FieldMeta
	Options []map[string]string `json:"options,omitempty"`
}

// FormFields 返回指定来源的字段表单描述（含字典选项解析）。
func (s *Service) FormFields(ctx context.Context, source string, sourceID int64) ([]FieldFormDescriptor, error) {
	fields, err := s.ListFields(ctx, source, sourceID)
	if err != nil {
		return nil, err
	}
	out := make([]FieldFormDescriptor, 0, len(fields))
	for _, f := range fields {
		d := FieldFormDescriptor{FieldMeta: f}
		if f.Type == FieldTypeSelect || f.Type == FieldTypeSelects || f.Type == FieldTypeRadio || f.Type == FieldTypeCheckbox {
			d.Options = jsonOptions(f.Content)
		}
		out = append(out, d)
	}
	return out, nil
}

// jsonOptions 解析字段 content 字典：支持对象 {value:label} 与数组 ["a","b"]。
func jsonOptions(raw string) []map[string]string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	var obj map[string]string
	if err := json.Unmarshal([]byte(trimmed), &obj); err == nil {
		out := make([]map[string]string, 0, len(obj))
		for k, v := range obj {
			out = append(out, map[string]string{"value": k, "title": v})
		}
		return out
	}
	var arr []string
	if err := json.Unmarshal([]byte(trimmed), &arr); err == nil {
		out := make([]map[string]string, 0, len(arr))
		for _, v := range arr {
			out = append(out, map[string]string{"value": v, "title": v})
		}
		return out
	}
	return nil
}
