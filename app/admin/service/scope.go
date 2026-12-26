package service

import (
	"context"

	"github.com/baibanser/risego/v2/database"
	"github.com/baibanser/risego/v2/errs"
)

// Scope 描述当前管理员可管理的范围（角色组与管理员）。
// 超管可管理全部；非超管可管理自己所属组及其后代组，以及属于这些组的管理员。
type Scope struct {
	AdminID  int64
	Super    bool
	GroupIDs map[int64]bool
	AdminIDs map[int64]bool
}

// CanGroup 判断角色组是否在当前管理员管理范围内。
func (s *Scope) CanGroup(id int64) bool {
	if s == nil {
		return false
	}
	return s.Super || s.GroupIDs[id]
}

// CanAdmin 判断管理员是否在当前管理员管理范围内（包含自己）。
func (s *Scope) CanAdmin(id int64) bool {
	if s == nil {
		return false
	}
	return s.Super || s.AdminIDs[id] || id == s.AdminID
}

// LoadScope 查询当前管理员的可见范围。
func LoadScope(ctx context.Context, db *database.DB, adminID int64, super bool) (*Scope, error) {
	sc := &Scope{AdminID: adminID, Super: super, GroupIDs: map[int64]bool{}, AdminIDs: map[int64]bool{}}
	if db == nil {
		return nil, errs.NewError("internal_error", "数据库未配置")
	}
	if super {
		return sc, nil
	}
	rows, err := db.Query(ctx, `SELECT "id","pid" FROM "auth_group" WHERE "status"='normal' ORDER BY "id"`)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询角色组失败")
	}
	children := map[int64][]int64{}
	for rows.Next() {
		var id, pid int64
		if err := rows.Scan(&id, &pid); err != nil {
			rows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取角色组失败")
		}
		children[pid] = append(children[pid], id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 当前管理员所属组
	ownRows, err := db.Query(ctx, `SELECT a."group_id" FROM "auth_group_access" a
		INNER JOIN "auth_group" g ON g."id"=a."group_id"
		WHERE a."admin_id"=$1 AND g."status"='normal'`, adminID)
	if err != nil {
		return nil, errs.Wrap(err, "internal_error", "查询管理员角色组失败")
	}
	queue := make([]int64, 0, 8)
	for ownRows.Next() {
		var gid int64
		if err := ownRows.Scan(&gid); err != nil {
			ownRows.Close()
			return nil, errs.Wrap(err, "internal_error", "读取管理员角色组失败")
		}
		if !sc.GroupIDs[gid] {
			sc.GroupIDs[gid] = true
			queue = append(queue, gid)
		}
	}
	ownRows.Close()
	if err := ownRows.Err(); err != nil {
		return nil, err
	}

	// 后代组（BFS）
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, child := range children[cur] {
			if !sc.GroupIDs[child] {
				sc.GroupIDs[child] = true
				queue = append(queue, child)
			}
		}
	}

	// 可见组内的管理员：仅纳入全部所属组都在可见范围内的管理员，
	// 避免下属组管理员编辑/删除同时属于更高权限组（如超级管理组）的管理员造成越权。
	ids := make([]int64, 0, len(sc.GroupIDs))
	for gid := range sc.GroupIDs {
		ids = append(ids, gid)
	}
	if len(ids) > 0 {
		arows, err := db.Query(ctx, `SELECT DISTINCT a."admin_id" FROM "auth_group_access" a
			WHERE a."group_id" = ANY($1::bigint[])
			  AND NOT EXISTS (
				SELECT 1 FROM "auth_group_access" b
				WHERE b."admin_id"=a."admin_id" AND b."group_id" <> ALL($1::bigint[])
			  )`, ids)
		if err != nil {
			return nil, errs.Wrap(err, "internal_error", "查询范围内管理员失败")
		}
		for arows.Next() {
			var aid int64
			if err := arows.Scan(&aid); err != nil {
				arows.Close()
				return nil, errs.Wrap(err, "internal_error", "读取范围内管理员失败")
			}
			sc.AdminIDs[aid] = true
		}
		arows.Close()
		if err := arows.Err(); err != nil {
			return nil, err
		}
	}
	sc.AdminIDs[adminID] = true
	return sc, nil
}

// GroupIDsList 返回有序的组 ID 列表（超管返回空切片，调用方按 Super 处理）。
func (s *Scope) GroupIDsList() []int64 {
	out := make([]int64, 0, len(s.GroupIDs))
	for id := range s.GroupIDs {
		out = append(out, id)
	}
	return out
}
