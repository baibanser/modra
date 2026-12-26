// Package seeders 提供后台初始化种子数据（幂等写入，ON CONFLICT DO NOTHING + setval 校正序列）。
// 数据来源：docs/02-数据库字典.md §6 与 FastAdmin 1.6.11 安装 SQL（剔除插件节点）。
package seeders

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"math/big"
	"time"

	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// GroupSeed 角色组种子。
type GroupSeed struct {
	ID     int64
	PID    int64
	Name   string
	Rules  string
	Status string
}

// GroupSeeds 5 个角色组（rules 已剔除插件节点 ID）。
var GroupSeeds = []GroupSeed{
	{1, 0, "Admin group", "*", "normal"},
	{2, 1, "Second group", "13,14,16,15,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34,40,41,42,43,44,45,46,47,48,49,50,1,9,10,11,7,6,8,2,5", "normal"},
	{3, 2, "Third group", "1,9,10,11,13,14,15,16,17,40,41,42,43,44,45,46,47,48,49,50,5", "normal"},
	{4, 1, "Second group 2", "1,13,14,15,16,17", "normal"},
	{5, 2, "Third group 2", "1,2,6,7,8,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31,32,33,34", "normal"},
}

// Result 汇总种子写入结果（RowsAffected 统计本次真正插入的行数）。
type Result struct {
	Rules          int64
	Groups         int64
	GroupAccess    int64
	Configs        int64
	Categories     int64
	UserGroups     int64
	UserRules      int64
	Users          int64
	Attachments    int64
	CMSRules       int64
	CMSConfigs     int64
	CMSModels      int64
	CMSChannels    int64
	AdminCreated   bool
	GeneratedPlain string
}

// Options 种子执行选项。
type Options struct {
	// AdminPassword 初始管理员密码；为空时生成 16 位随机密码并在 Result.GeneratedPlain 返回一次。
	AdminPassword string
	// HashPassword 密码哈希函数（必须非空；由调用方注入生产/测试参数）。
	HashPassword func(plain string) (string, error)
	// Now 可选时间源（测试用）。
	Now func() time.Time
}

