package main

// 访问密码（后台登录口令）相关测试：
//   - 哈希落库不出现明文、密码校验、默认密码标记
//   - 改密码 / 关闭开关后旧会话令牌失效
//   - 首次初始化优先级（ADMIN_PASSWORD 环境变量 > 默认密码）
//   - 修改/开启/关闭接口的完整流程

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/listenbook/backend/models"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// restoreSettingsCache 快照内存配置，测试结束后还原，避免污染其它测试
func restoreSettingsCache(t *testing.T) {
	t.Helper()
	settingsMu.Lock()
	orig := make(map[string]string, len(settingsCache))
	for k, v := range settingsCache {
		orig[k] = v
	}
	if settingsCache == nil {
		settingsCache = make(map[string]string)
	}
	settingsMu.Unlock()
	t.Cleanup(func() {
		settingsMu.Lock()
		settingsCache = orig
		settingsMu.Unlock()
	})
}

// setTestAccessPassword 直接在内存配置里写入一个廉价的 bcrypt 哈希（不碰数据库）
func setTestAccessPassword(t *testing.T, pw string) {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err != nil {
		t.Fatalf("生成测试密码哈希失败: %v", err)
	}
	settingsMu.Lock()
	if settingsCache == nil {
		settingsCache = map[string]string{}
	}
	settingsCache[keyAccessPasswordHash] = string(hash)
	settingsCache[keyAccessPasswordEnabled] = "1"
	settingsCache[keyAccessPasswordDefault] = boolString(pw == defaultAccessPassword)
	settingsCache[keyAccessPasswordVersion] = strconv.FormatInt(time.Now().UnixNano(), 10)
	settingsMu.Unlock()
}

// setupAccessPasswordDB 用临时 SQLite 替换全局 db，并重置内存配置为默认值
func setupAccessPasswordDB(t *testing.T) {
	t.Helper()
	origDB := db
	restoreSettingsCache(t)

	sqlDB, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "access.db"))
	if err != nil {
		t.Fatalf("打开测试数据库失败: %v", err)
	}
	testDB, err := gorm.Open(sqlite.Dialector{Conn: sqlDB}, &gorm.Config{
		Logger: logger.Default.LogMode(logger.Silent),
	})
	if err != nil {
		t.Fatalf("连接测试 GORM 失败: %v", err)
	}
	if err := testDB.AutoMigrate(&models.Setting{}); err != nil {
		t.Fatalf("迁移 settings 表失败: %v", err)
	}
	db = testDB
	settingsMu.Lock()
	settingsCache = settingsDefaults()
	settingsMu.Unlock()
	t.Cleanup(func() {
		_ = sqlDB.Close()
		db = origDB
	})
}

func TestSetAccessPasswordHashesAndInvalidatesTokens(t *testing.T) {
	setupAccessPasswordDB(t)

	if err := setAccessPassword("first-secret"); err != nil {
		t.Fatalf("保存访问密码失败: %v", err)
	}
	if !accessPasswordRequired() {
		t.Fatalf("保存密码后应自动开启访问密码")
	}
	if accessPasswordIsDefault() {
		t.Fatalf("自定义密码不应被标记为默认密码")
	}
	if !verifyAccessPassword("first-secret") {
		t.Fatalf("刚保存的密码应校验通过")
	}
	if verifyAccessPassword("wrong-secret") {
		t.Fatalf("错误密码不应通过")
	}

	hash := getSetting(keyAccessPasswordHash)
	if strings.Contains(hash, "first-secret") {
		t.Fatalf("数据库中不允许出现密码明文")
	}
	if !strings.HasPrefix(hash, "$2") {
		t.Fatalf("密码应以 bcrypt 哈希形式保存，实际 %q", hash)
	}

	now := time.Now()
	token, _ := signSessionToken(now)
	if !verifySessionToken(token, now) {
		t.Fatalf("刚签发的令牌应有效")
	}

	if err := setAccessPassword("second-secret"); err != nil {
		t.Fatalf("改密码失败: %v", err)
	}
	if verifySessionToken(token, now) {
		t.Fatalf("改密码后旧令牌应立即失效")
	}
	if !verifyAccessPassword("second-secret") || verifyAccessPassword("first-secret") {
		t.Fatalf("改密码后应只接受新密码")
	}
}

