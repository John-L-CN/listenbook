<template>
  <Layout>
    <div class="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-8">
      <div class="flex items-center gap-4 mb-8">
        <button
          @click="$router.back()"
          class="p-2 text-muted hover:text-strong transition-colors"
        >
          <svg class="w-6 h-6" fill="none" stroke="currentColor" viewBox="0 0 24 24">
            <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M15 19l-7-7 7-7"/>
          </svg>
        </button>
        <div>
          <h1 class="text-3xl font-bold text-strong mb-2">TTS 有声书制作</h1>
          <p class="text-muted">输入文本或上传绘本 PDF，自动生成语音并发布到专辑</p>
        </div>
      </div>

      <div v-if="!activeTaskId" class="bg-surface rounded-2xl border border-edge p-6 space-y-6">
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
          <label class="block text-sm font-medium text-strong2 mb-2">选择专辑 *</label>
          <div class="space-y-3">
            <div class="flex gap-3">
              <select
                v-model="form.albumMode"
                class="px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong focus:outline-none focus:border-pink-500"
              >
                <option value="existing">已有专辑</option>
                <option value="new">新建专辑</option>
                <option value="auto">自动创建（标题同名）</option>
              </select>
              <div class="flex-1">
                <select
                  v-if="form.albumMode === 'existing'"
                  v-model="form.albumId"
                  class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong focus:outline-none focus:border-pink-500"
                >
                  <option value="">请选择专辑</option>
                  <option v-for="album in albums" :key="album.id" :value="album.id">
                    {{ album.title }}
                  </option>
                </select>
                <input
                  v-else-if="form.albumMode === 'new'"
                  v-model="form.newAlbumName"
                  type="text"
                  class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500"
                  placeholder="新专辑名称"
                />
                <div
                  v-else
                  class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-muted"
                >
                  将以章节标题自动创建专辑
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 绘本 PDF 自动讲读：省掉手打文字 -->
        <div class="bg-surface2 rounded-xl border border-edge p-4 space-y-3">
          <div class="flex items-start justify-between gap-4">
            <div>
              <label class="block text-sm font-medium text-strong2">绘本 PDF 自动讲读</label>
              <p class="text-muted text-xs mt-1">
                上传绘本 PDF，大模型会读图读字生成完整讲读稿，结果直接填入下方「故事文本」。提示词、端点与模型在
                <router-link to="/admin/settings" class="text-blue-400 hover:text-blue-300 underline">后台设置</router-link>
                里配置。
              </p>
            </div>
          </div>
          <div class="flex flex-col sm:flex-row sm:items-center gap-3">
            <input
              type="file"
              accept="application/pdf,.pdf"
              @change="onPDFPick"
              class="block w-full sm:flex-1 text-sm text-muted file:mr-3 file:px-4 file:py-2 file:rounded-xl file:border-0 file:bg-surface file:text-strong file:text-sm hover:file:bg-surface2"
            />
            <button
              @click="parsePDF"
              :disabled="!pdfFile || pdfLoading"
              class="px-5 py-2.5 bg-gradient-to-r from-emerald-500 to-teal-600 text-strong font-medium rounded-xl hover:opacity-90 disabled:opacity-50 shrink-0"
            >
              {{ pdfLoading ? '生成中...' : '解析并生成讲读稿' }}
            </button>
          </div>
          <div v-if="pdfFile" class="text-xs text-muted truncate">
            已选择：{{ pdfFile.name }}（{{ (pdfFile.size / 1024 / 1024).toFixed(1) }} MB）
          </div>
          <div v-if="pdfLoading" class="space-y-1.5">
            <div class="w-full bg-surface rounded-full h-2">
              <div class="bg-gradient-to-r from-emerald-500 to-teal-600 h-2 rounded-full transition-all duration-300" :style="{ width: pdfProgress + '%' }"></div>
            </div>
            <p class="text-xs text-muted">正在解析 PDF 并调用大模型，几十页绘本通常需要 1~3 分钟，请不要关闭页面…</p>
          </div>
          <div v-if="pdfResult" class="text-xs text-green-400 leading-relaxed">
            已生成讲读稿：{{ pdfResult.model }} · PDF {{ pdfResult.pdf_pages || '?' }} 页 ·
            提取文字 {{ pdfResult.source_chars }} 字 · 页面图片 {{ pdfResult.images_used }} 张
            <span v-if="pdfResult.truncated" class="text-yellow-400">（文字超长已截断）</span>
            <span class="block text-muted mt-0.5">已填入下方故事文本，可以再手动润色。</span>
          </div>
          <div v-if="pdfError" class="text-xs text-red-400 break-all">{{ pdfError }}</div>
        </div>

        <div>
          <label class="block text-sm font-medium text-strong2 mb-2">故事文本 *</label>
          <textarea
            v-model="form.text"
            rows="12"
            class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 resize-none"
            placeholder="请输入要转换为语音的文本内容..."
          ></textarea>
          <div class="flex justify-between mt-2">
            <span class="text-muted text-sm">{{ form.text.length }} 字符</span>
            <span v-if="form.text.length > 0" class="text-muted text-sm">
              预计分段: {{ estimatedChunks }} 段
              <span v-if="currentModel && !currentModel.needs_segmentation && form.text.length <= (currentModel.max_text_length || 5000)" class="text-green-400 ml-1">（支持长文本，无需分段）</span>
            </span>
          </div>
        </div>

        <div class="grid grid-cols-1 md:grid-cols-2 gap-6">
          <div>
            <label class="block text-sm font-medium text-strong2 mb-2">TTS 模型</label>
            <select
              v-model="form.model"
              @change="onModelChange"
              class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong focus:outline-none focus:border-pink-500"
            >
              <option v-for="m in ttsModels" :key="m.id" :value="m.id">{{ m.name }}</option>
            </select>
          </div>
          <div v-if="currentVoices.length > 0">
            <label class="block text-sm font-medium text-strong2 mb-2">语音</label>
            <select
              v-model="form.voice"
              class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong focus:outline-none focus:border-pink-500"
            >
              <option v-for="v in currentVoices" :key="v.id" :value="v.id">{{ v.name }}</option>
            </select>
          </div>
          <div v-if="currentModel && currentModel.supports_speed">
            <label class="block text-sm font-medium text-strong2 mb-2">语速</label>
            <div class="flex items-center gap-4">
              <input
                v-model.number="form.speed"
                type="range"
                min="0.5"
                max="2.0"
                step="0.1"
                class="flex-1 accent-pink-500"
              />
              <span class="text-strong font-medium w-10 text-center">{{ form.speed }}</span>
            </div>
          </div>
        </div>

        <div v-if="isMimoModel" class="bg-surface2 rounded-xl border border-edge p-4 space-y-3">
          <div class="flex items-center justify-between flex-wrap gap-2">
            <label class="block text-sm font-medium text-strong2">MiMo API Key</label>
            <div class="flex items-center gap-2 text-xs">
              <span :class="mimoStatus.api_key_set ? 'text-green-400' : 'text-red-400'">
                {{ mimoStatus.api_key_set ? '已配置' : '未配置' }}
              </span>
              <span v-if="mimoStatus.api_key_set" class="text-muted font-mono">{{ mimoStatus.api_key_preview }}</span>
              <button
                @click="testMimoKey"
                :disabled="testingMimo || !mimoStatus.api_key_set"
                class="text-blue-400 hover:text-blue-300 disabled:opacity-50"
              >
                {{ testingMimo ? '验证中...' : '验证' }}
              </button>
            </div>
          </div>
          <div class="flex flex-col sm:flex-row gap-2">
            <input
              v-model="mimoKeyInput"
              type="password"
              autocomplete="off"
              class="flex-1 px-3 py-2 bg-surface2 border border-edge rounded-lg text-strong text-sm font-mono placeholder-muted focus:outline-none focus:border-pink-500"
              :placeholder="mimoStatus.api_key_set ? '输入新 Key 可覆盖' : '粘贴 API Key（sk-... 或 tp-...）'"
            />
            <button
              @click="saveMimoKey"
              :disabled="!mimoKeyInput.trim() || mimoSaving"
              class="px-4 py-2 bg-pink-600 text-strong text-sm rounded-lg hover:bg-pink-500 disabled:opacity-50 shrink-0"
            >
              {{ mimoSaving ? '保存中...' : '保存 Key' }}
            </button>
          </div>
          <p class="text-xs text-muted">
            还没有 Key？
            <a :href="mimoStatus.console_url" target="_blank" rel="noopener noreferrer" class="text-pink-400 hover:text-pink-300 underline">
              去 MiMo 开放平台生成 API Key ↗
            </a>
            （创建后复制粘贴到这里保存，立即生效；也可以到「后台 → 设置」统一管理）
          </p>
          <p v-if="mimoMsg" :class="mimoMsgOk ? 'text-green-400 text-xs' : 'text-red-400 text-xs'">{{ mimoMsg }}</p>
        </div>

        <div v-if="form.model === 'doubao-tts'" class="bg-surface2 rounded-xl border border-edge p-4">
          <div class="flex items-center justify-between mb-2">
            <label class="block text-sm font-medium text-strong2">豆包 Cookie</label>
            <div class="flex items-center gap-2">
              <span v-if="doubaoCookieStatus.has_cookie" class="text-xs text-green-400">已设置</span>
              <span v-else class="text-xs text-red-400">未设置</span>
              <button
                @click="testDoubaoCookie"
                :disabled="testingCookie || !doubaoCookieStatus.has_cookie"
                class="text-xs text-blue-400 hover:text-blue-300 disabled:opacity-50"
              >
                {{ testingCookie ? '验证中...' : '验证' }}
              </button>
              <button
                @click="startQRLogin"
                :disabled="qrLoading"
                class="text-xs text-pink-400 hover:text-pink-300 disabled:opacity-50"
              >
                {{ qrLoading ? '获取中...' : '扫码获取' }}
              </button>
              <button
                v-if="browserQRAvailable"
                @click="startBrowserQR"
                :disabled="qrLoading"
                class="text-xs text-emerald-400 hover:text-emerald-300 disabled:opacity-50"
                title="用服务器上的真实浏览器完成扫码登录，可绕过豆包对纯 HTTP 客户端的 2046 风控"
              >
                {{ qrLoading ? '启动中...' : '浏览器扫码' }}
              </button>
              <button
                @click="showCookieInput = !showCookieInput"
                class="text-xs text-muted hover:text-strong2"
              >
                {{ showCookieInput ? '收起' : '手动设置' }}
              </button>
            </div>
          </div>
          <div v-if="doubaoCookieStatus.cookie_preview" class="text-xs text-muted mb-2 truncate">
            当前: {{ doubaoCookieStatus.cookie_preview }}
          </div>
          <div v-if="cookieTestResult" class="mb-2">
            <span v-if="cookieTestResult.valid" class="text-xs text-green-400">✅ Cookie有效，连接正常</span>
            <span v-else class="text-xs text-red-400">❌ {{ cookieTestResult.error }}</span>
          </div>

          <!-- QR Code Login -->
          <div v-if="showQRLogin" class="mt-3 p-4 bg-surface rounded-lg border border-edge">
            <div class="text-center">
              <p class="text-sm text-strong2 mb-3">使用抖音 / 豆包 App 扫描二维码登录</p>
              <div v-if="qrStatus === 'pending' || qrStatus === 'scanned'" class="inline-block p-2 bg-white rounded-lg">
                <img v-if="qrCodeImg" :src="qrCodeImg" alt="QR Code" class="w-48 h-48" />
                <div v-else class="w-48 h-48 flex items-center justify-center text-muted">
                  二维码加载中...
                </div>
              </div>
              <div v-if="qrMode === 'api' && qrRefreshCount > 0 && (qrStatus === 'pending' || qrStatus === 'scanned')" class="mt-2">
                <p class="text-yellow-400 text-xs">二维码已自动刷新 {{ qrRefreshCount }} 次，请扫下方最新二维码</p>
              </div>
              <div v-if="qrPollError" class="mt-2">
                <p class="text-red-400 text-xs">轮询异常: {{ qrPollError }}（点“重新获取”刷新二维码）</p>
              </div>
              <div v-if="qrStatus === 'scanned'" class="mt-2">
                <p class="text-yellow-400 text-sm">已扫码，请在手机上确认登录</p>
              </div>
              <div v-if="qrStatus === 'confirmed'" class="mt-2">
                <p class="text-green-400 text-sm">✅ 登录成功，Cookie 已自动保存</p>
              </div>
              <div v-if="qrStatus === 'expired'" class="mt-2">
                <p class="text-red-400 text-sm">二维码已过期，请重新获取</p>
              </div>
              <div class="mt-2 text-xs text-muted">
                <span v-if="qrCountdown > 0 && (qrStatus === 'pending' || qrStatus === 'scanned')">
                  剩余时间: {{ Math.floor(qrCountdown / 60) }}:{{ String(qrCountdown % 60).padStart(2, '0') }}
                </span>
                <span v-else-if="qrStatus === 'pending' || qrStatus === 'scanned'">
                  二维码已到期，仍在等待手机确认…
                </span>
              </div>
              <div class="mt-3 flex justify-center gap-3">
                <button
                  v-if="qrStatus === 'expired' || qrCountdown <= 0"
                  @click="startQRLogin"
                  class="px-4 py-1.5 bg-pink-600 text-strong text-sm rounded-lg hover:bg-pink-500"
                >
                  重新获取
                </button>
                <button
                  @click="cancelQRLogin"
                  class="px-4 py-1.5 bg-surface2 text-strong text-sm rounded-lg hover:bg-surface2"
                >
                  {{ qrStatus === 'confirmed' ? '关闭' : '取消' }}
                </button>
              </div>
            </div>
          </div>

          <!-- Manual Cookie Input -->
          <div v-if="showCookieInput && !showQRLogin" class="space-y-3 mt-3">
            <textarea
              v-model="doubaoCookie"
              rows="3"
              class="w-full px-3 py-2 bg-surface2 border border-edge rounded-lg text-strong text-sm placeholder-muted focus:outline-none focus:border-pink-500 resize-none font-mono"
              placeholder="从浏览器登录 www.doubao.com 后，复制 Cookie 粘贴到这里..."
            ></textarea>
            <div class="flex items-center gap-3">
              <button
                @click="saveDoubaoCookie"
                :disabled="!doubaoCookie.trim() || savingCookie"
                class="px-4 py-1.5 bg-pink-600 text-strong text-sm rounded-lg hover:bg-pink-500 disabled:opacity-50"
              >
                {{ savingCookie ? '保存中...' : '保存 Cookie' }}
              </button>
              <span v-if="cookieSaveMsg" :class="cookieSaveOk ? 'text-green-400' : 'text-red-400'" class="text-xs">
                {{ cookieSaveMsg }}
              </span>
            </div>
            <p class="text-xs text-muted">
              如何获取：浏览器打开 www.doubao.com 并登录 → F12 开发者工具 → Network → 刷新页面 → 点击任意请求 → Headers → Cookie → 复制完整值
            </p>
          </div>
        </div>

        <div v-if="currentModel && currentModel.supports_style">
          <label class="block text-sm font-medium text-strong2 mb-2">
            {{ form.model === 'mimo-voicedesign' ? '音色描述' : '风格指令' }}
            <span class="text-muted font-normal">（可选）</span>
          </label>
          <textarea
            v-model="form.styleInstruction"
            rows="3"
            class="w-full px-4 py-3 bg-surface2 border border-edge rounded-xl text-strong placeholder-muted focus:outline-none focus:border-pink-500 resize-none text-sm"
            :placeholder="stylePlaceholder"
          ></textarea>
          <p v-if="form.model === 'mimo-voicedesign'" class="text-muted text-xs mt-1">
            描述越具体，生成的音色越贴近预期。可包含：性别年龄、音色质感、情绪语气、语速节奏等维度。
          </p>
          <p v-else-if="form.model === 'mimo-tts'" class="text-muted text-xs mt-1">
            支持自然语言描述风格（如"温柔轻柔的声音，语速缓慢"）和音频标签（如"(磁性)内容"）。
          </p>
        </div>

        <div class="flex items-center justify-end gap-4 pt-4 border-t border-edge">
          <button
            @click="handleGenerate"
            :disabled="!canGenerate || submitting"
            class="px-8 py-3 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity disabled:opacity-50 flex items-center gap-2"
          >
            <svg v-if="submitting" class="animate-spin h-5 w-5" fill="none" viewBox="0 0 24 24">
              <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
              <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
            </svg>
            {{ submitting ? '提交中...' : '开始生成' }}
          </button>
        </div>
      </div>

      <div v-if="activeTaskId" class="space-y-6">
        <div class="bg-surface rounded-2xl border border-edge p-6">
          <div class="flex items-center justify-between mb-4">
            <div class="flex items-center gap-3">
              <div v-if="taskStatus === 'pending' || taskStatus === 'processing'" class="animate-spin rounded-full h-6 w-6 border-b-2 border-pink-500"></div>
              <svg v-else-if="taskStatus === 'completed'" class="w-6 h-6 text-green-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M9 12l2 2 4-4m6 2a9 9 0 11-18 0 9 9 0 0118 0z"/>
              </svg>
              <svg v-else class="w-6 h-6 text-red-400" fill="none" stroke="currentColor" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M12 8v4m0 4h.01M21 12a9 9 0 11-18 0 9 9 0 0118 0z"/>
              </svg>
              <span class="text-strong font-medium text-lg">{{ statusText }}</span>
            </div>
            <span v-if="taskStatus === 'pending' || taskStatus === 'processing'" class="text-muted text-sm">
              可以离开此页面，任务在后台继续执行 | 已用时: {{ formatDuration((now - taskStartTime) / 1000) }}
            </span>
            <span v-else-if="taskStatus === 'completed'" class="text-muted text-sm">
              用时: {{ formatDuration((now - taskStartTime) / 1000) }}
            </span>
          </div>

          <div v-if="taskStatus === 'pending' || taskStatus === 'processing'" class="space-y-3">
            <div class="flex justify-between text-sm text-muted">
              <span>进度: {{ taskProgress }} / {{ taskTotalChunks }} 段</span>
              <span>{{ taskPercent }}%</span>
            </div>
            <div class="w-full bg-surface2 rounded-full h-3">
              <div
                class="bg-gradient-to-r from-pink-500 to-purple-600 h-3 rounded-full transition-all duration-500"
                :style="{ width: taskPercent + '%' }"
              ></div>
            </div>
          </div>

          <div v-if="taskStatus === 'completed'" class="space-y-3">
            <div class="text-strong2">
              <p>章节: {{ taskTitle }}</p>
              <p>分段数: {{ taskTotalChunks }}</p>
              <p>专辑ID: {{ taskAlbumId }}</p>
            </div>
            <div class="flex gap-3 mt-4">
              <router-link
                :to="`/admin/albums/${taskAlbumId}/chapters`"
                class="px-6 py-2 bg-gradient-to-r from-pink-500 to-purple-600 text-strong font-medium rounded-xl hover:opacity-90 transition-opacity"
              >
                查看章节
              </router-link>
              <button
                @click="resetForm"
                class="px-6 py-2 bg-surface2 text-strong rounded-xl hover:bg-surface2 transition-colors"
              >
                继续制作
              </button>
            </div>
          </div>

          <div v-if="taskStatus === 'failed'" class="space-y-3">
            <p class="text-red-400">{{ taskError }}</p>
            <button
              @click="resetForm"
              class="px-6 py-2 bg-surface2 text-strong rounded-xl hover:bg-surface2 transition-colors"
            >
              重新制作
            </button>
          </div>
        </div>

      </div>

      <!-- 历史任务：始终可见，可点击查看详情 -->
      <div class="bg-surface/50 rounded-xl p-4 border border-edge/50 mt-6">
        <div class="flex items-center justify-between mb-3">
          <h3 class="text-muted text-sm font-medium">历史任务</h3>
          <button @click="loadRecentTasks" class="text-xs text-blue-400 hover:text-blue-300">刷新</button>
        </div>
        <div v-if="recentTasks.length === 0" class="text-muted text-sm">暂无</div>
        <div v-else class="space-y-1">
          <div
            v-for="t in recentTasks"
            :key="t.id"
            class="flex flex-wrap items-center justify-between gap-x-3 gap-y-1 text-sm py-1.5 px-2 rounded-lg hover:bg-surface2/50 cursor-pointer"
            :class="{ 'bg-surface2/60': selectedTaskId === t.id }"
            @click="viewTask(t)"
          >
            <div class="flex items-center gap-2 min-w-0 flex-1">
              <span class="text-strong2 truncate">{{ t.title }}</span>
              <span class="text-xs text-muted shrink-0">#{{ t.id }}</span>
            </div>
            <div class="flex items-center gap-3 shrink-0">
              <span class="text-xs text-muted">{{ formatTime(t.created_at) }}</span>
              <span v-if="t.status === 'completed'" class="text-xs text-green-500">{{ formatDuration(t.updated_at - t.created_at) }}</span>
              <span v-else-if="t.status === 'processing'" class="text-xs text-yellow-400">{{ formatDuration((now - t.created_at * 1000) / 1000) }} 进行中</span>
              <span :class="taskStatusClass(t.status)">{{ taskStatusText(t.status) }}</span>
            </div>
          </div>
        </div>

        <!-- 选中任务的详情 -->
        <div v-if="selectedTask" class="mt-3 p-3 bg-base rounded-lg border border-edge/50">
          <div class="flex items-center justify-between mb-1">
            <span class="text-sm text-strong font-medium">任务 #{{ selectedTask.id }}: {{ selectedTask.title }}</span>
            <span :class="taskStatusClass(selectedTask.status)">{{ taskStatusText(selectedTask.status) }}</span>
          </div>
          <div class="text-xs text-muted mb-2">
            创建: {{ formatTime(selectedTask.created_at) }}
            <template v-if="selectedTask.status === 'completed'"> | 用时: {{ formatDuration(selectedTask.updated_at - selectedTask.created_at) }}</template>
            <template v-else-if="selectedTask.status === 'processing'"> | 已用时: {{ formatDuration((now - selectedTask.created_at * 1000) / 1000) }}</template>
            <span class="ml-2">进度: {{ selectedTask.progress }}/{{ selectedTask.total_chunks }} 段</span>
            <span class="ml-2">模型: {{ selectedTask.model }}</span>
          </div>
          <div v-if="selectedTask.chapter_id" class="text-xs text-green-400 mb-1">
            ✅ 已生成章节 #{{ selectedTask.chapter_id }}
            <router-link v-if="selectedTask.album_id" :to="`/admin/albums/${selectedTask.album_id}/chapters`" class="text-blue-400 hover:text-blue-300 ml-1">查看章节</router-link>
          </div>
          <div v-if="selectedTask.error" class="text-xs text-red-400 mb-1 break-all">❌ {{ selectedTask.error }}</div>
          <div v-if="selectedTask.log" class="text-xs text-muted whitespace-pre-wrap max-h-48 overflow-y-auto bg-surface/60 rounded p-2 mt-1">{{ selectedTask.log }}</div>
        </div>
      </div>
    </div>
  </Layout>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted } from 'vue'
