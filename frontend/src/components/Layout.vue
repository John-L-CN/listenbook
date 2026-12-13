<template>
  <div class="flex flex-col min-h-screen min-h-[100dvh] w-full bg-base">
    <header class="sticky top-0 z-40 apple-glass bg-header/80 border-b border-edge/40 pt-[env(safe-area-inset-top)]">
      <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
        <!-- 主导航行 -->
        <div class="flex items-center justify-between gap-3 h-14 sm:h-16">
          <!-- 左侧品牌标识 -->
          <div class="flex items-center min-w-0 sm:flex-1">
            <router-link to="/" class="flex items-center gap-2.5 sm:gap-3 min-w-0 group">
              <div class="w-8 h-8 sm:w-9 sm:h-9 rounded-[10px] overflow-hidden flex items-center justify-center shrink-0 transition-transform duration-200 group-hover:scale-[1.03]">
                <img
                  v-if="site.logo"
                  :src="site.logo"
                  :alt="site.name"
                  class="w-full h-full object-cover ring-1 ring-inset ring-strong/10 rounded-[10px]"
                />
                <div v-else class="w-full h-full bg-ink text-ink-fg flex items-center justify-center shadow-sm">
                  <svg class="w-4 h-4 sm:w-[18px] sm:h-[18px]" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                    <rect x="4" y="9" width="2.8" height="6" rx="1.4" opacity="0.72" />
                    <rect x="9.2" y="5" width="2.8" height="14" rx="1.4" />
                    <rect x="14.4" y="7" width="2.8" height="10" rx="1.4" />
                    <rect x="19.6" y="10" width="2.8" height="4" rx="1.4" opacity="0.72" />
                  </svg>
                </div>
              </div>
              <div class="min-w-0">
                <span class="text-[15px] sm:text-[17px] font-semibold tracking-[-0.02em] text-strong truncate block leading-tight">
                  {{ site.name }}
                </span>
                <p v-if="site.subtitle" class="hidden md:block text-[11px] text-muted truncate mt-0.5 leading-none">
                  {{ site.subtitle }}
                </p>
              </div>
            </router-link>
          </div>

          <!-- 平板及桌面端分段胶囊导航（绝对居中） -->
          <nav class="hidden sm:flex items-center gap-1 bg-surface2/80 p-1 rounded-full border border-edge/35 shrink-0" aria-label="主导航">
            <router-link
              to="/"
              class="px-4 py-1.5 rounded-full text-[13px] font-medium transition-all duration-200 whitespace-nowrap"
              :class="$route.path === '/' ? 'bg-surface text-strong shadow-sm' : 'text-muted hover:text-strong'"
            >
              首页
            </router-link>
            <router-link
              to="/admin/tts"
              class="px-4 py-1.5 rounded-full text-[13px] font-medium transition-all duration-200 whitespace-nowrap"
              :class="$route.path === '/admin/tts' ? 'bg-surface text-strong shadow-sm' : 'text-muted hover:text-strong'"
            >
              TTS 制作
            </router-link>
            <router-link
              to="/admin"
              class="px-4 py-1.5 rounded-full text-[13px] font-medium transition-all duration-200 whitespace-nowrap"
              :class="$route.path.startsWith('/admin') && $route.path !== '/admin/tts' ? 'bg-surface text-strong shadow-sm' : 'text-muted hover:text-strong'"
            >
              后台管理
            </router-link>
          </nav>

          <!-- 右侧主题切换 -->
          <div class="flex items-center justify-end gap-2 shrink-0 sm:flex-1">
            <button
              @click="toggleTheme"
              class="w-8 h-8 sm:w-9 sm:h-9 flex items-center justify-center rounded-full text-muted hover:text-strong hover:bg-nav-hover transition-colors"
              :title="isDark ? '切换到浅色模式' : '切换到深色模式'"
              aria-label="切换主题"
            >
              <svg v-if="isDark" class="w-[18px] h-[18px]" fill="none" stroke="currentColor" stroke-width="1.8" viewBox="0 0 24 24">
                <circle cx="12" cy="12" r="4" />
                <path stroke-linecap="round" d="M12 2v2m0 16v2M4.93 4.93l1.41 1.41m11.32 11.32l1.41 1.41M2 12h2m16 0h2M4.93 19.07l1.41-1.41m11.32-11.32l1.41-1.41" />
              </svg>
              <svg v-else class="w-[17px] h-[17px]" fill="none" stroke="currentColor" stroke-width="1.8" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M20.354 15.354A9 9 0 018.646 3.646 9.003 9.003 0 0012 21a9.003 9.003 0 008.354-5.646z" />
              </svg>
            </button>
          </div>
        </div>

        <!-- 手机端全宽 iOS 分段导航（避免窄屏挤压品牌或溢出） -->
        <nav class="sm:hidden pb-2.5" aria-label="移动端主导航">
          <div class="grid grid-cols-3 gap-1 bg-surface2/80 p-1 rounded-full border border-edge/35">
            <router-link
              to="/"
              class="py-1.5 rounded-full text-center text-xs font-medium transition-all duration-200 truncate px-1"
              :class="$route.path === '/' ? 'bg-surface text-strong shadow-sm' : 'text-muted hover:text-strong'"
            >
              首页
            </router-link>
            <router-link
              to="/admin/tts"
              class="py-1.5 rounded-full text-center text-xs font-medium transition-all duration-200 truncate px-1"
              :class="$route.path === '/admin/tts' ? 'bg-surface text-strong shadow-sm' : 'text-muted hover:text-strong'"
            >
              TTS 制作
            </router-link>
            <router-link
              to="/admin"
              class="py-1.5 rounded-full text-center text-xs font-medium transition-all duration-200 truncate px-1"
              :class="$route.path.startsWith('/admin') && $route.path !== '/admin/tts' ? 'bg-surface text-strong shadow-sm' : 'text-muted hover:text-strong'"
            >
              后台管理
            </router-link>
          </div>
        </nav>
      </div>
    </header>

    <main class="flex-1 w-full min-w-0 pb-36 sm:pb-32">
      <slot></slot>
    </main>
  </div>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { site, loadSite } from '../stores/site'

const THEME_KEY = 'listenbook_theme'
const isDark = ref(false)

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
  let saved = 'light'
  try {
    saved = localStorage.getItem(THEME_KEY) || 'light'
  } catch (e) { /* ignore */ }
  isDark.value = saved === 'dark'
  applyTheme(isDark.value)
})
</script>
