<template>
  <Teleport to="body">
    <div
      class="fixed bottom-0 left-0 right-0 z-50 transition-all duration-500 ease-out"
      :class="hasChapter ? 'translate-y-0' : 'translate-y-full'"
    >
      <div class="bg-base/95 backdrop-blur-2xl border-t border-edge pb-[env(safe-area-inset-bottom)]">
        <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8">
          <div class="py-3 sm:py-4">
            <div class="relative h-2 mb-4 mx-2 group">
              <div class="absolute inset-0 bg-nav-active rounded-full overflow-hidden">
                <div
                  class="h-full bg-gradient-to-r from-pink-500 to-purple-500 rounded-full transition-all duration-75 relative"
                  :style="{ width: `${displayProgress}%` }"
                >
                  <div class="absolute right-0 top-1/2 -translate-y-1/2 w-5 h-5 bg-white rounded-full shadow-lg ring-4 ring-pink-500/50 transition-opacity"></div>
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
                class="absolute left-0 right-0 -top-4 -bottom-4 w-full h-10 opacity-0 cursor-pointer z-10"
                min="0"
                max="100"
                step="0.1"
              />
            </div>

            <div v-if="error" class="text-red-400 text-xs text-center mb-2 animate-pulse">
              {{ error }}
            </div>

            <div class="flex items-center gap-4 sm:gap-6">
              <div class="flex items-center gap-3 flex-1 min-w-0">
                <div v-if="playerStore.state.currentAlbum" class="relative group hidden sm:block">
                  <div class="absolute -inset-1 bg-gradient-to-r from-pink-500 to-purple-600 rounded-xl blur opacity-40 group-hover:opacity-60 transition-opacity"></div>
                  <div class="relative w-12 h-12 sm:w-14 sm:h-14 rounded-xl overflow-hidden shadow-xl ring-1 ring-edge">
                    <img
                      :src="playerStore.state.currentAlbum.cover_path || playerStore.state.currentAlbum.coverPath || defaultCover"
                      :alt="playerStore.state.currentAlbum.title"
                      class="w-full h-full object-cover"
                    />
                  </div>
                </div>
                <div v-else class="w-12 h-12 sm:w-14 sm:h-14 rounded-xl bg-surface flex items-center justify-center hidden sm:flex">
                  <svg class="w-5 h-5 sm:w-6 sm:h-6 text-muted" fill="currentColor" viewBox="0 0 20 20">
                    <path d="M18 3a1 1 0 00-1.196-.98l-10 2A1 1 0 006 5v9.114A4.369 4.369 0 005 14c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V7.82l8-1.6v5.894A4.37 4.37 0 0015 12c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V3z"/>
                  </svg>
                </div>
                <div class="min-w-0">
                  <h4
                    class="text-strong font-semibold break-all line-clamp-2 leading-snug text-sm sm:text-base"
                    :title="playerStore.state.currentChapter?.title"
                  >{{ playerStore.state.currentChapter?.title || '未选择章节' }}</h4>
                  <p class="text-muted text-xs sm:text-sm truncate" :title="playerStore.state.currentAlbum?.title">{{ playerStore.state.currentAlbum?.title || '选择一本有声书开始播放' }}</p>
                </div>
              </div>

              <div class="flex items-center gap-2 sm:gap-3">
                <button
                  @click="togglePlaybackRate"
                  class="w-10 h-8 flex items-center justify-center text-muted hover:text-strong transition-colors rounded-lg hover:bg-nav-hover font-bold text-xs sm:text-sm"
                >
                  {{ playbackRate }}x
                </button>

                <button
                  @click="playPrevious"
                  :disabled="!hasChapter || !canPlayPrevious"
                  class="w-8 h-8 sm:w-10 sm:h-10 flex items-center justify-center text-muted hover:text-strong transition-colors disabled:opacity-30 disabled:cursor-not-allowed rounded-full hover:bg-nav-hover"
                >
                  <svg class="w-4 h-4 sm:w-5 sm:h-5" fill="currentColor" viewBox="0 0 20 20">
                    <path d="M8.445 14.832A1 1 0 0010 14v-2.798l5.445 3.63A1 1 0 0017 14V6a1 1 0 00-1.555-.832L10 8.798V6a1 1 0 00-1.555-.832l-6 4a1 1 0 000 1.664l6 4z"/>
                  </svg>
                </button>

                <button
                  @click="togglePlay"
                  class="relative w-12 h-12 sm:w-14 sm:h-14 flex items-center justify-center transition-transform hover:scale-105 active:scale-95"
                >
                  <div class="absolute inset-0 bg-gradient-to-r from-pink-500 to-purple-600 rounded-full shadow-lg shadow-pink-500/30"></div>
                  <div class="absolute inset-0 bg-nav-active rounded-full opacity-0 hover:opacity-100 transition-opacity"></div>
                  <svg
                    v-if="!playerStore.state.isPlaying"
                    class="w-5 h-5 sm:w-6 sm:h-6 text-strong ml-0.5 relative z-10"
                    fill="currentColor"
                    viewBox="0 0 20 20"
                  >
                    <path d="M6.3 2.841A1.5 1.5 0 004 4.11V15.89a1.5 1.5 0 002.3 1.269l9.344-5.89a1.5 1.5 0 000-2.538L6.3 2.84z"/>
                  </svg>
                  <svg v-else class="w-5 h-5 sm:w-6 sm:h-6 text-strong relative z-10" fill="currentColor" viewBox="0 0 20 20">
                    <path d="M5.75 3a.75.75 0 00-.75.75v12.5c0 .414.336.75.75.75h1.5a.75.75 0 00.75-.75V3.75A.75.75 0 007.25 3h-1.5zM12.75 3a.75.75 0 00-.75.75v12.5c0 .414.336.75.75.75h1.5a.75.75 0 00.75-.75V3.75a.75.75 0 00-.75-.75h-1.5z"/>
                  </svg>
                </button>

                <button
                  @click="playNext"
                  :disabled="!hasChapter || !canPlayNext"
                  class="w-8 h-8 sm:w-10 sm:h-10 flex items-center justify-center text-muted hover:text-strong transition-colors disabled:opacity-30 disabled:cursor-not-allowed rounded-full hover:bg-nav-hover"
                >
                  <svg class="w-4 h-4 sm:w-5 sm:h-5" fill="currentColor" viewBox="0 0 20 20">
                    <path d="M4.555 5.168A1 1 0 003 6v8a1 1 0 001.555.832L10 11.202V14a1 1 0 001.555.832l6-4a1 1 0 000-1.664l-6-4A1 1 0 0010 6v2.798L4.555 5.168z"/>
                  </svg>
                </button>
              </div>

              <div class="hidden sm:flex items-center gap-2 flex-1 justify-end">
                <span class="text-muted text-xs sm:text-sm font-mono w-12 sm:w-14 text-right">{{ formatTime(displayTime) }}</span>
                <span class="text-muted text-xs sm:text-sm">/</span>
                <span class="text-muted text-xs sm:text-sm font-mono w-12 sm:w-14">{{ formatTime(duration) }}</span>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Teleport>
</template>

<script setup>
import { ref, computed, watch, onUnmounted, nextTick } from 'vue'
import { Howl } from 'howler'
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
const lastSeekTarget = ref(0)
let currentChapterId = null
let shouldPlayOnLoad = false
let isInitializing = false
let lastInitializedChapterId = null
let lastSavedProgress = 0
let lastSaveTime = 0

const defaultCover = '/default-cover.svg'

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
      // Release seek lock after a small delay to ensure smoother transition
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
        // 播放结束保存最终进度（归零，便于下次从头播放）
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

// 恢复上次播放进度：优先本地持久化位置（刷新/跨页恢复），否则用后端保存的 PlayProgress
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
  // 只在还没开始播放时回跳：网络请求返回前用户可能已经手动 seek，不能被旧进度拽回去
  if (p > 0 && alive() && (sound.value.seek() || 0) === 0) {
    sound.value.seek(p)
    currentTime.value = p
    playerStore.state.currentTime = p
  }
}

// 节流保存播放进度（每 3 秒且位移 >= 5 秒时写入一次）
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
    // 当前章节被清空（如删除章节）→ 停止并卸载音频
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