import Layout from '../components/Layout.vue'
import api from '../services/api'

const albums = ref([])
const submitting = ref(false)
const activeTaskId = ref(null)
const taskStatus = ref('')
const taskProgress = ref(0)
const taskTotalChunks = ref(0)
const taskTitle = ref('')
const taskAlbumId = ref(0)
const taskError = ref('')
const taskStartTime = ref(Date.now())
const recentTasks = ref([])
const ttsModels = ref([])
const selectedTask = ref(null)
const selectedTaskId = ref(null)
const now = ref(Date.now())
let clockTimer = null
let pollTimer = null

const showCookieInput = ref(false)
const doubaoCookie = ref('')
const savingCookie = ref(false)
const cookieSaveMsg = ref('')
const cookieSaveOk = ref(false)
const doubaoCookieStatus = ref({ has_cookie: false, cookie_preview: '' })
const testingCookie = ref(false)
const cookieTestResult = ref(null)

// ---- PDF 绘本自动讲读 ----
const pdfFile = ref(null)
const pdfLoading = ref(false)
const pdfProgress = ref(0)
const pdfError = ref('')
const pdfResult = ref(null)

// ---- MiMo API Key（页面内直接填写，与后台设置共用存储） ----
const mimoStatus = ref({
  api_key_set: false,
  api_key_preview: '',
  console_url: 'https://platform.xiaomimimo.com/#/console/api-keys'
})
const mimoKeyInput = ref('')
const mimoSaving = ref(false)
const mimoMsg = ref('')
const mimoMsgOk = ref(true)
const testingMimo = ref(false)

