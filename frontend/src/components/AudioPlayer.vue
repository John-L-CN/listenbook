<template>
  <Teleport to="body">
    <div
      class="fixed bottom-3 sm:bottom-5 left-3 right-3 sm:left-6 sm:right-6 z-50 pb-[env(safe-area-inset-bottom)] pointer-events-none transition-all duration-500 ease-[cubic-bezier(0.22,1,0.36,1)]"
      :class="hasChapter ? 'translate-y-0 opacity-100' : 'translate-y-[140%] opacity-0'"
    >
      <div class="max-w-4xl mx-auto rounded-[20px] sm:rounded-[24px] apple-glass bg-surface/88 border border-edge/50 apple-dock-shadow pointer-events-auto overflow-hidden">
        <!-- 顶部极细可交互进度条 -->
        <div class="relative h-1.5 flex items-start group/seek cursor-pointer">
          <div
            class="w-full bg-strong/[0.08] overflow-visible relative transition-all duration-150"
            :class="isDragging ? 'h-[5px]' : 'h-[3px] group-hover/seek:h-[5px]'"
          >
            <div
              class="h-full bg-ink transition-[width] duration-75 relative"
              :style="{ width: `${Math.min(100, Math.max(0, displayProgress))}%` }"
            >
              <div
                class="absolute right-0 top-1/2 -translate-y-1/2 translate-x-1/2 w-3 h-3 bg-ink rounded-full shadow-md ring-2 ring-surface transition-opacity duration-150"
                :class="isDragging ? 'opacity-100 scale-110' : 'opacity-0 group-hover/seek:opacity-100'"
              ></div>
            </div>
          </div>
          <input
            type="range"
            :value="displayProgress"
            @input="handleInput"
            @change="handleSeekEnd"
            @touchstart="handleTouchStart"
            @touchend="handleSeekEnd"
            @mousedown="handleMouseDown"
            @mouseup="handleSeekEnd"
            @mouseleave="isDragging ? handleSeekEnd($event) : null"
            class="absolute left-0 right-0 -top-2 -bottom-2 w-full h-7 opacity-0 cursor-pointer z-20"
            aria-label="播放进度"
            min="0"
            max="100"
            step="0.1"
          />
        </div>

        <!-- 移动端极简时间条 -->
        <div class="sm:hidden flex items-center justify-between px-3.5 -mt-0.5 text-[10px] text-muted tabular-nums">
          <span>{{ formatTime(displayTime) }}</span>
          <span>{{ formatTime(duration) }}</span>
        </div>

        <!-- 错误提示 -->
        <div v-if="error" class="text-danger text-xs text-center pt-1 px-3 font-medium">
          {{ error }}
        </div>

        <!-- 播放器主体 -->
        <div class="flex items-center justify-between gap-2.5 sm:gap-4 px-3.5 sm:px-5 pt-1.5 pb-2.5 sm:py-3">
          <!-- 左侧：封面与曲目信息 -->
          <div class="flex items-center gap-2.5 sm:gap-3.5 flex-1 min-w-0">
            <router-link
              v-if="playerStore.state.currentAlbum"
              :to="`/album/${playerStore.state.currentAlbum.id}`"
              class="w-10 h-10 sm:w-12 sm:h-12 shrink-0 block group"
              :title="playerStore.state.currentAlbum.title"
            >
              <AlbumCover
                :album="playerStore.state.currentAlbum"
                size="sm"
                rounded="rounded-[10px] sm:rounded-[12px]"
              />
            </router-link>
            <div v-else class="w-10 h-10 sm:w-12 sm:h-12 rounded-[10px] sm:rounded-[12px] bg-surface2 flex items-center justify-center shrink-0">
              <svg class="w-5 h-5 text-muted" fill="currentColor" viewBox="0 0 20 20">
                <path d="M18 3a1 1 0 00-1.196-.98l-10 2A1 1 0 006 5v9.114A4.369 4.369 0 005 14c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V7.82l8-1.6v5.894A4.37 4.37 0 0015 12c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V3z"/>
              </svg>
            </div>
            <div class="min-w-0 flex-1">
              <h4
                class="text-strong font-semibold text-[13px] sm:text-sm truncate leading-snug"
                :title="playerStore.state.currentChapter?.title"
              >
                {{ playerStore.state.currentChapter?.title || '未选择章节' }}
              </h4>
              <p
                class="text-muted text-[11px] sm:text-xs truncate mt-0.5"
                :title="playerStore.state.currentAlbum?.title"
              >
                {{ playerStore.state.currentAlbum?.title || '选择一本有声书开始收听' }}
              </p>
            </div>
          </div>

          <!-- 中间：播放控制组 -->
          <div class="flex items-center gap-0.5 sm:gap-1.5 shrink-0">
            <button
              @click="togglePlaybackRate"
              class="px-2 py-1 text-[11px] sm:text-xs font-semibold text-muted hover:text-strong hover:bg-nav-hover rounded-full tabular-nums transition-colors"
              title="切换倍速"
            >
              {{ playbackRate }}x
            </button>

            <button
              @click="playPrevious"
              :disabled="!hasChapter || !canPlayPrevious"
              class="w-8 h-8 sm:w-9 sm:h-9 flex items-center justify-center text-strong2 hover:text-strong transition-colors disabled:opacity-25 disabled:pointer-events-none rounded-full hover:bg-nav-hover"
              title="上一章"
              aria-label="上一章"
            >
              <svg class="w-4 h-4 sm:w-[18px] sm:h-[18px]" fill="currentColor" viewBox="0 0 20 20">
                <path d="M8.445 14.832A1 1 0 0010 14v-2.798l5.445 3.63A1 1 0 0017 14V6a1 1 0 00-1.555-.832L10 8.798V6a1 1 0 00-1.555-.832l-6 4a1 1 0 000 1.664l6 4z"/>
              </svg>
            </button>

            <button
              @click="skipBy(-15)"
              :disabled="!hasChapter || duration <= 0"
              class="hidden md:flex w-8 h-8 items-center justify-center text-muted hover:text-strong transition-colors disabled:opacity-25 disabled:pointer-events-none rounded-full hover:bg-nav-hover text-[11px] font-semibold tabular-nums"
              title="后退 15 秒"
              aria-label="后退 15 秒"
            >
              -15s
            </button>

            <button
              @click="togglePlay"
              class="w-10 h-10 sm:w-11 sm:h-11 rounded-full bg-ink text-ink-fg flex items-center justify-center shadow-sm hover:opacity-90 active:scale-95 transition-all mx-0.5"
              :aria-label="playerStore.state.isPlaying ? '暂停' : '播放'"
            >
              <svg
                v-if="!playerStore.state.isPlaying"
                class="w-4 h-4 sm:w-5 sm:h-5 ml-0.5"
                fill="currentColor"
                viewBox="0 0 20 20"
              >
                <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
              </svg>
              <svg v-else class="w-4 h-4 sm:w-5 sm:h-5" fill="currentColor" viewBox="0 0 20 20">
                <path d="M5.75 3a.75.75 0 00-.75.75v12.5c0 .414.336.75.75.75h1.5a.75.75 0 00.75-.75V3.75A.75.75 0 007.25 3h-1.5zM12.75 3a.75.75 0 00-.75.75v12.5c0 .414.336.75.75.75h1.5a.75.75 0 00.75-.75V3.75a.75.75 0 00-.75-.75h-1.5z"/>
              </svg>
            </button>

            <button
              @click="skipBy(15)"
              :disabled="!hasChapter || duration <= 0"
              class="hidden md:flex w-8 h-8 items-center justify-center text-muted hover:text-strong transition-colors disabled:opacity-25 disabled:pointer-events-none rounded-full hover:bg-nav-hover text-[11px] font-semibold tabular-nums"
              title="前进 15 秒"
              aria-label="前进 15 秒"
            >
              +15s
            </button>

            <button
              @click="playNext"
              :disabled="!hasChapter || !canPlayNext"
              class="w-8 h-8 sm:w-9 sm:h-9 flex items-center justify-center text-strong2 hover:text-strong transition-colors disabled:opacity-25 disabled:pointer-events-none rounded-full hover:bg-nav-hover"
              title="下一章"
              aria-label="下一章"
            >
              <svg class="w-4 h-4 sm:w-[18px] sm:h-[18px]" fill="currentColor" viewBox="0 0 20 20">
                <path d="M4.555 5.168A1 1 0 003 6v8a1 1 0 001.555.832L10 11.202V14a1 1 0 001.555.832l6-4a1 1 0 000-1.664l-6-4A1 1 0 0010 6v2.798L4.555 5.168z"/>
              </svg>
            </button>
          </div>

          <!-- 右侧：桌面及平板时间显示 -->
          <div class="hidden sm:flex items-center justify-end gap-1.5 flex-1 text-xs text-muted tabular-nums font-medium">
            <span class="text-strong2">{{ formatTime(displayTime) }}</span>
            <span class="opacity-45">/</span>
            <span>{{ formatTime(duration) }}</span>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, onUnmounted, nextTick } from 'vue'
