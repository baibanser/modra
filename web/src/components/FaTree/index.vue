<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import FaTreeNode from './FaTreeNode.vue'
import { collectIDs, toggleInTree, type TreeNode } from './tree'

const props = withDefaults(
  defineProps<{
    modelValue: number[]
    nodes: TreeNode[]
    disabled?: boolean
  }>(),
  { disabled: false }
)
const emit = defineEmits<{ (e: 'update:modelValue', v: number[]): void }>()

const checkedSet = computed(() => new Set(props.modelValue || []))
const expanded = ref<Set<number>>(new Set())

function resetExpanded() {
  // 默认展开根节点，其余折叠；可用“展开全部”打开
  expanded.value = new Set((props.nodes || []).map((n) => n.id))
}

watch(
  () => props.nodes,
  () => resetExpanded(),
  { immediate: true }
)

function toggle(id: number) {
  if (props.disabled) return
  emit('update:modelValue', toggleInTree(props.nodes, props.modelValue || [], id))
}

function toggleExpand(id: number) {
  const next = new Set(expanded.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  expanded.value = next
}

function checkAll() {
  if (props.disabled) return
  emit('update:modelValue', collectIDs(props.nodes))
}
function uncheckAll() {
  if (props.disabled) return
  emit('update:modelValue', [])
}
function expandAll() {
  expanded.value = new Set(collectIDs(props.nodes))
}
function collapseAll() {
  expanded.value = new Set()
}
</script>

<template>
  <div class="modra-tree">
    <div class="modra-tree__toolbar">
      <label class="modra-tree__checkall">
        <input type="checkbox" :disabled="disabled" @change="($event.target as HTMLInputElement).checked ? checkAll() : uncheckAll()">
        全选 / 取消
      </label>
      <a href="#" @click.prevent="expandAll">展开全部</a>
      <a href="#" @click.prevent="collapseAll">折叠全部</a>
    </div>
    <ul class="modra-tree__root">
      <FaTreeNode
        v-for="node in nodes"
        :key="node.id"
        :node="node"
        :checked="checkedSet"
        :expanded="expanded"
        :depth="0"
        @toggle="toggle"
        @toggle-expand="toggleExpand"
      />
    </ul>
    <div v-if="!nodes || nodes.length === 0" class="text-muted modra-tree__empty">暂无可授权的权限节点</div>
  </div>
</template>
