<template>
  <Layout>
    <div class="max-w-5xl mx-auto px-4 sm:px-6 lg:px-8 py-6 sm:py-10">
      <!-- 页面头部 -->
      <div class="flex flex-wrap items-center justify-between gap-4 mb-6 sm:mb-8">
        <div class="flex items-center gap-3 min-w-0 flex-1">
          <button
            @click="$router.back()"
            class="w-9 h-9 rounded-full bg-surface border border-edge/50 flex items-center justify-center text-muted hover:text-strong transition-colors shrink-0"
            aria-label="返回"
          >
            <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M15 19l-7-7 7-7"/>
            </svg>
          </button>
          <div class="min-w-0">
            <h1 class="text-xl sm:text-3xl font-semibold tracking-[-0.025em] text-strong truncate">
              {{ album?.title || '章节管理' }}
            </h1>
            <p class="text-xs sm:text-sm text-muted mt-0.5 tabular-nums">章节管理 · 共 {{ chapters.length }} 个章节</p>
          </div>
        </div>

        <div class="flex flex-wrap items-center gap-2.5 shrink-0">
          <button @click="showBatchModal = true" class="apple-btn-secondary">
            批量上传
          </button>
          <button @click="showAddModal = true" class="apple-btn-primary">
            <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M12 4v16m8-8H4"/>
            </svg>
            添加章节
          </button>
        </div>
      </div>

      <!-- 加载状态 -->
      <div v-if="loading" class="apple-card divide-y divide-edge/40">
        <div v-for="n in 5" :key="n" class="h-16 px-5 py-4 animate-pulse bg-surface"></div>
      </div>

      <!-- 空状态 -->
      <div v-else-if="chapters.length === 0" class="apple-card py-16 px-4 text-center">
        <div class="w-12 h-12 rounded-2xl bg-surface2 flex items-center justify-center mx-auto mb-4 text-muted">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" stroke-width="1.6" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M9 19V6l12-3v13M9 19c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zm12-3c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zM9 10l12-3"/>
          </svg>
        </div>
        <h3 class="text-lg font-semibold text-strong mb-1.5">暂无章节</h3>
        <p class="text-sm text-muted mb-6">添加单个章节或批量上传音频文件</p>
        <div class="flex flex-wrap items-center justify-center gap-3">
          <button @click="showBatchModal = true" class="apple-btn-secondary">批量上传</button>
          <button @click="showAddModal = true" class="apple-btn-primary">添加章节</button>
        </div>
      </div>

      <!-- 章节排序列表 -->
      <div v-else class="space-y-3">
        <div class="apple-card overflow-hidden divide-y divide-edge/40">
          <div
            v-for="(chapter, index) in chapters"
            :key="chapter.id"
            :ref="el => { if (el) rowEls[index] = el }"
            class="flex items-center gap-2.5 sm:gap-4 px-3.5 sm:px-5 py-3.5 transition-colors bg-surface"
            :class="{
              'opacity-45 bg-surface2/60': dragInfo && dragInfo.index === index,
              'ring-2 ring-inset ring-accent/70 bg-accent/[0.05]': dragInfo && dragInfo.targetIndex === index && dragInfo.index !== index
            }"
          >
            <div
              class="drag-handle flex items-center gap-2 sm:gap-3 cursor-grab active:cursor-grabbing select-none touch-none shrink-0 py-1"
              title="按住手柄拖动排序"
              @pointerdown="startDrag(index, $event)"
            >
              <svg class="w-4 h-4 text-muted shrink-0" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M4 9h16M4 15h16"/>
              </svg>
              <span class="w-7 h-7 bg-surface2 rounded-lg flex items-center justify-center text-muted font-semibold text-xs tabular-nums shrink-0">
                {{ index + 1 }}
              </span>
            </div>

            <div class="flex-1 min-w-0">
              <h4 class="text-strong text-sm sm:text-[15px] font-medium break-words line-clamp-2 leading-snug" :title="chapter.title">
                {{ chapter.title }}
              </h4>
              <p class="text-[11px] mt-0.5" :class="(chapter.file_path || chapter.filePath) ? 'text-muted' : 'text-warning font-medium'">
                {{ (chapter.file_path || chapter.filePath) ? '音频已就绪' : '未上传音频' }}
              </p>
            </div>

            <div class="flex items-center gap-1.5 sm:gap-2 shrink-0">
              <button
                @click="editChapter(chapter)"
                class="apple-btn-secondary !px-3 !py-1.5 !text-xs"
              >
                编辑
              </button>
              <button
                @click="deleteChapter(chapter.id)"
                class="apple-btn-danger !px-3 !py-1.5 !text-xs"
              >
                删除
              </button>
            </div>
          </div>
        </div>
        <p class="text-muted text-xs text-center pt-1">按住左侧手柄上下拖动可调整章节顺序，松开后自动保存</p>
      </div>
    </div>

    <!-- 添加 / 编辑章节弹窗 -->
    <div
      v-if="showAddModal || showEditModal"
      class="fixed inset-0 bg-black/45 backdrop-blur-md flex items-center justify-center z-50 p-4"
    >
      <div class="apple-card w-full max-w-lg max-h-[90dvh] overflow-y-auto">
        <div class="px-5 sm:px-6 py-4 border-b border-edge/45 flex items-center justify-between gap-3">
          <h2 class="text-lg font-semibold text-strong">{{ showAddModal ? '添加章节' : '编辑章节' }}</h2>
          <button
            type="button"
            @click="closeModal"
            class="w-8 h-8 rounded-full flex items-center justify-center text-muted hover:text-strong hover:bg-nav-hover transition-colors"
            aria-label="关闭"
          >
            <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"/>
            </svg>
          </button>
        </div>

        <form @submit.prevent="handleSubmit" class="p-5 sm:p-6 space-y-5">
          <div>
            <label class="block text-xs font-medium text-strong2 mb-1.5">章节标题 *</label>
            <input
              v-model="form.title"
              type="text"
              required
              class="apple-input"
              placeholder="请输入章节标题"
            />
          </div>

          <div>
            <label class="block text-xs font-medium text-strong2 mb-2">音频文件 *</label>
            <div class="border border-dashed border-edge rounded-[16px] bg-surface2/45 p-6 text-center">
              <input
                ref="audioInput"
                type="file"
                accept="audio/*"
                @change="handleAudioChange"
                class="hidden"
              />
              <div
                v-if="form.audioFile || (editingChapter && (editingChapter.file_path || editingChapter.filePath))"
                class="space-y-2"
              >
                <div class="w-10 h-10 rounded-full bg-success/15 text-success flex items-center justify-center mx-auto">
                  <svg class="w-5 h-5" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7"/>
                  </svg>
                </div>
                <p class="text-sm font-medium text-strong truncate px-2">{{ form.audioFile?.name || '已有音频文件' }}</p>
                <button
                  type="button"
                  @click="audioInput.click()"
                  class="text-accent hover:opacity-80 text-xs font-medium"
                >
                  更换音频文件
                </button>
              </div>
              <div v-else @click="audioInput.click()" class="cursor-pointer py-2">
                <svg class="w-10 h-10 text-muted mx-auto mb-2.5 opacity-70" fill="none" stroke="currentColor" stroke-width="1.6" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12"/>
                </svg>
                <p class="text-sm font-medium text-strong">点击选择音频文件</p>
                <p class="text-muted text-xs mt-1">支持 MP3、M4A、WAV、FLAC、OGG 等格式</p>
              </div>
            </div>
          </div>

          <div class="flex items-center justify-end gap-2.5 pt-4 border-t border-edge/45">
            <button type="button" @click="closeModal" class="apple-btn-secondary">取消</button>
            <button type="submit" :disabled="submitting" class="apple-btn-primary">
              {{ submitting ? '保存中…' : '保存' }}
            </button>
          </div>
        </form>
      </div>
    </div>

    <!-- 批量上传弹窗 -->
    <div
      v-if="showBatchModal"
      class="fixed inset-0 bg-black/45 backdrop-blur-md flex items-center justify-center z-50 p-4"
    >
      <div class="apple-card w-full max-w-2xl max-h-[90dvh] overflow-y-auto">
        <div class="px-5 sm:px-6 py-4 border-b border-edge/45 flex items-center justify-between gap-3">
          <div>
            <h2 class="text-lg font-semibold text-strong">批量上传章节</h2>
            <p class="text-xs text-muted mt-0.5">选择或拖拽多个音频文件，默认使用文件名作为章节标题</p>
          </div>
          <button
            type="button"
            @click="closeBatchModal"
            class="w-8 h-8 rounded-full flex items-center justify-center text-muted hover:text-strong hover:bg-nav-hover transition-colors shrink-0"
            aria-label="关闭"
          >
            <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"/>
            </svg>
          </button>
        </div>

        <div class="p-5 sm:p-6">
          <div
            @dragover.prevent="dragover = true"
            @dragleave.prevent="dragover = false"
            @drop.prevent="handleDrop"
            @click="batchInput.click()"
            :class="[
              'border border-dashed rounded-[16px] p-8 sm:p-10 text-center cursor-pointer transition-colors',
              dragover ? 'border-accent bg-accent/10' : 'border-edge bg-surface2/45 hover:bg-surface2/80'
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
            <svg class="w-11 h-11 text-muted mx-auto mb-3 opacity-75" fill="none" stroke="currentColor" stroke-width="1.6" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M7 16a4 4 0 01-.88-7.903A5 5 0 1115.9 6L16 6a5 5 0 011 9.9M15 13l-3-3m0 0l-3 3m3-3v12"/>
            </svg>
            <p class="text-strong font-medium text-sm sm:text-base">点击或拖拽多个音频文件到此处</p>
            <p class="text-muted text-xs mt-1">支持多选，兼容 MP3、M4A、WAV、FLAC、OGG 等格式</p>
          </div>

          <div v-if="batchFiles.length > 0" class="mt-5">
            <h3 class="text-strong text-xs font-semibold uppercase tracking-wider mb-2.5">
              已选择 {{ batchFiles.length }} 个文件
            </h3>
            <div class="max-h-48 overflow-y-auto rounded-[14px] border border-edge/45 divide-y divide-edge/40">
              <div
                v-for="(file, index) in batchFiles"
                :key="index"
                class="flex items-center gap-3 bg-surface px-3.5 py-2.5"
              >
                <svg class="w-4 h-4 text-accent shrink-0" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                  <path stroke-linecap="round" stroke-linejoin="round" d="M9 19V6l12-3v13M9 19c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zm12-3c0 1.105-1.343 2-3 2s-3-.895-3-2 1.343-2 3-2 3 .895 3 2zM9 10l12-3"/>
                </svg>
                <span class="text-strong2 text-sm flex-1 min-w-0 truncate">{{ file.name }}</span>
                <button
                  @click.stop="removeFile(index)"
                  class="w-7 h-7 rounded-full flex items-center justify-center text-muted hover:text-danger hover:bg-danger/10 transition-colors shrink-0"
                  aria-label="移除文件"
                >
                  <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"/>
                  </svg>
                </button>
              </div>
            </div>
          </div>

          <div v-if="uploadProgress" class="mt-4">
            <div class="flex items-center justify-between text-xs text-muted mb-1.5 tabular-nums">
              <span>正在上传…</span>
              <span>{{ uploadProgress }}</span>
            </div>
            <div class="w-full bg-surface2 rounded-full h-1.5 overflow-hidden">
              <div
                class="bg-accent h-1.5 rounded-full transition-all"
                :style="{ width: uploadProgress }"
              ></div>
            </div>
          </div>

          <div class="flex items-center justify-end gap-2.5 mt-6 pt-4 border-t border-edge/45">
            <button type="button" @click="closeBatchModal" class="apple-btn-secondary">取消</button>
            <button
              @click="handleBatchUpload"
              :disabled="batchFiles.length === 0 || uploading"
              class="apple-btn-primary"
            >
              {{ uploading ? '上传中…' : `上传 ${batchFiles.length} 个文件` }}
            </button>
          </div>
        </div>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRoute } from 'vue-router'
import Layout from '../components/Layout.vue'
import api from '../services/api'

const route = useRoute()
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
  const nextRow = rowEls.value[index + 1]
  const rowHeight = nextRow
    ? nextRow.offsetTop - row.offsetTop
    : row.offsetHeight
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
    const albumRes = await api.getAlbum(route.params.id)
    album.value = albumRes.data
    chapters.value = albumRes.data.chapters || []
    rowEls.value = []
  } catch (error) {
    console.error('Failed to load data:', error)
    alert('加载数据失败')
  } finally {
    loading.value = false
  }
}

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