import { Howl } from 'howler'
import AlbumCover from './AlbumCover.vue'
import playerStore from '../stores/player'
import api from '../services/api'

const sound = ref(null)
const currentTime = ref(0)
const duration = ref(0)
const playbackRate = ref(playerStore.state.playbackRate || 1)
const rafId = ref(null)
const error = ref('')
const isDragging = ref(false)
const isSeeking = ref(false)
const dragProgress = ref(0)
let currentChapterId = null
let shouldPlayOnLoad = false
let isInitializing = false
let lastInitializedChapterId = null
let lastSavedProgress = 0
let lastSaveTime = 0

const hasChapter = computed(() => playerStore.state.currentChapter !== null)

const canPlayPrevious = computed(() => {
  if (!playerStore.state.currentChapter || playerStore.state.chapters.length === 0) return false
  const currentIndex = playerStore.state.chapters.findIndex(ch => ch.id === playerStore.state.currentChapter.id)
  return currentIndex > 0
})

const canPlayNext = computed(() => {
  if (!playerStore.state.currentChapter || playerStore.state.chapters.length === 0) return false
  const currentIndex = playerStore.state.chapters.findIndex(ch => ch.id === playerStore.state.currentChapter.id)
  return currentIndex < playerStore.state.chapters.length - 1
})

