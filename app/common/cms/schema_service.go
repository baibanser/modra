package cms

import (
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

const (
	ddlLockKey     int64 = 736728199
	modelTablePref       = "cms_m_"
	ddlLockTimeout       = "5s"
	ddlStmtTimeout       = "30s"
)

var (
	fieldNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,29}$`)
	modelNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,19}$`)
	numericRe   = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)
)

// reservedFields 禁止作为字段名的标识符（排除主表固定列与框架查询参数名）。
var reservedFields = map[string]bool{
	"id": true, "content": true, "url": true, "orderby": true, "orderway": true,
	"filter": true, "q": true, "multiple": true, "page": true, "limit": true,
	"offset": true, "sort": true, "order": true, "search": true, "op": true,
}

// reservedModels 禁止用作模型逻辑表名的系统/保留名。
var reservedModels = map[string]bool{
	"admin": true, "admin_log": true, "area": true, "attachment": true,
	"auth_group": true, "auth_group_access": true, "auth_rule": true,
	"category": true, "config": true, "users": true, "user_group": true,
	"user_money_log": true, "user_rule": true, "user_score_log": true,
	"cms_config": true, "rise_migrations": true, "storage": true,
}

// ValidFieldName 校验字段名（强制小写、字母开头、排除保留字）。
func ValidFieldName(name string) bool {
	return fieldNameRe.MatchString(name) && !reservedFields[name]
}

// ValidModelTable 校验模型逻辑表名。
func ValidModelTable(name string) bool {
	if !modelNameRe.MatchString(name) || reservedModels[name] {
		return false
	}
	return !strings.HasPrefix(name, "cms_")
}

// QuoteIdent 将已校验的标识符加上双引号。
func QuoteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// ModelTableName 返回模型物理表名（强制 cms_m_ 前缀）。
func ModelTableName(logical string) string { return modelTablePref + logical }

// sqlLiteral 把字符串转成单引号字面量（用于 DDL 默认值）。
func sqlLiteral(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

// lockDDL 在事务内获取固定 advisory lock 并设置 DDL 锁/语句超时。
// 必须在任何元数据检查之前调用，避免并发 DDL 基于过期元数据生成语句。
func lockDDL(ctx context.Context, tx *database.Tx) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock($1)`, ddlLockKey); err != nil {
		return dberr.Wrap(err, "获取 DDL 锁失败")
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('lock_timeout',$1,true), set_config('statement_timeout',$2,true)`,
		ddlLockTimeout, ddlStmtTimeout); err != nil {
		return dberr.Wrap(err, "设置 DDL 超时失败")
	}
	return nil
}

// execDDL 在事务内执行动态 DDL，并在完成后恢复事务级超时设置。
func execDDL(ctx context.Context, tx *database.Tx, stmts ...string) error {
	var origStmt, origLock string
	rows, err := tx.Query(ctx, `SELECT current_setting('statement_timeout'), current_setting('lock_timeout')`)
	if err != nil {
		return dberr.Wrap(err, "读取语句超时失败")
	}
	if rows.Next() {
		if err := rows.Scan(&origStmt, &origLock); err != nil {
			rows.Close()
			return dberr.Wrap(err, "读取语句超时失败")
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return dberr.Wrap(err, "读取语句超时失败")
	}
	if err := lockDDL(ctx, tx); err != nil {
		return err
	}
	for _, stmt := range stmts {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			return dberr.Wrap(err, "执行表结构变更失败")
		}
	}
	if _, err := tx.Exec(ctx, `SELECT set_config('statement_timeout',$1,true), set_config('lock_timeout',$2,true)`,
		origStmt, origLock); err != nil {
		return dberr.Wrap(err, "恢复语句超时失败")
	}
	return nil
}

// FieldColumnType 计算字段对应的 PostgreSQL 列类型。
func FieldColumnType(in FieldSaveInput) (string, error) {
	switch in.Type {
	case FieldTypeString, FieldTypeSelect, FieldTypeSelects, FieldTypeRadio, FieldTypeCheckbox,
		FieldTypeImage, FieldTypeImages, FieldTypeFile, FieldTypeFiles, FieldTypeSelectPage:
		n := in.Length
		if n <= 0 {
			switch in.Type {
			case FieldTypeImage, FieldTypeImages, FieldTypeFile, FieldTypeFiles:
				n = 1500
			default:
				n = 255
			}
		}
		if n > 4000 {
			return "", errs.NewError("cms.invalid", "字段长度不能超过 4000")
		}
		return fmt.Sprintf("varchar(%d)", n), nil
	case FieldTypeText, FieldTypeEditor, FieldTypeArray:
		return "text", nil
	case FieldTypeNumber:
		if in.Decimals < 0 || in.Decimals > 6 {
			return "", errs.NewError("cms.invalid", "小数位需在 0-6 之间")
		}
		if in.Decimals > 0 {
			return fmt.Sprintf("numeric(18,%d)", in.Decimals), nil
		}
		return "integer", nil
	case FieldTypeDate:
		return "date", nil
	case FieldTypeDatetime:
		return "timestamptz", nil
	case FieldTypeTime:
		return "time", nil
	default:
		return "", errs.NewError("cms.invalid", "不支持的字段类型："+in.Type)
	}
}

