<template>
  <Layout>
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-6 sm:py-10">
      <div class="mb-6 sm:mb-8">
        <h1 class="text-2xl sm:text-3xl font-semibold tracking-[-0.025em] text-strong">管理中心</h1>
        <p class="text-sm text-muted mt-1">管理有声书库、制作音频与站点配置</p>
      </div>

      <!-- 核心功能卡片 -->
      <div class="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4 sm:gap-5 mb-10 sm:mb-12">
        <router-link
          to="/admin/albums"
          class="apple-card-interactive p-5 sm:p-6 flex items-center gap-4 group min-w-0"
        >
          <div class="w-12 h-12 rounded-[14px] bg-ink text-ink-fg flex items-center justify-center shrink-0">
            <svg class="w-6 h-6" fill="none" stroke="currentColor" stroke-width="1.8" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253"/>
            </svg>
          </div>
          <div class="flex-1 min-w-0">
            <h3 class="text-base sm:text-lg font-semibold text-strong group-hover:text-accent transition-colors truncate">
              专辑管理
            </h3>
            <p class="text-xs sm:text-sm text-muted truncate mt-0.5">添加、编辑专辑与管理章节</p>
          </div>
          <svg class="w-4 h-4 text-muted group-hover:text-strong group-hover:translate-x-0.5 transition-all shrink-0" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M9 5l7 7-7 7"/>
          </svg>
        </router-link>

        <router-link
          to="/admin/tts"
          class="apple-card-interactive p-5 sm:p-6 flex items-center gap-4 group min-w-0"
        >
          <div class="w-12 h-12 rounded-[14px] bg-accent text-white flex items-center justify-center shrink-0">
            <svg class="w-6 h-6" fill="none" stroke="currentColor" stroke-width="1.8" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M19 11a7 7 0 01-7 7m0 0a7 7 0 01-7-7m7 7v4m0 0H8m4 0h4m-4-8a3 3 0 01-3-3V5a3 3 0 116 0v6a3 3 0 01-3 3z"/>
            </svg>
          </div>
          <div class="flex-1 min-w-0">
            <h3 class="text-base sm:text-lg font-semibold text-strong group-hover:text-accent transition-colors truncate">
              TTS 有声书制作
            </h3>
            <p class="text-xs sm:text-sm text-muted truncate mt-0.5">文本或绘本 PDF 自动合成语音</p>
          </div>
          <svg class="w-4 h-4 text-muted group-hover:text-strong group-hover:translate-x-0.5 transition-all shrink-0" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M9 5l7 7-7 7"/>
          </svg>
        </router-link>

        <router-link
          to="/admin/settings"
          class="apple-card-interactive p-5 sm:p-6 flex items-center gap-4 group min-w-0 sm:col-span-2 lg:col-span-1"
        >
          <div class="w-12 h-12 rounded-[14px] bg-surface2 text-strong border border-edge/50 flex items-center justify-center shrink-0">
            <svg class="w-6 h-6" fill="none" stroke="currentColor" stroke-width="1.8" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"/>
              <path stroke-linecap="round" stroke-linejoin="round" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"/>
            </svg>
          </div>
          <div class="flex-1 min-w-0">
            <h3 class="text-base sm:text-lg font-semibold text-strong group-hover:text-accent transition-colors truncate">
              系统设置
            </h3>
            <p class="text-xs sm:text-sm text-muted truncate mt-0.5">站点品牌、Logo、API Key 与提示词</p>
          </div>
          <svg class="w-4 h-4 text-muted group-hover:text-strong group-hover:translate-x-0.5 transition-all shrink-0" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M9 5l7 7-7 7"/>
          </svg>
        </router-link>
      </div>

      <!-- 最近专辑 -->
      <section>
        <div class="flex items-baseline justify-between gap-4 pb-3 mb-5 border-b border-edge/40">
          <h2 class="text-lg sm:text-xl font-semibold text-strong">最近专辑</h2>
          <router-link to="/admin/albums" class="text-xs sm:text-sm font-medium text-accent hover:opacity-80 transition-opacity shrink-0">
            管理全部
          </router-link>
        </div>

        <div v-if="loading" class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-4 sm:gap-5">
          <div v-for="n in 4" :key="n" class="space-y-2">
            <div class="aspect-square rounded-[16px] bg-surface2 animate-pulse"></div>
            <div class="h-4 w-2/3 bg-surface2 rounded animate-pulse"></div>
          </div>
        </div>

        <div v-else-if="albums.length === 0" class="apple-card py-12 px-4 text-center">
          <p class="text-sm text-muted">暂无专辑</p>
        </div>

        <div v-else class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-4 sm:gap-5">
          <router-link
            v-for="album in albums.slice(0, 8)"
            :key="album.id"
            :to="`/admin/albums/${album.id}/chapters`"
            class="group block min-w-0"
          >
            <AlbumCover
              :album="album"
              size="md"
              rounded="rounded-[16px]"
              hover-zoom
              class="apple-cover-shadow mb-2.5"
            />
            <h4 class="text-sm font-medium text-strong truncate group-hover:text-accent transition-colors">
              {{ album.title }}
            </h4>
            <p class="text-xs text-muted truncate mt-0.5">点击管理章节</p>
          </router-link>
        </div>
      </section>
    </div>
  </Layout>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import Layout from '../components/Layout.vue'
import AlbumCover from '../components/AlbumCover.vue'
import api from '../services/api'

const albums = ref([])
const loading = ref(true)

onMounted(async () => {
  try {
    const response = await api.getAlbums()
    albums.value = response.data
  } catch (error) {
    console.error('Failed to load albums:', error)
  } finally {
    loading.value = false
  }
})
</script>
