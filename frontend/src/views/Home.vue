<template>
  <Layout>
    <div class="w-full max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 pt-7 sm:pt-12 pb-10">
      <!-- 极简编辑感头部与 Spotlight 搜索栏 -->
      <section class="text-center max-w-2xl mx-auto mb-8 sm:mb-12">
        <p class="text-[11px] sm:text-xs font-medium tracking-[0.16em] uppercase text-muted mb-2">
          {{ site.subtitle || '有声书库' }}
        </p>
        <h1 class="text-[28px] sm:text-[42px] lg:text-[48px] font-semibold tracking-[-0.035em] text-strong leading-[1.12] break-words">
          {{ site.name }}
        </h1>

        <div class="mt-5 sm:mt-7 max-w-xl mx-auto">
          <div class="relative flex items-center bg-surface border border-edge/55 rounded-full shadow-sm focus-within:border-accent focus-within:ring-4 focus-within:ring-accent/15 transition-all duration-200">
            <svg class="w-[18px] h-[18px] text-muted ml-4 shrink-0 pointer-events-none" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M21 21l-5.2-5.2m1.7-4.3a6 6 0 11-12 0 6 6 0 0112 0z"/>
            </svg>
            <input
              v-model="searchKeyword"
              @keyup.enter="handleSearch"
              type="text"
              placeholder="搜索有声书或章节..."
              aria-label="搜索有声书或章节"
              class="w-full pl-3 pr-10 py-3 sm:py-3.5 bg-transparent text-[15px] text-strong placeholder:text-muted/75 focus:outline-none min-w-0"
            />
            <button
              v-if="searchKeyword"
              @click="clearSearch"
              class="absolute right-3 w-7 h-7 flex items-center justify-center rounded-full text-muted hover:text-strong hover:bg-nav-hover transition-colors"
              aria-label="清除搜索"
            >
              <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"/>
              </svg>
            </button>
          </div>
        </div>
      </section>

      <!-- 继续收听轻卡片（有历史/当前播放记录时展示） -->
      <section
        v-if="!showSearchResults && !loading && playerStore.state.currentChapter && playerStore.state.currentAlbum"
        class="max-w-2xl mx-auto mb-8 sm:mb-10"
      >
        <div class="apple-card p-3.5 sm:p-4 flex items-center gap-3.5 sm:gap-4">
          <router-link :to="`/album/${playerStore.state.currentAlbum.id}`" class="w-12 h-12 sm:w-14 sm:h-14 shrink-0 block">
            <AlbumCover
              :album="playerStore.state.currentAlbum"
              size="sm"
              rounded="rounded-[12px]"
            />
          </router-link>
          <div class="flex-1 min-w-0">
            <div class="flex items-center gap-1.5 text-[11px] font-medium text-accent">
              <span class="w-1.5 h-1.5 rounded-full bg-accent" :class="{ 'animate-pulse': playerStore.state.isPlaying }"></span>
              <span>{{ playerStore.state.isPlaying ? '正在播放' : '继续收听' }}</span>
            </div>
            <h2 class="text-sm sm:text-[15px] font-semibold text-strong truncate mt-0.5">
              {{ playerStore.state.currentChapter.title }}
            </h2>
            <p class="text-xs text-muted truncate">
              {{ playerStore.state.currentAlbum.title }}
            </p>
          </div>
          <router-link
            :to="`/album/${playerStore.state.currentAlbum.id}`"
            class="apple-btn-secondary !px-3.5 !py-2 !text-xs shrink-0"
          >
            进入专辑
          </router-link>
        </div>
      </section>

      <!-- 搜索加载态 -->
      <div v-if="searching" class="py-20 flex flex-col items-center justify-center gap-3">
        <div class="w-7 h-7 border-2 border-edge border-t-accent rounded-full animate-spin"></div>
        <p class="text-xs text-muted">正在检索书库…</p>
      </div>

      <!-- 搜索结果视图 -->
      <section v-else-if="showSearchResults" class="space-y-10">
        <div class="flex flex-wrap items-center justify-between gap-2 pb-3 border-b border-edge/40">
          <div class="flex items-baseline gap-2.5">
            <h2 class="text-xl sm:text-2xl font-semibold tracking-[-0.02em] text-strong">搜索结果</h2>
            <span class="text-xs sm:text-sm text-muted tabular-nums">
              {{ searchResults.albums.length + searchResults.chapters.length }} 条匹配
            </span>
          </div>
          <button @click="clearSearch" class="text-xs sm:text-sm font-medium text-accent hover:opacity-80 transition-opacity">
            返回全部书库
          </button>
        </div>

        <div v-if="searchResults.albums.length > 0">
          <h3 class="text-xs font-semibold uppercase tracking-[0.12em] text-muted mb-4">
            相关专辑（{{ searchResults.albums.length }}）
          </h3>
          <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 2xl:grid-cols-6 gap-x-4 gap-y-6 sm:gap-x-5 sm:gap-y-8 lg:gap-x-6 lg:gap-y-10">
            <router-link
              v-for="album in searchResults.albums"
              :key="album.id"
              :to="`/album/${album.id}`"
              class="group block min-w-0"
            >
              <div class="relative mb-2.5 sm:mb-3">
                <AlbumCover
                  :album="album"
                  size="md"
                  rounded="rounded-[16px] sm:rounded-[18px]"
                  hover-zoom
                  class="apple-cover-shadow"
                />
                <div class="hidden sm:flex absolute right-2.5 bottom-2.5 w-9 h-9 rounded-full apple-glass bg-surface/85 text-strong items-center justify-center shadow-md opacity-0 translate-y-1 group-hover:opacity-100 group-hover:translate-y-0 transition-all duration-200 ring-1 ring-inset ring-strong/10">
                  <svg class="w-4 h-4 ml-0.5" fill="currentColor" viewBox="0 0 20 20">
                    <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                  </svg>
                </div>
              </div>
              <h3 class="text-[14px] sm:text-[15px] font-semibold text-strong truncate group-hover:text-accent transition-colors leading-snug">
                {{ album.title }}
              </h3>
              <p class="text-xs text-muted truncate mt-0.5">
                {{ album.description || '有声故事集' }}
              </p>
            </router-link>
          </div>
        </div>

        <div v-if="searchResults.chapters.length > 0">
          <h3 class="text-xs font-semibold uppercase tracking-[0.12em] text-muted mb-4">
            相关章节（{{ searchResults.chapters.length }}）
          </h3>
          <div class="apple-card overflow-hidden divide-y divide-edge/40">
            <router-link
              v-for="chapter in searchResults.chapters"
              :key="chapter.id"
              :to="{ path: `/album/${chapter.album_id}`, query: { chapterId: chapter.id } }"
              class="flex items-center gap-3.5 sm:gap-4 px-4 sm:px-5 py-3.5 hover:bg-nav-hover transition-colors group"
            >
              <div class="w-9 h-9 rounded-full bg-surface2 flex items-center justify-center text-strong2 group-hover:bg-accent group-hover:text-white transition-colors shrink-0">
                <svg class="w-4 h-4 ml-0.5" fill="currentColor" viewBox="0 0 20 20">
                  <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                </svg>
              </div>
              <div class="flex-1 min-w-0">
                <h4 class="text-sm sm:text-[15px] font-medium text-strong group-hover:text-accent transition-colors truncate">
                  {{ chapter.title }}
                </h4>
                <p class="text-xs text-muted truncate mt-0.5">
                  专辑：{{ chapter.album?.title || '未知专辑' }}
                </p>
              </div>
              <svg class="w-4 h-4 text-muted group-hover:text-strong shrink-0 transition-colors" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M9 5l7 7-7 7"/>
              </svg>
            </router-link>
          </div>
        </div>

        <div v-if="searchResults.albums.length === 0 && searchResults.chapters.length === 0" class="apple-card max-w-md mx-auto p-10 text-center">
          <svg class="w-10 h-10 text-muted mx-auto mb-3 opacity-60" fill="none" stroke="currentColor" stroke-width="1.5" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M21 21l-5.2-5.2m1.7-4.3a6 6 0 11-12 0 6 6 0 0112 0z"/>
          </svg>
          <p class="text-base font-medium text-strong">未找到匹配内容</p>
          <p class="text-xs text-muted mt-1">换个关键词试试</p>
        </div>
      </section>

      <!-- 首屏骨架屏加载态 -->
      <section v-else-if="loading">
        <div class="flex items-baseline justify-between pb-3 mb-6 border-b border-edge/40">
          <div class="h-6 w-28 bg-surface2 rounded-lg animate-pulse"></div>
          <div class="h-4 w-16 bg-surface2 rounded-lg animate-pulse"></div>
        </div>
        <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 2xl:grid-cols-6 gap-x-4 gap-y-6 sm:gap-x-5 sm:gap-y-8 lg:gap-x-6 lg:gap-y-10">
          <div v-for="n in 10" :key="n" class="space-y-2.5">
            <div class="aspect-square rounded-[16px] sm:rounded-[18px] bg-surface2 animate-pulse"></div>
            <div class="h-4 w-3/4 bg-surface2 rounded animate-pulse"></div>
            <div class="h-3 w-1/2 bg-surface2 rounded animate-pulse"></div>
          </div>
        </div>
      </section>

      <!-- 空书库 -->
      <section v-else-if="albums.length === 0" class="py-12">
        <div class="apple-card max-w-md mx-auto p-8 sm:p-10 text-center">
          <div class="w-14 h-14 rounded-2xl bg-surface2 flex items-center justify-center mx-auto mb-5 text-muted">
            <svg class="w-7 h-7" fill="none" stroke="currentColor" stroke-width="1.6" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253"/>
            </svg>
          </div>
          <h3 class="text-xl font-semibold text-strong mb-2">书库暂无专辑</h3>
          <p class="text-sm text-muted mb-6">前往后台添加第一本有声书，或使用 TTS 制作故事音频</p>
          <router-link to="/admin" class="apple-btn-ink !px-6 !py-2.5">
            前往后台添加
          </router-link>
        </div>
      </section>

      <!-- 书架网格 -->
      <section v-else>
        <div class="flex items-baseline justify-between gap-4 pb-3 mb-5 sm:mb-7 border-b border-edge/40">
          <h2 class="text-xl sm:text-2xl font-semibold tracking-[-0.02em] text-strong">全部有声书</h2>
          <span class="text-xs sm:text-sm text-muted tabular-nums shrink-0">{{ albums.length }} 部作品</span>
        </div>

        <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 2xl:grid-cols-6 gap-x-4 gap-y-6 sm:gap-x-5 sm:gap-y-8 lg:gap-x-6 lg:gap-y-10">
          <router-link
            v-for="album in albums"
            :key="album.id"
            :to="`/album/${album.id}`"
            class="group block min-w-0"
          >
            <div class="relative mb-2.5 sm:mb-3">
              <AlbumCover
                :album="album"
                size="md"
                rounded="rounded-[16px] sm:rounded-[18px]"
                hover-zoom
                class="apple-cover-shadow"
              />
              <div class="hidden sm:flex absolute right-2.5 bottom-2.5 w-9 h-9 rounded-full apple-glass bg-surface/85 text-strong items-center justify-center shadow-md opacity-0 translate-y-1 group-hover:opacity-100 group-hover:translate-y-0 transition-all duration-200 ring-1 ring-inset ring-strong/10">
                <svg class="w-4 h-4 ml-0.5" fill="currentColor" viewBox="0 0 20 20">
                  <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                </svg>
              </div>
            </div>
            <h3
              class="text-[14px] sm:text-[15px] font-semibold text-strong truncate group-hover:text-accent transition-colors leading-snug"
              :title="album.title"
            >
              {{ album.title }}
            </h3>
            <p class="text-xs text-muted truncate mt-0.5" :title="album.description || ''">
              {{ album.description || '有声故事集' }}
            </p>
          </router-link>
        </div>
      </section>
    </div>
  </Layout>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import Layout from '../components/Layout.vue'
