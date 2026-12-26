<script setup lang="ts">
import type { CmsChannel } from '@/api/cms'

export interface ChannelTreeState {
  expanded: Record<number, boolean>
  checked: number[]
}

const props = withDefaults(
  defineProps<{
    channels?: CmsChannel[]
    allChannels?: CmsChannel[]
    state: ChannelTreeState
    expandAll?: boolean
    check?: boolean
    linkParent?: boolean
    root?: boolean
  }>(),
  { channels: () => [], allChannels: () => [], expandAll: true, check: false, linkParent: false, root: true }
)
const emit = defineEmits<{ (e: 'change', ids: number[]): void }>()

function isExpanded(id: number): boolean {
  return props.state.expanded[id] === undefined ? props.expandAll : props.state.expanded[id]
}
function toggleSpread(id: number) {
  props.state.expanded[id] = !isExpanded(id)
}
function nodeById(id: number, nodes: CmsChannel[] = props.allChannels.length ? props.allChannels : props.channels): CmsChannel | null {
  for (const n of nodes) {
    if (n.id === id) return n
    const found = nodeById(id, n.children || [])
    if (found) return found
  }
  return null
}
function descendantIds(nodes: CmsChannel[]): number[] {
  const out: number[] = []
  for (const n of nodes) {
    out.push(n.id)
    out.push(...descendantIds(n.children || []))
  }
  return out
}
function ancestorIds(id: number): number[] {
  const out: number[] = []
  let cur = nodeById(id)
  const seen = new Set<number>()
  while (cur && cur.parent_id > 0 && !seen.has(cur.parent_id)) {
    seen.add(cur.parent_id)
    out.push(cur.parent_id)
    cur = nodeById(cur.parent_id)
  }
  return out
}
function isChecked(id: number): boolean {
  return props.state.checked.includes(id)
}
function isSemi(node: CmsChannel): boolean {
  if (!props.linkParent) return false
  const ids = descendantIds(node.children || [])
  if (ids.length === 0) return false
  const count = ids.filter((id) => isChecked(id)).length
  return count > 0 && count < ids.length
}
function toggleCheck(node: CmsChannel) {
  const ids = props.linkParent ? [node.id, ...descendantIds(node.children || [])] : [node.id]
  const set = new Set(props.state.checked)
  const allChecked = ids.every((id) => set.has(id))
  if (allChecked) {
    ids.forEach((id) => set.delete(id))
    if (props.linkParent) ancestorIds(node.id).forEach((id) => set.delete(id))
  } else {
    ids.forEach((id) => set.add(id))
    if (props.linkParent) ancestorIds(node.id).forEach((id) => set.add(id))
  }
  props.state.checked = Array.from(set)
  emit('change', props.state.checked)
}
function pick(node: CmsChannel) {
  if (props.check) {
    toggleCheck(node)
    return
  }
  props.state.checked = [node.id]
  emit('change', props.state.checked)
}
function clear() {
  props.state.checked = []
  emit('change', [])
}

</script>

<template>
  <ul class="sim-tree" :class="{ 'sim-tree--nested': !root }">
    <li v-if="root">
      <span class="sim-tree-spread sim-hidden" />
      <a href="#" :class="{ active: state.checked.length === 0 }" @click.prevent="clear">全部栏目</a>
    </li>
    <li v-for="node in channels" :key="node.id">
      <span
        class="sim-tree-spread"
        :class="node.children && node.children.length ? (isExpanded(node.id) ? 'sim-icon-d' : 'sim-icon-r') : 'sim-hidden'"
        @click="toggleSpread(node.id)"
      />
      <a
        href="#"
        :title="node.name"
        :class="{ active: !check && state.checked.length === 1 && state.checked[0] === node.id }"
        @click.prevent="pick(node)"
      >
        <span
          v-if="check"
          class="sim-tree-checkbox"
          :class="{ checked: isChecked(node.id), 'sim-tree-semi': isSemi(node) }"
          @click.stop="toggleCheck(node)"
        />
        {{ node.name }}
      </a>
      <ChannelTree
        v-if="node.children && node.children.length"
        :channels="node.children"
        :all-channels="allChannels.length ? allChannels : channels"
        :state="state"
        :expand-all="expandAll"
        :check="check"
        :link-parent="linkParent"
        :root="false"
        :class="{ show: isExpanded(node.id), none: !isExpanded(node.id) }"
        @change="emit('change', $event)"
      />
    </li>
  </ul>