const showQRLogin = ref(false)
const qrPollError = ref('')
const qrRefreshCount = ref(0)
const browserQRAvailable = ref(false)
const qrMode = ref('api')          // 'api' = 纯 HTTP 扫码；'browser' = browser-login sidecar
const browserQRSession = ref('')
let browserQRTimer = null
const qrCodeImg = ref('')
const qrCodeUrl = ref('')
const qrSessionId = ref('')
const qrStatus = ref('') // pending, scanned, confirmed, expired
const qrLoading = ref(false)
const qrCountdown = ref(0)
let qrPollTimer = null
let qrCountdownTimer = null

const form = ref({
  title: '',
  text: '',
  albumMode: 'existing',
  albumId: '',
  newAlbumName: '',
  speed: 0.9,
  voice: 'zh_female_wenroutaozi_uranus_bigtts',
  model: 'doubao-tts',
  styleInstruction: ''
})

const currentModel = computed(() => {
  return ttsModels.value.find(m => m.id === form.value.model) || null
})

const currentVoices = computed(() => {
  if (!currentModel.value) return []
  return currentModel.value.voices || []
})

const isMimoModel = computed(() => form.value.model === 'mimo-tts' || form.value.model === 'mimo-voicedesign')

const stylePlaceholder = computed(() => {
  if (form.value.model === 'mimo-voicedesign') {
    return currentModel.value?.style_hint || '描述你想要的音色...'
  }
  if (form.value.model === 'mimo-tts') {
    return '如：用温柔轻柔的声音，语速缓慢\n或使用标签：(磁性)待合成内容'
  }
  return ''
})

