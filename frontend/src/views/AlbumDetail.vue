<template>
  <Layout>
    <div class="relative w-full">
      <!-- 仅自定义封面时渲染极轻柔顶部环境氛围背景，包裹在 overflow-hidden 内杜绝横向溢出 -->
      <div
        v-if="album && hasCustomCover"
        class="pointer-events-none absolute inset-x-0 top-0 h-72 sm:h-96 overflow-hidden -z-10"
        aria-hidden="true"
      >
        <img
          :src="albumCoverSrc"
          alt=""
          class="w-full h-full object-cover blur-3xl scale-110 opacity-[0.14]"
        />
        <div class="absolute inset-0 bg-gradient-to-b from-base/20 via-base/75 to-base"></div>
      </div>

      <!-- 加载骨架屏 -->
      <div v-if="loading" class="max-w-5xl mx-auto px-4 sm:px-6 lg:px-8 py-8 sm:py-10">
        <div class="h-4 w-20 bg-surface2 rounded animate-pulse mb-8"></div>
        <div class="flex flex-col md:flex-row gap-6 sm:gap-10 mb-10">
          <div class="w-44 h-44 sm:w-56 sm:h-56 lg:w-64 lg:h-64 rounded-[22px] bg-surface2 animate-pulse mx-auto md:mx-0 shrink-0"></div>
          <div class="flex-1 space-y-4 py-2">
            <div class="h-3 w-24 bg-surface2 rounded animate-pulse mx-auto md:mx-0"></div>
            <div class="h-9 w-2/3 bg-surface2 rounded-xl animate-pulse mx-auto md:mx-0"></div>
            <div class="h-4 w-1/2 bg-surface2 rounded animate-pulse mx-auto md:mx-0"></div>
            <div class="flex gap-3 justify-center md:justify-start pt-2">
              <div class="h-11 w-32 bg-surface2 rounded-full animate-pulse"></div>
              <div class="h-11 w-32 bg-surface2 rounded-full animate-pulse"></div>
            </div>
          </div>
        </div>
        <div class="apple-card h-64 animate-pulse"></div>
      </div>

      <div v-else-if="album" class="max-w-5xl mx-auto px-4 sm:px-6 lg:px-8 py-6 sm:py-10">
        <!-- 返回导航 -->
        <router-link
          to="/"
          class="inline-flex items-center gap-1.5 text-sm font-medium text-accent hover:opacity-80 transition-opacity mb-6 sm:mb-8 group"
        >
          <svg class="w-4 h-4 transform group-hover:-translate-x-0.5 transition-transform" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M15 19l-7-7 7-7"/>
          </svg>
          全部有声书
        </router-link>

        <!-- Hero 详情头 -->
        <section class="flex flex-col md:flex-row md:items-end gap-6 sm:gap-8 lg:gap-10 mb-8 sm:mb-12">
          <div class="mx-auto md:mx-0 w-44 h-44 sm:w-56 sm:h-56 lg:w-64 lg:h-64 shrink-0">
            <AlbumCover
              :album="album"
              size="lg"
              rounded="rounded-[20px] sm:rounded-[24px]"
              class="apple-cover-shadow"
            />
          </div>

          <div class="flex-1 min-w-0 text-center md:text-left">
            <p class="text-xs font-medium tracking-[0.12em] uppercase text-muted mb-2 tabular-nums">
              有声书 · {{ chapters.length }} 章节
              <template v-if="totalMinutes > 0"> · 共 {{ totalMinutes }} 分钟</template>
            </p>
            <h1 class="text-2xl sm:text-4xl lg:text-[44px] font-semibold tracking-[-0.03em] text-strong leading-[1.14] break-words mb-3 sm:mb-4">
              {{ album.title }}
            </h1>
            <p class="text-sm sm:text-base text-muted leading-relaxed max-w-2xl mx-auto md:mx-0 mb-6 sm:mb-7 break-words">
              {{ album.description || '收录有声故事专辑，点击下方任意章节即可开始播放。' }}
            </p>

            <div class="flex flex-wrap items-center justify-center md:justify-start gap-3">
              <button
                @click="playAlbum"
                :disabled="chapters.length === 0"
                class="apple-btn-ink !px-7 !py-3 !text-[15px] shadow-sm"
              >
                <svg class="w-4 h-4" fill="currentColor" viewBox="0 0 20 20">
                  <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                </svg>
                播放全部
              </button>

              <button
                @click="downloadAlbum"
                :disabled="isDownloading || chapters.length === 0"
                class="apple-btn-secondary !px-6 !py-3 !text-[15px]"
              >
                <svg v-if="!isDownloading" class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4"/>
                </svg>
                <svg v-else class="w-4 h-4 animate-spin" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M4 4v5h.582m15.356 2A8.001 8.001 0 004.582 9m0 0H9m11 11v-5h-.581m0 0a8.003 8.003 0 01-15.357-2m15.357 2H15"/>
                </svg>
                {{ isDownloading ? '打包下载中…' : '下载全部' }}
              </button>
            </div>
          </div>
        </section>

        <!-- 章节列表卡片 -->
        <section class="apple-card overflow-hidden">
          <div class="px-4 sm:px-6 py-4 border-b border-edge/45 flex flex-wrap items-center justify-between gap-2.5">
            <div class="flex items-baseline gap-2.5 min-w-0">
              <h2 class="text-base sm:text-lg font-semibold text-strong">章节列表</h2>
              <span v-if="!isSelectMode" class="text-xs text-muted tabular-nums">{{ chapters.length }} 个章节</span>
              <span v-else class="text-xs font-medium text-accent tabular-nums">已选 {{ selectedChapters.length }} 项</span>
            </div>

            <div class="flex flex-wrap items-center gap-2">
              <button
                v-if="isSelectMode && chapters.length > 0"
                @click="toggleSelectAll"
                class="apple-btn-secondary !px-3.5 !py-1.5 !text-xs"
              >
                {{ allSelected ? '取消全选' : '全选' }}
              </button>
              <button
                v-if="isSelectMode && selectedChapters.length > 0"
                @click="downloadSelectedChapters"
                :disabled="isDownloading"
                class="apple-btn-primary !px-4 !py-1.5 !text-xs"
              >
                <svg class="w-3.5 h-3.5" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4"/>
                </svg>
                下载选中 ({{ selectedChapters.length }})
              </button>
              <button
                v-if="chapters.length > 0"
                @click="toggleSelectMode"
                class="apple-btn-secondary !px-3.5 !py-1.5 !text-xs"
              >
                {{ isSelectMode ? '完成' : '批量选择' }}
              </button>
            </div>
          </div>

          <div v-if="chapters.length === 0" class="py-16 px-4 text-center">
            <p class="text-sm text-muted">该专辑暂未上传任何章节</p>
          </div>

          <div v-else class="divide-y divide-edge/40">
            <div
              v-for="(chapter, index) in chapters"
              :key="chapter.id"
              @click="handleChapterClick(chapter)"
              class="flex items-center gap-3 sm:gap-4 px-4 sm:px-6 py-3.5 sm:py-4 hover:bg-nav-hover transition-colors cursor-pointer group"
              :class="{
                'bg-accent/[0.06]': isChapterSelected(chapter.id),
                'bg-strong/[0.03]': !isSelectMode && isCurrentChapter(chapter)
              }"
            >
              <!-- 序号 / 波形指示 / 多选框 -->
              <div class="w-7 sm:w-8 shrink-0 flex items-center justify-center" v-if="!isSelectMode">
                <div v-if="isCurrentChapter(chapter)" class="flex items-end justify-center gap-[2.5px] h-4" aria-label="当前播放">
                  <span
                    class="w-[2.5px] h-4 bg-accent rounded-full"
                    :class="playerStore.state.isPlaying ? 'eq-bar' : 'eq-bar-paused'"
                  ></span>
                  <span
                    class="w-[2.5px] h-3 bg-accent rounded-full"
                    :class="playerStore.state.isPlaying ? 'eq-bar' : 'eq-bar-paused'"
                    style="animation-delay: 0.2s"
                  ></span>
                  <span
                    class="w-[2.5px] h-3.5 bg-accent rounded-full"
                    :class="playerStore.state.isPlaying ? 'eq-bar' : 'eq-bar-paused'"
                    style="animation-delay: 0.4s"
                  ></span>
                </div>
                <template v-else>
                  <span class="text-xs sm:text-sm font-medium text-muted tabular-nums group-hover:hidden">
                    {{ String(index + 1).padStart(2, '0') }}
                  </span>
                  <svg class="w-4 h-4 text-strong hidden group-hover:block" fill="currentColor" viewBox="0 0 20 20">
                    <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                  </svg>
                </template>
              </div>

              <div class="w-7 sm:w-8 shrink-0 flex items-center justify-center" v-else>
                <input
                  type="checkbox"
                  :checked="isChapterSelected(chapter.id)"
                  @click.stop="toggleChapterSelection(chapter.id)"
                  class="w-4 h-4 sm:w-[18px] sm:h-[18px] rounded border-edge accent-accent cursor-pointer"
                />
              </div>

              <!-- 章节名称 -->
              <div class="flex-1 min-w-0">
                <h3
                  class="text-[14px] sm:text-[15px] font-medium break-words line-clamp-2 leading-snug transition-colors"
                  :class="isCurrentChapter(chapter) ? 'text-accent font-semibold' : 'text-strong'"
                  :title="chapter.title"
                >
                  {{ chapter.title }}
                </h3>
                <span
                  v-if="!(chapter.file_path || chapter.filePath)"
                  class="inline-flex items-center mt-1 px-2 py-0.5 rounded-full text-[10px] font-medium bg-warning/10 text-warning"
                >
                  未上传音频
                </span>
              </div>

              <!-- 时长与快捷操作 -->
              <div class="flex items-center gap-1 sm:gap-2.5 shrink-0">
                <span class="text-xs sm:text-[13px] text-muted tabular-nums font-medium min-w-[40px] text-right">
                  {{ formatDuration(chapter.duration) }}
                </span>

                <button
                  v-if="(chapter.file_path || chapter.filePath)"
                  @click.stop="downloadSingleChapter(chapter)"
                  :disabled="isDownloading"
                  class="w-8 h-8 flex items-center justify-center rounded-full text-muted hover:text-accent hover:bg-nav-hover disabled:opacity-40 transition-colors"
                  title="下载此章节"
                  aria-label="下载此章节"
                >
                  <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="1.9" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M4 16v1a3 3 0 003 3h10a3 3 0 003-3v-1m-4-4l-4 4m0 0l-4-4m4 4V4"/>
                  </svg>
                </button>

                <button
                  v-if="isAdmin"
                  @click.stop="deleteChapter(chapter)"
                  class="w-8 h-8 flex items-center justify-center rounded-full text-muted hover:text-danger hover:bg-danger/10 transition-colors"
                  title="删除此章节"
                  aria-label="删除此章节"
                >
                  <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="1.9" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M19 7l-.867 12.142A2 2 0 0116.138 21H7.862a2 2 0 01-1.995-1.858L5 7m5 4v6m4-6v6m1-10V4a1 1 0 00-1-1h-4a1 1 0 00-1 1v3M4 7h16"/>
                  </svg>
                </button>
              </div>
            </div>
          </div>
        </section>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, onMounted, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Layout from '../components/Layout.vue'
