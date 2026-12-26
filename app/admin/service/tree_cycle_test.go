package service

import (
	"testing"
	"time"

	"github.com/baibanser/modra/app/admin/model"
)

func TestDescendantHelpersHandleCycles(t *testing.T) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if got := descendants(map[int64]int64{1: 2, 2: 1, 3: 1}, 1); len(got) != 2 {
			t.Errorf("descendants 结果异常: %v", got)
		}
		rules := []RuleNode{{ID: 1, PID: 2}, {ID: 2, PID: 1}, {ID: 3, PID: 1}}
		if got := ruleDescendantIDs(rules, 1); len(got) != 2 {
			t.Errorf("ruleDescendantIDs 结果异常: %v", got)
		}
		cats := []CategoryNode{{ID: 1, PID: 2}, {ID: 2, PID: 1}, {ID: 3, PID: 1}}
		if got := categoryDescendants(cats, 1); len(got) != 2 {
			t.Errorf("categoryDescendants 结果异常: %v", got)
		}
		// 闭合环不应导致无限递归。
		_ = buildRuleTree([]RuleNode{{ID: 1, PID: 2}, {ID: 2, PID: 1}}, 0)
		_ = buildCategoryTree([]CategoryNode{{ID: 1, PID: 2}, {ID: 2, PID: 1}}, 0)
		access := &Access{
			Super: true,
			Rules: []model.AuthRule{
				{ID: 1, PID: 2, Name: "a", Title: "A", IsMenu: 1},
				{ID: 2, PID: 1, Name: "b", Title: "B", IsMenu: 1},
			},
		}
		_ = access.Menus()
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("后代/BFS 辅助函数遇到环未终止")
	}
}
