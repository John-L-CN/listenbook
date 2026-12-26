<template>
  <Layout>
    <div class="max-w-4xl mx-auto px-4 sm:px-6 lg:px-8 py-6 sm:py-10">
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
          <h1 class="text-2xl sm:text-3xl font-semibold tracking-[-0.025em] text-strong">TTS 有声书制作</h1>
          <p class="text-xs sm:text-sm text-muted mt-0.5">输入文本或上传绘本 PDF，自动合成高质量语音并发布到专辑</p>
        </div>
      </div>

      <!-- 主制作表单 -->
      <div v-if="!activeTaskId" class="apple-card p-5 sm:p-7 space-y-6">
        <div class="grid grid-cols-1 md:grid-cols-2 gap-4 sm:gap-5">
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
            <label class="block text-xs font-medium text-strong2 mb-1.5">目标专辑 *</label>
            <div class="flex flex-col sm:flex-row gap-2.5">
              <select
                v-model="form.albumMode"
                class="apple-input sm:w-40 shrink-0"
              >
                <option value="existing">已有专辑</option>
                <option value="new">新建专辑</option>
                <option value="auto">自动创建</option>
              </select>
              <div class="flex-1 min-w-0">
                <select
                  v-if="form.albumMode === 'existing'"
                  v-model="form.albumId"
                  class="apple-input"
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
                  class="apple-input"
                  placeholder="新专辑名称"
                />
                <div
                  v-else
                  class="apple-input text-muted truncate"
                >
                  以章节标题自动创建专辑
                </div>
              </div>
            </div>
          </div>
        </div>

        <!-- 绘本 PDF 自动讲读 -->
        <div class="bg-surface2/65 rounded-[16px] border border-edge/45 p-4 sm:p-5 space-y-3">
          <div>
            <label class="block text-sm font-semibold text-strong">绘本 PDF 智能讲读</label>
            <p class="text-muted text-xs mt-1 leading-relaxed">
              上传并收到任务编号后即可关闭页面，后台会自动生成讲读稿和语音。标题留空时使用文件名。渠道与提示词可在
              <router-link to="/admin/settings" class="text-accent hover:opacity-80 underline underline-offset-2">系统设置</router-link>
              中配置。
            </p>
          </div>

          <div class="flex flex-col sm:flex-row sm:items-center gap-3">
            <input
              type="file"
              accept="application/pdf,.pdf"
              :disabled="pdfLoading || submitting"
              @change="onPDFPick"
              class="block w-full sm:flex-1 min-w-0 text-xs sm:text-sm text-muted file:mr-3 file:px-4 file:py-2 file:rounded-full file:border-0 file:bg-surface file:text-strong file:text-xs file:font-medium file:shadow-sm hover:file:bg-surface3/60 file:cursor-pointer"
            />
            <button
              @click="parsePDF"
              :disabled="!pdfFile || pdfLoading || submitting"
              class="apple-btn-primary shrink-0"
            >
              {{ pdfLoading ? '上传中…' : '上传 PDF 并生成语音' }}
            </button>
          </div>

          <div v-if="pdfFile" class="text-xs text-muted truncate">
            已选择：{{ pdfFile.name }}（{{ (pdfFile.size / 1024 / 1024).toFixed(1) }} MB）
          </div>

          <div v-if="pdfLoading" class="space-y-1.5">
            <div class="w-full bg-surface rounded-full h-1.5 overflow-hidden">
              <div class="bg-accent h-1.5 rounded-full transition-all duration-300" :style="{ width: pdfProgress + '%' }"></div>
            </div>
            <p class="text-xs text-muted">上传进度 {{ pdfProgress }}%，请等任务创建成功后再关闭页面。</p>
          </div>

          <div v-if="pdfError" class="text-xs text-danger break-all">{{ pdfError }}</div>
        </div>

        <!-- 故事文本 -->
        <div>
          <label class="block text-xs font-medium text-strong2 mb-1.5">手动输入故事文本（可选）</label>
          <textarea
            v-model="form.text"
            rows="11"
            class="apple-input resize-y text-sm sm:text-[15px] leading-relaxed"
            placeholder="请输入要转换为语音的故事内容…"
          ></textarea>
          <div class="flex flex-wrap justify-between gap-2 mt-2 text-xs text-muted tabular-nums">
            <span>{{ form.text.length }} 字符</span>
            <span v-if="form.text.length > 0">
              预计分段：{{ estimatedChunks }} 段
              <span
                v-if="currentModel && !currentModel.needs_segmentation && form.text.length <= (currentModel.max_text_length || 5000)"
                class="text-success font-medium ml-1"
              >
                （支持长文本，无需分段）
              </span>
            </span>
          </div>
        </div>

        <!-- 语音引擎参数 -->
        <div class="grid grid-cols-1 sm:grid-cols-2 gap-4 sm:gap-5">
          <div>
            <label class="block text-xs font-medium text-strong2 mb-1.5">TTS 模型</label>
            <select
              v-model="form.model"
              @change="onModelChange"
              class="apple-input"
            >
              <option v-for="m in ttsModels" :key="m.id" :value="m.id">{{ m.name }}</option>
            </select>
          </div>

          <div v-if="currentVoices.length > 0">
            <label class="block text-xs font-medium text-strong2 mb-1.5">发音音色</label>
            <select v-model="form.voice" class="apple-input">
              <option v-for="v in currentVoices" :key="v.id" :value="v.id">{{ v.name }}</option>
            </select>
          </div>

          <div v-if="currentModel && currentModel.supports_speed" class="sm:col-span-2">
            <div class="flex items-center justify-between mb-1.5">
              <label class="block text-xs font-medium text-strong2">朗读语速</label>
              <span class="text-xs font-semibold text-strong tabular-nums">{{ form.speed }}x</span>
            </div>
            <input
              v-model.number="form.speed"
              type="range"
              min="0.5"
              max="2.0"
              step="0.1"
              class="apple-slider w-full"
            />
          </div>
        </div>

        <!-- MiMo API Key 面板 -->
        <div v-if="isMimoModel" class="bg-surface2/65 rounded-[16px] border border-edge/45 p-4 sm:p-5 space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <label class="text-sm font-semibold text-strong">MiMo API Key</label>
            <div class="flex flex-wrap items-center gap-2 text-xs">
              <span class="inline-flex items-center gap-1.5 font-medium" :class="mimoStatus.api_key_set ? 'text-success' : 'text-danger'">
                <span class="w-1.5 h-1.5 rounded-full" :class="mimoStatus.api_key_set ? 'bg-success' : 'bg-danger'"></span>
                {{ mimoStatus.api_key_set ? '已配置' : '未配置' }}
              </span>
              <span v-if="mimoStatus.api_key_set" class="text-muted font-mono break-all">{{ mimoStatus.api_key_preview }}</span>
              <button
                @click="testMimoKey"
                :disabled="testingMimo || !mimoStatus.api_key_set"
                class="text-accent hover:opacity-80 font-medium disabled:opacity-45"
              >
                {{ testingMimo ? '验证中…' : '验证' }}
              </button>
            </div>
          </div>

          <div class="flex flex-col sm:flex-row gap-2.5">
            <input
              v-model="mimoKeyInput"
              type="password"
              autocomplete="off"
              class="apple-input font-mono text-sm flex-1 min-w-0"
              :placeholder="mimoStatus.api_key_set ? '输入新 Key 可覆盖' : '粘贴 API Key（sk-... 或 tp-...）'"
            />
            <button
              @click="saveMimoKey"
              :disabled="!mimoKeyInput.trim() || mimoSaving"
              class="apple-btn-primary shrink-0"
            >
              {{ mimoSaving ? '保存中…' : '保存 Key' }}
            </button>
          </div>

          <p class="text-xs text-muted leading-relaxed">
            还没有 Key？
            <a :href="mimoStatus.console_url" target="_blank" rel="noopener noreferrer" class="text-accent hover:opacity-80 underline underline-offset-2">
              去 MiMo 开放平台生成 API Key ↗
            </a>
            （保存后立即生效，也可在「系统设置」中统一管理）
          </p>
          <p v-if="mimoMsg" :class="mimoMsgOk ? 'text-success text-xs font-medium' : 'text-danger text-xs font-medium'">{{ mimoMsg }}</p>
        </div>

        <!-- 豆包 Cookie 面板 -->
        <div v-if="form.model === 'doubao-tts'" class="bg-surface2/65 rounded-[16px] border border-edge/45 p-4 sm:p-5 space-y-3">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-2">
              <label class="text-sm font-semibold text-strong">豆包 Cookie</label>
              <span
                class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[11px] font-medium"
                :class="doubaoCookieStatus.has_cookie ? 'bg-success/12 text-success' : 'bg-danger/12 text-danger'"
              >
                {{ doubaoCookieStatus.has_cookie ? '已设置' : '未设置' }}
              </span>
            </div>

            <div class="flex flex-wrap items-center gap-1.5 sm:gap-2">
              <button
                @click="testDoubaoCookie"
                :disabled="testingCookie || !doubaoCookieStatus.has_cookie"
                class="apple-btn-secondary !px-3 !py-1 !text-xs"
              >
                {{ testingCookie ? '验证中…' : '验证' }}
              </button>
              <button
                @click="startQRLogin"
                :disabled="qrLoading"
                class="apple-btn-secondary !px-3 !py-1 !text-xs"
              >
                {{ qrLoading ? '获取中…' : '扫码获取' }}
              </button>
              <button
                v-if="browserQRAvailable"
                @click="startBrowserQR"
                :disabled="qrLoading"
                class="apple-btn-secondary !px-3 !py-1 !text-xs"
                title="用服务器上的真实浏览器完成扫码登录，可绕过豆包对纯 HTTP 客户端的 2046 风控"
              >
                {{ qrLoading ? '启动中…' : '浏览器扫码' }}
              </button>
              <button
                @click="showCookieInput = !showCookieInput"
                class="apple-btn-secondary !px-3 !py-1 !text-xs"
              >
                {{ showCookieInput ? '收起' : '手动设置' }}
              </button>
            </div>
          </div>

          <div v-if="doubaoCookieStatus.cookie_preview" class="text-xs text-muted font-mono truncate">
            当前：{{ doubaoCookieStatus.cookie_preview }}
          </div>

          <div v-if="cookieTestResult" class="text-xs font-medium">
            <span v-if="cookieTestResult.valid" class="text-success">Cookie 有效，连接正常</span>
            <span v-else class="text-danger break-all">{{ cookieTestResult.error }}</span>
          </div>

          <!-- 扫码登录框 -->
          <div v-if="showQRLogin" class="mt-2 p-4 sm:p-5 bg-surface rounded-[14px] border border-edge/50 text-center space-y-3">
            <p class="text-sm font-medium text-strong">使用抖音 / 豆包 App 扫描二维码登录</p>
            <div v-if="qrStatus === 'pending' || qrStatus === 'scanned'" class="inline-block p-2.5 bg-white rounded-xl shadow-sm border border-black/10">
              <img v-if="qrCodeImg" :src="qrCodeImg" alt="QR Code" class="w-44 h-44 sm:w-48 sm:h-48" />
              <div v-else class="w-44 h-44 sm:w-48 sm:h-48 flex items-center justify-center text-xs text-neutral-500">
                二维码加载中…
              </div>
            </div>
            <div v-if="qrMode === 'api' && qrRefreshCount > 0 && (qrStatus === 'pending' || qrStatus === 'scanned')" class="text-warning text-xs">
              二维码已自动刷新 {{ qrRefreshCount }} 次，请扫描最新二维码
            </div>
            <div v-if="qrPollError" class="text-danger text-xs break-all">
              轮询异常：{{ qrPollError }}
            </div>
            <div v-if="qrStatus === 'scanned'" class="text-warning text-sm font-medium">已扫码，请在手机上确认登录</div>
            <div v-if="qrStatus === 'confirmed'" class="text-success text-sm font-medium">登录成功，Cookie 已自动保存</div>
            <div v-if="qrStatus === 'expired'" class="text-danger text-sm font-medium">二维码已过期，请重新获取</div>

            <div class="text-xs text-muted tabular-nums">
              <span v-if="qrCountdown > 0 && (qrStatus === 'pending' || qrStatus === 'scanned')">
                剩余时间：{{ Math.floor(qrCountdown / 60) }}:{{ String(qrCountdown % 60).padStart(2, '0') }}
              </span>
              <span v-else-if="qrStatus === 'pending' || qrStatus === 'scanned'">
                二维码已到期，仍在等待手机确认…
              </span>
            </div>

            <div class="flex justify-center gap-2.5 pt-1">
              <button
                v-if="qrStatus === 'expired' || qrCountdown <= 0"
                @click="startQRLogin"
                class="apple-btn-primary !px-4 !py-1.5 !text-xs"
              >
                重新获取
              </button>
              <button
                @click="cancelQRLogin"
                class="apple-btn-secondary !px-4 !py-1.5 !text-xs"
              >
                {{ qrStatus === 'confirmed' ? '关闭' : '取消' }}
              </button>
            </div>
          </div>

          <!-- 手动粘贴 Cookie -->
          <div v-if="showCookieInput && !showQRLogin" class="space-y-3 pt-1">
            <textarea
              v-model="doubaoCookie"
              rows="3"
              class="apple-input font-mono text-xs sm:text-sm resize-y"
              placeholder="从浏览器登录 www.doubao.com 后，复制 Cookie 粘贴到这里…"
            ></textarea>
            <div class="flex flex-wrap items-center gap-3">
              <button
                @click="saveDoubaoCookie"
                :disabled="!doubaoCookie.trim() || savingCookie"
                class="apple-btn-primary !px-4 !py-1.5 !text-xs"
              >
                {{ savingCookie ? '保存中…' : '保存 Cookie' }}
              </button>
              <span v-if="cookieSaveMsg" :class="cookieSaveOk ? 'text-success' : 'text-danger'" class="text-xs font-medium">
                {{ cookieSaveMsg }}
              </span>
            </div>
            <p class="text-xs text-muted leading-relaxed">
              获取方法：浏览器打开 www.doubao.com 并登录 → F12 开发者工具 → Network → 刷新页面 → 点击任意请求 → Headers → 复制完整 Cookie 值
            </p>
          </div>
        </div>

        <!-- 风格指令 / 音色描述 -->
        <div v-if="currentModel && currentModel.supports_style">
          <label class="block text-xs font-medium text-strong2 mb-1.5">
            {{ form.model === 'mimo-voicedesign' ? '音色描述' : '风格指令' }}
            <span class="text-muted font-normal">（可选）</span>
          </label>
          <textarea
            v-model="form.styleInstruction"
            rows="3"
            class="apple-input resize-y text-sm"
            :placeholder="stylePlaceholder"
          ></textarea>
          <p v-if="form.model === 'mimo-voicedesign'" class="text-muted text-xs mt-1.5">
            描述越具体，生成的音色越贴近预期，可包含性别年龄、音色质感、情绪语气、语速节奏等维度。
          </p>
          <p v-else-if="form.model === 'mimo-tts'" class="text-muted text-xs mt-1.5">
            支持自然语言描述风格（如“温柔轻柔的声音，语速缓慢”）和音频标签（如“(磁性)内容”）。
          </p>
        </div>

        <!-- 提交按钮 -->
        <div class="flex items-center justify-end pt-4 border-t border-edge/45">
          <button
            @click="handleGenerate"
            :disabled="!canGenerate || submitting || pdfLoading"
            class="apple-btn-ink !px-7 !py-3 !text-[15px] w-full sm:w-auto"
          >
            <svg v-if="submitting" class="animate-spin h-4 w-4" fill="none" viewBox="0 0 24 24">
              <circle class="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" stroke-width="4"></circle>
              <path class="opacity-75" fill="currentColor" d="M4 12a8 8 0 018-8V0C5.373 0 0 5.373 0 12h4zm2 5.291A7.962 7.962 0 014 12H0c0 3.042 1.135 5.824 3 7.938l3-2.647z"></path>
            </svg>
            {{ submitting ? '提交中…' : '用手动文本生成语音' }}
          </button>
        </div>
      </div>

      <!-- 进行中 / 已完成任务视图 -->
      <div v-if="activeTaskId" class="apple-card p-5 sm:p-7 space-y-5">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <div class="flex items-center gap-3">
            <div v-if="taskStatus === 'pending' || taskStatus === 'processing'" class="animate-spin rounded-full h-5 w-5 border-2 border-edge border-t-accent"></div>
            <div v-else-if="taskStatus === 'completed'" class="w-6 h-6 rounded-full bg-success/15 text-success flex items-center justify-center">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.4" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M5 13l4 4L19 7"/>
              </svg>
            </div>
            <div v-else class="w-6 h-6 rounded-full bg-danger/15 text-danger flex items-center justify-center">
              <svg class="w-4 h-4" fill="none" stroke="currentColor" stroke-width="2.4" viewBox="0 0 24 24">
                <path stroke-linecap="round" stroke-linejoin="round" d="M6 18L18 6M6 6l12 12"/>
              </svg>
            </div>
            <span class="text-strong font-semibold text-base sm:text-lg">{{ statusText }}</span>
          </div>

          <span v-if="taskStatus === 'pending' || taskStatus === 'processing'" class="text-muted text-xs sm:text-sm tabular-nums">
            可离开此页，后台继续执行 · 已用时 {{ formatDuration((now - taskStartTime) / 1000) }}
          </span>
          <span v-else-if="taskStatus === 'completed'" class="text-muted text-xs sm:text-sm tabular-nums">
            总用时 {{ formatDuration((now - taskStartTime) / 1000) }}
          </span>
        </div>

        <p v-if="taskWasPDF && ['pending', 'processing'].includes(taskStatus)" class="text-sm text-muted">
          任务 #{{ activeTaskId }} 已提交，可关闭页面，稍后在最近任务中查看。
        </p>
        <div v-if="taskTotalChunks && (taskStatus === 'pending' || taskStatus === 'processing')" class="space-y-2">
          <div class="flex justify-between text-xs text-muted tabular-nums">
            <span>进度：{{ taskProgress }} / {{ taskTotalChunks }} 段</span>
            <span>{{ taskPercent }}%</span>
          </div>
          <div class="w-full bg-surface2 rounded-full h-2 overflow-hidden">
            <div
              class="bg-accent h-2 rounded-full transition-all duration-500"
              :style="{ width: taskPercent + '%' }"
            ></div>
          </div>
        </div>

        <div v-if="taskStatus === 'completed'" class="space-y-4">
          <div class="text-sm text-strong2 space-y-1 bg-surface2/60 rounded-[14px] p-4 border border-edge/40">
            <p><span class="text-muted">章节：</span>{{ taskTitle }}</p>
            <p class="tabular-nums"><span class="text-muted">分段数：</span>{{ taskTotalChunks }}</p>
            <p class="tabular-nums"><span class="text-muted">专辑 ID：</span>{{ taskAlbumId }}</p>
          </div>
          <div class="flex flex-wrap gap-2.5">
            <router-link :to="`/admin/albums/${taskAlbumId}/chapters`" class="apple-btn-primary">
              查看章节
            </router-link>
            <button @click="resetForm" class="apple-btn-secondary">
              继续制作
            </button>
          </div>
        </div>

        <div v-if="taskStatus === 'failed'" class="space-y-3">
          <p class="text-danger text-sm break-all">{{ taskError }}</p>
          <button @click="resetForm" class="apple-btn-secondary">
            重新制作
          </button>
        </div>
      </div>

      <!-- 历史任务 -->
      <section class="apple-card overflow-hidden mt-6">
        <div class="px-4 sm:px-6 py-4 border-b border-edge/45 flex items-center justify-between gap-2">
          <h3 class="text-sm sm:text-base font-semibold text-strong">历史任务</h3>
          <button @click="loadRecentTasks" class="text-xs font-medium text-accent hover:opacity-80">刷新</button>
        </div>

        <div v-if="recentTasks.length === 0" class="py-8 text-center text-muted text-sm">
          暂无生成记录
        </div>

        <div v-else class="divide-y divide-edge/40">
          <div
            v-for="t in recentTasks"
            :key="t.id"
            class="flex flex-col sm:flex-row sm:items-center justify-between gap-1.5 sm:gap-3 px-4 sm:px-6 py-3 hover:bg-nav-hover cursor-pointer transition-colors"
            :class="{ 'bg-accent/[0.06]': selectedTaskId === t.id }"
            @click="viewTask(t)"
          >
            <div class="flex items-center gap-2 min-w-0 flex-1">
              <span class="text-sm font-medium text-strong truncate">{{ t.title }}</span>
              <span class="text-xs text-muted tabular-nums shrink-0">#{{ t.id }}</span>
            </div>
            <div class="flex flex-wrap items-center gap-2.5 shrink-0 tabular-nums">
              <span class="text-xs text-muted">{{ formatTime(t.created_at) }}</span>
              <span v-if="t.status === 'completed'" class="text-xs text-success">
                {{ formatDuration(t.updated_at - t.created_at) }}
              </span>
              <span v-else-if="t.status === 'processing'" class="text-xs text-accent">
                {{ formatDuration((now - t.created_at * 1000) / 1000) }} 进行中
              </span>
              <span :class="taskStatusClass(t.status)">{{ t.status === 'processing' && !t.total_chunks ? '解析 PDF' : taskStatusText(t.status) }}</span>
            </div>
          </div>
        </div>

        <!-- 选中任务详情 -->
        <div v-if="selectedTask" class="p-4 sm:p-6 bg-surface2/55 border-t border-edge/45 space-y-2">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span class="text-sm text-strong font-semibold break-words">
              任务 #{{ selectedTask.id }}：{{ selectedTask.title }}
            </span>
            <span :class="taskStatusClass(selectedTask.status)">{{ taskStatusText(selectedTask.status) }}</span>
          </div>
          <div class="flex flex-wrap gap-x-4 gap-y-1 text-xs text-muted tabular-nums">
            <span>创建：{{ formatTime(selectedTask.created_at) }}</span>
            <span v-if="selectedTask.status === 'completed'">用时：{{ formatDuration(selectedTask.updated_at - selectedTask.created_at) }}</span>
            <span v-else-if="selectedTask.status === 'processing'">已用时：{{ formatDuration((now - selectedTask.created_at * 1000) / 1000) }}</span>
            <span>进度：{{ selectedTask.progress }}/{{ selectedTask.total_chunks }} 段</span>
            <span>模型：{{ selectedTask.model }}</span>
          </div>
          <div v-if="selectedTask.chapter_id" class="text-xs text-success font-medium">
            已生成章节 #{{ selectedTask.chapter_id }}
            <router-link
              v-if="selectedTask.album_id"
              :to="`/admin/albums/${selectedTask.album_id}/chapters`"
              class="text-accent hover:opacity-80 ml-1.5 underline underline-offset-2"
            >
              查看章节
            </router-link>
          </div>
          <div v-if="selectedTask.error" class="text-xs text-danger break-all">{{ selectedTask.error }}</div>
          <div
            v-if="selectedTask.log"
            class="text-xs font-mono text-strong2 whitespace-pre-wrap break-words max-h-52 overflow-y-auto overflow-x-auto bg-surface rounded-[12px] border border-edge/45 p-3 mt-1"
          >
            {{ selectedTask.log }}
          </div>
        </div>
      </section>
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
const taskWasPDF = ref(false)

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
const qrMode = ref('api')
const browserQRSession = ref('')
let browserQRTimer = null
const qrCodeImg = ref('')
const qrCodeUrl = ref('')
const qrSessionId = ref('')
const qrStatus = ref('')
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
    return Math.ceil(len / Math.max(1, model.max_text_length - 100))
  }
  if (len <= 1400) return 1
  return Math.ceil(len / 1300)
})

