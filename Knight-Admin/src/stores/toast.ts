import { defineStore } from 'pinia'
import { ref } from 'vue'

export type ToastType = 'success' | 'error' | 'warning' | 'info'

export interface ToastItem {
  id: number
  type: ToastType
  message: string
}

let nextId = 1

export const useToastStore = defineStore('toast', () => {
  const items = ref<ToastItem[]>([])

  function push(message: string, type: ToastType = 'info', durationMs = 3600) {
    const id = nextId++
    items.value.push({ id, type, message })
    if (durationMs > 0) {
      window.setTimeout(() => remove(id), durationMs)
    }
  }

  function remove(id: number) {
    items.value = items.value.filter((t) => t.id !== id)
  }

  return {
    items,
    push,
    remove,
    success: (msg: string) => push(msg, 'success'),
    error: (msg: string) => push(msg, 'error', 5200),
    warning: (msg: string) => push(msg, 'warning', 4400),
    info: (msg: string) => push(msg, 'info'),
  }
})