const progress = computed(() => {
  if (duration.value === 0) return 0
  return (currentTime.value / duration.value) * 100
})

const displayProgress = computed(() => {
  if (isDragging.value || isSeeking.value) return dragProgress.value
  return progress.value
})

const displayTime = computed(() => {
  if (isDragging.value || isSeeking.value) {
    return (dragProgress.value / 100) * duration.value
  }
  return currentTime.value
})

const formatTime = (seconds) => {
  if (!seconds || isNaN(seconds)) return '0:00'
  const mins = Math.floor(seconds / 60)
  const secs = Math.floor(seconds % 60)
  return `${mins}:${secs.toString().padStart(2, '0')}`
}

const getAudioPath = (chapter) => {
  if (!chapter) return ''
  return chapter.file_path || chapter.filePath || ''
}

const getAudioUrl = (filePath) => {
  if (!filePath) return ''
  if (filePath.startsWith('http')) return filePath
  const baseUrl = window.location.origin
  return `${baseUrl}${filePath}`
}

const initSound = async () => {
  const chapter = playerStore.state.currentChapter
  if (!chapter) {
    return
  }

  if (isInitializing || lastInitializedChapterId === chapter.id) {
    return
  }
  isInitializing = true
  lastInitializedChapterId = chapter.id

  if (sound.value) {
    sound.value.unload()
    sound.value = null
  }
  if (rafId.value) {
    cancelAnimationFrame(rafId.value)
  }

  const audioPath = getAudioPath(chapter)
  if (!audioPath) {
    currentTime.value = 0
    duration.value = 0
    isInitializing = false
    return
  }

  error.value = ''
  currentChapterId = chapter.id
  const audioUrl = getAudioUrl(audioPath)

  sound.value = new Howl({
    src: [audioUrl],
    html5: true,
    rate: playbackRate.value,
    format: getAudioFormat(audioPath),
    onload: () => {
      if (currentChapterId !== chapter.id || lastInitializedChapterId !== chapter.id) {
        return
      }

      duration.value = sound.value.duration()

      if (playerStore.state.currentChapter && duration.value > 0) {
        playerStore.state.currentChapter.duration = Math.floor(duration.value)
        api.updateChapterDuration(playerStore.state.currentChapter.id, Math.floor(duration.value))
          .catch(err => console.error('Failed to save duration:', err))
      }

      restoreProgress(chapter)

      if (shouldPlayOnLoad) {
        shouldPlayOnLoad = false
        nextTick(() => {
          if (sound.value && currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
            sound.value.play()
          }
        })
      }
    },
    onplay: () => {
      if (currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
        playerStore.state.isPlaying = true
        updateProgress()
      }
    },
    onseek: () => {
      setTimeout(() => {
        isSeeking.value = false
      }, 100)
    },
    onpause: () => {
      if (currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
        playerStore.state.isPlaying = false
        if (rafId.value) {
          cancelAnimationFrame(rafId.value)
        }
      }
    },
    onend: () => {
      if (currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
        playerStore.state.isPlaying = false
        lastSavedProgress = 0
        playerStore.state.currentTime = 0
        playerStore.persist()
        api.saveChapterProgress(currentChapterId, 0).catch(() => {})
        if (canPlayNext.value) {
          playNext()
        }
      }
    },
    onstop: () => {
      if (currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
        playerStore.state.isPlaying = false
        currentTime.value = 0
        if (rafId.value) {
          cancelAnimationFrame(rafId.value)
        }
      }
    },
    onloaderror: (id, err) => {
      if (currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
        console.error('Audio load error:', err)
        error.value = '音频加载失败'
      }
    },
    onplayerror: (id, err) => {
      if (currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
        console.error('Audio play error:', err)
        error.value = '播放失败，点击重试'
        if (sound.value) {
          sound.value.once('unlock', () => {
            if (sound.value && currentChapterId === chapter.id && lastInitializedChapterId === chapter.id) {
              sound.value.play()
            }
          })
        }
      }
    }
  })

  isInitializing = false
}

