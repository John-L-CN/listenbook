package main

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"mime/multipart"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
	_ "modernc.org/sqlite"

	"github.com/listenbook/backend/doubao"
	"github.com/listenbook/backend/models"
)

var db *gorm.DB

// taskDBMu 串行化 TTS 任务相关的 SQLite 写入（多线程合成时避免 SQLITE_BUSY）
var taskDBMu sync.Mutex

// 访问密码（管理密码）已迁移到数据库：见 access_password.go。
// 首次启动按「ADMIN_PASSWORD 环境变量 > 默认密码 listenbook」初始化，
// 之后在后台「系统设置 → 访问控制」里修改或关闭，环境变量不再覆盖已保存的密码。

// dataDir 运行时数据根目录（数据库/音频/封面/品牌图/Cookie）。
// 默认 ./data 与 Docker、本地开发行为完全一致；桌面端用 DATA_DIR 指向应用用户目录。
var dataDir = resolveDataDir()

// resolveDataDir 读取 DATA_DIR（空值回落 ./data 的等价形式 "data"）
func resolveDataDir() string {
	if v := strings.TrimSpace(os.Getenv("DATA_DIR")); v != "" {
		return filepath.Clean(v)
	}
	return "data"
}

// dataPath 拼接运行时数据路径，取代散落各处的硬编码 "data/..."
func dataPath(elem ...string) string {
	return filepath.Join(append([]string{dataDir}, elem...)...)
}

// DefaultCoverPath 无封面专辑使用的默认封面（ensureDefaultCover 启动时生成到 data/covers/）
const DefaultCoverPath = "/static/covers/default-cover.svg"

// defaultCoverSVG 与 frontend/public/default-cover.svg 保持同一视觉
const defaultCoverSVG = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 400">
  <defs>
    <linearGradient id="bg" x1="0" y1="0" x2="1" y2="1">
      <stop offset="0%" stop-color="#ec4899"/>
      <stop offset="100%" stop-color="#8b5cf6"/>
    </linearGradient>
  </defs>
  <rect width="400" height="400" fill="url(#bg)"/>
  <circle cx="200" cy="195" r="150" fill="#ffffff" opacity="0.08"/>
  <circle cx="200" cy="195" r="118" fill="#ffffff" opacity="0.12"/>
  <circle cx="200" cy="185" r="78" fill="#ffffff" opacity="0.95"/>
  <rect x="196" y="128" width="9" height="96" rx="4.5" fill="#ec4899"/>
  <path d="M205 150 q 34 -12 30 22 l -30 6 z" fill="#8b5cf6"/>
  <circle cx="196" cy="218" r="17" fill="#8b5cf6"/>
  <circle cx="216" cy="209" r="17" fill="#8b5cf6"/>
  <circle cx="196" cy="218" r="6" fill="#ffffff" opacity="0.85"/>
  <circle cx="216" cy="209" r="6" fill="#ffffff" opacity="0.85"/>
  <text x="200" y="330" text-anchor="middle" font-family="'PingFang SC','Hiragino Sans GB','Microsoft YaHei',sans-serif" font-size="34" font-weight="600" fill="#ffffff" opacity="0.96">有声书</text>
