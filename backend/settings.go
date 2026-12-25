package main

// 运行时配置中心
//
// 设计要点：
//   1. 站点品牌（名称/副标题/Logo）与模型凭证（MiMo TTS Key、讲读大模型的端点/模型/Key/提示词）
//      统一存进 SQLite 的 settings 表，后台页面改完立即生效，无需重启容器、也不把密钥写进 .env。
//   2. 读多写少：启动时一次性载入内存缓存，读取走 RLock；写入走乐观 upsert + 更新缓存。
//   3. 密钥只以掩码形式回传给前端（前 6 位 + 尾 4 位），完整值永不离开服务端。
//   4. 环境变量保留为兜底（MIMO_API_KEY），方便容器化部署时用 Secret 注入。

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/listenbook/backend/llmreverse"
	"github.com/listenbook/backend/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	keySiteName           = "site_name"
	keySiteSubtitle       = "site_subtitle"
	keySiteLogo           = "site_logo"
	keyMimoAPIKey         = "mimo_api_key"
	keyLLMProvider        = "llm_provider"
	keyLLMEndpoint        = "llm_endpoint"
	keyLLMModel           = "llm_model"
	keyLLMAPIKey          = "llm_api_key"
	keyDoubaoWebCookie    = "doubao_web_cookie"
	keyDeepSeekWebToken   = "deepseek_web_token"
	keyLLMThinking        = "llm_thinking"
	keyLLMSearch          = "llm_search"
	keyLLMPrompt          = "llm_prompt"
	keyLLMVision          = "llm_vision"
	keyLLMMaxPages        = "llm_max_pages"
	keyMCPToken           = "mcp_token"
	keyMCPPublicBaseURL   = "mcp_public_base_url"
	keyXiaozhiMCPEndpoint = "xiaozhi_mcp_endpoint"

	// 访问控制（后台登录口令）：哈希、开关、是否仍是默认密码、失效版本号
	keyAccessPasswordHash    = "access_password_hash"
	keyAccessPasswordEnabled = "access_password_enabled"
	keyAccessPasswordDefault = "access_password_is_default"
	keyAccessPasswordVersion = "access_password_version"
)

const (
	defaultSiteName     = "我的有声书"
	defaultSiteSubtitle = "自托管有声书"
	// defaultLLMEndpoint / defaultLLMModel 只是让首次配置能一键跑通，可在后台改成任意 OpenAI 兼容端点
	defaultLLMEndpoint = "https://api.xiaomimimo.com/v1"
	defaultLLMModel    = "mimo-v2.6-pro"
	defaultLLMMaxPages = 20
	// defaultPDFPrompt 绘本讲读的默认提示词（后台可改）
	defaultPDFPrompt = "完整的讲一下这个绘本，讲给孩子听，绘本里好多话没有写是谁说的，要加上xx说：。"
)

// MimoConsoleURL 前端「生成 API」按钮跳转的控制台地址
const MimoConsoleURL = "https://platform.xiaomimimo.com/#/console/api-keys"

const (
	brandingURL   = "/static/branding"
	maxLogoSize   = 2 << 20 // Logo ≤ 2MB
	maxPromptRune = 4000    // 提示词上限
)

// clearSecretValue 前端传这个特殊值时表示清空已保存的密钥
// brandingDir 站点 Logo 目录：跟随 DATA_DIR（桌面端指向用户数据目录）
var brandingDir = dataPath("branding")

const clearSecretValue = "__clear__"

var (
	settingsMu    sync.RWMutex
	settingsCache = map[string]string{}
)