// defaultLiteral 校验并生成字段默认值字面量；返回空字符串表示不设置 DEFAULT。
func defaultLiteral(in FieldSaveInput) (string, error) {
	v := strings.TrimSpace(in.DefaultValue)
	if v == "" {
		return "", nil
	}
	colType, err := FieldColumnType(in)
	if err != nil {
		return "", err
	}
	switch in.Type {
	case FieldTypeNumber:
		if !numericRe.MatchString(v) {
			return "", errs.NewError("cms.invalid", "默认值必须为数字")
		}
		if colType == "integer" {
			if _, err := strconv.ParseInt(v, 10, 32); err != nil {
				return "", errs.NewError("cms.invalid", "默认值超出整数范围")
			}
		} else {
			parts := strings.SplitN(v, ".", 2)
			decimals := 0
			if len(parts) == 2 {
				decimals = len(parts[1])
			}
			targetDecimals := 0
			if _, raw, ok := strings.Cut(colType, ","); ok {
				targetDecimals, _ = strconv.Atoi(strings.TrimSuffix(raw, ")"))
			}
			if decimals > targetDecimals {
				return "", errs.NewError("cms.invalid", "默认值小数位超出字段设置")
			}
			if len(parts[0]) > 18-targetDecimals {
				return "", errs.NewError("cms.invalid", "默认值超出字段范围")
			}
		}
		return v, nil
	case FieldTypeDate:
		if _, err := time.Parse("2006-01-02", v); err != nil {
			return "", errs.NewError("cms.invalid", "默认值必须为日期（YYYY-MM-DD）")
		}
		return sqlLiteral(v), nil
	case FieldTypeTime:
		if _, err := time.Parse("15:04:05", v); err != nil {
			if _, err2 := time.Parse("15:04", v); err2 != nil {
				return "", errs.NewError("cms.invalid", "默认值必须为时间（HH:MM:SS）")
			}
		}
		return sqlLiteral(v), nil
	case FieldTypeDatetime:
		t, err := parseInputTime(v)
		if err != nil {
			return "", errs.NewError("cms.invalid", "默认值必须为日期时间")
		}
		return sqlLiteral(t.In(cmsLoc).Format(dateTimeLayout)), nil
	default:
		maxLen := 100
		if strings.HasPrefix(colType, "varchar(") {
			if n, err := parseLen(strings.TrimSuffix(strings.TrimPrefix(colType, "varchar("), ")")); err == nil && int(n) < maxLen {
				maxLen = int(n)
			}
		}
		if len([]rune(v)) > maxLen {
			return "", errs.NewError("cms.invalid", "默认值长度超出字段设置")
		}
		return sqlLiteral(v), nil
	}
}

// queryRunner 抽象 DB 与 Tx，便于事务内复用同一连接完成元数据检查。
type queryRunner interface {
	Query(context.Context, string, ...any) (database.Rows, error)
}

// SourceTable 返回字段来源对应的物理表名（必须在事务/查询中解析模型表）。
func (s *Service) SourceTable(ctx context.Context, source string, sourceID int64) (string, error) {
	return s.SourceTableWith(ctx, s.DB, source, sourceID)
}

// SourceTableWith 使用指定的查询器（DB 或 Tx）解析字段来源物理表。
func (s *Service) SourceTableWith(ctx context.Context, q queryRunner, source string, sourceID int64) (string, error) {
	switch source {
	case SourceModel:
		var logical string
		rows, err := q.Query(ctx, `SELECT COALESCE("table",'') FROM "cms_model" WHERE "id"=$1`, sourceID)
		if err != nil {
			return "", dberr.Wrap(err, "查询模型失败")
		}
		defer rows.Close()
		if !rows.Next() {
			if err := rows.Err(); err != nil {
				return "", dberr.Wrap(err, "查询模型失败")
			}
			return "", errs.NewError("cms.not_found", "模型不存在")
		}
		if err := rows.Scan(&logical); err != nil {
			return "", dberr.Wrap(err, "读取模型失败")
		}
		if err := rows.Err(); err != nil {
			return "", dberr.Wrap(err, "读取模型失败")
		}
		if !ValidModelTable(logical) {
			return "", errs.NewError("cms.invalid", "模型表名非法")
		}
		return ModelTableName(logical), nil
	case SourceArchives:
		return "cms_archives", nil
	case SourceChannel:
		return "cms_channel", nil
	case SourcePage:
		return "cms_page", nil
	case SourceSpecial:
		return "cms_special", nil
	case SourceBlock:
		return "cms_block", nil
	default:
		return "", errs.NewError("cms.invalid", "不支持的字段来源："+source)
	}
}