const estimatedChunks = computed(() => {
  const len = form.value.text.length
  if (len === 0) return 0
  const model = currentModel.value
  if (model && !model.needs_segmentation && len <= (model.max_text_length || 5000)) {
    return 1
  }
  if (model && !model.needs_segmentation) {
    return Math.ceil(len / (model.max_text_length || 5000))
  }
  if (model && model.max_text_length) {
    if (len <= model.max_text_length) return 1
    // 预留 100 字给分段边界余量，且保证除数不小于 1
    return Math.ceil(len / Math.max(1, model.max_text_length - 100))
  }
  if (len <= 1400) return 1
  return Math.ceil(len / 1300)
})

const canGenerate = computed(() => {
  if (!form.value.title || !form.value.text) return false
  if (form.value.albumMode === 'existing' && !form.value.albumId) return false
  if (form.value.albumMode === 'new' && !form.value.newAlbumName) return false
  return true
})

const taskPercent = computed(() => {
  if (taskTotalChunks.value === 0) return 0
  return Math.round((taskProgress.value / taskTotalChunks.value) * 100)
})

const statusText = computed(() => {
  switch (taskStatus.value) {
    case 'pending': return '等待处理...'
    case 'processing': return `正在生成语音 (${taskProgress.value}/${taskTotalChunks.value})...`
    case 'completed': return '生成完成！'
    case 'failed': return '生成失败'
    default: return ''
  }
})