func TestDisableAccessPasswordOpensAdmin(t *testing.T) {
	setupAccessPasswordDB(t)

	if err := setAccessPassword("secret-1"); err != nil {
		t.Fatalf("保存访问密码失败: %v", err)
	}
	token, _ := signSessionToken(time.Now())

	if err := disableAccessPassword(); err != nil {
		t.Fatalf("关闭访问密码失败: %v", err)
	}
	if accessPasswordRequired() {
		t.Fatalf("关闭后不应再要求登录")
	}
	if !authorizeRequest("") {
		t.Fatalf("关闭后空凭证也应放行")
	}
	if verifySessionToken(token, time.Now()) {
		t.Fatalf("关闭访问密码后旧令牌应失效")
	}
	// 关闭时保留哈希，只是不再拿它当门槛：重新开启可以沿用原密码
	if !verifyAccessPassword("secret-1") {
		t.Fatalf("关闭状态应保留原密码哈希，便于重新开启时沿用")
	}

	// 重新开启（沿用旧密码，版本号继续递增）
	if err := setAccessPassword("secret-1"); err != nil {
		t.Fatalf("重新开启访问密码失败: %v", err)
	}
	if !accessPasswordRequired() || !verifyAccessPassword("secret-1") {
		t.Fatalf("重新开启后旧密码应可继续使用")
	}
}

func TestDefaultAccessPasswordFlag(t *testing.T) {
	setupAccessPasswordDB(t)

	if err := setAccessPassword(defaultAccessPassword); err != nil {
		t.Fatalf("保存默认密码失败: %v", err)
	}
	if !accessPasswordIsDefault() {
		t.Fatalf("默认密码应被标记，便于前端提示修改")
	}
}

func TestValidateAccessPassword(t *testing.T) {
	cases := []struct {
		name    string
		pw      string
		wantErr bool
	}{
		{"空", "", true},
		{"纯空格", "    ", true},
		{"太短", "abc", true},
		{"刚好四位", "abcd", false},
		{"默认密码", defaultAccessPassword, false},
		{"超长", strings.Repeat("a", maxAccessPasswordLen+1), true},
		{"含空格", "my pass", false},
	}
	for _, c := range cases {
		err := validateAccessPassword(c.pw)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: wantErr=%v, got err=%v", c.name, c.wantErr, err)
		}
	}
}

func TestInitAccessPasswordSeedsFromEnv(t *testing.T) {
	setupAccessPasswordDB(t)
	t.Setenv("ACCESS_PASSWORD_RESET", "")
	t.Setenv("ADMIN_PASSWORD", "env-seed-password")

	initAccessPassword()

	if !accessPasswordRequired() {
		t.Fatalf("环境变量初始化后应开启访问密码")
	}
	if !verifyAccessPassword("env-seed-password") {
		t.Fatalf("应接受环境变量中的密码")
	}
	if accessPasswordIsDefault() {
		t.Fatalf("环境变量密码不应被标记为默认密码")
	}
}

func TestInitAccessPasswordAcceptsLegacyShortPassword(t *testing.T) {
	setupAccessPasswordDB(t)
	t.Setenv("ACCESS_PASSWORD_RESET", "")
	t.Setenv("ADMIN_PASSWORD", "abc")

	initAccessPassword()

	if !verifyAccessPassword("abc") {
		t.Fatalf("首次初始化应接受历史部署里的短密码，避免升级后无法登录")
	}
}

func TestInitAccessPasswordFallsBackToDefault(t *testing.T) {
	setupAccessPasswordDB(t)
	t.Setenv("ACCESS_PASSWORD_RESET", "")
	t.Setenv("ADMIN_PASSWORD", "")

	initAccessPassword()

	if !accessPasswordRequired() || !accessPasswordIsDefault() {
		t.Fatalf("无环境变量时应启用默认密码并打上默认标记")
	}
	if !verifyAccessPassword(defaultAccessPassword) {
		t.Fatalf("默认密码应可登录")
	}
}

func TestInitAccessPasswordKeepsSavedPassword(t *testing.T) {
	setupAccessPasswordDB(t)
	if err := setAccessPassword("kept-secret"); err != nil {
		t.Fatalf("保存访问密码失败: %v", err)
	}
	t.Setenv("ACCESS_PASSWORD_RESET", "")
	t.Setenv("ADMIN_PASSWORD", "should-be-ignored")

	initAccessPassword()

	if !verifyAccessPassword("kept-secret") {
		t.Fatalf("重启后应保留设置页保存的密码")
	}
	if verifyAccessPassword("should-be-ignored") {
		t.Fatalf("环境变量不应覆盖已保存的密码")
	}
}

