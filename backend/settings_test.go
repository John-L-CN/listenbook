package main

import (
	"net/url"
	"testing"
)

func TestSettingsDefaults(t *testing.T) {
	defs := settingsDefaults()
	if defs[keySiteName] != defaultSiteName {
		t.Errorf("站点名称默认值应为 %q，实际 %q", defaultSiteName, defs[keySiteName])
	}
	if defs[keyLLMPrompt] != defaultPDFPrompt {
		t.Errorf("讲读提示词默认值不匹配")
	}
	if defs[keyLLMVision] != "1" {
		t.Errorf("默认应开启页面图片理解")
	}
	if defs[keyLLMEndpoint] == "" || defs[keyLLMModel] == "" {
		t.Errorf("讲读端点与模型应有默认值，方便一键跑通")
	}
}

func TestMaskSecret(t *testing.T) {
	if got := maskSecret(""); got != "" {
		t.Errorf("空值掩码应为空串，实际 %q", got)
	}
	if got := maskSecret("short"); got != "*****" {
		t.Errorf("短密钥应全部打码，实际 %q", got)
	}
	// 用假 Key 做样例，绝不要把真实密钥写进测试
	got := maskSecret("sk-fake-0123456789abcdefghijklmnopqrstuvwxyz1234")
	if want := "sk-fak******1234"; got != want {
		t.Errorf("掩码格式应为头 6 + 星号 + 尾 4，期望 %q，实际 %q", want, got)
	}
}

func TestSecretUpdateSemantics(t *testing.T) {
	empty := ""
	keep := "  "
	clear := clearSecretValue
	value := " sk-new "

	cases := []struct {
		name        string
		in          *string
		wantChanged bool
		wantValue   string
	}{
		{"未提供字段", nil, false, ""},
		{"空串=保持不变", &empty, false, ""},
		{"纯空白=保持不变", &keep, false, ""},
		{"clear 特殊值=清空", &clear, true, ""},
		{"正常值=覆盖并去除空白", &value, true, "sk-new"},
	}
	for _, c := range cases {
		changed, got := secretUpdate(c.in)
		if changed != c.wantChanged || got != c.wantValue {
			t.Errorf("%s: 期望 (%v,%q)，实际 (%v,%q)", c.name, c.wantChanged, c.wantValue, changed, got)
		}
	}
}

func TestSettingIntParsing(t *testing.T) {
	// 直接测解析路径（不依赖数据库）
	settingsMu.Lock()
	settingsCache[keyLLMMaxPages] = "12"
	settingsCache["bad_int"] = "abc"
	settingsMu.Unlock()

	if got := settingInt(keyLLMMaxPages, 20); got != 12 {
		t.Errorf("应解析出 12，实际 %d", got)
	}
	if got := settingInt("bad_int", 7); got != 7 {
		t.Errorf("非法值应回落到默认值 7，实际 %d", got)
	}
	if got := settingInt("missing", 9); got != 9 {
		t.Errorf("缺失键应回落到默认值 9，实际 %d", got)
	}
}

func TestLLMEndpointValidation(t *testing.T) {
	// 端点必须是 http(s) 且有 host —— 与 adminUpdateSettingsHandler 的校验口径一致
	bad := []string{"api.xiaomimimo.com/v1", "ftp://example.com", "http://", "  "}
	for _, b := range bad {
		u, err := url.Parse(b)
		if err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && b != "  " {
			t.Errorf("%q 不应被当成合法端点", b)
		}
	}
}

func TestIsAllowedOrigin(t *testing.T) {
	cases := []struct {
		origin, host string
		want         bool
	}{
		// 反代把端口去掉了：主机名相同即视为同源（内网 IP:8080 直连场景）
		{"http://172.30.0.1:8080", "172.30.0.1", true},
		{"https://ts.example.com:18443", "ts.example.com", true},
		{"http://10.0.0.5:8080", "10.0.0.5:8080", true},
		// 不同主机名必须拒绝
		{"http://evil.example.com", "listenbook.example.com", false},
		// 白名单来源允许
		{"http://localhost:8080", "backend:3000", true},
	}
	for _, c := range cases {
		if got := isAllowedOrigin(c.origin, c.host); got != c.want {
			t.Errorf("isAllowedOrigin(%q,%q) 期望 %v，实际 %v", c.origin, c.host, c.want, got)
		}
	}
}

func TestHostnameOnly(t *testing.T) {
	cases := map[string]string{
		"127.0.0.1:8080": "127.0.0.1",
		"example.com":    "example.com",
		"[::1]:8080":     "::1",
	}
	for in, want := range cases {
		if got := hostnameOnly(in); got != want {
			t.Errorf("hostnameOnly(%q) 期望 %q，实际 %q", in, want, got)
		}
	}
}
