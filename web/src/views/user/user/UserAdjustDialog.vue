<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import FaDialog from '@/components/FaDialog/index.vue'
import { userApi } from '@/api/user'
import { toast } from '@/utils/toast'

const props = defineProps<{
  modelValue: boolean
  user: { id: number; username: string; nickname: string; money: string; score: number } | null
}>()
const emit = defineEmits<{ (e: 'update:modelValue', v: boolean): void; (e: 'saved'): void }>()

const loading = ref(false)
const serverError = ref('')
const errors = reactive<Record<string, string>>({})
const form = reactive({ money: '', score: '', memo: '' })
const moneyRe = /^-?\d+(\.\d{1,2})?$/

watch(
  () => props.modelValue,
  (open) => {
    if (!open) return
    serverError.value = ''
    for (const k of Object.keys(errors)) delete errors[k]
    form.money = ''
    form.score = ''
    form.memo = ''
  }
)

async function submit() {
  if (!props.user) return
  serverError.value = ''
  for (const k of Object.keys(errors)) delete errors[k]
  const money = form.money.trim()
  const scoreStr = String(form.score).trim()
  const score = scoreStr === '' ? 0 : Number(scoreStr)
  if (money && !moneyRe.test(money)) errors.money = '金额格式不正确（可负，最多两位小数）'
  if (scoreStr !== '' && !/^-?\d+$/.test(scoreStr)) errors.score = '积分必须为整数'
  if (!money && score === 0) errors.memo = '请填写调整金额或积分（不能同时为空或 0）'
  if (form.memo.length > 255) errors.memo = '备注不能超过255个字符'
  if (Object.keys(errors).length > 0) return
  loading.value = true
  try {
    const res = await userApi.adjustUser(props.user.id, money, score, form.memo.trim())
    toast.success(`调整成功：当前余额 ${res.money}，积分 ${res.score}`)
    emit('update:modelValue', false)
    emit('saved')
  } catch (e) {
    serverError.value = e instanceof Error ? e.message : '调整失败'
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <FaDialog
    :model-value="modelValue"
    title="调整余额 / 积分"
    :width="560"
    :shade-closable="!loading"
    @update:model-value="emit('update:modelValue', $event)"
  >
    <form class="form-horizontal" autocomplete="off" @submit.prevent="submit">
      <div v-if="serverError" class="modra-inline-error">{{ serverError }}</div>
      <div v-if="user" class="form-group">
        <label class="control-label col-xs-12 col-sm-3">会员：</label>
        <div class="col-xs-12 col-sm-9">
          <p class="form-control-static">{{ user.nickname }}（{{ user.username }}，ID: {{ user.id }}）</p>
          <span class="help-block">当前余额：{{ user.money }} 元；当前积分：{{ user.score }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.money }">
        <label class="control-label col-xs-12 col-sm-3">余额变动：</label>
        <div class="col-xs-12 col-sm-9">
          <input v-model="form.money" type="text" class="form-control" placeholder="正数增加、负数减少，如 10.50 或 -5">
          <span v-if="errors.money" class="help-block">{{ errors.money }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.score }">
        <label class="control-label col-xs-12 col-sm-3">积分变动：</label>
        <div class="col-xs-12 col-sm-9">
          <input v-model="form.score" type="text" class="form-control" placeholder="整数，正数增加、负数减少">
          <span v-if="errors.score" class="help-block">{{ errors.score }}</span>
        </div>
      </div>
      <div class="form-group" :class="{ 'has-error': errors.memo }">
        <label class="control-label col-xs-12 col-sm-3">备注：</label>
        <div class="col-xs-12 col-sm-9">
          <textarea v-model="form.memo" class="form-control" rows="2" maxlength="255" placeholder="变动原因（写入余额/积分流水）" />
          <span v-if="errors.memo" class="help-block">{{ errors.memo }}</span>
        </div>
      </div>
    </form>
    <template #footer>
      <button type="button" class="btn btn-primary btn-embossed" :disabled="loading" @click="submit">
        {{ loading ? '处理中...' : '确定调整' }}
      </button>
      <button type="button" class="btn btn-default btn-embossed" :disabled="loading" @click="emit('update:modelValue', false)">取消</button>
    </template>
  </FaDialog>
</template>