</template>

<style scoped>
/* 对齐 FastAdmin CMS 插件 assets/css/simtree.css */
.sim-tree {
  list-style: none;
  font-size: 14px;
  color: #333;
  padding: 5px;
}
.sim-tree ul,
.sim-tree li {
  margin: 0;
  padding: 0;
}
.sim-tree li {
  font-size: 0;
  display: flex;
  flex-wrap: wrap;
  align-items: flex-start;
}
.sim-tree li ul,
.sim-tree.sim-tree--nested {
  flex: 1;
  flex-basis: 100%;
  width: 100%;
  display: none;
  margin-left: 15px;
}
.sim-tree ul.show,
.sim-tree.sim-tree--nested.show {
  display: block;
}
.sim-tree ul.none,
.sim-tree.sim-tree--nested.none {
  display: none;
}
.sim-tree li.disabled > a {
  color: #aaa;
  cursor: not-allowed;
}
.sim-tree a {
  flex: 1;
  font-size: 14px;
  color: #333;
  text-decoration: none;
  vertical-align: top;
  line-height: 26px;
  position: relative;
  padding-left: 20px;
  overflow: hidden;
  text-overflow: ellipsis;
  -webkit-box-orient: vertical;
  display: -webkit-box;
  -webkit-line-clamp: 1;
  height: 26px;
}
.sim-tree a:hover {
  color: #2b85e4;
}
.sim-tree a.active {
  color: #2b85e4;
  font-weight: 600;
}
.sim-tree .sim-tree-spread {
  width: 20px;
  padding-left: 5px;
  box-sizing: border-box;
  height: 26px;
}
.sim-tree .sim-tree-spread.sim-hidden {
  visibility: hidden;
}
.sim-tree .sim-tree-spread,
.sim-tree a {
  cursor: pointer;
}
.sim-tree .sim-icon-d:before,
.sim-tree .sim-icon-r:before {
  content: '';
  display: inline-block;
  width: 0;
  height: 0;
  border: 6px solid transparent;
  vertical-align: top;
  position: relative;
}
.sim-tree .sim-icon-r:before {
  border-left-width: 8px;
  border-left-color: #333;
  top: 7px;
}
.sim-tree .sim-icon-d:before {
  margin-left: -4px;
  border-top-color: #333;
  top: 10px;
}
.sim-tree .sim-tree-checkbox {
  display: inline-block;
  border: 1px solid #ccc;
  height: 16px;
  width: 16px;
  border-radius: 3px;
  box-sizing: border-box;
  text-align: center;
  line-height: 16px;
  background: #fff;
  vertical-align: middle;
  position: absolute;
  left: 0;
  top: 4px;
}
.sim-tree .sim-tree-checkbox.sim-tree-semi,
.sim-tree .sim-tree-checkbox.checked {
  border-color: #2b85e4;
  background-color: #2b85e4;
}
.sim-tree .sim-tree-checkbox.sim-tree-semi:after {
  content: '';
  display: block;
  position: absolute;
  width: 8px;
  height: 2px;
  background: #fff;
  top: 6px;
  left: 3px;
}
.sim-tree .sim-tree-checkbox.checked:after {
  content: '';
  display: block;
  position: absolute;
  width: 6px;
  height: 9px;
  border: solid #fff;
  border-width: 0 2px 2px 0;
  transform: rotate(45deg);
  top: 1px;
  left: 4px;
}
</style>
