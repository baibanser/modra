package service

import (
	"context"

	"github.com/baibanser/risego/v2/database"
)

// ScopeService 提供当前管理员管理范围的查询入口。
type ScopeService struct {
	db *database.DB
}

// NewScopeService 构造范围服务。
func NewScopeService(db *database.DB) *ScopeService {
	return &ScopeService{db: db}
}

// For 返回管理员的可见范围（超管全部）。
func (s *ScopeService) For(ctx context.Context, adminID int64, super bool) (*Scope, error) {
	return LoadScope(ctx, s.db, adminID, super)
}

// AdminGroupIDs 返回管理员自身所属角色组 ID。
func (s *ScopeService) AdminGroupIDs(ctx context.Context, adminID int64) ([]int64, error) {
	rows, err := s.db.Query(ctx, `SELECT "group_id" FROM "auth_group_access" WHERE "admin_id"=$1 ORDER BY "group_id"`, adminID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]int64, 0, 4)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