</svg>`

const (
	TTSVoice     = "zh_female_wenroutaozi_uranus_bigtts"
	TTSSpeed     = 0.9
	MaxChunkSize = 1400
	MinChunkSize = 1200
)

const (
	MimoBaseURL    = "https://api.xiaomimimo.com/v1"
	MimoMaxTextLen = 5000
)

const (
	// 豆包直连 WS 单次请求约 60 秒合成上限（约 1100 字），取 800 字留有安全余量
	DoubaoMaxTextLen   = 800
	DoubaoMinChunkSize = 300
)

// ---- TTS 任务并发控制 ----
// 单任务内并行合成的分片数；同时允许排队执行的任务数由 TTS_MAX_TASKS 控制（默认 2）
var (
	// taskRecoverWindow 重启恢复的时间窗口
	taskRecoverWindow   = 6 * time.Hour
	ttsChunkConcurrency = 2
	ttsTaskConcurrency  = resolveTTSConcurrency()
	ttsTaskSem          = make(chan struct{}, ttsTaskConcurrency)
)

// resolveTTSConcurrency 读取 TTS_MAX_TASKS（1~8），默认 2
func resolveTTSConcurrency() int {
	n := 2
	if v := strings.TrimSpace(os.Getenv("TTS_MAX_TASKS")); v != "" {
		if parsed, err := strconv.Atoi(v); err == nil && parsed > 0 {
			n = parsed
		}
	}
	if n > 8 {
		n = 8
	}
	return n
}

// acquireTTSSlot 非阻塞占位：任务队列已满时返回 false
func acquireTTSSlot() bool {
	select {
	case ttsTaskSem <- struct{}{}:
		return true
	default:
		return false
	}
}

// releaseTTSSlot 归还任务配额
func releaseTTSSlot() {
	select {
	case <-ttsTaskSem:
	default:
	}
}

// isKnownTTSModel 校验模型名，避免未知值被静默送进某个引擎
func isKnownTTSModel(model string) bool {
	switch model {
	case "mimo-tts", "mimo-voicedesign", "doubao-tts":
		return true
	}
	return false
}

var doubaoTTS *doubao.DoubaoTTS
var qrLoginMgr *doubao.QRLoginManager

func initDoubaoTTS() {
	cookie := os.Getenv("DOUBAO_COOKIE")
	if cookie == "" {
		saved, err := os.ReadFile(dataPath("doubao_cookie.txt"))
		if err == nil && len(saved) > 0 {
			cookie = strings.TrimSpace(string(saved))
			log.Println("Doubao TTS: loaded cookie from file")
		}
	}
	if cookie == "" {
		log.Println("WARNING: DOUBAO_COOKIE 未设置且无已保存 Cookie，豆包直连 TTS 需在页面扫码登录后使用")
	}

	// OutputDir 默认留空：分段音频直接以字节返回给任务管线，
	// 之前写成 data/audio 会在每次合成后留下永不引用的 tts_<hash>.* 废文件
	doubaoTTS = doubao.NewDoubaoTTS(doubao.TTSConfig{
		Cookie:    cookie,
		OutputDir: strings.TrimSpace(os.Getenv("DOUBAO_OUTPUT_DIR")),
	})

	log.Println("Doubao TTS module initialized")

	qrLoginMgr = doubao.NewQRLoginManager()
	log.Println("QR Login manager initialized")
}

func ensureDataDirs() {
	dirs := []string{
		dataDir,
		dataPath("covers"),
		dataPath("audio"),
		dataPath("branding"),
	}

	for _, dir := range dirs {
		if err := os.MkdirAll(dir, 0755); err != nil {
			log.Fatalf("Failed to create directory %s: %v", dir, err)
		}
	}
}

// ensureDefaultCover 无封面专辑的默认图片：不存在时写入 data/covers/default-cover.svg
func ensureDefaultCover() {
	path := filepath.Join(dataDir, "covers", "default-cover.svg")
	if _, err := os.Stat(path); err == nil {
		return
	}
	if err := os.WriteFile(path, []byte(defaultCoverSVG), 0644); err != nil {
		log.Printf("Failed to write default cover: %v", err)
		return
	}
	log.Println("Default cover written to", path)
}

// fillDefaultCover 专辑无封面时返回默认封面路径
func fillDefaultCover(album *models.Album) {
	if album.CoverPath == "" {
		album.CoverPath = DefaultCoverPath
	}
}

// ---- 上传校验：扩展名白名单 + 魔数（文件头）校验 + 大小限制 ----

var allowedCoverExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".webp": true, ".gif": true,
}

var allowedAudioExts = map[string]bool{
	".mp3": true, ".wav": true, ".m4a": true, ".m4b": true, ".flac": true,
	".ogg": true, ".oga": true, ".aac": true, ".webm": true, ".opus": true,
}

const (
	maxCoverSize = 10 << 20  // 封面 ≤ 10MB
	maxAudioSize = 500 << 20 // 音频 ≤ 500MB（nginx client_max_body_size 已设 500M）
)

// ---- 请求体与结果集上限：防止超大输入把内存、SQLite 和第三方 TTS 打爆 ----
const (
	maxTitleRunes       = 200     // 专辑/章节标题
	maxDescriptionRunes = 5000    // 专辑描述
	maxSearchRunes      = 100     // 搜索关键词
	searchAlbumLimit    = 100     // 搜索返回专辑上限
	searchChapterLimit  = 200     // 搜索返回章节上限
	maxReorderItems     = 5000    // 一次排序涉及的章节数
	maxTTSTextRunes     = 200_000 // 单次 TTS 任务文本上限（约 20 万字）
)

// validateUpload 校验扩展名、文件头魔数与大小
func validateUpload(fh *multipart.FileHeader, allowedExts map[string]bool, maxSize int64) error {
	if fh.Size > maxSize {
		return fmt.Errorf("文件过大（上限 %dMB，实际 %.1fMB）", maxSize>>20, float64(fh.Size)/1024/1024)
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	if !allowedExts[ext] {
		return fmt.Errorf("不支持的文件类型: %q（允许: %s）", ext, strings.Join(keysOf(allowedExts), ", "))
	}
	f, err := fh.Open()
	if err != nil {
		return fmt.Errorf("无法读取上传文件: %v", err)
	}
	defer f.Close()
	head := make([]byte, 16)
	n, _ := io.ReadFull(f, head)
	head = head[:n]
	if !magicMatches(head, ext) {
		return fmt.Errorf("文件内容与扩展名不匹配，已拒绝（可能是伪装文件）")
	}
	return nil
}

func keysOf(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// magicMatches 根据扩展名检查文件头魔数
func magicMatches(head []byte, ext string) bool {
	switch ext {
	case ".jpg", ".jpeg":
		return len(head) >= 3 && head[0] == 0xFF && head[1] == 0xD8 && head[2] == 0xFF
	case ".png":
		return len(head) >= 8 &&
			head[0] == 0x89 && head[1] == 0x50 && head[2] == 0x4E && head[3] == 0x47 &&
			head[4] == 0x0D && head[5] == 0x0A && head[6] == 0x1A && head[7] == 0x0A
	case ".gif":
		return len(head) >= 6 &&
			(head[0] == 'G' && head[1] == 'I' && head[2] == 'F' && head[3] == '8' &&
				(head[4] == '7' || head[4] == '9') && head[5] == 'a')
	case ".pdf":
		// PDF 头 "%PDF-"（有些生成器前面会带 BOM，先容忍掉）
		return bytes.HasPrefix(bytes.TrimLeft(head, "\xef\xbb\xbf"), []byte("%PDF-"))
	case ".webp":
		return len(head) >= 12 &&
			head[0] == 'R' && head[1] == 'I' && head[2] == 'F' && head[3] == 'F' &&
			head[8] == 'W' && head[9] == 'E' && head[10] == 'B' && head[11] == 'P'
	case ".wav":
		return len(head) >= 12 &&
			head[0] == 'R' && head[1] == 'I' && head[2] == 'F' && head[3] == 'F' &&
			head[8] == 'W' && head[9] == 'A' && head[10] == 'V' && head[11] == 'E'
	case ".flac":
		return len(head) >= 4 && head[0] == 'f' && head[1] == 'L' && head[2] == 'a' && head[3] == 'C'
	case ".ogg", ".oga":
		return len(head) >= 4 && head[0] == 'O' && head[1] == 'g' && head[2] == 'g' && head[3] == 'S'
	case ".m4a", ".m4b":
		return len(head) >= 12 && head[4] == 'f' && head[5] == 't' && head[6] == 'y' && head[7] == 'p'
	case ".mp3":
		if len(head) >= 3 && head[0] == 'I' && head[1] == 'D' && head[2] == '3' {
			return true
		}
		// MPEG 帧同步 0xFFE，且不是 ADTS AAC（0xFFF + 第二字节 0xF0/0xF8）
		return len(head) >= 2 && head[0] == 0xFF && (head[1]&0xE0) == 0xE0 && (head[1]&0xF6) != 0xF0
	case ".aac":
		// ADTS AAC 同步字 0xFFF（第二字节掩码 0xF6 == 0xF0）
		return len(head) >= 2 && head[0] == 0xFF && (head[1]&0xF6) == 0xF0
	case ".webm", ".opus":
		// EBML 头 1A 45 DF A3
		return len(head) >= 4 && head[0] == 0x1A && head[1] == 0x45 && head[2] == 0xDF && head[3] == 0xA3
	}
	return false
}

func main() {
	ensureDataDirs()
	ensureDefaultCover()
	initDB()
	loadSettings()
	initAccessPassword()
	xiaozhiBridge.Start()
	defer xiaozhiBridge.Stop()
	initDoubaoTTS()
	recoverInterruptedTasks()
	startLoginPruner()

	r := gin.New()
	// PDF 绘本上传走 multipart，临时缓冲给到 32MB（其余数据落临时文件，不常驻内存）
	r.MaxMultipartMemory = 32 << 20
	r.Use(gin.Logger(), gin.Recovery())

	// CORS：同源请求（Origin 与请求 Host 一致，覆盖任意反代域名）直接放行；
	// 跨域请求校验白名单（CORS_ORIGINS 环境变量 / 默认列表），避免误伤合法部署入口
	r.Use(corsMiddleware())

	setupTrustedProxies(r)

	// 静态资源带缓存头：封面/音频文件名均为 UUID，内容不会原地变更，可强缓存
	static := r.Group("/static", staticCacheMiddleware)
	static.Static("/covers", dataPath("covers"))
	static.Static("/audio", dataPath("audio"))
	static.Static("/branding", dataPath("branding"))

	// STATIC_DIR：桌面端/单机部署由 Go 直接托管前端 dist（同源，省掉 nginx 与 CORS）
	if dir := strings.TrimSpace(os.Getenv("STATIC_DIR")); dir != "" {
		if abs, err := filepath.Abs(dir); err != nil {
			log.Printf("WARNING: STATIC_DIR=%s 解析失败(%v)，跳过前端静态托管", dir, err)
		} else if st, err := os.Stat(abs); err != nil || !st.IsDir() {
			log.Printf("WARNING: STATIC_DIR=%s 不可用(%v)，跳过前端静态托管", dir, err)
		} else {
			serveSPA(r, abs)
		}
	}

	r.GET("/health", healthHandler)

	// MCP Streamable HTTP（兼容 xiaozhi-esp32-server 与通用 MCP 客户端）
	r.POST("/mcp", mcpAuthMiddleware, mcpHTTPPostHandler)
	r.GET("/mcp", mcpAuthMiddleware, mcpHTTPGetHandler)
	r.DELETE("/mcp", mcpAuthMiddleware, mcpHTTPDeleteHandler)

	api := r.Group("/api")
	{
		api.GET("/", func(c *gin.Context) {
			c.JSON(http.StatusOK, gin.H{
				"status":  "ok",
				"message": "API v1",
			})
		})

		api.POST("/auth", authHandler)
		api.POST("/auth/renew", authMiddleware, tokenRenewHandler)
		// 访问控制：状态公开（前端决定是否弹登录页），修改/开关需已登录（关闭状态下本机可直接改）
		api.GET("/auth/status", accessStatusHandler)
		api.POST("/auth/access-password", authMiddleware, accessPasswordUpdateHandler)

		albums := api.Group("/albums")
		{
			albums.GET("", getAlbums)
			albums.GET("/:id", getAlbum)
			albums.GET("/:id/download", authMiddleware, downloadAlbum)
			albums.POST("", authMiddleware, createAlbum)
			albums.PUT("/:id", authMiddleware, updateAlbum)
			albums.DELETE("/:id", authMiddleware, deleteAlbum)

			albums.GET("/:id/chapters", getAlbumChapters)
			albums.POST("/:id/chapters", authMiddleware, addChapter)
			albums.POST("/:id/chapters/batch", authMiddleware, batchAddChapters)
		}

		chapters := api.Group("/chapters")
		{
			chapters.PUT("/:id", authMiddleware, updateChapter)
			chapters.DELETE("/:id", authMiddleware, deleteChapter)
			chapters.POST("/reorder", authMiddleware, reorderChapters)

			chapters.GET("/:id/progress", getChapterProgress)
			chapters.POST("/:id/progress", saveChapterProgress)

			chapters.GET("/:id/download", authMiddleware, downloadChapter)
			chapters.POST("/download", authMiddleware, downloadChapters)
		}

		api.GET("/search", searchHandler)

		// 站点品牌（公开：首页/布局页渲染名称与 Logo 用）
		api.GET("/site", publicSiteHandler)

		// 后台设置中心（站点品牌、MiMo Key、讲读大模型、小智 AI / MCP 配置）
		admin := api.Group("/admin", authMiddleware)
		{
			admin.GET("/settings", adminGetSettingsHandler)
			admin.PUT("/settings", adminUpdateSettingsHandler)
			admin.POST("/settings/logo", adminUploadLogoHandler)
			admin.DELETE("/settings/logo", adminDeleteLogoHandler)
			admin.POST("/settings/llm/test", adminTestLLMHandler)
			admin.POST("/settings/mcp/token/generate", adminGenerateMCPTokenHandler)
			admin.GET("/settings/mcp/status", adminGetMCPStatusHandler)
			admin.POST("/settings/mcp/reconnect", adminReconnectXiaozhiHandler)
		}

		// 精简公开绘本播放 API（供外部 MCP / 网关 / 自动化脚本调用；配置 mcp_token 后自动鉴权）
		open := api.Group("/open", mcpAuthMiddleware)
		{
			open.GET("/books", openListBooksHandler)
			open.GET("/books/:id", openGetBookHandler)
			open.GET("/search", openSearchHandler)
			open.GET("/play", openPlayHandler)
			open.GET("/chapters/:id", openGetChapterHandler)
			open.GET("/chapters/:id/stream", openStreamChapterHandler)
			open.HEAD("/chapters/:id/stream", openStreamChapterHandler)
			open.POST("/chapters/:id/progress", openSaveProgressHandler)
		}

		tts := api.Group("/tts")
		{
			tts.POST("/generate", authMiddleware, ttsCreateTaskHandler)
			tts.GET("/tasks/:id", authMiddleware, ttsGetTaskHandler)
			tts.GET("/tasks", authMiddleware, ttsListTasksHandler)
			tts.GET("/models", ttsModelsHandler)
			// MiMo 密钥可在页面直接填写（与设置页共用 settings 表）
			tts.GET("/mimo/key", authMiddleware, mimoKeyHandler)
			tts.PUT("/mimo/key", authMiddleware, mimoKeyUpdateHandler)
			tts.POST("/mimo/key/test", authMiddleware, mimoKeyTestHandler)
			// PDF 绘本 → 大模型生成讲读稿（文字直接回填到故事输入框）
			tts.POST("/pdf-story", authMiddleware, pdfStoryHandler)
			tts.POST("/pdf-task", authMiddleware, pdfTaskHandler)
			tts.GET("/doubao/cookie", authMiddleware, doubaoCookieHandler)
			tts.PUT("/doubao/cookie", authMiddleware, doubaoUpdateCookieHandler)
			tts.POST("/doubao/cookie/test", authMiddleware, doubaoTestCookieHandler)
			tts.POST("/doubao/qr-code", authMiddleware, doubaoQRCodeHandler)
			tts.POST("/doubao/qr-status", authMiddleware, doubaoQRStatusHandler)
			// 浏览器扫码登录（可选 sidecar，见 browserqr.go）
			tts.GET("/doubao/browser-qr/enabled", browserQREnabledHandler)
			tts.POST("/doubao/browser-qr/start", authMiddleware, browserQRStartHandler)
			tts.POST("/doubao/browser-qr/status", authMiddleware, browserQRStatusHandler)
			tts.POST("/doubao/browser-qr/cancel", authMiddleware, browserQRCancelHandler)
		}
	}

	log.Println("Server starting on " + listenAddr())
	if err := runServer(r); err != nil {
		log.Fatalf("HTTP 服务退出: %v", err)
	}
	log.Println("Server stopped")
}

// listenAddr 监听地址：默认 :3000；PORT 覆盖端口，LISTEN_ADDR 覆盖绑定地址。
// 桌面端（Electron）用 LISTEN_ADDR=127.0.0.1 把服务锁在本机回环，避免局域网暴露未鉴权接口。
func listenAddr() string {
	port := "3000"
	if p := strings.TrimSpace(os.Getenv("PORT")); p != "" {
		port = p
	}
	return net.JoinHostPort(strings.TrimSpace(os.Getenv("LISTEN_ADDR")), port)
}

// serveSPA 托管前端构建产物：命中文件直接返回，未命中回落到 index.html（Vue history 路由）。
// 未配置 STATIC_DIR 时不注册，保持 Docker/nginx 部署原样。
func serveSPA(r *gin.Engine, dir string) {
	indexPath := filepath.Join(dir, "index.html")
	r.NoRoute(func(c *gin.Context) {
		p := c.Request.URL.Path
		if strings.HasPrefix(p, "/api/") || (c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		rel := strings.TrimPrefix(filepath.Clean("/"+p), "/")
		if rel == "" || rel == "." {
			rel = "index.html"
		}
		full := filepath.Join(dir, rel)
		// 目录穿越保护：拼接结果必须仍在静态根目录内
		if full != dir && !strings.HasPrefix(full, dir+string(filepath.Separator)) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Not found"})
			return
		}
		if info, err := os.Stat(full); err == nil && !info.IsDir() {
			if strings.HasPrefix(rel, "assets"+string(filepath.Separator)) {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			} else {
				c.Header("Cache-Control", "public, max-age=3600")
			}
			c.File(full)
			return
		}
		c.Header("Cache-Control", "no-store")
		c.File(indexPath)
	})
	log.Printf("Serving frontend from %s", dir)
}

// setupTrustedProxies 只信任内网/回环反代，避免客户端伪造 X-Forwarded-For 绕过登录限流
func setupTrustedProxies(r *gin.Engine) {
	proxies := []string{"127.0.0.1", "::1", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"}
	if env := strings.TrimSpace(os.Getenv("TRUSTED_PROXIES")); env != "" {
		proxies = nil
		for _, p := range strings.Split(env, ",") {
			if p = strings.TrimSpace(p); p != "" {
				proxies = append(proxies, p)
			}
		}
	}
	if err := r.SetTrustedProxies(proxies); err != nil {
		log.Printf("WARNING: 受信反代配置无效(%v)，改用仅信任回环", err)
		_ = r.SetTrustedProxies([]string{"127.0.0.1", "::1"})
	}
}

// runServer 启动 HTTP 服务并支持优雅退出（SIGTERM/SIGINT 后停止接收新请求）
func runServer(handler http.Handler) error {
	srv := &http.Server{
		Addr:              listenAddr(),
		Handler:           handler,
		ReadHeaderTimeout: 15 * time.Second,
		// 不设 WriteTimeout：整专辑 ZIP 下载与批量上传可能持续数分钟
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(stop)

	select {
	case err := <-errCh:
		return err
	case sig := <-stop:
		log.Printf("收到信号 %v，开始优雅退出…", sig)
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return err
		}
		return <-errCh
	}
}

// staticCacheMiddleware 静态资源缓存策略：UUID 命名的封面/音频可长期缓存
func staticCacheMiddleware(c *gin.Context) {
	if strings.HasPrefix(c.Request.URL.Path, "/static/audio/") {
		c.Header("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		c.Header("Cache-Control", "public, max-age=604800")
	}
	c.Next()
}

// healthHandler 健康检查：附带数据库与 TTS 状态，便于排障和容器探活
func healthHandler(c *gin.Context) {
	status := "ok"
	dbOK := true
	if db == nil {
		dbOK = false
	} else {
		var one int
		if err := db.Raw("SELECT 1").Scan(&one).Error; err != nil {
			dbOK = false
			status = "degraded"
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"status":       status,
		"message":      "ListenBook Backend is running",
		"database":     dbOK,
		"doubao_ready": doubaoTTS != nil,
		"browser_qr":   browserQREnabled(),
		"xiaozhi_mcp":  xiaozhiBridge.State(),
	})
}

// corsOrigins 允许的跨域来源：优先读取环境变量 CORS_ORIGINS（逗号分隔），否则用本地开发/部署常用来源
func corsOrigins() []string {
	if env := os.Getenv("CORS_ORIGINS"); env != "" {
		var out []string
		for _, o := range strings.Split(env, ",") {
			if o = strings.TrimSpace(o); o != "" {
				out = append(out, o)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	// 未配置 CORS_ORIGINS 时的本地开发默认值；生产请用环境变量显式声明自己的域名
	return []string{
		"http://localhost:5173",
		"http://localhost:3000",
		"http://localhost:8080",
		"http://127.0.0.1:5173",
		"http://127.0.0.1:8080",
	}
}

// corsMiddleware 同源感知的 CORS 中间件。
// 经 nginx 反代部署时浏览器 Origin 与请求 Host 相同（同源），一律放行；
// 直接跨域访问后端时才按白名单校验。
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if isAllowedOrigin(origin, c.Request.Host) {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Vary", "Origin")
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
				c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, Authorization, Mcp-Session-Id, MCP-Protocol-Version, X-MCP-Token")
				c.Header("Access-Control-Expose-Headers", "Content-Length, Mcp-Session-Id")
				c.Header("Access-Control-Max-Age", "43200")
			} else {
				log.Printf("[CORS] 拒绝跨域来源: origin=%s host=%s", origin, c.Request.Host)
				c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Origin not allowed"})
				return
			}
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

// isAllowedOrigin 判断来源是否允许：同源（Origin 的 host 与请求 Host 一致）或显式白名单
func isAllowedOrigin(origin, host string) bool {
	if origin != "" {
		if u, err := url.Parse(origin); err == nil {
			if u.Host == host {
				return true
			}
			// nginx 的 proxy_set_header Host $host 会把端口去掉，
			// 直接内网 IP:端口 访问时 Origin 带端口、Host 不带，这里退一步比对主机名
			if u.Hostname() != "" && strings.EqualFold(u.Hostname(), hostnameOnly(host)) {
				return true
			}
		}
	}
	for _, o := range corsOrigins() {
		if o == origin {
			return true
		}
	}
	return false
}

// hostnameOnly 去掉 host:port 里的端口（IPv6 字面量也会被正确处理）
func hostnameOnly(host string) string {
	if h, _, err := net.SplitHostPort(host); err == nil {
		return h
	}
	return host
}

func initDB() {
	sqlDB, err := sql.Open("sqlite", dataPath("listenbook.db"))
	if err != nil {
		log.Fatal("Failed to open database:", err)
	}

	// SQLite 并发写需要 WAL + busy_timeout，否则多 goroutine 写会报 SQLITE_BUSY
	sqlDB.Exec("PRAGMA journal_mode=WAL")
	sqlDB.Exec("PRAGMA busy_timeout=5000")
	sqlDB.Exec("PRAGMA synchronous=NORMAL")

	db, err = gorm.Open(sqlite.Dialector{
		Conn: sqlDB,
	}, &gorm.Config{
		Logger: logger.Default.LogMode(sqlLogLevel()),
	})
	if err != nil {
		log.Fatal("Failed to connect to database:", err)
	}

	sqlDB.SetMaxIdleConns(2)
	sqlDB.SetMaxOpenConns(5)

	err = db.AutoMigrate(&models.Album{}, &models.Chapter{}, &models.PlayProgress{}, &models.TTSTask{}, &models.Setting{})
	if err != nil {
		log.Fatal("Failed to migrate database:", err)
	}

	log.Println("Database migrated successfully")
}

// sqlLogLevel 生产环境只记慢查询/错误，避免 GORM 逐条 SQL 日志冲爆容器 stdout
func sqlLogLevel() logger.LogLevel {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("SQL_LOG_LEVEL"))) {
	case "info":
		return logger.Info
	case "warn":
		return logger.Warn
	case "error":
		return logger.Error
	case "silent":
		return logger.Silent
	}
	if gin.Mode() == gin.DebugMode {
		return logger.Info
	}
	return logger.Warn
}

func getAlbums(c *gin.Context) {
	var albums []models.Album
	if err := db.Order("created_at DESC").Find(&albums).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range albums {
		fillDefaultCover(&albums[i])
	}
	c.JSON(http.StatusOK, albums)
}

func getAlbum(c *gin.Context) {
	id := c.Param("id")
	var album models.Album
	if err := db.Preload("Chapters", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort_order ASC")
	}).First(&album, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
		return
	}
	fillDefaultCover(&album)
	for i := range album.Chapters {
		album.Chapters[i].FilePathCamel = album.Chapters[i].FilePath
	}
	c.JSON(http.StatusOK, album)
}

func createAlbum(c *gin.Context) {
	title := truncateRunes(c.PostForm("title"), maxTitleRunes)
	description := truncateRunes(c.PostForm("description"), maxDescriptionRunes)

	if title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Title is required"})
		return
	}

	album := models.Album{
		Title:       title,
		Description: description,
		CreatedAt:   time.Now().Unix(),
		UpdatedAt:   time.Now().Unix(),
	}

	file, err := c.FormFile("cover")
	if err == nil {
		if verr := validateUpload(file, allowedCoverExts, maxCoverSize); verr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "封面校验失败: " + verr.Error()})
			return
		}
		ext := filepath.Ext(file.Filename)
		filename := uuid.New().String() + ext
		filepath := filepath.Join(dataDir, "covers", filename)

		if err := c.SaveUploadedFile(file, filepath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save cover image"})
			return
		}

		album.CoverPath = fmt.Sprintf("/static/covers/%s", filename)
	} else {
		album.CoverPath = DefaultCoverPath
	}

	if err := db.Create(&album).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, album)
}

func updateAlbum(c *gin.Context) {
	id := c.Param("id")
	var album models.Album
	if err := db.First(&album, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
		return
	}

	title := truncateRunes(c.PostForm("title"), maxTitleRunes)
	description := truncateRunes(c.PostForm("description"), maxDescriptionRunes)

	if title != "" {
		album.Title = title
	}
	if description != "" {
		album.Description = description
	}
	album.UpdatedAt = time.Now().Unix()

	file, err := c.FormFile("cover")
	if err == nil {
		if verr := validateUpload(file, allowedCoverExts, maxCoverSize); verr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "封面校验失败: " + verr.Error()})
			return
		}
		// 删除旧封面（默认封面是共享资源，不能删）
		if album.CoverPath != "" && album.CoverPath != DefaultCoverPath {
			oldPath := filepath.Join(dataDir, "covers", filepath.Base(album.CoverPath))
			os.Remove(oldPath)
		}

		ext := filepath.Ext(file.Filename)
		filename := uuid.New().String() + ext
		filepath := filepath.Join(dataDir, "covers", filename)

		if err := c.SaveUploadedFile(file, filepath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save cover image"})
			return
		}

		album.CoverPath = fmt.Sprintf("/static/covers/%s", filename)
	}

	if err := db.Save(&album).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, album)
}

func deleteAlbum(c *gin.Context) {
	id := c.Param("id")
	var album models.Album
	if err := db.First(&album, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
		return
	}

	var chapters []models.Chapter
	if err := db.Unscoped().Select("id", "file_path").
		Where("album_id = ?", album.ID).Find(&chapters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	chapterIDs := make([]uint, 0, len(chapters))
	for _, chapter := range chapters {
		chapterIDs = append(chapterIDs, chapter.ID)
	}

	// 章节/播放进度与专辑在同一事务内软删除，避免留下「孤儿章节」仍然出现在搜索与章节接口里
	err := db.Transaction(func(tx *gorm.DB) error {
		if len(chapterIDs) > 0 {
			if err := tx.Where("chapter_id IN ?", chapterIDs).Delete(&models.PlayProgress{}).Error; err != nil {
				return err
			}
			if err := tx.Where("id IN ?", chapterIDs).Delete(&models.Chapter{}).Error; err != nil {
				return err
			}
		}
		return tx.Delete(&album).Error
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 数据库提交成功后再删文件，失败最多留下无引用的孤儿文件，不会破坏数据一致性
	for _, chapter := range chapters {
		if chapter.FilePath != "" {
			os.Remove(filepath.Join(dataDir, "audio", filepath.Base(chapter.FilePath)))
		}
	}
	if album.CoverPath != "" && album.CoverPath != DefaultCoverPath {
		os.Remove(filepath.Join(dataDir, "covers", filepath.Base(album.CoverPath)))
	}

	c.JSON(http.StatusOK, gin.H{"message": "Album deleted successfully", "deleted_chapters": len(chapterIDs)})
}

func getAlbumChapters(c *gin.Context) {
	albumID := c.Param("id")

	// 先确认专辑存在（未被软删除），否则历史遗留的孤儿章节仍会被查出来
	var album models.Album
	if err := db.Select("id").First(&album, albumID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
		return
	}

	var chapters []models.Chapter
	if err := db.Where("album_id = ?", album.ID).Order("sort_order ASC").Find(&chapters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range chapters {
		chapters[i].FilePathCamel = chapters[i].FilePath
	}
	c.JSON(http.StatusOK, chapters)
}

func addChapter(c *gin.Context) {
	albumID := c.Param("id")
	var album models.Album
	if err := db.First(&album, albumID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
		return
	}

	title := truncateRunes(c.PostForm("title"), maxTitleRunes)
	if title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Title is required"})
		return
	}

	var maxSortOrder int
	db.Model(&models.Chapter{}).Where("album_id = ?", albumID).Select("COALESCE(MAX(sort_order), -1)").Scan(&maxSortOrder)

	chapter := models.Chapter{
		AlbumID:   album.ID,
		Title:     title,
		SortOrder: maxSortOrder + 1,
		CreatedAt: time.Now().Unix(),
		UpdatedAt: time.Now().Unix(),
	}

	file, err := c.FormFile("audio")
	if err == nil {
		if verr := validateUpload(file, allowedAudioExts, maxAudioSize); verr != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "音频校验失败: " + verr.Error()})
			return
		}
		ext := filepath.Ext(file.Filename)
		filename := uuid.New().String() + ext
		filepath := filepath.Join(dataDir, "audio", filename)

		if err := c.SaveUploadedFile(file, filepath); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save audio file"})
			return
		}

		chapter.FilePath = fmt.Sprintf("/static/audio/%s", filename)
	}

	if durationStr := c.PostForm("duration"); durationStr != "" {
		if duration, err := strconv.Atoi(durationStr); err == nil {
			chapter.Duration = duration
		}
	}

	if err := db.Create(&chapter).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	chapter.FilePathCamel = chapter.FilePath
	c.JSON(http.StatusCreated, chapter)
}

func batchAddChapters(c *gin.Context) {
	albumID := c.Param("id")
	var album models.Album
	if err := db.First(&album, albumID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
		return
	}

	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to parse multipart form"})
		return
	}

	files := form.File["audio"]
	if len(files) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No audio files provided"})
		return
	}

	var maxSortOrder int
	db.Model(&models.Chapter{}).Where("album_id = ?", albumID).Select("COALESCE(MAX(sort_order), -1)").Scan(&maxSortOrder)

	var createdChapters []models.Chapter
	var rejected []string
	for i, file := range files {
		if verr := validateUpload(file, allowedAudioExts, maxAudioSize); verr != nil {
			log.Printf("Rejected audio file %s: %v", file.Filename, verr)
			rejected = append(rejected, file.Filename)
			continue
		}

		ext := filepath.Ext(file.Filename)
		filename := uuid.New().String() + ext
		filepath := filepath.Join(dataDir, "audio", filename)

		if err := c.SaveUploadedFile(file, filepath); err != nil {
			log.Printf("Failed to save audio file %s: %v", file.Filename, err)
			rejected = append(rejected, file.Filename)
			continue
		}

		title := strings.TrimSuffix(file.Filename, ext)

		chapter := models.Chapter{
			AlbumID:   album.ID,
			Title:     title,
			FilePath:  fmt.Sprintf("/static/audio/%s", filename),
			SortOrder: maxSortOrder + i + 1,
			CreatedAt: time.Now().Unix(),
			UpdatedAt: time.Now().Unix(),
		}

		if err := db.Create(&chapter).Error; err != nil {
			log.Printf("Failed to create chapter %s: %v", title, err)
			rejected = append(rejected, file.Filename)
			continue
		}

		createdChapters = append(createdChapters, chapter)
	}

	for i := range createdChapters {
		createdChapters[i].FilePathCamel = createdChapters[i].FilePath
	}

	msg := fmt.Sprintf("Successfully uploaded %d chapters", len(createdChapters))
	if len(rejected) > 0 {
		msg += fmt.Sprintf("，%d 个文件被拒绝（格式不支持或校验失败）", len(rejected))
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":  msg,
		"chapters": createdChapters,
		"rejected": rejected,
	})
}

func updateChapter(c *gin.Context) {
	id := c.Param("id")
	var chapter models.Chapter
	if err := db.First(&chapter, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chapter not found"})
		return
	}

	contentType := c.GetHeader("Content-Type")

	if strings.Contains(contentType, "multipart/form-data") {
		title := truncateRunes(c.PostForm("title"), maxTitleRunes)
		if title != "" {
			chapter.Title = title
		}
		chapter.UpdatedAt = time.Now().Unix()

		if durationStr := c.PostForm("duration"); durationStr != "" {
			if duration, err := strconv.Atoi(durationStr); err == nil {
				chapter.Duration = duration
			}
		}

		file, err := c.FormFile("audio")
		if err == nil {
			if verr := validateUpload(file, allowedAudioExts, maxAudioSize); verr != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "音频校验失败: " + verr.Error()})
				return
			}
			if chapter.FilePath != "" {
				oldPath := filepath.Join(dataDir, "audio", filepath.Base(chapter.FilePath))
				os.Remove(oldPath)
			}

			ext := filepath.Ext(file.Filename)
			filename := uuid.New().String() + ext
			filepath := filepath.Join(dataDir, "audio", filename)

			if err := c.SaveUploadedFile(file, filepath); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save audio file"})
				return
			}

			chapter.FilePath = fmt.Sprintf("/static/audio/%s", filename)
		}
	} else {
		var req struct {
			Title    string `json:"title"`
			Duration int    `json:"duration"`
		}
		if err := c.ShouldBindJSON(&req); err == nil {
			if req.Title != "" {
				chapter.Title = truncateRunes(req.Title, maxTitleRunes)
			}
			if req.Duration > 0 {
				chapter.Duration = req.Duration
			}
			chapter.UpdatedAt = time.Now().Unix()
		}
	}

	if err := db.Save(&chapter).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	chapter.FilePathCamel = chapter.FilePath
	c.JSON(http.StatusOK, chapter)
}

func deleteChapter(c *gin.Context) {
	id := c.Param("id")
	var chapter models.Chapter
	if err := db.First(&chapter, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chapter not found"})
		return
	}

	if chapter.FilePath != "" {
		oldPath := filepath.Join(dataDir, "audio", filepath.Base(chapter.FilePath))
		os.Remove(oldPath)
	}

	if err := db.Delete(&chapter).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Chapter deleted successfully"})
}

func reorderChapters(c *gin.Context) {
	var req struct {
		ChapterIDs []uint `json:"chapter_ids" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if len(req.ChapterIDs) > maxReorderItems {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("一次最多调整 %d 个章节的顺序", maxReorderItems)})
		return
	}

	// 单个事务内批量更新，避免中途失败造成顺序错乱
	err := db.Transaction(func(tx *gorm.DB) error {
		for i, id := range req.ChapterIDs {
			if err := tx.Model(&models.Chapter{}).Where("id = ?", id).Update("sort_order", i).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Chapters reordered successfully", "count": len(req.ChapterIDs)})
}

func getChapterProgress(c *gin.Context) {
	chapterID := c.Param("id")
	var progress models.PlayProgress
	if err := db.Where("chapter_id = ?", chapterID).First(&progress).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			c.JSON(http.StatusOK, gin.H{"progress": 0, "chapter_id": chapterID})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, progress)
}

func saveChapterProgress(c *gin.Context) {
	chapterID := c.Param("id")
	var req struct {
		Progress int `json:"progress" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	progress := req.Progress
	if progress < 0 {
		progress = 0
	}

	var chapter models.Chapter
	if err := db.Select("id").First(&chapter, chapterID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chapter not found"})
		return
	}

	now := time.Now().Unix()
	var existing models.PlayProgress
	err := db.Where("chapter_id = ?", chapter.ID).First(&existing).Error
	switch {
	case err == nil:
		existing.Progress = progress
		existing.UpdatedAt = now
		if err := db.Save(&existing).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, existing)
	case errors.Is(err, gorm.ErrRecordNotFound):
		row := models.PlayProgress{
			ChapterID: chapter.ID,
			Progress:  progress,
			CreatedAt: now,
			UpdatedAt: now,
		}
		if err := db.Create(&row).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, row)
	default:
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
	}
}

func searchHandler(c *gin.Context) {
	keyword := strings.TrimSpace(c.Query("q"))
	if keyword == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Search keyword is required"})
		return
	}
	if len([]rune(keyword)) > maxSearchRunes {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("搜索关键词过长（上限 %d 字）", maxSearchRunes)})
		return
	}

	// LIKE 通配符转义：用户输入的 % 和 _ 不应被当成通配符，避免全表扫描
	searchPattern := "%" + escapeLike(keyword) + "%"

	var albums []models.Album
	if err := db.Where("title LIKE ? ESCAPE '\\' OR description LIKE ? ESCAPE '\\'", searchPattern, searchPattern).
		Order("created_at DESC").
		Limit(searchAlbumLimit).
		Find(&albums).Error; err != nil {
		log.Printf("Error searching albums: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	for i := range albums {
		fillDefaultCover(&albums[i])
	}

	var chapters []models.Chapter
	if err := db.Preload("Album").
		Where("title LIKE ? ESCAPE '\\'", searchPattern).
		Order("created_at DESC").
		Limit(searchChapterLimit).
		Find(&chapters).Error; err != nil {
		log.Printf("Error searching chapters: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	// 专辑已被删除（软删除）时章节不再展示，防御历史遗留的孤儿数据
	visibleChapters := make([]models.Chapter, 0, len(chapters))
	for _, ch := range chapters {
		ch.FilePathCamel = ch.FilePath
		if ch.Album.ID != 0 {
			visibleChapters = append(visibleChapters, ch)
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"albums":   albums,
		"chapters": visibleChapters,
	})
}

// escapeLike 转义 SQL LIKE 通配符（配合 ESCAPE '\' 使用）
func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(s)
}

func sanitizeFilename(filename string) string {
	invalidChars := []string{"/", "\\", ":", "*", "?", "\"", "<", ">", "|"}
	result := filename
	for _, char := range invalidChars {
		result = strings.ReplaceAll(result, char, "_")
	}
	return result
}

// truncateRunes 按字符（而非字节）截断，避免中文被截成半个字符
func truncateRunes(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max])
}

func contentDispositionFilename(filename string) string {
	sanitized := sanitizeFilename(filename)
	isPureASCII := true
	for _, r := range sanitized {
		if r > 127 {
			isPureASCII = false
			break
		}
	}
	if isPureASCII {
		return fmt.Sprintf("attachment; filename=\"%s\"", sanitized)
	}
	var asciiSafe strings.Builder
	for _, r := range sanitized {
		if r > 127 {
			asciiSafe.WriteRune('_')
		} else {
			asciiSafe.WriteRune(r)
		}
	}
	encoded := url.PathEscape(sanitized)
	return fmt.Sprintf("attachment; filename=\"%s\"; filename*=UTF-8''%s", asciiSafe.String(), encoded)
}

func downloadAlbum(c *gin.Context) {
	albumID := c.Param("id")
	var album models.Album
	if err := db.Preload("Chapters", func(db *gorm.DB) *gorm.DB {
		return db.Order("sort_order ASC")
	}).First(&album, albumID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
		return
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", contentDispositionFilename(sanitizeFilename(album.Title)+".zip"))
	c.Header("Content-Transfer-Encoding", "binary")

	zipWriter := zip.NewWriter(c.Writer)
	defer zipWriter.Close()

	for _, chapter := range album.Chapters {
		if chapter.FilePath == "" {
			continue
		}

		filename := filepath.Base(chapter.FilePath)
		srcPath := filepath.Join(dataDir, "audio", filename)

		file, err := os.Open(srcPath)
		if err != nil {
			log.Printf("Failed to open file %s: %v", srcPath, err)
			continue
		}

		ext := filepath.Ext(filename)
		sanitizedTitle := sanitizeFilename(chapter.Title)
		zipFilename := fmt.Sprintf("%s%s", sanitizedTitle, ext)

		w, err := zipWriter.Create(zipFilename)
		if err != nil {
			log.Printf("Failed to create zip entry for %s: %v", zipFilename, err)
			file.Close()
			continue
		}

		if _, err := io.Copy(w, file); err != nil {
			log.Printf("Failed to copy file to zip: %v", err)
		}

		file.Close()
	}
}

func isSentenceBoundary(ch rune) bool {
	switch ch {
	case '\n', '.', '!', '?', ';', '。', '！', '？', '；', '…', '~':
		return true
	}
	return false
}

func splitSentences(text string) []string {
	s := strings.TrimSpace(text)
	if s == "" {
		return nil
	}
	var result []string
	var buf strings.Builder
	for _, ch := range s {
		buf.WriteRune(ch)
		if isSentenceBoundary(ch) {
			v := strings.TrimSpace(buf.String())
			if v != "" {
				result = append(result, v)
			}
			buf.Reset()
		}
	}
	v := strings.TrimSpace(buf.String())
	if v != "" {
		result = append(result, v)
	}
	return result
}

func splitParagraphs(text string) []string {
	s := strings.TrimSpace(text)
	if s == "" {
		return nil
	}
	if !strings.Contains(s, "\n") {
		return []string{s}
	}
	re := regexp.MustCompile(`\n{2,}`)
	byBlank := re.Split(s, -1)
	var filtered []string
	for _, p := range byBlank {
		p = strings.TrimSpace(p)
		if p != "" {
			filtered = append(filtered, p)
		}
	}
	if len(filtered) > 1 {
		return filtered
	}
	var lines []string
	for _, line := range strings.Split(s, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines
}

func smartSplit(text string) []string {
	return smartSplitWithLimit(text, MaxChunkSize, MinChunkSize)
}

// smartSplitWithLimit 智能分段：优先按段落，其次按句子，尽量凑满 maxRunes，
// 避免从句子中间生硬截断上下文；单个超长单元先按句子再分，仍超长才按字数硬切。
// minRunes 用于把过短的相邻段合并。
func smartSplitWithLimit(text string, maxRunes int, minRunes int) []string {
	normalized := strings.TrimSpace(text)
	if normalized == "" {
		return []string{""}
	}
	if len([]rune(normalized)) <= maxRunes {
		return []string{normalized}
	}

	var baseUnits []string
	if strings.Contains(normalized, "\n") {
		baseUnits = splitParagraphs(normalized)
	} else {
		baseUnits = splitSentences(normalized)
	}

	var segments []string
	var seg string

	flush := func() {
		v := strings.TrimSpace(seg)
		if v != "" {
			segments = append(segments, v)
		}
		seg = ""
	}

	for _, unit := range baseUnits {
		unit = strings.TrimSpace(unit)
		if unit == "" {
			continue
		}
		if len([]rune(unit)) > maxRunes {
			flush()
			inner := splitSentences(unit)
			if len(inner) > 1 {
				for _, s := range inner {
					if len([]rune(s)) > maxRunes {
						rs := []rune(s)
						for i := 0; i < len(rs); i += maxRunes {
							end := i + maxRunes
							if end > len(rs) {
								end = len(rs)
							}
							segments = append(segments, string(rs[i:end]))
						}
					} else if len([]rune(seg))+len([]rune(s))+1 <= maxRunes {
						if seg != "" {
							seg += "\n" + s
						} else {
							seg = s
						}
					} else {
						flush()
						seg = s
					}
				}
			} else {
				rs := []rune(unit)
				for i := 0; i < len(rs); i += maxRunes {
					end := i + maxRunes
					if end > len(rs) {
						end = len(rs)
					}
					segments = append(segments, string(rs[i:end]))
				}
			}
			continue
		}
		if seg == "" {
			seg = unit
			continue
		}
		if len([]rune(seg))+len([]rune(unit))+1 <= maxRunes {
			seg += "\n" + unit
		} else {
			flush()
			seg = unit
		}
	}
	flush()

	if len(segments) == 0 {
		return []string{string([]rune(normalized)[:minRunes])}
	}

	var softened []string
	for _, cur := range segments {
		if len(softened) == 0 {
			softened = append(softened, cur)
			continue
		}
		prev := softened[len(softened)-1]
		if len([]rune(prev)) < minRunes {
			merged := prev + "\n" + cur
			if len([]rune(merged)) <= maxRunes {
				softened[len(softened)-1] = merged
				continue
			}
		}
		softened = append(softened, cur)
	}
	return softened
}

func callMimoTTSAPI(text string, voice string, model string, styleInstruction string) ([]byte, error) {
	apiKey, _ := resolvedMimoAPIKey()
	if apiKey == "" {
		return nil, fmt.Errorf("MiMo API Key 未配置：在「TTS 制作」页面的 MiMo 面板填写并保存即可（保存后立即生效）")
	}

	messages := []map[string]string{}

	if styleInstruction != "" {
		messages = append(messages, map[string]string{
			"role":    "user",
			"content": styleInstruction,
		})
	}

	messages = append(messages, map[string]string{
		"role":    "assistant",
		"content": text,
	})

	ttsModel := "mimo-v2.5-tts"
	if model == "mimo-voicedesign" {
		ttsModel = "mimo-v2.5-tts-voicedesign"
	}

	audioConfig := map[string]string{
		"format": "wav",
	}
	if voice != "" && model != "mimo-voicedesign" {
		audioConfig["voice"] = voice
	}

	payload := map[string]interface{}{
		"model":    ttsModel,
		"messages": messages,
		"audio":    audioConfig,
	}

	jsonData, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("marshal mimo payload failed: %w", err)
	}

	req, err := http.NewRequest("POST", MimoBaseURL+"/chat/completions", bytes.NewReader(jsonData))
	if err != nil {
		return nil, fmt.Errorf("create mimo request failed: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("api-key", apiKey)

	client := &http.Client{Timeout: 300 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mimo API request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read mimo response failed: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("mimo API returned status %d: %s", resp.StatusCode, string(body))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("parse mimo response failed: %w", err)
	}

	if apiErr, ok := result["error"].(map[string]interface{}); ok {
		errMsg := "unknown error"
		if m, ok := apiErr["message"].(string); ok {
			errMsg = m
		}
		return nil, fmt.Errorf("mimo API error: %s", errMsg)
	}

	choices, ok := result["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return nil, fmt.Errorf("mimo API returned no choices")
	}

	choice, ok := choices[0].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("mimo API invalid choice format")
	}

	message, ok := choice["message"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("mimo API invalid message format")
	}

	audio, ok := message["audio"].(map[string]interface{})
	if !ok {
		return nil, fmt.Errorf("mimo API no audio in response")
	}

	audioDataBase64, ok := audio["data"].(string)
	if !ok || audioDataBase64 == "" {
		return nil, fmt.Errorf("mimo API empty audio data")
	}

	audioBytes, err := base64.StdEncoding.DecodeString(audioDataBase64)
	if err != nil {
		return nil, fmt.Errorf("mimo base64 decode failed: %w", err)
	}

	return audioBytes, nil
}

func isMimoModel(model string) bool {
	return model == "mimo-tts" || model == "mimo-voicedesign"
}

func isDoubaoModel(model string) bool {
	return model == "doubao-tts"
}

func callDoubaoTTS(text string, voice string, speed float64) ([]byte, error) {
	if doubaoTTS == nil {
		return nil, fmt.Errorf("豆包TTS模块未初始化，请设置 DOUBAO_COOKIE 环境变量")
	}

	result, err := doubaoTTS.GenerateSpeech(text, voice, speed, 0)
	if err != nil {
		return nil, fmt.Errorf("豆包TTS生成失败: %w", err)
	}

	return result.AudioData, nil
}

func mimoSplitText(text string) []string {
	return smartSplitWithLimit(text, MimoMaxTextLen, 1200)
}

func doubaoSplitText(text string) []string {
	return smartSplitWithLimit(text, DoubaoMaxTextLen, DoubaoMinChunkSize)
}

// splitTextForModel 按模型选择对应的分段策略
func splitTextForModel(text string, model string) []string {
	if isMimoModel(model) {
		return mimoSplitText(text)
	}
	if isDoubaoModel(model) {
		return doubaoSplitText(text)
	}
	return smartSplit(text)
}

func convertWavToMp3(wavData []byte) ([]byte, error) {
	wavPath := filepath.Join(os.TempDir(), uuid.New().String()+".wav")
	mp3Path := filepath.Join(os.TempDir(), uuid.New().String()+".mp3")

	defer os.Remove(wavPath)
	defer os.Remove(mp3Path)

	if err := os.WriteFile(wavPath, wavData, 0644); err != nil {
		return nil, fmt.Errorf("write wav temp file failed: %w", err)
	}

	cmd := exec.Command("ffmpeg", "-y", "-i", wavPath, "-codec:a", "libmp3lame", "-qscale:a", "2", mp3Path)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg convert failed: %w, stderr: %s", err, stderr.String())
	}

	mp3Data, err := os.ReadFile(mp3Path)
	if err != nil {
		return nil, fmt.Errorf("read mp3 temp file failed: %w", err)
	}

	return mp3Data, nil
}

func concatWavFiles(wavParts [][]byte) ([]byte, error) {
	if len(wavParts) == 0 {
		return nil, fmt.Errorf("no wav parts to concatenate")
	}
	if len(wavParts) == 1 {
		return wavParts[0], nil
	}

	var concatList strings.Builder
	tempDir := os.TempDir()
	var tempFiles []string

	for i, part := range wavParts {
		tempFile := filepath.Join(tempDir, uuid.New().String()+".wav")
		tempFiles = append(tempFiles, tempFile)
		if err := os.WriteFile(tempFile, part, 0644); err != nil {
			for _, f := range tempFiles {
				os.Remove(f)
			}
			return nil, fmt.Errorf("write wav part %d failed: %w", i, err)
		}
		concatList.WriteString(fmt.Sprintf("file '%s'\n", strings.ReplaceAll(tempFile, "'", "'\\''")))
	}

	defer func() {
		for _, f := range tempFiles {
			os.Remove(f)
		}
	}()

	listPath := filepath.Join(tempDir, uuid.New().String()+".txt")
	listContent := concatList.String()
	if err := os.WriteFile(listPath, []byte(listContent), 0644); err != nil {
		return nil, fmt.Errorf("write concat list failed: %w", err)
	}
	defer os.Remove(listPath)

	combinedPath := filepath.Join(tempDir, uuid.New().String()+".wav")
	defer os.Remove(combinedPath)

	cmd := exec.Command("ffmpeg", "-y", "-f", "concat", "-safe", "0", "-i", listPath, "-c", "copy", combinedPath)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("ffmpeg concat failed: %w, stderr: %s", err, stderr.String())
	}

	return os.ReadFile(combinedPath)
}

type speechRequest struct {
	Title            string  `json:"title" binding:"required"`
	Text             string  `json:"text" binding:"required"`
	AlbumID          uint    `json:"album_id"`
	NewAlbum         string  `json:"new_album"`
	Speed            float64 `json:"speed"`
	Voice            string  `json:"voice"`
	Model            string  `json:"model"`
	StyleInstruction string  `json:"style_instruction"`
}

func ttsCreateTaskHandler(c *gin.Context) {
	var req speechRequest

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	createSpeechTask(c, req, nil)
}

type pdfJob struct {
	dir      string
	generate func() (string, error)
}

func createSpeechTask(c *gin.Context, req speechRequest, pdf *pdfJob) {
	handedOff := false
	defer func() {
		if pdf != nil && !handedOff {
			os.RemoveAll(pdf.dir)
		}
	}()
	req.Title = truncateRunes(req.Title, maxTitleRunes)
	req.NewAlbum = truncateRunes(req.NewAlbum, maxTitleRunes)
	req.Text = strings.TrimSpace(req.Text)
	if req.Title == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "标题不能为空"})
		return
	}
	if pdf == nil && req.Text == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文本不能为空"})
		return
	}
	if n := len([]rune(req.Text)); n > maxTTSTextRunes {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": fmt.Sprintf("文本过长（%d 字，上限 %d 字），请拆分后分批制作", n, maxTTSTextRunes),
		})
		return
	}
	if req.Model != "" && !isKnownTTSModel(req.Model) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "未知的 TTS 模型: " + req.Model})
		return
	}

	if req.Speed <= 0 {
		req.Speed = TTSSpeed
	}
	if req.Voice == "" {
		req.Voice = TTSVoice
	}
	if req.Model == "" {
		req.Model = "doubao-tts"
	}

	// 并发任务配额：超出时直接拒绝，避免同时跑多个任务把 TTS 端限流/内存打爆
	if !acquireTTSSlot() {
		c.Header("Retry-After", "60")
		c.JSON(http.StatusTooManyRequests, gin.H{
			"error": fmt.Sprintf("已有 %d 个 TTS 任务在跑，请等当前任务完成后再提交", ttsTaskConcurrency),
		})
		return
	}
	slotHeld := true
	defer func() {
		if slotHeld {
			releaseTTSSlot()
		}
	}()

	var albumID uint
	if req.AlbumID > 0 {
		var album models.Album
		if err := db.First(&album, req.AlbumID).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Album not found"})
			return
		}
		albumID = req.AlbumID
	} else if req.NewAlbum != "" {
		album := models.Album{
			Title:     req.NewAlbum,
			CoverPath: DefaultCoverPath,
			CreatedAt: time.Now().Unix(),
			UpdatedAt: time.Now().Unix(),
		}
		if err := db.Create(&album).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create album: " + err.Error()})
			return
		}
		albumID = album.ID
	} else {
		album := models.Album{
			Title:     req.Title,
			CoverPath: DefaultCoverPath,
			CreatedAt: time.Now().Unix(),
			UpdatedAt: time.Now().Unix(),
		}
		if err := db.Create(&album).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create album: " + err.Error()})
			return
		}
		albumID = album.ID
	}

	var chunks []string
	if pdf == nil {
		chunks = splitTextForModel(req.Text, req.Model)
	}

	task := models.TTSTask{
		Title:            req.Title,
		Text:             req.Text,
		AlbumID:          albumID,
		NewAlbum:         req.NewAlbum,
		Speed:            req.Speed,
		Voice:            req.Voice,
		Model:            req.Model,
		StyleInstruction: req.StyleInstruction,
		Status:           "pending",
		TotalChunks:      len(chunks),
		CreatedAt:        time.Now().Unix(),
		UpdatedAt:        time.Now().Unix(),
	}

	if err := db.Create(&task).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create task: " + err.Error()})
		return
	}

	// 配额转交给后台任务，由 processTTSTask 结束时释放
	slotHeld = false
	handedOff = true
	go processTTSTask(task.ID, chunks, pdf)

	c.JSON(http.StatusOK, gin.H{
		"task_id": task.ID,
		"status":  "pending",
		"message": "Task created, processing in background",
	})
}

// joinAudioParts 预分配容量后拼接音频分片，避免反复扩容拷贝
func joinAudioParts(parts [][]byte) []byte {
	total := 0
	for _, p := range parts {
		total += len(p)
	}
	buf := bytes.NewBuffer(make([]byte, 0, total))
	for _, p := range parts {
		buf.Write(p)
	}
	return buf.Bytes()
}

func processTTSTask(taskID uint, chunks []string, pdf *pdfJob) {
	startTask := time.Now()

	// 任务结束时归还并发配额（无论成功、失败还是 panic）
	slotReleased := false
	defer func() {
		if !slotReleased {
			slotReleased = true
			releaseTTSSlot()
		}
	}()

	// 单任务内出现 panic（第三方库/exec 异常）时标记任务失败，避免进程崩溃或任务永久卡在 processing
	defer func() {
		if r := recover(); r != nil {
			msg := fmt.Sprintf("任务处理异常终止: %v", r)
			log.Printf("[TTS] task=%d panic: %v\n%s", taskID, r, debug.Stack())
			appendTaskLog(taskID, msg)
			db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
				"status":     "failed",
				"error":      msg,
				"updated_at": time.Now().Unix(),
			})
		}
	}()

	db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
		"status":     "processing",
		"updated_at": time.Now().Unix(),
	})

	if pdf != nil {
		defer os.RemoveAll(pdf.dir)
		appendTaskLog(taskID, "正在解析 PDF 并生成讲读稿")
		story, err := pdf.generate()
		story = strings.TrimSpace(story)
		if err == nil && (story == "" || len([]rune(story)) > maxTTSTextRunes) {
			err = fmt.Errorf("讲读稿为空或超过 %d 字", maxTTSTextRunes)
		}
		if err == nil {
			var task models.TTSTask
			if err = db.First(&task, taskID).Error; err == nil {
				chunks = splitTextForModel(story, task.Model)
				err = db.Model(&task).Updates(map[string]interface{}{"text": story, "total_chunks": len(chunks), "updated_at": time.Now().Unix()}).Error
			}
		}
		if err != nil {
			msg := "PDF 讲读失败：" + err.Error()
			appendTaskLog(taskID, msg)
			db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{"status": "failed", "error": msg, "updated_at": time.Now().Unix()})
			return
		}
		appendTaskLog(taskID, "讲读稿已保存，准备合成语音")
	}

	workers := ttsChunkConcurrency
	if workers > len(chunks) {
		workers = len(chunks)
	}
	if workers < 1 {
		workers = 1
	}
	appendTaskLog(taskID, fmt.Sprintf("任务开始处理，共 %d 段（%d 线程并发合成）", len(chunks), workers))

	var task models.TTSTask
	if err := db.First(&task, taskID).Error; err != nil {
		return
	}

	// results[idx] 由各自的 goroutine 写入，索引互不相同，无需加锁
	type chunkResult struct {
		audio []byte
		err   error
	}
	results := make([]chunkResult, len(chunks))
	sem := make(chan struct{}, workers)

	var wg sync.WaitGroup
	var completed atomic.Int32

	for i, chunk := range chunks {
		wg.Add(1)
		go func(idx int, chunkText string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			appendTaskLog(taskID, fmt.Sprintf("第 %d/%d 段开始合成（%d 字，模型 %s）", idx+1, len(chunks), len([]rune(chunkText)), task.Model))
			chunkStart := time.Now()

			var audioData []byte
			var err error
			switch {
			case isMimoModel(task.Model):
				audioData, err = callMimoTTSAPI(chunkText, task.Voice, task.Model, task.StyleInstruction)
			case isDoubaoModel(task.Model):
				audioData, err = callDoubaoTTS(chunkText, task.Voice, task.Speed)
			default:
				err = fmt.Errorf("未知的 TTS 模型: %s", task.Model)
			}

			results[idx] = chunkResult{audio: audioData, err: err}
			if err != nil {
				log.Printf("TTS Task %d: chunk %d failed: %v", taskID, idx+1, err)
				appendTaskLog(taskID, fmt.Sprintf("第 %d/%d 段失败: %v", idx+1, len(chunks), err))
			} else {
				appendTaskLog(taskID, fmt.Sprintf("第 %d/%d 段完成（用时 %ds）", idx+1, len(chunks), int(time.Since(chunkStart).Seconds())))
			}

			taskDBMu.Lock()
			if err := db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
				"progress":   completed.Add(1),
				"updated_at": time.Now().Unix(),
			}).Error; err != nil {
				log.Printf("[TTS] 更新任务进度失败 task=%d: %v", taskID, err)
			}
			taskDBMu.Unlock()
		}(i, chunk)
	}
	wg.Wait()

	// 检查是否有失败段
	var firstErr error
	audioParts := make([][]byte, 0, len(results))
	for i, r := range results {
		if r.err != nil {
			if firstErr == nil {
				firstErr = fmt.Errorf("Chunk %d/%d failed: %v", i+1, len(chunks), r.err)
			}
			continue
		}
		audioParts = append(audioParts, r.audio)
	}
	if firstErr != nil {
		appendTaskLog(taskID, fmt.Sprintf("任务失败：%v", firstErr))
		db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
			"status":     "failed",
			"error":      firstErr.Error(),
			"progress":   completed.Load(),
			"updated_at": time.Now().Unix(),
		})
		return
	}

	var combinedAudio []byte
	useWavFallback := false
	if isMimoModel(task.Model) {
		combinedWav, err := concatWavFiles(audioParts)
		if err != nil {
			log.Printf("TTS Task %d: concat wav failed: %v", taskID, err)
			combinedAudio = joinAudioParts(audioParts)
		} else {
			combinedAudio = combinedWav
		}

		log.Printf("TTS Task %d: converting WAV to MP3 (%d bytes)...", taskID, len(combinedAudio))
		mp3Data, err := convertWavToMp3(combinedAudio)
		if err != nil {
			log.Printf("TTS Task %d: wav to mp3 conversion failed: %v, saving as wav", taskID, err)
			useWavFallback = true
		} else {
			combinedAudio = mp3Data
			log.Printf("TTS Task %d: converted to MP3 (%d bytes)", taskID, len(combinedAudio))
		}
	} else {
		combinedAudio = joinAudioParts(audioParts)
	}

	audioExt := ".mp3"
	if useWavFallback {
		audioExt = ".wav"
	}
	filename := uuid.New().String() + audioExt
	audioPath := filepath.Join(dataDir, "audio", filename)
	if err := os.WriteFile(audioPath, combinedAudio, 0644); err != nil {
		appendTaskLog(taskID, "保存音频文件失败: "+err.Error())
		db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
			"status":     "failed",
			"error":      "Failed to save audio file",
			"updated_at": time.Now().Unix(),
		})
		return
	}

	var maxSortOrder int
	db.Model(&models.Chapter{}).Where("album_id = ?", task.AlbumID).Select("COALESCE(MAX(sort_order), -1)").Scan(&maxSortOrder)

	chapter := models.Chapter{
		AlbumID:   task.AlbumID,
		Title:     task.Title,
		FilePath:  fmt.Sprintf("/static/audio/%s", filename),
		SortOrder: maxSortOrder + 1,
		CreatedAt: time.Now().Unix(),
		UpdatedAt: time.Now().Unix(),
	}

	if err := db.Create(&chapter).Error; err != nil {
		appendTaskLog(taskID, "创建章节失败: "+err.Error())
		// 章节落库失败则删除刚写入的音频，避免 data/audio 里堆孤儿文件
		os.Remove(audioPath)
		db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
			"status":     "failed",
			"error":      "Failed to create chapter: " + err.Error(),
			"updated_at": time.Now().Unix(),
		})
		return
	}

	dur := int(time.Since(startTask).Seconds())
	appendTaskLog(taskID, fmt.Sprintf("全部 %d 段合成完成并合并，章节已创建（用时约 %d 分 %d 秒）", len(chunks), dur/60, dur%60))

	db.Model(&models.TTSTask{}).Where("id = ?", taskID).Updates(map[string]interface{}{
		"status":     "completed",
		"chapter_id": chapter.ID,
		"progress":   len(chunks),
		"updated_at": time.Now().Unix(),
	})

	log.Printf("TTS Task %d: completed, chapter_id=%d", taskID, chapter.ID)
}

// appendTaskLog 向任务追加一行带时间戳的处理日志
func appendTaskLog(taskID uint, line string) {
	taskDBMu.Lock()
	defer taskDBMu.Unlock()

	var task models.TTSTask
	if err := db.First(&task, taskID).Error; err != nil {
		return
	}
	newLog := task.Log
	if newLog != "" {
		newLog += "\n"
	}
	newLog += fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), line)
	if err := db.Model(&models.TTSTask{}).Where("id = ?", taskID).Update("log", newLog).Error; err != nil {
		log.Printf("[TTS] 写入任务日志失败 task=%d: %v", taskID, err)
	}
}

// recoverInterruptedTasks 服务重启后恢复未完成的任务（内存中的处理协程会随重启丢失）
//
// 只恢复最近 6 小时内活跃过的任务：更早的任务多半是历史遗留（例如反复启动就崩的场景），
// 每次开机都无条件重跑会让服务一直卡在同一任务上。
func recoverInterruptedTasks() {
	var orphans []models.TTSTask
	if err := db.Where("status IN ?", []string{"pending", "processing"}).Find(&orphans).Error; err != nil {
		log.Printf("[TTS] 恢复未完成任务失败: %v", err)
		return
	}

	cutoff := time.Now().Add(-taskRecoverWindow).Unix()
	for _, t := range orphans {
		if t.Text == "" {
			msg := "服务在 PDF 解析期间重启，请重新上传 PDF"
			appendTaskLog(t.ID, msg)
			db.Model(&t).Updates(map[string]interface{}{"status": "failed", "error": msg, "updated_at": time.Now().Unix()})
			continue
		}
		if t.UpdatedAt < cutoff {
			log.Printf("[TTS] 任务 #%d (%s) 已中断超过 %v，标记失败", t.ID, t.Title, taskRecoverWindow)
			appendTaskLog(t.ID, fmt.Sprintf("任务中断超过 %v，不再自动恢复", taskRecoverWindow))
			db.Model(&models.TTSTask{}).Where("id = ?", t.ID).Updates(map[string]interface{}{
				"status":     "failed",
				"error":      "服务重启导致任务中断（超过自动恢复时限）",
				"updated_at": time.Now().Unix(),
			})
			continue
		}

		if !acquireTTSSlot() {
			log.Printf("[TTS] 任务 #%d 待恢复，但并发配额已满，本次跳过", t.ID)
			continue
		}

		log.Printf("[TTS] 检测到未完成任务 #%d (%s)，自动恢复处理", t.ID, t.Title)
		appendTaskLog(t.ID, "检测到服务重启导致任务中断，自动恢复处理")
		chunks := splitTextForModel(t.Text, t.Model)
		db.Model(&models.TTSTask{}).Where("id = ?", t.ID).Updates(map[string]interface{}{
			"status":       "pending",
			"progress":     0,
			"total_chunks": len(chunks),
			"error":        "",
			"updated_at":   time.Now().Unix(),
		})
		go processTTSTask(t.ID, chunks, nil) // 内部负责归还配额
	}
}

func ttsGetTaskHandler(c *gin.Context) {
	id := c.Param("id")
	var task models.TTSTask
	if err := db.First(&task, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	c.JSON(http.StatusOK, task)
}

func ttsListTasksHandler(c *gin.Context) {
	// 列表只返回概览字段：Text/Log 可能各占几十 KB，20 条一起返回会让轮询变得很重
	var tasks []models.TTSTask
	if err := db.Select("id, title, status, progress, total_chunks, album_id, chapter_id, model, error, created_at, updated_at").
		Order("created_at DESC").Limit(20).Find(&tasks).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, tasks)
}

func ttsModelsHandler(c *gin.Context) {
	models := []map[string]interface{}{
		{
			"id":   "mimo-tts",
			"name": "MiMo TTS 2.5（预置音色）",
			"voices": []map[string]string{
				{"id": "冰糖", "name": "冰糖（中文女）"},
				{"id": "茉莉", "name": "茉莉（中文女）"},
				{"id": "苏打", "name": "苏打（中文男）"},
				{"id": "白桦", "name": "白桦（中文男）"},
				{"id": "Mia", "name": "Mia（英文女）"},
				{"id": "Chloe", "name": "Chloe（英文女）"},
				{"id": "Milo", "name": "Milo（英文男）"},
				{"id": "Dean", "name": "Dean（英文男）"},
			},
			"supports_style":     true,
			"supports_speed":     false,
			"max_text_length":    MimoMaxTextLen,
			"needs_segmentation": false,
		},
		{
			"id":                 "mimo-voicedesign",
			"name":               "MiMo TTS 2.5（音色设计）",
			"voices":             []map[string]string{},
			"supports_style":     true,
			"supports_speed":     false,
			"max_text_length":    MimoMaxTextLen,
			"needs_segmentation": false,
			"style_hint":         "请用自然语言描述你想要的音色，如：一位四十多岁的中年男性，嗓音温暖醇厚，语速适中",
		},
		{
			"id":   "doubao-tts",
			"name": "豆包 TTS（直连）",
			"voices": []map[string]string{
				{"id": "zh_female_wenroutaozi_uranus_bigtts", "name": "温柔桃子（升级版）"},
				{"id": "zh_male_nuanxinshizhe_mars_bigtts", "name": "磁性俊宇（升级版）"},
				{"id": "zh_female_xiaohe_conversation_wvae_bigtts", "name": "阳光甜妹（升级版）"},
				{"id": "zh_female_wenroutaozi_v2_mars_bigtts", "name": "温柔桃子（经典版）"},
				{"id": "zh_female_f261_conversation_wvae_bigtts", "name": "邻家女孩"},
				{"id": "zh_female_sophie_conversation_wvae_bigtts", "name": "魅力苏菲"},
				{"id": "zh_female_yuanqinvyou_wvae_bigtts", "name": "撒娇学妹"},
				{"id": "zh_male_linjiananhai_moon_bigtts", "name": "邻家男孩"},
				{"id": "zh_male_M100_conversation_wvae_bigtts", "name": "悠悠君子"},
				{"id": "zh_male_ahu_conversation_wvae_bigtts", "name": "温暖阿虎"},
				{"id": "zh_male_m286_conversation_wvae_bigtts", "name": "少年梓辛"},
				{"id": "zh_male_qingyiyuxuan_mars_bigtts", "name": "阳光阿辰"},
				{"id": "ICL_c021bc19bf92", "name": "腹黑霸总"},
				{"id": "ICL_e0b9b93ee322", "name": "冷酷霸总"},
				{"id": "zh_male_aojiaobazong_wvae_bigtts", "name": "傲娇霸总"},
				{"id": "ICL_d4d40acd33dd", "name": "霸道总裁"},
				{"id": "zh_male_cheng_mars_bigtts", "name": "温柔子言"},
				{"id": "zh_male_litiebanzi_mars_bigtts", "name": "率性阿哲"},
				{"id": "ICL_df4fc4d1ce4b", "name": "温柔陆辰"},
				{"id": "zh_male_shenyeboke_wvae_bigtts", "name": "深夜播客"},
				{"id": "ICL_6acf86286e24", "name": "甜美小雪"},
				{"id": "ICL_16cd9a58768e", "name": "清冷阿梦"},
				{"id": "zh_male_dongfanghaoran_moon_bigtts", "name": "东方浩然"},
				{"id": "ICL_72afa6c5dc07", "name": "病娇少爷"},
				{"id": "zh_male_junlangxize_mars_bigtts", "name": "清爽男大"},
				{"id": "ICL_9b3bc6941076", "name": "清朗宇澄"},
				{"id": "ICL_932b3f52bf3d", "name": "奶音俊少"},
				{"id": "ICL_5a413fbc14fc", "name": "沉稳皓轩"},
				{"id": "ICL_0ce6ef379e73", "name": "温柔俊彦"},
			},
			"supports_style":     false,
			"supports_speed":     true,
			"max_text_length":    DoubaoMaxTextLen,
			"needs_segmentation": true,
		},
	}
	c.JSON(http.StatusOK, models)
}

func doubaoCookieHandler(c *gin.Context) {
	if doubaoTTS == nil {
		c.JSON(http.StatusOK, gin.H{"has_cookie": false, "cookie_preview": ""})
		return
	}
	config := doubaoTTS.GetConfig()
	cookie := config.Cookie
	preview := ""
	if cookie != "" {
		if len(cookie) > 20 {
			preview = cookie[:10] + "..." + cookie[len(cookie)-10:]
		} else {
			preview = cookie[:len(cookie)/2] + "..."
		}
	}
	c.JSON(http.StatusOK, gin.H{
		"has_cookie":     cookie != "",
		"cookie_preview": preview,
	})
}

func doubaoUpdateCookieHandler(c *gin.Context) {
	var req struct {
		Cookie string `json:"cookie" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Cookie不能为空"})
		return
	}

	if doubaoTTS == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "豆包TTS模块未初始化"})
		return
	}

	doubaoTTS.SetCookie(req.Cookie)

	if err := os.WriteFile(dataPath("doubao_cookie.txt"), []byte(req.Cookie), 0600); err != nil {
		log.Printf("[DoubaoTTS] Cookie保存到文件失败: %v", err)
	} else {
		log.Println("[DoubaoTTS] Cookie已更新并保存")
	}

	c.JSON(http.StatusOK, gin.H{"message": "Cookie更新成功"})
}