func settingsDefaults() map[string]string {
	return map[string]string{
		keySiteName:           defaultSiteName,
		keySiteSubtitle:       defaultSiteSubtitle,
		keySiteLogo:           "",
		keyLLMProvider:        llmreverse.ProviderOpenAI,
		keyLLMEndpoint:        defaultLLMEndpoint,
		keyLLMModel:           defaultLLMModel,
		keyDoubaoWebCookie:    "",
		keyDeepSeekWebToken:   "",
		keyLLMThinking:        "0",
		keyLLMSearch:          "0",
		keyLLMPrompt:          defaultPDFPrompt,
		keyLLMVision:          "1",
		keyLLMMaxPages:        fmt.Sprintf("%d", defaultLLMMaxPages),
		keyMCPToken:           "",
		keyMCPPublicBaseURL:   "",
		keyXiaozhiMCPEndpoint: "",
		// 访问密码首次启动由 initAccessPassword 写入哈希；这里先给出开关默认值
		keyAccessPasswordHash:    "",
		keyAccessPasswordEnabled: "1",
		keyAccessPasswordDefault: "0",
		keyAccessPasswordVersion: "",
	}
}

// loadSettings 启动时把 settings 表载入内存缓存，并把缺失的默认值落库（便于后台直接编辑）
func loadSettings() {
	var rows []models.Setting
	if err := db.Find(&rows).Error; err != nil {
		log.Printf("[settings] 读取配置失败: %v", err)
	}

	existing := make(map[string]bool, len(rows))
	settingsMu.Lock()
	settingsCache = settingsDefaults()
	for _, r := range rows {
		settingsCache[r.Key] = r.Value
		existing[r.Key] = true
	}
	settingsMu.Unlock()

	now := time.Now().Unix()
	for k, v := range settingsDefaults() {
		if existing[k] {
			continue
		}
		if err := db.Create(&models.Setting{Key: k, Value: v, UpdatedAt: now}).Error; err != nil {
			log.Printf("[settings] 写入默认配置 %s 失败: %v", k, err)
		}
	}
	log.Printf("[settings] 已载入 %d 项运行时配置", len(settingsCache))
}

func getSetting(key string) string {
	settingsMu.RLock()
	defer settingsMu.RUnlock()
	return settingsCache[key]
}

func settingBool(key string) bool {
	v := strings.ToLower(strings.TrimSpace(getSetting(key)))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func settingInt(key string, fallback int) int {
	v := strings.TrimSpace(getSetting(key))
	if v == "" {
		return fallback
	}
	var n int
	if _, err := fmt.Sscanf(v, "%d", &n); err != nil {
		return fallback
	}
	return n
}

// setSetting 写入单个配置（不存在则插入），并同步内存缓存
func setSetting(key, value string) error {
	if err := db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "key"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
	}).Create(&models.Setting{Key: key, Value: value, UpdatedAt: time.Now().Unix()}).Error; err != nil {
		return err
	}
	settingsMu.Lock()
	settingsCache[key] = value
	settingsMu.Unlock()
	return nil
}

// setSettings 批量写入，全部成功才更新缓存
func setSettings(pairs map[string]string) error {
	if len(pairs) == 0 {
		return nil
	}
	if err := db.Transaction(func(tx *gorm.DB) error {
		now := time.Now().Unix()
		for k, v := range pairs {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "key"}},
				DoUpdates: clause.AssignmentColumns([]string{"value", "updated_at"}),
			}).Create(&models.Setting{Key: k, Value: v, UpdatedAt: now}).Error; err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	settingsMu.Lock()
	for k, v := range pairs {
		settingsCache[k] = v
	}
	settingsMu.Unlock()
	return nil
}

// ---- 密钥解析：设置页优先，环境变量兜底 ----

func resolvedMimoAPIKey() (string, string) {
	if v := strings.TrimSpace(getSetting(keyMimoAPIKey)); v != "" {
		return v, "settings"
	}
	if v := strings.TrimSpace(os.Getenv("MIMO_API_KEY")); v != "" {
		return v, "env"
	}
	return "", ""
}

func resolvedLLMProvider() string {
	switch strings.ToLower(strings.TrimSpace(getSetting(keyLLMProvider))) {
	case llmreverse.ProviderDoubaoWeb:
		return llmreverse.ProviderDoubaoWeb
	case llmreverse.ProviderDeepSeekWeb:
		return llmreverse.ProviderDeepSeekWeb
	default:
		return llmreverse.ProviderOpenAI
	}
}