// columnInfo 描述物理列元数据。
type columnInfo struct {
	DataType     string
	Column       string
	CharMax      int64
	HasChar      bool
	NumPrecision int64
	NumScale     int64
}

func queryColumn(ctx context.Context, q queryRunner, table, column string) (*columnInfo, error) {
	rows, err := q.Query(ctx, `SELECT data_type, COALESCE(character_maximum_length,0),
		COALESCE(numeric_precision,0), COALESCE(numeric_scale,0)
		FROM information_schema.columns
		WHERE table_schema=current_schema() AND table_name=$1 AND column_name=$2`, table, column)
	if err != nil {
		return nil, dberr.Wrap(err, "查询表字段失败")
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, dberr.Wrap(err, "查询表字段失败")
		}
		return nil, nil
	}
	var dt string
	var maxLen, precision, scale int64
	if err := rows.Scan(&dt, &maxLen, &precision, &scale); err != nil {
		return nil, dberr.Wrap(err, "读取表字段失败")
	}
	info := &columnInfo{DataType: dt, Column: column, CharMax: maxLen, HasChar: maxLen > 0,
		NumPrecision: precision, NumScale: scale}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return info, nil
}

// columnFamily 把 PG 数据类型归为粗粒度族，用于限制不安全的类型变更。
func columnFamily(dataType string) string {
	switch dataType {
	case "character varying", "character", "text", "USER-DEFINED":
		return "text"
	case "smallint", "integer", "bigint", "numeric":
		return "number"
	case "date":
		return "date"
	case "timestamp with time zone", "timestamp without time zone":
		return "datetime"
	case "time without time zone", "time with time zone":
		return "time"
	default:
		return dataType
	}
}

// canConvert 判断是否允许在已有数据上做类型转换（保守策略，避免静默精度损失）。
func canConvert(info *columnInfo, newType string) bool {
	oldType := info.DataType
	oldFamily := columnFamily(oldType)
	newBase := strings.ToLower(strings.SplitN(newType, "(", 2)[0])
	newFamily := columnFamily(map[string]string{
		"varchar": "character varying", "text": "text", "integer": "integer",
		"numeric": "numeric", "date": "date", "timestamptz": "timestamp with time zone",
		"time": "time",
	}[newBase])
	if oldFamily != newFamily {
		return false
	}
	// text 族只允许 varchar→varchar（不缩容）或 varchar→text（text→varchar 可能截断）。
	if oldFamily == "text" {
		if oldType == "text" && newBase != "text" {
			return false
		}
		if oldType == "character varying" && newBase == "varchar" && info.HasChar {
			targetLen, err := parseLen(strings.TrimSuffix(strings.TrimPrefix(newType, "varchar("), ")"))
			if err != nil || targetLen < info.CharMax {
				return false
			}
		}
	}
	// numeric 不允许转 integer（小数会被舍入）；numeric 仅允许精度与小数位不减小。
	if oldFamily == "number" {
		if oldType == "numeric" && newBase == "integer" {
			return false
		}
		if oldType == "numeric" && newBase == "numeric" {
			target, ok := parseNumericSpec(newType)
			if !ok || (info.NumPrecision > 0 && (target[0] < info.NumPrecision || target[1] < info.NumScale)) {
				return false
			}
		}
	}
	return true
}

// parseNumericSpec 解析 numeric(p,s) 的精度与小数位。
func parseNumericSpec(colType string) ([2]int64, bool) {
	var out [2]int64
	start := strings.Index(colType, "(")
	end := strings.LastIndex(colType, ")")
	if start < 0 || end <= start {
		return out, false
	}
	parts := strings.Split(colType[start+1:end], ",")
	if len(parts) != 2 {
		return out, false
	}
	p, err1 := parseLen(strings.TrimSpace(parts[0]))
	s, err2 := parseLen(strings.TrimSpace(parts[1]))
	if err1 != nil || err2 != nil {
		return out, false
	}
	return [2]int64{p, s}, true
}