const getAudioFormat = (filePath) => {
  if (!filePath) return undefined
  const ext = filePath.split('.').pop()?.toLowerCase()
  const formatMap = {
    'mp3': 'mp3',
    'wav': 'wav',
    'ogg': 'ogg',
    'oga': 'ogg',
    'flac': 'flac',
    'm4a': 'mp4',
    'm4b': 'mp4',
    'mp4': 'mp4',
    'webm': 'webm',
    'aac': 'aac',
    'opus': 'opus'
  }
  return formatMap[ext] || undefined
}

const restoreProgress = async (chapter) => {
  if (!chapter) return
  let p = playerStore.state.currentTime || 0
  if (p <= 0) {
    try {
      const res = await api.getChapterProgress(chapter.id)
      p = res.data?.progress || 0
    } catch (e) { /* 恢复失败不阻塞播放 */ }
  }
  const alive = () => sound.value && currentChapterId === chapter.id && lastInitializedChapterId === chapter.id
  if (p > 0 && alive() && (sound.value.seek() || 0) === 0) {
    sound.value.seek(p)
    currentTime.value = p
    playerStore.state.currentTime = p
  }
}

const saveProgress = () => {
  if (!sound.value || !currentChapterId) return
  const t = Math.floor(sound.value.seek() || 0)
  const now = Date.now()
  if (Math.abs(t - lastSavedProgress) >= 5 && now - lastSaveTime >= 3000) {
    lastSavedProgress = t
    lastSaveTime = now
    api.saveChapterProgress(currentChapterId, t).catch(() => {})
    playerStore.state.currentTime = t
    playerStore.persist()
  }
}

