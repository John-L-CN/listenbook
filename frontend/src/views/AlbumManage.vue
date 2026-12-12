<template>
  <Layout>
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
      <div class="flex flex-wrap items-center justify-between gap-3 mb-8">
        <div>
          <h1 class="text-3xl font-bold text-strong mb-2">专辑管理</h1>
          <p class="text-muted">管理您的有声书专辑</p>
        </div>
        <button
          @click="showAddModal = true"
          class="px-6 py-3 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity"
        >
          添加专辑
        </button>
      </div>

      <div v-if="loading" class="flex items-center justify-center py-20">
        <div class="animate-spin rounded-full h-12 w-12 border-b-2 border-pink-500"></div>
      </div>

      <div v-else-if="albums.length === 0" class="text-center py-20 bg-surface rounded-2xl border border-edge">
        <svg class="w-16 h-16 text-muted mx-auto mb-4" fill="none" stroke="currentColor" viewBox="0 0 24 24">
          <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"/>
        </svg>
        <h3 class="text-xl font-medium text-muted mb-2">暂无专辑</h3>
        <p class="text-muted mb-6">点击上方按钮添加您的第一本有声书</p>
        <button
          @click="showAddModal = true"
          class="px-6 py-3 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl"
        >
          添加专辑
        </button>
      </div>

      <div v-else class="space-y-4">
        <div
          v-for="album in albums"
          :key="album.id"
          class="bg-surface rounded-2xl p-6 border border-edge hover:border-edge transition-colors"
        >
          <div class="flex items-start gap-6">
            <div class="w-32 h-32 flex-shrink-0 rounded-xl overflow-hidden bg-surface2">
              <img
                :src="album.cover_path || album.coverPath || '/default-cover.svg'"
                :alt="album.title"
                class="w-full h-full object-cover"
              />
            </div>
            <div class="flex-1 min-w-0">
              <h3 class="text-xl font-bold text-strong mb-2">{{ album.title }}</h3>
              <p class="text-muted mb-4 line-clamp-2">{{ album.description || '暂无描述' }}</p>
              <div class="flex items-center gap-4 text-sm text-muted">
                <span>{{ new Date((album.created_at || album.createdAt || 0) * 1000).toLocaleDateString() }}</span>
              </div>
            </div>
            <div class="flex flex-col gap-3">
              <button
                @click="editAlbum(album)"
                class="px-4 py-2 bg-surface2 text-strong rounded-lg hover:bg-surface2 transition-colors"
              >
                编辑
              </button>
              <router-link
                :to="`/admin/albums/${album.id}/chapters`"
                class="px-4 py-2 bg-pink-500/20 text-pink-400 rounded-lg hover:bg-pink-500/30 transition-colors text-center"
              >
                章节
              </router-link>
              <button
                @click="deleteAlbum(album.id)"
                class="px-4 py-2 bg-red-500/20 text-red-400 rounded-lg hover:bg-red-500/30 transition-colors"
              >
                删除
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>

    <div v-if="showAddModal || showEditModal" class="fixed inset-0 bg-black/70 flex items-center justify-center z-50 p-4">
      <div class="bg-surface rounded-2xl w-full max-w-2xl max-h-[90vh] overflow-y-auto">
        <div class="p-6 border-b border-edge">
          <h2 class="text-2xl font-bold text-strong">{{ showAddModal ? '添加专辑' : '编辑专辑' }}</h2>
        </div>
        <form @submit.prevent="handleSubmit" class="p-6 space-y-6">
          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">专辑标题 *</label>
            <input
              v-model="form.title"
              type="text"
              required
              class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500"
              placeholder="请输入专辑标题"
            />
          </div>
          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">专辑描述</label>
            <textarea
              v-model="form.description"
              rows="4"
              class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 resize-none"
              placeholder="请输入专辑描述"
            ></textarea>
          </div>
          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">专辑封面</label>
            <div class="flex items-start gap-6">
              <div class="w-32 h-32 bg-surface2 rounded-xl overflow-hidden flex-shrink-0">
                <img
                  v-if="form.coverPreview || (editingAlbum && (editingAlbum.cover_path || editingAlbum.coverPath))"
                  :src="form.coverPreview || editingAlbum.cover_path || editingAlbum.coverPath"
                  class="w-full h-full object-cover"
                />
                <div v-else class="w-full h-full flex items-center justify-center text-muted">
                  <svg class="w-12 h-12" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                    <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z"/>
                  </svg>
                </div>
              </div>
              <div class="flex-1">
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
                  class="px-4 py-2 bg-surface2 text-strong rounded-lg hover:bg-surface2 transition-colors"
                >
                  选择图片
                </button>
                <p class="text-muted text-sm mt-2">支持 JPG、PNG 格式</p>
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
  </Layout>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import { useRouter } from 'vue-router'
import Layout from '../components/Layout.vue'
import api from '../services/api'

const router = useRouter()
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