import AlbumCover from '../components/AlbumCover.vue'
import api from '../services/api'
import { site } from '../stores/site'
import playerStore from '../stores/player'

const albums = ref([])
const loading = ref(true)
const searching = ref(false)
const searchKeyword = ref('')
const searchResults = ref({ albums: [], chapters: [] })
const hasSearched = ref(false)

const showSearchResults = computed(() => hasSearched.value && searchKeyword.value.length > 0)

let debounceTimer = null

const performSearch = async () => {
  if (!searchKeyword.value.trim()) {
    searchResults.value = { albums: [], chapters: [] }
    return
  }

  searching.value = true
  try {
    const response = await api.search(searchKeyword.value)
    searchResults.value = response.data
    hasSearched.value = true
  } catch (error) {
    console.error('Search failed:', error)
    searchResults.value = { albums: [], chapters: [] }
  } finally {
    searching.value = false
  }
}

const handleSearch = async () => {
  if (debounceTimer) {
    clearTimeout(debounceTimer)
  }
  await performSearch()
}

const clearSearch = () => {
  searchKeyword.value = ''
  searchResults.value = { albums: [], chapters: [] }
  hasSearched.value = false
  if (debounceTimer) {
    clearTimeout(debounceTimer)
  }
}

// 监听搜索关键词变化，自动搜索（防抖 300ms）
watch(searchKeyword, (newKeyword) => {
  if (debounceTimer) {
    clearTimeout(debounceTimer)
  }

  if (!newKeyword.trim()) {
    searchResults.value = { albums: [], chapters: [] }
    hasSearched.value = false
    return
  }

  hasSearched.value = true
  debounceTimer = setTimeout(() => {
    performSearch()
  }, 300)
})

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