const updateProgress = () => {
  if (sound.value && playerStore.state.isPlaying && !isDragging.value) {
    currentTime.value = sound.value.seek() || 0
    playerStore.state.currentTime = currentTime.value
    saveProgress()
    rafId.value = requestAnimationFrame(updateProgress)
  }
}

const togglePlay = () => {
  if (!sound.value) return

  if (playerStore.state.isPlaying) {
    sound.value.pause()
  } else {
    sound.value.play()
  }
}

const skipBy = (delta) => {
  if (!sound.value || duration.value <= 0) return
  const current = Number(sound.value.seek() || 0)
  const target = Math.max(0, Math.min(duration.value, current + delta))
  isSeeking.value = true
  dragProgress.value = (target / duration.value) * 100
  sound.value.seek(target)
  currentTime.value = target
  playerStore.state.currentTime = target
  playerStore.persist()
  setTimeout(() => {
    isSeeking.value = false
  }, 250)
  if (playerStore.state.isPlaying) {
    updateProgress()
  }
}

const playNext = () => {
  playerStore.playNext()
}

const playPrevious = () => {
  playerStore.playPrevious()
}

const handleInput = (e) => {
  if (!isDragging.value) isDragging.value = true
  dragProgress.value = parseFloat(e.target.value)
}

const handleSeekEnd = (e) => {
  if (!isDragging.value) return

  const val = parseFloat(e.target.value)
  dragProgress.value = val
  isSeeking.value = true
  isDragging.value = false

  if (sound.value) {
    const seekTime = (val / 100) * duration.value
    sound.value.seek(seekTime)
    currentTime.value = seekTime
    setTimeout(() => {
      isSeeking.value = false
    }, 250)
  } else {
    isSeeking.value = false
  }

  if (sound.value && playerStore.state.isPlaying) {
    updateProgress()
  }
}

const handleTouchStart = () => {
  isDragging.value = true
  dragProgress.value = progress.value
}

const handleMouseDown = () => {
  isDragging.value = true
  dragProgress.value = progress.value
}

const togglePlaybackRate = () => {
  const rates = [0.5, 0.75, 1, 1.25, 1.5, 1.75, 2]
  const currentIndex = rates.indexOf(playbackRate.value)
  const nextIndex = (currentIndex + 1) % rates.length
  playbackRate.value = rates[nextIndex]
  playerStore.state.playbackRate = playbackRate.value
  playerStore.persist()

  if (sound.value) {
    sound.value.rate(playbackRate.value)
  }
}

watch(() => playerStore.state.currentChapter, async (newChapter, oldChapter) => {
  if (!newChapter) {
    if (sound.value) {
      sound.value.unload()
      sound.value = null
    }
    if (rafId.value) {
      cancelAnimationFrame(rafId.value)
    }
    playerStore.state.isPlaying = false
    currentTime.value = 0
    duration.value = 0
    return
  }

  if (oldChapter && oldChapter.id !== newChapter.id) {
    lastInitializedChapterId = null
    lastSavedProgress = 0
    lastSaveTime = 0
  }

  shouldPlayOnLoad = playerStore.state.isPlaying
  await initSound()
}, { immediate: true })

onUnmounted(() => {
  if (sound.value) {
    sound.value.unload()
  }
  if (rafId.value) {
    cancelAnimationFrame(rafId.value)
  }
  playerStore.persist()
})
</script>
