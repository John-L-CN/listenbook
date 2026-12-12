<template>
  <Layout>
    <div class="min-h-screen">
      <div v-if="loading" class="flex items-center justify-center min-h-[60vh]">
        <div class="relative">
          <div class="w-16 h-16 border-4 border-pink-500/30 rounded-full"></div>
          <div class="w-16 h-16 border-4 border-pink-500 border-t-transparent rounded-full animate-spin absolute top-0 left-0"></div>
        </div>
      </div>

      <div v-else-if="album" class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
        <router-link to="/" class="inline-flex items-center gap-2 text-muted hover:text-strong mb-8 transition-colors group">
          <svg class="w-5 h-5 transform group-hover:-translate-x-1 transition-transform" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7"/>
          </svg>
          返回首页
        </router-link>

        <div class="flex flex-col lg:flex-row gap-10 mb-12">
          <div class="flex-shrink-0 mx-auto lg:mx-0">
            <div class="relative group">
              <div class="absolute -inset-4 bg-gradient-to-r from-pink-500 to-purple-600 rounded-3xl blur-2xl opacity-30 group-hover:opacity-50 transition-opacity"></div>
              <div class="relative w-72 h-72 rounded-2xl overflow-hidden shadow-2xl ring-1 ring-edge">
                <img
                  :src="album.cover_path || album.coverPath || defaultCover"
                  :alt="album.title"
                  class="w-full h-full object-cover"
                />
              </div>
            </div>
          </div>

          <div class="flex flex-col justify-center flex-1 text-center lg:text-left">
            <span class="inline-flex items-center gap-2 text-pink-400 font-medium mb-3 text-sm uppercase tracking-wider">
              <span class="w-8 h-px bg-pink-500"></span>
              有声书
            </span>
            <h1 class="text-4xl md:text-5xl lg:text-6xl font-bold text-strong mb-4 leading-tight">{{ album.title }}</h1>
            <p class="text-muted text-lg mb-8 max-w-xl">{{ album.description || '暂无描述' }}</p>
            <div class="flex flex-wrap items-center gap-4 justify-center lg:justify-start">
              <button
                @click="playAlbum"
                class="flex items-center gap-3 bg-gradient-to-r from-pink-500 to-purple-600 hover:from-pink-600 hover:to-purple-700 text-strong px-10 py-4 rounded-full font-bold transition-all duration-300 shadow-lg shadow-pink-500/25 hover:shadow-pink-500/40 hover:scale-105"
              >
                <svg class="w-6 h-6" fill="currentColor" viewBox="0 0 20 20">
                  <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                </svg>
                播放全部
              </button>
              <button
                @click="downloadAlbum"
                :disabled="isDownloading"
                class="flex items-center gap-3 bg-surface2 hover:bg-surface2 disabled:bg-surface disabled:cursor-not-allowed text-strong px-8 py-4 rounded-full font-bold transition-all duration-300"
              >
                <svg v-if="!isDownloading" class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4"/>
                </svg>
                <svg v-else class="w-6 h-6 animate-spin" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"/>
                </svg>
                {{ isDownloading ? '下载中...' : '下载全部' }}
              </button>
              <div class="text-muted text-sm">
                {{ chapters.length }} 个章节
              </div>
            </div>
          </div>
        </div>

        <div class="bg-surface/50 backdrop-blur-sm rounded-3xl border border-edge overflow-hidden">
          <div class="px-8 py-6 border-b border-edge flex items-center justify-between">
            <div class="flex items-center gap-4">
              <h2 class="text-xl font-bold text-strong">章节列表</h2>
              <span v-if="!isSelectMode" class="text-muted text-sm">点击播放</span>
              <span v-else class="text-pink-400 text-sm">已选择 {{ selectedChapters.length }} 个章节</span>
            </div>
            <div class="flex items-center gap-3">
              <button
                v-if="isSelectMode && selectedChapters.length > 0"
                @click="downloadSelectedChapters"
                :disabled="isDownloading"
                class="flex items-center gap-2 bg-gradient-to-r from-pink-500 to-purple-600 hover:from-pink-600 hover:to-purple-700 disabled:opacity-50 disabled:cursor-not-allowed text-strong px-4 py-2 rounded-full text-sm font-medium transition-all"
              >
                <svg class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4"/>
                </svg>
                下载选中
              </button>
              <button
                @click="toggleSelectMode"
                class="flex items-center gap-2 text-muted hover:text-strong transition-colors text-sm"
              >
                <svg v-if="!isSelectMode" class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 5H7a2 2 0 00-2 2v12a2 2 0 002 2h10a2 2 0 002-2V7a2 2 0 00-2-2h-2M9 5a2 2 0 002 2h2a2 2 0 002-2M9 5a2 2 0 012-2h2a2 2 0 012 2"/>
                </svg>
                <svg v-else class="w-4 h-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/>
                </svg>
                {{ isSelectMode ? '取消选择' : '选择章节' }}
              </button>
            </div>
          </div>
          <div class="divide-y divide-edge/50">
            <div
              v-for="(chapter, index) in chapters"
              :key="chapter.id"
              @click="handleChapterClick(chapter)"
              class="flex items-center gap-6 px-8 py-5 hover:bg-nav-hover transition-all duration-200 cursor-pointer group"
              :class="{ 'bg-pink-500/10': isChapterSelected(chapter.id) }"
            >
              <div class="w-8 text-center" v-if="!isSelectMode">
                <span class="text-muted group-hover:hidden">{{ String(index + 1).padStart(2, '0') }}</span>
                <svg v-if="!isCurrentChapter(chapter)" class="w-5 h-5 text-pink-500 hidden group-hover:block mx-auto" fill="currentColor" viewBox="0 0 20 20">
                  <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                </svg>
                <div v-else class="flex items-center justify-center gap-1">
                  <span class="w-1 h-4 bg-pink-500 rounded-full animate-pulse"></span>
                  <span class="w-1 h-4 bg-pink-500 rounded-full animate-pulse" style="animation-delay: 0.2s"></span>
                  <span class="w-1 h-4 bg-pink-500 rounded-full animate-pulse" style="animation-delay: 0.4s"></span>
                </div>
              </div>
              <div class="w-8" v-else>
                <input
                  type="checkbox"
                  :checked="isChapterSelected(chapter.id)"
                  @click.stop="toggleChapterSelection(chapter.id)"
                  class="w-5 h-5 rounded border-edge bg-surface text-pink-500 focus:ring-pink-500 focus:ring-offset-0 cursor-pointer"
                />
              </div>
              <div class="flex-1 min-w-0">
                <h3
                  class="text-strong font-medium break-all line-clamp-2 leading-snug group-hover:text-pink-400 transition-colors"
                  :class="{ 'text-pink-400': isCurrentChapter(chapter) }"
                  :title="chapter.title"
                >{{ chapter.title }}</h3>
                <p class="text-muted text-xs mt-1">
                  {{ (chapter.file_path || chapter.filePath) ? '✓ 音频已上传' : '⚠ 未上传音频' }}
                </p>
              </div>
              <div class="flex items-center gap-3">
                <div class="text-muted text-sm font-mono">
                  {{ formatDuration(chapter.duration) }}
                </div>
                <button
                  v-if="(chapter.file_path || chapter.filePath)"
                  @click.stop="downloadSingleChapter(chapter)"
                  :disabled="isDownloading"
                  class="p-2 text-muted hover:text-pink-400 disabled:opacity-50 disabled:cursor-not-allowed transition-colors rounded-lg hover:bg-nav-hover"
                  title="下载此章节"
                >
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4"/>
                  </svg>
                </button>
                <button
                  v-if="isAdmin"
                  @click.stop="deleteChapter(chapter)"
                  class="p-2 text-muted hover:text-red-400 transition-colors rounded-lg hover:bg-nav-hover"
                  title="删除此章节"
                >
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"/>
                  </svg>
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, onMounted, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Layout from '../components/Layout.vue'
import api from '../services/api'
import playerStore from '../stores/player'

