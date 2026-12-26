package service

import "testing"

func TestBuildUserRuleTreeCycleGuard(t *testing.T) {
	nodes := []UserRuleNode{
		{ID: 2, PID: 3},
		{ID: 3, PID: 2},
	}
	roots := buildUserRuleTree(nodes, 2)
	if len(roots) != 1 || roots[0].ID != 3 {
		t.Fatalf("构树结果异常: %+v", roots)
	}
	if len(roots[0].Children) != 1 || roots[0].Children[0].ID != 2 {
		t.Fatalf("子节点异常: %+v", roots[0].Children)
	}
	if len(roots[0].Children[0].Children) != 0 {
		t.Fatalf("环形数据应被截断: %+v", roots[0].Children[0].Children)
	}
}

func TestUserRuleDescendantsCycleGuard(t *testing.T) {
	nodes := []UserRuleNode{
		{ID: 2, PID: 0},
		{ID: 3, PID: 2},
		{ID: 4, PID: 3},
		{ID: 2, PID: 4},
	}
	got := userRuleDescendants(nodes, 2)
	want := map[int64]bool{3: true, 4: true}
	if len(got) != len(want) {
		t.Fatalf("后代集合异常: %v", got)
	}
	for _, id := range got {
		if !want[id] {
			t.Fatalf("出现意外后代 %d: %v", id, got)
		}
	}
}