// CreateModelTableTx 在事务内创建模型物理表（id + content）。
func (s *Service) CreateModelTableTx(ctx context.Context, tx *database.Tx, logical string) error {
	if !ValidModelTable(logical) {
		return errs.NewError("cms.invalid", "模型表名只支持小写字母、数字、下划线，且不能以 cms_ 开头")
	}
	if err := lockDDL(ctx, tx); err != nil {
		return err
	}
	exists, err := s.modelTableExistsWith(ctx, tx, ModelTableName(logical))
	if err != nil {
		return err
	}
	if exists {
		return errs.NewError("cms.invalid", "模型表已存在")
	}
	return execDDL(ctx, tx, `CREATE TABLE `+QuoteIdent(ModelTableName(logical))+` (
		"id" BIGINT PRIMARY KEY,
		"content" TEXT NOT NULL DEFAULT ''
	)`)
}

// DropModelTableTx 在事务内删除模型物理表（仅显式确认时调用）。
func (s *Service) DropModelTableTx(ctx context.Context, tx *database.Tx, logical string) error {
	if !ValidModelTable(logical) {
		return errs.NewError("cms.invalid", "模型表名非法")
	}
	if err := lockDDL(ctx, tx); err != nil {
		return err
	}
	return execDDL(ctx, tx, `DROP TABLE IF EXISTS `+QuoteIdent(ModelTableName(logical)))
}

// ModelPhysicalTable 返回模型逻辑表对应的物理表名（已校验）。
func (s *Service) ModelPhysicalTable(ctx context.Context, modelID int64) (string, error) {
	return s.SourceTableWith(ctx, s.DB, SourceModel, modelID)
}

func (s *Service) modelTableExists(ctx context.Context, physical string) (bool, error) {
	return s.modelTableExistsWith(ctx, s.DB, physical)
}

func (s *Service) modelTableExistsWith(ctx context.Context, q queryRunner, physical string) (bool, error) {
	rows, err := q.Query(ctx, `SELECT 1 FROM information_schema.tables WHERE table_schema=current_schema() AND table_name=$1`, physical)
	if err != nil {
		return false, dberr.Wrap(err, "查询数据表失败")
	}
	defer rows.Close()
	exists := rows.Next()
	return exists, rows.Err()
}

// AddFieldColumnTx 在事务内为字段添加物理列（含默认值）。
func (s *Service) AddFieldColumnTx(ctx context.Context, tx *database.Tx, table string, in FieldSaveInput) error {
	if !ValidFieldName(in.Name) {
		return errs.NewError("cms.invalid", "字段名称只支持小写字母、数字、下划线且不能以数字开头")
	}
	if err := lockDDL(ctx, tx); err != nil {
		return err
	}
	colType, err := FieldColumnType(in)
	if err != nil {
		return err
	}
	conflict, err := queryColumn(ctx, tx, table, in.Name)
	if err != nil {
		return err
	}
	if conflict != nil {
		return errs.NewError("cms.invalid", "字段名称已存在")
	}
	if in.Source == SourceModel {
		// 模型字段同时禁止与主表 cms_archives 列冲突（对齐原插件）。
		mainConflict, err := queryColumn(ctx, tx, "cms_archives", in.Name)
		if err != nil {
			return err
		}
		if mainConflict != nil {
			return errs.NewError("cms.invalid", "字段名称与主表字段冲突")
		}
	}
	def, err := defaultLiteral(in)
	if err != nil {
		return err
	}
	ddl := `ALTER TABLE ` + QuoteIdent(table) + ` ADD COLUMN ` + QuoteIdent(in.Name) + ` ` + colType
	if def != "" {
		ddl += ` DEFAULT ` + def
	}
	return execDDL(ctx, tx, ddl)
}

