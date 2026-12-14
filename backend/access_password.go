package main

// 访问密码（后台登录口令）
//
// 设计要点：
//   1. 访问密码存在 settings 表里（bcrypt 哈希），可以在「后台 → 系统设置 → 访问控制」
//      随时修改或关闭，不再依赖部署时写死的环境变量，也不用去翻随机密码文件。
//   2. 首次启动数据库里没有哈希时按优先级初始化：ADMIN_PASSWORD 环境变量 > 内置默认密码。
//      默认密码固定为 defaultAccessPassword，方便本机 / 桌面端用户第一时间登录。
//   3. 关闭访问密码后，所有后台接口视为「本机自用」直接放行——只适合不暴露公网的
//      场景（Electron 桌面端、局域网自用）；界面与日志都会持续提示风险。
//   4. 会话令牌用 HMAC(密码哈希 + 版本号) 签名：改密码或开关一次，已签发的令牌全部失效，
//      当前页面会拿到一枚新令牌，不用重新登录。
//   5. 默认密码只用于「能用」，不用于「安全」：只要还是默认密码，接口会返回
//      password_is_default=true，前端在登录页与设置页都会提示尽快修改。

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const (
	// defaultAccessPassword 首次启动的默认访问密码（非安全默认值，登录后请立即修改）
	defaultAccessPassword = "listenbook"
	minAccessPasswordLen  = 4
	// bcrypt 只处理前 72 字节，超长会在某些实现里被静默截断，这里直接拒绝
	maxAccessPasswordLen = 64
	bcryptMaxBytes       = 72
)

// boolString 把 Go 布尔值转成 settings 表里约定的 "1"/"0"
func boolString(v bool) string {
	if v {
		return "1"
	}
	return "0"
}

func envTruthy(key string) bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
	case "1", "true", "yes", "on":
		return true
	}
	return false
}

// validateAccessPassword 校验新密码的长度与有效性
func validateAccessPassword(pw string) error {
	if strings.TrimSpace(pw) == "" {
		return errors.New("访问密码不能为空或纯空格")
	}
	if utf8.RuneCountInString(pw) < minAccessPasswordLen {
		return fmt.Errorf("访问密码至少 %d 位", minAccessPasswordLen)
	}
	if utf8.RuneCountInString(pw) > maxAccessPasswordLen || len([]byte(pw)) > bcryptMaxBytes {
		return fmt.Errorf("访问密码过长（最多 %d 位）", maxAccessPasswordLen)
	}
	return nil
}

