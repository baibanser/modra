// 权限树/规则树的父子联动工具：modelValue 为“选中节点 + 其祖先”的 ID 集合（与 roletree 一致）。
export interface TreeNode {
  id: number
  title: string
  children: TreeNode[]
}

export function descendantIDs(node: TreeNode): number[] {
  const out: number[] = []
  const walk = (n: TreeNode) => {
    for (const c of n.children || []) {
      out.push(c.id)
      walk(c)
    }
  }
  walk(node)
  return out
}

function findPath(nodes: TreeNode[], id: number): TreeNode[] {
  for (const n of nodes) {
    if (n.id === id) return [n]
    const sub = findPath(n.children || [], id)
    if (sub.length) return [n, ...sub]
  }
  return []
}

export function isNodeChecked(node: TreeNode, checked: Set<number>): boolean {
  if (!checked.has(node.id)) return false
  return descendantIDs(node).every((id) => checked.has(id))
}

export function isNodeIndeterminate(node: TreeNode, checked: Set<number>): boolean {
  if (isNodeChecked(node, checked)) return false
  return descendantIDs(node).some((id) => checked.has(id)) || checked.has(node.id)
}

export function toggleInTree(nodes: TreeNode[], modelValue: number[], id: number): number[] {
  const path = findPath(nodes, id)
  if (!path.length) return modelValue
  const node = path[path.length - 1]
  const set = new Set(modelValue)
  const descendants = descendantIDs(node)
  if (isNodeChecked(node, set)) {
    // 取消：移除自身与后代；祖先仅在仍有后代选中时保留（半选占位）
    set.delete(node.id)
    descendants.forEach((d) => set.delete(d))
    for (let i = path.length - 2; i >= 0; i--) {
      const anc = path[i]
      const any = descendantIDs(anc).some((d) => set.has(d))
      if (!any) set.delete(anc.id)
    }
  } else {
    // 选中：加入自身与全部后代，并补齐祖先（半选/全选父节点都进入提交集合）
    set.add(node.id)
    descendants.forEach((d) => set.add(d))
    for (const anc of path.slice(0, -1)) set.add(anc.id)
  }
  return Array.from(set).sort((a, b) => a - b)
}

export function collectIDs(nodes: TreeNode[]): number[] {
  const out: number[] = []
  const walk = (list: TreeNode[]) => {
    for (const n of list) {
      out.push(n.id)
      walk(n.children || [])
    }
  }
  walk(nodes)
  return out
}