// resolvedSharedDoubaoCookie 读取「豆包 TTS」已保存的 Cookie（与豆包网页 LLM 共用登录态）
func resolvedSharedDoubaoCookie() (string, string) {
	if doubaoTTS != nil {
		if c := strings.TrimSpace(doubaoTTS.GetConfig().Cookie); c != "" {
			return c, "doubao_tts"
		}
	}
	if v := strings.TrimSpace(os.Getenv("DOUBAO_COOKIE")); v != "" {
		return v, "env"
	}
	if b, err := os.ReadFile(dataPath("doubao_cookie.txt")); err == nil {
		if c := strings.TrimSpace(string(b)); c != "" {
			return c, "file"
		}
	}
	return "", ""
}

// resolvedDoubaoWebCookie 豆包网页 LLM Cookie：专用 Cookie 优先，留空复用豆包 TTS Cookie
func resolvedDoubaoWebCookie() (string, string) {
	if v := strings.TrimSpace(getSetting(keyDoubaoWebCookie)); v != "" {
		return v, "settings"
	}
	return resolvedSharedDoubaoCookie()
}

func resolvedDeepSeekWebToken() (string, string) {
	if v := strings.TrimSpace(getSetting(keyDeepSeekWebToken)); v != "" {
		return v, "settings"
	}
	return "", ""
}

// llmRuntimeConfig 一次讲读/测试调用的完整解析配置（不同渠道的凭据独立解析，绝不混用）
type llmRuntimeConfig struct {
	Provider  string
	Endpoint  string
	Model     string
	APIKey    string
	KeySource string
	Thinking  bool
	Search    bool
}

func resolvedLLMRuntimeConfig() llmRuntimeConfig {
	provider := resolvedLLMProvider()
	switch provider {
	case llmreverse.ProviderDoubaoWeb:
		model := resolvedLLMModel()
		switch strings.ToLower(model) {
		case "", "mimo-v2.6-pro", "deepseek-web":
			model = "doubao-fast"
		}
		cookie, src := resolvedDoubaoWebCookie()
		return llmRuntimeConfig{
			Provider:  provider,
			Endpoint:  llmreverse.DoubaoBaseURL,
			Model:     model,
			APIKey:    cookie,
			KeySource: src,
			Thinking:  strings.EqualFold(model, "doubao-think"),
		}
	case llmreverse.ProviderDeepSeekWeb:
		token, src := resolvedDeepSeekWebToken()
		return llmRuntimeConfig{
			Provider:  provider,
			Endpoint:  llmreverse.DeepSeekBaseURL,
			Model:     "deepseek-web",
			APIKey:    token,
			KeySource: src,
			Thinking:  settingBool(keyLLMThinking),
			Search:    settingBool(keyLLMSearch),
		}
	default:
		key, src := resolvedLLMAPIKey()
		return llmRuntimeConfig{
			Provider:  llmreverse.ProviderOpenAI,
			Endpoint:  resolvedLLMEndpoint(),
			Model:     resolvedLLMModel(),
			APIKey:    key,
			KeySource: src,
		}
	}
}

// resolvedLLMAPIKey 讲读大模型的 Key（仅 OpenAI 兼容渠道）：单独配置优先，未配置时复用 MiMo Key
func resolvedLLMAPIKey() (string, string) {
	if v := strings.TrimSpace(getSetting(keyLLMAPIKey)); v != "" {
		return v, "settings"
	}
	if v, _ := resolvedMimoAPIKey(); v != "" {
		return v, "mimo"
	}
	return "", ""
}

func resolvedLLMEndpoint() string {
	return strings.TrimRight(strings.TrimSpace(getSetting(keyLLMEndpoint)), "/")
}

func resolvedLLMModel() string {
	return strings.TrimSpace(getSetting(keyLLMModel))
}

func resolvedPDFPrompt() string {
	if v := strings.TrimSpace(getSetting(keyLLMPrompt)); v != "" {
		return v
	}
	return defaultPDFPrompt
}

func resolvedMCPToken() (string, string) {
	if v := strings.TrimSpace(getSetting(keyMCPToken)); v != "" {
		return v, "settings"
	}
	if v := strings.TrimSpace(os.Getenv("MCP_TOKEN")); v != "" {
		return v, "env"
	}
	return "", ""
}