// ModifyFieldColumnTx 在事务内修改字段物理列（改名与改类型）。
func (s *Service) ModifyFieldColumnTx(ctx context.Context, tx *database.Tx, table string, oldName string, in FieldSaveInput) error {
	if !ValidFieldName(in.Name) {
		return errs.NewError("cms.invalid", "字段名称只支持小写字母、数字、下划线且不能以数字开头")
	}
	if err := lockDDL(ctx, tx); err != nil {
		return err
	}
	oldName = strings.TrimSpace(oldName)
	if oldName == "" {
		oldName = in.Name
	}
	info, err := queryColumn(ctx, tx, table, oldName)
	if err != nil {
		return err
	}
	if info == nil {
		return errs.NewError("cms.not_found", "物理列不存在")
	}
	colType, err := FieldColumnType(in)
	if err != nil {
		return err
	}
	def, err := defaultLiteral(in)
	if err != nil {
		return err
	}
	stmts := make([]string, 0, 3)
	if oldName != in.Name {
		newConflict, err := queryColumn(ctx, tx, table, in.Name)
		if err != nil {
			return err
		}
		if newConflict != nil {
			return errs.NewError("cms.invalid", "字段名称已存在")
		}
		if in.Source == SourceModel {
			mainConflict, err := queryColumn(ctx, tx, "cms_archives", in.Name)
			if err != nil {
				return err
			}
			if mainConflict != nil {
				return errs.NewError("cms.invalid", "字段名称与主表字段冲突")
			}
		}
		stmts = append(stmts, `ALTER TABLE `+QuoteIdent(table)+` RENAME COLUMN `+QuoteIdent(oldName)+` TO `+QuoteIdent(in.Name))
	}
	if !sameColumnType(info, colType) {
		if !canConvert(info, colType) {
			return errs.NewError("cms.invalid", "不支持的类型转换（仅允许文本扩容、文本转 text 等安全变更），请先清空数据或新建字段")
		}
		newBase := strings.ToLower(strings.SplitN(colType, "(", 2)[0])
		if info.DataType == "character varying" && newBase == "varchar" && info.HasChar {
			// varchar 只允许扩容，禁止缩容截断数据。
			var targetLen int64
			if lenPart := strings.TrimSuffix(strings.TrimPrefix(colType, "varchar("), ")"); lenPart != "" {
				targetLen, _ = parseLen(lenPart)
			}
			if targetLen > 0 && targetLen < info.CharMax {
				return errs.NewError("cms.invalid", "字段长度不能小于当前长度")
			}
		}
		stmts = append(stmts, `ALTER TABLE `+QuoteIdent(table)+` ALTER COLUMN `+QuoteIdent(in.Name)+` TYPE `+colType)
	}
	if def != "" {
		stmts = append(stmts, `ALTER TABLE `+QuoteIdent(table)+` ALTER COLUMN `+QuoteIdent(in.Name)+` SET DEFAULT `+def)
	} else {
		stmts = append(stmts, `ALTER TABLE `+QuoteIdent(table)+` ALTER COLUMN `+QuoteIdent(in.Name)+` DROP DEFAULT`)
	}
	return execDDL(ctx, tx, stmts...)
}

func parseLen(s string) (int64, error) {
	var n int64
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0, errs.NewError("cms.invalid", "字段长度非法")
		}
		n = n*10 + int64(r-'0')
	}
	return n, nil
}

// sameColumnType 比较物理列类型及长度/精度，避免改长度或小数位时静默跳过 ALTER。
func sameColumnType(info *columnInfo, colType string) bool {
	if info == nil {
		return false
	}
	base := strings.ToLower(strings.SplitN(colType, "(", 2)[0])
	switch base {
	case "varchar":
		if info.DataType != "character varying" || !info.HasChar {
			return false
		}
		n, err := parseLen(strings.TrimSuffix(strings.TrimPrefix(colType, "varchar("), ")"))
		return err == nil && n == info.CharMax
	case "text":
		return info.DataType == "text"
	case "integer":
		return info.DataType == "integer"
	case "numeric":
		if info.DataType != "numeric" {
			return false
		}
		spec, ok := parseNumericSpec(colType)
		return ok && spec[0] == info.NumPrecision && spec[1] == info.NumScale
	case "date":
		return info.DataType == "date"
	case "timestamptz":
		return info.DataType == "timestamp with time zone"
	case "time":
		return info.DataType == "time without time zone"
	default:
		return false
	}
}

// DropFieldColumnTx 在事务内删除字段物理列。
func (s *Service) DropFieldColumnTx(ctx context.Context, tx *database.Tx, table, name string) error {
	if !ValidFieldName(name) {
		return errs.NewError("cms.invalid", "字段名称非法")
	}
	if err := lockDDL(ctx, tx); err != nil {
		return err
	}
	info, err := queryColumn(ctx, tx, table, name)
	if err != nil {
		return err
	}
	if info == nil {
		return nil
	}
	return execDDL(ctx, tx, `ALTER TABLE `+QuoteIdent(table)+` DROP COLUMN `+QuoteIdent(name))
}

// SchemaColumnExists 查询物理列是否存在（供 schema 检查使用）。
func (s *Service) SchemaColumnExists(ctx context.Context, table, column string) (bool, error) {
	info, err := queryColumn(ctx, s.DB, table, column)
	if err != nil {
		return false, err
	}
	return info != nil, nil
}
