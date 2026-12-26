package service

import (
	"context"
	"log/slog"
	"time"

	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

const cacheKeyConfig = "admin:config"

// ConfigService 读取系统配置表（供 init 输出站点配置），带缓存与失效。
type ConfigService struct {
	db     *database.DB
	cache  cache.Store
	logger *slog.Logger
}

// NewConfigService 构造配置服务。
func NewConfigService(db *database.DB, store cache.Store, logger *slog.Logger) *ConfigService {
	if logger == nil {
		logger = slog.Default()
	}
	return &ConfigService{db: db, cache: store, logger: logger}
}

// All 返回 name -> value 的配置映射（缓存 key admin:config）。
func (s *ConfigService) All(ctx context.Context) (map[string]string, error) {
	loader := func(ctx context.Context) (map[string]string, error) {
		rows, err := s.db.Query(ctx, `SELECT "name", COALESCE("value",'') FROM "config"`)
		if err != nil {
			return nil, errs.Wrap(err, "internal_error", "查询系统配置失败")
		}
		defer rows.Close()
		out := make(map[string]string, 24)
		for rows.Next() {
			var name, value string
			if err := rows.Scan(&name, &value); err != nil {
				return nil, errs.Wrap(err, "internal_error", "读取系统配置失败")
			}
			out[name] = value
		}
		return out, rows.Err()
	}
	if s.cache == nil {
		return loader(ctx)
	}
	return cache.Remember[map[string]string](ctx, s.cache, cacheKeyConfig, 5*time.Minute, loader)
}

// publicSiteKeys 是允许下发给前端（含未登录的 init 接口）的站点配置白名单。
// 对齐 FastAdmin Backend.php 的 site 字段（name/indexurl/cdnurl/version/timezone/languages），
// 并补充本项目前端实际读取的 fixedpage/categorytype/attachmentcategory；不得包含 SMTP 密码等敏感项。
var publicSiteKeys = []string{
	"name", "beian", "cdnurl", "version", "timezone", "languages",
	"fixedpage", "categorytype", "attachmentcategory",
}

// PublicSite 返回站点公开配置白名单；字典类配置仅翻译显示标签，便于前端直接展示中文分类。
func (s *ConfigService) PublicSite(ctx context.Context) (map[string]string, error) {
	all, err := s.All(ctx)
	if err != nil {
		return nil, err
	}
	return publicSiteFrom(all), nil
}

// publicSiteFrom 从全量配置中按白名单过滤，禁止任何未列入的配置（如 SMTP 密码、禁止 IP）外泄。
func publicSiteFrom(all map[string]string) map[string]string {
	out := make(map[string]string, len(publicSiteKeys))
	for _, k := range publicSiteKeys {
		v, ok := all[k]
		if !ok {
			continue
		}
		if dictConfigNames[k] {
			v = translateDictLabels(v)
		}
		out[k] = v
	}
	return out
}

// Invalidate 清除配置缓存。
func (s *ConfigService) Invalidate(ctx context.Context) {
	if s.cache == nil {
		return
	}
	if err := s.cache.Delete(ctx, cacheKeyConfig); err != nil {
		s.logger.Warn("清除配置缓存失败", "err", err)
	}
}
