<template>
  <div class="min-h-screen min-h-[100dvh] w-full bg-base flex items-center justify-center px-4 py-8">
    <div class="apple-card w-full max-w-[400px] p-6 sm:p-10">
      <div class="text-center mb-7">
        <div class="w-12 h-12 rounded-[14px] bg-ink text-ink-fg flex items-center justify-center mx-auto mb-5 shadow-sm">
          <svg class="w-5 h-5" fill="none" stroke="currentColor" stroke-width="1.9" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z"/>
          </svg>
        </div>
        <h1 class="text-2xl font-semibold tracking-[-0.02em] text-strong mb-1.5">后台管理</h1>
        <p class="text-sm text-muted">输入访问密码以继续</p>
      </div>

      <div
        v-if="accessState.isDefault"
        class="mb-5 rounded-[12px] bg-warning/10 border border-warning/30 px-3.5 py-2.5 text-xs text-strong2 leading-relaxed"
      >
        首次使用默认访问密码
        <code class="font-mono font-semibold text-strong">{{ accessState.defaultPassword || 'listenbook' }}</code>
        ；登录后可在「系统设置 → 访问控制」修改或关闭访问密码。
      </div>

      <form @submit.prevent="handleLogin" class="space-y-5">
        <div>
          <label class="block text-xs font-medium text-strong2 mb-1.5">访问密码</label>
          <input
            v-model="password"
            type="password"
            required
            autocomplete="current-password"
            class="apple-input"
            placeholder="请输入访问密码"
          />
        </div>

        <div
          v-if="error"
          class="bg-danger/10 border border-danger/25 rounded-[12px] px-3.5 py-2.5 text-danger text-xs sm:text-sm text-center font-medium"
        >
          {{ error }}
        </div>

        <button
          type="submit"
          :disabled="loading"
          class="apple-btn-ink w-full !py-3 !text-[15px]"
        >
          {{ loading ? '验证中…' : '登录' }}
        </button>
      </form>

      <div class="mt-6 text-center">
        <router-link to="/" class="text-accent hover:opacity-80 transition-opacity text-sm font-medium">
          返回有声书库
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import api from '../services/api'
import { accessState } from '../stores/access'

const router = useRouter()
const route = useRoute()
const password = ref('')
const loading = ref(false)
const error = ref('')

const handleLogin = async () => {
  loading.value = true
  error.value = ''

  try {
    const res = await api.auth(password.value)
    if (res.data?.success && res.data?.token) {
      localStorage.setItem('auth_token', res.data.token)
      const redirect = typeof route.query.redirect === 'string' ? route.query.redirect : '/admin'
      // 只允许站内相对路径，避免开放重定向
      router.push(redirect.startsWith('/') ? redirect : '/admin')
    } else {
      error.value = '登录失败，请重试'
    }
  } catch (err) {
    const remaining = err.response?.data?.remaining_attempt
    if (err.response?.status === 429) {
      error.value = err.response?.data?.error || '尝试次数过多，请稍后再试'
    } else if (typeof remaining === 'number') {
      error.value = `密码错误，还可尝试 ${remaining} 次`
    } else {
      error.value = err.response?.data?.error || '登录失败，请重试'
    }
  } finally {
    loading.value = false
  }
}
</script>
