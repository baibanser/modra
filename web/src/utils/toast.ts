import { reactive } from 'vue'

export type ToastType = 'success' | 'error' | 'info' | 'warning'

export interface ToastItem {
  id: number
  type: ToastType
  message: string
}

export const toastState = reactive<{ items: ToastItem[] }>({ items: [] })

let seq = 0

function push(type: ToastType, message: string, timeout = 5000): void {
  const id = ++seq
  toastState.items.push({ id, type, message })
  window.setTimeout(() => remove(id), timeout)
}

function remove(id: number): void {
  const index = toastState.items.findIndex((t) => t.id === id)
  if (index >= 0) toastState.items.splice(index, 1)
}

export const toast = {
  success: (message: string) => push('success', message),
  error: (message: string) => push('error', message),
  info: (message: string) => push('info', message),
  warning: (message: string) => push('warning', message),
  remove
}
