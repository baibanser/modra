<script setup lang="ts">
import { computed } from 'vue'
import { isNodeChecked, isNodeIndeterminate, type TreeNode } from './tree'

const props = defineProps<{
  node: TreeNode
  checked: Set<number>
  expanded: Set<number>
  depth: number
}>()
const emit = defineEmits<{
  (e: 'toggle', id: number): void
  (e: 'toggle-expand', id: number): void
}>()

const hasChildren = computed(() => (props.node.children?.length || 0) > 0)
const isExpanded = computed(() => props.expanded.has(props.node.id))
const isChecked = computed(() => isNodeChecked(props.node, props.checked))
const isIndeterminate = computed(() => isNodeIndeterminate(props.node, props.checked))
</script>

<template>
  <li class="modra-tree__node">
    <div class="modra-tree__row" :style="{ paddingLeft: depth * 18 + 'px' }">
      <a
        v-if="hasChildren"
        href="#"
        class="modra-tree__toggle"
        @click.prevent="emit('toggle-expand', node.id)"
      >
        <i class="fa" :class="isExpanded ? 'fa-caret-down' : 'fa-caret-right'" />
      </a>
      <span v-else class="modra-tree__toggle-placeholder" />
      <label class="modra-tree__label">
        <input
          type="checkbox"
          :checked="isChecked"
          :indeterminate.prop="isIndeterminate"
          @change="emit('toggle', node.id)"
        >
        <span>{{ node.title }}</span>
      </label>
    </div>
    <ul v-if="hasChildren && isExpanded" class="modra-tree__children">
      <FaTreeNode
        v-for="child in node.children"
        :key="child.id"
        :node="child"
        :checked="checked"
        :expanded="expanded"
        :depth="depth + 1"
        @toggle="emit('toggle', $event)"
        @toggle-expand="emit('toggle-expand', $event)"
      />
    </ul>
  </li>
</template>
