package cms

import (
	"context"
	"sync"
	"time"

	"github.com/baibanser/modra/app/common/dberr"
	"github.com/baibanser/risego/v2/cache"
	"github.com/baibanser/risego/v2/database"
)

const (
	publicChannelCacheKey = "cms:public:channels"
	publicChannelCacheTTL = 60 * time.Second
)

// publicRequestMemo 是单次公开请求内的读缓存：同一请求多次调用 PublicSiteInfo /
// PublicChannelTree / PublicArchives 等只触发一次配置/栏目/单页读取。
type publicRequestMemo struct {
	mu sync.Mutex

	configDone bool
	config     map[string]string
	configErr  error

	channelsDone bool
	channels     *publicChannelState
	channelsErr  error
}

type publicRequestMemoKey struct{}

// WithPublicRequestCache 为一次公开页面/API 请求注入请求级读缓存上下文。
// 已注入时幂等返回原 ctx。
func WithPublicRequestCache(ctx context.Context) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Value(publicRequestMemoKey{}) != nil {
		return ctx
	}
	return context.WithValue(ctx, publicRequestMemoKey{}, &publicRequestMemo{})
}

func publicRequestMemoFrom(ctx context.Context) *publicRequestMemo {
	if ctx == nil {
		return nil
	}
	memo, _ := ctx.Value(publicRequestMemoKey{}).(*publicRequestMemo)
	return memo
}

// publicChannelSnapshot 是可缓存（JSON 编解码）的公开栏目快照：仅包含可见栏目与其绑定的单页。
type publicChannelSnapshot struct {
	Visible []Channel            `json:"visible"`
	Pages   map[int64]*FrontPage `json:"pages,omitempty"`
}

// fetchPublicChannelSnapshot 查询并筛选公开可见栏目，并批量预取绑定的单页内容（消除逐栏目 N+1）。
func (s *Service) fetchPublicChannelSnapshot(ctx context.Context) (publicChannelSnapshot, error) {
	all, err := s.ChannelFlat(ctx, nil)
	if err != nil {
		return publicChannelSnapshot{}, err
	}
	byID := make(map[int64]Channel, len(all))
	for _, ch := range all {
		byID[ch.ID] = ch
	}
	statusMemo := make(map[int64]bool, len(all))
	var chainVisible func(id int64, depth int) bool
	chainVisible = func(id int64, depth int) bool {
		if v, ok := statusMemo[id]; ok {
			return v
		}
		ch, ok := byID[id]
		if !ok {
			statusMemo[id] = false
			return false
		}
		okVis := ch.Status == "normal"
		// 父链任一节点隐藏/缺失均视为不可见；depth 上限防御异常数据成环。
		if okVis && ch.ParentID > 0 && ch.ParentID != id && depth < 64 {
			okVis = chainVisible(ch.ParentID, depth+1)
		} else if okVis && ch.ParentID > 0 && depth >= 64 {
			okVis = false
		}
		statusMemo[id] = okVis
		return okVis
	}
	snap := publicChannelSnapshot{Pages: map[int64]*FrontPage{}}
	pageIDs := make([]int64, 0)
	for _, ch := range all {
		if !chainVisible(ch.ID, 0) {
			continue
		}
		snap.Visible = append(snap.Visible, ch)
		if ch.Type == ChannelTypePage && ch.LinkID > 0 {
			pageIDs = append(pageIDs, ch.LinkID)
		}
	}
	if len(pageIDs) > 0 {
		rows, qerr := database.QueryAs[FrontPage](ctx, s.DB,
			frontPageSelectSQL+` AND "id" = ANY($1::bigint[])`, pageIDs)
		if qerr != nil {
			return publicChannelSnapshot{}, dberr.Wrap(qerr, "查询单页失败")
		}
		for i := range rows {
			pg := rows[i]
			pg.Content = SanitizeHTML(pg.Content)
			pg.Slug = PageSlug(pg.Diyname, pg.ID)
			pg.URL = PageURL(pg.Slug)
			snap.Pages[pg.ID] = &pg
		}
	}
	return snap, nil
}

// buildPublicChannelState 由栏目快照构建树与索引；每次返回独立节点，避免调用方互相污染。
func buildPublicChannelState(snap *publicChannelSnapshot) *publicChannelState {
	state := &publicChannelState{
		visible: snap.Visible,
		byID:    make(map[int64]Channel, len(snap.Visible)),
		nodes:   make(map[int64]*FrontChannel, len(snap.Visible)),
	}
	for _, ch := range snap.Visible {
		state.byID[ch.ID] = ch
		node := toFrontChannel(ch)
		if ch.Type == ChannelTypePage && ch.LinkID > 0 {
			if pg := snap.Pages[ch.LinkID]; pg != nil {
				cp := *pg
				node.Page = &cp
			}
		}
		state.nodes[ch.ID] = node
	}
	// 按权重顺序挂树。
	for _, ch := range state.visible {
		node := state.nodes[ch.ID]
		if ch.ParentID > 0 {
			if p, ok := state.nodes[ch.ParentID]; ok && p.ID != node.ID {
				p.Children = append(p.Children, node)
				continue
			}
		}
		state.tree = append(state.tree, node)
	}
	return state
}

func (s *Service) loadPublicChannelSnapshot(ctx context.Context) (publicChannelSnapshot, error) {
	if s.Cache == nil {
		return s.fetchPublicChannelSnapshot(ctx)
	}
	snap, err := cache.Remember(ctx, s.Cache, publicChannelCacheKey, publicChannelCacheTTL, s.fetchPublicChannelSnapshot)
	if err != nil {
		return publicChannelSnapshot{}, dberr.Wrap(err, "读取公开栏目失败")
	}
	return snap, nil
}

// InvalidatePublicChannelCache 清除公开栏目树缓存（栏目/单页/模型绑定变更后调用）。
func (s *Service) InvalidatePublicChannelCache(ctx context.Context) {
	if s.Cache == nil {
		return
	}
	_ = s.Cache.Delete(ctx, publicChannelCacheKey)
}
