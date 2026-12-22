import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  getStoredToken,
  OPERATOR_STORAGE_KEY,
  setStoredToken,
} from '@/api/client'
import { getAdminMe, loginAdmin, logoutAdmin } from '@/api/endpoints'
import type { AdminMeResponse } from '@/types/admin'

export const useAuthStore = defineStore('auth', () => {
  const token = ref<string | null>(getStoredToken())
  const operator = ref<string>(localStorage.getItem(OPERATOR_STORAGE_KEY) || '')
  const me = ref<AdminMeResponse | null>(null)
  const verified = ref(false)

  const isAuthenticated = computed(() => Boolean(token.value))

  function clearSession() {
    token.value = null
    operator.value = ''
    me.value = null
    verified.value = false
    setStoredToken(null)
    localStorage.removeItem(OPERATOR_STORAGE_KEY)
  }

  async function login(username: string, password: string) {
    const res = await loginAdmin({ username, password })
    token.value = res.token
    operator.value = res.operator || username
    verified.value = true
    setStoredToken(res.token)
    localStorage.setItem(OPERATOR_STORAGE_KEY, operator.value)
    return res
  }

  async function fetchMe(): Promise<boolean> {
    if (!token.value) return false
    try {
      const res = await getAdminMe()
      me.value = res
      operator.value = res.operator || operator.value || 'admin'
      localStorage.setItem(OPERATOR_STORAGE_KEY, operator.value)
      verified.value = true
      return true
    } catch {
      clearSession()
      return false
    }
  }

  async function logout() {
    try {
      if (token.value) {
        await logoutAdmin()
      }
    } catch {
      // Ignore network errors during logout
    } finally {
      clearSession()
    }
  }

  return {
    token,
    operator,
    me,
    verified,
    isAuthenticated,
    clearSession,
    login,
    fetchMe,
    logout,
  }
})
