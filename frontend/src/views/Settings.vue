<template>
  <Layout>
    <div class="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
      <div class="flex items-center gap-4 mb-8">
        <button @click="$router.back()" class="p-2 text-muted hover:text-strong transition-colors">
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7"/>
          </svg>
        </button>
        <div>
          <h1 class="text-3xl font-bold text-strong mb-2">设置</h1>
          <p class="text-muted">站点品牌、语音与讲读大模型配置（保存后立即生效）</p>
        </div>
      </div>

      <div v-if="loading" class="flex items-center justify-center py-20">
        <div class="animate-spin rounded-full h-10 w-10 border-b-2 border-pink-500"></div>
      </div>

      <div v-else class="space-y-6">
        <!-- 站点品牌 -->
        <section class="bg-surface rounded-2xl border border-edge p-6 space-y-5">
          <div class="flex items-center justify-between">
            <div>
              <h2 class="text-xl font-bold text-strong">站点品牌</h2>
              <p class="text-muted text-sm mt-1">网站名称、副标题与 Logo，会同步到首页、导航栏与浏览器标题</p>
            </div>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <label class="block text-sm font-medium text-strong2 mb-2">网站名称 *</label>
              <input
                v-model="brand.name"
                type="text"
                maxlength="40"
                class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500"
                placeholder="例如：芽芽的专属有声书"
              />
            </div>
            <div>
              <label class="block text-sm font-medium text-strong2 mb-2">副标题</label>
              <input
                v-model="brand.subtitle"
                type="text"
                maxlength="80"
                class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500"
                placeholder="例如：芽芽爸讲故事"
              />
            </div>
          </div>

          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">Logo</label>
            <div class="flex items-center gap-4">
              <div class="w-16 h-16 rounded-xl overflow-hidden bg-gradient-to-br from-pink-500 to-purple-600 flex items-center justify-center shrink-0">
                <img v-if="settings.site_logo" :src="settings.site_logo" alt="当前 Logo" class="w-full h-full object-cover" />
                <svg v-else class="w-8 h-8 text-strong" fill="currentColor" viewBox="0 0 20 20">
                  <path d="M18 3a1 1 0 00-1.196-.98l-10 2A1 1 0 006 5v9.114A4.369 4.369 0 005 14c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V7.82l8-1.6v5.894A4.37 4.37 0 0015 12c-1.657 0-3 .895-3 2s1.343 2 3 2 3-.895 3-2V3z"/>
                </svg>
              </div>
              <div class="flex items-center gap-3">
                <label class="px-4 py-2 bg-surface2 text-strong text-sm rounded-xl hover:bg-surface2 cursor-pointer">
                  {{ uploadingLogo ? '上传中...' : '上传图片' }}
                  <input type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml" class="hidden" @change="handleLogoUpload" />
                </label>
                <button
                  v-if="settings.site_logo"
                  @click="resetLogo"
                  :disabled="uploadingLogo"
                  class="px-4 py-2 text-sm text-muted hover:text-strong2 disabled:opacity-50"
                >
                  恢复默认
                </button>
                <span class="text-xs text-muted">png / jpg / webp / gif / svg，≤ 2MB</span>
              </div>
            </div>
          </div>

          <div class="flex items-center gap-3 pt-2 border-t border-edge">
            <button
              @click="saveBrand"
              :disabled="savingBrand || !brand.name.trim()"
              class="px-6 py-2.5 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 disabled:opacity-50"
            >
              {{ savingBrand ? '保存中...' : '保存品牌设置' }}
            </button>
            <span v-if="brandMsg" :class="msgClass(brandOk)">{{ brandMsg }}</span>
          </div>
        </section>

        <!-- MiMo TTS -->
        <section class="bg-surface rounded-2xl border border-edge p-6 space-y-4">
          <div>
            <h2 class="text-xl font-bold text-strong">MiMo TTS API Key</h2>
            <p class="text-muted text-sm mt-1">
              MiMo TTS 2.5 需要 API Key。还没有？
              <a :href="settings.mimo_console_url" target="_blank" rel="noopener noreferrer" class="text-pink-400 hover:text-pink-300 underline">
                去 MiMo 开放平台创建 API Key ↗
              </a>
            </p>
          </div>

          <div class="flex items-center gap-2 text-sm">
            <span :class="settings.mimo_api_key_set ? 'text-green-400' : 'text-red-400'">
              {{ settings.mimo_api_key_set ? '已配置' : '未配置' }}
            </span>
            <span v-if="settings.mimo_api_key_set" class="text-muted font-mono">{{ settings.mimo_api_key_preview }}</span>
            <span v-if="settings.mimo_api_key_source === 'env'" class="text-xs text-yellow-400">（来自环境变量 MIMO_API_KEY，页面保存后会覆盖）</span>
          </div>

          <div class="flex flex-col sm:flex-row gap-3">
            <input
              v-model="mimoKeyInput"
              type="password"
              autocomplete="off"
              class="flex-1 px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 font-mono text-sm"
              :placeholder="settings.mimo_api_key_set ? '输入新 Key 可覆盖当前值' : '粘贴 API Key（sk-... 或 tp-...）'"
            />
            <div class="flex items-center gap-2">
              <button
                @click="saveMimoKey"
                :disabled="!mimoKeyInput.trim() || savingMimo"
                class="px-5 py-2.5 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 disabled:opacity-50"
              >
                {{ savingMimo ? '保存中...' : '保存' }}
              </button>
              <button
                @click="testMimoKey"
                :disabled="testingMimo || !settings.mimo_api_key_set"
                class="px-4 py-2.5 bg-surface2 text-strong text-sm rounded-xl hover:bg-surface2 disabled:opacity-50"
              >
                {{ testingMimo ? '测试中...' : '测试' }}
              </button>
              <button
                v-if="settings.mimo_api_key_set"
                @click="clearMimoKey"
                :disabled="savingMimo"
                class="px-3 py-2.5 text-sm text-muted hover:text-red-400 disabled:opacity-50"
              >
                清除
              </button>
            </div>
          </div>
          <div class="flex items-center gap-3">
            <span v-if="mimoMsg" :class="msgClass(mimoOk)">{{ mimoMsg }}</span>
          </div>
        </section>

        <!-- 绘本讲读大模型 -->
        <section class="bg-surface rounded-2xl border border-edge p-6 space-y-4">
          <div>
            <h2 class="text-xl font-bold text-strong">绘本 PDF 讲读大模型</h2>
            <p class="text-muted text-sm mt-1">
              在 TTS 页上传绘本 PDF 后，由这里的模型把画面与零散文字讲成完整故事（OpenAI 兼容 <code class="text-pink-400">/chat/completions</code> 端点）
            </p>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <label class="block text-sm font-medium text-strong2 mb-2">端点（Base URL）</label>
              <input
                v-model="llm.endpoint"
                type="text"
                class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 font-mono text-sm"
                placeholder="https://api.xiaomimimo.com/v1"
              />
            </div>
            <div>
              <label class="block text-sm font-medium text-strong2 mb-2">模型</label>
              <input
                v-model="llm.model"
                type="text"
                class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 font-mono text-sm"
                placeholder="mimo-v2.6-pro"
              />
            </div>
          </div>

          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">大模型 API Key</label>
            <input
              v-model="llm.apiKey"
              type="password"
              autocomplete="off"
              class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 font-mono text-sm"
              :placeholder="llmKeyPlaceholder"
            />
            <p class="text-xs text-muted mt-1">
              留空则复用上面的 MiMo Key。
              <span v-if="settings.llm_api_key_set" class="text-green-400">当前已配置 {{ settings.llm_api_key_preview }}</span>
            </p>
          </div>

          <div>
            <div class="flex items-center justify-between mb-2">
              <label class="block text-sm font-medium text-strong2">提示词</label>
              <button @click="resetPrompt" class="text-xs text-blue-400 hover:text-blue-300">恢复默认提示词</button>
            </div>
            <textarea
              v-model="llm.prompt"
              rows="6"
              class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 resize-none text-sm leading-relaxed"
              placeholder="讲给谁听、怎么讲、要不要补说话人……"
            ></textarea>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            <label class="flex items-start gap-3 p-3 bg-surface2 rounded-xl border border-edge cursor-pointer">
              <input v-model="llm.vision" type="checkbox" class="mt-1 accent-pink-500 w-4 h-4" />
              <span>
                <span class="block text-strong2 text-sm">使用页面图片理解</span>
                <span class="block text-xs text-muted mt-0.5">把 PDF 前几页渲染成图片一起发给模型，绘本画面里的情节才讲得出来</span>
              </span>
            </label>
            <div>
              <label class="block text-sm font-medium text-strong2 mb-2">页面图片上限</label>
              <div class="flex items-center gap-3">
                <input v-model.number="llm.maxPages" type="number" min="1" max="60" class="w-24 px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong focus:outline-none focus:border-pink-500" />
                <span class="text-xs text-muted">页（1~60，越多越慢、越贵）</span>
              </div>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-3 pt-2 border-t border-edge">
            <button
              @click="saveLLM"
              :disabled="savingLLM"
              class="px-6 py-2.5 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 disabled:opacity-50"
            >
              {{ savingLLM ? '保存中...' : '保存讲读配置' }}
            </button>
            <button
              @click="testLLM"
              :disabled="testingLLM"
              class="px-5 py-2.5 bg-surface2 text-strong text-sm rounded-xl hover:bg-surface2 disabled:opacity-50"
            >
              {{ testingLLM ? '测试中...' : '测试连接' }}
            </button>
            <button
              v-if="settings.llm_api_key_set"
              @click="clearLLMKey"
              :disabled="savingLLM"
              class="px-3 py-2.5 text-sm text-muted hover:text-red-400 disabled:opacity-50"
            >
              清除独立 Key
            </button>
            <span v-if="llmMsg" :class="msgClass(llmOk)">{{ llmMsg }}</span>
          </div>
        </section>

        <p class="text-xs text-muted px-1">
          提示：所有配置都存在站点的 SQLite 里，改完立即生效，不需要重启容器；密钥只会以掩码形式回显。
        </p>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, reactive, computed, onMounted } from 'vue'
