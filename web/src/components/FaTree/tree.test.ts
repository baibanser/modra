import { describe, expect, it } from 'vitest'
import { collectIDs, isNodeChecked, isNodeIndeterminate, toggleInTree, type TreeNode } from './tree'

const tree: TreeNode[] = [
  {
    id: 1,
    title: 'root',
    children: [
      { id: 2, title: 'a', children: [] },
      { id: 3, title: 'b', children: [{ id: 4, title: 'b1', children: [] }] }
    ]
  }
]

describe('FaTree 父子联动', () => {
  it('勾选父节点加入全部后代与祖先', () => {
    const next = toggleInTree(tree, [], 1)
    expect(next).toEqual([1, 2, 3, 4])
  })

  it('勾选叶子只加入自身与祖先（父节点为半选占位）', () => {
    const next = toggleInTree(tree, [], 2)
    expect(next).toEqual([1, 2])
    expect(isNodeIndeterminate(tree[0], new Set(next))).toBe(true)
    expect(isNodeChecked(tree[0], new Set(next))).toBe(false)
  })

  it('取消最后一个叶子后清理半选祖先', () => {
    const added = toggleInTree(tree, [], 2)
    const removed = toggleInTree(tree, added, 2)
    expect(removed).toEqual([])
  })

  it('勾选 b 后再勾选 b1 变为全选', () => {
    const step1 = toggleInTree(tree, [], 3)
    expect(step1).toEqual([1, 3, 4])
    const step2 = toggleInTree(tree, [1, 2], 3)
    expect(step2).toEqual([1, 2, 3, 4])
    expect(isNodeChecked(tree[0], new Set(step2))).toBe(true)
  })

  it('collectIDs 收集全部节点', () => {
    expect(collectIDs(tree)).toEqual([1, 2, 3, 4])
  })
})