func resolvedMCPPublicBaseURL() (string, string) {
	if v := strings.TrimRight(strings.TrimSpace(getSetting(keyMCPPublicBaseURL)), "/"); v != "" {
		return v, "settings"
	}
	if v := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_BASE_URL")), "/"); v != "" {
		return v, "env"
	}
	return "", ""
}

func resolvedXiaozhiMCPEndpoint() (string, string) {
	if v := strings.TrimSpace(getSetting(keyXiaozhiMCPEndpoint)); v != "" {
		return v, "settings"
	}
	if v := strings.TrimSpace(os.Getenv("XIAOZHI_MCP_ENDPOINT")); v != "" {
		return v, "env"
	}
	return "", ""
}

// maskSecret 展示用掩码：保留头尾，中间打码，避免后台页面泄露完整密钥
func maskSecret(s string) string {
	if s == "" {
		return ""
	}
	r := []rune(s)
	if len(r) <= 10 {
		return strings.Repeat("*", len(r))
	}
	return string(r[:6]) + strings.Repeat("*", 6) + string(r[len(r)-4:])
}

// maskURLSecret 对包含鉴权参数的 URL 做脱敏（如 wss://api.xiaozhi.me/mcp/?token=...）
func maskURLSecret(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return maskSecret(trimmed)
	}
	if u.User != nil {
		if _, hasPwd := u.User.Password(); hasPwd {
			u.User = url.UserPassword(u.User.Username(), "******")
		}
	}
	if u.RawQuery != "" {
		parts := strings.Split(u.RawQuery, "&")
		for i, part := range parts {
			k, v, hasEq := strings.Cut(part, "=")
			if !hasEq || v == "" {
				continue
			}
			val := v
			if unescaped, err := url.QueryUnescape(v); err == nil && unescaped != "" {
				val = unescaped
			}
			parts[i] = k + "=" + maskSecret(val)
		}
		u.RawQuery = strings.Join(parts, "&")
	}
	if u.Fragment != "" {
		u.Fragment = maskSecret(u.Fragment)
	}
	return u.String()
}

// ---- HTTP 接口 ----

// publicSiteHandler 公开的站点品牌信息（首页/布局页读取，不需要登录）
func publicSiteHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"site_name":     getSetting(keySiteName),
		"site_subtitle": getSetting(keySiteSubtitle),
		"site_logo":     getSetting(keySiteLogo),
	})
}