import Layout from '../components/Layout.vue'
import api from '../services/api'
import { setSite } from '../stores/site'

const loading = ref(true)
const settings = ref({})
const brand = reactive({ name: '', subtitle: '' })
const mimoKeyInput = ref('')
const llm = reactive({ endpoint: '', model: '', apiKey: '', prompt: '', vision: true, maxPages: 20 })

const savingBrand = ref(false)
const brandMsg = ref('')
const brandOk = ref(true)
const uploadingLogo = ref(false)

const savingMimo = ref(false)
const testingMimo = ref(false)
const mimoMsg = ref('')
const mimoOk = ref(true)

const savingLLM = ref(false)
const testingLLM = ref(false)
const llmMsg = ref('')
const llmOk = ref(true)

const llmKeyPlaceholder = computed(() =>
  settings.value.llm_api_key_set ? '输入新 Key 可覆盖（留空保存则保持不变）' : '留空则复用 MiMo Key'
)

const msgClass = (ok) => (ok ? 'text-green-400 text-sm' : 'text-red-400 text-sm')

const applySettings = (data) => {
  settings.value = data
  brand.name = data.site_name || ''
  brand.subtitle = data.site_subtitle || ''
  llm.endpoint = data.llm_endpoint || ''
  llm.model = data.llm_model || ''
  llm.prompt = data.llm_prompt || ''
  llm.vision = !!data.llm_vision
  llm.maxPages = data.llm_max_pages || 20
  setSite({ name: data.site_name, subtitle: data.site_subtitle, logo: data.site_logo })
}

