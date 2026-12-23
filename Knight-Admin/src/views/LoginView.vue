<script setup lang="ts">
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { AlertCircle, Eye, EyeOff, KeyRound, Lock, Shield, User } from 'lucide-vue-next'
import { useAuthStore } from '@/stores/auth'
import { useToastStore } from '@/stores/toast'
import PixelSprite from '@/components/common/PixelSprite.vue'

const route = useRoute()
const router = useRouter()
const auth = useAuthStore()
const toast = useToastStore()

const username = ref('admin')
const password = ref('')
const showPassword = ref(false)
const loading = ref(false)
const errorMsg = ref('')

function formatLoginError(err: unknown): string {
  const raw = err instanceof Error ? err.message : ''
  const lower = raw.toLowerCase()
  if (lower.includes('invalid credentials')) {
    return '管理员账号或访问密钥错误，请核对后重试'
  }
  if (lower.includes('username and password are required')) {
    return '请输入管理员账号和访问密钥'
  }
  if (lower.includes('failed to fetch') || lower.includes('networkerror') || lower.includes('network error')) {
    return '无法连接管理接口，请检查服务端运行状态'
  }
  return raw || '认证失败，请检查账号与密钥'
}

async function handleLogin() {
  if (!username.value.trim() || !password.value) {
    errorMsg.value = '请输入管理员账号和访问密钥'
    return
  }
  loading.value = true
  errorMsg.value = ''
  try {
    await auth.login(username.value.trim(), password.value)
    toast.success(`欢迎进入指挥台，${auth.operator || username.value}`)
    const redirect = typeof route.query.redirect === 'string' && route.query.redirect.startsWith('/')
      ? route.query.redirect
      : '/dashboard'
    router.replace(redirect)
  } catch (err) {
    errorMsg.value = formatLoginError(err)
  } finally {
    loading.value = false
  }
}
</script>

<template>
  <div class="min-h-screen w-full bg-obsidian text-slate-100 flex items-center justify-center p-4 relative overflow-hidden">
    <!-- Subtle tactical grid backdrop -->
    <div
      class="pointer-events-none absolute inset-0 opacity-20"
      style="
        background-image: linear-gradient(to right, #2a313c 1px, transparent 1px),
          linear-gradient(to bottom, #2a313c 1px, transparent 1px);
        background-size: 36px 36px;
      "
    />
    <div
      class="pointer-events-none absolute -top-40 left-1/2 -translate-x-1/2 w-[540px] h-[340px] rounded-full blur-3xl opacity-15 bg-gold"
    />

    <div class="relative w-full max-w-md bg-panel border border-border rounded-xl shadow-tactical overflow-hidden">
      <!-- Top Accent Bar -->
      <div class="h-1 w-full bg-gradient-to-r from-gold via-gems to-shield" />

      <div class="p-7">
        <!-- Brand Header -->
        <div class="flex items-center gap-3.5 mb-6">
          <div class="w-12 h-12 rounded-xl bg-obsidian border border-gold/50 flex items-center justify-center shadow-inner">
            <PixelSprite src="/sprites/char_1.png" alt="Knight" :size="34" />
          </div>
          <div>
            <div class="flex items-center gap-2">
              <h1 class="text-lg font-bold tracking-wider text-gold">KNIGHT OPS</h1>
              <span class="px-1.5 py-0.5 rounded text-[10px] font-mono bg-gold/15 text-gold border border-gold/30">
                M5 HUD
              </span>
            </div>
            <p class="text-xs text-slate-400 mt-0.5">地牢运营与弱网同步战术指挥台</p>
          </div>
        </div>

        <!-- Party Sprites Strip -->
        <div class="flex items-center justify-between px-3 py-2 mb-6 rounded-lg bg-obsidian/90 border border-border">
          <div class="flex items-center gap-2">
            <PixelSprite src="/sprites/char_1.png" alt="骑士" :size="22" />
            <PixelSprite src="/sprites/char_2.png" alt="游侠" :size="22" />
            <PixelSprite src="/sprites/char_3.png" alt="法师" :size="22" />
            <PixelSprite src="/sprites/char_4.png" alt="牧师" :size="22" />
            <PixelSprite src="/sprites/char_5.png" alt="圣骑士" :size="22" />
            <PixelSprite src="/sprites/char_6.png" alt="刺客" :size="22" />
          </div>
          <div class="flex items-center gap-1.5 text-[11px] font-mono text-slate-400">
            <Shield class="w-3.5 h-3.5 text-shield" />
            <span>INTERNAL ADMIN :37782</span>
          </div>
        </div>

        <form class="space-y-4" @submit.prevent="handleLogin">
          <div>
            <label class="block text-xs font-medium text-slate-300 mb-1.5">管理员账号</label>
            <div class="relative">
              <User class="pointer-events-none w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
              <input
                v-model="username"
                type="text"
                autocomplete="username"
                placeholder="默认账号：admin"
                class="ops-input w-full pl-10 pr-3 py-2.5"
                @input="errorMsg = ''"
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-medium text-slate-300 mb-1.5">访问密钥</label>
            <div class="relative">
              <Lock class="pointer-events-none w-4 h-4 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
              <input
                v-model="password"
                :type="showPassword ? 'text' : 'password'"
                autocomplete="current-password"
                placeholder="请输入 KNIGHT_ADMIN_PASSWORD"
                class="ops-input w-full pl-10 pr-10 py-2.5"
                @input="errorMsg = ''"
              />
              <button
                type="button"
                :aria-label="showPassword ? '隐藏访问密钥' : '显示访问密钥'"
                class="absolute right-3 top-1/2 -translate-y-1/2 text-slate-500 hover:text-slate-300 transition-colors focus:outline-none"
                @click="showPassword = !showPassword"
              >
                <EyeOff v-if="showPassword" class="w-4 h-4" />
                <Eye v-else class="w-4 h-4" />
              </button>
            </div>
            <p class="text-[11px] text-slate-500 mt-1.5 font-mono">
              提示：默认账号 <span class="text-slate-300">admin</span>，本地默认密钥 <span class="text-slate-300">knight-admin</span>（生产环境由 KNIGHT_ADMIN_PASSWORD 配置）
            </p>
          </div>

          <div
            v-if="errorMsg"
            class="flex items-start gap-2 p-3 rounded-lg bg-hp/15 border border-hp/40 text-xs text-hp"
          >
            <AlertCircle class="w-4 h-4 shrink-0 mt-0.5" />
            <span>{{ errorMsg }}</span>
          </div>

          <button
            type="submit"
            :disabled="loading"
            class="ops-btn-gold w-full py-2.5 text-sm mt-2"
          >
            <KeyRound class="w-4 h-4" />
            <span>{{ loading ? '正在验证身份...' : '接入运营指挥台' }}</span>
          </button>
        </form>
      </div>
    </div>
  </div>
</template>
