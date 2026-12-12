import { reactive } from 'vue'

const STORAGE_KEY = 'listenbook_player'

// 从 localStorage 恢复播放状态（刷新页面后恢复章节与进度；不恢复 isPlaying，避免自动播放被浏览器拦截）
const loadPersisted = () => {
  try {
    const raw = localStorage.getItem(STORAGE_KEY)
    if (!raw) return {}
    return JSON.parse(raw)
  } catch (e) {
    return {}
  }
}

const saved = loadPersisted()

const state = reactive({
  currentAlbum: saved.currentAlbum || null,
  currentChapter: saved.currentChapter || null,
  chapters: saved.chapters || [],
  isPlaying: false,
  currentTime: saved.currentTime || 0,
  duration: 0,
  volume: 1,
  playbackRate: saved.playbackRate || 1
})

// 持久化非易变状态（不含 isPlaying：跨路由切换时内存保留，刷新后不自动播放）
const persist = () => {
  try {
    localStorage.setItem(STORAGE_KEY, JSON.stringify({
      currentAlbum: state.currentAlbum,
      currentChapter: state.currentChapter,
      chapters: state.chapters,
      currentTime: state.currentTime,
      playbackRate: state.playbackRate,
      volume: state.volume
    }))
  } catch (e) { /* ignore quota errors */ }
}

const setCurrentAlbum = (album) => {
  state.currentAlbum = album
  persist()
}

const setChapters = (chapters) => {
  state.chapters = chapters || []
  persist()
}

const setCurrentChapter = (chapter) => {
  state.currentChapter = chapter
  state.currentTime = 0
  state.duration = 0
  persist()
}

const playNext = () => {
  if (!state.currentChapter || state.chapters.length === 0) return

  const currentIndex = state.chapters.findIndex(ch => ch.id === state.currentChapter.id)
  if (currentIndex < state.chapters.length - 1) {
    setCurrentChapter(state.chapters[currentIndex + 1])
    state.isPlaying = true
  }
}

const playPrevious = () => {
  if (!state.currentChapter || state.chapters.length === 0) return

  const currentIndex = state.chapters.findIndex(ch => ch.id === state.currentChapter.id)
  if (currentIndex > 0) {
    setCurrentChapter(state.chapters[currentIndex - 1])
    state.isPlaying = true
  }
}

export default {
  state,
  setCurrentAlbum,
  setChapters,
  setCurrentChapter,
  playNext,
  playPrevious,
  persist
}
