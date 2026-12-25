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
          <p class="text-xs sm:text-sm text-muted mt-0.5">访问控制、站点品牌、语音合成与讲读大模型配置（保存后立即生效）</p>
        </div>
      </div>

      <div v-if="loading" class="space-y-5">
        <div v-for="n in 3" :key="n" class="apple-card h-56 animate-pulse"></div>
      </div>

      <div v-else class="space-y-5 sm:space-y-6">
        <!-- 访问控制 -->
        <section class="apple-card p-5 sm:p-7 space-y-5">
          <div>
            <h2 class="text-lg font-semibold text-strong">访问控制</h2>
            <p class="text-xs sm:text-sm text-muted mt-1 leading-relaxed">
              访问密码用于保护后台管理页。站点只在本地运行（Electron 桌面端）或仅局域网自用时，可以关闭密码直接进入后台；重新开启时必须设置新密码。
            </p>
          </div>

          <div class="p-3.5 bg-surface2/70 rounded-[14px] border border-edge/40 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
            <div class="min-w-0 space-y-1">
              <div class="flex flex-wrap items-center gap-2 text-xs sm:text-sm">
                <span class="font-medium text-strong2">当前状态：</span>
                <span class="inline-flex items-center gap-1.5 font-medium" :class="accessEnabled ? 'text-success' : 'text-warning'">
                  <span class="w-2 h-2 rounded-full" :class="accessEnabled ? 'bg-success' : 'bg-warning'"></span>
                  {{ accessEnabled ? (settings.access_password_is_default ? '已开启（默认密码）' : '已开启（自定义密码）') : '已关闭（后台免登录）' }}
                </span>
                <span v-if="accessEnabled && settings.access_password_is_default" class="text-xs text-warning">
                  · 默认密码 {{ settings.access_password_default || 'listenbook' }} 人人皆知，建议立即修改
                </span>
              </div>
              <p class="text-xs text-muted leading-snug">
                {{ accessEnabled
                  ? '修改密码后，其它设备或浏览器上的旧登录会立即失效（当前页面会自动续上新登录）。'
                  : '关闭后任何能访问本站的人都能进入后台，请只在不需要暴露公网时使用。' }}
              </p>
            </div>
            <div class="flex items-center gap-2.5 shrink-0">
              <span class="text-xs text-muted">{{ access.enabled ? '开启中' : '已关闭' }}</span>
              <button
                type="button"
                role="switch"
                :aria-checked="access.enabled"
                @click="toggleAccess"
                class="relative inline-flex h-7 w-12 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 focus:outline-none focus:ring-4 focus:ring-accent/15"
                :class="access.enabled ? 'bg-success' : 'bg-surface3'"
                aria-label="切换访问密码"
              >
                <span
                  class="pointer-events-none inline-block h-6 w-6 transform rounded-full bg-white shadow-md transition duration-200"
                  :class="access.enabled ? 'translate-x-5' : 'translate-x-0'"
                ></span>
              </button>
            </div>
          </div>

          <div v-if="access.enabled || accessEnabled" class="grid grid-cols-1 md:grid-cols-2 gap-4">
            <div v-if="accessEnabled">
              <label class="block text-xs font-medium text-strong2 mb-1.5">当前访问密码 *</label>
              <input
                v-model="access.currentPassword"
                type="password"
                autocomplete="current-password"
                class="apple-input"
                placeholder="修改或关闭前需要验证"
              />
            </div>
            <div>
              <label class="block text-xs font-medium text-strong2 mb-1.5">
                新访问密码{{ accessEnabled ? '（可选）' : ' *' }}
              </label>
              <input
                v-model="access.newPassword"
                type="password"
                autocomplete="new-password"
                class="apple-input"
                :placeholder="accessEnabled ? '留空表示不改密码' : '开启访问密码必须设置'"
              />
            </div>
            <div v-if="access.newPassword" class="md:col-span-2 grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label class="block text-xs font-medium text-strong2 mb-1.5">确认新密码 *</label>
                <input
                  v-model="access.confirmPassword"
                  type="password"
                  autocomplete="new-password"
                  class="apple-input"
                  placeholder="再输入一次新密码"
                />
              </div>
              <p class="text-xs text-muted self-end leading-relaxed">
                至少 4 位。密码只保存哈希，忘记后可用环境变量
                <code class="font-mono">ACCESS_PASSWORD_RESET=1</code> 重置为默认密码。
              </p>
            </div>
          </div>

          <div class="flex flex-wrap items-center gap-2.5 pt-4 border-t border-edge/45">
            <button
              @click="saveAccess"
              :disabled="savingAccess || !accessDirty"
              class="apple-btn-primary"
            >
              {{ savingAccess ? '保存中…' : '保存访问设置' }}
            </button>
            <span v-if="!accessDirty" class="text-xs text-muted">切换开关或填写新密码后可保存</span>
            <span v-if="accessMsg" :class="msgClass(accessOk)" class="break-words">{{ accessMsg }}</span>
          </div>
        </section>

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
              在 TTS 页上传绘本 PDF 后，由这里的模型生成讲读稿。支持 OpenAI 兼容接口（看图+读字）、豆包网页逆向（直接上传 PDF 附件，服务端读图读字）与 DeepSeek 网页逆向（纯文本讲读）。
            </p>
          </div>

          <div>
            <label class="block text-xs font-medium text-strong2 mb-2">模型渠道</label>
            <div class="grid grid-cols-1 sm:grid-cols-3 gap-2.5">
              <button
                v-for="opt in llmProviderOptions"
                :key="opt.value"
                type="button"
                @click="selectLLMProvider(opt.value)"
                class="text-left p-3.5 rounded-[14px] border transition-colors"
                :class="llm.provider === opt.value
                  ? 'border-accent bg-accent/10 ring-1 ring-accent/30'
                  : 'border-edge/50 bg-surface2/40 hover:bg-surface2/70'"
              >
                <span class="block text-sm font-semibold text-strong">{{ opt.label }}</span>
                <span class="block text-xs text-muted mt-1 leading-snug">{{ opt.desc }}</span>
              </button>
            </div>
            <p class="text-xs text-muted mt-2 leading-relaxed" v-if="llm.provider === 'doubao_web'">
              豆包渠道讲读 PDF 时会直接把 PDF 作为附件上传给豆包解析（服务端同时读文字和图画，纯图画无文字层绘本也能讲）；每次会在你的豆包网页账号侧栏新建一条会话。
            </p>
            <p class="text-xs text-warning mt-2 leading-relaxed" v-if="llm.provider === 'deepseek_web'">
              DeepSeek 网页逆向仅传提取文本、不上传 PDF 文件或页面图片，每次会在网页账号侧栏新建一条会话，且不保证可用性。
            </p>
          </div>

          <!-- OpenAI 兼容渠道 -->
          <template v-if="llm.provider === 'openai'">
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
          </template>

          <!-- 豆包网页版逆向 -->
          <template v-else-if="llm.provider === 'doubao_web'">
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4">
              <div>
                <label class="block text-xs font-medium text-strong2 mb-1.5">豆包模型档位</label>
                <select v-model="llm.model" class="apple-input font-mono text-sm">
                  <option v-for="m in doubaoModelOptions" :key="m.value" :value="m.value">{{ m.label }}</option>
                </select>
              </div>
              <div class="p-3.5 bg-surface2/60 rounded-[14px] border border-edge/40 text-xs text-muted leading-relaxed self-end">
                模型映射底层 <code class="font-mono text-strong">model_item_key</code>；选 <code class="font-mono text-strong">doubao-think</code> 可开启深度思考。讲读时直接上传 PDF 附件，无需本地抽字。
              </div>
            </div>

            <div>
              <div class="flex items-center justify-between gap-2 mb-1.5">
                <label class="block text-xs font-medium text-strong2">豆包 Cookie（可选独立配置）</label>
                <button
                  v-if="settings.doubao_web_cookie_set"
                  type="button"
                  @click="clearDoubaoCookie"
                  :disabled="savingLLM"
                  class="text-xs font-medium text-danger hover:opacity-80"
                >清除独立 Cookie</button>
              </div>
              <input
                v-model="llm.doubaoCookie"
                type="password"
                autocomplete="off"
                class="apple-input font-mono text-xs"
                :placeholder="settings.doubao_web_cookie_set ? '输入新 Cookie 可覆盖（留空保持不变）' : '留空自动复用「豆包 TTS」已保存的 Cookie'"
              />
              <p class="text-xs mt-1.5 leading-relaxed break-all">
                <template v-if="settings.doubao_web_cookie_set">
                  <span class="text-success font-medium">已配置独立 Cookie {{ settings.doubao_web_cookie_preview }}</span>
                  <span class="text-muted">（清除后改回复用 TTS Cookie）</span>
                </template>
                <template v-else-if="settings.doubao_shared_cookie_set">
                  <span class="text-success font-medium">● 留空即可直接使用「豆包 TTS」已保存的 Cookie</span>
                </template>
                <template v-else>
                  <span class="text-warning font-medium">尚未检测到豆包 Cookie：可直接在此粘贴，或去 TTS 页扫码登录豆包后自动复用。</span>
                </template>
              </p>
              <p class="text-xs text-muted mt-1 leading-relaxed">
                需包含 <code class="font-mono text-strong2">sessionid</code> 等登录键（HttpOnly）。推荐在豆包网页 F12 → Network 找到
                <code class="font-mono text-strong2">chat/completion</code> → Copy as cURL，取其中的 Cookie 头粘贴；系统会自动清洗并校验。
              </p>
            </div>
          </template>

          <!-- DeepSeek 网页版逆向 -->
          <template v-else-if="llm.provider === 'deepseek_web'">
            <div class="grid grid-cols-1 md:grid-cols-2 gap-4 items-stretch">
              <div class="p-3.5 bg-surface2/70 rounded-[14px] border border-edge/40">
                <span class="block text-xs font-medium text-strong2">模型</span>
                <code class="block text-sm font-mono text-strong mt-1">deepseek-web</code>
                <span class="block text-xs text-muted mt-1">网页版固定 default 模型</span>
              </div>
              <div class="space-y-2.5">
                <div class="flex items-center justify-between gap-3 p-3 bg-surface2/60 rounded-[12px] border border-edge/40">
                  <div>
                    <span class="block text-xs font-medium text-strong2">深度思考（thinking_enabled）</span>
                    <span class="block text-xs text-muted">开启后先推理再作答，耗时更长</span>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    :aria-checked="llm.thinking"
                    @click="llm.thinking = !llm.thinking"
                    class="relative inline-flex h-7 w-12 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors"
                    :class="llm.thinking ? 'bg-success' : 'bg-surface3'"
                    aria-label="切换 DeepSeek 深度思考"
                  >
                    <span class="pointer-events-none inline-block h-6 w-6 transform rounded-full bg-white shadow-md transition" :class="llm.thinking ? 'translate-x-5' : 'translate-x-0'"></span>
                  </button>
                </div>
                <div class="flex items-center justify-between gap-3 p-3 bg-surface2/60 rounded-[12px] border border-edge/40">
                  <div>
                    <span class="block text-xs font-medium text-strong2">联网搜索（search_enabled）</span>
                    <span class="block text-xs text-muted">讲读绘本一般建议关闭，避免情节被外部资料干扰</span>
                  </div>
                  <button
                    type="button"
                    role="switch"
                    :aria-checked="llm.search"
                    @click="llm.search = !llm.search"
                    class="relative inline-flex h-7 w-12 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors"
                    :class="llm.search ? 'bg-success' : 'bg-surface3'"
                    aria-label="切换 DeepSeek 联网搜索"
                  >
                    <span class="pointer-events-none inline-block h-6 w-6 transform rounded-full bg-white shadow-md transition" :class="llm.search ? 'translate-x-5' : 'translate-x-0'"></span>
                  </button>
                </div>
              </div>
            </div>

            <div>
              <div class="flex items-center justify-between gap-2 mb-1.5">
                <label class="block text-xs font-medium text-strong2">DeepSeek userToken *</label>
                <button
                  v-if="settings.deepseek_web_token_set"
                  type="button"
                  @click="clearDeepSeekToken"
                  :disabled="savingLLM"
                  class="text-xs font-medium text-danger hover:opacity-80"
                >清除 Token</button>
              </div>
              <input
                v-model="llm.deepseekToken"
                type="password"
                autocomplete="off"
                class="apple-input font-mono text-sm"
                :placeholder="settings.deepseek_web_token_set ? '输入新 userToken 可覆盖（留空保持不变）' : '粘贴 localStorage.userToken 整段 JSON 或其中的 value'"
              />
              <p class="text-xs text-muted mt-1.5 leading-relaxed">
                <span v-if="settings.deepseek_web_token_set" class="text-success font-medium block mb-0.5">当前已配置 {{ settings.deepseek_web_token_preview }}</span>
                在 <a href="https://chat.deepseek.com" target="_blank" rel="noopener noreferrer" class="text-accent underline underline-offset-2">chat.deepseek.com</a>
                登录后按 F12 → Console 执行 <code class="font-mono text-strong2">copy(localStorage.userToken)</code> 再粘贴到上方（支持 JSON 或裸 token，自动提取）。与官方 API Key 不通用。
              </p>
            </div>
          </template>

          <div>
            <div class="flex items-center justify-between gap-2 mb-1.5">
              <label class="block text-xs font-medium text-strong2">讲读提示词（三种渠道通用）</label>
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
            <div class="flex items-center justify-between gap-3 p-3.5 bg-surface2/70 rounded-[14px] border border-edge/40" :class="llm.provider !== 'openai' ? 'opacity-65' : ''">
              <div class="min-w-0">
                <span class="block text-strong text-sm font-medium">使用页面图片理解</span>
                <span class="block text-xs text-muted mt-0.5 leading-snug">
                  {{ llm.provider === 'openai' ? '将 PDF 页面渲染为图片一并传给模型，精准识别绘本画面情节' : '网页逆向通道仅支持文字，讲读时自动只使用 PDF 提取文本' }}
                </span>
              </div>
              <button
                type="button"
                role="switch"
                :aria-checked="llm.provider === 'openai' && llm.vision"
                :disabled="llm.provider !== 'openai'"
                @click="llm.vision = !llm.vision"
                class="relative inline-flex h-7 w-12 shrink-0 cursor-pointer rounded-full border-2 border-transparent transition-colors duration-200 focus:outline-none focus:ring-4 focus:ring-accent/15"
                :class="llm.provider === 'openai' && llm.vision ? 'bg-success' : 'bg-surface3'"
                aria-label="切换页面图片理解"
              >
                <span
                  class="pointer-events-none inline-block h-6 w-6 transform rounded-full bg-white shadow-md transition duration-200"
                  :class="llm.provider === 'openai' && llm.vision ? 'translate-x-5' : 'translate-x-0'"
                ></span>
              </button>
            </div>

            <div class="p-3.5 bg-surface2/70 rounded-[14px] border border-edge/40 flex flex-col justify-center" :class="llm.provider !== 'openai' ? 'opacity-65' : ''">
              <label class="block text-xs font-medium text-strong2 mb-1.5">页面图片上限</label>
              <div class="flex items-center gap-2.5">
                <input
                  v-model.number="llm.maxPages"
                  type="number"
                  min="1"
                  max="60"
                  :disabled="llm.provider !== 'openai'"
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
              v-if="llm.provider === 'openai' && settings.llm_api_key_set"
              @click="clearLLMKey"
              :disabled="savingLLM"
              class="apple-btn-danger"
            >
              清除独立 Key
            </button>
            <span v-if="llmMsg" :class="msgClass(llmOk)" class="break-words">{{ llmMsg }}</span>
          </div>
        </section>

        <!-- 小智 AI / MCP 接入 -->
        <section class="apple-card p-5 sm:p-7 space-y-5">
          <div>
            <h2 class="text-lg font-semibold text-strong">小智 AI / MCP 接入</h2>
            <p class="text-xs sm:text-sm text-muted mt-1 leading-relaxed">
              内置 MCP 服务与公开播放接口：支持直接反向连接小智官方云端 WSS 接入点，或通过 Streamable HTTP / Open API 对接自建小智与外部脚本。
            </p>
          </div>

          <!-- 连接状态栏 -->
          <div class="p-3.5 bg-surface2/70 rounded-[14px] border border-edge/40 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
            <div class="min-w-0 space-y-1">
              <div class="flex flex-wrap items-center gap-2 text-xs sm:text-sm">
                <span class="font-medium text-strong2">小智云端 WSS 状态：</span>
                <span class="inline-flex items-center gap-1.5 font-medium" :class="mcpStateClass">
                  <span class="w-2 h-2 rounded-full" :class="mcpStateDotClass"></span>
                  {{ mcpStateLabel }}
                </span>
                <span v-if="mcpStatus.tool_calls > 0" class="text-xs text-muted tabular-nums">
                  · 已响应 {{ mcpStatus.tool_calls }} 次调用
                </span>
                <span v-if="mcpStatus.reconnect_count > 0" class="text-xs text-muted tabular-nums">
                  · 重连 {{ mcpStatus.reconnect_count }} 次
                </span>
              </div>
              <p v-if="mcpStatus.endpoint_preview" class="text-xs text-muted font-mono break-all">
                {{ mcpStatus.endpoint_preview }}
              </p>
              <p v-if="mcpStatus.last_error" class="text-xs text-danger break-all">
                最近错误：{{ mcpStatus.last_error }}
              </p>
            </div>
            <div class="flex flex-wrap items-center gap-2 shrink-0">
              <button
                @click="refreshMCPStatus"
                :disabled="refreshingMCP"
                type="button"
                class="apple-btn-secondary !px-3.5 !py-1.5 !text-xs"
              >
                {{ refreshingMCP ? '刷新中…' : '刷新状态' }}
              </button>
              <button
                v-if="settings.xiaozhi_mcp_endpoint_set"
                @click="reconnectXiaozhi"
                :disabled="reconnectingMCP"
                type="button"
                class="apple-btn-secondary !px-3.5 !py-1.5 !text-xs"
              >
                {{ reconnectingMCP ? '重连中…' : '重新连接' }}
              </button>
            </div>
          </div>

          <!-- 接口地址速查 -->
          <div class="grid grid-cols-1 gap-3">
            <div class="p-3.5 bg-surface2/55 rounded-[14px] border border-edge/40 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
              <div class="min-w-0">
                <span class="block text-xs font-medium text-strong2">Streamable HTTP MCP</span>
                <code class="block text-xs font-mono text-strong mt-0.5 break-all">{{ mcpEndpointURL }}</code>
              </div>
              <button
                @click="copyText(mcpEndpointURL, 'MCP 接口地址已复制')"
                type="button"
                class="apple-btn-secondary !px-3.5 !py-1.5 !text-xs shrink-0 self-start sm:self-center"
              >
                复制
              </button>
            </div>
            <div class="p-3.5 bg-surface2/55 rounded-[14px] border border-edge/40 flex flex-col sm:flex-row sm:items-center sm:justify-between gap-2">
              <div class="min-w-0">
                <span class="block text-xs font-medium text-strong2">绘本播放 HTTP API</span>
                <code class="block text-xs font-mono text-strong mt-0.5 break-all">{{ openPlayAPIURL }}</code>
              </div>
              <button
                @click="copyText(openPlayAPIURL, 'HTTP 播放接口已复制')"
                type="button"
                class="apple-btn-secondary !px-3.5 !py-1.5 !text-xs shrink-0 self-start sm:self-center"
              >
                复制
              </button>
            </div>
          </div>

          <!-- 小智 WSS 接入点与对外地址 -->
          <div class="space-y-4">
            <div>
              <div class="flex flex-wrap items-center justify-between gap-2 mb-1.5">
                <label class="block text-xs font-medium text-strong2">小智官方云端 MCP 接入点（WSS）</label>
                <span v-if="settings.xiaozhi_mcp_endpoint_set" class="text-xs text-success font-medium">
                  已配置
                </span>
              </div>
              <input
                v-model="mcpForm.xiaozhiEndpoint"
                type="password"
                autocomplete="off"
                class="apple-input font-mono text-sm"
                :placeholder="settings.xiaozhi_mcp_endpoint_set ? '输入新接入点可覆盖（留空保存则保持不变）' : 'wss://api.xiaozhi.me/mcp/?token=...'"
              />
              <p class="text-xs text-muted mt-1.5 break-all">
                从小智控制台「配置角色 → MCP 接入点」复制粘贴，保存后由后端直接建立 WSS 长连接。
                <span v-if="settings.xiaozhi_mcp_endpoint_set" class="font-mono text-strong2">
                  当前：{{ settings.xiaozhi_mcp_endpoint_preview }}
                </span>
                <span v-if="settings.xiaozhi_mcp_endpoint_source === 'env'" class="text-warning">
                  （来自环境变量 XIAOZHI_MCP_ENDPOINT）
                </span>
              </p>
            </div>

            <div>
              <label class="block text-xs font-medium text-strong2 mb-1.5">对外访问地址（Public Base URL）</label>
              <input
                v-model="mcpForm.publicBaseURL"
                type="text"
                class="apple-input font-mono text-sm"
                placeholder="https://book.example.com 或 http://192.168.1.15:8080"
              />
              <p class="text-xs text-muted mt-1.5">
                用于生成绘本音频完整直链（如小智 WSS 模式或反向代理场景下建议显式填写；留空则自动识别请求来源）。
                <span v-if="settings.mcp_public_base_url_source === 'env'" class="text-warning">
                  （当前来自环境变量 PUBLIC_BASE_URL）
                </span>
              </p>
            </div>

            <div class="flex flex-wrap items-center gap-2.5">
              <button
                @click="saveMCPConfig"
                :disabled="savingMCP"
                type="button"
                class="apple-btn-primary"
              >
                {{ savingMCP ? '保存中…' : '保存接入配置' }}
              </button>
              <button
                v-if="settings.xiaozhi_mcp_endpoint_set"
                @click="clearXiaozhiEndpoint"
                :disabled="savingMCP"
                type="button"
                class="apple-btn-danger"
              >
                清除接入点
              </button>
              <span v-if="mcpMsg" :class="msgClass(mcpOk)" class="break-words">{{ mcpMsg }}</span>
            </div>
          </div>

          <!-- 可选 MCP 专用 Token -->
          <div class="pt-4 border-t border-edge/45 space-y-3">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h3 class="text-sm font-semibold text-strong">MCP 专用 Token（可选鉴权）</h3>
                <p class="text-xs text-muted mt-0.5">
                  留空时 <code class="font-mono">/mcp</code> 与 <code class="font-mono">/api/open/*</code> 免鉴权只读；配置后须通过
                  <code class="font-mono">Authorization: Bearer</code>、<code class="font-mono">X-MCP-Token</code> 或 <code class="font-mono">?token=</code> 携带，与后台密码隔离。
                </p>
              </div>
              <div class="flex flex-wrap items-center gap-2 text-xs">
                <span class="inline-flex items-center gap-1.5 font-medium" :class="settings.mcp_token_set ? 'text-success' : 'text-muted'">
                  <span class="w-2 h-2 rounded-full" :class="settings.mcp_token_set ? 'bg-success' : 'bg-muted/60'"></span>
                  {{ settings.mcp_token_set ? '已开启鉴权' : '未设置（免鉴权）' }}
                </span>
                <span v-if="settings.mcp_token_set" class="font-mono text-muted">{{ settings.mcp_token_preview }}</span>
                <span v-if="settings.mcp_token_source === 'env'" class="text-warning">（来自 MCP_TOKEN）</span>
              </div>
            </div>

            <div v-if="generatedMCPToken" class="p-3.5 rounded-[14px] bg-success/10 border border-success/30 space-y-2">
              <div class="flex flex-wrap items-center justify-between gap-2">
                <span class="text-xs font-medium text-success">新 MCP Token 已生成（明文仅展示这一次，请及时保存）：</span>
                <div class="flex items-center gap-2">
                  <button
                    @click="copyText(generatedMCPToken, 'MCP Token 已复制')"
                    type="button"
                    class="apple-btn-secondary !px-3 !py-1 !text-xs"
                  >
                    复制 Token
                  </button>
                  <button
                    @click="generatedMCPToken = ''"
                    type="button"
                    class="text-xs text-muted hover:text-strong"
                  >
                    收起
                  </button>
                </div>
              </div>
              <code class="block text-xs font-mono text-strong break-all select-all">{{ generatedMCPToken }}</code>
            </div>

            <div class="flex flex-col sm:flex-row gap-3">
              <input
                v-model="mcpTokenInput"
                type="password"
                autocomplete="off"
                class="apple-input font-mono text-sm flex-1 min-w-0"
                :placeholder="settings.mcp_token_set ? '输入新 Token 可覆盖当前值' : '留空即免鉴权，或点击右侧一键生成'"
              />
              <div class="flex flex-wrap items-center gap-2 shrink-0">
                <button
                  @click="saveMCPToken"
                  :disabled="!mcpTokenInput.trim() || savingMCPToken"
                  type="button"
                  class="apple-btn-primary"
                >
                  {{ savingMCPToken ? '保存中…' : '保存 Token' }}
                </button>
                <button
                  @click="generateMCPToken"
                  :disabled="savingMCPToken"
                  type="button"
                  class="apple-btn-secondary"
                >
                  一键生成 Token
                </button>
                <button
                  v-if="settings.mcp_token_set"
                  @click="clearMCPToken"
                  :disabled="savingMCPToken"
                  type="button"
                  class="apple-btn-danger"
                >
                  清除（恢复免鉴权）
                </button>
              </div>
            </div>
            <div v-if="mcpTokenMsg">
              <span :class="msgClass(mcpTokenOk)">{{ mcpTokenMsg }}</span>
            </div>
          </div>

          <!-- 内置工具与小智提示词模板 -->
          <details class="pt-3 border-t border-edge/45 group">
            <summary class="cursor-pointer text-xs sm:text-sm font-medium text-strong2 hover:text-strong select-none">
              查看内置 MCP 工具列表与小智「角色设定」提示词示例
            </summary>
            <div class="mt-3 space-y-3">
              <div class="grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs">
                <div class="p-2.5 rounded-[10px] bg-surface2/60">
                  <code class="font-mono font-semibold text-strong">list_books</code>
                  <p class="text-muted mt-0.5">列出书库中的全部绘本专辑</p>
                </div>
                <div class="p-2.5 rounded-[10px] bg-surface2/60">
                  <code class="font-mono font-semibold text-strong">search_books</code>
                  <p class="text-muted mt-0.5">按绘本名或故事标题模糊搜索</p>
                </div>
                <div class="p-2.5 rounded-[10px] bg-surface2/60">
                  <code class="font-mono font-semibold text-strong">get_book_chapters</code>
                  <p class="text-muted mt-0.5">获取指定专辑下的完整章节目录</p>
                </div>
                <div class="p-2.5 rounded-[10px] bg-surface2/60">
                  <code class="font-mono font-semibold text-strong">play_book</code>
                  <p class="text-muted mt-0.5">检索并播放绘本（支持续播/选集/随机）</p>
                </div>
                <div class="p-2.5 rounded-[10px] bg-surface2/60">
                  <code class="font-mono font-semibold text-strong">next_chapter</code>
                  <p class="text-muted mt-0.5">切换同一绘本的下一集或上一集</p>
                </div>
                <div class="p-2.5 rounded-[10px] bg-surface2/60">
                  <code class="font-mono font-semibold text-strong">update_play_progress</code>
                  <p class="text-muted mt-0.5">保存当前章节播放秒数进度</p>
                </div>
              </div>
              <div class="p-3 rounded-[12px] bg-surface2/60 space-y-2">
                <div class="flex items-center justify-between gap-2">
                  <span class="text-xs font-medium text-strong2">小智控制台「角色设定」参考提示词：</span>
                  <button
                    @click="copyText(xiaozhiPromptSample, '提示词已复制')"
                    type="button"
                    class="text-xs font-medium text-accent hover:opacity-80"
                  >
                    复制提示词
                  </button>
                </div>
                <p class="text-xs text-muted leading-relaxed whitespace-pre-line">{{ xiaozhiPromptSample }}</p>
              </div>
            </div>
          </details>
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
import { applyAccessStatus } from '../stores/access'

const loading = ref(true)
const settings = ref({})
const brand = reactive({ name: '', subtitle: '' })
const mimoKeyInput = ref('')
const llm = reactive({ provider: 'openai', endpoint: '', model: '', apiKey: '', doubaoCookie: '', deepseekToken: '', prompt: '', vision: true, maxPages: 20, thinking: false, search: false })
const lastOpenAIModel = ref('mimo-v2.6-pro')
const llmProviderOptions = [
  { value: 'openai', label: 'OpenAI 兼容 API', desc: 'MiMo / 官方 API / 自建网关，支持页面图片理解' },
  { value: 'doubao_web', label: '豆包网页版（逆向）', desc: 'Cookie 直连网页对话，免费，可复用 TTS 登录态' },
  { value: 'deepseek_web', label: 'DeepSeek 网页版（逆向）', desc: 'userToken 直连网页对话，支持深度思考' }
]
const doubaoModelOptions = [
  { value: 'doubao-fast', label: 'doubao-fast（极速 · 默认）' },
  { value: 'doubao-turbo', label: 'doubao-turbo（增强 / 1.5 Pro）' },
  { value: 'doubao-pro', label: 'doubao-pro（Pro）' },
  { value: 'doubao-lite', label: 'doubao-lite（轻量）' },
  { value: 'doubao-auto', label: 'doubao-auto（自动选择）' },
  { value: 'doubao-think', label: 'doubao-think（深度思考）' }
]

// 访问控制：开关 + 当前密码 + 新密码
const access = reactive({ enabled: true, currentPassword: '', newPassword: '', confirmPassword: '' })
const savingAccess = ref(false)
const accessMsg = ref('')
const accessOk = ref(true)
const accessEnabled = computed(() => settings.value.access_password_enabled !== false)
const accessDirty = computed(
  () => access.enabled !== accessEnabled.value || !!access.newPassword
)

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

const mcpForm = reactive({ xiaozhiEndpoint: '', publicBaseURL: '' })
const mcpTokenInput = ref('')
const generatedMCPToken = ref('')
const savingMCP = ref(false)
const refreshingMCP = ref(false)
const reconnectingMCP = ref(false)
const mcpMsg = ref('')
const mcpOk = ref(true)
const savingMCPToken = ref(false)
const mcpTokenMsg = ref('')
const mcpTokenOk = ref(true)

const xiaozhiPromptSample = '当用户想听绘本、儿童故事、查看书库或切换上一集/下一集时，请优先调用 ListenBook 的 MCP 工具（如 play_book、search_books、list_books、next_chapter）获取音频资源并播放，不要直接口头编造故事代替。'

const effectiveBaseURL = computed(() => {
  const custom = (settings.value.mcp_public_base_url || '').trim().replace(/\/+$/, '')
  if (custom) return custom
  return typeof window !== 'undefined' ? window.location.origin : ''
})
const mcpEndpointURL = computed(() => `${effectiveBaseURL.value}/mcp`)
const openPlayAPIURL = computed(() => `${effectiveBaseURL.value}/api/open/play?q=关键词`)

const mcpStatus = computed(() => settings.value.xiaozhi_mcp_status || { state: 'disabled' })
const mcpStateLabel = computed(() => {
  switch (mcpStatus.value.state) {
    case 'connected':
      return '已连接'
    case 'connecting':
      return '连接中…'
    case 'error':
      return '连接异常'
    default:
      return '未启用'
  }
})
const mcpStateClass = computed(() => {
  switch (mcpStatus.value.state) {
    case 'connected':
      return 'text-success'
    case 'connecting':
      return 'text-warning'
    case 'error':
      return 'text-danger'
    default:
      return 'text-muted'
  }
})
const mcpStateDotClass = computed(() => {
  switch (mcpStatus.value.state) {
    case 'connected':
      return 'bg-success'
    case 'connecting':
      return 'bg-warning'
    case 'error':
      return 'bg-danger'
    default:
      return 'bg-muted/60'
  }
})

const llmKeyPlaceholder = computed(() =>
  settings.value.llm_api_key_set ? '输入新 Key 可覆盖（留空保存则保持不变）' : '留空则复用 MiMo Key'
)

const msgClass = (ok) => (ok ? 'text-success text-xs sm:text-sm font-medium' : 'text-danger text-xs sm:text-sm font-medium')

const applySettings = (data) => {
  settings.value = data
  brand.name = data.site_name || ''
  brand.subtitle = data.site_subtitle || ''
  llm.provider = data.llm_provider || 'openai'
  llm.endpoint = data.llm_endpoint || ''
  llm.model = data.llm_model || ''
  if (llm.provider === 'openai' && llm.model) lastOpenAIModel.value = llm.model
  if (llm.provider === 'doubao_web' && !doubaoModelOptions.some((m) => m.value === llm.model)) {
    llm.model = 'doubao-fast'
  }
  llm.doubaoCookie = ''
  llm.deepseekToken = ''
  llm.thinking = !!data.llm_thinking
  llm.search = !!data.llm_search
  llm.prompt = data.llm_prompt || ''
  llm.vision = !!data.llm_vision
  llm.maxPages = data.llm_max_pages || 20
  mcpForm.publicBaseURL = data.mcp_public_base_url || ''
  access.enabled = data.access_password_enabled !== false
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

const toggleAccess = () => {
  if (access.enabled) {
    if (!confirm('关闭访问密码后，任何能访问本站的人都可以直接进入后台。确定关闭？')) return
  }
  access.enabled = !access.enabled
}

const saveAccess = async () => {
  accessMsg.value = ''
  if (access.enabled && accessEnabled.value && !access.currentPassword) {
    accessOk.value = false
    accessMsg.value = '请先输入当前访问密码'
    return
  }
  if (access.enabled && !accessEnabled.value && !access.newPassword) {
    accessOk.value = false
    accessMsg.value = '开启访问密码需要先设置一个新密码'
    return
  }
  if (access.newPassword) {
    if (access.newPassword.length < 4) {
      accessOk.value = false
      accessMsg.value = '新访问密码至少 4 位'
      return
    }
    if (access.newPassword !== access.confirmPassword) {
      accessOk.value = false
      accessMsg.value = '两次输入的新密码不一致'
      return
    }
  }

  savingAccess.value = true
  try {
    const payload = { enabled: access.enabled }
    if (access.currentPassword) payload.current_password = access.currentPassword
    if (access.newPassword) payload.new_password = access.newPassword

    const res = await api.updateAccessPassword(payload)
    const data = res.data || {}
    if (data.token) localStorage.setItem('auth_token', data.token)
    settings.value = {
      ...settings.value,
      access_password_enabled: data.password_required !== false,
      access_password_is_default: !!data.password_is_default,
      access_password_default: data.default_password || settings.value.access_password_default
    }
    applyAccessStatus(data)
    access.enabled = data.password_required !== false
    access.currentPassword = ''
    access.newPassword = ''
    access.confirmPassword = ''
    accessOk.value = true
    if (!data.password_required) {
      accessMsg.value = '访问密码已关闭，后台不再需要登录'
    } else if (data.password_is_default) {
      accessMsg.value = '已保存：当前仍是默认密码，建议尽快修改'
    } else {
      accessMsg.value = '访问密码已更新，旧登录已失效'
    }
  } catch (err) {
    accessOk.value = false
    accessMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingAccess.value = false
    setTimeout(() => { accessMsg.value = '' }, 6000)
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

const selectLLMProvider = (p) => {
  if (llm.provider === 'openai') lastOpenAIModel.value = llm.model
  llm.provider = p
  llmMsg.value = ''
  if (p === 'doubao_web') {
    if (!doubaoModelOptions.some((m) => m.value === llm.model)) llm.model = 'doubao-fast'
  } else if (p === 'deepseek_web') {
    llm.model = 'deepseek-web'
  } else if (p === 'openai') {
    llm.model = lastOpenAIModel.value || 'mimo-v2.6-pro'
  }
}

const saveLLM = async () => {
  savingLLM.value = true
  llmMsg.value = ''
  try {
    const payload = {
      llm_provider: llm.provider,
      llm_prompt: llm.prompt,
      llm_thinking: !!llm.thinking,
      llm_search: !!llm.search
    }
    if (llm.provider === 'openai') {
      payload.llm_endpoint = llm.endpoint.trim()
      payload.llm_model = llm.model.trim()
      payload.llm_vision = llm.vision
      payload.llm_max_pages = Number(llm.maxPages) || 20
      if (llm.apiKey.trim()) payload.llm_api_key = llm.apiKey.trim()
    } else if (llm.provider === 'doubao_web') {
      payload.llm_model = llm.model
      if (llm.doubaoCookie.trim()) payload.doubao_web_cookie = llm.doubaoCookie.trim()
    } else if (llm.provider === 'deepseek_web') {
      if (llm.deepseekToken.trim()) payload.deepseek_web_token = llm.deepseekToken.trim()
    }
    const res = await api.updateSettings(payload)
    applySettings(res.data)
    llm.apiKey = ''
    llmOk.value = true
    llmMsg.value = '讲读配置已保存，可点「测试连接」验证'
  } catch (err) {
    llmOk.value = false
    llmMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingLLM.value = false
    setTimeout(() => { llmMsg.value = '' }, 4000)
  }
}

const clearDoubaoCookie = async () => {
  if (!confirm('清除独立豆包 Cookie？清除后若 TTS 已登录豆包将自动复用 TTS Cookie。')) return
  savingLLM.value = true
  try {
    const res = await api.updateSettings({ doubao_web_cookie: '__clear__' })
    applySettings(res.data)
    llmOk.value = true
    llmMsg.value = '已清除独立 Cookie（留空时自动复用 TTS Cookie）'
  } catch (err) {
    llmOk.value = false
    llmMsg.value = err.response?.data?.error || '操作失败'
  } finally {
    savingLLM.value = false
    setTimeout(() => { llmMsg.value = '' }, 5000)
  }
}

const clearDeepSeekToken = async () => {
  if (!confirm('确定清除已保存的 DeepSeek userToken？')) return
  savingLLM.value = true
  try {
    const res = await api.updateSettings({ deepseek_web_token: '__clear__' })
    applySettings(res.data)
    llmOk.value = true
    llmMsg.value = '已清除 DeepSeek userToken'
  } catch (err) {
    llmOk.value = false
    llmMsg.value = err.response?.data?.error || '操作失败'
  } finally {
    savingLLM.value = false
    setTimeout(() => { llmMsg.value = '' }, 5000)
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

const copyText = async (text, okMessage) => {
  if (!text) return
  try {
    if (navigator.clipboard && window.isSecureContext) {
      await navigator.clipboard.writeText(text)
    } else {
      const ta = document.createElement('textarea')
      ta.value = text
      ta.style.position = 'fixed'
      ta.style.opacity = '0'
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      document.body.removeChild(ta)
    }
    mcpOk.value = true
    mcpMsg.value = okMessage
    setTimeout(() => { mcpMsg.value = '' }, 3000)
  } catch (err) {
    mcpOk.value = false
    mcpMsg.value = '复制失败，请手动选中复制'
    setTimeout(() => { mcpMsg.value = '' }, 3000)
  }
}

const refreshMCPStatus = async () => {
  refreshingMCP.value = true
  try {
    const res = await api.getMCPStatus()
    settings.value = { ...settings.value, xiaozhi_mcp_status: res.data }
  } catch (err) {
    mcpOk.value = false
    mcpMsg.value = err.response?.data?.error || '刷新状态失败'
    setTimeout(() => { mcpMsg.value = '' }, 4000)
  } finally {
    refreshingMCP.value = false
  }
}

const reconnectXiaozhi = async () => {
  reconnectingMCP.value = true
  mcpMsg.value = ''
  try {
    const res = await api.reconnectXiaozhiMCP()
    if (res.data?.status) {
      settings.value = { ...settings.value, xiaozhi_mcp_status: res.data.status }
    }
    mcpOk.value = !!res.data?.ok
    mcpMsg.value = res.data?.ok ? '已触发重新连接，请稍后刷新状态' : (res.data?.error || '重连失败')
  } catch (err) {
    mcpOk.value = false
    mcpMsg.value = err.response?.data?.error || '重连失败'
  } finally {
    reconnectingMCP.value = false
    setTimeout(() => { mcpMsg.value = '' }, 5000)
  }
}

const saveMCPConfig = async () => {
  savingMCP.value = true
  mcpMsg.value = ''
  try {
    const payload = {
      mcp_public_base_url: mcpForm.publicBaseURL.trim()
    }
    if (mcpForm.xiaozhiEndpoint.trim()) {
      payload.xiaozhi_mcp_endpoint = mcpForm.xiaozhiEndpoint.trim()
    }
    const res = await api.updateSettings(payload)
    applySettings(res.data)
    mcpForm.xiaozhiEndpoint = ''
    mcpOk.value = true
    mcpMsg.value = 'MCP 接入配置已保存'
  } catch (err) {
    mcpOk.value = false
    mcpMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingMCP.value = false
    setTimeout(() => { mcpMsg.value = '' }, 4000)
  }
}

const clearXiaozhiEndpoint = async () => {
  if (!confirm('确定清除已保存的小智 MCP 接入点并断开长连接？')) return
  savingMCP.value = true
  mcpMsg.value = ''
  try {
    const res = await api.updateSettings({ xiaozhi_mcp_endpoint: '__clear__' })
    applySettings(res.data)
    mcpForm.xiaozhiEndpoint = ''
    mcpOk.value = true
    mcpMsg.value = '已清除接入点'
  } catch (err) {
    mcpOk.value = false
    mcpMsg.value = err.response?.data?.error || '清除失败'
  } finally {
    savingMCP.value = false
    setTimeout(() => { mcpMsg.value = '' }, 4000)
  }
}

const saveMCPToken = async () => {
  const token = mcpTokenInput.value.trim()
  if (!token) return
  savingMCPToken.value = true
  mcpTokenMsg.value = ''
  try {
    const res = await api.updateSettings({ mcp_token: token })
    applySettings(res.data)
    mcpTokenInput.value = ''
    generatedMCPToken.value = ''
    mcpTokenOk.value = true
    mcpTokenMsg.value = 'MCP Token 已保存'
  } catch (err) {
    mcpTokenOk.value = false
    mcpTokenMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingMCPToken.value = false
    setTimeout(() => { mcpTokenMsg.value = '' }, 4000)
  }
}

const generateMCPToken = async () => {
  if (settings.value.mcp_token_set && !confirm('确定重新生成 MCP Token？旧 Token 将立即失效。')) return
  savingMCPToken.value = true
  mcpTokenMsg.value = ''
  try {
    const res = await api.generateMCPToken()
    if (res.data?.settings) {
      applySettings(res.data.settings)
    }
    generatedMCPToken.value = res.data?.token || ''
    mcpTokenInput.value = ''
    mcpTokenOk.value = true
    mcpTokenMsg.value = '已生成新 MCP Token'
  } catch (err) {
    mcpTokenOk.value = false
    mcpTokenMsg.value = err.response?.data?.error || '生成失败'
  } finally {
    savingMCPToken.value = false
    setTimeout(() => { mcpTokenMsg.value = '' }, 4000)
  }
}

const clearMCPToken = async () => {
  if (!confirm('确定清除 MCP Token？清除后 /mcp 与 /api/open/* 将恢复免鉴权只读。')) return
  savingMCPToken.value = true
  mcpTokenMsg.value = ''
  try {
    const res = await api.updateSettings({ mcp_token: '__clear__' })
    applySettings(res.data)
    generatedMCPToken.value = ''
    mcpTokenOk.value = true
    mcpTokenMsg.value = '已清除 MCP Token（当前免鉴权）'
  } catch (err) {
    mcpTokenOk.value = false
    mcpTokenMsg.value = err.response?.data?.error || '清除失败'
  } finally {
    savingMCPToken.value = false
    setTimeout(() => { mcpTokenMsg.value = '' }, 4000)
  }
}

onMounted(loadSettings)
</script>
