<script setup lang="ts">
import { ref, watch } from 'vue'
import request from '@/api/request'

interface AreaOption {
  value: number
  name: string
}

const props = withDefaults(defineProps<{ modelValue?: string }>(), { modelValue: '' })
const emit = defineEmits<{ (e: 'update:modelValue', v: string): void }>()

const provinces = ref<AreaOption[]>([])
const cities = ref<AreaOption[]>([])
const districts = ref<AreaOption[]>([])
const provinceId = ref<number | ''>('')
const cityId = ref<number | ''>('')
const districtId = ref<number | ''>('')
let lastEmitted = ''

async function fetchArea(province?: number, city?: number): Promise<AreaOption[]> {
  try {
    const params: Record<string, unknown> = {}
    if (province !== undefined) params.province = province
    if (city !== undefined) params.city = city
    const res = await request.get('/ajax/area', { params })
    return (res.data as AreaOption[]) || []
  } catch {
    return []
  }
}

async function initValue(v: string) {
  provinces.value = await fetchArea()
  cities.value = []
  districts.value = []
  provinceId.value = ''
  cityId.value = ''
  districtId.value = ''
  const parts = (v || '').split('/')
  if (parts[0]) {
    const p = provinces.value.find((x) => x.name === parts[0])
    if (p) {
      provinceId.value = p.value
      cities.value = await fetchArea(p.value)
      if (parts[1]) {
        const c = cities.value.find((x) => x.name === parts[1])
        if (c) {
          cityId.value = c.value
          districts.value = await fetchArea(undefined, c.value)
          if (parts[2]) {
            const d = districts.value.find((x) => x.name === parts[2])
            if (d) districtId.value = d.value
          }
        }
      }
    }
  }
}

watch(
  () => props.modelValue,
  (v) => {
    if (v !== lastEmitted) void initValue(v)
  },
  { immediate: true }
)

async function onProvince() {
  cities.value = provinceId.value === '' ? [] : await fetchArea(Number(provinceId.value))
  districts.value = []
  cityId.value = ''
  districtId.value = ''
  emitValue()
}
async function onCity() {
  districts.value = cityId.value === '' ? [] : await fetchArea(undefined, Number(cityId.value))
  districtId.value = ''
  emitValue()
}
async function onDistrict() {
  emitValue()
}
function emitValue() {
  const names = [provinceId.value, cityId.value, districtId.value].map((id, idx) => {
    const list = idx === 0 ? provinces.value : idx === 1 ? cities.value : districts.value
    return id === '' ? '' : list.find((x) => x.value === Number(id))?.name || ''
  })
  const value = names.filter(Boolean).join('/')
  lastEmitted = value
  emit('update:modelValue', value)
}
</script>

<template>
  <div class="modra-region">
    <select v-model="provinceId" class="form-control" @change="onProvince">
      <option value="">请选择省</option>
      <option v-for="p in provinces" :key="p.value" :value="p.value">{{ p.name }}</option>
    </select>
    <select v-model="cityId" class="form-control" :disabled="provinceId === ''" @change="onCity">
      <option value="">请选择市</option>
      <option v-for="c in cities" :key="c.value" :value="c.value">{{ c.name }}</option>
    </select>
    <select v-model="districtId" class="form-control" :disabled="cityId === ''" @change="onDistrict">
      <option value="">请选择区/县</option>
      <option v-for="d in districts" :key="d.value" :value="d.value">{{ d.name }}</option>
    </select>
  </div>
</template>