const loadSettings = async () => {
  try {
    const res = await api.getSettings()
    applySettings(res.data)
  } catch (err) {
    console.error('加载设置失败:', err)
    alert('加载设置失败: ' + (err.response?.data?.error || err.message))
  } finally {
    loading.value = false
  }
}

const saveBrand = async () => {
  if (!brand.name.trim()) return
  savingBrand.value = true
  brandMsg.value = ''
  try {
    const res = await api.updateSettings({
      site_name: brand.name.trim(),
      site_subtitle: brand.subtitle.trim()
    })
    applySettings(res.data)
    brandOk.value = true
    brandMsg.value = '品牌设置已保存'
  } catch (err) {
    brandOk.value = false
    brandMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingBrand.value = false
    setTimeout(() => { brandMsg.value = '' }, 4000)
  }
}

const handleLogoUpload = async (event) => {
  const file = event.target.files?.[0]
  event.target.value = ''
  if (!file) return
  const formData = new FormData()
  formData.append('logo', file)
  uploadingLogo.value = true
  brandMsg.value = ''
  try {
    const res = await api.uploadLogo(formData)
    applySettings(res.data)
    brandOk.value = true
    brandMsg.value = 'Logo 已更新'
  } catch (err) {
    brandOk.value = false
    brandMsg.value = err.response?.data?.error || '上传失败'
  } finally {
    uploadingLogo.value = false
    setTimeout(() => { brandMsg.value = '' }, 4000)
  }
}

