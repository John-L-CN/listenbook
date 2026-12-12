<template>
  <Layout>
    <div class="min-h-screen">
      <div class="relative overflow-hidden">
        <div class="absolute inset-0 bg-gradient-to-b from-pink-500/10 via-transparent to-transparent"></div>
        <div class="absolute top-0 left-1/2 -translate-x-1/2 w-[800px] h-[800px] bg-gradient-to-r from-pink-500/20 to-purple-600/20 rounded-full blur-3xl opacity-30 -z-10"></div>
        
        <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-12">
          <div class="text-center mb-12">
            <h1 class="text-4xl sm:text-5xl md:text-6xl lg:text-7xl font-bold text-strong mb-4 sm:mb-6">
              <span class="bg-gradient-to-r from-pink-400 via-purple-400 to-purple-500 bg-clip-text text-transparent">{{ site.name }}</span>
            </h1>
            <p class="text-xl text-muted max-w-2xl mx-auto mb-8">
              {{ site.subtitle || '陪孩子快乐听书' }}
            </p>
            
            <div class="max-w-2xl mx-auto">
              <div class="relative">
                <svg class="absolute left-4 top-1/2 -translate-y-1/2 w-6 h-6 text-muted" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 21l-6-6m2-5a7 7 0 11-14 0 7 7 0 0114 0z"/>
                </svg>
                <input
                  v-model="searchKeyword"
                  @keyup.enter="handleSearch"
                  type="text"
                  placeholder="搜索专辑或章节..."
                  class="w-full pl-14 pr-6 py-4 bg-surface/70 border border-edge/50 rounded-2xl text-strong placeholder-muted focus:outline-none focus:ring-2 focus:ring-pink-500/50 focus:border-pink-500/50 transition-all"
                />
                <button
                  v-if="searchKeyword"
                  @click="clearSearch"
                  class="absolute right-4 top-1/2 -translate-y-1/2 p-1 text-muted hover:text-strong transition-colors"
                >
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/>
                  </svg>
                </button>
              </div>
            </div>
          </div>

          <div v-if="searching" class="flex items-center justify-center py-32">
            <div class="relative">
              <div class="w-20 h-20 border-4 border-pink-500/20 rounded-full"></div>
              <div class="w-20 h-20 border-4 border-transparent border-t-pink-500 rounded-full animate-spin absolute top-0 left-0"></div>
            </div>
          </div>

          <div v-else-if="showSearchResults">
            <div class="mb-12">
              <div class="flex items-center gap-2 mb-6">
                <h2 class="text-2xl font-bold text-strong">搜索结果</h2>
                <span class="text-muted">
                  {{ searchResults.albums.length + searchResults.chapters.length }} 条结果
                </span>
              </div>
              
              <div v-if="searchResults.albums.length > 0" class="mb-10">
                <h3 class="text-lg font-semibold text-pink-400 mb-4 flex items-center gap-2">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253"/>
                  </svg>
                  专辑 ({{ searchResults.albums.length }})
                </h3>
                <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 gap-6">
                  <router-link
                    v-for="album in searchResults.albums"
                    :key="album.id"
                    :to="`/album/${album.id}`"
                    class="group"
                  >
                    <div class="relative aspect-square rounded-2xl overflow-hidden mb-4">
                      <div class="absolute inset-0 bg-gradient-to-t from-black/80 via-black/20 to-transparent opacity-0 group-hover:opacity-100 transition-opacity duration-300 z-10"></div>
                      <img
                        :src="album.cover_path || album.coverPath || defaultCover"
                        :alt="album.title"
                        class="w-full h-full object-cover transform group-hover:scale-110 transition-transform duration-500"
                      />
                      <div class="absolute inset-0 flex items-center justify-center opacity-0 group-hover:opacity-100 transition-opacity duration-300 z-20">
                        <div class="w-16 h-16 bg-pink-500 rounded-full flex items-center justify-center shadow-2xl shadow-pink-500/50 transform scale-75 group-hover:scale-100 transition-transform duration-300">
                          <svg class="w-8 h-8 text-strong ml-1" fill="currentColor" viewBox="0 0 20 20">
                            <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                          </svg>
                        </div>
                      </div>
                    </div>
                    <h3 class="text-strong font-semibold truncate group-hover:text-pink-400 transition-colors text-center">{{ album.title }}</h3>
                  </router-link>
                </div>
              </div>
              
              <div v-if="searchResults.chapters.length > 0">
                <h3 class="text-lg font-semibold text-purple-400 mb-4 flex items-center gap-2">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 19V6l12-3v13M9 19c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zm12-3c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zM9 10l12-3"/>
                  </svg>
                  章节 ({{ searchResults.chapters.length }})
                </h3>
                <div class="space-y-3">
                  <router-link
                    v-for="chapter in searchResults.chapters"
                    :key="chapter.id"
                    :to="{ path: `/album/${chapter.album_id}`, query: { chapterId: chapter.id } }"
                    class="group block"
                  >
                    <div class="flex items-center gap-4 p-4 bg-surface/50 rounded-xl border border-edge/50 hover:bg-surface2/50 hover:border-purple-500/50 transition-all">
                      <div class="w-12 h-12 bg-gradient-to-br from-purple-500 to-pink-500 rounded-lg flex items-center justify-center flex-shrink-0">
                        <svg class="w-6 h-6 text-strong" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M14.752 11.168l-3.197-2.132A1 1 0 0010 9.87v4.263a1 1 0 001.555.832l3.197-2.132a1 1 0 000-1.664z"/>
                          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M21 12a9 9 0 11-18 0 9 9 0 0118 0z"/>
                        </svg>
                      </div>
                      <div class="flex-1 min-w-0">
                        <h4 class="text-strong font-medium group-hover:text-purple-400 transition-colors truncate">{{ chapter.title }}</h4>
                        <p class="text-sm text-muted truncate">所属专辑: {{ chapter.album?.title || '未知专辑' }}</p>
                      </div>
                      <svg class="w-5 h-5 text-muted group-hover:text-purple-400 transition-colors" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                        <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5l7 7-7 7"/>
                      </svg>
                    </div>
                  </router-link>
                </div>
              </div>
              
              <div v-if="searchResults.albums.length === 0 && searchResults.chapters.length === 0" class="text-center py-16">
                <div class="text-muted text-lg">未找到相关结果</div>
              </div>
            </div>
          </div>

          <div v-else-if="loading" class="flex items-center justify-center py-32">
            <div class="relative">
              <div class="w-20 h-20 border-4 border-pink-500/20 rounded-full"></div>
              <div class="w-20 h-20 border-4 border-transparent border-t-pink-500 rounded-full animate-spin absolute top-0 left-0"></div>
            </div>
          </div>

          <div v-else-if="albums.length === 0" class="text-center py-32">
            <div class="relative inline-block mb-8">
              <div class="absolute inset-0 bg-gradient-to-r from-pink-500 to-purple-600 rounded-3xl blur-2xl opacity-20"></div>
              <div class="relative bg-surface/50 backdrop-blur-sm rounded-3xl p-12 border border-edge/50">
                <svg class="w-24 h-24 text-muted mx-auto mb-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="1.5" d="M12 6.253v13m0-13C10.832 5.477 9.246 5 7.5 5S4.168 5.477 3 6.253v13C4.168 18.477 5.754 18 7.5 18s3.332.477 4.5 1.253m0-13C13.168 5.477 14.754 5 16.5 5c1.747 0 3.332.477 4.5 1.253v13C19.832 18.477 18.247 18 16.5 18c-1.746 0-3.332.477-4.5 1.253"/>
                </svg>
                <h3 class="text-2xl font-bold text-strong mb-3">暂无专辑</h3>
                <p class="text-muted mb-8">开始上传您的第一本有声书吧</p>
                <router-link 
                  to="/admin" 
                  class="inline-flex items-center gap-2 bg-gradient-to-r from-pink-500 to-purple-600 text-strong px-8 py-3 rounded-full font-medium hover:opacity-90 transition-opacity"
                >
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 4v16m8-8H4"/>
                  </svg>
                  添加专辑
                </router-link>
              </div>
            </div>
          </div>

          <div v-else>
            <div class="flex items-center justify-between mb-8">
              <h2 class="text-2xl font-bold text-strong">我的收藏</h2>
              <span class="text-muted">{{ albums.length }} 张专辑</span>
            </div>
            
            <div class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6 gap-6">
              <router-link
                v-for="album in albums"
                :key="album.id"
                :to="`/album/${album.id}`"
                class="group"
              >
                <div class="relative aspect-square rounded-2xl overflow-hidden mb-4">
                  <div class="absolute inset-0 bg-gradient-to-t from-black/80 via-black/20 to-transparent opacity-0 group-hover:opacity-100 transition-opacity duration-300 z-10"></div>
                  <img
                    :src="album.cover_path || album.coverPath || defaultCover"
                    :alt="album.title"
                    class="w-full h-full object-cover transform group-hover:scale-110 transition-transform duration-500"
                  />
                  <div class="absolute inset-0 flex items-center justify-center opacity-0 group-hover:opacity-100 transition-opacity duration-300 z-20">
                    <div class="w-16 h-16 bg-pink-500 rounded-full flex items-center justify-center shadow-2xl shadow-pink-500/50 transform scale-75 group-hover:scale-100 transition-transform duration-300">
                      <svg class="w-8 h-8 text-strong ml-1" fill="currentColor" viewBox="0 0 20 20">
                        <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                      </svg>
                    </div>
                  </div>
                  <div class="absolute bottom-0 left-0 right-0 p-4 transform translate-y-full group-hover:translate-y-0 transition-transform duration-300 z-20">
                    <p class="text-strong text-sm font-medium truncate">{{ album.description || '暂无描述' }}</p>
                  </div>
                </div>
                <h3 class="text-strong font-semibold truncate group-hover:text-pink-400 transition-colors text-center">{{ album.title }}</h3>
              </router-link>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, computed, onMounted, watch } from 'vue'
import Layout from '../components/Layout.vue'
import api from '../services/api'
import { site } from '../stores/site'

const albums = ref([])
const loading = ref(true)
const searching = ref(false)
const searchKeyword = ref('')
const searchResults = ref({ albums: [], chapters: [] })
const hasSearched = ref(false)
const defaultCover = '/default-cover.svg'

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

// 监听搜索关键词变化，自动搜索（防抖300ms）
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
