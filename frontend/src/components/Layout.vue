<template>
  <div class="flex flex-col min-h-screen bg-gradient-to-br from-base via-base2 to-base">
    <header class="sticky top-0 z-40 bg-header backdrop-blur-2xl border-b border-edge">
      <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        <div class="flex items-center justify-between h-16 sm:h-20">
          <div class="flex items-center gap-2 sm:gap-4 min-w-0">
            <router-link to="/" class="flex items-center gap-2 sm:gap-3 group shrink-0">
              <div class="relative">
                <div class="absolute -inset-1 bg-gradient-to-r from-pink-500 to-purple-600 rounded-2xl blur opacity-60 group-hover:opacity-100 transition-opacity"></div>
                <div class="relative w-9 h-9 sm:w-12 sm:h-12 rounded-xl overflow-hidden bg-gradient-to-br from-pink-500 to-purple-600 flex items-center justify-center shadow-lg">
                  <img
                    v-if="site.logo"
                    :src="site.logo"
                    :alt="site.name"
                    class="w-full h-full object-cover"
                  />
                  <svg v-else class="w-5 h-5 sm:w-7 sm:h-7 text-strong" fill="currentColor" viewBox="0 0 20 20">
                    <path d="M18 3a1 1 0 00-1.196-.98l-10 2A1 1 0 006 5v9.114A4.369 4.369 0 005 14c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V7.82l8-1.6v5.894A4.37 4.37 0 0015 12c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V3z"/>
                  </svg>
                </div>
              </div>
              <div class="min-w-0">
                <span class="text-base sm:text-2xl font-bold bg-gradient-to-r from-strong to-strong2 bg-clip-text text-transparent truncate block">{{ site.name }}</span>
                <p v-if="site.subtitle" class="text-[10px] sm:text-xs text-muted -mt-0.5 sm:-mt-1 hidden sm:block truncate">{{ site.subtitle }}</p>
              </div>
            </router-link>
          </div>
          <div class="flex items-center gap-1 sm:gap-2 shrink-0">
            <nav class="flex items-center gap-1 sm:gap-2">
              <router-link 
                to="/" 
                class="px-2.5 sm:px-5 py-2 sm:py-2.5 rounded-full text-[11px] sm:text-sm font-medium transition-all duration-200 whitespace-nowrap"
                :class="$route.path === '/' ? 'bg-nav-active text-strong' : 'text-muted hover:text-strong hover:bg-nav-hover'"
              >
                首页
              </router-link>
              <router-link 
                to="/admin/tts"
                class="px-2.5 sm:px-5 py-2 sm:py-2.5 rounded-full text-[11px] sm:text-sm font-medium transition-all duration-200 whitespace-nowrap"
                :class="$route.path === '/admin/tts' ? 'bg-nav-active text-strong' : 'text-muted hover:text-strong hover:bg-nav-hover'"
              >
                TTS制作
              </router-link>
              <router-link 
                to="/admin" 
                class="px-2.5 sm:px-5 py-2 sm:py-2.5 rounded-full text-[11px] sm:text-sm font-medium transition-all duration-200 whitespace-nowrap"
                :class="$route.path.startsWith('/admin') && $route.path !== '/admin/tts' ? 'bg-nav-active text-strong' : 'text-muted hover:text-strong hover:bg-nav-hover'"
              >
                后台
              </router-link>
            </nav>
            <button
              @click="toggleTheme"
              class="w-8 h-8 sm:w-10 sm:h-10 flex items-center justify-center rounded-full text-muted hover:text-strong hover:bg-nav-hover transition-all duration-200 shrink-0"
              :title="isDark ? '切换到浅色模式' : '切换到深色模式'"
              aria-label="切换主题"
            >
              <svg v-if="isDark" class="w-4 h-4 sm:w-5 sm:h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 3v1m0 16v1m9-9h-1M4 12H3m15.364 6.364l-.707-.707M6.343 6.343l-.707-.707m12.728 0l-.707.707M6.343 17.657l-.707.707M16 12a4 4 0 11-8 0 4 4 0 018 0z"/>
              </svg>
              <svg v-else class="w-4 h-4 sm:w-5 sm:h-5" fill="currentColor" viewBox="0 0 24 24">
                <path d="M21 12.79A9 9 0 1111.21 3 7 7 0 0021 12.79z"/>
              </svg>
            </button>
          </div>
        </div>
      </div>
    </header>

    <main class="flex-1 pb-32">
      <slot></slot>
    </main>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { site, loadSite } from '../stores/site'

const THEME_KEY = 'listenbook_theme'
const isDark = ref(true)

const applyTheme = (dark) => {
  document.documentElement.setAttribute('data-theme', dark ? 'dark' : 'light')
  try {
    localStorage.setItem(THEME_KEY, dark ? 'dark' : 'light')
  } catch (e) { /* ignore */ }
}

const toggleTheme = () => {
  isDark.value = !isDark.value
  applyTheme(isDark.value)
}

onMounted(() => {
  loadSite()
  let saved = 'dark'
  try {
    saved = localStorage.getItem(THEME_KEY) || 'dark'
  } catch (e) { /* ignore */ }
  isDark.value = saved !== 'light'
  applyTheme(isDark.value)
})
</script>
