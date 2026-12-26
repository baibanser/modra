<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import request from '@/api/request'

interface Item {
  id: string
  name: string
}

const props = withDefaults(
  defineProps<{
    modelValue?: string
    url: string
    primaryKey?: string
    field?: string
    multiple?: boolean
    params?: Record<string, unknown>
    placeholder?: string
  }>(),
  { modelValue: '', primaryKey: 'id', field: 'name', multiple: false, params: () => ({}), placeholder: '输入关键字搜索' }
)
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

const root = ref<HTMLElement | null>(null)
const keyword = ref('')
const open = ref(false)
const loading = ref(false)
const items = ref<Item[]>([])
const selected = ref<Item[]>([])

const ids = computed(() => (props.multiple ? (props.modelValue || '').split(',').filter(Boolean) : props.modelValue ? [props.modelValue] : []))

watch(
  ids,
  (next) => {
    // 保留已有名称；未在 selected 中的值以原始值占位显示
    const existing = new Map(selected.value.map((s) => [s.id, s.name]))
    selected.value = next.map((id) => ({ id, name: existing.get(id) || id }))
  },
  { immediate: true }
)

let timer: number | undefined
watch(keyword, () => {
  window.clearTimeout(timer)
  timer = window.setTimeout(() => void search(), 200)
})

async function search() {
  loading.value = true
  try {
    const res = await request.get(props.url, {
      params: {
        keyField: props.primaryKey,
        keyValue: keyword.value.trim(),
        page: 1,
        limit: 20,
        ...props.params
      }
    })
    const data = res.data as { rows?: Record<string, any>[] }
    items.value = (data?.rows || []).map((r) => ({
      id: String(r.id ?? r[props.primaryKey] ?? ''),
      name: String(r[props.field] ?? r.name ?? '')
    }))
    open.value = true
  } catch {
    items.value = []
  } finally {
    loading.value = false
  }
}

function choose(item: Item) {
  if (props.multiple) {
    if (!ids.value.includes(item.id)) {
      const next = [...selected.value, item]
      selected.value = next
      emit('update:modelValue', next.map((s) => s.id).join(','))
    }
  } else {
    selected.value = [item]
    emit('update:modelValue', item.id)
  }
  keyword.value = ''
  open.value = false
}

function remove(id: string) {
  if (props.multiple) {
    const next = selected.value.filter((s) => s.id !== id)
    selected.value = next
    emit('update:modelValue', next.map((s) => s.id).join(','))
  } else {
    selected.value = []
    emit('update:modelValue', '')
  }
}

function onDoc(e: MouseEvent) {
  if (open.value && root.value && !root.value.contains(e.target as Node)) open.value = false
}
onMounted(() => document.addEventListener('click', onDoc))
onBeforeUnmount(() => document.removeEventListener('click', onDoc))
</script>

<template>
  <div ref="root" class="modra-selectpage">
    <div class="modra-selectpage__box">
      <span v-for="s in selected" :key="s.id" class="label label-info modra-selectpage__tag">
        {{ s.name }}
        <i class="fa fa-times" @click="remove(s.id)" />
      </span>
      <input
        v-model="keyword"
        type="text"
        class="modra-selectpage__input"
        :placeholder="selected.length ? '' : placeholder"
        @focus="search"
      >
      <i v-if="loading" class="fa fa-spinner fa-spin" />
    </div>
    <ul v-if="open" class="modra-selectpage__menu">
      <li v-for="it in items" :key="it.id">
        <a href="#" @click.prevent="choose(it)">{{ it.name }} <small class="text-muted">#{{ it.id }}</small></a>
      </li>
      <li v-if="items.length === 0" class="text-muted modra-selectpage__empty">未找到匹配记录</li>
    </ul>
  </div>
</template>