func settingsResponse() gin.H {
	mimoKey, mimoSource := resolvedMimoAPIKey()
	llmKey, llmSource := resolvedLLMAPIKey()
	mcpToken, mcpTokenSource := resolvedMCPToken()
	publicBaseURL, publicBaseURLSource := resolvedMCPPublicBaseURL()
	xiaozhiEndpoint, xiaozhiEndpointSource := resolvedXiaozhiMCPEndpoint()
	return gin.H{
		"site_name":                    getSetting(keySiteName),
		"site_subtitle":                getSetting(keySiteSubtitle),
		"site_logo":                    getSetting(keySiteLogo),
		"mimo_console_url":             MimoConsoleURL,
		"mimo_api_key_set":             mimoKey != "",
		"mimo_api_key_preview":         maskSecret(mimoKey),
		"mimo_api_key_source":          mimoSource,
		"llm_provider":                 resolvedLLMProvider(),
		"llm_endpoint":                 getSetting(keyLLMEndpoint),
		"llm_model":                    getSetting(keyLLMModel),
		"llm_api_key_set":              llmKey != "",
		"llm_api_key_preview":          maskSecret(llmKey),
		"llm_api_key_source":           llmSource,
		"doubao_web_cookie_set":        strings.TrimSpace(getSetting(keyDoubaoWebCookie)) != "",
		"doubao_web_cookie_preview":    maskSecret(getSetting(keyDoubaoWebCookie)),
		"doubao_shared_cookie_set":     func() bool { c, _ := resolvedSharedDoubaoCookie(); return c != "" }(),
		"deepseek_web_token_set":       strings.TrimSpace(getSetting(keyDeepSeekWebToken)) != "",
		"deepseek_web_token_preview":   maskSecret(getSetting(keyDeepSeekWebToken)),
		"llm_thinking":                 settingBool(keyLLMThinking),
		"llm_search":                   settingBool(keyLLMSearch),
		"llm_prompt":                   getSetting(keyLLMPrompt),
		"llm_prompt_default":           defaultPDFPrompt,
		"llm_vision":                   settingBool(keyLLMVision),
		"llm_max_pages":                settingInt(keyLLMMaxPages, defaultLLMMaxPages),
		"mcp_token_set":                mcpToken != "",
		"mcp_token_preview":            maskSecret(mcpToken),
		"mcp_token_source":             mcpTokenSource,
		"mcp_public_base_url":          publicBaseURL,
		"mcp_public_base_url_source":   publicBaseURLSource,
		"xiaozhi_mcp_endpoint_set":     xiaozhiEndpoint != "",
		"xiaozhi_mcp_endpoint_preview": maskURLSecret(xiaozhiEndpoint),
		"xiaozhi_mcp_endpoint_source":  xiaozhiEndpointSource,
		"xiaozhi_mcp_status":           xiaozhiBridge.Status(),
		"access_password_enabled":      accessPasswordRequired(),
		"access_password_is_default":   accessPasswordIsDefault(),
		"access_password_default":      defaultAccessPassword,
		"defaults": gin.H{
			"site_name":     defaultSiteName,
			"site_subtitle": defaultSiteSubtitle,
			"llm_provider":  llmreverse.ProviderOpenAI,
			"llm_endpoint":  defaultLLMEndpoint,
			"llm_model":     defaultLLMModel,
			"llm_prompt":    defaultPDFPrompt,
			"llm_vision":    true,
			"llm_max_pages": defaultLLMMaxPages,
		},
	}
}

func adminGetSettingsHandler(c *gin.Context) {
	c.JSON(http.StatusOK, settingsResponse())
}

type settingsUpdatePayload struct {
	SiteName           *string `json:"site_name"`
	SiteSubtitle       *string `json:"site_subtitle"`
	MimoAPIKey         *string `json:"mimo_api_key"`
	LLMProvider        *string `json:"llm_provider"`
	LLMEndpoint        *string `json:"llm_endpoint"`
	DoubaoWebCookie    *string `json:"doubao_web_cookie"`
	DeepSeekWebToken   *string `json:"deepseek_web_token"`
	LLMThinking        *bool   `json:"llm_thinking"`
	LLMSearch          *bool   `json:"llm_search"`
	LLMModel           *string `json:"llm_model"`
	LLMAPIKey          *string `json:"llm_api_key"`
	LLMPrompt          *string `json:"llm_prompt"`
	LLMVision          *bool   `json:"llm_vision"`
	LLMMaxPages        *int    `json:"llm_max_pages"`
	MCPToken           *string `json:"mcp_token"`
	MCPPublicBaseURL   *string `json:"mcp_public_base_url"`
	XiaozhiMCPEndpoint *string `json:"xiaozhi_mcp_endpoint"`
}

// secretUpdate 解析密钥字段的三种语义：不传=保持不变，空串=保持不变，__clear__=清空
func secretUpdate(v *string) (changed bool, value string) {
	if v == nil {
		return false, ""
	}
	s := strings.TrimSpace(*v)
	switch {
	case s == "":
		return false, ""
	case s == clearSecretValue:
		return true, ""
	default:
		return true, s
	}
}

