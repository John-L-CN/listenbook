<template>
  <Layout>
    <div class="max-w-3xl mx-auto px-4 sm:px-6 lg:px-8 py-6 sm:py-10">
      <!-- 页面头部 -->
      <div class="flex items-center gap-3 mb-6 sm:mb-8">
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
          <h1 class="text-2xl sm:text-3xl font-semibold tracking-[-0.025em] text-strong">系统设置</h1>
          <p class="text-xs sm:text-sm text-muted mt-0.5">站点品牌、语音合成与讲读大模型配置（保存后立即生效）</p>
        </div>
      </div>

      <div v-if="loading" class="space-y-5">
        <div v-for="n in 3" :key="n" class="apple-card h-56 animate-pulse"></div>
      </div>

      <div v-else class="space-y-5 sm:space-y-6">
        <!-- 站点品牌 -->
        <section class="apple-card p-5 sm:p-7 space-y-5">
          <div>
            <h2 class="text-lg font-semibold text-strong">站点品牌</h2>
            <p class="text-xs sm:text-sm text-muted mt-1">网站名称、副标题与 Logo，将同步显示在首页、导航栏与浏览器标签页</p>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <label class="block text-xs font-medium text-strong2 mb-1.5">网站名称 *</label>
              <input
                v-model="brand.name"
                type="text"
                maxlength="40"
                class="apple-input"
                placeholder="例如：我的有声书"
              />
            </div>
            <div>
              <label class="block text-xs font-medium text-strong2 mb-1.5">副标题</label>
              <input
                v-model="brand.subtitle"
                type="text"
                maxlength="80"
                class="apple-input"
                placeholder="例如：睡前故事"
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-medium text-strong2 mb-2">站点 Logo</label>
            <div class="flex flex-wrap items-center gap-4">
              <div class="w-14 h-14 rounded-[14px] overflow-hidden bg-ink text-ink-fg flex items-center justify-center shrink-0 ring-1 ring-inset ring-strong/10">
                <img v-if="settings.site_logo" :src="settings.site_logo" alt="当前 Logo" class="w-full h-full object-cover" />
                <svg v-else class="w-6 h-6" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
                  <rect x="4" y="9" width="2.8" height="6" rx="1.4" opacity="0.72" />
                  <rect x="9.2" y="5" width="2.8" height="14" rx="1.4" />
                  <rect x="14.4" y="7" width="2.8" height="10" rx="1.4" />
                  <rect x="19.6" y="10" width="2.8" height="4" rx="1.4" opacity="0.72" />
                </svg>
              </div>
              <div class="flex flex-wrap items-center gap-2.5 min-w-0">
                <label class="apple-btn-secondary !px-4 !py-2 !text-xs sm:!text-sm cursor-pointer">
                  {{ uploadingLogo ? '上传中…' : '上传图片' }}
                  <input type="file" accept="image/png,image/jpeg,image/webp,image/gif,image/svg+xml" class="hidden" @change="handleLogoUpload" />
                </label>
                <button
                  v-if="settings.site_logo"
                  @click="resetLogo"
                  :disabled="uploadingLogo"
                  class="apple-btn-danger !px-3.5 !py-2 !text-xs sm:!text-sm"
                >
                  恢复默认
                </button>
                <span class="text-xs text-muted">支持 png / jpg / webp / gif / svg，≤ 2MB</span>
              </div>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-3 pt-4 border-t border-edge/45">
            <button
              @click="saveBrand"
              :disabled="savingBrand || !brand.name.trim()"
              class="apple-btn-primary"
            >
              {{ savingBrand ? '保存中…' : '保存品牌设置' }}
            </button>
            <span v-if="brandMsg" :class="msgClass(brandOk)">{{ brandMsg }}</span>
          </div>
        </section>

        <!-- MiMo TTS -->
        <section class="apple-card p-5 sm:p-7 space-y-4">
          <div>
            <h2 class="text-lg font-semibold text-strong">MiMo TTS API Key</h2>
            <p class="text-xs sm:text-sm text-muted mt-1">
              MiMo TTS 2.5 需要 API Key。还没有？
              <a
                :href="settings.mimo_console_url"
                target="_blank"
                rel="noopener noreferrer"
                class="text-accent hover:opacity-80 underline underline-offset-2"
              >
                去 MiMo 开放平台创建 API Key ↗
              </a>
            </p>
          </div>

          <div class="flex flex-wrap items-center gap-2 text-xs sm:text-sm">
            <span class="inline-flex items-center gap-1.5 font-medium" :class="settings.mimo_api_key_set ? 'text-success' : 'text-danger'">
              <span class="w-2 h-2 rounded-full" :class="settings.mimo_api_key_set ? 'bg-success' : 'bg-danger'"></span>
              {{ settings.mimo_api_key_set ? '已配置' : '未配置' }}
            </span>
            <span v-if="settings.mimo_api_key_set" class="text-muted font-mono text-xs break-all">{{ settings.mimo_api_key_preview }}</span>
            <span v-if="settings.mimo_api_key_source === 'env'" class="text-xs text-warning">
              （来自环境变量 MIMO_API_KEY，页面保存后将覆盖）
            </span>
          </div>

          <div class="flex flex-col sm:flex-row gap-3">
            <input
              v-model="mimoKeyInput"
              type="password"
              autocomplete="off"
              class="apple-input font-mono text-sm flex-1 min-w-0"
              :placeholder="settings.mimo_api_key_set ? '输入新 Key 可覆盖当前值' : '粘贴 API Key（sk-... 或 tp-...）'"
            />
            <div class="flex flex-wrap items-center gap-2 shrink-0">
              <button
                @click="saveMimoKey"
                :disabled="!mimoKeyInput.trim() || savingMimo"
                class="apple-btn-primary"
              >
                {{ savingMimo ? '保存中…' : '保存' }}
              </button>
              <button
                @click="testMimoKey"
                :disabled="testingMimo || !settings.mimo_api_key_set"
                class="apple-btn-secondary"
              >
                {{ testingMimo ? '测试中…' : '测试' }}
              </button>
              <button
                v-if="settings.mimo_api_key_set"
                @click="clearMimoKey"
                :disabled="savingMimo"
                class="apple-btn-danger"
              >
                清除
              </button>
            </div>
          </div>

          <div v-if="mimoMsg" class="pt-1">
            <span :class="msgClass(mimoOk)">{{ mimoMsg }}</span>
          </div>
        </section>

        <!-- 绘本讲读大模型 -->
        <section class="apple-card p-5 sm:p-7 space-y-5">
          <div>
            <h2 class="text-lg font-semibold text-strong">绘本 PDF 讲读大模型</h2>
            <p class="text-xs sm:text-sm text-muted mt-1 leading-relaxed">
              在 TTS 页上传绘本 PDF 后，由这里的模型将画面与文字讲成完整故事（兼容 OpenAI
              <code class="px-1.5 py-0.5 rounded bg-surface2 text-strong font-mono text-xs">/chat/completions</code> 端点）
            </p>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div>
              <label class="block text-xs font-medium text-strong2 mb-1.5">端点（Base URL）</label>
              <input
                v-model="llm.endpoint"
                type="text"
                class="apple-input font-mono text-sm"
                placeholder="https://api.xiaomimimo.com/v1"
              />
            </div>
            <div>
              <label class="block text-xs font-medium text-strong2 mb-1.5">模型名称</label>
              <input
                v-model="llm.model"
                type="text"
                class="apple-input font-mono text-sm"
                placeholder="mimo-v2.6-pro"
              />
            </div>
          </div>

          <div>
            <label class="block text-xs font-medium text-strong2 mb-1.5">大模型 API Key</label>
            <input
              v-model="llm.apiKey"
              type="password"
              autocomplete="off"
              class="apple-input font-mono text-sm"
              :placeholder="llmKeyPlaceholder"
            />
            <p class="text-xs text-muted mt-1.5 break-all">
              留空则复用上方的 MiMo Key。
              <span v-if="settings.llm_api_key_set" class="text-success font-medium">当前已配置 {{ settings.llm_api_key_preview }}</span>
            </p>
          </div>

          <div>
            <div class="flex items-center justify-between gap-2 mb-1.5">
              <label class="block text-xs font-medium text-strong2">讲读提示词</label>
              <button @click="resetPrompt" type="button" class="text-xs font-medium text-accent hover:opacity-80">
                恢复默认提示词
              </button>
            </div>
            <textarea
              v-model="llm.prompt"
              rows="5"
              class="apple-input resize-y text-sm leading-relaxed"
              placeholder="讲给谁听、怎么讲、要不要补说话人……"
            ></textarea>
          </div>

          <div class="grid grid-cols-1 md:grid-cols-2 gap-4 items-stretch">
            <div class="flex items-center justify-between gap-3 p-3.5 bg-surface2/70 rounded-[14px] border border-edge/40">
              <div class="min-w-0">
                <span class="block text-strong text-sm font-medium">使用页面图片理解</span>
                <span class="block text-xs text-muted mt-0.5 leading-snug">将 PDF 页面渲染为图片一并传给模型，精准识别绘本画面情节</span>
              </div>
              <button
                type="button"
                role="switch"
                :aria-checked="llm.vision"
                @click="llm.vision = !llm.vision"
                class="relative inline-flex h-7 w-12 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 focus:outline-none focus:ring-4 focus:ring-accent/15"
                :class="llm.vision ? 'bg-success' : 'bg-surface3'"
                aria-label="切换页面图片理解"
              >
                <span
                  class="pointer-events-none inline-block h-6 w-6 transform rounded-full bg-white shadow-md transition duration-200"
                  :class="llm.vision ? 'translate-x-5' : 'translate-x-0'"
                ></span>
              </button>
            </div>

            <div class="p-3.5 bg-surface2/70 rounded-[14px] border border-edge/40 flex flex-col justify-center">
              <label class="block text-xs font-medium text-strong2 mb-1.5">页面图片上限</label>
              <div class="flex items-center gap-2.5">
                <input
                  v-model.number="llm.maxPages"
                  type="number"
                  min="1"
                  max="60"
                  class="apple-input !w-24 !py-1.5 tabular-nums text-center"
                />
                <span class="text-xs text-muted">页（1~60，越多耗时越长）</span>
              </div>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2.5 pt-4 border-t border-edge/45">
            <button
              @click="saveLLM"
              :disabled="savingLLM"
              class="apple-btn-primary"
            >
              {{ savingLLM ? '保存中…' : '保存讲读配置' }}
            </button>
            <button
              @click="testLLM"
              :disabled="testingLLM"
              class="apple-btn-secondary"
            >
              {{ testingLLM ? '测试中…' : '测试连接' }}
            </button>
            <button
              v-if="settings.llm_api_key_set"
              @click="clearLLMKey"
              :disabled="savingLLM"
              class="apple-btn-danger"
            >
              清除独立 Key
            </button>
            <span v-if="llmMsg" :class="msgClass(llmOk)" class="break-words">{{ llmMsg }}</span>
          </div>
        </section>

        <p class="text-xs text-muted px-1 leading-relaxed">
          所有配置均持久化于服务端数据库，修改后立即生效，无需重启容器；敏感密钥仅以掩码形式回显。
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

const msgClass = (ok) => (ok ? 'text-success text-xs sm:text-sm font-medium' : 'text-danger text-xs sm:text-sm font-medium')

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