func doubaoTestCookieHandler(c *gin.Context) {
	if doubaoTTS == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "豆包TTS模块未初始化"})
		return
	}

	err := doubaoTTS.TestConnection()
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"valid": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"valid": true, "error": ""})
}

func doubaoQRCodeHandler(c *gin.Context) {
	if qrLoginMgr == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "二维码登录模块未初始化"})
		return
	}

	session, err := qrLoginMgr.GetQRCode()
	if err != nil {
		log.Printf("[QRLogin] 获取二维码失败: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": fmt.Sprintf("获取二维码失败: %v", err)})
		return
	}

	expiresIn := 60
	if !session.ExpiresAt.IsZero() {
		expiresIn = int(time.Until(session.ExpiresAt).Seconds())
		if expiresIn < 5 {
			expiresIn = 60
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"data": gin.H{
			"session_id":  session.ID,
			"qr_code_url": session.QRCodeURL,
			"qr_code_img": session.QRCodeImg,
			"expires_in":  expiresIn,
		},
	})
}

func doubaoQRStatusHandler(c *gin.Context) {
	if qrLoginMgr == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "二维码登录模块未初始化"})
		return
	}

	var req struct {
		SessionID string `json:"session_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "session_id不能为空"})
		return
	}

	status, cookies, err := qrLoginMgr.CheckStatus(req.SessionID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if status == "refreshed" {
		// 码已过期但豆包下发了新码，会话已原地续期，把新图回传给前端
		if snap := qrLoginMgr.Snapshot(req.SessionID); snap != nil {
			expiresIn := 60
			if !snap.ExpiresAt.IsZero() {
				if v := int(time.Until(snap.ExpiresAt).Seconds()); v >= 5 {
					expiresIn = v
				}
			}
			c.JSON(http.StatusOK, gin.H{
				"success": true,
				"status":  "refreshed",
				"cookies": "",
				"data": gin.H{
					"session_id":  snap.ID,
					"qr_code_url": snap.QRCodeURL,
					"qr_code_img": snap.QRCodeImg,
					"expires_in":  expiresIn,
				},
			})
			return
		}
	}

	if status == "expired" {
		// 豆包二维码有效期只有 ~60 秒，过期后自动续一个新会话，前端无感换图继续等确认
		if ns, err := qrLoginMgr.GetQRCode(); err == nil {
			expiresIn := 60
			if !ns.ExpiresAt.IsZero() {
				if v := int(time.Until(ns.ExpiresAt).Seconds()); v >= 5 {
					expiresIn = v
				}
			}
			c.JSON(http.StatusOK, gin.H{
				"success": true,
				"status":  "refreshed",
				"cookies": "",
				"data": gin.H{
					"session_id":  ns.ID,
					"qr_code_url": ns.QRCodeURL,
					"qr_code_img": ns.QRCodeImg,
					"expires_in":  expiresIn,
				},
			})
			return
		}
	}

	if status == "confirmed" && cookies != "" {
		if doubaoTTS != nil {
			doubaoTTS.SetCookie(cookies)
			if err := os.WriteFile(dataPath("doubao_cookie.txt"), []byte(cookies), 0600); err != nil {
				log.Printf("[QRLogin] Cookie保存到文件失败: %v", err)
			} else {
				log.Println("[QRLogin] Cookie已自动保存")
			}
		}
		qrLoginMgr.DeleteSession(req.SessionID)
	}

	c.JSON(http.StatusOK, gin.H{
		"success": true,
		"status":  status,
		"cookies": cookies,
	})
}

// audioContentType 按扩展名返回音频 MIME：此前一律标 audio/mpeg，
// 会让 wav/flac/m4a 在部分播放器与下载工具里被错误处理
func audioContentType(ext string) string {
	switch strings.ToLower(ext) {
	case ".mp3":
		return "audio/mpeg"
	case ".wav":
		return "audio/wav"
	case ".m4a", ".m4b":
		return "audio/mp4"
	case ".aac":
		return "audio/aac"
	case ".flac":
		return "audio/flac"
	case ".ogg", ".oga", ".opus":
		return "audio/ogg"
	case ".webm":
		return "audio/webm"
	default:
		return "application/octet-stream"
	}
}

func downloadChapter(c *gin.Context) {
	chapterID := c.Param("id")
	var chapter models.Chapter
	if err := db.First(&chapter, chapterID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chapter not found"})
		return
	}

	if chapter.FilePath == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No audio file for this chapter"})
		return
	}

	filename := filepath.Base(chapter.FilePath)
	srcPath := filepath.Join(dataDir, "audio", filename)

	file, err := os.Open(srcPath)
	if err != nil {
		log.Printf("Failed to open file %s: %v", srcPath, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to open audio file"})
		return
	}
	defer file.Close()

	info, err := file.Stat()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to stat audio file"})
		return
	}

	ext := filepath.Ext(filename)
	downloadFilename := fmt.Sprintf("%s%s", sanitizeFilename(chapter.Title), ext)

	c.Header("Content-Type", audioContentType(ext))
	c.Header("Content-Disposition", contentDispositionFilename(downloadFilename))
	c.Header("Content-Transfer-Encoding", "binary")

	// 用真实 mtime 作为 Last-Modified：此前传 time.Now() 会让缓存与断点续传永远失效
	http.ServeContent(c.Writer, c.Request, downloadFilename, info.ModTime(), file)
}

func downloadChapters(c *gin.Context) {
	var req struct {
		ChapterIDs []uint `json:"chapter_ids" binding:"required"`
		AlbumTitle string `json:"album_title"`
	}

	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if len(req.ChapterIDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No chapters selected"})
		return
	}

	var chapters []models.Chapter
	if err := db.Where("id IN ?", req.ChapterIDs).Find(&chapters).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	zipName := "selected_chapters"
	if req.AlbumTitle != "" {
		zipName = sanitizeFilename(req.AlbumTitle) + "_selected"
	}

	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", contentDispositionFilename(zipName+".zip"))
	c.Header("Content-Transfer-Encoding", "binary")

	zipWriter := zip.NewWriter(c.Writer)
	defer zipWriter.Close()

	for _, chapter := range chapters {
		if chapter.FilePath == "" {
			continue
		}

		filename := filepath.Base(chapter.FilePath)
		srcPath := filepath.Join(dataDir, "audio", filename)

		file, err := os.Open(srcPath)
		if err != nil {
			log.Printf("Failed to open file %s: %v", srcPath, err)
			continue
		}

		ext := filepath.Ext(filename)
		sanitizedTitle := sanitizeFilename(chapter.Title)
		zipFilename := fmt.Sprintf("%s%s", sanitizedTitle, ext)

		w, err := zipWriter.Create(zipFilename)
		if err != nil {
			log.Printf("Failed to create zip entry for %s: %v", zipFilename, err)
			file.Close()
			continue
		}

		if _, err := io.Copy(w, file); err != nil {
			log.Printf("Failed to copy file to zip: %v", err)
		}

		file.Close()
	}
}