func TestAccessStatusHandler(t *testing.T) {
	restoreSettingsCache(t)
	setTestAccessPassword(t, defaultAccessPassword)

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.GET("/api/auth/status", accessStatusHandler)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/status", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("状态接口应返回 200，实际 %d", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if body["password_required"] != true || body["password_is_default"] != true {
		t.Fatalf("默认密码状态应返回 required/default 都为 true，实际 %v", body)
	}
	if body["default_password"] != defaultAccessPassword {
		t.Fatalf("仍使用默认密码时应给出提示值，实际 %v", body["default_password"])
	}

	// 内存模式（没有 db）直接改配置模拟「已关闭」
	settingsMu.Lock()
	settingsCache[keyAccessPasswordEnabled] = "0"
	settingsMu.Unlock()
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/auth/status", nil))
	body = map[string]any{}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("解析响应失败: %v", err)
	}
	if body["password_required"] != false || body["default_password"] != "" {
		t.Fatalf("关闭后不应要求登录，也不应再提示默认密码，实际 %v", body)
	}
}

func TestAccessPasswordUpdateHandlerFlow(t *testing.T) {
	setupAccessPasswordDB(t)
	if err := setAccessPassword("old-secret"); err != nil {
		t.Fatalf("保存初始密码失败: %v", err)
	}

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.POST("/api/auth/access-password", authMiddleware, accessPasswordUpdateHandler)

	call := func(body map[string]any, token string) (int, map[string]any) {
		t.Helper()
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("序列化请求失败: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/auth/access-password", bytes.NewReader(raw))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		out := map[string]any{}
		_ = json.Unmarshal(rec.Body.Bytes(), &out)
		return rec.Code, out
	}

	token, _ := signSessionToken(time.Now())

	// 未登录不能改
	if code, _ := call(map[string]any{"enabled": false}, ""); code != http.StatusUnauthorized {
		t.Fatalf("未登录应返回 401，实际 %d", code)
	}

	// 当前密码错误
	code, resp := call(map[string]any{"enabled": false, "current_password": "wrong"}, token)
	if code != http.StatusUnauthorized {
		t.Fatalf("当前密码错误应返回 401，实际 %d (%v)", code, resp)
	}
	if !accessPasswordRequired() {
		t.Fatalf("密码错误时不应关闭访问密码")
	}

	// 正确关闭
	code, resp = call(map[string]any{"enabled": false, "current_password": "old-secret"}, token)
	if code != http.StatusOK || resp["password_required"] != false {
		t.Fatalf("关闭失败: code=%d resp=%v", code, resp)
	}
	if accessPasswordRequired() {
		t.Fatalf("关闭后 accessPasswordRequired 应为 false")
	}

	// 关闭状态下无需令牌即可重新开启并设置新密码
	code, resp = call(map[string]any{"enabled": true, "new_password": "new-secret"}, "")
	if code != http.StatusOK {
		t.Fatalf("重新开启失败: code=%d resp=%v", code, resp)
	}
	if !verifyAccessPassword("new-secret") {
		t.Fatalf("重新开启后应接受新密码")
	}
	freshToken, _ := resp["token"].(string)
	if freshToken == "" {
		t.Fatalf("开启后应返回新的会话令牌")
	}

	// 忘记密码的情况下也无法在开启状态改密码
	if code, _ := call(map[string]any{"new_password": "hijack-secret"}, ""); code != http.StatusUnauthorized {
		t.Fatalf("开启后无令牌应返回 401，实际 %d", code)
	}

	// 已登录状态下改密码：拿到新令牌，旧令牌失效
	code, resp = call(map[string]any{"current_password": "new-secret", "new_password": "final-secret"}, freshToken)
	if code != http.StatusOK || resp["password_required"] != true {
		t.Fatalf("改密码失败: code=%d resp=%v", code, resp)
	}
	if !verifyAccessPassword("final-secret") || verifyAccessPassword("new-secret") {
		t.Fatalf("改密码后应只接受新密码")
	}
	if verifySessionToken(freshToken, time.Now()) {
		t.Fatalf("改密码后旧令牌应失效")
	}
	latest, _ := resp["token"].(string)
	if latest == "" || !verifySessionToken(latest, time.Now()) {
		t.Fatalf("改密码后应返回可用的新令牌")
	}
}
