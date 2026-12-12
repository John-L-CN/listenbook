<template>
  <div class="min-h-screen bg-gradient-to-br from-base via-base2 to-base flex items-center justify-center p-4">
    <div class="bg-surface/80 backdrop-blur-xl rounded-2xl p-8 w-full max-w-md border border-edge">
      <div class="text-center mb-8">
        <div class="w-16 h-16 bg-gradient-to-r from-pink-500 to-purple-600 rounded-2xl flex items-center justify-center mx-auto mb-4">
          <svg class="w-8 h-8 text-strong" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 15v2m-6 4h12a2 2 0 002-2v-6a2 2 0 00-2-2H6a2 2 0 00-2 2v6a2 2 0 002 2zm10-10V7a4 4 0 00-8 0v4h8z"/>
          </svg>
        </div>
        <h1 class="text-2xl font-bold text-strong mb-2">后台管理登录</h1>
        <p class="text-muted">请输入管理密码</p>
      </div>

      <form @submit.prevent="handleLogin" class="space-y-6">
        <div>
          <label class="block text-sm font-medium text-strong2 mb-2">密码</label>
          <input
            v-model="password"
            type="password"
            required
            class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500"
            placeholder="请输入管理密码"
          />
        </div>

        <div v-if="error" class="bg-red-500/20 border border-red-500/50 rounded-xl p-3 text-red-400 text-sm text-center">
          {{ error }}
        </div>

        <button
          type="submit"
          :disabled="loading"
          class="w-full py-3 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity disabled:opacity-50"
        >
          {{ loading ? '登录中...' : '登录' }}
        </button>
      </form>

      <div class="mt-6 text-center">
        <router-link to="/" class="text-muted hover:text-strong transition-colors text-sm">
          返回首页
        </router-link>
      </div>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import api from '../services/api'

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
