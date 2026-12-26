<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import cmsApi, { type ChannelSelectOption } from '@/api/cms'

const props = withDefaults(
  defineProps<{
    modelValue: number | null
    placeholder?: string
    modelId?: number
    onlyList?: boolean
    allowZero?: boolean
  }>(),
  { placeholder: '请选择栏目', modelId: 0, onlyList: false, allowZero: false }
)
const emit = defineEmits<{ (e: 'update:modelValue', v: number): void }>()

const options = ref<ChannelSelectOption[]>([])

function flatten(nodes: any[], level = 0, out: { id: number; name: string; parent_id: number; type: string; model_id: number; disabled: boolean; level: number }[] = []) {
  for (const n of nodes || []) {
    out.push({ id: n.id, name: n.name, parent_id: n.parent_id, type: n.type, model_id: n.model_id, disabled: n.type === 'link' || n.type === 'page', level })
    if (n.children?.length) flatten(n.children, level + 1, out)
  }
  return out
}

const flat = ref<{ id: number; name: string; parent_id: number; type: string; model_id: number; disabled: boolean; level: number }[]>([])

const visibleOptions = computed(() => {
  return flat.value.filter((o) => {
    if (o.disabled) return false
    if (props.onlyList && o.type !== 'list' && o.type !== 'channel') return false
    if (props.modelId && props.modelId > 0 && o.model_id !== props.modelId) return false
    return true
  })
})

async function load() {
  try {
    const res = await cmsApi.listChannels(props.modelId ? { model_id: props.modelId } : undefined)
    flat.value = flatten(res.rows || [])
  } catch {
    flat.value = []
  }
}

onMounted(load)

function onChange(e: Event) {
  emit('update:modelValue', Number((e.target as HTMLSelectElement).value) || 0)
}
</script>

<template>
  <select class="form-control" :value="modelValue ?? ''" @change="onChange">
    <option value="">{{ placeholder }}</option>
    <option v-if="allowZero" :value="0">无（顶级）</option>
    <option v-for="o in visibleOptions" :key="o.id" :value="o.id">
      {{ '　'.repeat(o.level) }}{{ o.name }}
    </option>
  </select>
</template>
