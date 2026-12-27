package cms

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

const modelSelectSQL = `SELECT "id","name","table","fields","channeltpl","listtpl","showtpl",
	COALESCE(to_char("createtime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS createtime,
	COALESCE(to_char("updatetime" AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD HH24:MI:SS'),'') AS updatetime,
	COALESCE("setting"::text,'{}') AS setting FROM "cms_model"`

// ListModels 返回全部模型。
func (s *Service) ListModels(ctx context.Context) ([]Modelx, error) {
	rows, err := database.QueryAs[Modelx](ctx, s.DB, modelSelectSQL+` ORDER BY "id" ASC`)
	if err != nil {
		return nil, dberr.Wrap(err, "查询模型失败")
	}
	return rows, nil
}

// GetModel 按 ID 返回模型。
func (s *Service) GetModel(ctx context.Context, id int64) (*Modelx, error) {
	rows, err := database.QueryAs[Modelx](ctx, s.DB, modelSelectSQL+` WHERE "id"=$1`, id)
	if err != nil {
		return nil, dberr.Wrap(err, "查询模型失败")
	}
	if len(rows) == 0 {
		return nil, errs.NewError("cms.not_found", "模型不存在")
	}
	return &rows[0], nil
}

func (s *Service) modelTableExistsAny(ctx context.Context, logical string) (bool, error) {
	rows, err := s.DB.Query(ctx, `SELECT 1 FROM "cms_model" WHERE "table"=$1`, logical)
	if err != nil {
		return false, dberr.Wrap(err, "查询模型表失败")
	}
	defer rows.Close()
	exists := rows.Next()
	return exists, rows.Err()
}

