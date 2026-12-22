<script setup lang="ts">
import { onMounted } from 'vue'
import { useRouter } from 'vue-router'
import { setUnauthorizedHandler } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { useStreamStore } from '@/stores/stream'
import { useToastStore } from '@/stores/toast'
import ToastHost from '@/components/common/ToastHost.vue'

const router = useRouter()
const auth = useAuthStore()
const stream = useStreamStore()
const toast = useToastStore()

onMounted(() => {
  setUnauthorizedHandler(() => {
    stream.disconnect()
    auth.clearSession()
    toast.warning('管理员会话已过期，请重新登录')
    if (router.currentRoute.value.name !== 'login') {
      router.replace({
        name: 'login',
        query: { redirect: router.currentRoute.value.fullPath },
      })
    }
  })
})
</script>

<template>
  <router-view />
  <ToastHost />
</template>
