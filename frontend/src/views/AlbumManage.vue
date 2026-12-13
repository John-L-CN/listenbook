<template>
  <Layout>
    <div class="max-w-5xl mx-auto px-4 sm:px-6 lg:px-8 py-6 sm:py-10">
      <!-- 页面头部 -->
      <div class="flex flex-wrap items-center justify-between gap-4 mb-6 sm:mb-8">
        <div class="flex items-center gap-3 min-w-0">
          <router-link
            to="/admin"
            class="w-9 h-9 rounded-full bg-surface border border-edge/50 flex items-center justify-center text-muted hover:text-strong transition-colors shrink-0"
            title="返回管理中心"
            aria-label="返回管理中心"
          >
            <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" d="M15 19l-7-7 7-7"/>
            </svg>
          </router-link>
          <div class="min-w-0">
            <h1 class="text-2xl sm:text-3xl font-semibold tracking-[-0.025em] text-strong">专辑管理</h1>
            <p class="text-xs sm:text-sm text-muted mt-0.5">共 {{ albums.length }} 部有声书专辑</p>
          </div>
        </div>
        <button @click="showAddModal = true" class="apple-btn-primary shrink-0">
          <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.2" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M12 4v16m8-8H4"/>
          </svg>
          新建专辑
        </button>
      </div>

      <!-- 加载状态 -->
      <div v-if="loading" class="space-y-3">
        <div v-for="n in 4" :key="n" class="apple-card p-4 sm:p-5 h-28 animate-pulse"></div>
      </div>

      <!-- 空状态 -->
      <div v-else-if="albums.length === 0" class="apple-card py-16 px-4 text-center">
        <div class="w-12 h-12 rounded-2xl bg-surface2 flex items-center justify-center mx-auto mb-4 text-muted">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" stroke-width="1.6" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"/>
          </svg>
        </div>
        <h3 class="text-lg font-semibold text-strong mb-1.5">暂无专辑</h3>
        <p class="text-sm text-muted mb-6">点击上方「新建专辑」创建您的第一本有声书</p>
        <button @click="showAddModal = true" class="apple-btn-primary">
          新建专辑
        </button>
      </div>

      <!-- 专辑列表 -->
      <div v-else class="space-y-3 sm:space-y-4">
        <div
          v-for="album in albums"
          :key="album.id"
          class="apple-card p-4 sm:p-5 flex flex-col sm:flex-row sm:items-center gap-4"
        >
          <div class="flex items-center gap-3.5 sm:gap-4 flex-1 min-w-0">
            <AlbumCover
              :album="album"
              size="sm"
              rounded="rounded-[12px]"
              class="w-16 h-16 sm:w-20 sm:h-20 shrink-0"
            />
            <div class="flex-1 min-w-0">
              <h3 class="text-base sm:text-lg font-semibold text-strong truncate" :title="album.title">
                {{ album.title }}
              </h3>
              <p class="text-xs sm:text-sm text-muted line-clamp-2 mt-0.5 break-words">
                {{ album.description || '暂无描述' }}
              </p>
              <p class="text-[11px] text-muted tabular-nums mt-1.5">
                创建于 {{ new Date((album.created_at || album.createdAt || 0) * 1000).toLocaleDateString() }}
              </p>
            </div>
          </div>

          <div class="grid grid-cols-3 sm:flex sm:items-center gap-2 shrink-0">
            <router-link
              :to="`/admin/albums/${album.id}/chapters`"
              class="apple-btn-primary !px-3.5 !py-2 !text-xs sm:!text-[13px] text-center"
            >
              章节
            </router-link>
            <button
              @click="editAlbum(album)"
              class="apple-btn-secondary !px-3.5 !py-2 !text-xs sm:!text-[13px]"
            >
              编辑
            </button>
            <button
              @click="deleteAlbum(album.id)"
              class="apple-btn-danger !px-3.5 !py-2 !text-xs sm:!text-[13px]"
            >
              删除
            </button>
          </div>
        </div>
      </div>
    </div>

    <!-- 新建 / 编辑弹窗 -->
    <div
      v-if="showAddModal || showEditModal"
      class="fixed inset-0 bg-black/45 backdrop-blur-md flex items-center justify-center z-50 p-4"
    >
      <div class="apple-card w-full max-w-xl max-h-[90dvh] overflow-y-auto">
        <div class="px-5 sm:px-6 py-4 border-b border-edge/45 flex items-center justify-between gap-3">
          <h2 class="text-lg font-semibold text-strong">{{ showAddModal ? '新建专辑' : '编辑专辑' }}</h2>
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
            <label class="block text-xs font-medium text-strong2 mb-1.5">专辑标题 *</label>
            <input
              v-model="form.title"
              type="text"
              required
              class="apple-input"
              placeholder="请输入专辑标题"
            />
          </div>

          <div>
            <label class="block text-xs font-medium text-strong2 mb-1.5">专辑描述</label>
            <textarea
              v-model="form.description"
              rows="3"
              class="apple-input resize-none"
              placeholder="请输入专辑描述（可选）"
            ></textarea>
          </div>

          <div>
            <label class="block text-xs font-medium text-strong2 mb-2">专辑封面</label>
            <div class="flex flex-wrap items-center gap-4">
              <div class="w-24 h-24 rounded-[14px] overflow-hidden bg-surface2 shrink-0 ring-1 ring-inset ring-strong/10">
                <img
                  v-if="form.coverPreview"
                  :src="form.coverPreview"
                  alt="封面预览"
                  class="w-full h-full object-cover"
                />
                <AlbumCover
                  v-else-if="editingAlbum"
                  :album="editingAlbum"
                  size="sm"
                  rounded="rounded-[14px]"
                  class="w-full h-full"
                />
                <div v-else class="w-full h-full flex items-center justify-center text-muted">
                  <svg class="w-8 h-8 opacity-60" fill="none" stroke="currentColor" stroke-width="1.6" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"/>
                  </svg>
                </div>
              </div>
              <div class="flex-1 min-w-[160px]">
                <input
                  ref="coverInput"
                  type="file"
                  accept="image/*"
                  @change="handleCoverChange"
                  class="hidden"
                />
                <button
                  type="button"
                  @click="coverInput.click()"
                  class="apple-btn-secondary !px-4 !py-2 !text-xs sm:!text-sm"
                >
                  选择图片
                </button>
                <p class="text-muted text-xs mt-2">支持 JPG、PNG、WebP；未上传将自动生成典藏排版封面</p>
              </div>
            </div>
          </div>

          <div class="flex items-center justify-end gap-2.5 pt-4 border-t border-edge/45">
            <button type="button" @click="closeModal" class="apple-btn-secondary">
              取消
            </button>
            <button type="submit" :disabled="submitting" class="apple-btn-primary">
              {{ submitting ? '保存中…' : '保存' }}
            </button>
          </div>
        </form>
      </div>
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
const showAddModal = ref(false)
const showEditModal = ref(false)
const submitting = ref(false)
const editingAlbum = ref(null)
const coverInput = ref(null)

