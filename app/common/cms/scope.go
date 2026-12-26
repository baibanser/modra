package cms

import (
	"context"
	"sort"

	"github.com/baibanser/risego/v2/errs"
)

// LoadChannelScope 计算当前管理员的栏目授权范围。
//   - 超级管理员或 channelallocate 关闭：全部栏目；
//   - 开启且非超管：读取 cms_channel_admin 授权栏目，并追加上级栏目用于树展开（ViewIDs）；
//     Allowed 仅包含被授权栏目本身（写操作范围）。
func (s *Service) LoadChannelScope(ctx context.Context, actor Actor) (*Scope, error) {
	if actor.Super {
		return &Scope{All: true, AdminID: actor.AdminID, Super: actor.Super}, nil
	}
	allocated, err := s.ConfigBoolErr(ctx, "channelallocate")
	if err != nil {
		// fail-closed：读取配置失败时按授权开启处理，禁止放开全部栏目。
		allocated = true
	}
	if !allocated {
		return &Scope{All: true, AdminID: actor.AdminID, Super: actor.Super}, nil
	}
	sc := &Scope{AdminID: actor.AdminID, Super: actor.Super, Allowed: map[int64]bool{}, ViewIDs: map[int64]bool{}}
	if s.DB == nil {
		return sc, nil
	}
	// 全部栏目父子关系。
	parent := map[int64]int64{}
	rows, err := s.DB.Query(ctx, `SELECT "id","parent_id" FROM "cms_channel"`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询栏目失败")
	}
	for rows.Next() {
		var id, pid int64
		if err := rows.Scan(&id, &pid); err != nil {
			rows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取栏目失败")
		}
		parent[id] = pid
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取栏目失败")
	}

	authRows, err := s.DB.Query(ctx, `SELECT "channel_id" FROM "cms_channel_admin" WHERE "admin_id"=$1 ORDER BY "channel_id"`, actor.AdminID)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询栏目授权失败")
	}
	defer authRows.Close()
	for authRows.Next() {
		var cid int64
		if err := authRows.Scan(&cid); err != nil {
			return nil, errs.Wrap(err, "internal_error", "读取栏目授权失败")
		}
		if _, exists := parent[cid]; !exists {
			continue
		}
		if !sc.Allowed[cid] {
			sc.Allowed[cid] = true
			sc.Ordered = append(sc.Ordered, cid)
		}
	}
	if err := authRows.Err(); err != nil {
		return nil, errs.Wrap(err, "internal_error", "读取栏目授权失败")
	}
	sort.Slice(sc.Ordered, func(i, j int) bool { return sc.Ordered[i] < sc.Ordered[j] })
	// 祖先用于树展示。
	for id := range sc.Allowed {
		sc.ViewIDs[id] = true
		cur := id
		for i := 0; i < 64; i++ {
			pid, ok := parent[cur]
			if !ok || pid <= 0 {
				break
			}
			sc.ViewIDs[pid] = true
			cur = pid
		}
	}
	return sc, nil
}

// RequireChannel 校验栏目是否在可操作范围内。
func (s *Service) RequireChannel(sc *Scope, channelID int64) error {
	if sc == nil {
		return errs.NewError("cms.forbidden", "你没有权限操作该栏目")
	}
	if sc.All {
		return nil
	}
	if channelID <= 0 || !sc.Can(channelID) {
		return errs.NewError("cms.forbidden", "你没有权限操作该栏目")
	}
	return nil
}
