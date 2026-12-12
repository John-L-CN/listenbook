package main

// 浏览器扫码登录（可选能力）
//
// 豆包 passport 对「裸 HTTP 客户端」扫码确认会返回 2046（account_flow=verify，要求二次身份验证），
// 因此纯 HTTP 的扫码流程在生产环境常常拿不到会话 Cookie。
// 这里把登录动作交给 browser-login sidecar（真实 Chromium + Playwright），
// 由浏览器完成扫码登录并把 Cookie 回写到 /api/tts/doubao/cookie。
//
// sidecar 通过环境变量 BROWSER_QR_URL 指定（如 http://browser-login:8099）；
// 未设置时相关接口返回 503，前端自动隐藏该入口。

import (
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// BrowserQRURL 浏览器扫码 sidecar 地址；为空表示未启用
var BrowserQRURL = resolveBrowserQRURL()

func resolveBrowserQRURL() string {
	if v := strings.TrimSpace(os.Getenv("BROWSER_QR_URL")); v != "" {
		return strings.TrimRight(v, "/")
	}
	return ""
}

func browserQREnabled() bool { return BrowserQRURL != "" }

// 启动浏览器要 goto + 等二维码渲染，实测 30~70 秒；超时留足余量，
// 前端 api.js 对该接口也放宽到 180 秒，两侧必须一致才不至于误报失败
var browserQRClient = &http.Client{Timeout: 180 * time.Second}

type browserQRState struct {
	Session string `json:"session"`
	Status  string `json:"status"`
	Note    string `json:"note"`
	Error   string `json:"error"`
	QRPNG   string `json:"qr_png"`
}

// browserQRCall 调用 sidecar 接口，返回解析后的状态
func browserQRCall(method, path string) (*browserQRState, error) {
	req, err := http.NewRequest(method, BrowserQRURL+path, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := browserQRClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("browser-login 服务不可达: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}
	var st browserQRState
	if err := json.Unmarshal(body, &st); err != nil {
		return nil, fmt.Errorf("browser-login 返回无法解析: %s", browserQRTruncate(string(body), 160))
	}
	if resp.StatusCode >= 400 {
		msg := st.Error
		if msg == "" {
			msg = browserQRTruncate(string(body), 160)
		}
		return &st, fmt.Errorf("%s", msg)
	}
	return &st, nil
}

func browserQRRespond(c *gin.Context, st *browserQRState) {
	payload := gin.H{
		"success": true,
		"status":  st.Status,
		"session": st.Session,
		"note":    st.Note,
	}
	if st.QRPNG != "" {
		payload["qr_code_img"] = "data:image/png;base64," + st.QRPNG
	}
	c.JSON(http.StatusOK, payload)
}

func browserQRStartHandler(c *gin.Context) {
	if !browserQREnabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "浏览器扫码未启用：请启动 browser-login 服务并设置 BROWSER_QR_URL"})
		return
	}
	st, err := browserQRCall(http.MethodGet, "/start")
	if err != nil {
		log.Printf("[BrowserQR] 启动失败: %v", err)
		c.JSON(http.StatusBadGateway, gin.H{"error": "启动浏览器扫码失败: " + err.Error()})
		return
	}
	log.Printf("[BrowserQR] 会话已启动: %s", st.Session)
	browserQRRespond(c, st)
}

func browserQRStatusHandler(c *gin.Context) {
	if !browserQREnabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "浏览器扫码未启用"})
		return
	}
	var req struct {
		Session string `json:"session"`
	}
	_ = c.ShouldBindJSON(&req)
	path := "/status"
	if req.Session != "" {
		path += "?session=" + url.QueryEscape(req.Session)
	}
	st, err := browserQRCall(http.MethodGet, path)
	if err != nil {
		if st != nil {
			// 会话失效等可预期的错误：把状态原样告诉前端
			browserQRRespond(c, st)
			return
		}
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	if st.Status == "confirmed" {
		log.Printf("[BrowserQR] 登录成功，Cookie 已由 sidecar 写入")
	}
	browserQRRespond(c, st)
}

func browserQRCancelHandler(c *gin.Context) {
	if !browserQREnabled() {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "浏览器扫码未启用"})
		return
	}
	if _, err := browserQRCall(http.MethodPost, "/stop"); err != nil {
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// browserQREnabledHandler 前端用于判断是否展示「浏览器扫码」入口
func browserQREnabledHandler(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"enabled": browserQREnabled()})
}

func browserQRTruncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