// Run 在单个事务内幂等写入全部种子数据。已存在的行不会被覆盖（管理员密码仅在不存在时生成）。
func Run(ctx context.Context, db *database.DB, opts Options) (Result, error) {
	var res Result
	if db == nil {
		return res, errs.NewError("invalid_argument", "seeders: 数据库未配置")
	}
	if opts.HashPassword == nil {
		return res, errs.NewError("invalid_argument", "seeders: 缺少密码哈希函数")
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn().UTC()

	err := db.Transaction(ctx, func(ctx context.Context, tx *database.Tx) error {
		exec := func(sql string, args ...any) (int64, error) {
			r, err := tx.Exec(ctx, sql, args...)
			if err != nil {
				return 0, err
			}
			return r.RowsAffected(), nil
		}

		for _, g := range GroupSeeds {
			n, err := exec(`INSERT INTO "auth_group" ("id","pid","name","rules","status","createtime","updatetime")
				VALUES ($1,$2,$3,$4,$5,$6,$6) ON CONFLICT DO NOTHING`,
				g.ID, g.PID, g.Name, g.Rules, g.Status, now)
			if err != nil {
				return errs.Wrap(err, "internal_error", "写入角色组种子失败")
			}
			res.Groups += n
		}

		n, err := exec(`INSERT INTO "auth_group_access" ("admin_id","group_id") VALUES (1,1) ON CONFLICT DO NOTHING`)
		if err != nil {
			return errs.Wrap(err, "internal_error", "写入管理员分组种子失败")
		}
		res.GroupAccess += n

		for _, r := range RuleSeeds {
			var menuType any
			if r.MenuType != nil {
				menuType = *r.MenuType
			}
			n, err := exec(`INSERT INTO "auth_rule"
				("id","type","pid","name","title","icon","url","condition","remark","ismenu","menutype","extend","py","pinyin","createtime","updatetime","weigh","status")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,to_timestamp($15),to_timestamp($16),$17,$18)
				ON CONFLICT DO NOTHING`,
				r.ID, r.Type, r.PID, r.Name, r.Title, r.Icon, r.URL, r.Condition, r.Remark, r.IsMenu, menuType,
				r.Extend, r.Py, r.Pinyin, r.CreateTime, r.UpdateTime, r.Weigh, r.Status)
			if err != nil {
				return errs.Wrap(err, "internal_error", "写入权限规则种子失败")
			}
			res.Rules += n
		}

		// CMS 一期权限节点（ID 从 87 起）。
		for _, r := range CmsRuleSeeds {
			var menuType any
			if r.MenuType != nil {
				menuType = *r.MenuType
			}
			n, err := exec(`INSERT INTO "auth_rule"
				("id","type","pid","name","title","icon","url","condition","remark","ismenu","menutype","extend","py","pinyin","createtime","updatetime","weigh","status")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,to_timestamp($15),to_timestamp($16),$17,$18)
				ON CONFLICT DO NOTHING`,
				r.ID, r.Type, r.PID, r.Name, r.Title, r.Icon, r.URL, r.Condition, r.Remark, r.IsMenu, menuType,
				r.Extend, r.Py, r.Pinyin, r.CreateTime, r.UpdateTime, r.Weigh, r.Status)
			if err != nil {
				return errs.Wrap(err, "internal_error", "写入 CMS 权限规则种子失败")
			}
			res.CMSRules += n
		}

		for _, c := range ConfigSeeds {
			n, err := exec(`INSERT INTO "config"
				("id","name","group_key","title","tip","type","visible","value","content","rule","extend","setting")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT DO NOTHING`,
				c.ID, c.Name, c.GroupKey, c.Title, c.Tip, c.Type, c.Visible, c.Value, c.Content, c.Rule, c.Extend, c.Setting)
			if err != nil {
				return errs.Wrap(err, "internal_error", "写入系统配置种子失败")
			}
			res.Configs += n
		}

		for _, c := range CategorySeeds {
			n, err := exec(`INSERT INTO "category"
				("id","pid","type","name","nickname","flag","image","keywords","description","diyname","createtime","updatetime","weigh","status")
				VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,to_timestamp($11),to_timestamp($12),$13,$14)
				ON CONFLICT DO NOTHING`,
				c.ID, c.PID, c.Type, c.Name, c.Nickname, c.Flag, c.Image, c.Keywords, c.Description, c.Diyname,
				c.CreateTime, c.UpdateTime, c.Weigh, c.Status)
			if err != nil {
				return errs.Wrap(err, "internal_error", "写入分类种子失败")
			}
			res.Categories += n
		}

		n, err = exec(`INSERT INTO "user_group" ("id","name","rules","status","createtime","updatetime")
			VALUES (1,'默认组','1,2,3,4,5,6,7,8,9,10,11,12','normal',$1,$1) ON CONFLICT DO NOTHING`, now)
		if err != nil {
			return errs.Wrap(err, "internal_error", "写入会员组种子失败")
		}
		res.UserGroups += n

		for _, r := range UserRuleSeeds {
			n, err := exec(`INSERT INTO "user_rule"
				("id","pid","name","title","remark","ismenu","createtime","updatetime","weigh","status")
				VALUES ($1,$2,$3,$4,$5,$6,to_timestamp($7),to_timestamp($8),$9,$10) ON CONFLICT DO NOTHING`,
				r.ID, r.PID, r.Name, r.Title, r.Remark, r.IsMenu, r.CreateTime, r.UpdateTime, r.Weigh, r.Status)
			if err != nil {
				return errs.Wrap(err, "internal_error", "写入会员规则种子失败")
			}
			res.UserRules += n
		}

		n, err = exec(`INSERT INTO "users"
			("id","group_id","username","nickname","email","mobile","birthday","status","createtime","jointime")
			VALUES (1,1,'admin','admin','admin@163.com','13000000000','2017-04-08','normal',$1,$1) ON CONFLICT DO NOTHING`, now)
		if err != nil {
			return errs.Wrap(err, "internal_error", "写入示例会员种子失败")
		}
		res.Users += n

		n, err = exec(`INSERT INTO "attachment"
			("id","category","admin_id","user_id","url","imagewidth","imageheight","imagetype","imageframes","filename","filesize","mimetype","extparam","createtime","updatetime","uploadtime","storage","sha1")
			VALUES (1,'',0,0,'/assets/img/qrcode.png',150,150,'png',0,'qrcode.png',21859,'image/png','',$1,$1,$1,'local','17163603d0263e4838b9387ff2cd4877e8b018f6')
			ON CONFLICT DO NOTHING`, now)
		if err != nil {
			return errs.Wrap(err, "internal_error", "写入示例附件种子失败")
		}
		res.Attachments += n

		// 初始管理员：仅当 admin 用户不存在时创建，已存在不覆盖密码。
		rows, err := tx.Query(ctx, `SELECT "id" FROM "admin" WHERE lower("username")='admin' LIMIT 1`)
		if err != nil {
			return errs.Wrap(err, "internal_error", "查询初始管理员失败")
		}
		exists := rows.Next()
		rows.Close()
		if !exists {
			plain := opts.AdminPassword
			if plain == "" {
				plain, err = randomPassword(16)
				if err != nil {
					return errs.Wrap(err, "internal_error", "生成初始管理员密码失败")
				}
				res.GeneratedPlain = plain
			}
			hash, err := opts.HashPassword(plain)
			if err != nil {
				return errs.Wrap(err, "internal_error", "生成初始管理员密码哈希失败")
			}
			n, err := exec(`INSERT INTO "admin"
				("id","username","nickname","password","avatar","email","status","createtime","updatetime")
				VALUES (1,'admin','Admin',$1,'/assets/img/avatar.png','admin@example.com','normal',$2,$2)
				ON CONFLICT DO NOTHING`, hash, now)
			if err != nil {
				return errs.Wrap(err, "internal_error", "写入初始管理员失败")
			}
			if n > 0 {
				res.AdminCreated = true
			}
		}

		// CMS 默认配置、默认模型（含物理表）与默认栏目
		if err := seedCMS(ctx, tx, now, &res); err != nil {
			return err
		}

		// 显式 ID 表统一校正序列，保证后续自增插入不冲突。
		for _, table := range []string{
			"admin", "auth_group", "auth_rule", "config", "category",
			"user_group", "user_rule", "users", "attachment",
			"cms_model", "cms_channel",
		} {
			if _, err := tx.Exec(ctx, fmt.Sprintf(
				`SELECT setval(pg_get_serial_sequence('%s','id'), COALESCE((SELECT MAX("id") FROM "%s"), 1), true)`, table, table)); err != nil {
				return errs.Wrap(err, "internal_error", "校正序列表 "+table+" 失败")
			}
		}
		return nil
	})
	if err != nil {
		return Result{}, err
	}
	return res, nil
}

func randomPassword(n int) (string, error) {
	const chars = "abcdefghijkmnpqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		if err != nil {
			return "", err
		}
		out[i] = chars[v.Int64()]
	}
	return string(out), nil
}

// MarshalIndent 便于命令/测试输出 JSON。
func MarshalIndent(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}
