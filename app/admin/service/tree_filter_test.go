package service

import "testing"

type testNode struct {
	id, pid int64
	match   bool
}

func TestAncestorClosureKeepsAncestorChain(t *testing.T) {
	nodes := []testNode{
		{id: 1, pid: 0},
		{id: 2, pid: 1},
		{id: 3, pid: 2, match: true},
		{id: 4, pid: 1},
	}
	selected, matched := ancestorClosure(nodes,
		func(n testNode) int64 { return n.id },
		func(n testNode) int64 { return n.pid },
		func(n testNode) bool { return n.match })
	if matched != 1 {
		t.Fatalf("命中数量 = %d，期望 1", matched)
	}
	for _, id := range []int64{1, 2, 3} {
		if !selected[id] {
			t.Fatalf("命中节点的祖先链缺少 %d: %v", id, selected)
		}
	}
	if selected[4] {
		t.Fatalf("未命中兄弟节点不应包含: %v", selected)
	}
}

func TestAncestorClosureCycleGuard(t *testing.T) {
	nodes := []testNode{
		{id: 2, pid: 3, match: true},
		{id: 3, pid: 2},
	}
	selected, matched := ancestorClosure(nodes,
		func(n testNode) int64 { return n.id },
		func(n testNode) int64 { return n.pid },
		func(n testNode) bool { return n.match })
	if matched != 1 || !selected[2] || !selected[3] {
		t.Fatalf("环保护结果异常: matched=%d selected=%v", matched, selected)
	}
}