const form = ref({
  title: '',
  description: '',
  coverFile: null,
  coverPreview: ''
})

const loadAlbums = async () => {
  loading.value = true
  try {
    const response = await api.getAlbums()
    albums.value = response.data
  } catch (error) {
    console.error('Failed to load albums:', error)
    alert('加载专辑失败')
  } finally {
    loading.value = false
  }
}

const editAlbum = (album) => {
  editingAlbum.value = album
  form.value = {
    title: album.title,
    description: album.description,
    coverFile: null,
    coverPreview: ''
  }
  showEditModal.value = true
}

const deleteAlbum = async (id) => {
  if (!confirm('确定要删除这个专辑吗？')) return
  try {
    await api.deleteAlbum(id)
    await loadAlbums()
  } catch (error) {
    console.error('Failed to delete album:', error)
    alert('删除专辑失败')
  }
}

const handleCoverChange = (e) => {
  const file = e.target.files[0]
  if (file) {
    form.value.coverFile = file
    form.value.coverPreview = URL.createObjectURL(file)
  }
}

const handleSubmit = async () => {
  submitting.value = true
  try {
    const formData = new FormData()
    formData.append('title', form.value.title)
    if (form.value.description) {
      formData.append('description', form.value.description)
    }
    if (form.value.coverFile) {
      formData.append('cover', form.value.coverFile)
    }

    if (showAddModal.value) {
      await api.createAlbum(formData)
    } else {
      await api.updateAlbum(editingAlbum.value.id, formData)
    }

    await loadAlbums()
    closeModal()
  } catch (error) {
    console.error('Failed to save album:', error)
    alert('保存专辑失败')
  } finally {
    submitting.value = false
  }
}

const closeModal = () => {
  showAddModal.value = false
  showEditModal.value = false
  editingAlbum.value = null
  form.value = {
    title: '',
    description: '',
    coverFile: null,
    coverPreview: ''
  }
  if (coverInput.value) {
    coverInput.value.value = ''
  }
}

onMounted(() => {
  loadAlbums()
})
</script>
