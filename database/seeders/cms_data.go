package seeders

import (
	"context"
	"time"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// 默认示例模型与栏目（保证首次进入即可发布内容）。
const (
	DefaultCMSModelID    int64 = 1
	DefaultCMSModelName        = "新闻"
	DefaultCMSModelTable       = "news"
	DefaultCMSModelPhys        = "cms_m_news"
	DefaultCMSChannelID  int64 = 1
	DefaultCMSChannelNme       = "新闻"
)

// seedCMS 写入 CMS 默认配置、默认模型（含物理表）与默认栏目（幂等）。
func seedCMS(ctx context.Context, tx *database.Tx, now time.Time, res *Result) error {
	// 1) 默认配置（裁剪后）
	for _, d := range cms.ConfigDefs {
		jb, err := cms.ConfigDefaultJSONB(d)
		if err != nil {
			return errs.Wrap(err, "internal_error", "序列化 CMS 配置默认值失败")
		}
		r, err := tx.Exec(ctx, `INSERT INTO "cms_config" ("key","value","updated_at") VALUES ($1,$2::jsonb,$3)
			ON CONFLICT ("key") DO NOTHING`, d.Name, jb, now)
		if err != nil {
			return errs.Wrap(err, "internal_error", "写入 CMS 默认配置失败")
		}
		res.CMSConfigs += r.RowsAffected()
	}

	// 2) 默认模型元数据
	r, err := tx.Exec(ctx, `INSERT INTO "cms_model" ("id","name","table","fields","channeltpl","listtpl","showtpl","createtime","updatetime","setting")
		VALUES ($1,$2,$3,'','channel_news','list_news','show_news',$4,$4,'{}'::jsonb)
		ON CONFLICT DO NOTHING`, DefaultCMSModelID, DefaultCMSModelName, DefaultCMSModelTable, now)
	if err != nil {
		return errs.Wrap(err, "internal_error", "写入默认模型失败")
	}
	res.CMSModels += r.RowsAffected()

	// 3) 默认模型物理表（与 SchemaService 约定一致：id BIGINT PRIMARY KEY + content TEXT）
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS "`+DefaultCMSModelPhys+`" (
		"id" BIGINT PRIMARY KEY,
		"content" TEXT NOT NULL DEFAULT ''
	)`); err != nil {
		return errs.Wrap(err, "internal_error", "创建默认模型物理表失败")
	}

	// 4) 默认栏目
	r, err = tx.Exec(ctx, `INSERT INTO "cms_channel"
		("id","type","model_id","parent_id","name","image","flag","seotitle","keywords","description","diyname",
		 "outlink","linktype","linkid","items","weigh","channeltpl","listtpl","showtpl","pagesize","vip","listtype",
		 "iscontribute","isnav","isnewtab","createtime","updatetime","status")
		VALUES ($1,'list',$2,0,$3,'','','','','','news','','',0,0,10,'channel_news','list_news','show_news',10,0,0,0,1,0,$4,$4,'normal')
		ON CONFLICT DO NOTHING`, DefaultCMSChannelID, DefaultCMSModelID, DefaultCMSChannelNme, now)
	if err != nil {
		return errs.Wrap(err, "internal_error", "写入默认栏目失败")
	}
	res.CMSChannels += r.RowsAffected()
	return nil
}
