<template>
  <Layout>
    <div class="max-w-7xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
      <div class="mb-8">
        <h1 class="text-3xl font-bold text-strong mb-2">后台管理</h1>
        <p class="text-muted">管理您的有声书库</p>
      </div>

      <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
        <router-link
          to="/admin/albums"
          class="bg-surface rounded-2xl p-6 border border-edge hover:border-pink-500 transition-all duration-300 group"
        >
          <div class="flex items-center gap-4">
            <div class="w-16 h-16 bg-gradient-to-br from-pink-500 to-purple-600 rounded-xl flex items-center justify-center">
              <svg class="w-8 h-8 text-strong" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"/>
              </svg>
            </div>
            <div>
              <h3 class="text-xl font-bold text-strong group-hover:text-pink-400 transition-colors">专辑管理</h3>
              <p class="text-muted mt-1">添加、编辑和删除专辑</p>
            </div>
          </div>
        </router-link>
        <router-link
          to="/admin/tts"
          class="bg-surface rounded-2xl p-6 border border-edge hover:border-pink-500 transition-all duration-300 group"
        >
          <div class="flex items-center gap-4">
            <div class="w-16 h-16 bg-gradient-to-br from-green-500 to-teal-600 rounded-xl flex items-center justify-center">
              <svg class="w-8 h-8 text-strong" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M19 11a7 7 0 01-7 7m0 0a7 7 0 01-7-7m7 7v4m0 0H8m4 0h4m-4-8a3 3 0 01-3-3V5a3 3 0 116 0v6a3 3 0 01-3 3z"/>
              </svg>
            </div>
            <div>
              <h3 class="text-xl font-bold text-strong group-hover:text-green-400 transition-colors">TTS 有声书制作</h3>
              <p class="text-muted mt-1">文本转语音，自动生成有声书</p>
            </div>
          </div>
        </router-link>
        <router-link
          to="/admin/settings"
          class="bg-surface rounded-2xl p-6 border border-edge hover:border-pink-500 transition-all duration-300 group"
        >
          <div class="flex items-center gap-4">
            <div class="w-16 h-16 bg-gradient-to-br from-blue-500 to-indigo-600 rounded-xl flex items-center justify-center">
              <svg class="w-8 h-8 text-strong" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M10.325 4.317c.426-1.756 2.924-1.756 3.35 0a1.724 1.724 0 002.573 1.066c1.543-.94 3.31.826 2.37 2.37a1.724 1.724 0 001.065 2.572c1.756.426 1.756 2.924 0 3.35a1.724 1.724 0 00-1.066 2.573c.94 1.543-.826 3.31-2.37 2.37a1.724 1.724 0 00-2.572 1.065c-.426 1.756-2.924 1.756-3.35 0a1.724 1.724 0 00-2.573-1.066c-1.543.94-3.31-.826-2.37-2.37a1.724 1.724 0 00-1.065-2.572c-1.756-.426-1.756-2.924 0-3.35a1.724 1.724 0 001.066-2.573c-.94-1.543.826-3.31 2.37-2.37.996.608 2.296.07 2.572-1.065z"/>
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 12a3 3 0 11-6 0 3 3 0 016 0z"/>
              </svg>
            </div>
            <div>
              <h3 class="text-xl font-bold text-strong group-hover:text-blue-400 transition-colors">设置</h3>
              <p class="text-muted mt-1">网站名称、Logo、API Key 与讲读提示词</p>
            </div>
          </div>
        </router-link>
      </div>

      <div class="mt-12">
        <h2 class="text-xl font-bold text-strong mb-4">最近专辑</h2>
        <div v-if="loading" class="flex items-center justify-center py-12">
          <div class="animate-spin rounded-full h-10 w-10 border-b-2 border-pink-500"></div>
        </div>
        <div v-else-if="albums.length === 0" class="text-center py-12 bg-surface rounded-2xl">
          <svg class="w-12 h-12 text-muted mx-auto mb-3" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12h6m-6 4h6m2 5H7a2 2 0 01-2-2V5a2 2 0 012-2h5.586a1 1 0 01.707.293l5.414 5.414a1 1 0 01.293.707V19a2 2 0 01-2 2z"/>
          </svg>
          <p class="text-muted">暂无专辑</p>
        </div>
        <div v-else class="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-4">
          <div
            v-for="album in albums.slice(0, 8)"
            :key="album.id"
            class="bg-surface rounded-xl overflow-hidden border border-edge"
          >
            <div class="aspect-square">
              <img
                :src="album.cover_path || album.coverPath || '/default-cover.svg'"
                :alt="album.title"
                class="w-full h-full object-cover"
              />
            </div>
            <div class="p-3">
              <h4 class="text-strong font-medium truncate">{{ album.title }}</h4>
            </div>
          </div>
        </div>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, onMounted } from 'vue'
import Layout from '../components/Layout.vue'
import api from '../services/api'

const albums = ref([])
const loading = ref(true)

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