func adminUpdateSettingsHandler(c *gin.Context) {
	var req settingsUpdatePayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数解析失败: " + err.Error()})
		return
	}

	pairs := map[string]string{}

	if req.SiteName != nil {
		name := strings.TrimSpace(*req.SiteName)
		if name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "网站名称不能为空"})
			return
		}
		pairs[keySiteName] = truncateRunes(name, 40)
	}
	if req.SiteSubtitle != nil {
		pairs[keySiteSubtitle] = truncateRunes(strings.TrimSpace(*req.SiteSubtitle), 80)
	}
	if req.LLMProvider != nil {
		p := strings.ToLower(strings.TrimSpace(*req.LLMProvider))
		switch p {
		case llmreverse.ProviderOpenAI, llmreverse.ProviderDoubaoWeb, llmreverse.ProviderDeepSeekWeb:
			pairs[keyLLMProvider] = p
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "不支持的 LLM 渠道，可选 openai / doubao_web / deepseek_web"})
			return
		}
	}
	if req.LLMThinking != nil {
		if *req.LLMThinking {
			pairs[keyLLMThinking] = "1"
		} else {
			pairs[keyLLMThinking] = "0"
		}
	}
	if req.LLMSearch != nil {
		if *req.LLMSearch {
			pairs[keyLLMSearch] = "1"
		} else {
			pairs[keyLLMSearch] = "0"
		}
	}
	if req.LLMEndpoint != nil {
		endpoint := strings.TrimRight(strings.TrimSpace(*req.LLMEndpoint), "/")
		if endpoint != "" {
			u, err := url.Parse(endpoint)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "端点必须是 http(s) 开头的完整地址，如 https://api.xiaomimimo.com/v1"})
				return
			}
		}
		pairs[keyLLMEndpoint] = endpoint
	}
	if req.LLMModel != nil {
		pairs[keyLLMModel] = truncateRunes(strings.TrimSpace(*req.LLMModel), 120)
	}
	if req.LLMPrompt != nil {
		prompt := strings.TrimSpace(*req.LLMPrompt)
		pairs[keyLLMPrompt] = truncateRunes(prompt, maxPromptRune)
	}
	if req.LLMVision != nil {
		if *req.LLMVision {
			pairs[keyLLMVision] = "1"
		} else {
			pairs[keyLLMVision] = "0"
		}
	}
	if req.LLMMaxPages != nil {
		n := *req.LLMMaxPages
		if n < 1 || n > 60 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "页面图片上限必须在 1~60 之间"})
			return
		}
		pairs[keyLLMMaxPages] = fmt.Sprintf("%d", n)
	}

	// 密钥单独处理：显式清空 / 覆盖，未提供则保持不变
	if changed, v := secretUpdate(req.MimoAPIKey); changed {
		pairs[keyMimoAPIKey] = v
	}
	if changed, v := secretUpdate(req.LLMAPIKey); changed {
		pairs[keyLLMAPIKey] = v
	}
	if changed, v := secretUpdate(req.DoubaoWebCookie); changed {
		if v != "" {
			cleaned, err := llmreverse.CleanDoubaoCookie(v)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
			pairs[keyDoubaoWebCookie] = truncateRunes(cleaned, 12000)
		} else {
			pairs[keyDoubaoWebCookie] = ""
		}
	}
	if changed, v := secretUpdate(req.DeepSeekWebToken); changed {
		if v != "" {
			token := llmreverse.NormalizeDeepSeekToken(v)
			if token == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "DeepSeek userToken 解析后为空"})
				return
			}
			pairs[keyDeepSeekWebToken] = truncateRunes(token, 4096)
		} else {
			pairs[keyDeepSeekWebToken] = ""
		}
	}
	if req.MCPPublicBaseURL != nil {
		base := strings.TrimRight(strings.TrimSpace(*req.MCPPublicBaseURL), "/")
		if base != "" {
			u, err := url.Parse(base)
			if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "对外访问地址必须是 http(s) 开头的完整地址，如 https://book.example.com"})
				return
			}
		}
		pairs[keyMCPPublicBaseURL] = truncateRunes(base, 500)
	}
	if changed, v := secretUpdate(req.MCPToken); changed {
		pairs[keyMCPToken] = truncateRunes(v, 300)
	}
	xiaozhiChanged := false
	if changed, v := secretUpdate(req.XiaozhiMCPEndpoint); changed {
		if v != "" {
			u, err := url.Parse(v)
			if err != nil || (u.Scheme != "ws" && u.Scheme != "wss") || u.Host == "" {
				c.JSON(http.StatusBadRequest, gin.H{"error": "小智 MCP 接入点必须是 ws:// 或 wss:// 开头的完整 WebSocket 地址"})
				return
			}
		}
		pairs[keyXiaozhiMCPEndpoint] = truncateRunes(v, 2000)
		xiaozhiChanged = true
	}

	if err := setSettings(pairs); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存配置失败: " + err.Error()})
		return
	}
	if xiaozhiChanged {
		ep, _ := resolvedXiaozhiMCPEndpoint()
		xiaozhiBridge.Reconfigure(ep)
	}
	c.JSON(http.StatusOK, settingsResponse())
}