const taskStatusText = (status) => {
  switch (status) {
    case 'pending': return '等待中'
    case 'processing': return '处理中'
    case 'completed': return '已完成'
    case 'failed': return '失败'
    default: return status
  }
}

const taskStatusClass = (status) => {
  switch (status) {
    case 'completed': return 'text-green-400'
    case 'failed': return 'text-red-400'
    case 'processing': return 'text-yellow-400'
    default: return 'text-muted'
  }
}

const onModelChange = () => {
  const voices = currentVoices.value
  if (voices.length > 0) {
    form.value.voice = voices[0].id
  } else {
    form.value.voice = ''
  }
  form.value.speed = 0.9
  form.value.styleInstruction = ''
  if (form.value.model === 'doubao-tts') {
    loadDoubaoCookieStatus()
  }
  if (isMimoModel.value) {
    loadMimoStatus()
  }
}

const loadDoubaoCookieStatus = async () => {
  try {
    const res = await api.getDoubaoCookie()
    doubaoCookieStatus.value = res.data
  } catch (err) {
    console.error('Failed to load doubao cookie status:', err)
  }
}

const saveDoubaoCookie = async () => {
  if (!doubaoCookie.value.trim()) return
  savingCookie.value = true
  cookieSaveMsg.value = ''
  try {
    await api.updateDoubaoCookie(doubaoCookie.value.trim())
    cookieSaveOk.value = true
    cookieSaveMsg.value = 'Cookie 保存成功'
    doubaoCookie.value = ''
    showCookieInput.value = false
    loadDoubaoCookieStatus()
    cookieTestResult.value = null
  } catch (err) {
    cookieSaveOk.value = false
    cookieSaveMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    savingCookie.value = false
    setTimeout(() => { cookieSaveMsg.value = '' }, 3000)
  }
}