const route = useRoute()
const router = useRouter()

// 是否已登录后台（登录后才显示删除等管理操作）
const isAdmin = computed(() => {
  try {
    return !!localStorage.getItem('auth_token')
  } catch (e) {
    return false
  }
})

const props = defineProps({
  chapterId: {
    type: [String, Number],
    default: null
  }
})

const album = ref(null)
const chapters = ref([])
const loading = ref(true)
const isDownloading = ref(false)
const isSelectMode = ref(false)
const selectedChapters = ref([])
const defaultCover = '/default-cover.svg'

const formatDuration = (seconds) => {
  if (!seconds) return '--:--'
  const mins = Math.floor(seconds / 60)
  const secs = Math.floor(seconds % 60)
  return `${mins}:${secs.toString().padStart(2, '0')}`
}

const isCurrentChapter = (chapter) => {
  return playerStore.state.currentChapter?.id === chapter.id
}

const playAlbum = () => {
  if (chapters.value.length > 0) {
    playChapter(chapters.value[0])
  }
}

const playChapter = (chapter) => {
  playerStore.setCurrentAlbum(album.value)
  playerStore.setChapters(chapters.value)
  playerStore.state.isPlaying = true
  playerStore.setCurrentChapter(chapter)
}

const downloadAlbum = async () => {
  if (!album.value) return
  
  try {
    isDownloading.value = true
    const response = await api.downloadAlbum(album.value.id)
    
    const url = window.URL.createObjectURL(new Blob([response.data]))
    const link = document.createElement('a')
    link.href = url
    
    const sanitizedTitle = album.value.title.replace(/[\/\\:*?"<>|]/g, '_')
    link.setAttribute('download', `${sanitizedTitle}.zip`)
    
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    window.URL.revokeObjectURL(url)
  } catch (error) {
    console.error('Failed to download album:', error)
    alert('下载失败，请稍后重试')
  } finally {
    isDownloading.value = false
  }
}

const toggleSelectMode = () => {
  isSelectMode.value = !isSelectMode.value
  selectedChapters.value = []
}

const isChapterSelected = (chapterId) => {
  return selectedChapters.value.includes(chapterId)
}

const toggleChapterSelection = (chapterId) => {
  const index = selectedChapters.value.indexOf(chapterId)
  if (index > -1) {
    selectedChapters.value.splice(index, 1)
  } else {
    selectedChapters.value.push(chapterId)
  }
}

const handleChapterClick = (chapter) => {
  if (isSelectMode.value) {
    toggleChapterSelection(chapter.id)
  } else {
    playChapter(chapter)
  }
}

const downloadSingleChapter = async (chapter) => {
  try {
    isDownloading.value = true
    const response = await api.downloadChapter(chapter.id)
    
    const url = window.URL.createObjectURL(new Blob([response.data]))
    const link = document.createElement('a')
    link.href = url
    
    const sanitizedTitle = chapter.title.replace(/[\/\\:*?"<>|]/g, '_')
    let filename = `${sanitizedTitle}.mp3`
    const disposition = response.headers['content-disposition']
    if (disposition) {
      const utf8Match = disposition.match(/filename\*=UTF-8''(.+?)(?:;|$)/)
      if (utf8Match) {
        filename = decodeURIComponent(utf8Match[1])
      } else {
        const asciiMatch = disposition.match(/filename="(.+?)"/)
        if (asciiMatch) {
          filename = asciiMatch[1]
        }
      }
    }
    link.setAttribute('download', filename)
    
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    window.URL.revokeObjectURL(url)
  } catch (error) {
    console.error('Failed to download chapter:', error)
    alert('下载失败，请稍后重试')
  } finally {
    isDownloading.value = false
  }
}

const downloadSelectedChapters = async () => {
  if (selectedChapters.value.length === 0) return
  
  try {
    isDownloading.value = true
    const response = await api.downloadChapters(selectedChapters.value, album.value?.title)
    
    const url = window.URL.createObjectURL(new Blob([response.data]))
    const link = document.createElement('a')
    link.href = url
    
    let zipName = 'selected_chapters.zip'
    if (album.value) {
      const sanitizedTitle = album.value.title.replace(/[\/\\:*?"<>|]/g, '_')
      zipName = `${sanitizedTitle}_selected.zip`
    }
    link.setAttribute('download', zipName)
    
    document.body.appendChild(link)
    link.click()
    document.body.removeChild(link)
    window.URL.revokeObjectURL(url)
  } catch (error) {
    console.error('Failed to download selected chapters:', error)
    alert('下载失败，请稍后重试')
  } finally {
    isDownloading.value = false
  }
}

const playChapterById = (chapterId) => {
  if (!chapterId || !chapters.value.length) return
  
  const targetChapter = chapters.value.find(ch => ch.id === Number(chapterId))
  if (targetChapter) {
    playChapter(targetChapter)
  }
}

const deleteChapter = async (chapter) => {
  if (!isAdmin.value) {
    alert('请先登录后台管理，登录后即可删除章节')
    router.push('/admin/login')
    return
  }
  if (!confirm(`确定要删除章节「${chapter.title}」吗？此操作不可恢复。`)) return

  try {
    await api.deleteChapter(chapter.id)
    const idx = chapters.value.findIndex(c => c.id === chapter.id)
    if (idx > -1) {
      chapters.value.splice(idx, 1)
    }
    // 删除的正是正在播放的章节 → 清空播放器当前章节
    if (playerStore.state.currentChapter?.id === chapter.id) {
      playerStore.setCurrentChapter(null)
    }
    // 同步播放器内的章节列表（同一专辑时）
    if (playerStore.state.currentAlbum?.id === album.value?.id) {
      playerStore.setChapters(chapters.value)
    }
  } catch (err) {
    console.error('Failed to delete chapter:', err)
    alert('删除失败: ' + (err.response?.data?.error || err.message))
  }
}

onMounted(async () => {
  const albumId = route.params.id
  if (!albumId) {
    router.push('/')
    return
  }

  try {
    const [albumResponse, chaptersResponse] = await Promise.all([
      api.getAlbum(albumId),
      api.getAlbumChapters(albumId)
    ])
    album.value = albumResponse.data
    chapters.value = albumResponse.data.chapters || chaptersResponse.data
    
    // 如果有传入 chapterId，自动播放该章节
    if (props.chapterId) {
      setTimeout(() => {
        playChapterById(props.chapterId)
      }, 100)
    }
  } catch (error) {
    console.error('Failed to load album:', error)
    router.push('/')
  } finally {
    loading.value = false
  }
})

// 监听 chapterId 变化
watch(() => props.chapterId, (newChapterId) => {
  if (newChapterId && !loading.value) {
    playChapterById(newChapterId)
  }
})
</script>