// CreateModel 新增模型：写入元数据并在同一事务内创建物理表 cms_m_<table>。
func (s *Service) CreateModel(ctx context.Context, in ModelSaveInput) (int64, error) {
	name := strings.TrimSpace(in.Name)
	table := strings.TrimSpace(in.Table)
	if name == "" || len([]rune(name)) > 30 {
		return 0, errs.NewError("cms.invalid", "模型名称不能为空且不超过 30 字")
	}
	if !ValidModelTable(table) {
		return 0, errs.NewError("cms.invalid", "表名只支持小写字母、数字、下划线（不超过 20 字符），且不能以 cms_ 开头")
	}
	if exists, err := s.modelTableExistsAny(ctx, table); err != nil {
		return 0, err
	} else if exists {
		return 0, errs.NewError("cms.invalid", "已经存在相同表名的模型")
	}
	if ph, err := s.modelTableExists(ctx, ModelTableName(table)); err != nil {
		return 0, err
	} else if ph {
		return 0, errs.NewError("cms.invalid", "数据表已经存在")
	}
	now := nowUTC()
	var id int64
	err := s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		rows, err := tx.Query(ctx, `INSERT INTO "cms_model" ("name","table","fields","channeltpl","listtpl","showtpl","createtime","updatetime","setting")
			VALUES ($1,$2,'',$3,$4,$5,$6,$6,'{}'::jsonb) RETURNING "id"`,
			name, table, strings.TrimSpace(in.ChannelTpl), strings.TrimSpace(in.ListTpl), strings.TrimSpace(in.ShowTpl), now)
		if err != nil {
			return dberr.Wrap(err, "写入模型失败")
		}
		if rows.Next() {
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return dberr.Wrap(err, "读取模型 ID 失败")
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return dberr.Wrap(err, "写入模型失败")
		}
		return s.CreateModelTableTx(ctx, tx, table)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

// UpdateModel 编辑模型（table 不可修改）。
func (s *Service) UpdateModel(ctx context.Context, in ModelSaveInput) error {
	old, err := s.GetModel(ctx, in.ID)
	if err != nil {
		return err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > 30 {
		return errs.NewError("cms.invalid", "模型名称不能为空且不超过 30 字")
	}
	if t := strings.TrimSpace(in.Table); t != "" && t != old.Table {
		return errs.NewError("cms.invalid", "模型表名创建后不可修改")
	}
	_, err = s.DB.Exec(ctx, `UPDATE "cms_model" SET "name"=$2,"channeltpl"=$3,"listtpl"=$4,"showtpl"=$5,"updatetime"=$6 WHERE "id"=$1`,
		in.ID, name, strings.TrimSpace(in.ChannelTpl), strings.TrimSpace(in.ListTpl), strings.TrimSpace(in.ShowTpl), nowUTC())
	if err != nil {
		return dberr.Wrap(err, "更新模型失败")
	}
	return nil
}

// DeleteModel 删除模型：校验栏目/内容引用；默认保留物理表，dropPhysical 为真时删除物理表。
func (s *Service) DeleteModel(ctx context.Context, id int64, dropPhysical bool) error {
	return s.DeleteModels(ctx, []int64{id}, dropPhysical)
}

// DeleteModels 批量删除模型：全部校验与删除在单事务内完成，避免部分提交。
func (s *Service) DeleteModels(ctx context.Context, ids []int64, dropPhysical bool) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择模型")
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for _, id := range ids {
			if err := s.deleteModelTx(ctx, tx, id, dropPhysical); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *Service) deleteModelTx(ctx context.Context, tx *database.Tx, id int64, dropPhysical bool) error {
	rows, err := tx.Query(ctx, `SELECT "table" FROM "cms_model" WHERE "id"=$1 FOR UPDATE`, id)
	if err != nil {
		return dberr.Wrap(err, "查询模型失败")
	}
	if !rows.Next() {
		iterErr := rows.Err()
		rows.Close()
		if iterErr != nil {
			return dberr.Wrap(iterErr, "查询模型失败")
		}
		return errs.NewError("cms.not_found", "模型不存在")
	}
	var table string
	if err := rows.Scan(&table); err != nil {
		rows.Close()
		return dberr.Wrap(err, "读取模型失败")
	}
	iterErr := rows.Err()
	rows.Close()
	if iterErr != nil {
		return dberr.Wrap(iterErr, "读取模型失败")
	}
	channelCount, err := countTx(ctx, tx, `SELECT count(*)::bigint FROM "cms_channel" WHERE "model_id"=$1`, id)
	if err != nil {
		return dberr.Wrap(err, "校验模型栏目引用失败")
	}
	if channelCount > 0 {
		return errs.NewError("cms.invalid", "模型下存在栏目，无法删除")
	}
	archiveCount, err := countTx(ctx, tx, `SELECT count(*)::bigint FROM "cms_archives" WHERE "model_id"=$1`, id)
	if err != nil {
		return dberr.Wrap(err, "校验模型内容引用失败")
	}
	if archiveCount > 0 {
		return errs.NewError("cms.invalid", "模型下存在内容，无法删除")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM "cms_fields" WHERE "source"='model' AND "source_id"=$1`, id); err != nil {
		return dberr.Wrap(err, "删除模型字段失败")
	}
	if _, err := tx.Exec(ctx, `DELETE FROM "cms_model" WHERE "id"=$1`, id); err != nil {
		return dberr.Wrap(err, "删除模型失败")
	}
	if dropPhysical {
		return s.DropModelTableTx(ctx, tx, table)
	}
	return nil
}

func countTx(ctx context.Context, tx *database.Tx, sqlStr string, args ...any) (int64, error) {
	rows, err := tx.Query(ctx, sqlStr, args...)
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	var n int64
	if rows.Next() {
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
	}
	return n, rows.Err()
}

// MultiUpdateModels 批量更新模型模板字段（单事务）。
func (s *Service) MultiUpdateModels(ctx context.Context, ids []int64, params map[string]any) error {
	if len(ids) == 0 {
		return errs.NewError("cms.invalid", "请选择模型")
	}
	return s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		for _, id := range ids {
			rows, err := tx.Query(ctx, `SELECT "channeltpl","listtpl","showtpl" FROM "cms_model" WHERE "id"=$1 FOR UPDATE`, id)
			if err != nil {
				return dberr.Wrap(err, "查询模型失败")
			}
			if !rows.Next() {
				iterErr := rows.Err()
				rows.Close()
				if iterErr != nil {
					return dberr.Wrap(iterErr, "查询模型失败")
				}
				return errs.NewError("cms.not_found", "模型不存在")
			}
			var chTpl, listTpl, showTpl string
			if err := rows.Scan(&chTpl, &listTpl, &showTpl); err != nil {
				rows.Close()
				return dberr.Wrap(err, "读取模型失败")
			}
			iterErr := rows.Err()
			rows.Close()
			if iterErr != nil {
				return dberr.Wrap(iterErr, "读取模型失败")
			}
			if v, ok := params["channeltpl"]; ok {
				chTpl = strings.TrimSpace(toString(v))
			}
			if v, ok := params["listtpl"]; ok {
				listTpl = strings.TrimSpace(toString(v))
			}
			if v, ok := params["showtpl"]; ok {
				showTpl = strings.TrimSpace(toString(v))
			}
			if _, err := tx.Exec(ctx, `UPDATE "cms_model" SET "channeltpl"=$2,"listtpl"=$3,"showtpl"=$4,"updatetime"=$5 WHERE "id"=$1`,
				id, chTpl, listTpl, showTpl, nowUTC()); err != nil {
				return dberr.Wrap(err, "更新模型失败")
			}
		}
		return nil
	})
}

// DuplicateModel 复制模型：新建元数据与物理表，并复制字段元数据及物理列。
func (s *Service) DuplicateModel(ctx context.Context, sourceID int64, in ModelSaveInput) (int64, error) {
	src, err := s.GetModel(ctx, sourceID)
	if err != nil {
		return 0, err
	}
	table := strings.TrimSpace(in.Table)
	if table == "" {
		table = src.Table + "_copy"
		if len(table) > 20 {
			table = src.Table[:15] + "_copy"
		}
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = src.Name + "_copy"
	}
	if len([]rune(name)) > 30 {
		name = string([]rune(name)[:30])
	}
	if !ValidModelTable(table) {
		return 0, errs.NewError("cms.invalid", "表名只支持小写字母、数字、下划线（不超过 20 字符）")
	}
	if exists, err := s.modelTableExistsAny(ctx, table); err != nil {
		return 0, err
	} else if exists {
		return 0, errs.NewError("cms.invalid", "模型表名已经存在")
	}
	if ph, err := s.modelTableExists(ctx, ModelTableName(table)); err != nil {
		return 0, err
	} else if ph {
		return 0, errs.NewError("cms.invalid", "数据表已经存在")
	}
	now := nowUTC()
	var newID int64
	err = s.DB.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		rows, err := tx.Query(ctx, `INSERT INTO "cms_model" ("name","table","fields","channeltpl","listtpl","showtpl","createtime","updatetime","setting")
			VALUES ($1,$2,'',$3,$4,$5,$6,$6,$7::jsonb) RETURNING "id"`,
			name, table, src.ChannelTpl, src.ListTpl, src.ShowTpl, now, src.Setting)
		if err != nil {
			return dberr.Wrap(err, "复制模型失败")
		}
		if rows.Next() {
			if err := rows.Scan(&newID); err != nil {
				rows.Close()
				return dberr.Wrap(err, "读取模型 ID 失败")
			}
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return dberr.Wrap(err, "复制模型失败")
		}
		if err := s.CreateModelTableTx(ctx, tx, table); err != nil {
			return err
		}
		// 复制字段元数据并补建物理列。
		fields, err := s.listFieldsTx(ctx, tx, SourceModel, sourceID)
		if err != nil {
			return err
		}
		newPhys := ModelTableName(table)
		for _, f := range fields {
			in := fieldMetaToInput(f)
			if err := s.AddFieldColumnTx(ctx, tx, newPhys, in); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO "cms_fields" ("source","source_id","name","type","title","content","filterlist",
				"defaultvalue","rule","msg","ok","tip","decimals","length","minimum","maximum","extend","setting","favisible","weigh",
				"createtime","updatetime","isorder","iscontribute","isfilter","ispublic","status")
				VALUES ('model',$1,$2,$3,$4,$5::jsonb,$6::jsonb,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17::jsonb,$18::jsonb,$19,$20,$20,$21,$22,$23,$24,$25)`,
				newID, f.Name, f.Type, f.Title, f.Content, f.FilterList, f.DefaultValue, f.Rule, f.Msg, f.Ok, f.Tip,
				f.Decimals, f.Length, f.Minimum, f.Maximum, f.Extend, f.Setting, f.FaVisible, f.Weigh, now,
				f.IsOrder, f.IsContribute, f.IsFilter, f.IsPublic, f.Status); err != nil {
				return dberr.Wrap(err, "复制字段失败")
			}
		}
		return s.refreshModelFieldsTx(ctx, tx, newID)
	})
	if err != nil {
		return 0, err
	}
	return newID, nil
}

// modelSettingJSON 返回默认模型 setting。
func modelSettingJSON() string {
	b, _ := json.Marshal(map[string]any{"contributefields": []string{}, "publishfields": []string{}})
	return string(b)
}