const testDoubaoCookie = async () => {
  testingCookie.value = true
  cookieTestResult.value = null
  try {
    const res = await api.testDoubaoCookie()
    cookieTestResult.value = res.data
  } catch (err) {
    cookieTestResult.value = { valid: false, error: err.response?.data?.error || '测试失败' }
  } finally {
    testingCookie.value = false
  }
}

// ---- MiMo Key ----
const loadMimoStatus = async () => {
  try {
    const res = await api.getMimoKey()
    mimoStatus.value = res.data || mimoStatus.value
  } catch (err) {
    console.error('Failed to load MiMo key status:', err)
  }
}

const saveMimoKey = async () => {
  const key = mimoKeyInput.value.trim()
  if (!key) return
  mimoSaving.value = true
  mimoMsg.value = ''
  try {
    const res = await api.updateMimoKey(key)
    mimoStatus.value = res.data || mimoStatus.value
    mimoKeyInput.value = ''
    mimoMsgOk.value = true
    mimoMsg.value = 'API Key 已保存，可以开始生成了'
  } catch (err) {
    mimoMsgOk.value = false
    mimoMsg.value = err.response?.data?.error || '保存失败'
  } finally {
    mimoSaving.value = false
    setTimeout(() => { mimoMsg.value = '' }, 5000)
  }
}

const testMimoKey = async () => {
  testingMimo.value = true
  mimoMsg.value = ''
  try {
    const res = await api.testMimoKey()
    mimoMsgOk.value = !!res.data.valid
    mimoMsg.value = res.data.valid ? 'Key 有效，接口可访问' : (res.data.error || '验证失败')
  } catch (err) {
    mimoMsgOk.value = false
    mimoMsg.value = err.response?.data?.error || err.message
  } finally {
    testingMimo.value = false
    setTimeout(() => { mimoMsg.value = '' }, 6000)
  }
}

// ---- PDF 绘本 ----
const onPDFPick = (event) => {
  const file = event.target.files?.[0]
  pdfFile.value = file && file.type === 'application/pdf' || (file && /\.pdf$/i.test(file.name)) ? file : null
  if (file && !pdfFile.value) {
    pdfError.value = '只支持 PDF 文件'
  } else {
    pdfError.value = ''
  }
  pdfResult.value = null
  pdfProgress.value = 0
}

const parsePDF = async () => {
  if (!pdfFile.value || pdfLoading.value) return
  pdfLoading.value = true
  pdfError.value = ''
  pdfResult.value = null
  pdfProgress.value = 0
  try {
    const formData = new FormData()
    formData.append('file', pdfFile.value)
    const res = await api.generateStoryFromPDF(formData, (e) => {
      if (e.total) {
        // 上传进度只占前 30%，其余时间在等大模型
        pdfProgress.value = Math.min(30, Math.round((e.loaded / e.total) * 30))
      }
    })
    pdfProgress.value = 100
    const data = res.data || {}
    if (!data.text) throw new Error('模型没有返回内容')
    form.value.text = data.text
    if (!form.value.title.trim() && data.title) {
      form.value.title = data.title
    }
    pdfResult.value = data
  } catch (err) {
    pdfError.value = err.response?.data?.error || err.message || '生成失败'
    pdfProgress.value = 0
  } finally {
    pdfLoading.value = false
  }
}

