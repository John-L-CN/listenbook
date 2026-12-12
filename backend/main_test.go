package main

import (
	"strings"
	"testing"
	"time"
)

func TestSmartSplitRespectsMaxRunes(t *testing.T) {
	text := strings.Repeat("这是一句测试文本。", 200) // 1800 字，含句号
	for _, chunk := range smartSplitWithLimit(text, 300, 120) {
		if n := len([]rune(chunk)); n > 300 {
			t.Fatalf("分段长度 %d 超过上限 300: %q", n, chunk)
		}
		if strings.TrimSpace(chunk) == "" {
			t.Fatalf("出现空白分段")
		}
	}
}

func TestSmartSplitShortTextKeepsSingleChunk(t *testing.T) {
	got := smartSplitWithLimit("短文本", 300, 120)
	if len(got) != 1 || got[0] != "短文本" {
		t.Fatalf("短文本应原样返回单段，得到 %#v", got)
	}
}

func TestSmartSplitEmptyText(t *testing.T) {
	got := smartSplitWithLimit("   ", 300, 120)
	if len(got) != 1 || got[0] != "" {
		t.Fatalf("空文本应返回一个空段，得到 %#v", got)
	}
}

func TestSplitSentences(t *testing.T) {
	got := splitSentences("第一句。第二句！第三句？")
	if len(got) != 3 {
		t.Fatalf("期望 3 句，得到 %d: %#v", len(got), got)
	}
}

func TestSplitParagraphsByBlankLine(t *testing.T) {
	got := splitParagraphs("段落一\n\n段落二")
	if len(got) != 2 || got[0] != "段落一" || got[1] != "段落二" {
		t.Fatalf("空行分段失败: %#v", got)
	}
}

