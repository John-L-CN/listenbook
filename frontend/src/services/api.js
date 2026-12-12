import axios from 'axios'

const api = axios.create({
  baseURL: '/api',
  timeout: 30000
})

api.interceptors.request.use(config => {
  const token = localStorage.getItem('auth_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

api.interceptors.response.use(
  response => response,
  error => {
    if (error.response?.status === 401) {
      localStorage.removeItem('auth_token')
      if (window.location.pathname.startsWith('/admin')) {
        window.location.href = '/admin/login'
      }
    }
    return Promise.reject(error)
  }
)

export default {
  auth(password) {
    return api.post('/auth', { password })
  },

  getAlbums() {
    return api.get('/albums')
  },
  getAlbum(id) {
    return api.get(`/albums/${id}`)
  },
  getAlbumChapters(id) {
    return api.get(`/albums/${id}/chapters`)
  },
  getChapterProgress(chapterId) {
    return api.get(`/chapters/${chapterId}/progress`)
  },
  saveChapterProgress(chapterId, progress) {
    return api.post(`/chapters/${chapterId}/progress`, { progress })
  },
  createAlbum(formData) {
    return api.post('/albums', formData, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  },
  updateAlbum(id, formData) {
    return api.put(`/albums/${id}`, formData, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  },
  deleteAlbum(id) {
    return api.delete(`/albums/${id}`)
  },
  addChapter(albumId, formData) {
    return api.post(`/albums/${albumId}/chapters`, formData, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  },
  batchAddChapters(albumId, formData, onProgress) {
    return api.post(`/albums/${albumId}/chapters/batch`, formData, {
      headers: { 'Content-Type': 'multipart/form-data' },
      onUploadProgress: onProgress
    })
  },
  updateChapter(id, formData) {
    return api.put(`/chapters/${id}`, formData, {
      headers: { 'Content-Type': 'multipart/form-data' }
    })
  },
  updateChapterDuration(id, duration) {
    return api.put(`/chapters/${id}`, { duration })
  },
  deleteChapter(id) {
    return api.delete(`/chapters/${id}`)
  },
  reorderChapters(chapterIds) {
    return api.post('/chapters/reorder', { chapter_ids: chapterIds })
  },
  search(keyword) {
    return api.get('/search', { params: { q: keyword } })
  },
  downloadAlbum(albumId) {
    return api.get(`/albums/${albumId}/download`, {
      responseType: 'blob'
    })
  },
  downloadChapter(chapterId) {
    return api.get(`/chapters/${chapterId}/download`, {
      responseType: 'blob'
    })
  },
  downloadChapters(chapterIds, albumTitle) {
    return api.post('/chapters/download', {
      chapter_ids: chapterIds,
      album_title: albumTitle
    }, {
      responseType: 'blob'
    })
  },
  generateTTS(payload) {
    return api.post('/tts/generate', payload)
  },
  getTTSTask(taskId) {
    return api.get(`/tts/tasks/${taskId}`)
  },
  listTTSTasks() {
    return api.get('/tts/tasks')
  },
  getTTSModels() {
    return api.get('/tts/models')
  },
  getDoubaoCookie() {
    return api.get('/tts/doubao/cookie')
  },
  updateDoubaoCookie(cookie) {
    return api.put('/tts/doubao/cookie', { cookie })
  },
  testDoubaoCookie() {
    return api.post('/tts/doubao/cookie/test')
  },
  getQRCode() {
    return api.post('/tts/doubao/qr-code')
  },
  checkQRStatus(sessionId) {
    return api.post('/tts/doubao/qr-status', { session_id: sessionId })
  },
  // 浏览器扫码登录（browser-login sidecar）
  browserQREnabled() {
    return api.get('/tts/doubao/browser-qr/enabled')
  },
  startBrowserQR() {
    return api.post('/tts/doubao/browser-qr/start')
  },
  checkBrowserQR(session) {
    return api.post('/tts/doubao/browser-qr/status', { session })
  },
  cancelBrowserQR() {
    return api.post('/tts/doubao/browser-qr/cancel')
  }
}
