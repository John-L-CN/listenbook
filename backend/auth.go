package main

// 鉴权与访问控制
//
// 设计要点：
//   1. 浏览器不再持有访问密码：登录成功后签发 HMAC 会话令牌（<exp>.<sig>），
//      签名密钥由「访问密码哈希 + 版本号」派生（见 access_password.go），令牌里
//      不出现密码明文，改密码/开关访问密码后旧令牌立即失效。
//   2. 兼容旧调用方（browser-login sidecar、curl 脚本）：仍接受直接把访问密码
//      当作 Bearer Token，比较使用 bcrypt，避免时序侧信道。
//   3. 访问密码可以在「系统设置 → 访问控制」关闭：关闭后后台接口直接放行（本机/桌面端），
//      适合不对公网暴露的部署。
//   4. 登录限流按客户端 IP 计数，IP 取自 gin 的 ClientIP（仅在受信反代下信任
//      X-Forwarded-For），避免伪造 XFF 绕过锁定。

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	// tokenTTL 会话令牌有效期：单用户自托管场景，30 天足够，过期后重新登录即可
	tokenTTL = 30 * 24 * time.Hour
	// 登录失败统计窗口与阈值
	loginWindow       = time.Minute
	loginMaxFail      = 5
	loginLockDuration = 5 * time.Minute
	// 限流表清理间隔
	loginPruneInterval = 10 * time.Minute
)

// tokenPayload 参与签名的固定前缀，便于日后平滑升级令牌格式
const tokenPayloadPrefix = "listenbook.v1"

// signSessionToken 生成会话令牌：<exp>.<hex(hmac)>，返回令牌与过期时间戳
func signSessionToken(now time.Time) (string, int64) {
	exp := now.Add(tokenTTL).Unix()
	mac := hmac.New(sha256.New, sessionSigningKey())
	fmt.Fprintf(mac, "%s.%d", tokenPayloadPrefix, exp)
	return strconv.FormatInt(exp, 10) + "." + hex.EncodeToString(mac.Sum(nil)), exp
}

// verifySessionToken 校验令牌签名与有效期
func verifySessionToken(token string, now time.Time) bool {
	expStr, sig, ok := strings.Cut(strings.TrimSpace(token), ".")
	if !ok || len(sig) != sha256.Size*2 {
		return false
	}
	exp, err := strconv.ParseInt(expStr, 10, 64)
	if err != nil || now.Unix() > exp {
		return false
	}
	want, err := hex.DecodeString(sig)
	if err != nil {
		return false
	}
	mac := hmac.New(sha256.New, sessionSigningKey())
	fmt.Fprintf(mac, "%s.%d", tokenPayloadPrefix, exp)
	return hmac.Equal(mac.Sum(nil), want)
}