const startBrowserQR = async () => {
  qrLoading.value = true
  qrMode.value = 'browser'
  qrStatus.value = ''
  qrPollError.value = ''
  qrRefreshCount.value = 0
  qrCodeImg.value = ''
  qrSessionId.value = ''
  browserQRSession.value = ''
  try {
    const res = await api.startBrowserQR()
    const d = res.data
    browserQRSession.value = d.session
    qrCodeImg.value = d.qr_code_img
    qrStatus.value = d.status || 'pending'
    qrCountdown.value = 120
    showQRLogin.value = true
    startBrowserQRPolling()
    startQRCountdown()
  } catch (err) {
    alert('启动浏览器扫码失败: ' + (err.response?.data?.error || err.message))
  } finally {
    qrLoading.value = false
  }
}

const stopBrowserQRPolling = () => {
  if (browserQRTimer) {
    clearInterval(browserQRTimer)
    browserQRTimer = null
  }
}

const startBrowserQRPolling = () => {
  stopBrowserQRPolling()
  browserQRTimer = setInterval(async () => {
    if (!browserQRSession.value) return
    try {
      const res = await api.checkBrowserQR(browserQRSession.value)
      const d = res.data
      qrStatus.value = d.status || 'pending'
      if (d.qr_code_img) qrCodeImg.value = d.qr_code_img
      if (d.status === 'confirmed') {
        stopBrowserQRPolling()
        stopQRCountdown()
        showQRLogin.value = false
        doubaoCookieStatus.value.has_cookie = true
        doubaoCookieStatus.value.cookie_preview = '通过浏览器扫码获取'
        cookieTestResult.value = null
        loadDoubaoCookieStatus()
      } else if (d.status === 'error') {
        stopBrowserQRPolling()
        stopQRCountdown()
        qrPollError.value = d.error || '浏览器扫码失败'
      }
    } catch (err) {
      if (err.code === 'ECONNABORTED') {
        qrPollError.value = '轮询超时，正在重试…'
      } else {
        qrPollError.value = err.response?.data?.error || err.message || '浏览器扫码轮询失败'
      }
    }
  }, 3000)
}

const startQRLogin = async () => {
  qrLoading.value = true
  qrMode.value = 'api'
  qrStatus.value = ''
  qrPollError.value = ''
  qrRefreshCount.value = 0
  qrCodeImg.value = ''
  qrCodeUrl.value = ''
  qrSessionId.value = ''
  try {
    const res = await api.getQRCode()
    const data = res.data.data
    qrSessionId.value = data.session_id
    qrCodeImg.value = data.qr_code_img
    qrCodeUrl.value = data.qr_code_url
    qrStatus.value = 'pending'
    qrCountdown.value = data.expires_in || 60
    showQRLogin.value = true
    startQRPolling()
    startQRCountdown()
  } catch (err) {
    alert('获取二维码失败: ' + (err.response?.data?.error || err.message))
  } finally {
    qrLoading.value = false
  }
}

const startQRPolling = () => {
  stopQRPolling()
  qrPollTimer = setInterval(async () => {
    if (!qrSessionId.value) return
    try {
      const res = await api.checkQRStatus(qrSessionId.value)
      const { status, data } = res.data
      if (status === 'refreshed' && data && data.session_id) {
        // 码过期后后端已自动换新码：无感替换图片并重启倒计时
        qrSessionId.value = data.session_id
        qrCodeImg.value = data.qr_code_img
        qrCodeUrl.value = data.qr_code_url
        qrCountdown.value = data.expires_in || 60
        qrRefreshCount.value += 1
        qrPollError.value = ''
        qrStatus.value = 'pending'
        startQRCountdown()
        return
      }
      qrStatus.value = status
      if (status === 'confirmed') {
        stopQRPolling()
        stopQRCountdown()
        showQRLogin.value = false
        doubaoCookieStatus.value.has_cookie = true
        doubaoCookieStatus.value.cookie_preview = '通过扫码获取'
        cookieTestResult.value = null
        loadDoubaoCookieStatus()
      } else if (status === 'expired') {
        stopQRPolling()
        stopQRCountdown()
      }
    } catch (err) {
      console.error('QR status check failed:', err)
      qrPollError.value = err.response?.data?.error || err.message || '轮询失败'
    }
  }, 5000)
}

const stopQRPolling = () => {
  if (qrPollTimer) {
    clearInterval(qrPollTimer)
    qrPollTimer = null
  }
}

const startQRCountdown = () => {
  stopQRCountdown()
  qrCountdownTimer = setInterval(() => {
    qrCountdown.value--
    if (qrCountdown.value <= 0) {
      // 码的有效期到了，但手机端确认常常晚到；继续轮询，由服务端宽限期决定 expired
      qrCountdown.value = 0
      stopQRCountdown()
    }
  }, 1000)
}

const stopQRCountdown = () => {
  if (qrCountdownTimer) {
    clearInterval(qrCountdownTimer)
    qrCountdownTimer = null
  }
}

const cancelQRLogin = () => {
  stopQRPolling()
  stopBrowserQRPolling()
  stopQRCountdown()
  if (qrMode.value === 'browser') {
    api.cancelBrowserQR().catch(() => {})
    browserQRSession.value = ''
  }
  showQRLogin.value = false
  qrStatus.value = ''
  qrSessionId.value = ''
}

