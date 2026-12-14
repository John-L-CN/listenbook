import axios from 'axios'

// 默认超时：普通接口 30s；长耗时接口（TTS 生成、浏览器扫码、下载）单独放宽
const DEFAULT_TIMEOUT = 30000
const LONG_TIMEOUT = 180000
const DOWNLOAD_TIMEOUT = 600000
// PDF 绘本上传 + 大模型生成讲读稿：整条链路（抽文/出图/推理）可能好几分钟
const PDF_STORY_TIMEOUT = 900000

const api = axios.create({
  baseURL: '/api',
  timeout: DEFAULT_TIMEOUT
})

api.interceptors.request.use(config => {
  const token = localStorage.getItem('auth_token')
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  // FormData 交给浏览器/axios 自己补 boundary，手写 multipart 头会丢掉 boundary
  if (config.data instanceof FormData && config.headers) {
    delete config.headers['Content-Type']
  }
  return config
})

api.interceptors.response.use(
  response => response,
  error => {
    const status = error.response?.status
    if (status === 401) {
      localStorage.removeItem('auth_token')
      // 只有后台路由才跳登录页，公开页面（首页/专辑）不应被打断
      if (window.location.pathname.startsWith('/admin') && !window.location.pathname.startsWith('/admin/login')) {
        const redirect = encodeURIComponent(window.location.pathname + window.location.search)
        window.location.href = `/admin/login?redirect=${redirect}`
      }
    }
    return Promise.reject(error)
  }
)

// 统一从 Content-Disposition 解析下载文件名（优先 RFC 5987 的 filename*）
export function parseDownloadFilename(disposition, fallback) {
  if (!disposition) return fallback
  const utf8Match = disposition.match(/filename\*=UTF-8''([^;]+)/i)
  if (utf8Match) {
    try {
      return decodeURIComponent(utf8Match[1].trim())
    } catch (e) {
      return fallback
    }
  }
  const asciiMatch = disposition.match(/filename="?([^";]+)"?/i)
  return asciiMatch ? asciiMatch[1].trim() : fallback
}

// 触发浏览器下载（自动回收 blob URL）
export function saveBlob(data, filename) {
  const url = window.URL.createObjectURL(new Blob([data]))
  const link = document.createElement('a')
  link.href = url
  link.setAttribute('download', filename)
  document.body.appendChild(link)
  link.click()
  document.body.removeChild(link)
  window.URL.revokeObjectURL(url)
}

export default {
  auth(password) {
    return api.post('/auth', { password })
  },

  // 访问控制：是否需要登录（公开接口）、修改/开启/关闭访问密码（需已登录）
  getAccessStatus() {
    return api.get('/auth/status')
  },
  updateAccessPassword(payload) {
    return api.post('/auth/access-password', payload)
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
    return api.post('/albums', formData)
  },
  updateAlbum(id, formData) {
    return api.put(`/albums/${id}`, formData)
  },
  deleteAlbum(id) {
    return api.delete(`/albums/${id}`)
  },
  addChapter(albumId, formData) {
    return api.post(`/albums/${albumId}/chapters`, formData)
  },
  batchAddChapters(albumId, formData, onProgress) {
    return api.post(`/albums/${albumId}/chapters/batch`, formData, {
      timeout: DOWNLOAD_TIMEOUT,
      onUploadProgress: onProgress
    })
  },
  updateChapter(id, formData) {
    return api.put(`/chapters/${id}`, formData)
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
      responseType: 'blob',
      timeout: DOWNLOAD_TIMEOUT
    })
  },
  downloadChapter(chapterId) {
    return api.get(`/chapters/${chapterId}/download`, {
      responseType: 'blob',
      timeout: DOWNLOAD_TIMEOUT
    })
  },
  downloadChapters(chapterIds, albumTitle) {
    return api.post('/chapters/download', {
      chapter_ids: chapterIds,
      album_title: albumTitle
    }, {
      responseType: 'blob',
      timeout: DOWNLOAD_TIMEOUT
    })
  },
  // 站点品牌（公开接口，首页/布局页渲染名称与 Logo）
  getSite() {
    return api.get('/site')
  },

  // 后台设置中心
  getSettings() {
    return api.get('/admin/settings')
  },
  updateSettings(payload) {
    return api.put('/admin/settings', payload)
  },
  uploadLogo(formData) {
    return api.post('/admin/settings/logo', formData)
  },
  resetLogo() {
    return api.delete('/admin/settings/logo')
  },
  testLLM() {
    // 测试会真的发一次最小推理请求，给足超时
    return api.post('/admin/settings/llm/test', null, { timeout: LONG_TIMEOUT })
  },
  generateMCPToken() {
    return api.post('/admin/settings/mcp/token/generate')
  },
  getMCPStatus() {
    return api.get('/admin/settings/mcp/status')
  },
  reconnectXiaozhiMCP() {
    return api.post('/admin/settings/mcp/reconnect')
  },

  // MiMo TTS 密钥（TTS 页面内填写）
  getMimoKey() {
    return api.get('/tts/mimo/key')
  },
  updateMimoKey(apiKey) {
    return api.put('/tts/mimo/key', { api_key: apiKey })
  },
  testMimoKey() {
    return api.post('/tts/mimo/key/test', null, { timeout: LONG_TIMEOUT })
  },

  // PDF 绘本 → 大模型讲读稿
  generateStoryFromPDF(formData, onProgress) {
    return api.post('/tts/pdf-story', formData, {
      timeout: PDF_STORY_TIMEOUT,
      onUploadProgress: onProgress
    })
  },

  generateTTS(payload) {
    return api.post('/tts/generate', payload, { timeout: LONG_TIMEOUT })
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
    // 测试要真正建立一次 WebSocket 握手，30s 容易误判超时
    return api.post('/tts/doubao/cookie/test', null, { timeout: LONG_TIMEOUT })
  },
  getQRCode() {
    return api.post('/tts/doubao/qr-code', null, { timeout: LONG_TIMEOUT })
  },
  checkQRStatus(sessionId) {
    return api.post('/tts/doubao/qr-status', { session_id: sessionId })
  },
  // 浏览器扫码登录（browser-login sidecar）：启动 Chromium + 等二维码渲染通常 30~70s
  browserQREnabled() {
    return api.get('/tts/doubao/browser-qr/enabled')
  },
  startBrowserQR() {
    return api.post('/tts/doubao/browser-qr/start', null, { timeout: LONG_TIMEOUT })
  },
  checkBrowserQR(session) {
    return api.post('/tts/doubao/browser-qr/status', { session })
  },
  cancelBrowserQR() {
    return api.post('/tts/doubao/browser-qr/cancel')
  }
}
