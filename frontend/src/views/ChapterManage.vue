<template>
  <Layout>
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
      <div class="flex flex-wrap items-center justify-between gap-3 mb-8">
        <div class="flex items-center gap-4">
          <button
            @click="$router.back()"
            class="p-2 text-muted hover:text-strong transition-colors"
          >
            <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7"/>
            </svg>
          </button>
          <div>
            <h1 class="text-3xl font-bold text-strong mb-2">{{ album?.title }}</h1>
            <p class="text-muted">管理章节</p>
          </div>
        </div>
        <div class="flex gap-3">
          <button
            @click="showBatchModal = true"
            class="px-6 py-3 bg-gradient-to-r from-green-500 to-teal-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity"
          >
            批量上传
          </button>
          <button
            @click="showAddModal = true"
            class="px-6 py-3 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity"
          >
            添加章节
          </button>
        </div>
      </div>

      <div v-if="loading" class="flex items-center justify-center py-20">
        <div class="animate-spin rounded-full h-12 w-12 border-b-2 border-pink-500"></div>
      </div>

      <div v-else-if="chapters.length === 0" class="text-center py-20 bg-surface rounded-2xl border border-edge">
        <svg class="w-16 h-16 text-muted mx-auto mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 19V6l12-3v13M9 19c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zm12-3c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zM9 10l12-3"/>
        </svg>
        <h3 class="text-xl font-medium text-muted mb-2">暂无章节</h3>
        <p class="text-muted mb-6">添加您的第一个章节</p>
        <button
          @click="showBatchModal = true"
          class="px-6 py-3 bg-gradient-to-r from-green-500 to-teal-600 text-strong font-medium rounded-xl mr-3"
        >
          批量上传
        </button>
        <button
          @click="showAddModal = true"
          class="px-6 py-3 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl"
        >
          添加章节
        </button>
      </div>

      <div v-else class="space-y-2 sm:space-y-3">
        <div
          v-for="(chapter, index) in chapters"
          :key="chapter.id"
          :ref="el => { if (el) rowEls[index] = el }"
          class="bg-surface rounded-xl p-3 sm:p-4 border border-edge transition-colors"
          :class="{
            'opacity-40': dragInfo && dragInfo.index === index,
            'ring-2 ring-pink-500/60': dragInfo && dragInfo.targetIndex === index && dragInfo.index !== index
          }"
        >
          <div class="flex items-center gap-2 sm:gap-3">
            <div
              class="drag-handle flex items-center gap-1.5 sm:gap-3 cursor-grab active:cursor-grabbing select-none touch-none"
              title="按住手柄拖动排序"
              @pointerdown="startDrag(index, $event)"
            >
              <svg class="w-5 h-5 text-muted shrink-0" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 8h16M4 16h16"/>
              </svg>
              <span class="w-7 h-7 sm:w-8 sm:h-8 bg-surface2 rounded-lg flex items-center justify-center text-muted font-medium text-xs sm:text-sm shrink-0">
                {{ index + 1 }}
              </span>
            </div>
            <div class="flex-1 min-w-0">
              <h4 class="text-strong font-medium break-all line-clamp-2 leading-snug" :title="chapter.title">{{ chapter.title }}</h4>
              <p class="text-muted text-xs mt-0.5">{{ chapter.file_path || chapter.filePath ? '✓ 音频已上传' : '⚠ 未上传音频' }}</p>
            </div>
            <div class="flex flex-col sm:flex-row items-end sm:items-center gap-1.5 sm:gap-2 shrink-0">
              <button
                @click="editChapter(chapter)"
                class="px-2.5 py-1.5 sm:px-3 sm:py-2 bg-surface2 text-strong rounded-lg hover:bg-edge transition-colors text-xs sm:text-sm"
              >
                编辑
              </button>
              <button
                @click="deleteChapter(chapter.id)"
                class="px-2.5 py-1.5 sm:px-3 sm:py-2 bg-red-500/20 text-red-400 rounded-lg hover:bg-red-500/30 transition-colors text-xs sm:text-sm"
              >
                删除
              </button>
            </div>
          </div>
        </div>
        <p class="text-muted text-xs text-center">💡 按住左侧手柄上下拖动可调整顺序，保存后自动生效</p>
      </div>
    </div>

    <div v-if="showAddModal || showEditModal" class="fixed inset-0 bg-black/70 flex items-center justify-center z-50 p-4">
      <div class="bg-surface rounded-2xl w-full max-w-xl max-h-[90vh] overflow-y-auto">
        <div class="p-6 border-b border-edge">
          <h2 class="text-2xl font-bold text-strong">{{ showAddModal ? '添加章节' : '编辑章节' }}</h2>
        </div>
        <form @submit.prevent="handleSubmit" class="p-6 space-y-6">
          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">章节标题 *</label>
            <input
              v-model="form.title"
              type="text"
              required
              class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500"
              placeholder="请输入章节标题"
            />
          </div>
          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">音频文件 *</label>
            <div class="border-2 border-dashed border-edge rounded-xl p-6 text-center">
              <input
                ref="audioInput"
                type="file"
                accept="audio/*"
                @change="handleAudioChange"
                class="hidden"
              />
              <div v-if="form.audioFile || (editingChapter && (editingChapter.file_path || editingChapter.filePath))" class="space-y-2">
                <svg class="w-12 h-12 text-pink-400 mx-auto" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z"/>
                </svg>
                <p class="text-strong">{{ form.audioFile?.name || '已上传' }}</p>
                <button
                  type="button"
                  @click="audioInput.click()"
                  class="text-pink-400 hover:text-pink-300 text-sm"
                >
                  更换文件
                </button>
              </div>
              <div v-else @click="audioInput.click()" class="cursor-pointer">
                <svg class="w-12 h-12 text-muted mx-auto mb-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12"/>
                </svg>
                <p class="text-muted mb-1">点击上传音频文件</p>
                <p class="text-muted text-sm">支持 MP3、M4A、WAV、FLAC、OGG 等格式</p>
              </div>
            </div>
          </div>
          <div class="flex items-center justify-end gap-4 pt-4 border-t border-edge">
            <button
              type="button"
              @click="closeModal"
              class="px-6 py-3 bg-surface2 text-strong rounded-xl hover:bg-surface2 transition-colors"
            >
              取消
            </button>
            <button
              type="submit"
              :disabled="submitting"
              class="px-6 py-3 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity disabled:opacity-50"
            >
              {{ submitting ? '提交中...' : '保存' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <div v-if="showBatchModal" class="fixed inset-0 bg-black/70 flex items-center justify-center z-50 p-4">
      <div class="bg-surface rounded-2xl w-full max-w-2xl max-h-[90vh] overflow-y-auto">
        <div class="p-6 border-b border-edge">
          <h2 class="text-2xl font-bold text-strong">批量上传章节</h2>
          <p class="text-muted text-sm mt-1">选择或拖拽多个音频文件，章节名默认为文件名</p>
        </div>
        <div class="p-6">
          <div
            @dragover.prevent="dragover = true"
            @dragleave.prevent="dragover = false"
            @drop.prevent="handleDrop"
            @click="batchInput.click()"
            :class="[
              'border-2 border-dashed rounded-xl p-12 text-center cursor-pointer transition-colors',
              dragover ? 'border-pink-500 bg-pink-500/10' : 'border-edge hover:border-edge'
            ]"
          >
            <input
              ref="batchInput"
              type="file"
              accept="audio/*"
              multiple
              @change="handleBatchSelect"
              class="hidden"
            />
            <svg class="w-16 h-16 text-muted mx-auto mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12"/>
            </svg>
            <p class="text-strong2 mb-2 text-lg">点击或拖拽音频文件到此处</p>
            <p class="text-muted text-sm">支持多选，支持 MP3、M4A、WAV、FLAC、OGG 等格式</p>
          </div>

          <div v-if="batchFiles.length > 0" class="mt-6">
            <h3 class="text-strong font-medium mb-3">已选择 {{ batchFiles.length }} 个文件：</h3>
            <div class="max-h-48 overflow-y-auto space-y-2">
              <div
                v-for="(file, index) in batchFiles"
                :key="index"
                class="flex items-center gap-3 bg-surface2 rounded-lg p-3"
              >
                <svg class="w-5 h-5 text-pink-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 19V6l12-3v13M9 19c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zm12-3c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zM9 10l12-3"/>
                </svg>
                <span class="text-strong2 flex-1 truncate">{{ file.name }}</span>
                <button
                  @click.stop="removeFile(index)"
                  class="text-muted hover:text-red-400 transition-colors"
                >
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M6 18L18 6M6 6l12 12"/>
                  </svg>
                </button>
              </div>
            </div>
          </div>

          <div v-if="uploadProgress" class="mt-4">
            <div class="flex items-center justify-between text-sm text-muted mb-2">
              <span>上传中...</span>
              <span>{{ uploadProgress }}</span>
            </div>
            <div class="w-full bg-surface2 rounded-full h-2">
              <div
                class="bg-gradient-to-r from-pink-500 to-purple-600 h-2 rounded-full transition-all"
                :style="{ width: uploadProgress }"
              ></div>
            </div>
          </div>

          <div class="flex items-center justify-end gap-4 mt-6 pt-6 border-t border-edge">
            <button
              type="button"
              @click="closeBatchModal"
              class="px-6 py-3 bg-surface2 text-strong rounded-xl hover:bg-surface2 transition-colors"
            >
              取消
            </button>
            <button
              @click="handleBatchUpload"
              :disabled="batchFiles.length === 0 || uploading"
              class="px-6 py-3 bg-gradient-to-r from-green-500 to-teal-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity disabled:opacity-50"
            >
              {{ uploading ? '上传中...' : `上传 ${batchFiles.length} 个文件` }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import Layout from '../components/Layout.vue'
import api from '../services/api'

const route = useRoute()
const router = useRouter()
const album = ref(null)
const chapters = ref([])
const loading = ref(true)
const showAddModal = ref(false)
const showEditModal = ref(false)
const showBatchModal = ref(false)
const submitting = ref(false)
const uploading = ref(false)
const editingChapter = ref(null)
const audioInput = ref(null)
const batchInput = ref(null)
const batchFiles = ref([])
const dragover = ref(false)
const uploadProgress = ref('')
const rowEls = ref([])
const dragInfo = ref(null)

// ---- 手柄拖拽排序（Pointer Events，兼容鼠标与手机触摸；仅手柄区域禁用触摸滚动） ----
const startDrag = (index, e) => {
  if (dragInfo.value) return
  const row = rowEls.value[index]
  if (!row) return
  // 行距 = 相邻两行顶部的距离（包含列表间距），拖拽定位更准确
  const nextRow = rowEls.value[index + 1]
  const rowHeight = nextRow
    ? nextRow.offsetTop - row.offsetTop
    : row.offsetHeight + 12
  dragInfo.value = {
    index,
    startY: e.clientY,
    targetIndex: index,
    rowHeight
  }
  e.preventDefault()
  document.addEventListener('pointermove', onDragMove)
  document.addEventListener('pointerup', onDragEnd)
  document.addEventListener('pointercancel', onDragEnd)
}

const onDragMove = (e) => {
  const d = dragInfo.value
  if (!d) return
  const delta = e.clientY - d.startY
  const steps = Math.round(delta / d.rowHeight)
  d.targetIndex = Math.max(0, Math.min(chapters.value.length - 1, d.index + steps))
}

const onDragEnd = () => {
  document.removeEventListener('pointermove', onDragMove)
  document.removeEventListener('pointerup', onDragEnd)
  document.removeEventListener('pointercancel', onDragEnd)
  const d = dragInfo.value
  dragInfo.value = null
  if (!d || d.targetIndex === d.index) return
  const list = [...chapters.value]
  const [moved] = list.splice(d.index, 1)
  list.splice(d.targetIndex, 0, moved)
  chapters.value = list
  saveOrder()
}

const form = ref({
  title: '',
  audioFile: null
})

const loadData = async () => {
  loading.value = true
  try {
    const [albumRes, chaptersRes] = await Promise.all([
      api.getAlbum(route.params.id),
      api.getAlbumChapters(route.params.id)
    ])
    album.value = albumRes.data
    chapters.value = chaptersRes.data
    rowEls.value = []
  } catch (error) {
    console.error('Failed to load data:', error)
    alert('加载数据失败')
  } finally {
    loading.value = false
  }
}

// ↑↓ 按钮已移除（排序通过拖拽手柄完成）

const saveOrder = async () => {
  try {
    await api.reorderChapters(chapters.value.map(c => c.id))
  } catch (err) {
    console.error('Failed to save order:', err)
    alert('保存排序失败: ' + (err.response?.data?.error || err.message))
    await loadData()
  }
}

onMounted(() => {
  loadData()
})

const editChapter = (chapter) => {
  editingChapter.value = chapter
  form.value = {
    title: chapter.title,
    audioFile: null
  }
  showEditModal.value = true
}

const deleteChapter = async (id) => {
  if (!confirm('确定要删除这个章节吗？')) return
  try {
    await api.deleteChapter(id)
    await loadData()
  } catch (error) {
    console.error('Failed to delete chapter:', error)
    alert('删除章节失败')
  }
}

const handleAudioChange = (e) => {
  const file = e.target.files[0]
  if (file) {
    form.value.audioFile = file
    if (!form.value.title) {
      const ext = file.name.lastIndexOf('.')
      form.value.title = ext > 0 ? file.name.substring(0, ext) : file.name
    }
  }
}

const handleSubmit = async () => {
  submitting.value = true
  try {
    const formData = new FormData()
    formData.append('title', form.value.title)
    if (form.value.audioFile) {
      formData.append('audio', form.value.audioFile)
    }

    if (showAddModal.value) {
      await api.addChapter(route.params.id, formData)
    } else {
      await api.updateChapter(editingChapter.value.id, formData)
    }

    await loadData()
    closeModal()
  } catch (error) {
    console.error('Failed to save chapter:', error)
    alert('保存章节失败')
  } finally {
    submitting.value = false
  }
}

const closeModal = () => {
  showAddModal.value = false
  showEditModal.value = false
  editingChapter.value = null
  form.value = {
    title: '',
    audioFile: null
  }
  if (audioInput.value) {
    audioInput.value.value = ''
  }
}

const handleBatchSelect = (e) => {
  const files = Array.from(e.target.files)
  batchFiles.value = [...batchFiles.value, ...files]
}

const handleDrop = (e) => {
  dragover.value = false
  const files = Array.from(e.dataTransfer.files).filter(f => f.type.startsWith('audio/'))
  batchFiles.value = [...batchFiles.value, ...files]
}

const removeFile = (index) => {
  batchFiles.value.splice(index, 1)
}

const closeBatchModal = () => {
  showBatchModal.value = false
  batchFiles.value = []
  uploadProgress.value = ''
  if (batchInput.value) {
    batchInput.value.value = ''
  }
}

const handleBatchUpload = async () => {
  if (batchFiles.value.length === 0) return

  uploading.value = true
  uploadProgress.value = '0%'

  try {
    // 一次 multipart 请求上传全部文件（后端 batch 接口），文件名为章节标题
    const formData = new FormData()
    batchFiles.value.forEach(file => formData.append('audio', file))

    const res = await api.batchAddChapters(route.params.id, formData, (e) => {
      if (e.total > 0) {
        const pct = Math.round((e.loaded / e.total) * 100)
        uploadProgress.value = `${pct}%`
      }
    })

    const rejected = res.data?.rejected || []
    if (rejected.length > 0) {
      alert(`上传完成，但 ${rejected.length} 个文件被拒绝（格式不支持或校验失败）：\n${rejected.join('、')}`)
    }

    await loadData()
    closeBatchModal()
  } catch (error) {
    console.error('Failed to batch upload:', error)
    alert('批量上传失败: ' + (error.response?.data?.error || error.message))
  } finally {
    uploading.value = false
    uploadProgress.value = ''
  }
}
</script>
