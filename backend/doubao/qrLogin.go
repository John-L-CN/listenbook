// Provenance: the QR-login flow in this file is ListenBook's own implementation
// for Doubao's TT Account SDK 4.1.x endpoints (get_qrcode / check_qrconnect).
// It does not come from the old DoBao-TTS-Win bridge or callmerio/doubao-tts.

package doubao

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// 豆包 passport 新版扫码登录接口（TT Account SDK 4.1.x）
	qrGetURL   = "https://www.doubao.com/passport/web/get_qrcode/"
	qrCheckURL = "https://www.doubao.com/passport/web/check_qrconnect/"
	ttwidURL   = "https://www.doubao.com/ttwid/register/"
	qrAid      = "497858"
	qrSDKVer   = "4.1.5-beta.0"
	qrSDKType  = "normal"
	qrPCa      = "4.0.17"
	qrPCaReal  = "1.0.0.874"
	qrReferer  = "https://www.doubao.com/chat/"

	// 二维码实际有效期约 60 秒（get_qrcode 返回 expire_time）
	sessionExpiry = 90 * time.Second
	// 码过期后的宽限期：手机扫码确认常晚于 60 秒，期间继续轮询等 confirm
	qrGracePeriod = 150 * time.Second
)

type QRSession struct {
	ID        string    `json:"id"`
	Token     string    `json:"token"`
	QRCodeURL string    `json:"qr_code_url"`
	QRCodeImg string    `json:"qr_code_img"` // data:image/png;base64,...
	VerifyFp  string    `json:"verify_fp"`
	CSRFToken string    `json:"csrf_token"`
	DeviceID  string    `json:"device_id"`
	CreatedAt time.Time `json:"created_at"`
	ExpiresAt time.Time `json:"expires_at"`
	Status    string    `json:"status"` // pending, scanned, confirmed, expired
	Cookies   string    `json:"cookies"`

	// LastRawStatus 记录上一次 check_qrconnect 返回的原始 status，用于状态变化日志
	LastRawStatus string `json:"last_raw_status"`
	// GraceUntil 二维码过期后的宽限期：手机端确认往往晚于 60 秒码有效期，
	// 在宽限期内继续向豆包轮询，避免「手机确认了但网页已停止轮询」
	GraceUntil time.Time `json:"grace_until"`

	cookieJar map[string]string
}

type QRLoginManager struct {
	sessions map[string]*QRSession
	mu       sync.Mutex

	ttwid     string
	ttwidTime time.Time
	client    *http.Client
}

func NewQRLoginManager() *QRLoginManager {
	// 直连豆包 passport 接口：显式禁用环境代理（容器内可能残留不可达的
	// HTTP_PROXY/HTTPS_PROXY 环境变量，如 127.0.0.1:7890，会导致连接失败）
	transport := &http.Transport{
		Proxy: nil,
	}
	return &QRLoginManager{
		sessions: make(map[string]*QRSession),
		client:   &http.Client{Timeout: 30 * time.Second, Transport: transport},
	}
}

func generateVerifyFp() string {
	b := make([]byte, 16)
	rand.Read(b)
	return "verify_" + hex.EncodeToString(b)[:32]
}

func generateCSRFToken() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func generateDeviceID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return fmt.Sprintf("%d%s", time.Now().UnixMilli(), hex.EncodeToString(b)[:7])
}