// extractBearer 取出 Authorization 中的凭证（大小写不敏感，允许缺少 Bearer 前缀）
func extractBearer(c *gin.Context) string {
	h := strings.TrimSpace(c.GetHeader("Authorization"))
	if h == "" {
		return ""
	}
	if len(h) >= 7 && strings.EqualFold(h[:7], "bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return h
}

// authorizeRequest 判断凭证是否有效：关闭访问密码时直接放行，否则校验会话令牌或访问密码
func authorizeRequest(token string) bool {
	if !accessPasswordRequired() {
		return true
	}
	if token == "" {
		return false
	}
	if verifySessionToken(token, time.Now()) {
		return true
	}
	return verifyAccessPassword(token)
}

func authMiddleware(c *gin.Context) {
	if !accessPasswordRequired() {
		c.Next()
		return
	}
	token := extractBearer(c)
	if token == "" {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Authorization header required"})
		return
	}
	if !authorizeRequest(token) {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Invalid or expired token"})
		return
	}
	c.Next()
}

// ---- 登录限流 ----

type loginBucket struct {
	failCount   int
	windowStart time.Time
	lockedUntil time.Time
}

var loginAttempts = struct {
	sync.Mutex
	m map[string]*loginBucket
}{m: make(map[string]*loginBucket)}

// checkLoginAllowed 判断该 IP 当前是否允许尝试登录
func checkLoginAllowed(ip string, now time.Time) (bool, int, int) {
	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	b := loginAttempts.m[ip]
	if b == nil {
		b = &loginBucket{windowStart: now}
		loginAttempts.m[ip] = b
	}
	if !b.lockedUntil.IsZero() {
		if now.Before(b.lockedUntil) {
			return false, int(time.Until(b.lockedUntil).Seconds()) + 1, 0
		}
		b.lockedUntil = time.Time{}
		b.failCount = 0
		b.windowStart = now
	}
	if now.Sub(b.windowStart) > loginWindow {
		b.failCount = 0
		b.windowStart = now
	}
	return true, 0, loginMaxFail - b.failCount
}

// recordLoginFail 记录一次失败，达到阈值后锁定
func recordLoginFail(ip string, now time.Time) (locked bool, retryAfter int) {
	loginAttempts.Lock()
	defer loginAttempts.Unlock()

	b := loginAttempts.m[ip]
	if b == nil {
		b = &loginBucket{windowStart: now}
		loginAttempts.m[ip] = b
	}
	if now.Sub(b.windowStart) > loginWindow {
		b.failCount = 0
		b.windowStart = now
	}
	b.failCount++
	if b.failCount >= loginMaxFail {
		b.lockedUntil = now.Add(loginLockDuration)
		return true, int(loginLockDuration.Seconds())
	}
	return false, 0
}

func recordLoginSuccess(ip string) {
	loginAttempts.Lock()
	defer loginAttempts.Unlock()
	delete(loginAttempts.m, ip)
}

// pruneLoginAttempts 清理过期的限流记录，避免 map 无限增长
func pruneLoginAttempts(now time.Time) {
	loginAttempts.Lock()
	defer loginAttempts.Unlock()
	for ip, b := range loginAttempts.m {
		if !b.lockedUntil.IsZero() && now.Before(b.lockedUntil) {
			continue
		}
		if now.Sub(b.windowStart) > loginWindow {
			delete(loginAttempts.m, ip)
		}
	}
}

// startLoginPruner 周期性清理限流表
func startLoginPruner() {
	go func() {
		ticker := time.NewTicker(loginPruneInterval)
		defer ticker.Stop()
		for now := range ticker.C {
			pruneLoginAttempts(now)
		}
	}()
}

// clientIP 客户端 IP：仅在受信反代（TRUSTED_PROXIES）下采信 X-Forwarded-For
func clientIP(c *gin.Context) string {
	return c.ClientIP()
}

func authHandler(c *gin.Context) {
	var req struct {
		Password string `json:"password"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数解析失败: " + err.Error()})
		return
	}

	// 访问密码已关闭：后台本机自用，直接发一枚令牌（也兼容 browser-login sidecar 的取 token 流程）
	if !accessPasswordRequired() {
		token, exp := signSessionToken(time.Now())
		c.JSON(http.StatusOK, gin.H{
			"success":           true,
			"token":             token,
			"expires_at":        exp,
			"expires_in":        int(tokenTTL.Seconds()),
			"password_required": false,
		})
		return
	}

	ip := clientIP(c)
	now := time.Now()
	allowed, retryAfter, remaining := checkLoginAllowed(ip, now)
	if !allowed {
		c.Header("Retry-After", strconv.Itoa(retryAfter))
		c.JSON(http.StatusTooManyRequests, gin.H{
			"success":     false,
			"error":       fmt.Sprintf("尝试次数过多，请 %d 秒后重试", retryAfter),
			"retry_after": retryAfter,
		})
		return
	}

	if !verifyAccessPassword(req.Password) {
		locked, lockFor := recordLoginFail(ip, now)
		if locked {
			log.Printf("[Auth] IP %s 登录失败次数过多，已锁定 %v", ip, loginLockDuration)
			c.Header("Retry-After", strconv.Itoa(lockFor))
			c.JSON(http.StatusTooManyRequests, gin.H{
				"success":     false,
				"error":       fmt.Sprintf("尝试次数过多，请 %d 秒后重试", lockFor),
				"retry_after": lockFor,
			})
			return
		}
		c.JSON(http.StatusUnauthorized, gin.H{
			"success":           false,
			"error":             "密码错误",
			"remaining_attempt": maxInt(remaining-1, 0),
		})
		return
	}

	recordLoginSuccess(ip)
	token, exp := signSessionToken(now)
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"token":      token,
		"expires_at": exp,
		"expires_in": int(tokenTTL.Seconds()),
	})
}

// tokenRenewHandler 续期：持有有效令牌时换发新令牌，避免长期未登录被踢
func tokenRenewHandler(c *gin.Context) {
	token, exp := signSessionToken(time.Now())
	c.JSON(http.StatusOK, gin.H{
		"success":    true,
		"token":      token,
		"expires_at": exp,
		"expires_in": int(tokenTTL.Seconds()),
	})
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