func TestMagicMatches(t *testing.T) {
	cases := []struct {
		name string
		head []byte
		ext  string
		want bool
	}{
		{"png", []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A}, ".png", true},
		{"jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0}, ".jpg", true},
		{"jpg 伪装成 png", []byte{0xFF, 0xD8, 0xFF, 0xE0}, ".png", false},
		{"mp3 id3", []byte{'I', 'D', '3', 0x04}, ".mp3", true},
		{"aac adts", []byte{0xFF, 0xF1, 0x50, 0x80}, ".aac", true},
		{"wav", []byte{'R', 'I', 'F', 'F', 0, 0, 0, 0, 'W', 'A', 'V', 'E'}, ".wav", true},
		{"flac", []byte{'f', 'L', 'a', 'C'}, ".flac", true},
		{"webm", []byte{0x1A, 0x45, 0xDF, 0xA3}, ".webm", true},
		{"未知扩展名", []byte{0xFF, 0xD8, 0xFF}, ".exe", false},
	}
	for _, tc := range cases {
		if got := magicMatches(tc.head, tc.ext); got != tc.want {
			t.Errorf("%s: magicMatches = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"a/b:c*?\"<>|d": "a_b_c______d",
		"正常名字":          "正常名字",
	}
	for in, want := range cases {
		if got := sanitizeFilename(in); got != want {
			t.Errorf("sanitizeFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContentDispositionFilename(t *testing.T) {
	ascii := contentDispositionFilename("album.zip")
	if !strings.Contains(ascii, `filename="album.zip"`) || strings.Contains(ascii, "filename*=") {
		t.Fatalf("纯 ASCII 文件名不需要 filename*: %s", ascii)
	}

	cjk := contentDispositionFilename("有声书.zip")
	if !strings.Contains(cjk, "filename*=UTF-8''") {
		t.Fatalf("中文文件名应带 RFC 5987 编码: %s", cjk)
	}
}

func TestTruncateRunes(t *testing.T) {
	if got := truncateRunes("  abc  ", 10); got != "abc" {
		t.Fatalf("去空白失败: %q", got)
	}
	if got := truncateRunes("有声书播放器", 3); got != "有声书" {
		t.Fatalf("按字符截断失败: %q", got)
	}
	if got := truncateRunes("abc", 0); got != "abc" {
		t.Fatalf("limit<=0 应原样返回: %q", got)
	}
}

func TestEscapeLike(t *testing.T) {
	got := escapeLike(`50%_off\`)
	want := `50\%\_off\\`
	if got != want {
		t.Fatalf("escapeLike = %q, want %q", got, want)
	}
}

func TestAudioContentType(t *testing.T) {
	cases := map[string]string{
		".mp3":  "audio/mpeg",
		".wav":  "audio/wav",
		".m4a":  "audio/mp4",
		".flac": "audio/flac",
		".opus": "audio/ogg",
		".bin":  "application/octet-stream",
	}
	for ext, want := range cases {
		if got := audioContentType(ext); got != want {
			t.Errorf("audioContentType(%q) = %q, want %q", ext, got, want)
		}
	}
}

func TestSignAndVerifySessionToken(t *testing.T) {
	old := AdminPassword
	AdminPassword = "unit-test-password"
	defer func() { AdminPassword = old }()

	now := time.Now()
	token, exp := signSessionToken(now)
	if exp <= now.Unix() {
		t.Fatalf("过期时间应晚于当前时间")
	}
	if !verifySessionToken(token, now) {
		t.Fatalf("刚签发的令牌应校验通过")
	}
	if verifySessionToken(token, time.Unix(exp+1, 0)) {
		t.Fatalf("过期令牌不应通过校验")
	}
	if verifySessionToken(token+"x", now) {
		t.Fatalf("被篡改的令牌不应通过校验")
	}

	AdminPassword = "another-password"
	if verifySessionToken(token, now) {
		t.Fatalf("密码变更后旧令牌应立即失效")
	}
}

func TestAuthorizeRequestAcceptsPasswordForCompat(t *testing.T) {
	old := AdminPassword
	AdminPassword = "compat-password"
	defer func() { AdminPassword = old }()

	if !authorizeRequest("compat-password") {
		t.Fatalf("兼容模式应接受管理密码作为凭证（sidecar/脚本）")
	}
	if authorizeRequest("wrong") {
		t.Fatalf("错误密码不应通过")
	}
	if authorizeRequest("") {
		t.Fatalf("空凭证不应通过")
	}
}

func TestLoginLimiterLocksAfterFailures(t *testing.T) {
	now := time.Now()
	ip := "203.0.113.9"

	if ok, _, _ := checkLoginAllowed(ip, now); !ok {
		t.Fatalf("首次应放行")
	}
	for i := 0; i < loginMaxFail; i++ {
		recordLoginFail(ip, now)
	}
	allowed, retryAfter, _ := checkLoginAllowed(ip, now)
	if allowed {
		t.Fatalf("达到失败阈值后应锁定")
	}
	if retryAfter <= 0 {
		t.Fatalf("锁定后应返回剩余秒数")
	}

	// 锁定到期后自动恢复
	later := now.Add(loginLockDuration + time.Second)
	if ok, _, _ := checkLoginAllowed(ip, later); !ok {
		t.Fatalf("锁定到期后应恢复放行")
	}

	// 成功后清空记录
	recordLoginSuccess(ip)
	loginAttempts.Lock()
	_, exists := loginAttempts.m[ip]
	loginAttempts.Unlock()
	if exists {
		t.Fatalf("登录成功后应删除该 IP 的失败记录")
	}
}

func TestPruneLoginAttempts(t *testing.T) {
	now := time.Now()
	ip := "198.51.100.7"
	recordLoginFail(ip, now.Add(-10*time.Minute))
	pruneLoginAttempts(now)

	loginAttempts.Lock()
	_, exists := loginAttempts.m[ip]
	loginAttempts.Unlock()
	if exists {
		t.Fatalf("过期记录应被清理")
	}
}

func TestIsKnownTTSModel(t *testing.T) {
	for _, m := range []string{"doubao-tts", "mimo-tts", "mimo-voicedesign"} {
		if !isKnownTTSModel(m) {
			t.Errorf("%q 应为合法模型", m)
		}
	}
	// 本地 TTS 引擎已下线，旧任务/旧前端传入 "local" 必须被拒绝
	for _, m := range []string{"local", "gpt-tts", ""} {
		if isKnownTTSModel(m) {
			t.Errorf("%q 不应通过校验", m)
		}
	}
}

func TestAcquireReleaseTTSSlot(t *testing.T) {
	// 占满全部配额后不应再拿到
	for i := 0; i < ttsTaskConcurrency; i++ {
		if !acquireTTSSlot() {
			t.Fatalf("第 %d 个配额应可获取", i+1)
		}
	}
	if acquireTTSSlot() {
		t.Fatalf("配额已满时不应再获取成功")
	}
	releaseTTSSlot()
	if !acquireTTSSlot() {
		t.Fatalf("释放后应能重新获取")
	}
	for i := 0; i < ttsTaskConcurrency; i++ {
		releaseTTSSlot()
	}
}

func TestJoinAudioParts(t *testing.T) {
	got := joinAudioParts([][]byte{{1, 2}, {3}, {4, 5}})
	if len(got) != 5 || got[0] != 1 || got[4] != 5 {
		t.Fatalf("拼接结果不正确: %#v", got)
	}
}
