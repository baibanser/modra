package service

import (
	"context"

	"github.com/baibanser/risego/v2/database"
)

// countOf 执行单行整数查询（COUNT 等）；无行时返回 0。
func countOf(ctx context.Context, db *database.DB, sql string, args ...any) (int64, error) {
	rows, err := db.Query(ctx, sql, args...)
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

// ancestorClosure 返回命中节点及其全部祖先的 ID 集合与命中节点数。
// 用于在树形结果过滤时保留命中节点的父级链路，同时避免异常环数据导致死循环。
func ancestorClosure[T any](nodes []T, id func(T) int64, pid func(T) int64, match func(T) bool) (map[int64]bool, int) {
	parent := make(map[int64]int64, len(nodes))
	for _, n := range nodes {
		parent[id(n)] = pid(n)
	}
	selected := make(map[int64]bool, len(nodes))
	matched := 0
	for _, n := range nodes {
		if !match(n) {
			continue
		}
		matched++
		cur := id(n)
		for steps := 0; cur != 0 && !selected[cur] && steps <= len(nodes); steps++ {
			selected[cur] = true
			cur = parent[cur]
		}
	}
	return selected, matched
}