// adminGenerateMCPTokenHandler 生成新的 MCP 专用访问令牌（明文仅在本次响应返回一次）
func adminGenerateMCPTokenHandler(c *gin.Context) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成随机令牌失败: " + err.Error()})
		return
	}
	token := "lb_mcp_" + hex.EncodeToString(b)
	if err := setSetting(keyMCPToken, token); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存 MCP Token 失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token":    token,
		"settings": settingsResponse(),
	})
}

func adminGetMCPStatusHandler(c *gin.Context) {
	c.JSON(http.StatusOK, xiaozhiBridge.Status())
}

func adminReconnectXiaozhiHandler(c *gin.Context) {
	ep, _ := resolvedXiaozhiMCPEndpoint()
	if ep == "" {
		c.JSON(http.StatusOK, gin.H{
			"ok":     false,
			"error":  "尚未配置小智 MCP 接入点",
			"status": xiaozhiBridge.Status(),
		})
		return
	}
	xiaozhiBridge.ReconnectNow()
	c.JSON(http.StatusOK, gin.H{
		"ok":     true,
		"status": xiaozhiBridge.Status(),
	})
}

var allowedBrandingExts = map[string]bool{
	".png": true, ".jpg": true, ".jpeg": true, ".webp": true, ".gif": true, ".svg": true,
}

// adminUploadLogoHandler 上传站点 Logo，落到 data/branding/ 并由 /static/branding 提供访问
func adminUploadLogoHandler(c *gin.Context) {
	file, err := c.FormFile("logo")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请选择要上传的 Logo 文件"})
		return
	}
	if file.Size > maxLogoSize {
		c.JSON(http.StatusBadRequest, gin.H{"error": fmt.Sprintf("Logo 过大（上限 %dMB）", maxLogoSize>>20)})
		return
	}
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedBrandingExts[ext] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "只支持 png / jpg / webp / gif / svg"})
		return
	}

	opened, err := file.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "读取上传文件失败"})
		return
	}
	head := make([]byte, 512)
	n, _ := io.ReadFull(opened, head)
	opened.Close()
	head = head[:n]

	if ext == ".svg" {
		// SVG 是文本，用内容嗅探代替魔数，避免把任意文件改名成 .svg 存进来
		s := strings.ToLower(string(head))
		if !strings.Contains(s, "<svg") && !strings.Contains(s, "<?xml") {
			c.JSON(http.StatusBadRequest, gin.H{"error": "SVG 内容不合法"})
			return
		}
	} else if !magicMatches(head, ext) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "文件内容与扩展名不符"})
		return
	}

	if err := os.MkdirAll(brandingDir, 0755); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建 Logo 目录失败: " + err.Error()})
		return
	}

	filename := "logo-" + uuid.New().String() + ext
	dst := filepath.Join(brandingDir, filename)
	if err := c.SaveUploadedFile(file, dst); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存 Logo 失败: " + err.Error()})
		return
	}

	old := getSetting(keySiteLogo)
	if err := setSetting(keySiteLogo, brandingURL+"/"+filename); err != nil {
		os.Remove(dst)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存配置失败: " + err.Error()})
		return
	}
	removeBrandingFile(old)

	c.JSON(http.StatusOK, settingsResponse())
}

// adminDeleteLogoHandler 恢复默认 Logo（清空自定义站点 Logo）
func adminDeleteLogoHandler(c *gin.Context) {
	old := getSetting(keySiteLogo)
	if err := setSetting(keySiteLogo, ""); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存配置失败: " + err.Error()})
		return
	}
	removeBrandingFile(old)
	c.JSON(http.StatusOK, settingsResponse())
}