const resetLogo = async () => {
  uploadingLogo.value = true
  brandMsg.value = ''
  try {
    const res = await api.resetLogo()
    applySettings(res.data)
    brandOk.value = true
    brandMsg.value = '已恢复默认 Logo'
  } catch (err) {
    brandOk.value = false
    brandMsg.value = err.response?.data?.error || '操作失败'
  } finally {
    uploadingLogo.value = false
    setTimeout(() => { brandMsg.value = '' }, 4000)
  }
}

const saveMimoKey = async () => {
  const key = mimoKeyInput.value.trim()
  if (!key) return
  savingMimo.value = true
  mimoMsg.value = ''
  try {
    await api.updateMimoKey(key)
    const res = await api.getSettings()
    applySettings(res.data)
    mimoKeyInput.value = ''
    mimoOk.value = true
    mimoMsg.value = 'API Key 已保存，可点「测试」验证'
  } catch (err) {
    mimoOk.value = false
    mimoMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingMimo.value = false
    setTimeout(() => { mimoMsg.value = '' }, 4000)
  }
}

const clearMimoKey = async () => {
  if (!confirm('确定清除已保存的 MiMo API Key？')) return
  savingMimo.value = true
  mimoMsg.value = ''
  try {
    await api.updateMimoKey('__clear__')
    const res = await api.getSettings()
    applySettings(res.data)
    mimoOk.value = true
    mimoMsg.value = '已清除'
  } catch (err) {
    mimoOk.value = false
    mimoMsg.value = err.response?.data?.error || '操作失败'
  } finally {
    savingMimo.value = false
    setTimeout(() => { mimoMsg.value = '' }, 4000)
  }
}

const testMimoKey = async () => {
  testingMimo.value = true
  mimoMsg.value = ''
  try {
    const res = await api.testMimoKey()
    mimoOk.value = !!res.data.valid
    mimoMsg.value = res.data.valid ? 'Key 有效，接口可访问' : (res.data.error || '验证失败')
  } catch (err) {
    mimoOk.value = false
    mimoMsg.value = err.response?.data?.error || err.message
  } finally {
    testingMimo.value = false
    setTimeout(() => { mimoMsg.value = '' }, 6000)
  }
}

const resetPrompt = () => {
  llm.prompt = settings.value.llm_prompt_default || ''
}

const saveLLM = async () => {
  savingLLM.value = true
  llmMsg.value = ''
  try {
    const payload = {
      llm_endpoint: llm.endpoint.trim(),
      llm_model: llm.model.trim(),
      llm_prompt: llm.prompt,
      llm_vision: llm.vision,
      llm_max_pages: Number(llm.maxPages) || 20
    }
    if (llm.apiKey.trim()) payload.llm_api_key = llm.apiKey.trim()
    const res = await api.updateSettings(payload)
    applySettings(res.data)
    llm.apiKey = ''
    llmOk.value = true
    llmMsg.value = '讲读配置已保存'
  } catch (err) {
    llmOk.value = false
    llmMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingLLM.value = false
    setTimeout(() => { llmMsg.value = '' }, 4000)
  }
}

const clearLLMKey = async () => {
  if (!confirm('清除独立的大模型 Key（之后将复用 MiMo Key）？')) return
  savingLLM.value = true
  try {
    const res = await api.updateSettings({ llm_api_key: '__clear__' })
    applySettings(res.data)
    llmOk.value = true
    llmMsg.value = '已清除独立 Key'
  } catch (err) {
    llmOk.value = false
    llmMsg.value = err.response?.data?.error || '操作失败'
  } finally {
    savingLLM.value = false
    setTimeout(() => { llmMsg.value = '' }, 4000)
  }
}

const testLLM = async () => {
  testingLLM.value = true
  llmMsg.value = ''
  try {
    const res = await api.testLLM()
    llmOk.value = !!res.data.ok
    llmMsg.value = res.data.ok ? '连接正常：' + (res.data.reply || 'ok') : (res.data.error || '连接失败')
  } catch (err) {
    llmOk.value = false
    llmMsg.value = err.response?.data?.error || err.message
  } finally {
    testingLLM.value = false
    setTimeout(() => { llmMsg.value = '' }, 8000)
  }
}

onMounted(loadSettings)
</script>
