package service

import (
	"context"

	"github.com/baibanser/modra/app/common/cms"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
)

// CMSService 封装 CMS 公开只读查询，供 /api/v1/cms/* 控制器使用。
type CMSService struct {
	front *cms.Service
}

// NewCMSService 构造 CMS 公开查询服务。
func NewCMSService(db *database.DB, store cache.Store) *CMSService {
	return &CMSService{front: cms.New(db, store)}
}

// Site 返回站点公开配置。
func (s *CMSService) Site(ctx context.Context) cms.PublicSite {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicSiteInfo(ctx)
}

// Channels 返回可见栏目树。
func (s *CMSService) Channels(ctx context.Context) ([]*cms.FrontChannel, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicChannelTree(ctx)
}

// Channel 按 diyname 或数字 id 返回可见栏目。
func (s *CMSService) Channel(ctx context.Context, slug string) (*cms.FrontChannel, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicChannelBySlug(ctx, slug)
}

// Archives 查询公开内容列表。
func (s *CMSService) Archives(ctx context.Context, q cms.FrontArchiveQuery) (*cms.FrontArchivePage, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicArchives(ctx, q)
}

// Archive 查询公开内容详情。
func (s *CMSService) Archive(ctx context.Context, id int64) (*cms.FrontArchiveDetail, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicArchive(ctx, id)
}

// Tags 查询公开标签列表。
func (s *CMSService) Tags(ctx context.Context, keyword string, limit int) ([]cms.FrontTag, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicTags(ctx, keyword, limit)
}

// Search 搜索内容并记录搜索词（日志失败不阻断查询）。
func (s *CMSService) Search(ctx context.Context, q cms.FrontArchiveQuery) (*cms.FrontArchivePage, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	kw := q.Keyword
	if kw != "" {
		_ = s.front.LogSearch(ctx, kw)
	}
	return s.front.PublicArchives(ctx, q)
}

// Pages 返回可见单页列表。
func (s *CMSService) Pages(ctx context.Context) ([]cms.FrontPageRef, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicPages(ctx)
}

// Page 按 diyname 或数字 id 返回可见单页。
func (s *CMSService) Page(ctx context.Context, slug string) (*cms.FrontPage, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicPageBySlug(ctx, slug)
}

// Specials 返回可见专题列表。
func (s *CMSService) Specials(ctx context.Context, limit int) ([]cms.FrontSpecial, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicSpecials(ctx, limit)
}

// Special 按 diyname 或数字 id 返回可见专题。
func (s *CMSService) Special(ctx context.Context, slug string) (*cms.FrontSpecial, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicSpecialBySlug(ctx, slug)
}

// Blocks 返回时间窗内可见区块。
func (s *CMSService) Blocks(ctx context.Context, blockType, name string, limit int) ([]cms.FrontBlock, error) {
	ctx = cms.WithPublicRequestCache(ctx)
	return s.front.PublicBlocks(ctx, blockType, name, limit)
}