func generateSessionID() string {
	b := make([]byte, 10)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func generateRandomUserAgent() string {
	chromeVersion := 120 + randomInt(0, 20)
	return fmt.Sprintf("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%d.0.0.0 Safari/537.36", chromeVersion)
}

func (m *QRLoginManager) cleanExpired() {
	now := time.Now()
	for id, s := range m.sessions {
		deadline := s.ExpiresAt.Add(qrGracePeriod)
		if deadline.IsZero() || now.After(deadline) || now.Sub(s.CreatedAt) > sessionExpiry+qrGracePeriod {
			delete(m.sessions, id)
		}
	}
}

// registerTtwid 注册/刷新 ttwid cookie（扫码接口的会话前置条件）
func (m *QRLoginManager) registerTtwid() error {
	if m.ttwid != "" && time.Since(m.ttwidTime) < 6*time.Hour {
		return nil
	}

	body := fmt.Sprintf(`{"aid":%s,"service":"www.doubao.com","host":"","unionHost":"","union":false,"needFid":false,"fid":""}`, qrAid)
	req, err := http.NewRequest("POST", ttwidURL, strings.NewReader(body))
	if err != nil {
		return fmt.Errorf("创建ttwid请求失败: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", generateRandomUserAgent())
	req.Header.Set("Referer", "https://www.doubao.com/")
	req.Header.Set("Accept", "application/json, text/plain, */*")

	resp, err := m.client.Do(req)
	if err != nil {
		return fmt.Errorf("注册ttwid失败: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.ReadAll(resp.Body)

	for _, c := range resp.Header.Values("Set-Cookie") {
		kv := strings.SplitN(c, ";", 2)[0]
		if i := strings.Index(kv, "="); i > 0 {
			name := strings.TrimSpace(kv[:i])
			if name == "ttwid" {
				m.ttwid = strings.TrimSpace(kv[i+1:])
				m.ttwidTime = time.Now()
				log.Printf("[QRLogin] ttwid 已注册: %s...", truncate(m.ttwid, 24))
				return nil
			}
		}
	}
	return fmt.Errorf("ttwid 注册响应中未找到 ttwid cookie")
}

func (m *QRLoginManager) buildHeaders(cookieStr, csrfToken string) http.Header {
	h := http.Header{}
	h.Set("Accept", "application/json, text/plain, */*")
	h.Set("Accept-Language", "zh-CN,zh;q=0.9,en;q=0.8")
	h.Set("Referer", qrReferer)
	h.Set("User-Agent", generateRandomUserAgent())
	if cookieStr != "" {
		h.Set("Cookie", cookieStr)
	}
	if csrfToken != "" {
		h.Set("X-Tt-Passport-Csrf-Token", csrfToken)
	}
	h.Set("Sec-Ch-Ua", `"Chromium";v="136", "Google Chrome";v="136"`)
	h.Set("Sec-Ch-Ua-Mobile", "?0")
	h.Set("Sec-Ch-Ua-Platform", `"Windows"`)
	h.Set("Sec-Fetch-Dest", "empty")
	h.Set("Sec-Fetch-Mode", "cors")
	h.Set("Sec-Fetch-Site", "same-origin")
	return h
}

func (m *QRLoginManager) buildCookieString(s *QRSession) string {
	seen := make(map[string]string)
	if m.ttwid != "" {
		seen["ttwid"] = m.ttwid
	}
	for k, v := range s.cookieJar {
		seen[k] = v
	}
	var parts []string
	for k, v := range seen {
		parts = append(parts, k+"="+v)
	}
	return strings.Join(parts, "; ")
}

func (m *QRLoginManager) absorbSetCookies(s *QRSession, resp *http.Response) {
	for _, c := range resp.Header.Values("Set-Cookie") {
		kv := strings.SplitN(c, ";", 2)[0]
		if i := strings.Index(kv, "="); i > 0 {
			name := strings.TrimSpace(kv[:i])
			value := strings.TrimSpace(kv[i+1:])
			if name == "" || value == "" || value == "null" {
				continue
			}
			if s.cookieJar == nil {
				s.cookieJar = make(map[string]string)
			}
			s.cookieJar[name] = value
		}
	}
}

// GetQRCode 获取登录二维码（新接口 get_qrcode）
func (m *QRLoginManager) GetQRCode() (*QRSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.cleanExpired()

	if err := m.registerTtwid(); err != nil {
		log.Printf("[QRLogin] ttwid 注册失败（继续尝试获取二维码）: %v", err)
	}

	verifyFp := generateVerifyFp()
	csrfToken := generateCSRFToken()
	deviceID := generateDeviceID()

	params := url.Values{}
	params.Set("next", "https://www.doubao.com")
	params.Set("passport_jssdk_version", qrSDKVer)
	params.Set("passport_jssdk_type", qrSDKType)
	params.Set("is_from_ttaccountsdk", "1")
	params.Set("aid", qrAid)
	params.Set("language", "zh")
	params.Set("account_app_language", "zh-CN")
	params.Set("ts", strconv.FormatInt(time.Now().Unix(), 10))
	params.Set("multi_login", "1")
	params.Set("account_sdk_source", "web")

	reqURL := qrGetURL + "?" + params.Encode()

	sessionID := generateSessionID()
	session := &QRSession{
		ID:        sessionID,
		VerifyFp:  verifyFp,
		CSRFToken: csrfToken,
		DeviceID:  deviceID,
		CreatedAt: time.Now(),
		Status:    "pending",
		cookieJar: make(map[string]string),
	}

	headers := m.buildHeaders(m.buildCookieString(session), "")

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header = headers

	resp, err := m.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求二维码失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("获取二维码失败: HTTP %d, body=%s", resp.StatusCode, truncate(string(body), 200))
	}

	var result struct {
		Data struct {
			Qrcode      string `json:"qrcode"`
			Token       string `json:"token"`
			ExpireTime  int64  `json:"expire_time"`
			IndexURL    string `json:"qrcode_index_url"`
			ErrorCode   int    `json:"error_code"`
			Description string `json:"description"`
		} `json:"data"`
		Message string `json:"message"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w, body=%s", err, truncate(string(body), 200))
	}

	if result.Data.ErrorCode != 0 {
		return nil, fmt.Errorf("获取二维码失败: %s (code=%d)", result.Data.Description, result.Data.ErrorCode)
	}
	if result.Data.Qrcode == "" || result.Data.Token == "" {
		return nil, fmt.Errorf("获取二维码失败: 响应缺少 qrcode/token, body=%s", truncate(string(body), 200))
	}

	// 收集响应下发的 cookie（如 passport_csrf_token）
	m.absorbSetCookies(session, resp)

	session.Token = result.Data.Token
	session.QRCodeImg = normalizeQRCodeImage(result.Data.Qrcode)
	session.QRCodeURL = result.Data.IndexURL
	if result.Data.ExpireTime > 0 {
		session.ExpiresAt = time.Unix(result.Data.ExpireTime, 0)
	} else {
		session.ExpiresAt = time.Now().Add(sessionExpiry)
	}

	session.GraceUntil = session.ExpiresAt.Add(qrGracePeriod)
	m.sessions[sessionID] = session
	log.Printf("[QRLogin] 二维码会话已创建: id=%s, expires_in=%ds, grace_until=%s",
		sessionID, int(time.Until(session.ExpiresAt).Seconds()), session.GraceUntil.Format("15:04:05"))

	return session, nil
}

// CheckStatus 轮询扫码状态（新接口 check_qrconnect）
func (m *QRLoginManager) CheckStatus(sessionID string) (string, string, error) {
	m.mu.Lock()
	session, exists := m.sessions[sessionID]
	m.mu.Unlock()

	if !exists {
		return "", "", fmt.Errorf("会话不存在或已过期")
	}

	if session.Status == "confirmed" && session.Cookies != "" {
		return "confirmed", session.Cookies, nil
	}

	if !session.GraceUntil.IsZero() && time.Now().After(session.GraceUntil) {
		m.mu.Lock()
		delete(m.sessions, sessionID)
		m.mu.Unlock()
		log.Printf("[QRLogin] 会话超过宽限期，标记过期: id=%s", sessionID)
		return "expired", "", nil
	}

	params := url.Values{}
	params.Set("next", "https://www.doubao.com")
	params.Set("token", session.Token)
	params.Set("passport_jssdk_version", qrSDKVer)
	params.Set("passport_jssdk_type", qrSDKType)
	params.Set("is_from_ttaccountsdk", "1")
	params.Set("aid", qrAid)
	params.Set("language", "zh")
	params.Set("account_app_language", "zh-CN")
	params.Set("ts", strconv.FormatInt(time.Now().Unix(), 10))
	params.Set("p_ca", qrPCa)
	params.Set("p_ca_real", qrPCaReal)
	params.Set("multi_login", "1")
	params.Set("account_sdk_source", "web")

	reqURL := qrCheckURL + "?" + params.Encode()
	headers := m.buildHeaders(m.buildCookieString(session), session.cookieJar["passport_csrf_token"])

	req, err := http.NewRequest("GET", reqURL, nil)
	if err != nil {
		return "", "", fmt.Errorf("创建请求失败: %w", err)
	}
	req.Header = headers

	resp, err := m.client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("检查二维码状态失败: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", "", fmt.Errorf("读取响应失败: %w", err)
	}

	if resp.StatusCode != 200 {
		return "", "", fmt.Errorf("检查状态失败: HTTP %d, body=%s", resp.StatusCode, truncate(string(body), 200))
	}

	var result struct {
		Data struct {
			Status      string `json:"status"`
			RedirectURL string `json:"redirect_url"`
			ErrorCode   int    `json:"error_code"`
			Description string `json:"description"`
			ScanAppID   int    `json:"scan_app_id"`
			Qrcode      string `json:"qrcode"`
			Token       string `json:"token"`
			ExpireTime  int64  `json:"expire_time"`
			IndexURL    string `json:"qrcode_index_url"`
		} `json:"data"`
		Message string `json:"message"`
	}

	if err := json.Unmarshal(body, &result); err != nil {
		return "", "", fmt.Errorf("解析响应失败: %w, body=%s", err, truncate(string(body), 200))
	}

	if result.Data.ErrorCode != 0 {
		if !session.ExpiresAt.IsZero() && time.Now().After(session.ExpiresAt) {
			log.Printf("[QRLogin] 码已过期后的错误响应，按过期处理: code=%d desc=%s body=%s",
				result.Data.ErrorCode, result.Data.Description, truncate(string(body), 300))
			return "expired", "", nil
		}
		return "", "", fmt.Errorf("检查状态失败: %s (code=%d)", result.Data.Description, result.Data.ErrorCode)
	}

	// 状态变化时打印原始响应，便于排查「手机已确认但网页不动」
	m.mu.Lock()
	changed := session.LastRawStatus != result.Data.Status
	session.LastRawStatus = result.Data.Status
	m.mu.Unlock()
	if changed {
		log.Printf("[QRLogin] check_qrconnect 状态变更: %q (scan_app_id=%d) body=%s",
			result.Data.Status, result.Data.ScanAppID, truncate(string(body), 400))
	}

	// 每次轮询都会下发 passport_csrf_token 等 cookie，全部累积
	m.absorbSetCookies(session, resp)

	switch result.Data.Status {
	case "confirm", "confirmed":
		// 合并 redirect_url 中携带的会话参数（部分登录态通过 URL 参数下发）
		if result.Data.RedirectURL != "" {
			if u, err := url.Parse(result.Data.RedirectURL); err == nil {
				for k, vs := range u.Query() {
					if len(vs) > 0 && vs[0] != "" && k != "next" {
						session.cookieJar[k] = vs[0]
					}
				}
			}
		}

		session.Cookies = deduplicateCookies(m.buildCookieString(session))
		session.Status = "confirmed"

		m.mu.Lock()
		m.sessions[sessionID] = session
		m.mu.Unlock()

		log.Printf("[QRLogin] 登录成功: id=%s, cookies=%d个", sessionID, len(session.cookieJar)+1)
		return "confirmed", session.Cookies, nil

	case "scanned":
		m.mu.Lock()
		session.Status = "scanned"
		m.sessions[sessionID] = session
		m.mu.Unlock()
		return "scanned", "", nil

	case "expired":
		// 豆包在码过期时会随响应下发新的 token + qrcode，用它原地续期，
		// 前端只需换图即可继续扫，无需新开会话。
		if result.Data.Qrcode != "" && result.Data.Token != "" {
			m.mu.Lock()
			session.Token = result.Data.Token
			session.QRCodeImg = normalizeQRCodeImage(result.Data.Qrcode)
			if result.Data.IndexURL != "" {
				session.QRCodeURL = result.Data.IndexURL
			}
			if result.Data.ExpireTime > 0 {
				session.ExpiresAt = time.Unix(result.Data.ExpireTime, 0)
			} else {
				session.ExpiresAt = time.Now().Add(sessionExpiry)
			}
			session.GraceUntil = session.ExpiresAt.Add(qrGracePeriod)
			session.Status = "pending"
			m.sessions[sessionID] = session
			m.mu.Unlock()
			log.Printf("[QRLogin] 二维码已原地续期: id=%s, expires_in=%ds", sessionID, int(time.Until(session.ExpiresAt).Seconds()))
			return "refreshed", "", nil
		}

		m.mu.Lock()
		delete(m.sessions, sessionID)
		m.mu.Unlock()
		return "expired", "", nil

	default: // "new" 或其他未识别状态一律视为等待扫码
		return "pending", "", nil
	}
}

// Snapshot 返回会话副本（用于把续期后的二维码图片回传给前端）
func (m *QRLoginManager) Snapshot(sessionID string) *QRSession {
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[sessionID]
	if !ok {
		return nil
	}
	cp := *s
	return &cp
}

func (m *QRLoginManager) DeleteSession(sessionID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.sessions, sessionID)
}

func deduplicateCookies(cookieStr string) string {
	seen := make(map[string]string)
	parts := strings.Split(cookieStr, "; ")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		kv := strings.SplitN(part, "=", 2)
		if len(kv) == 2 {
			name := strings.TrimSpace(kv[0])
			value := strings.TrimSpace(kv[1])
			seen[name] = value
		}
	}

	var result []string
	for name, value := range seen {
		result = append(result, name+"="+value)
	}
	return strings.Join(result, "; ")
}

// normalizeQRCodeImage 规范化二维码图片数据：豆包接口既可能返回裸 base64，
// 也可能返回完整的 data URL（2025-12 起实测返回 data:image/png;base64,...），
// 统一保证前端 <img :src> 只用一层前缀，避免产生 data:image/png;base64,data:image/png;base64,... 的破图。
func normalizeQRCodeImage(qrcode string) string {
	q := strings.TrimSpace(qrcode)
	if q == "" {
		return ""
	}
	// 逐层剥离重复的 data URL 前缀，最终保证只有一层
	for strings.HasPrefix(strings.ToLower(q), "data:image/") {
		comma := strings.Index(q, ",")
		if comma < 0 {
			return ""
		}
		inner := q[comma+1:]
		if !strings.HasPrefix(strings.ToLower(inner), "data:image/") {
			return q
		}
		q = inner
	}
	return "data:image/png;base64," + q
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
