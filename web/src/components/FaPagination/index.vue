<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'

const props = withDefaults(defineProps<{ total: number; limit: number; offset: number }>(), { total: 0, limit: 10, offset: 0 })
const emit = defineEmits<{ (e: 'update:limit', v: number): void; (e: 'update:offset', v: number): void }>()

const sizes = [
  { label: '10', value: 10 },
  { label: '15', value: 15 },
  { label: '20', value: 20 },
  { label: '25', value: 25 },
  { label: '50', value: 50 },
  { label: 'All', value: 1000 }
]
const jump = ref('')
const sizeOpen = ref(false)
const root = ref<HTMLElement | null>(null)

const totalPages = computed(() => Math.max(1, Math.ceil((props.total || 0) / Math.max(1, props.limit))))
const page = computed(() => Math.floor(props.offset / Math.max(1, props.limit)) + 1)
const from = computed(() => (props.total === 0 ? 0 : props.offset + 1))
const to = computed(() => Math.min(props.offset + props.limit, props.total))

interface PageEntry {
  label: string
  value: number | null
  active?: boolean
  separator?: boolean
}

const pages = computed<PageEntry[]>(() => {
  const total = totalPages.value
  const cur = page.value
  const nums: number[] = []
  if (total <= 7) {
    for (let i = 1; i <= total; i++) nums.push(i)
  } else if (cur <= 4) {
    for (let i = 1; i <= 5; i++) nums.push(i)
  } else if (cur >= total - 3) {
    for (let i = total - 4; i <= total; i++) nums.push(i)
  } else {
    nums.push(1, cur - 2, cur - 1, cur, cur + 1, cur + 2, total)
  }
  const out: PageEntry[] = []
  let prev = 0
  for (const n of nums) {
    if (prev && n - prev > 1) out.push({ label: '...', value: null, separator: true })
    out.push({ label: String(n), value: n, active: n === cur })
    prev = n
  }
  return out
})

function go(p: number) {
  const target = Math.min(Math.max(1, p), totalPages.value)
  emit('update:offset', (target - 1) * props.limit)
}

function chooseSize(value: number) {
  sizeOpen.value = false
  emit('update:limit', value)
}

function doJump() {
  const n = parseInt(jump.value, 10)
  if (!Number.isNaN(n)) go(n)
  jump.value = ''
}

function onDocClick(e: MouseEvent) {
  if (!sizeOpen.value) return
  if (root.value && !root.value.contains(e.target as Node)) sizeOpen.value = false
}
onMounted(() => document.addEventListener('click', onDocClick))
onBeforeUnmount(() => document.removeEventListener('click', onDocClick))
</script>

<template>
  <div ref="root" class="fixed-table-pagination modra-pagination">
    <div class="pull-left pagination-detail">
      <span class="pagination-info">显示第 {{ from }} 到第 {{ to }} 条记录，总共 {{ total }} 条记录</span>
      <span v-if="totalPages > 1" class="page-list">
        每页显示
        <span class="btn-group dropup" :class="{ open: sizeOpen }">
          <button type="button" class="btn btn-default dropdown-toggle" @click.stop="sizeOpen = !sizeOpen">
            <span class="page-size">{{ limit }}</span> <span class="caret" />
          </button>
          <ul v-if="sizeOpen" class="dropdown-menu" role="menu">
            <li v-for="s in sizes" :key="s.value" role="menuitem" :class="{ active: s.value === limit }">
              <a href="#" @click.prevent="chooseSize(s.value)">{{ s.label }}</a>
            </li>
          </ul>
        </span>
        条记录
      </span>
    </div>
    <div v-if="totalPages > 1" class="pull-right pagination">
      <ul class="pagination">
        <li class="page-pre" :class="{ disabled: page <= 1 }">
          <a href="#" @click.prevent="go(page - 1)">上一页</a>
        </li>
        <template v-for="(p, idx) in pages" :key="idx">
          <li v-if="p.separator" class="page-last-separator disabled"><a href="#">...</a></li>
          <li v-else class="page-number" :class="{ active: p.active }">
            <a href="#" @click.prevent="go(p.value as number)">{{ p.label }}</a>
          </li>
        </template>
        <li class="page-next" :class="{ disabled: page >= totalPages }">
          <a href="#" @click.prevent="go(page + 1)">下一页</a>
        </li>
        <li class="jumpto">
          <input v-model="jump" type="text" class="form-control" @keyup.enter="doJump">
          <button type="button" class="btn btn-default" title="跳转" @click="doJump">跳转</button>
        </li>
      </ul>
    </div>
  </div>
</template>