// removeBrandingFile 只清理 branding 目录下的旧文件，路径来自配置时先做 Base 收敛防目录穿越
func removeBrandingFile(p string) {
	if !strings.HasPrefix(p, brandingURL+"/") {
		return
	}
	name := filepath.Base(p)
	if name == "." || name == "/" || name == "" {
		return
	}
	if err := os.Remove(filepath.Join(brandingDir, name)); err != nil && !os.IsNotExist(err) {
		log.Printf("[settings] 清理旧 Logo 失败 %s: %v", name, err)
	}
}

// adminTestLLMHandler 用最小请求验证当前所选渠道的模型配置
func adminTestLLMHandler(c *gin.Context) {
	cfg := resolvedLLMRuntimeConfig()
	switch cfg.Provider {
	case llmreverse.ProviderDoubaoWeb:
		if cfg.APIKey == "" {
			c.JSON(http.StatusOK, gin.H{"ok": false, "error": "豆包 Cookie 未配置：请粘贴含 sessionid 的 Cookie，或先在 TTS 页完成豆包扫码登录"})
			return
		}
	case llmreverse.ProviderDeepSeekWeb:
		if cfg.APIKey == "" {
			c.JSON(http.StatusOK, gin.H{"ok": false, "error": "DeepSeek userToken 未配置：请在设置页粘贴 localStorage.userToken"})
			return
		}
	default:
		switch {
		case cfg.Endpoint == "":
			c.JSON(http.StatusOK, gin.H{"ok": false, "error": "端点未配置"})
			return
		case cfg.APIKey == "":
			c.JSON(http.StatusOK, gin.H{"ok": false, "error": "API Key 未配置（可复用 MiMo Key）"})
			return
		}
	}
	if cfg.Model == "" {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": "模型未配置"})
		return
	}

	reply, err := callLLMChat(cfg, "只回复两个字：可用", "", nil, nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"ok": false, "error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "reply": truncateRunes(reply, 120), "provider": cfg.Provider, "model": cfg.Model})
}

// ---- MiMo TTS 密钥（TTS 页面内直接填写，与设置页共用同一份存储） ----

func mimoKeyHandler(c *gin.Context) {
	key, source := resolvedMimoAPIKey()
	c.JSON(http.StatusOK, gin.H{
		"api_key_set":     key != "",
		"api_key_preview": maskSecret(key),
		"source":          source,
		"console_url":     MimoConsoleURL,
	})
}

func mimoKeyUpdateHandler(c *gin.Context) {
	var req struct {
		APIKey string `json:"api_key"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数解析失败"})
		return
	}
	value := strings.TrimSpace(req.APIKey)
	if value == clearSecretValue {
		value = ""
	} else if value == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "API Key 不能为空"})
		return
	}
	if err := setSetting(keyMimoAPIKey, truncateRunes(value, 300)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败: " + err.Error()})
		return
	}
	key, source := resolvedMimoAPIKey()
	c.JSON(http.StatusOK, gin.H{
		"api_key_set":     key != "",
		"api_key_preview": maskSecret(key),
		"source":          source,
		"console_url":     MimoConsoleURL,
	})
}

// mimoKeyTestHandler 用 /models 列表验证 Key 是否可用（不产生合成费用）
func mimoKeyTestHandler(c *gin.Context) {
	key, _ := resolvedMimoAPIKey()
	if key == "" {
		c.JSON(http.StatusOK, gin.H{"valid": false, "error": "尚未配置 API Key"})
		return
	}

	req, err := http.NewRequest("GET", MimoBaseURL+"/models", nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"valid": false, "error": err.Error()})
		return
	}
	req.Header.Set("api-key", key)
	req.Header.Set("Authorization", "Bearer "+key)

	client := &http.Client{Timeout: 20 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"valid": false, "error": "请求失败: " + err.Error()})
		return
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))

	if resp.StatusCode == http.StatusOK {
		c.JSON(http.StatusOK, gin.H{"valid": true, "error": ""})
		return
	}
	c.JSON(http.StatusOK, gin.H{"valid": false, "error": fmt.Sprintf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))})
}