const loadAlbums = async () => {
  try {
    const response = await api.getAlbums()
    albums.value = response.data
  } catch (err) {
    console.error('Failed to load albums:', err)
  }
}

const loadRecentTasks = async () => {
  try {
    const response = await api.listTTSTasks()
    recentTasks.value = response.data
  } catch (err) {
    console.error('Failed to load tasks:', err)
  }
}

const viewTask = async (t) => {
  selectedTaskId.value = t.id
  try {
    const res = await api.getTTSTask(t.id)
    selectedTask.value = res.data
  } catch (err) {
    selectedTask.value = t
  }
}

const formatTime = (ts) => {
  if (!ts) return ''
  const d = new Date(ts * 1000)
  const pad = (n) => String(n).padStart(2, '0')
  return d.getMonth() + 1 + '-' + pad(d.getDate()) + ' ' + pad(d.getHours()) + ':' + pad(d.getMinutes())
}

const formatDuration = (sec) => {
  if (!sec || sec < 0) return ''
  sec = Math.floor(sec)
  if (sec < 60) return sec + '秒'
  const m = Math.floor(sec / 60)
  const s = sec % 60
  return m + '分' + (s ? s + '秒' : '')
}

const loadTTSModels = async () => {
  try {
    const response = await api.getTTSModels()
    ttsModels.value = response.data
    if (ttsModels.value.length > 0 && !ttsModels.value.find(m => m.id === form.value.model)) {
      form.value.model = ttsModels.value[0].id
      onModelChange()
    }
  } catch (err) {
    console.error('Failed to load TTS models:', err)
    // 后端 /tts/models 拿不到时的兜底列表：本地 TTS 引擎已下线，只列线上可用的引擎
    ttsModels.value = [
      {
        id: 'doubao-tts',
        name: '豆包 TTS（直连）',
        voices: [
          { id: 'zh_female_wenroutaozi_uranus_bigtts', name: '温柔桃子（升级版）' },
          { id: 'zh_male_nuanxinshizhe_mars_bigtts', name: '磁性俊宇（升级版）' },
          { id: 'zh_female_xiaohe_conversation_wvae_bigtts', name: '阳光甜妹（升级版）' }
        ],
        supports_style: false,
        supports_speed: true,
        max_text_length: 800,
        needs_segmentation: true
      },
      {
        id: 'mimo-tts',
        name: 'MiMo TTS 2.5（预置音色）',
        voices: [
          { id: '冰糖', name: '冰糖（中文女）' },
          { id: '苏打', name: '苏打（中文男）' }
        ],
        supports_style: true,
        supports_speed: false,
        max_text_length: 5000,
        needs_segmentation: false
      }
    ]
  }
}

const pollTask = async () => {
  if (!activeTaskId.value) return
  try {
    const response = await api.getTTSTask(activeTaskId.value)
    const task = response.data
    taskStatus.value = task.status
    taskProgress.value = task.progress
    taskTotalChunks.value = task.total_chunks
    taskTitle.value = task.title
    taskAlbumId.value = task.album_id
    taskError.value = task.error
    if (task.created_at) taskStartTime.value = task.created_at * 1000

    if (task.status === 'completed' || task.status === 'failed') {
      stopPolling()
      loadRecentTasks()
    }
  } catch (err) {
    console.error('Failed to poll task:', err)
  }
}

const startPolling = () => {
  stopPolling()
  pollTask()
  pollTimer = setInterval(pollTask, 2000)
}

const stopPolling = () => {
  if (pollTimer) {
    clearInterval(pollTimer)
    pollTimer = null
  }
}

const handleGenerate = async () => {
  if (!canGenerate.value) return

  submitting.value = true
  try {
    const payload = {
      title: form.value.title,
      text: form.value.text,
      speed: form.value.speed,
      voice: form.value.voice,
      model: form.value.model,
      style_instruction: form.value.styleInstruction
    }

    if (form.value.albumMode === 'existing') {
      payload.album_id = parseInt(form.value.albumId)
    } else if (form.value.albumMode === 'new') {
      payload.new_album = form.value.newAlbumName
    }

    const response = await api.generateTTS(payload)
    activeTaskId.value = response.data.task_id
    taskStatus.value = 'pending'
    taskProgress.value = 0
    taskTotalChunks.value = 0
    startPolling()
  } catch (err) {
    console.error('Failed to create TTS task:', err)
    alert('创建任务失败: ' + (err.response?.data?.error || err.message))
  } finally {
    submitting.value = false
  }
}

const resetForm = () => {
  stopPolling()
  activeTaskId.value = null
  taskStatus.value = ''
  taskProgress.value = 0
  taskTotalChunks.value = 0
  taskTitle.value = ''
  taskAlbumId.value = 0
  taskError.value = ''
  form.value.title = ''
  form.value.text = ''
  form.value.styleInstruction = ''
  loadRecentTasks()
}

onMounted(() => {
  loadAlbums()
  loadRecentTasks()
  loadTTSModels()
  loadDoubaoCookieStatus()
  loadMimoStatus()
  api.browserQREnabled()
    .then(res => { browserQRAvailable.value = !!(res.data && res.data.enabled) })
    .catch(() => { browserQRAvailable.value = false })
  clockTimer = setInterval(() => { now.value = Date.now() }, 5000)
})

onUnmounted(() => {
  stopPolling()
  stopQRPolling()
  stopBrowserQRPolling()
  stopQRCountdown()
  if (clockTimer) clearInterval(clockTimer)
})
</script>