const albumReady = computed(() => {
  if (form.value.albumMode === 'existing' && !form.value.albumId) return false
  if (form.value.albumMode === 'new' && !form.value.newAlbumName.trim()) return false
  return true
})
const canGenerate = computed(() => albumReady.value && form.value.title.trim() && form.value.text.trim())

const taskPercent = computed(() => {
  if (taskTotalChunks.value === 0) return 0
  return Math.round((taskProgress.value / taskTotalChunks.value) * 100)
})

const statusText = computed(() => {
  switch (taskStatus.value) {
    case 'pending': return '等待处理...'
    case 'processing': return !taskTotalChunks.value ? '正在解析 PDF 并生成讲读稿…' : `正在生成语音 (${taskProgress.value}/${taskTotalChunks.value})...`
    case 'completed': return '生成完成'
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
    case 'completed': return 'px-2 py-0.5 rounded-full text-[11px] font-medium bg-success/12 text-success'
    case 'failed': return 'px-2 py-0.5 rounded-full text-[11px] font-medium bg-danger/12 text-danger'
    case 'processing': return 'px-2 py-0.5 rounded-full text-[11px] font-medium bg-accent/12 text-accent'
    default: return 'px-2 py-0.5 rounded-full text-[11px] font-medium bg-surface2 text-muted'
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

const onPDFPick = (event) => {
  const file = event.target.files?.[0]
  pdfFile.value = file && file.type === 'application/pdf' || (file && /\.pdf$/i.test(file.name)) ? file : null
  if (file && !pdfFile.value) {
    pdfError.value = '只支持 PDF 文件'
  } else {
    pdfError.value = ''
  }
  pdfProgress.value = 0
}

const parsePDF = async () => {
  if (!pdfFile.value || pdfLoading.value || submitting.value) return
  if (!albumReady.value) {
    pdfError.value = '请先选择专辑或填写新专辑名称'
    return
  }
  pdfLoading.value = true
  pdfError.value = ''
  try {
    pdfProgress.value = 0
    await submitSpeech(form.value.title.trim(), '', pdfFile.value)
  } catch (err) {
    pdfError.value = 'PDF 任务提交失败：' + (err.response?.data?.error || err.message)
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
  if (!canGenerate.value || pdfLoading.value || submitting.value) return
  try {
    await submitSpeech(form.value.title, form.value.text)
  } catch (err) {
    alert('创建任务失败：' + (err.response?.data?.error || err.message))
  }
}

const submitSpeech = async (title, text, file = null) => {
  submitting.value = true
  try {
    const payload = {
      title,
      text,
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

    let response
    if (file) {
      const data = new FormData()
      data.append('file', file)
      data.append('options', JSON.stringify(payload))
      response = await api.createPDFTask(data, ({ loaded, total }) => {
        if (total) pdfProgress.value = Math.round(loaded / total * 100)
      })
    } else {
      response = await api.generateTTS(payload)
    }
    taskWasPDF.value = !!file
    activeTaskId.value = response.data.task_id
    taskStatus.value = 'pending'
    taskProgress.value = 0
    taskTotalChunks.value = 0
    loadRecentTasks()
    startPolling()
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
  if (taskWasPDF.value) {
    pdfFile.value = null
    pdfError.value = ''
    pdfProgress.value = 0
  } else {
    form.value.title = ''
    form.value.text = ''
    form.value.styleInstruction = ''
  }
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
