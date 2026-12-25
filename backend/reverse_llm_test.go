package main

import (
	"strings"
	"testing"

	"github.com/listenbook/backend/llmreverse"
)

func withSettingsCache(t *testing.T, overrides map[string]string) {
	t.Helper()
	settingsMu.Lock()
	orig := settingsCache
	merged := make(map[string]string, len(orig)+len(overrides))
	for k, v := range orig {
		merged[k] = v
	}
	for k, v := range overrides {
		merged[k] = v
	}
	settingsCache = merged
	settingsMu.Unlock()
	t.Cleanup(func() {
		settingsMu.Lock()
		settingsCache = orig
		settingsMu.Unlock()
	})
}

func TestLLMProviderCredentialIsolation(t *testing.T) {
	withSettingsCache(t, map[string]string{
		keyLLMProvider:      llmreverse.ProviderDeepSeekWeb,
		keyMimoAPIKey:       "sk-mimo-secret",
		keyLLMAPIKey:        "sk-openai-secret",
		keyDeepSeekWebToken: "",
	})
	cfg := resolvedLLMRuntimeConfig()
	if cfg.Provider != llmreverse.ProviderDeepSeekWeb || cfg.Model != "deepseek-web" {
		t.Fatalf("DeepSeek runtime 配置异常: %+v", cfg)
	}
	if cfg.APIKey != "" {
		t.Fatalf("DeepSeek 网页渠道绝不能复用 OpenAI/MiMo Key，实际拿到 %q", cfg.APIKey)
	}
	if cfg.Thinking || cfg.Search {
		t.Fatalf("DeepSeek 默认不应开启思考与联网: %+v", cfg)
	}

	withSettingsCache(t, map[string]string{
		keyDeepSeekWebToken: "  {\"value\":\"ds-tok-1\"}  ",
		keyLLMThinking:      "1",
		keyLLMSearch:        "1",
	})
	cfg = resolvedLLMRuntimeConfig()
	if cfg.APIKey != `{"value":"ds-tok-1"}` {
		t.Fatalf("DeepSeek token 应从独立键读取，实际 %q", cfg.APIKey)
	}
	if llmreverse.NormalizeDeepSeekToken(cfg.APIKey) != "ds-tok-1" {
		t.Fatalf("DeepSeek token 规范化异常")
	}
	if !cfg.Thinking || !cfg.Search {
		t.Fatal("DeepSeek 思考/联网开关应读取独立配置")
	}
}

func TestDoubaoWebRuntimeConfig(t *testing.T) {
	withSettingsCache(t, map[string]string{
		keyLLMProvider:     llmreverse.ProviderDoubaoWeb,
		keyLLMModel:        defaultLLMModel,
		keyLLMAPIKey:       "sk-openai-secret",
		keyDoubaoWebCookie: "",
	})
	cfg := resolvedLLMRuntimeConfig()
	if cfg.Model != "doubao-fast" {
		t.Fatalf("切到豆包渠道后旧 MiMo 模型名应回退为 doubao-fast，实际 %q", cfg.Model)
	}
	if strings.Contains(cfg.APIKey, "sk-openai-secret") {
		t.Fatal("豆包渠道绝不能把 OpenAI Key 当 Cookie 发送")
	}
	cfg.APIKey = "sessionid=abc"
	if got := llmreverse.NormalizeDeepSeekToken(""); got != "" {
		t.Fatal("空 token 应为空")
	}

	withSettingsCache(t, map[string]string{
		keyDoubaoWebCookie: "sessionid=dedicated-cookie",
		keyLLMModel:        "doubao-think",
	})
	cfg = resolvedLLMRuntimeConfig()
	if cfg.APIKey != "sessionid=dedicated-cookie" || !cfg.Thinking {
		t.Fatalf("专用 Cookie 或思考档位解析异常: %+v", cfg)
	}
}

func TestBuildDoubaoAttachmentPrompt(t *testing.T) {
	p := buildDoubaoAttachmentPrompt("完整的讲一下绘本")
	for _, want := range []string{"【系统设定】", pdfSystemPrompt, "PDF 附件", "完整的讲一下绘本", "结合每一页的图画画面"} {
		if !strings.Contains(p, want) {
			t.Errorf("附件讲读 prompt 缺少 %q:\n%s", want, p)
		}
	}
	if strings.Contains(p, "下面是绘本 PDF 里提取到的文字") {
		t.Fatal("直传 PDF 附件时不应重复塞本地抽字文本")
	}
}

func TestBuildReversePrompt(t *testing.T) {
	p := buildReversePrompt("完整讲一下绘本", "第一页：小熊出门。")
	for _, want := range []string{"【系统设定】", pdfSystemPrompt, "用户：完整讲一下绘本", "第一页：小熊出门。", "请根据以上全部对话继续回复。"} {
		if !strings.Contains(p, want) {
			t.Errorf("扁平化 prompt 缺少 %q:\n%s", want, p)
		}
	}
}