// hashAccessPassword 生成 bcrypt 哈希（自带盐与代价因子，可直接落库）
func hashAccessPassword(pw string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// setAccessPassword 保存新密码并自动开启访问密码；版本号 +1 让旧会话令牌全部失效
func setAccessPassword(pw string) error {
	if err := validateAccessPassword(pw); err != nil {
		return err
	}
	return persistAccessPassword(pw)
}

// persistAccessPassword 只做哈希与落库，不校验长度：
// 首次初始化可能沿用历史部署里较短的 ADMIN_PASSWORD，不能因为长度规则把人锁在门外。
func persistAccessPassword(pw string) error {
	hash, err := hashAccessPassword(pw)
	if err != nil {
		return err
	}
	return setSettings(map[string]string{
		keyAccessPasswordHash:    hash,
		keyAccessPasswordEnabled: "1",
		keyAccessPasswordDefault: boolString(pw == defaultAccessPassword),
		keyAccessPasswordVersion: strconv.FormatInt(time.Now().UnixNano(), 10),
	})
}

// disableAccessPassword 关闭访问密码（保留哈希，重新开启时仍可沿用原密码）
func disableAccessPassword() error {
	return setSettings(map[string]string{
		keyAccessPasswordEnabled: "0",
		keyAccessPasswordVersion: strconv.FormatInt(time.Now().UnixNano(), 10),
	})
}

// accessPasswordRequired 当前后台是否需要登录：开关打开且确实存了密码
func accessPasswordRequired() bool {
	if !settingBool(keyAccessPasswordEnabled) {
		return false
	}
	return strings.TrimSpace(getSetting(keyAccessPasswordHash)) != ""
}

// accessPasswordIsDefault 当前是否仍是内置默认密码（前端据此提示修改）
func accessPasswordIsDefault() bool {
	return accessPasswordRequired() && settingBool(keyAccessPasswordDefault)
}

// verifyAccessPassword 常量时间校验当前访问密码
func verifyAccessPassword(pw string) bool {
	hash := strings.TrimSpace(getSetting(keyAccessPasswordHash))
	if hash == "" || pw == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// sessionSigningKey 会话令牌签名密钥：绑定密码哈希与版本号，改密码/开关即全量失效
func sessionSigningKey() []byte {
	sum := sha256.Sum256([]byte("listenbook.session.v2|" +
		getSetting(keyAccessPasswordHash) + "|" + getSetting(keyAccessPasswordVersion)))
	return sum[:]
}

// initAccessPassword 启动时初始化访问密码
//
// 优先级：ACCESS_PASSWORD_RESET=1（重置为默认密码）> 数据库已有哈希 > ADMIN_PASSWORD > 默认密码。
// 环境变量只在「首次初始化」时生效，之后以设置页保存的密码为准，避免重启把用户改的密码覆盖回去。
func initAccessPassword() {
	if envTruthy("ACCESS_PASSWORD_RESET") {
		if err := setAccessPassword(defaultAccessPassword); err != nil {
			log.Fatalf("ACCESS_PASSWORD_RESET 重置访问密码失败: %v", err)
		}
		log.Printf("WARNING: ACCESS_PASSWORD_RESET=1：访问密码已重置为默认密码 %q", defaultAccessPassword)
		return
	}

	if strings.TrimSpace(getSetting(keyAccessPasswordHash)) != "" {
		if strings.TrimSpace(getSetting(keyAccessPasswordEnabled)) == "" {
			_ = setSetting(keyAccessPasswordEnabled, "1")
		}
		if accessPasswordIsDefault() {
			log.Printf("WARNING: 后台仍在使用默认访问密码 %q，请尽快在「系统设置 → 访问控制」中修改或关闭", defaultAccessPassword)
		}
		return
	}

	if envPw := strings.TrimSpace(os.Getenv("ADMIN_PASSWORD")); envPw != "" {
		if err := persistAccessPassword(envPw); err != nil {
			log.Printf("[access] 环境变量 ADMIN_PASSWORD 不可用（%v），改用默认密码", err)
		} else {
			log.Printf("[access] 已用环境变量 ADMIN_PASSWORD 初始化访问密码；之后请在后台设置里修改，环境变量不再覆盖已保存的密码")
			return
		}
	}

	if err := setAccessPassword(defaultAccessPassword); err != nil {
		log.Fatalf("初始化默认访问密码失败: %v", err)
	}
	log.Printf("WARNING: 未设置访问密码，已使用默认密码 %q（适合本机/桌面端）；公网部署请登录后台在「系统设置 → 访问控制」中修改或关闭", defaultAccessPassword)
}

// ---- HTTP 接口 ----

// accessStatusHandler 公开的访问控制状态：前端用来决定是否弹登录页、是否提示默认密码
func accessStatusHandler(c *gin.Context) {
	required := accessPasswordRequired()
	isDefault := accessPasswordIsDefault()
	hint := ""
	if isDefault {
		hint = defaultAccessPassword
	}
	c.JSON(http.StatusOK, gin.H{
		"password_required":   required,
		"password_is_default": isDefault,
		"default_password":    hint,
	})
}

type accessPasswordPayload struct {
	Enabled         *bool  `json:"enabled"`
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

// accessPasswordUpdateHandler 修改密码 / 开启 / 关闭访问密码（需已登录；关闭状态下本机可直接调用）
func accessPasswordUpdateHandler(c *gin.Context) {
	var req accessPasswordPayload
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数解析失败: " + err.Error()})
		return
	}

	wasRequired := accessPasswordRequired()
	ip := clientIP(c)
	now := time.Now()

	if wasRequired {
		if allowed, retryAfter, _ := checkLoginAllowed(ip, now); !allowed {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			c.JSON(http.StatusTooManyRequests, gin.H{
				"success":     false,
				"error":       fmt.Sprintf("尝试次数过多，请 %d 秒后重试", retryAfter),
				"retry_after": retryAfter,
			})
			return
		}
		if !verifyAccessPassword(req.CurrentPassword) {
			locked, lockFor := recordLoginFail(ip, now)
			if locked {
				c.Header("Retry-After", strconv.Itoa(lockFor))
				c.JSON(http.StatusTooManyRequests, gin.H{
					"success":     false,
					"error":       fmt.Sprintf("尝试次数过多，请 %d 秒后重试", lockFor),
					"retry_after": lockFor,
				})
				return
			}
			c.JSON(http.StatusUnauthorized, gin.H{"success": false, "error": "当前密码错误"})
			return
		}
		recordLoginSuccess(ip)
	}

	if req.NewPassword != "" {
		if err := validateAccessPassword(req.NewPassword); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": err.Error()})
			return
		}
	}

	targetEnabled := wasRequired
	if req.Enabled != nil {
		targetEnabled = *req.Enabled
	}

	switch {
	case targetEnabled && !wasRequired:
		// 从关闭状态重新开启：必须同时设置密码
		if req.NewPassword == "" {
			c.JSON(http.StatusBadRequest, gin.H{"success": false, "error": "开启访问密码需要设置一个新密码"})
			return
		}
		if err := setAccessPassword(req.NewPassword); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "保存访问密码失败: " + err.Error()})
			return
		}
	case !targetEnabled:
		if req.NewPassword != "" {
			if err := setAccessPassword(req.NewPassword); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "保存访问密码失败: " + err.Error()})
				return
			}
		}
		if wasRequired {
			if err := disableAccessPassword(); err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "关闭访问密码失败: " + err.Error()})
				return
			}
		}
	case req.NewPassword != "":
		if err := setAccessPassword(req.NewPassword); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"success": false, "error": "保存访问密码失败: " + err.Error()})
			return
		}
	}

	required := accessPasswordRequired()
	isDefault := accessPasswordIsDefault()
	resp := gin.H{
		"success":             true,
		"password_required":   required,
		"password_is_default": isDefault,
		"default_password":    "",
	}
	if isDefault {
		resp["default_password"] = defaultAccessPassword
	}
	if required {
		// 改密码会让旧令牌失效，这里直接换发一枚，当前页面不掉线
		token, exp := signSessionToken(time.Now())
		resp["token"] = token
		resp["expires_at"] = exp
		resp["expires_in"] = int(tokenTTL.Seconds())
	}
	c.JSON(http.StatusOK, resp)
}