import AlbumCover from '../components/AlbumCover.vue'
import api, { parseDownloadFilename, saveBlob } from '../services/api'
import playerStore from '../stores/player'
import { accessState, canManage, ensureAccessStatus } from '../stores/access'

const route = useRoute()
const router = useRouter()

// 是否具备后台管理权限：已登录，或后台已关闭访问密码（本机/桌面端自用）
const isAdmin = computed(() => {
  // 依赖 accessState.required/loaded，保证状态加载完成后重新计算
  void accessState.required
  void accessState.loaded
  return canManage()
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

const albumCoverSrc = computed(() => album.value?.cover_path || album.value?.coverPath || '')
const hasCustomCover = computed(() => {
  const src = albumCoverSrc.value
  return Boolean(src && !src.includes('default-cover'))
})

const totalMinutes = computed(() => {
  const totalSec = chapters.value.reduce((acc, ch) => acc + (Number(ch.duration) || 0), 0)
  return totalSec > 0 ? Math.max(1, Math.round(totalSec / 60)) : 0
})

const allSelected = computed(() => {
  return chapters.value.length > 0 && selectedChapters.value.length === chapters.value.length
})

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
    const fallback = `${album.value.title.replace(/[\/\\:*?"<>|]/g, '_')}.zip`
    saveBlob(response.data, parseDownloadFilename(response.headers?.['content-disposition'], fallback))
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

const toggleSelectAll = () => {
  if (allSelected.value) {
    selectedChapters.value = []
  } else {
    selectedChapters.value = chapters.value.map(c => c.id)
  }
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
    const fallback = `${chapter.title.replace(/[\/\\:*?"<>|]/g, '_')}.mp3`
    saveBlob(response.data, parseDownloadFilename(response.headers?.['content-disposition'], fallback))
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
    const fallback = album.value
      ? `${album.value.title.replace(/[\/\\:*?"<>|]/g, '_')}_selected.zip`
      : 'selected_chapters.zip'
    saveBlob(response.data, parseDownloadFilename(response.headers?.['content-disposition'], fallback))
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
    if (playerStore.state.currentChapter?.id === chapter.id) {
      playerStore.setCurrentChapter(null)
    }
    if (playerStore.state.currentAlbum?.id === album.value?.id) {
      playerStore.setChapters(chapters.value)
    }
  } catch (err) {
    console.error('Failed to delete chapter:', err)
    alert('删除失败: ' + (err.response?.data?.error || err.message))
  }
}

onMounted(async () => {
  ensureAccessStatus()
  const albumId = route.params.id
  if (!albumId) {
    router.push('/')
    return
  }

  try {
    const albumResponse = await api.getAlbum(albumId)
    album.value = albumResponse.data
    chapters.value = albumResponse.data.chapters || []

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

watch(() => props.chapterId, (newChapterId) => {
  if (newChapterId && !loading.value) {
    playChapterById(newChapterId)
  }
})
</script>
